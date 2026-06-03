package containerist

import (
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"testing"
)

func TestResolvePlace_ExactBeatsWildcard(t *testing.T) {
	// Two patterns exist; the more specific one (no wildcards) wins.
	files := map[string]bool{
		"hello--world": true,
		"hello--*":     true,
		"*--world":     true,
		"*--*":         true,
	}
	exists := func(pat string) bool { return files[pat] }
	got := ResolvePlace([]string{"hello", "world"}, exists)
	if got != "hello--world" {
		t.Errorf("got %q, want hello--world", got)
	}
}

func TestResolvePlace_LeftSpecificBeatsRightSpecific(t *testing.T) {
	// On a tie in wildcard count, exact-earlier wins. So `hello--*`
	// (wildcard at position 1) beats `*--world` (wildcard at position 0).
	files := map[string]bool{
		"hello--*": true,
		"*--world": true,
	}
	exists := func(pat string) bool { return files[pat] }
	got := ResolvePlace([]string{"hello", "world"}, exists)
	if got != "hello--*" {
		t.Errorf("got %q, want hello--*", got)
	}
}

func TestResolvePlace_AllWildcardFallback(t *testing.T) {
	files := map[string]bool{"*--*": true}
	exists := func(pat string) bool { return files[pat] }
	got := ResolvePlace([]string{"anything", "goes"}, exists)
	if got != "*--*" {
		t.Errorf("got %q, want *--*", got)
	}
}

func TestResolvePlace_EmptyPartsSynthesizesIndex(t *testing.T) {
	files := map[string]bool{"index": true}
	exists := func(pat string) bool { return files[pat] }
	got := ResolvePlace(nil, exists)
	if got != "index" {
		t.Errorf("got %q, want index", got)
	}
}

func TestResolvePlace_NoMatch(t *testing.T) {
	exists := func(pat string) bool { return false }
	got := ResolvePlace([]string{"foo", "bar"}, exists)
	if got != "" {
		t.Errorf("got %q, want empty", got)
	}
}

func TestLoadPlace_RealFile(t *testing.T) {
	dir := t.TempDir()
	src := `CTN: place
@args: id = {{2}}
containers:
  - header
  - "note?id={{id}}"
`
	if err := os.WriteFile(filepath.Join(dir, "note--*.place"), []byte(src), 0644); err != nil {
		t.Fatalf("write: %v", err)
	}
	p, err := LoadPlace(dir, "note--*", []string{"note", "K260101A"})
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if p.Name != "note--*" {
		t.Errorf("Name = %q", p.Name)
	}
	if p.Args["id"] != "K260101A" {
		t.Errorf("@args[id] = %q", p.Args["id"])
	}
	containers := p.Regions[0].Containers
	if len(containers) != 2 || containers[0].Name != "header" || containers[1].Name != "note" {
		t.Errorf("containers: %+v", containers)
	}
}

func TestIsHeadless(t *testing.T) {
	t.Run("missing dir is headless", func(t *testing.T) {
		if !IsHeadless(filepath.Join(t.TempDir(), "nope")) {
			t.Error("missing dir should be headless")
		}
	})
	t.Run("empty dir is headless", func(t *testing.T) {
		if !IsHeadless(t.TempDir()) {
			t.Error("empty dir should be headless")
		}
	})
	t.Run("dir with non-.place files is headless", func(t *testing.T) {
		dir := t.TempDir()
		os.WriteFile(filepath.Join(dir, "README.md"), []byte{}, 0644)
		if !IsHeadless(dir) {
			t.Error("dir without .place files should be headless")
		}
	})
	t.Run("dir with a .place file is NOT headless", func(t *testing.T) {
		dir := t.TempDir()
		os.WriteFile(filepath.Join(dir, "index.place"), []byte{}, 0644)
		if IsHeadless(dir) {
			t.Error("dir with .place file should not be headless")
		}
	})
}

func TestSplitPath(t *testing.T) {
	cases := []struct {
		path, suffix string
		parts        []string
	}{
		{"/", "", nil},
		{"", "", nil},
		{"/foo", "", []string{"foo"}},
		{"/foo/bar", "", []string{"foo", "bar"}},
		{"/foo/bar.htmx", "htmx", []string{"foo", "bar"}},
		{"/notes/K260101A.ctn", "ctn", []string{"notes", "K260101A"}},
	}
	for _, tc := range cases {
		parts, suffix := SplitPath(tc.path)
		if !reflect.DeepEqual(parts, tc.parts) || suffix != tc.suffix {
			t.Errorf("SplitPath(%q) = (%v, %q), want (%v, %q)",
				tc.path, parts, suffix, tc.parts, tc.suffix)
		}
	}
}

func TestFilePlaceExists(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "foo.place"), []byte{}, 0644)
	os.WriteFile(filepath.Join(dir, "bar--*.place"), []byte{}, 0644)

	exists := FilePlaceExists(dir)
	cases := []struct {
		pat  string
		want bool
	}{
		{"foo", true},
		{"bar--*", true},
		{"nope", false},
	}
	for _, tc := range cases {
		if got := exists(tc.pat); got != tc.want {
			t.Errorf("exists(%q) = %v, want %v", tc.pat, got, tc.want)
		}
	}
}

// helper used elsewhere
func _sortStringsClone(in []string) []string {
	out := append([]string{}, in...)
	sort.Strings(out)
	return out
}
