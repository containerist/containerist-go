package containerist

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"
)

// Place is one parsed .place file (PLACE-SPEC 1.0).
//
// Single-region "fixed" places (top-level `containers:` key) are
// normalized into one Region named "main" with mode "fixed", so the
// composition layer treats both shapes identically.
//
// @args are resolved at parse time (URL parts {{N}} → string values).
// Per-line container-ref args remain as raw strings and are resolved at
// composition time, when both URL parts and @args bindings are known.
type Place struct {
	// Name is the place pattern (e.g. "article--*"), set by the loader.
	Name string

	// Args is the @args binding map, with {{N}} URL-part references
	// already substituted against the URL parts passed to ParsePlace.
	Args map[string]string

	// Regions in declaration order. Always non-empty for a valid place.
	Regions []Region

	// Raw is the full parsed YAML map. Useful for accessing optional
	// keys (PLACE, dispatcher, purpose, @federation) that the floor
	// renderer ignores but a future renderer might consume.
	Raw map[string]any
}

// Region is one named region within a place.
type Region struct {
	Name       string
	Mode       string // "fixed" (only supported at the 5.x floor)
	Containers []ContainerRef
}

// ContainerRef is one entry in a region's container list.
//
// RawArgs holds the literal "k=v&k=v" string from after the '?' in the
// ref line, *not yet resolved*. Call ResolveArgs at composition time
// with the URL parts and @args bindings to produce a name→value map.
type ContainerRef struct {
	Prefix  string // e.g. "htmx" — the part before ':' if present
	Name    string // container/mod name
	RawArgs string // un-resolved per-line args string ("" if none)
}

// ParsePlace parses a .place file's bytes into a Place.
//
// parts are the URL parts (1-indexed in the {{N}} grammar) that drive
// {{N}} substitution applied to the raw text before YAML parsing.
//
// Returns an error only on YAML parse failure or structural problems
// (e.g. neither `containers:` nor `regions:` present). Other anomalies
// surface as empty values for the caller to interpret.
func ParsePlace(raw []byte, parts []string) (Place, error) {
	// Step 1: {{N}} substitution on the raw text (1-indexed, like PHP).
	substituted := substituteNumeric(string(raw), parts)

	// Step 2: pre-process @args:  → "@args": so YAML 1.2 accepts it.
	// yaml.v3 actually accepts unquoted leading-@ tokens in most cases,
	// but the safer rewrite keeps parity with PHP's place_loader.
	atArgsRewrite := regexp.MustCompile(`(?m)^@args:`)
	forYAML := atArgsRewrite.ReplaceAllString(substituted, `"@args":`)

	// Step 3: YAML-parse the full document.
	var root map[string]any
	if err := yaml.Unmarshal([]byte(forYAML), &root); err != nil {
		return Place{}, fmt.Errorf("place: yaml parse: %w", err)
	}
	if root == nil {
		root = map[string]any{}
	}

	p := Place{Raw: root}

	// Step 4: extract and parse @args.
	if v, ok := root["@args"].(string); ok {
		p.Args = parseAtArgs(v)
	} else {
		p.Args = map[string]string{}
	}

	// Step 5: extract regions or containers.
	if regions, ok := root["regions"].(map[string]any); ok {
		// Multi-region form. Note: YAML maps don't preserve order in Go's
		// generic decode; we need order for regions. Re-parse with yaml.Node
		// to get declaration order.
		rs, err := parseRegionsOrdered(forYAML)
		if err != nil {
			return Place{}, fmt.Errorf("place: regions: %w", err)
		}
		p.Regions = rs
		_ = regions
	} else if containers, ok := root["containers"].([]any); ok {
		// Single-region form: normalize into one Region named "main".
		refs, err := parseContainerList(containers)
		if err != nil {
			return Place{}, fmt.Errorf("place: containers: %w", err)
		}
		p.Regions = []Region{{Name: "main", Mode: "fixed", Containers: refs}}
	} else if _, ok := root["columns"].([]any); ok {
		// Column-chain form (SPA cascade): the place declares an ordered
		// list of stack refs under `columns:` instead of composing
		// regions. Regions stay empty; the renderer reads columns from Raw.
	} else {
		return Place{}, fmt.Errorf("place: none of `regions:`, `containers:`, or `columns:` present")
	}

	return p, nil
}

