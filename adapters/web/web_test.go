package web

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"containerist"
	htmlrender "containerist/renderers/html"
)

// newTestAdapter builds an Adapter rooted at a temp dir with the given
// place files and skin templates, plus the given mods registered on Core.
func newTestAdapter(t *testing.T, places, skins map[string]string, register func(*containerist.Core)) *Adapter {
	t.Helper()
	root := t.TempDir()
	placesDir := filepath.Join(root, "places")
	skinDir := filepath.Join(root, "skin")
	_ = os.MkdirAll(placesDir, 0755)
	_ = os.MkdirAll(skinDir, 0755)
	for name, src := range places {
		if err := os.WriteFile(filepath.Join(placesDir, name+".place"), []byte(src), 0644); err != nil {
			t.Fatalf("write place: %v", err)
		}
	}
	for typ, tpl := range skins {
		if err := os.WriteFile(filepath.Join(skinDir, typ+".html"), []byte(tpl), 0644); err != nil {
			t.Fatalf("write skin: %v", err)
		}
	}
	c := containerist.New()
	if register != nil {
		register(c)
	}
	a := New(c, placesDir, skinDir)
	a.Title = "test"
	return a
}

var _ = htmlrender.New // keep import after switching to New()

func TestAdapter_BasicGet(t *testing.T) {
	a := newTestAdapter(t,
		map[string]string{
			"index": "CTN: place\ncontainers:\n  - hello\n",
		},
		map[string]string{
			"greeting": "<p>{{body}}</p>",
		},
		func(c *containerist.Core) {
			c.RegisterMod("hello", func(_ *containerist.Core, _ map[string]any) string {
				return "CTN: greeting\n---\nhi\n"
			})
		},
	)

	req := httptest.NewRequest("GET", "/", nil)
	w := httptest.NewRecorder()
	a.ServeHTTP(w, req)

	if w.Code != 200 {
		t.Errorf("status = %d", w.Code)
	}
	body := w.Body.String()
	if !strings.Contains(body, "<p>hi</p>") {
		t.Errorf("body missing rendered greeting: %s", body)
	}
	if !strings.Contains(body, "<title>test</title>") {
		t.Errorf("missing page title: %s", body)
	}
}

func TestAdapter_WildcardURL(t *testing.T) {
	a := newTestAdapter(t,
		map[string]string{
			"note--*": `CTN: place
@args: id = {{2}}
containers:
  - "show?id={{id}}"
`,
		},
		map[string]string{
			"note": "<article>note {{id}}</article>",
		},
		func(c *containerist.Core) {
			c.RegisterMod("show", func(_ *containerist.Core, args map[string]any) string {
				return "CTN: note\nid: " + args["id"].(string) + "\n---\n"
			})
		},
	)

	req := httptest.NewRequest("GET", "/note/K260101A", nil)
	w := httptest.NewRecorder()
	a.ServeHTTP(w, req)

	if w.Code != 200 {
		t.Errorf("status = %d", w.Code)
	}
	if got := w.Body.String(); !strings.Contains(got, "note K260101A") {
		t.Errorf("body: %s", got)
	}
}

func TestAdapter_404OnNoMatch(t *testing.T) {
	a := newTestAdapter(t, nil, nil, nil)
	req := httptest.NewRequest("GET", "/anything", nil)
	w := httptest.NewRecorder()
	a.ServeHTTP(w, req)

	if w.Code != http.StatusNotFound {
		t.Errorf("status = %d, want 404", w.Code)
	}
}

func TestAdapter_HeadlessReturns404(t *testing.T) {
	a := newTestAdapter(t, nil /* no places */, map[string]string{
		"greeting": "x",
	}, nil)
	req := httptest.NewRequest("GET", "/", nil)
	w := httptest.NewRecorder()
	a.ServeHTTP(w, req)

	if w.Code != http.StatusNotFound {
		t.Errorf("headless status = %d, want 404", w.Code)
	}
}

