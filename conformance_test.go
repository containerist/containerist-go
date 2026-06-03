package containerist

import (
	"reflect"
	"strings"
	"testing"
)

// CTN-SPEC §6 probe — one test per enumerated edge case.
//
// This file is a top-to-bottom conformance check against CTN-SPEC.md §6.1
// through §6.16, plus the §11 conformance requirements that aren't a §6
// case on their own (rejection-free input, line-ending normalization of
// bare \r). The file is deliberately mechanical — each test cites its
// spec section, states the input verbatim, and asserts the §6-expected
// output. When a new §6 case is added to the spec, it should land here
// the same day.
//
// The cases overlap somewhat with block_test.go (which has the
// quick-read examples); this file is the authoritative local probe.

// §6.1
func TestSpec_6_1_EmptyInput(t *testing.T) {
	if got := ParseCTN(""); len(got) != 0 {
		t.Fatalf("got %d blocks, want 0", len(got))
	}
}

// §6.2
func TestSpec_6_2_PlainText(t *testing.T) {
	got := ParseCTN("Hello, world")
	want := []Block{{Type: "standard", Fields: map[string]any{}, Body: "Hello, world"}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %#v, want %#v", got, want)
	}
}

// §6.3
func TestSpec_6_3_WhitespaceOnly(t *testing.T) {
	got := ParseCTN("   \n\n")
	want := []Block{{Type: "standard", Fields: map[string]any{}, Body: "   \n\n"}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %#v, want %#v", got, want)
	}
}

// §6.4
func TestSpec_6_4_EmptyFrontmatterWithBody(t *testing.T) {
	got := ParseCTN("CTN: standard\n---\nHello, world")
	want := []Block{{Type: "standard", Fields: map[string]any{}, Body: "Hello, world"}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %#v, want %#v", got, want)
	}
}

// §6.5
func TestSpec_6_5_FrontmatterAndBody(t *testing.T) {
	got := ParseCTN("CTN: standard\nclass: y05\n---\n## Title\n\nBody text.")
	want := []Block{{
		Type:   "standard",
		Fields: map[string]any{"class": "y05"},
		Body:   "## Title\n\nBody text.",
	}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %#v, want %#v", got, want)
	}
}

// §6.6
func TestSpec_6_6_NoSeparator(t *testing.T) {
	got := ParseCTN("CTN: redirect\nto: /new-home\nstatus: 302\n")
	want := []Block{{
		Type:   "redirect",
		Fields: map[string]any{"to": "/new-home", "status": "302"},
		Body:   "",
	}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %#v, want %#v", got, want)
	}
}

// §6.7
func TestSpec_6_7_NestedSequenceOfMappings(t *testing.T) {
	input := "CTN: items\n" +
		"class: flex\n" +
		"items:\n" +
		"  -\n" +
		"    title: \"Eine Raumstation retten\"\n" +
		"    url: https://example.com/post/1\n" +
		"    kicker: Anmut und Demut\n" +
		"  -\n" +
		"    title: \"Wabi-Sabi\"\n" +
		"    url: https://example.com/post/2\n" +
		"    kicker: Kopfzeiler\n"
	got := ParseCTN(input)
	want := []Block{{
		Type: "items",
		Fields: map[string]any{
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
		},
		Body: "",
	}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %#v, want %#v", got, want)
	}
}

// §6.8
func TestSpec_6_8_MultipleBlocks(t *testing.T) {
	input := "CTN: standard\nsection: intro\n---\nHello.\nCTN: standard\nsection: body\n---\nWorld."
	got := ParseCTN(input)
	want := []Block{
		{Type: "standard", Fields: map[string]any{"section": "intro"}, Body: "Hello."},
		{Type: "standard", Fields: map[string]any{"section": "body"}, Body: "World."},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %#v, want %#v", got, want)
	}
}

// §6.9
func TestSpec_6_9_TypeOnly(t *testing.T) {
	got := ParseCTN("CTN: done")
	want := []Block{{Type: "done", Fields: map[string]any{}, Body: ""}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %#v, want %#v", got, want)
	}
}

// §6.10
func TestSpec_6_10_DiscardedPrefix(t *testing.T) {
	got := ParseCTN("junk line\nCTN: standard\n---\nbody")
	want := []Block{{Type: "standard", Fields: map[string]any{}, Body: "body"}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %#v, want %#v", got, want)
	}
}

// §6.11
func TestSpec_6_11_QuotedStringsWithColons(t *testing.T) {
	input := "CTN: link\n" +
		"url: \"https://example.com/path?q=a:b&r=c\"\n" +
		"text: \"Colons: yes, quotes: \\\"also\\\"\"\n" +
		"---\n"
	got := ParseCTN(input)
	want := []Block{{
		Type: "link",
		Fields: map[string]any{
			"url":  "https://example.com/path?q=a:b&r=c",
			"text": "Colons: yes, quotes: \"also\"",
		},
		Body: "",
	}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %#v, want %#v", got, want)
	}
}