// parseRegionsOrdered re-parses the YAML using yaml.Node to preserve
// region declaration order, since map[string]any decode does not.
func parseRegionsOrdered(forYAML string) ([]Region, error) {
	var doc yaml.Node
	if err := yaml.Unmarshal([]byte(forYAML), &doc); err != nil {
		return nil, err
	}
	if doc.Kind != yaml.DocumentNode || len(doc.Content) == 0 {
		return nil, fmt.Errorf("empty document")
	}
	rootNode := doc.Content[0]
	if rootNode.Kind != yaml.MappingNode {
		return nil, fmt.Errorf("root is not a mapping")
	}
	// Find the "regions" mapping node.
	var regionsNode *yaml.Node
	for i := 0; i+1 < len(rootNode.Content); i += 2 {
		if rootNode.Content[i].Value == "regions" {
			regionsNode = rootNode.Content[i+1]
			break
		}
	}
	if regionsNode == nil || regionsNode.Kind != yaml.MappingNode {
		return nil, fmt.Errorf("regions is not a mapping")
	}

	var out []Region
	for i := 0; i+1 < len(regionsNode.Content); i += 2 {
		nameNode := regionsNode.Content[i]
		bodyNode := regionsNode.Content[i+1]
		if bodyNode.Kind != yaml.MappingNode {
			continue
		}
		r := Region{Name: nameNode.Value, Mode: "fixed"}
		for j := 0; j+1 < len(bodyNode.Content); j += 2 {
			k := bodyNode.Content[j].Value
			v := bodyNode.Content[j+1]
			switch k {
			case "mode":
				r.Mode = v.Value
			case "containers":
				// Decode this sub-node generically.
				var listVal []any
				_ = v.Decode(&listVal)
				refs, err := parseContainerList(listVal)
				if err != nil {
					return nil, fmt.Errorf("region %q: %w", r.Name, err)
				}
				r.Containers = refs
			}
		}
		out = append(out, r)
	}
	return out, nil
}

// parseContainerList parses a generic YAML sequence into ContainerRefs.
// Each element MUST be a string (the ref line). Non-string elements
// produce an error.
func parseContainerList(seq []any) ([]ContainerRef, error) {
	out := make([]ContainerRef, 0, len(seq))
	for i, e := range seq {
		s, ok := e.(string)
		if !ok {
			return nil, fmt.Errorf("container list entry %d: expected string, got %T", i, e)
		}
		ref := ParseRefLine(s)
		if ref == nil {
			continue // empty / malformed lines are dropped
		}
		out = append(out, *ref)
	}
	return out, nil
}

// ParseRefLine splits a container reference line into prefix, name,
// raw args string. Returns nil if the line resolves to an empty name.
//
// Grammar (PLACE-SPEC §8.2, lifted from STACK-SPEC §7.2):
//   - prefix (optional): the token before the first ':' — ONLY if that
//     ':' appears before any '?'.
//   - name (required): the identifier between prefix delim and '?'.
//   - args (optional): the substring after the first '?' (without the '?').
//
// Examples:
//
//	"page-header"                  → {prefix:"", name:"page-header", args:""}
//	"note-detail?id={{id}}"        → {prefix:"", name:"note-detail", args:"id={{id}}"}
//	"htmx: related-notes?id={{2}}" → {prefix:"htmx", name:"related-notes", args:"id={{2}}"}
//	"http://example.com/feed.ctn"  → {prefix:"http", name:"//example.com/feed.ctn", args:""}
//	  (federation refs — the prefix-vs-name split is the same; the floor
//	   renderer just ignores these.)
func ParseRefLine(line string) *ContainerRef {
	line = strings.TrimSpace(line)
	if line == "" {
		return nil
	}
	q := strings.Index(line, "?")
	c := strings.Index(line, ":")

	prefix := ""
	rest := line

	if c != -1 && (q == -1 || c < q) {
		prefix = strings.TrimSpace(line[:c])
		rest = strings.TrimLeft(line[c+1:], " \t")
	}

	q2 := strings.Index(rest, "?")
	var name, args string
	if q2 == -1 {
		name = strings.TrimSpace(rest)
	} else {
		name = strings.TrimSpace(rest[:q2])
		args = rest[q2+1:]
	}

	if name == "" {
		return nil
	}
	return &ContainerRef{Prefix: prefix, Name: name, RawArgs: args}
}

