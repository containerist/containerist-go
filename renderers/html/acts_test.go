package html

import (
	"strings"
	"testing"

	"containerist"
)

func TestActRedirect_SetsStatusAndShortCircuits(t *testing.T) {
	c := containerist.New()
	c.RegisterMod("go", func(_ *containerist.Core, _ map[string]any) string {
		return "CTN: redirect\nto: /elsewhere\nstatus: 302\n---\n"
	})
	c.RegisterMod("after", func(_ *containerist.Core, _ map[string]any) string {
		return "CTN: standard\n---\nSHOULD NOT APPEAR\n"
	})
	p, _ := containerist.ParsePlace([]byte(
		"CTN: place\ncontainers:\n  - go\n  - after\n"), nil)

	r := New(MapSkinLoader(nil))
	resp := r.RenderPlace(c, p, nil, nil)

	if resp.Redirect != "/elsewhere" {
		t.Errorf("Redirect = %q, want /elsewhere", resp.Redirect)
	}
	if resp.Status != 302 {
		t.Errorf("Status = %d, want 302", resp.Status)
	}
	if strings.Contains(resp.Body, "SHOULD NOT APPEAR") {
		t.Errorf("redirect should short-circuit: %s", resp.Body)
	}
}

func TestActRedirect_DefaultStatus302(t *testing.T) {
	c := containerist.New()
	c.RegisterMod("go", func(_ *containerist.Core, _ map[string]any) string {
		return "CTN: redirect\nto: /home\n---\n"
	})
	p, _ := containerist.ParsePlace([]byte("CTN: place\ncontainers:\n  - go\n"), nil)
	resp := New(MapSkinLoader(nil)).RenderPlace(c, p, nil, nil)
	if resp.Status != 302 {
		t.Errorf("default status = %d, want 302", resp.Status)
	}
}

func TestActContentType_OverridesResponse(t *testing.T) {
	c := containerist.New()
	c.RegisterMod("feed", func(_ *containerist.Core, _ map[string]any) string {
		return "CTN: content-type\nvalue: application/rss+xml\n---\n" +
			"CTN: standard\n---\n<rss/>\n"
	})
	p, _ := containerist.ParsePlace([]byte("CTN: place\ncontainers:\n  - feed\n"), nil)
	resp := New(MapSkinLoader(map[string]string{"standard": "{{body}}"})).RenderPlace(c, p, nil, nil)

	if resp.ContentType != "application/rss+xml" {
		t.Errorf("ContentType = %q", resp.ContentType)
	}
}

func TestActTitle_WritesHeadSlot(t *testing.T) {
	c := containerist.New()
	c.RegisterMod("page", func(_ *containerist.Core, _ map[string]any) string {
		return "CTN: title\nvalue: My Page\n---\n"
	})
	p, _ := containerist.ParsePlace([]byte("CTN: place\ncontainers:\n  - page\n"), nil)
	resp := New(MapSkinLoader(nil)).RenderPlace(c, p, nil, nil)

	if resp.Head["title"] != "My Page" {
		t.Errorf("Head[title] = %q", resp.Head["title"])
	}
}

func TestActTitle_LastWriteWins(t *testing.T) {
	c := containerist.New()
	c.RegisterMod("default", func(_ *containerist.Core, _ map[string]any) string {
		return "CTN: title\nvalue: Default\n---\n"
	})
	c.RegisterMod("specific", func(_ *containerist.Core, _ map[string]any) string {
		return "CTN: title\nvalue: Specific\n---\n"
	})
	p, _ := containerist.ParsePlace([]byte(
		"CTN: place\ncontainers:\n  - default\n  - specific\n"), nil)
	resp := New(MapSkinLoader(nil)).RenderPlace(c, p, nil, nil)

	if resp.Head["title"] != "Specific" {
		t.Errorf("last-write-wins broken: Head[title] = %q", resp.Head["title"])
	}
}

func TestActSession_QueuesMutations(t *testing.T) {
	c := containerist.New()
	c.RegisterMod("login", func(_ *containerist.Core, _ map[string]any) string {
		return "CTN: session\nset:\n  user: alice\n---\n"
	})
	p, _ := containerist.ParsePlace([]byte("CTN: place\ncontainers:\n  - login\n"), nil)
	resp := New(MapSkinLoader(nil)).RenderPlace(c, p, nil, nil)

	if resp.Session["user"] != "alice" {
		t.Errorf("Session not populated: %v", resp.Session)
	}
}

func TestActFlash_QueuesEntry(t *testing.T) {
	c := containerist.New()
	c.RegisterMod("notice", func(_ *containerist.Core, _ map[string]any) string {
		return "CTN: flash\nkey: notice\nmsg: saved.\n---\n"
	})
	p, _ := containerist.ParsePlace([]byte("CTN: place\ncontainers:\n  - notice\n"), nil)
	resp := New(MapSkinLoader(nil)).RenderPlace(c, p, nil, nil)

	if len(resp.Flash) != 1 || resp.Flash[0].Key != "notice" || resp.Flash[0].Msg != "saved." {
		t.Errorf("Flash not populated: %v", resp.Flash)
	}
}

func TestActError_SetsStatus_DoesNotShortCircuit(t *testing.T) {
	c := containerist.New()
	c.RegisterMod("bad", func(_ *containerist.Core, _ map[string]any) string {
		return "CTN: error\ncode: 404\nmessage: nope\n---\n"
	})
	c.RegisterMod("after", func(_ *containerist.Core, _ map[string]any) string {
		return "CTN: standard\n---\nstill here\n"
	})
	p, _ := containerist.ParsePlace([]byte(
		"CTN: place\ncontainers:\n  - bad\n  - after\n"), nil)
	resp := New(MapSkinLoader(map[string]string{
		"standard": "{{body}}",
		"error":    "Error {{code}}: {{message}}",
	})).RenderPlace(c, p, nil, nil)

	if resp.Status != 404 {
		t.Errorf("Status = %d", resp.Status)
	}
	if !strings.Contains(resp.Body, "still here") {
		t.Errorf("error should not short-circuit: %s", resp.Body)
	}
}

func TestActSkin_BlockWithFields_RenderedWithContext(t *testing.T) {
	c := containerist.New()
	c.RegisterMod("show", func(_ *containerist.Core, _ map[string]any) string {
		return "CTN: greeting\nwho: world\n---\nHello\n"
	})
	p, _ := containerist.ParsePlace([]byte("CTN: place\ncontainers:\n  - show\n"), nil)
	resp := New(MapSkinLoader(map[string]string{
		"greeting": "<p>{{body}}, {{who}}!</p>",
	})).RenderPlace(c, p, nil, nil)

	if !strings.Contains(resp.Body, "<p>Hello, world!</p>") {
		t.Errorf("body: %s", resp.Body)
	}
}
