package raw

import (
	"strings"
	"testing"

	"containerist"
)

func TestRenderContainer_ReturnsCTNAsTextPlain(t *testing.T) {
	c := containerist.New()
	c.RegisterMod("hello", func(_ *containerist.Core, _ map[string]any) string {
		return "CTN: standard\n---\nhi\n"
	})
	resp := New().RenderContainer(c, "hello", nil)

	if resp.ContentType != "text/plain; charset=utf-8" {
		t.Errorf("ContentType = %q", resp.ContentType)
	}
	if !strings.Contains(resp.Body, "CTN: standard") {
		t.Errorf("body: %q", resp.Body)
	}
}

func TestRenderContainer_UnknownReturnsErrorBlockVerbatim(t *testing.T) {
	c := containerist.New()
	resp := New().RenderContainer(c, "nope", nil)

	if !containerist.IsErrorCTN(resp.Body) {
		t.Errorf("expected CTN: error in body; got %q", resp.Body)
	}
	if resp.Status != 200 {
		t.Errorf("raw renderer always returns 200; got %d", resp.Status)
	}
}

func TestRenderPlace_ComposesCTNWithoutActs(t *testing.T) {
	c := containerist.New()
	c.RegisterMod("a", func(_ *containerist.Core, _ map[string]any) string {
		return "CTN: standard\n---\nA\n"
	})
	c.RegisterMod("b", func(_ *containerist.Core, _ map[string]any) string {
		return "CTN: title\nvalue: hi\n---\n" // would normally be consumed by title act
	})
	p, _ := containerist.ParsePlace([]byte(
		"CTN: place\ncontainers:\n  - a\n  - b\n"), nil)

	resp := New().RenderPlace(c, p, nil)

	if !strings.Contains(resp.Body, "CTN: standard") {
		t.Errorf("missing standard block: %s", resp.Body)
	}
	// title block must pass through verbatim (no act dispatch in raw).
	if !strings.Contains(resp.Body, "CTN: title") {
		t.Errorf("title not preserved: %s", resp.Body)
	}
}
