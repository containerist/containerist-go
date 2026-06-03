package containerist

import (
	"reflect"
	"testing"
)

// Tests driven by CTN-SPEC.md §6 edge cases (see docs/CTN-SPEC.md).
// Each test names the spec section it exercises. These are the seed
// for a cross-implementation conformance suite maintained in the
// Containerist meta repo.

func TestParseCTN_Empty(t *testing.T) {
	// §6.1: empty input → no blocks.
	if got := ParseCTN(""); len(got) != 0 {
		t.Fatalf("got %d blocks, want 0", len(got))
	}
}

func TestParseCTN_Implicit(t *testing.T) {
	// §6.2: plain text without "CTN:" → one "standard" block.
	got := ParseCTN("Hello, world")
	want := []Block{{Type: "standard", Fields: map[string]any{}, Body: "Hello, world"}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %#v, want %#v", got, want)
	}
}

func TestParseCTN_FlatFrontmatter(t *testing.T) {
	// §6.5: single block with frontmatter + body.
	got := ParseCTN("CTN: standard\nclass: y05\n---\n## Title")
	want := []Block{{
		Type:   "standard",
		Fields: map[string]any{"class": "y05"},
		Body:   "## Title",
	}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %#v, want %#v", got, want)
	}
}

func TestParseCTN_NoSeparator(t *testing.T) {
	// §6.6: frontmatter only, no "---" → body is empty, fields carry
	// everything.
	got := ParseCTN("CTN: redirect\nto: /new-home\nstatus: 302\n")
	wantFields := map[string]any{"to": "/new-home", "status": "302"}
	if got[0].Type != "redirect" || got[0].Body != "" {
		t.Fatalf("type/body wrong: %#v", got[0])
	}
	if !reflect.DeepEqual(got[0].Fields, wantFields) {
		t.Fatalf("fields: got %#v, want %#v", got[0].Fields, wantFields)
	}
}

func TestParseCTN_NestedSequence(t *testing.T) {
	// §6.7: nested sequence of mappings — the test that distinguishes
	// real YAML parsing from flat-scalar approximation.
	input := `CTN: items
class: flex
items:
  -
    title: "Eine Raumstation retten"
    url: https://example.com/post/1
    kicker: Anmut und Demut
  -
    title: "Wabi-Sabi"
    url: https://example.com/post/2
    kicker: Kopfzeiler
`
	got := ParseCTN(input)
	if len(got) != 1 || got[0].Type != "items" {
		t.Fatalf("structure wrong: %#v", got)
	}
	want := map[string]any{
		"class": "flex",
		"items": []any{
			map[string]any{
				"title":  "Eine Raumstation retten",
				"url":    "https://example.com/post/1",
				"kicker": "Anmut und Demut",
			},
			map[string]any{
				"title":  "Wabi-Sabi",
				"url":    "https://example.com/post/2",
				"kicker": "Kopfzeiler",
			},
		},
	}
	if !reflect.DeepEqual(got[0].Fields, want) {
		t.Fatalf("fields: got %#v, want %#v", got[0].Fields, want)
	}
}

func TestParseCTN_FailsafeSchema(t *testing.T) {
	// §8.2: every scalar stays a string under the failsafe schema.
	// Numbers, booleans, and dates do NOT coerce.
	got := ParseCTN("CTN: x\nstatus: 302\nactive: true\npub: 2026-01-04\n---\n")
	want := map[string]any{
		"status": "302",
		"active": "true",
		"pub":    "2026-01-04",
	}
	if !reflect.DeepEqual(got[0].Fields, want) {
		t.Fatalf("got %#v, want %#v", got[0].Fields, want)
	}
}

func TestParseCTN_CRLF(t *testing.T) {
	// §4.3: CRLF normalizes to LF.
	got := ParseCTN("CTN: x\r\nkey: value\r\n---\r\nbody\r\n")
	if got[0].Body != "body" {
		t.Fatalf("body: got %q, want %q", got[0].Body, "body")
	}
	if got[0].Fields.(map[string]any)["key"] != "value" {
		t.Fatalf("CRLF did not normalize")
	}
}

func TestParseCTN_Multiple(t *testing.T) {
	// §6.8: multiple blocks concatenated.
	got := ParseCTN("CTN: standard\n---\nFirst.\nCTN: standard\n---\nSecond.\n")
	if len(got) != 2 {
		t.Fatalf("got %d blocks, want 2", len(got))
	}
	if got[0].Body != "First." || got[1].Body != "Second." {
		t.Fatalf("bodies: %#v", got)
	}
}

// Core API smoke test — registration + dispatch.
func TestCore_CtnDispatch(t *testing.T) {
	c := New()
	c.RegisterMod("hello", func(c *Core, args map[string]any) string {
		return "CTN: standard\n---\nHello, " + args["name"].(string)
	})
	out := c.Ctn("hello", map[string]any{"name": "world"})
	if out != "CTN: standard\n---\nHello, world" {
		t.Fatalf("got %q", out)
	}
}

func TestCore_CtnModFirst(t *testing.T) {
	// Pillar 7: mod wins over static container with the same name.
	c := New()
	c.RegisterMod("shared", func(c *Core, args map[string]any) string { return "from-mod" })
	c.RegisterContainer("shared", func() (string, error) { return "from-static", nil })
	out := c.Ctn("shared", nil)
	if out != "from-mod" {
		t.Fatalf("got %q, want %q (mod should win)", out, "from-mod")
	}
}

func TestCore_Ctn_NotFound_EmitsErrorBlock(t *testing.T) {
	c := New()
	out := c.Ctn("nope", nil)
	if !IsErrorCTN(out) {
		t.Fatalf("missing id should return CTN: error block, got %q", out)
	}
}

func TestCore_Ctn_Panic_RecoveredAsErrorBlock(t *testing.T) {
	c := New()
	c.RegisterMod("boom", func(*Core, map[string]any) string { panic("oh no") })
	out := c.Ctn("boom", nil)
	if !IsErrorCTN(out) {
		t.Fatalf("panic should be recovered into CTN: error, got %q", out)
	}
}

func TestCore_Ctn_AmbiguousStem(t *testing.T) {
	c := New()
	c.RegisterContainer("a/shared", func() (string, error) { return "from-a", nil })
	c.RegisterContainer("b/shared", func() (string, error) { return "from-b", nil })
	out := c.Ctn("shared", nil)
	if !IsErrorCTN(out) {
		t.Fatalf("ambiguous stem should return CTN: error, got %q", out)
	}
}
