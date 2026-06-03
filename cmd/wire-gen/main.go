// Command wire-gen scans a modules/ tree for exported mod functions
// and emits a wire.go file that registers each one with the Core.
//
// Convention: a file modules/<ns>/<stem>.go is a mod if it contains an
// exported top-level function named PascalCase(<stem>) with the
// containerist.Mod signature:
//
//	func(*containerist.Core, map[string]any) string
//
// The mod is registered under the filename stem (kebab-case preserved):
//
//	modules/demo/hello.go       -> c.RegisterMod("hello",       demo.Hello)
//	modules/demo/not-found.go   -> c.RegisterMod("not-found",   demo.NotFound)
//	modules/demo/redirect-to.go -> c.RegisterMod("redirect-to", demo.RedirectTo)
//
// Usage, typically invoked via `go generate`:
//
//	go run ./cmd/wire-gen \
//	  -out cmd/ctnr/wire.go \
//	  -modules ./modules \
//	  -pkg main \
//	  -import-prefix containerist/modules
//
// With -check, exits 1 if the on-disk file differs from what would be
// generated — useful in CI to catch forgotten regenerations.
//
// Design rationale: wire.go is the single source of truth, maintained
// either by this tool or by hand, with drift detectable via -check.
package main

import (
	"bytes"
	"flag"
	"fmt"
	"go/ast"
	"go/format"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

func main() {
	outPath := flag.String("out", "wire.go", "output file path")
	modulesDir := flag.String("modules", "./modules", "root of the modules tree to scan")
	pkgName := flag.String("pkg", "main", "package name for the output file")
	importPrefix := flag.String("import-prefix", "", "import-path prefix for module packages (e.g. containerist/modules)")
	check := flag.Bool("check", false, "check mode: fail with non-zero exit if the on-disk file is stale")
	flag.Parse()

	if *importPrefix == "" {
		fatal("-import-prefix is required (e.g. containerist/modules)")
	}

	mods, err := scanModules(*modulesDir, *importPrefix)
	if err != nil {
		fatal("scan: %v", err)
	}

	rendered, err := render(*pkgName, mods)
	if err != nil {
		fatal("render: %v", err)
	}

	if *check {
		existing, err := os.ReadFile(*outPath)
		if err != nil {
			fatal("-check: read %s: %v", *outPath, err)
		}
		if !bytes.Equal(existing, rendered) {
			fmt.Fprintf(os.Stderr, "wire-gen: %s is stale — run `go generate ./...`\n", *outPath)
			os.Exit(1)
		}
		return
	}

	if err := os.WriteFile(*outPath, rendered, 0o644); err != nil {
		fatal("write %s: %v", *outPath, err)
	}
	fmt.Fprintf(os.Stderr, "wire-gen: %s — %d mod(s) registered\n", *outPath, len(mods))
}

// modInfo is everything we need to write one RegisterMod call.
type modInfo struct {
	Name       string // kebab-case, e.g. "hello-world" — registration key
	FuncName   string // PascalCase, e.g. "HelloWorld"  — Go function name
	PkgName    string // short package name, e.g. "demo"
	ImportPath string // full import path, e.g. "containerist/modules/demo"
}

// scanModules walks the modules directory and returns every file whose
// top-level function matches the Mod signature and naming convention.
func scanModules(root, importPrefix string) ([]modInfo, error) {
	var mods []modInfo
	fset := token.NewFileSet()

	walkErr := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}

		stem := strings.TrimSuffix(filepath.Base(path), ".go")
		funcName := toPascal(stem)

		f, err := parser.ParseFile(fset, path, nil, parser.SkipObjectResolution)
		if err != nil {
			return fmt.Errorf("%s: %w", path, err)
		}

		if !hasModFunc(f, funcName) {
			return nil
		}

		rel, err := filepath.Rel(root, filepath.Dir(path))
		if err != nil {
			return fmt.Errorf("%s: %w", path, err)
		}

		mods = append(mods, modInfo{
			Name:       stem,
			FuncName:   funcName,
			PkgName:    f.Name.Name,
			ImportPath: filepath.ToSlash(filepath.Join(importPrefix, rel)),
		})
		return nil
	})
	if walkErr != nil {
		return nil, walkErr
	}

	sort.Slice(mods, func(i, j int) bool { return mods[i].Name < mods[j].Name })
	return mods, nil
}