func TestAdapter_SkinAssetServed(t *testing.T) {
	a := newTestAdapter(t, map[string]string{"index": "CTN: place\ncontainers:\n  - x\n"}, nil, nil)
	// Drop a CSS file in skinDir.
	cssPath := filepath.Join(a.SkinDir, "standard.css")
	_ = os.WriteFile(cssPath, []byte("body{color:red}"), 0644)

	req := httptest.NewRequest("GET", "/skin/standard.css", nil)
	w := httptest.NewRecorder()
	a.ServeHTTP(w, req)

	if w.Code != 200 {
		t.Errorf("status = %d", w.Code)
	}
	if got := w.Body.String(); got != "body{color:red}" {
		t.Errorf("body = %q", got)
	}
}

func TestAdapter_RawSuffix(t *testing.T) {
	a := newTestAdapter(t, nil, nil, func(c *containerist.Core) {
		c.RegisterMod("hello", func(_ *containerist.Core, _ map[string]any) string {
			return "CTN: standard\n---\nhi\n"
		})
	})
	req := httptest.NewRequest("GET", "/hello.ctn", nil)
	w := httptest.NewRecorder()
	a.ServeHTTP(w, req)

	if w.Code != 200 {
		t.Errorf("status = %d", w.Code)
	}
	if ct := w.Header().Get("Content-Type"); !strings.HasPrefix(ct, "text/plain") {
		t.Errorf("Content-Type = %q", ct)
	}
	if !strings.Contains(w.Body.String(), "CTN: standard") {
		t.Errorf("body: %s", w.Body.String())
	}
}

func TestAdapter_PlacectnSuffix(t *testing.T) {
	a := newTestAdapter(t,
		map[string]string{
			"index": "CTN: place\ncontainers:\n  - hello\n",
		},
		nil,
		func(c *containerist.Core) {
			c.RegisterMod("hello", func(_ *containerist.Core, _ map[string]any) string {
				return "CTN: standard\n---\nhi\n"
			})
		},
	)
	req := httptest.NewRequest("GET", "/index.placectn", nil)
	w := httptest.NewRecorder()
	a.ServeHTTP(w, req)

	if ct := w.Header().Get("Content-Type"); !strings.HasPrefix(ct, "text/plain") {
		t.Errorf("Content-Type = %q", ct)
	}
	if !strings.Contains(w.Body.String(), "CTN: standard") {
		t.Errorf("body: %s", w.Body.String())
	}
}

func TestAdapter_PlaceSourceSuffix(t *testing.T) {
	src := "CTN: place\ncontainers:\n  - hello\n"
	a := newTestAdapter(t, map[string]string{"index": src}, nil, nil)
	req := httptest.NewRequest("GET", "/index.place", nil)
	w := httptest.NewRecorder()
	a.ServeHTTP(w, req)
	if w.Body.String() != src {
		t.Errorf("source mismatch:\ngot:  %q\nwant: %q", w.Body.String(), src)
	}
}

func TestAdapter_HtmxModMatch_FragmentNoPageWrap(t *testing.T) {
	a := newTestAdapter(t, nil,
		map[string]string{"standard": "<p>{{body}}</p>"},
		func(c *containerist.Core) {
			c.RegisterMod("hello", func(_ *containerist.Core, _ map[string]any) string {
				return "CTN: standard\n---\nhi\n"
			})
		},
	)
	req := httptest.NewRequest("GET", "/hello.htmx", nil)
	w := httptest.NewRecorder()
	a.ServeHTTP(w, req)

	body := w.Body.String()
	if !strings.Contains(body, "<p>hi</p>") {
		t.Errorf("missing rendered fragment: %s", body)
	}
	if strings.Contains(body, "<!doctype html>") {
		t.Errorf("fragment should not have page-wrap: %s", body)
	}
}

func TestAdapter_TraceGatedByConfig(t *testing.T) {
	a := newTestAdapter(t,
		map[string]string{"index": "CTN: place\ncontainers:\n  - hello\n"},
		nil, nil)
	// Trace disabled by default.
	req := httptest.NewRequest("GET", "/index.trace", nil)
	w := httptest.NewRecorder()
	a.ServeHTTP(w, req)
	if w.Code != 404 {
		t.Errorf("trace disabled should 404; got %d", w.Code)
	}
	// Enable and try again.
	a.TraceEnabled = true
	req = httptest.NewRequest("GET", "/index.trace", nil)
	w = httptest.NewRecorder()
	a.ServeHTTP(w, req)
	if w.Code != 200 {
		t.Errorf("trace enabled should 200; got %d", w.Code)
	}
	if !strings.Contains(w.Body.String(), "place match:") {
		t.Errorf("trace body missing diagnostic: %s", w.Body.String())
	}
}