// §6.12
func TestSpec_6_12_YAMLComment(t *testing.T) {
	got := ParseCTN("CTN: standard\n# This is a YAML comment\nkey: value\n---\nbody")
	want := []Block{{
		Type:   "standard",
		Fields: map[string]any{"key": "value"},
		Body:   "body",
	}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %#v, want %#v", got, want)
	}
}

// §6.13
func TestSpec_6_13_SeparatorWithWhitespace(t *testing.T) {
	got := ParseCTN("CTN: x\n  ---  \nbody-text")
	want := []Block{{Type: "x", Fields: map[string]any{}, Body: "body-text"}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %#v, want %#v", got, want)
	}
}

// §6.14
func TestSpec_6_14_CRLF(t *testing.T) {
	got := ParseCTN("CTN: x\r\nkey: value\r\n---\r\nbody\r\n")
	want := []Block{{
		Type:   "x",
		Fields: map[string]any{"key": "value"},
		Body:   "body",
	}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %#v, want %#v", got, want)
	}
}

// §6.15
func TestSpec_6_15_MalformedYAML(t *testing.T) {
	// Unterminated quoted string in the YAML region. Parser must not crash;
	// output is one block with type preserved, fields carrying the
	// _yaml_error sentinel, and body zeroed.
	got := ParseCTN("CTN: x\nkey: \"unterminated\n---\nbody")
	if len(got) != 1 {
		t.Fatalf("got %d blocks, want 1", len(got))
	}
	if got[0].Type != "x" {
		t.Fatalf("type: got %q, want %q", got[0].Type, "x")
	}
	m, ok := got[0].Fields.(map[string]any)
	if !ok {
		t.Fatalf("fields not a map: %#v", got[0].Fields)
	}
	msg, ok := m["_yaml_error"]
	if !ok {
		t.Fatalf("missing _yaml_error sentinel; fields=%#v", m)
	}
	if s, ok := msg.(string); !ok || s == "" {
		t.Fatalf("_yaml_error not a non-empty string: %#v", msg)
	}
	if got[0].Body != "" {
		t.Fatalf("body should be empty on YAML error, got %q", got[0].Body)
	}
}

// §6.16
func TestSpec_6_16_FlowStyle(t *testing.T) {
	input := "CTN: x\ntags: [alpha, beta, gamma]\nmeta: {author: ada, year: \"2026\"}\n---\n"
	got := ParseCTN(input)
	want := []Block{{
		Type: "x",
		Fields: map[string]any{
			"tags": []any{"alpha", "beta", "gamma"},
			"meta": map[string]any{"author": "ada", "year": "2026"},
		},
		Body: "",
	}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %#v, want %#v", got, want)
	}
}

// §4.3 — bare \r normalization (complement to §6.14's CRLF).
func TestSpec_4_3_BareCR(t *testing.T) {
	got := ParseCTN("CTN: x\rkey: value\r---\rbody\r")
	want := []Block{{
		Type:   "x",
		Fields: map[string]any{"key": "value"},
		Body:   "body",
	}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %#v, want %#v", got, want)
	}
}

// §8.2 — failsafe schema: numbers, booleans, nulls, dates stay strings.
func TestSpec_8_2_FailsafeSchema(t *testing.T) {
	input := "CTN: x\n" +
		"num: 42\n" +
		"float: 3.14\n" +
		"bool: true\n" +
		"nope: false\n" +
		"nothing: null\n" +
		"tilde: ~\n" +
		"date: 2026-01-04\n" +
		"datetime: 2026-01-04 10:12:51\n" +
		"ynorway: NO\n" +
		"---\n"
	got := ParseCTN(input)
	fields := got[0].Fields.(map[string]any)
	for _, kv := range [][2]string{
		{"num", "42"}, {"float", "3.14"},
		{"bool", "true"}, {"nope", "false"},
		{"nothing", "null"}, {"tilde", "~"},
		{"date", "2026-01-04"}, {"datetime", "2026-01-04 10:12:51"},
		{"ynorway", "NO"},
	} {
		got, want := fields[kv[0]], kv[1]
		if got != want {
			t.Errorf("%s: got %#v (%T), want %q (string)", kv[0], got, got, want)
		}
	}
}

// §11.3 — rejection-free: no input, however pathological, panics or
// errors out at the framing layer. Every byte stream produces a block
// list. This is a fuzz-lite — a handful of pathological inputs run
// through the parser; we only check that it returns.
func TestSpec_11_3_RejectionFree(t *testing.T) {
	cases := []string{
		"",
		"\n",
		"\r",
		"\r\n",
		"CTN:",
		"CTN:\n",
		"CTN:\n---\n",
		"CTN:\n---\n---\n",
		"CTN: x\nCTN: y\nCTN: z\n",
		"---",
		"---\n---\n---\n",
		"CTN: x\n" + strings.Repeat("a", 10_000),
		string([]byte{0x00, 0x01, 0x02, 0x03}),
		"CTN: x\nkey: [unclosed",
	}
	for i, in := range cases {
		func() {
			defer func() {
				if r := recover(); r != nil {
					t.Errorf("case %d panicked: %v", i, r)
				}
			}()
			_ = ParseCTN(in)
		}()
	}
}