// hasModFunc reports whether the file declares a top-level exported
// function named `name` with the containerist.Mod signature.
func hasModFunc(f *ast.File, name string) bool {
	for _, decl := range f.Decls {
		fd, ok := decl.(*ast.FuncDecl)
		if !ok || fd.Recv != nil {
			continue
		}
		if fd.Name.Name != name || !fd.Name.IsExported() {
			continue
		}
		if hasModSignature(fd) {
			return true
		}
	}
	return false
}

// hasModSignature checks for: func(*containerist.Core, map[string]any) string.
func hasModSignature(fd *ast.FuncDecl) bool {
	if fd.Type.Params == nil || len(fd.Type.Params.List) != 2 {
		return false
	}
	if fd.Type.Results == nil || len(fd.Type.Results.List) != 1 {
		return false
	}
	return isCorePtr(fd.Type.Params.List[0].Type) &&
		isArgsMap(fd.Type.Params.List[1].Type) &&
		isIdent(fd.Type.Results.List[0].Type, "string")
}

func isCorePtr(e ast.Expr) bool {
	star, ok := e.(*ast.StarExpr)
	if !ok {
		return false
	}
	sel, ok := star.X.(*ast.SelectorExpr)
	if !ok {
		return false
	}
	id, ok := sel.X.(*ast.Ident)
	if !ok {
		return false
	}
	return id.Name == "containerist" && sel.Sel.Name == "Core"
}

func isArgsMap(e ast.Expr) bool {
	m, ok := e.(*ast.MapType)
	if !ok {
		return false
	}
	if !isIdent(m.Key, "string") {
		return false
	}
	// Accept either `any` or `interface{}`.
	if isIdent(m.Value, "any") {
		return true
	}
	iface, ok := m.Value.(*ast.InterfaceType)
	return ok && iface.Methods != nil && len(iface.Methods.List) == 0
}

func isIdent(e ast.Expr, name string) bool {
	id, ok := e.(*ast.Ident)
	return ok && id.Name == name
}

// toPascal converts kebab-case to strict PascalCase.
// "hello" -> "Hello"; "not-found" -> "NotFound"; "redirect-to" -> "RedirectTo".
func toPascal(s string) string {
	parts := strings.Split(s, "-")
	for i, p := range parts {
		if p == "" {
			continue
		}
		parts[i] = strings.ToUpper(p[:1]) + strings.ToLower(p[1:])
	}
	return strings.Join(parts, "")
}

// render produces the formatted wire.go content.
func render(pkgName string, mods []modInfo) ([]byte, error) {
	var buf bytes.Buffer
	buf.WriteString("// Code generated by cmd/wire-gen. DO NOT EDIT — running\n")
	buf.WriteString("// `go generate ./...` overwrites this file from modules/**/*.go.\n")
	buf.WriteString("//\n")
	buf.WriteString("// Hand-edit only if you know what you're doing; `go generate -check`\n")
	buf.WriteString("// will then flag drift at CI time.\n")
	buf.WriteString("\n")
	fmt.Fprintf(&buf, "package %s\n\n", pkgName)

	// Collect unique imports. "containerist" is always needed for *Core.
	imports := []string{"containerist"}
	seen := map[string]bool{"containerist": true}
	for _, m := range mods {
		if !seen[m.ImportPath] {
			seen[m.ImportPath] = true
			imports = append(imports, m.ImportPath)
		}
	}
	sort.Strings(imports)

	buf.WriteString("import (\n")
	for _, imp := range imports {
		fmt.Fprintf(&buf, "\t%q\n", imp)
	}
	buf.WriteString(")\n\n")

	buf.WriteString("func wire(c *containerist.Core) {\n")
	for _, m := range mods {
		fmt.Fprintf(&buf, "\tc.RegisterMod(%q, %s.%s)\n", m.Name, m.PkgName, m.FuncName)
	}
	buf.WriteString("}\n")

	return format.Source(buf.Bytes())
}

func fatal(f string, args ...any) {
	fmt.Fprintf(os.Stderr, "wire-gen: "+f+"\n", args...)
	os.Exit(1)
}
