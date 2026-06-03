package web

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"containerist"
	"containerist/adapters/common"
)

func TestPRG_POSTPlace_StashesAndEmits303(t *testing.T) {
	var modCalled bool
	a := newTestAdapter(t,
		map[string]string{"index": "CTN: place\ncontainers:\n  - submit\n"},
		nil,
		func(c *containerist.Core) {
			c.RegisterMod("submit", func(_ *containerist.Core, _ map[string]any) string {
				modCalled = true
				return "CTN: standard\n---\nshould not appear on POST hop\n"
			})
		},
	)

	req := httptest.NewRequest("POST", "/", strings.NewReader("name=alice"))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	w := httptest.NewRecorder()
	a.ServeHTTP(w, req)

	if modCalled {
		t.Errorf("mod must not run on the POST hop of auto-PRG")
	}
	if w.Code != http.StatusSeeOther {
		t.Errorf("status = %d, want 303", w.Code)
	}
	if loc := w.Header().Get("Location"); loc != "/" {
		t.Errorf("Location = %q, want /", loc)
	}
	if w.Header().Get("Set-Cookie") == "" {
		t.Errorf("session cookie must carry the stash; got no Set-Cookie")
	}
}

func TestPRG_FollowUpGET_ConsumesStashAndArgsReachMod(t *testing.T) {
	var seenArgs map[string]any
	a := newTestAdapter(t,
		map[string]string{"index": "CTN: place\ncontainers:\n  - submit\n"},
		map[string]string{"standard": "{{body}}"},
		func(c *containerist.Core) {
			c.RegisterMod("submit", func(_ *containerist.Core, args map[string]any) string {
				seenArgs = args
				return "CTN: standard\n---\nok\n"
			})
		},
	)

	// 1. POST → 303 + stash cookie.
	req1 := httptest.NewRequest("POST", "/", strings.NewReader("name=alice&color=blue"))
	req1.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	w1 := httptest.NewRecorder()
	a.ServeHTTP(w1, req1)

	var session *http.Cookie
	for _, c := range w1.Result().Cookies() {
		if c.Name == common.SessionCookieName {
			session = c
		}
	}
	if session == nil {
		t.Fatalf("PRG stash cookie not set on POST hop")
	}

	// 2. GET / with cookie → mod runs, sees the stashed args.
	req2 := httptest.NewRequest("GET", "/", nil)
	req2.AddCookie(session)
	w2 := httptest.NewRecorder()
	a.ServeHTTP(w2, req2)

	if seenArgs["name"] != "alice" {
		t.Errorf("stashed name not consumed: %v", seenArgs["name"])
	}
	if seenArgs["color"] != "blue" {
		t.Errorf("stashed color not consumed: %v", seenArgs["color"])
	}
}

func TestPRG_OneShotConsumption(t *testing.T) {
	var seenName any
	a := newTestAdapter(t,
		map[string]string{"index": "CTN: place\ncontainers:\n  - submit\n"},
		nil,
		func(c *containerist.Core) {
			c.RegisterMod("submit", func(_ *containerist.Core, args map[string]any) string {
				seenName = args["name"]
				return "CTN: standard\n---\nok\n"
			})
		},
	)

	// POST → stash.
	req1 := httptest.NewRequest("POST", "/", strings.NewReader("name=alice"))
	req1.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	w1 := httptest.NewRecorder()
	a.ServeHTTP(w1, req1)
	var session1 *http.Cookie
	for _, c := range w1.Result().Cookies() {
		if c.Name == common.SessionCookieName {
			session1 = c
		}
	}

	// First GET → consume.
	req2 := httptest.NewRequest("GET", "/", nil)
	req2.AddCookie(session1)
	w2 := httptest.NewRecorder()
	a.ServeHTTP(w2, req2)
	if seenName != "alice" {
		t.Fatalf("first GET should see stash: %v", seenName)
	}

	// Second GET (with the rewritten cookie) → no stash.
	var session2 *http.Cookie
	for _, c := range w2.Result().Cookies() {
		if c.Name == common.SessionCookieName {
			session2 = c
		}
	}
	if session2 == nil {
		t.Fatalf("expected cookie refresh on consume")
	}

	seenName = nil
	req3 := httptest.NewRequest("GET", "/", nil)
	req3.AddCookie(session2)
	w3 := httptest.NewRecorder()
	a.ServeHTTP(w3, req3)
	if seenName != nil {
		t.Errorf("stash should be one-shot; second GET saw %v", seenName)
	}
}

