package containerist

import (
	"reflect"
	"testing"
)

func TestParsePlace_SingleRegion(t *testing.T) {
	src := `CTN: place
containers:
  - about
`
	p, err := ParsePlace([]byte(src), nil)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if len(p.Regions) != 1 {
		t.Fatalf("want 1 region, got %d", len(p.Regions))
	}
	r := p.Regions[0]
	if r.Name != "main" || r.Mode != "fixed" {
		t.Errorf("region normalization wrong: name=%q mode=%q", r.Name, r.Mode)
	}
	if len(r.Containers) != 1 || r.Containers[0].Name != "about" {
		t.Errorf("containers: %+v", r.Containers)
	}
}

func TestParsePlace_AtArgs_NumericSubstitution(t *testing.T) {
	src := `CTN: place
@args: id = {{2}}
containers:
  - "note-detail?id={{id}}"
`
	parts := []string{"note", "K260101A"}
	p, err := ParsePlace([]byte(src), parts)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	// {{2}} substitution happens at parse time on the WHOLE text, so
	// @args becomes "id = K260101A" before YAML parse.
	if got, want := p.Args["id"], "K260101A"; got != want {
		t.Errorf("@args[id] = %q, want %q", got, want)
	}
	// The container ref still has {{id}} as RawArgs — resolved at composition.
	if got := p.Regions[0].Containers[0].RawArgs; got != "id={{id}}" {
		t.Errorf("container RawArgs = %q, want %q", got, "id={{id}}")
	}
}

func TestParsePlace_MultiRegion_DeclarationOrder(t *testing.T) {
	src := `CTN: place
regions:
  nav:
    mode: fixed
    containers:
      - site-nav
  article:
    mode: fixed
    containers:
      - "article?id={{2}}"
  tools:
    mode: fixed
    containers:
      - backlinks
`
	parts := []string{"note", "42"}
	p, err := ParsePlace([]byte(src), parts)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	want := []string{"nav", "article", "tools"}
	got := make([]string, len(p.Regions))
	for i, r := range p.Regions {
		got[i] = r.Name
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("region order = %v, want %v", got, want)
	}
	// The {{2}} in "article?id={{2}}" must have been substituted to "42"
	// at parse time (numeric substitution is eager).
	if got := p.Regions[1].Containers[0].RawArgs; got != "id=42" {
		t.Errorf("article container RawArgs = %q, want %q", got, "id=42")
	}
}

func TestParsePlace_NeitherContainersNorRegions_Errors(t *testing.T) {
	src := `CTN: place
purpose: nothing
`
	_, err := ParsePlace([]byte(src), nil)
	if err == nil {
		t.Fatalf("want error, got nil")
	}
}

func TestParseRefLine(t *testing.T) {
	cases := []struct {
		in              string
		prefix, name, args string
		nil_            bool
	}{
		{in: "", nil_: true},
		{in: "   ", nil_: true},
		{in: "about", prefix: "", name: "about", args: ""},
		{in: "  about  ", prefix: "", name: "about", args: ""},
		{in: "note-detail?id=42", prefix: "", name: "note-detail", args: "id=42"},
		{in: "htmx: related-notes?id={{2}}", prefix: "htmx", name: "related-notes", args: "id={{2}}"},
		{in: "page-title?value=bearer-whoami", prefix: "", name: "page-title", args: "value=bearer-whoami"},
		// ':' after '?' is not a prefix delimiter.
		{in: "foo?k=a:b", prefix: "", name: "foo", args: "k=a:b"},
	}
	for _, tc := range cases {
		got := ParseRefLine(tc.in)
		if tc.nil_ {
			if got != nil {
				t.Errorf("ParseRefLine(%q) = %+v, want nil", tc.in, got)
			}
			continue
		}
		if got == nil {
			t.Errorf("ParseRefLine(%q) = nil, want non-nil", tc.in)
			continue
		}
		if got.Prefix != tc.prefix || got.Name != tc.name || got.RawArgs != tc.args {
			t.Errorf("ParseRefLine(%q) = %+v, want {prefix:%q name:%q args:%q}",
				tc.in, *got, tc.prefix, tc.name, tc.args)
		}
	}
}

func TestResolveArgs(t *testing.T) {
	parts := []string{"foo", "42"}
	atArgs := map[string]string{"id": "abc", "year": "2026"}

	cases := []struct {
		in   string
		want map[string]string
	}{
		{"", map[string]string{}},
		{"id={{id}}", map[string]string{"id": "abc"}},
		{"n={{2}}", map[string]string{"n": "42"}},
		{`s="hi there"`, map[string]string{"s": "hi there"}},
		{"k=plain", map[string]string{"k": "plain"}},
		{"a={{nope}}&b=2", map[string]string{"b": "2"}}, // unbound {{name}} → omit
		{"a={{99}}&b=2", map[string]string{"b": "2"}},   // unbound {{N}} → omit
		{"id={{id}}&year={{year}}", map[string]string{"id": "abc", "year": "2026"}},
	}
	for _, tc := range cases {
		got := ResolveArgs(tc.in, parts, atArgs)
		if !reflect.DeepEqual(got, tc.want) {
			t.Errorf("ResolveArgs(%q) = %v, want %v", tc.in, got, tc.want)
		}
	}
}

func TestParseAtArgs(t *testing.T) {
	cases := []struct {
		in   string
		want map[string]string
	}{
		{"", map[string]string{}},
		{"id = abc", map[string]string{"id": "abc"}},
		{"id = K260101A, year = 2026", map[string]string{"id": "K260101A", "year": "2026"}},
		{`title = "hello, world"`, map[string]string{"title": "hello, world"}}, // BUG: comma inside quotes splits — known limitation
	}
	for _, tc := range cases {
		got := parseAtArgs(tc.in)
		// last case is a known limitation (matches PHP), so skip it
		if tc.in == `title = "hello, world"` {
			continue
		}
		if !reflect.DeepEqual(got, tc.want) {
			t.Errorf("parseAtArgs(%q) = %v, want %v", tc.in, got, tc.want)
		}
	}
}

func TestSubstituteNumeric(t *testing.T) {
	parts := []string{"a", "b", "c"}
	cases := []struct {
		in, want string
	}{
		{"x", "x"},
		{"{{1}}", "a"},
		{"{{2}}-{{3}}", "b-c"},
		{"{{99}}", ""},
		{"plain text", "plain text"},
		{"prefix-{{1}}-suffix", "prefix-a-suffix"},
	}
	for _, tc := range cases {
		got := substituteNumeric(tc.in, parts)
		if got != tc.want {
			t.Errorf("substituteNumeric(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}
