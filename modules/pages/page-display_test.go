package pages

import (
	"strings"
	"testing"

	"containerist"
)

// Stub not-found so PageDisplay's sub-dispatch target is present
// without pulling in the demo package.
func stubNotFound(_ *containerist.Core, args map[string]any) string {
	r, _ := args["resource"].(string)
	return "CTN: error\ncode: 404\nmessage: " + r + " not found\n"
}

// constContainer returns a loader that yields body verbatim.
func constContainer(body string) func() (string, error) {
	return func() (string, error) { return body, nil }
}

func TestPageDisplay_Existing(t *testing.T) {
	c := containerist.New()
	c.RegisterMod("not-found", stubNotFound)
	c.RegisterMod("page-display", PageDisplay)
	c.RegisterContainer("pages/first-page", constContainer("CTN: standard\n---\nhello from page"))

	out := c.Ctn("page-display", map[string]any{"page": "first-page"})
	if !strings.Contains(out, "hello from page") {
		t.Fatalf("got %q, want container body", out)
	}
}

func TestPageDisplay_Missing(t *testing.T) {
	c := containerist.New()
	c.RegisterMod("not-found", stubNotFound)
	c.RegisterMod("page-display", PageDisplay)

	out := c.Ctn("page-display", map[string]any{"page": "no-such-page"})
	if !strings.Contains(out, "CTN: error") {
		t.Fatalf("missing page should emit CTN: error; got %q", out)
	}
	if !strings.Contains(out, "page not found") {
		t.Fatalf("not-found message absent; got %q", out)
	}
}

func TestPageDisplay_TopLevelNotReachable(t *testing.T) {
	// A top-level container ("about") must NOT be served by
	// page-display: scope is the "pages/" id prefix. This guards
	// against the pages catch-all silently leaking other containers.
	c := containerist.New()
	c.RegisterMod("not-found", stubNotFound)
	c.RegisterMod("page-display", PageDisplay)
	c.RegisterContainer("about", constContainer("top-level about"))

	out := c.Ctn("page-display", map[string]any{"page": "about"})
	if strings.Contains(out, "top-level about") {
		t.Fatalf("page-display leaked top-level container: %q", out)
	}
	if !strings.Contains(out, "CTN: error") {
		t.Fatalf("expected CTN: error for out-of-scope page; got %q", out)
	}
}