// Place declares `prg: off` to bypass auto-PRG; the POST dispatches
// the mod directly on the same request.
func TestAdapter_POSTFormBody_ReachesMod(t *testing.T) {
	var seenArgs map[string]any
	a := newTestAdapter(t,
		map[string]string{"index": "CTN: place\nprg: off\ncontainers:\n  - submit\n"},
		map[string]string{"standard": "{{body}}"},
		func(c *containerist.Core) {
			c.RegisterMod("submit", func(_ *containerist.Core, args map[string]any) string {
				seenArgs = args
				return "CTN: standard\n---\nok\n"
			})
		},
	)

	req := httptest.NewRequest("POST", "/", strings.NewReader("name=alice&age=30"))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	w := httptest.NewRecorder()
	a.ServeHTTP(w, req)

	if seenArgs["name"] != "alice" {
		t.Errorf("name = %v", seenArgs["name"])
	}
	if seenArgs["age"] != "30" {
		t.Errorf("age = %v", seenArgs["age"])
	}
}

// `prg: off` bypass — mod returns a redirect block, adapter emits it
// directly (no PRG wrap).
func TestAdapter_POSTRedirect_ShortCircuitsAndEmits302(t *testing.T) {
	a := newTestAdapter(t,
		map[string]string{"index": "CTN: place\nprg: off\ncontainers:\n  - submit\n"},
		nil,
		func(c *containerist.Core) {
			c.RegisterMod("submit", func(_ *containerist.Core, args map[string]any) string {
				return "CTN: redirect\nto: /\n---\n"
			})
		},
	)

	req := httptest.NewRequest("POST", "/", strings.NewReader("x=1"))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	w := httptest.NewRecorder()
	a.ServeHTTP(w, req)

	if w.Code != 302 {
		t.Errorf("status = %d, want 302", w.Code)
	}
	if loc := w.Header().Get("Location"); loc != "/" {
		t.Errorf("Location = %q", loc)
	}
}

func TestAdapter_TitleHeadSlot_FlowsToPageWrap(t *testing.T) {
	a := newTestAdapter(t,
		map[string]string{"index": "CTN: place\ncontainers:\n  - mypage\n"},
		nil,
		func(c *containerist.Core) {
			c.RegisterMod("mypage", func(_ *containerist.Core, _ map[string]any) string {
				return "CTN: title\nvalue: Custom Title\n---\nCTN: standard\n---\nbody\n"
			})
		},
	)
	req := httptest.NewRequest("GET", "/", nil)
	w := httptest.NewRecorder()
	a.ServeHTTP(w, req)
	if !strings.Contains(w.Body.String(), "<title>Custom Title</title>") {
		t.Errorf("page-wrap should use Head[title]; got %s", w.Body.String())
	}
}

func TestAdapter_ErrorBlock_PropagatesStatus(t *testing.T) {
	a := newTestAdapter(t,
		map[string]string{
			"index": "CTN: place\ncontainers:\n  - boom\n",
		},
		map[string]string{
			"error": "<h1>{{code}} {{message}}</h1>",
		},
		func(c *containerist.Core) {
			c.RegisterMod("boom", func(_ *containerist.Core, _ map[string]any) string {
				return "CTN: error\ncode: 404\nmessage: nope\n---\n"
			})
		},
	)
	req := httptest.NewRequest("GET", "/", nil)
	w := httptest.NewRecorder()
	a.ServeHTTP(w, req)

	if w.Code != 404 {
		t.Errorf("status = %d, want 404", w.Code)
	}
	if !strings.Contains(w.Body.String(), "404 nope") {
		t.Errorf("body: %s", w.Body.String())
	}
}
