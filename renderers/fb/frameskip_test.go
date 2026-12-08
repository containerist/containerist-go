package fb

import (
	"bytes"
	"testing"

	"containerist"
)

// An unchanged place (same CTN, same canvas) returns the last frame without
// drawing it again; any change in the CTN or the canvas draws anew.
func TestRenderPlaceReusesAnUnchangedFrame(t *testing.T) {
	c := containerist.New()
	msg := "one"
	c.RegisterMod("m", func(_ *containerist.Core, _ map[string]any) string {
		return "CTN: flash-message\n---\n" + msg + "\n"
	})
	p, _ := containerist.ParsePlace([]byte("CTN: place\ncontainers:\n  - m\n"), nil)
	r := New()

	a := r.RenderPlace(c, p, nil, nil)
	b := r.RenderPlace(c, p, nil, nil)
	if &a.Body[0] != &b.Body[0] {
		t.Fatal("an unchanged place was drawn again")
	}

	msg = "two"
	d := r.RenderPlace(c, p, nil, nil)
	if bytes.Equal(a.Body, d.Body) {
		t.Fatal("a changed CTN reused the old frame")
	}

	r.Width = 240
	e := r.RenderPlace(c, p, nil, nil)
	if &d.Body[0] == &e.Body[0] {
		t.Fatal("a changed canvas reused the old frame")
	}
}
