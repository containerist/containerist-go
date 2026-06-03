package html

import (
	"strings"
	"testing"

	"containerist"
)

func TestRenderPlace_SingleRegion_NoWrapper(t *testing.T) {
	c := containerist.New()
	c.RegisterMod("greet", func(_ *containerist.Core, args map[string]any) string {
		return "CTN: greeting\nwho: " + args["who"].(string) + "\n---\nHello\n"
	})

	p, err := containerist.ParsePlace([]byte(`CTN: place
@args: who = {{1}}
containers:
  - "greet?who={{who}}"
`), []string{"alice"})
	if err != nil {
		t.Fatalf("parse: %v", err)
	}

	r := New(MapSkinLoader(map[string]string{
		"greeting": `<p>{{body}}, {{who}}!</p>`,
	}))
	resp := r.RenderPlace(c, p, []string{"alice"}, nil)

	if resp.Status != 200 {
		t.Errorf("status = %d", resp.Status)
	}
	// Single-region: no <div data-region="..."> wrapper.
	if strings.Contains(resp.Body, "data-region") {
		t.Errorf("single-region should not wrap, got: %s", resp.Body)
	}
	if !strings.Contains(resp.Body, "<p>Hello, alice!</p>") {
		t.Errorf("body missing expected render: %s", resp.Body)
	}
}

func TestRenderPlace_MultiRegion_WithWrappers(t *testing.T) {
	c := containerist.New()
	c.RegisterMod("hello", func(_ *containerist.Core, _ map[string]any) string {
		return "CTN: greeting\n---\nHi\n"
	})

	src := `CTN: place
regions:
  nav:
    mode: fixed
    containers:
      - hello
  body:
    mode: fixed
    containers:
      - hello
`
	p, err := containerist.ParsePlace([]byte(src), nil)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}

	r := New(MapSkinLoader(map[string]string{
		"greeting": `<span>{{body}}</span>`,
	}))
	resp := r.RenderPlace(c, p, nil, nil)

	if !strings.Contains(resp.Body, `<div data-region="nav">`) {
		t.Errorf("missing nav wrapper: %s", resp.Body)
	}
	if !strings.Contains(resp.Body, `<div data-region="body">`) {
		t.Errorf("missing body wrapper: %s", resp.Body)
	}
	// Regions must appear in declaration order.
	navIdx := strings.Index(resp.Body, `data-region="nav"`)
	bodyIdx := strings.Index(resp.Body, `data-region="body"`)
	if navIdx == -1 || bodyIdx == -1 || navIdx >= bodyIdx {
		t.Errorf("region order wrong: %s", resp.Body)
	}
}

func TestRenderPlace_ErrorBlock_SetsStatus(t *testing.T) {
	c := containerist.New()
	c.RegisterMod("boom", func(_ *containerist.Core, _ map[string]any) string {
		return "CTN: error\ncode: 404\nmessage: not found\n---\n"
	})

	p, _ := containerist.ParsePlace([]byte("CTN: place\ncontainers:\n  - boom\n"), nil)
	r := New(MapSkinLoader(map[string]string{
		"error": `<h1>Error {{code}}: {{message}}</h1>`,
	}))
	resp := r.RenderPlace(c, p, nil, nil)

	if resp.Status != 404 {
		t.Errorf("status = %d, want 404", resp.Status)
	}
	if !strings.Contains(resp.Body, "Error 404: not found") {
		t.Errorf("error body: %s", resp.Body)
	}
}

func TestRenderPlace_UnregisteredContainer_ErrorInline(t *testing.T) {
	c := containerist.New()
	p, _ := containerist.ParsePlace([]byte("CTN: place\ncontainers:\n  - nope\n"), nil)
	r := New(MapSkinLoader(map[string]string{}))
	resp := r.RenderPlace(c, p, nil, nil)

	// Unknown type "error" emits the placeholder (no error skin in this test).
	if !strings.Contains(resp.Body, "no skin for type") {
		t.Errorf("expected unknown-skin placeholder, got: %s", resp.Body)
	}
}

func TestRenderPlace_NoSkin_Placeholder(t *testing.T) {
	c := containerist.New()
	c.RegisterMod("emit", func(_ *containerist.Core, _ map[string]any) string {
		return "CTN: nosuchtype\n---\nbody-text\n"
	})
	p, _ := containerist.ParsePlace([]byte("CTN: place\ncontainers:\n  - emit\n"), nil)
	r := New(MapSkinLoader(map[string]string{}))
	resp := r.RenderPlace(c, p, nil, nil)

	if !strings.Contains(resp.Body, "no skin for type") {
		t.Errorf("expected placeholder, got: %s", resp.Body)
	}
	if !strings.Contains(resp.Body, "body-text") {
		t.Errorf("placeholder should include raw body, got: %s", resp.Body)
	}
}

func TestRenderPlace_HtmxPrefix_PlaceholderComment(t *testing.T) {
	c := containerist.New()
	src := `CTN: place
containers:
  - "htmx: deferred-feed"
`
	p, _ := containerist.ParsePlace([]byte(src), nil)
	r := New(MapSkinLoader(nil))
	resp := r.RenderPlace(c, p, nil, nil)

	if !strings.Contains(resp.Body, "htmx ref (deferred)") {
		t.Errorf("expected htmx placeholder, got: %s", resp.Body)
	}
}