func TestPRG_Bypass_HXRequest(t *testing.T) {
	var modCalled bool
	var seenArgs map[string]any
	a := newTestAdapter(t,
		map[string]string{"index": "CTN: place\ncontainers:\n  - submit\n"},
		map[string]string{"standard": "{{body}}"},
		func(c *containerist.Core) {
			c.RegisterMod("submit", func(_ *containerist.Core, args map[string]any) string {
				modCalled = true
				seenArgs = args
				return "CTN: standard\n---\nok\n"
			})
		},
	)

	req := httptest.NewRequest("POST", "/", strings.NewReader("x=hx"))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("HX-Request", "true")
	w := httptest.NewRecorder()
	a.ServeHTTP(w, req)

	if !modCalled {
		t.Errorf("HX-Request POST should bypass PRG and dispatch the mod")
	}
	if seenArgs["x"] != "hx" {
		t.Errorf("body should reach mod inline: %v", seenArgs["x"])
	}
	if w.Code == http.StatusSeeOther {
		t.Errorf("HX-Request should not produce 303; got %d", w.Code)
	}
}

func TestPRG_Bypass_Bearer(t *testing.T) {
	var modCalled bool
	a := newTestAdapter(t,
		map[string]string{"index": "CTN: place\ncontainers:\n  - submit\n"},
		map[string]string{"standard": "{{body}}"},
		func(c *containerist.Core) {
			c.RegisterMod("submit", func(_ *containerist.Core, _ map[string]any) string {
				modCalled = true
				return "CTN: standard\n---\nok\n"
			})
		},
	)

	req := httptest.NewRequest("POST", "/", strings.NewReader("x=api"))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Authorization", "Bearer s3cret")
	w := httptest.NewRecorder()
	a.ServeHTTP(w, req)

	if !modCalled {
		t.Errorf("Bearer POST should bypass PRG and dispatch the mod")
	}
	if w.Code == http.StatusSeeOther {
		t.Errorf("Bearer should not produce 303; got %d", w.Code)
	}
}

func TestPRG_Bypass_PlacePRGOff(t *testing.T) {
	var modCalled bool
	var seenArgs map[string]any
	a := newTestAdapter(t,
		map[string]string{"index": "CTN: place\nprg: off\ncontainers:\n  - submit\n"},
		map[string]string{"standard": "{{body}}"},
		func(c *containerist.Core) {
			c.RegisterMod("submit", func(_ *containerist.Core, args map[string]any) string {
				modCalled = true
				seenArgs = args
				return "CTN: standard\n---\nok\n"
			})
		},
	)

	req := httptest.NewRequest("POST", "/", strings.NewReader("x=raw"))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	w := httptest.NewRecorder()
	a.ServeHTTP(w, req)

	if !modCalled {
		t.Errorf("prg: off should dispatch the mod synchronously")
	}
	if seenArgs["x"] != "raw" {
		t.Errorf("body should reach mod inline: %v", seenArgs["x"])
	}
	if w.Code == http.StatusSeeOther {
		t.Errorf("prg: off should not produce 303; got %d", w.Code)
	}
}

func TestPRG_LaterPOSTReplacesEarlierStash(t *testing.T) {
	var seenName any
	a := newTestAdapter(t,
		map[string]string{"index": "CTN: place\ncontainers:\n  - submit\n"},
		nil,
		func(c *containerist.Core) {
			c.RegisterMod("submit", func(_ *containerist.Core, args map[string]any) string {
				seenName = args["name"]
				return "CTN: standard\n---\nok\n"
			})
		},
	)

	// First POST stashes "alice".
	req1 := httptest.NewRequest("POST", "/", strings.NewReader("name=alice"))
	req1.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	w1 := httptest.NewRecorder()
	a.ServeHTTP(w1, req1)
	var session1 *http.Cookie
	for _, c := range w1.Result().Cookies() {
		if c.Name == common.SessionCookieName {
			session1 = c
		}
	}

	// Second POST replaces "alice" with "bob" before any GET consumes.
	req2 := httptest.NewRequest("POST", "/", strings.NewReader("name=bob"))
	req2.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req2.AddCookie(session1)
	w2 := httptest.NewRecorder()
	a.ServeHTTP(w2, req2)
	var session2 *http.Cookie
	for _, c := range w2.Result().Cookies() {
		if c.Name == common.SessionCookieName {
			session2 = c
		}
	}

	// GET — should see bob, not alice.
	req3 := httptest.NewRequest("GET", "/", nil)
	req3.AddCookie(session2)
	w3 := httptest.NewRecorder()
	a.ServeHTTP(w3, req3)
	if seenName != "bob" {
		t.Errorf("latest stash should win: got %v, want bob", seenName)
	}
}