// ResolveArgs resolves a per-line container-ref args string into a
// name→value map. References that can't be bound are silently omitted
// (PLACE-SPEC §8.3.1).
//
//   - "k={{N}}"   binds k to parts[N-1] when N is in range.
//   - "k={{name}}" binds k to atArgs[name] when present.
//   - `k="literal"` or `k='literal'` binds k to the unquoted literal.
//   - "k=bareword" binds k to the bareword literally.
func ResolveArgs(argsStr string, parts []string, atArgs map[string]string) map[string]string {
	out := map[string]string{}
	if argsStr == "" {
		return out
	}
	for _, pair := range strings.Split(argsStr, "&") {
		if pair == "" {
			continue
		}
		eq := strings.Index(pair, "=")
		if eq == -1 {
			continue
		}
		key := strings.TrimSpace(pair[:eq])
		if key == "" {
			continue
		}
		raw := pair[eq+1:]
		if v, ok := resolveSpec(raw, parts, atArgs); ok {
			out[key] = v
		}
	}
	return out
}

// resolveSpec resolves a single value spec into a string.
// Returns (value, true) if bound; (_, false) if a reference is unbound.
func resolveSpec(spec string, parts []string, atArgs map[string]string) (string, bool) {
	s := strings.TrimSpace(spec)
	if m := numericRefRE.FindStringSubmatch(s); m != nil {
		idx, _ := strconv.Atoi(m[1])
		if idx >= 1 && idx <= len(parts) {
			return parts[idx-1], true
		}
		return "", false
	}
	if m := namedRefRE.FindStringSubmatch(s); m != nil {
		if v, ok := atArgs[m[1]]; ok {
			return v, true
		}
		return "", false
	}
	if len(s) >= 2 {
		first, last := s[0], s[len(s)-1]
		if (first == '"' && last == '"') || (first == '\'' && last == '\'') {
			return s[1 : len(s)-1], true
		}
	}
	// Bareword: return as-is (including empty after `k=`).
	return spec, true
}

// substituteNumeric replaces {{N}} (1-indexed) with parts[N-1], or with
// empty string when N is out of range. Mirrors PHP place_load step 1.
func substituteNumeric(s string, parts []string) string {
	return numericTemplateRE.ReplaceAllStringFunc(s, func(m string) string {
		sub := numericTemplateRE.FindStringSubmatch(m)
		n, _ := strconv.Atoi(sub[1])
		if n >= 1 && n <= len(parts) {
			return parts[n-1]
		}
		return ""
	})
}

// parseAtArgs parses the @args value string "k = v, k = v" into a map.
//
//	"id = K260101A, year = 2026" → {"id": "K260101A", "year": "2026"}
//
// Surrounding double quotes are stripped from values.
func parseAtArgs(s string) map[string]string {
	out := map[string]string{}
	if strings.TrimSpace(s) == "" {
		return out
	}
	for _, pair := range strings.Split(s, ",") {
		eq := strings.Index(pair, "=")
		if eq == -1 {
			continue
		}
		k := strings.TrimSpace(pair[:eq])
		if k == "" {
			continue
		}
		v := strings.TrimSpace(pair[eq+1:])
		if len(v) >= 2 && v[0] == '"' && v[len(v)-1] == '"' {
			v = v[1 : len(v)-1]
		}
		out[k] = v
	}
	return out
}

var (
	numericRefRE      = regexp.MustCompile(`^\{\{\s*(\d+)\s*\}\}$`)
	namedRefRE        = regexp.MustCompile(`^\{\{\s*([A-Za-z_][A-Za-z0-9_-]*)\s*\}\}$`)
	numericTemplateRE = regexp.MustCompile(`\{\{(\d+)\}\}`)
)