// Unit-level: PRG helpers in isolation.

func TestPRGStashAndConsume(t *testing.T) {
	payload := common.SessionPayload{}
	prgStashPost(payload, "index", map[string]any{"name": "alice"})

	pending, _ := payload["_prg_pending"].(map[string]any)
	if pending == nil {
		t.Fatalf("_prg_pending not set")
	}
	if slot, _ := pending["index"].(map[string]any); slot["name"] != "alice" {
		t.Fatalf("slot wrong: %v", slot)
	}

	consumed, ok := prgConsumePending(payload, "index")
	if !ok {
		t.Fatalf("consume should succeed")
	}
	if consumed["name"] != "alice" {
		t.Errorf("consumed = %v", consumed)
	}
	if _, has := payload["_prg_pending"]; has {
		t.Errorf("empty _prg_pending should be removed from payload")
	}

	// Second consume — nothing left.
	if _, ok := prgConsumePending(payload, "index"); ok {
		t.Errorf("second consume should report no stash")
	}
}

func TestPRGConsume_OtherPlacesUnaffected(t *testing.T) {
	payload := common.SessionPayload{}
	prgStashPost(payload, "a", map[string]any{"x": "1"})
	prgStashPost(payload, "b", map[string]any{"y": "2"})

	consumedA, _ := prgConsumePending(payload, "a")
	if consumedA["x"] != "1" {
		t.Errorf("consumed a: %v", consumedA)
	}
	// b should still be there.
	consumedB, _ := prgConsumePending(payload, "b")
	if consumedB["y"] != "2" {
		t.Errorf("consumed b: %v", consumedB)
	}
}

func TestShouldAutoPRG(t *testing.T) {
	mkReq := func(method string, hxRequest, bearer string) *http.Request {
		r := httptest.NewRequest(method, "/", nil)
		if hxRequest != "" {
			r.Header.Set("HX-Request", hxRequest)
		}
		if bearer != "" {
			r.Header.Set("Authorization", "Bearer "+bearer)
		}
		return r
	}

	cases := []struct {
		name string
		req  *http.Request
		p    containerist.Place
		want bool
	}{
		{"POST default", mkReq("POST", "", ""), containerist.Place{Raw: map[string]any{}}, true},
		{"GET", mkReq("GET", "", ""), containerist.Place{Raw: map[string]any{}}, false},
		{"POST + HX-Request true", mkReq("POST", "true", ""), containerist.Place{Raw: map[string]any{}}, false},
		{"POST + HX-Request TRUE", mkReq("POST", "TRUE", ""), containerist.Place{Raw: map[string]any{}}, false},
		{"POST + Bearer", mkReq("POST", "", "abc"), containerist.Place{Raw: map[string]any{}}, false},
		{"POST + place prg:off", mkReq("POST", "", ""), containerist.Place{Raw: map[string]any{"prg": "off"}}, false},
		{"POST + place prg:on", mkReq("POST", "", ""), containerist.Place{Raw: map[string]any{"prg": "on"}}, true},
	}
	for _, tc := range cases {
		got := shouldAutoPRG(tc.req, tc.p)
		if got != tc.want {
			t.Errorf("%s: got %v, want %v", tc.name, got, tc.want)
		}
	}
}

func TestPRGCanonicalURL(t *testing.T) {
	cases := map[string]string{
		"/":              "/",
		"/foo":           "/foo",
		"/foo?x=1":       "/foo",
		"/foo?x=1&y=2":   "/foo",
		"/notes/abc?q=z": "/notes/abc",
	}
	for in, want := range cases {
		got := prgCanonicalURL(in)
		if got != want {
			t.Errorf("prgCanonicalURL(%q) = %q, want %q", in, got, want)
		}
	}
}
