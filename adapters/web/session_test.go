package web

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"containerist"
	"containerist/adapters/common"
)

// End-to-end: a flash set on request A is visible to a mod on request B.
func TestSessionFlash_RoundTripAcrossRequests(t *testing.T) {
	var seenNotice any
	a := newTestAdapter(t,
		map[string]string{
			"index": "CTN: place\ncontainers:\n  - read-notice\n",
			"set":   "CTN: place\ncontainers:\n  - set-notice\n",
		},
		nil,
		func(c *containerist.Core) {
			c.RegisterMod("set-notice", func(_ *containerist.Core, _ map[string]any) string {
				return "CTN: flash\nkey: notice\nmsg: hello-from-prior-request\n---\n" +
					"CTN: redirect\nto: /\n---\n"
			})
			c.RegisterMod("read-notice", func(_ *containerist.Core, args map[string]any) string {
				seenNotice = args["notice"]
				return "CTN: standard\n---\nok\n"
			})
		},
	)

	// Request 1: GET /set — sets flash + redirects. Capture Set-Cookie.
	req1 := httptest.NewRequest("GET", "/set", nil)
	w1 := httptest.NewRecorder()
	a.ServeHTTP(w1, req1)

	cookies := w1.Result().Cookies()
	var session *http.Cookie
	for _, c := range cookies {
		if c.Name == common.SessionCookieName {
			session = c
		}
	}
	if session == nil {
		t.Fatalf("no session cookie set on response 1; headers: %v", w1.Header())
	}

	// Request 2: GET / — carries the cookie. Mod should see notice in args.
	req2 := httptest.NewRequest("GET", "/", nil)
	req2.AddCookie(session)
	w2 := httptest.NewRecorder()
	a.ServeHTTP(w2, req2)

	if seenNotice != "hello-from-prior-request" {
		t.Fatalf("flash not delivered to next request: seenNotice=%v", seenNotice)
	}

	// Request 3: same cookie — flash should have been drained.
	// (Need the cookie that was REWRITTEN on response 2.)
	cookies2 := w2.Result().Cookies()
	var session2 *http.Cookie
	for _, c := range cookies2 {
		if c.Name == common.SessionCookieName {
			session2 = c
		}
	}
	if session2 == nil {
		t.Fatalf("no session cookie on response 2 (drain should rewrite)")
	}

	seenNotice = nil
	req3 := httptest.NewRequest("GET", "/", nil)
	req3.AddCookie(session2)
	w3 := httptest.NewRecorder()
	a.ServeHTTP(w3, req3)

	if seenNotice != nil {
		t.Errorf("one-shot flash leaked to subsequent request: %v", seenNotice)
	}
}

func TestSessionFacts_OverriddenByQueryAndPOST(t *testing.T) {
	var seen map[string]any
	a := newTestAdapter(t,
		map[string]string{"index": "CTN: place\ncontainers:\n  - capture\n"},
		nil,
		func(c *containerist.Core) {
			c.RegisterMod("capture", func(_ *containerist.Core, args map[string]any) string {
				seen = args
				return "CTN: standard\n---\nok\n"
			})
		},
	)
	// Manually craft a session with a flash that collides with a query arg.
	payload := common.SessionPayload{
		"_flash": map[string]any{"x": "from-flash"},
	}
	encoded, _ := common.EncryptSession(payload)
	req := httptest.NewRequest("GET", "/?x=from-query", nil)
	req.AddCookie(&http.Cookie{Name: common.SessionCookieName, Value: encoded})
	w := httptest.NewRecorder()
	a.ServeHTTP(w, req)

	if seen["x"] != "from-query" {
		t.Errorf("query should win over session flash on collision: got %v", seen["x"])
	}
}

// Smoke: writing a Secure cookie attribute when SecureCookies=true.
func TestSecureCookies_Flag(t *testing.T) {
	a := newTestAdapter(t,
		map[string]string{"index": "CTN: place\ncontainers:\n  - set\n"},
		nil,
		func(c *containerist.Core) {
			c.RegisterMod("set", func(_ *containerist.Core, _ map[string]any) string {
				return "CTN: flash\nkey: notice\nmsg: hi\n---\n"
			})
		},
	)
	a.SecureCookies = true

	req := httptest.NewRequest("GET", "/", nil)
	w := httptest.NewRecorder()
	a.ServeHTTP(w, req)

	setCookie := w.Header().Get("Set-Cookie")
	if !strings.Contains(setCookie, "Secure") {
		t.Errorf("Secure flag missing: %q", setCookie)
	}
}

func TestSessionTTL_CookieCarriesMaxAge(t *testing.T) {
	a := newTestAdapter(t,
		map[string]string{"index": "CTN: place\ncontainers:\n  - set\n"},
		nil,
		func(c *containerist.Core) {
			c.RegisterMod("set", func(_ *containerist.Core, _ map[string]any) string {
				return "CTN: flash\nkey: notice\nmsg: hi\n---\n"
			})
		},
	)
	a.SessionTTL = 30 * time.Minute

	req := httptest.NewRequest("GET", "/", nil)
	w := httptest.NewRecorder()
	a.ServeHTTP(w, req)

	setCookie := w.Header().Get("Set-Cookie")
	if !strings.Contains(setCookie, "Max-Age=1800") {
		t.Errorf("Max-Age missing or wrong: %q", setCookie)
	}
}

func TestSessionTTL_ZeroMeansSessionCookie(t *testing.T) {
	a := newTestAdapter(t,
		map[string]string{"index": "CTN: place\ncontainers:\n  - set\n"},
		nil,
		func(c *containerist.Core) {
			c.RegisterMod("set", func(_ *containerist.Core, _ map[string]any) string {
				return "CTN: flash\nkey: notice\nmsg: hi\n---\n"
			})
		},
	)
	a.SessionTTL = 0

	req := httptest.NewRequest("GET", "/", nil)
	w := httptest.NewRecorder()
	a.ServeHTTP(w, req)

	setCookie := w.Header().Get("Set-Cookie")
	if strings.Contains(setCookie, "Max-Age") {
		t.Errorf("Max-Age should be absent when SessionTTL=0: %q", setCookie)
	}
}

func TestSessionTTL_SlidingWindowRefreshesCookieOnNoopRequest(t *testing.T) {
	// Place that doesn't mutate session.
	a := newTestAdapter(t,
		map[string]string{"index": "CTN: place\ncontainers:\n  - hello\n"},
		nil,
		func(c *containerist.Core) {
			c.RegisterMod("hello", func(_ *containerist.Core, _ map[string]any) string {
				return "CTN: standard\n---\nok\n"
			})
		},
	)
	a.SessionTTL = 1 * time.Hour

	// Hand-craft a request that has a session cookie (user_id set).
	payload := common.SessionPayload{"user_id": "alice"}
	encoded, _ := common.EncryptSession(payload)
	req := httptest.NewRequest("GET", "/", nil)
	req.AddCookie(&http.Cookie{Name: common.SessionCookieName, Value: encoded})
	w := httptest.NewRecorder()
	a.ServeHTTP(w, req)

	setCookie := w.Header().Get("Set-Cookie")
	if setCookie == "" {
		t.Fatalf("sliding window: cookie should be refreshed even without mutations")
	}
	if !strings.Contains(setCookie, "Max-Age=3600") {
		t.Errorf("sliding window Max-Age wrong: %q", setCookie)
	}
}

func TestSessionTTL_NoCookieNoRefresh(t *testing.T) {
	a := newTestAdapter(t,
		map[string]string{"index": "CTN: place\ncontainers:\n  - hello\n"},
		nil,
		func(c *containerist.Core) {
			c.RegisterMod("hello", func(_ *containerist.Core, _ map[string]any) string {
				return "CTN: standard\n---\nok\n"
			})
		},
	)
	a.SessionTTL = 1 * time.Hour

	// No incoming cookie. Mod doesn't mutate. No cookie should be written.
	req := httptest.NewRequest("GET", "/", nil)
	w := httptest.NewRecorder()
	a.ServeHTTP(w, req)

	if sc := w.Header().Get("Set-Cookie"); sc != "" {
		t.Errorf("unauthenticated user must not receive a cookie; got %q", sc)
	}
}

func TestBearerHeader_InjectedAsArg(t *testing.T) {
	var seen any
	a := newTestAdapter(t,
		map[string]string{"index": "CTN: place\ncontainers:\n  - capture\n"},
		nil,
		func(c *containerist.Core) {
			c.RegisterMod("capture", func(_ *containerist.Core, args map[string]any) string {
				seen = args["bearer"]
				return "CTN: standard\n---\nok\n"
			})
		},
	)

	req := httptest.NewRequest("GET", "/", nil)
	req.Header.Set("Authorization", "Bearer abc.def.ghi")
	w := httptest.NewRecorder()
	a.ServeHTTP(w, req)

	if seen != "abc.def.ghi" {
		t.Errorf("bearer = %v", seen)
	}
}

func TestBearerHeader_MissingOrMalformedYieldsNoArg(t *testing.T) {
	var seen any = "still-here"
	a := newTestAdapter(t,
		map[string]string{"index": "CTN: place\ncontainers:\n  - capture\n"},
		nil,
		func(c *containerist.Core) {
			c.RegisterMod("capture", func(_ *containerist.Core, args map[string]any) string {
				v, ok := args["bearer"]
				if !ok {
					seen = nil
				} else {
					seen = v
				}
				return "CTN: standard\n---\nok\n"
			})
		},
	)

	for _, h := range []string{"", "Basic abc", "Bearer", "Bearer "} {
		seen = "untouched"
		req := httptest.NewRequest("GET", "/", nil)
		if h != "" {
			req.Header.Set("Authorization", h)
		}
		w := httptest.NewRecorder()
		a.ServeHTTP(w, req)
		if seen != nil {
			t.Errorf("header %q: bearer should be absent, got %v", h, seen)
		}
	}
}

func TestBearerHeader_CaseInsensitiveScheme(t *testing.T) {
	var seen any
	a := newTestAdapter(t,
		map[string]string{"index": "CTN: place\ncontainers:\n  - capture\n"},
		nil,
		func(c *containerist.Core) {
			c.RegisterMod("capture", func(_ *containerist.Core, args map[string]any) string {
				seen = args["bearer"]
				return "CTN: standard\n---\nok\n"
			})
		},
	)

	req := httptest.NewRequest("GET", "/", nil)
	req.Header.Set("Authorization", "bearer xyz")
	w := httptest.NewRecorder()
	a.ServeHTTP(w, req)

	if seen != "xyz" {
		t.Errorf("lower-case scheme: bearer = %v", seen)
	}
}

func TestBearerHeader_OverridesSessionOnCollision(t *testing.T) {
	// Per ACTS-SPEC §6.1: header facts merge after session facts on key
	// collision (request is fresher than stored state).
	var seen any
	a := newTestAdapter(t,
		map[string]string{"index": "CTN: place\ncontainers:\n  - capture\n"},
		nil,
		func(c *containerist.Core) {
			c.RegisterMod("capture", func(_ *containerist.Core, args map[string]any) string {
				seen = args["bearer"]
				return "CTN: standard\n---\nok\n"
			})
		},
	)
	// Plant a "bearer" key in the session payload (extra top-level key).
	payload := common.SessionPayload{"bearer": "from-session"}
	encoded, _ := common.EncryptSession(payload)
	req := httptest.NewRequest("GET", "/", nil)
	req.AddCookie(&http.Cookie{Name: common.SessionCookieName, Value: encoded})
	req.Header.Set("Authorization", "Bearer from-header")
	w := httptest.NewRecorder()
	a.ServeHTTP(w, req)

	if seen != "from-header" {
		t.Errorf("header should win over session: got %v", seen)
	}
}

func TestSuffixRoute_RawCtn_GetsBearerAndSessionFacts(t *testing.T) {
	var seen map[string]any
	a := newTestAdapter(t, nil, nil, func(c *containerist.Core) {
		c.RegisterMod("inspect", func(_ *containerist.Core, args map[string]any) string {
			seen = args
			return "CTN: standard\n---\nok\n"
		})
	})

	// Plant a session with user_id; send a Bearer header too.
	payload := common.SessionPayload{"user_id": "alice"}
	encoded, _ := common.EncryptSession(payload)
	req := httptest.NewRequest("GET", "/inspect.ctn", nil)
	req.AddCookie(&http.Cookie{Name: common.SessionCookieName, Value: encoded})
	req.Header.Set("Authorization", "Bearer tok123")
	w := httptest.NewRecorder()
	a.ServeHTTP(w, req)

	if seen["user"] != "alice" {
		t.Errorf(".ctn: user arg from session = %v", seen["user"])
	}
	if seen["bearer"] != "tok123" {
		t.Errorf(".ctn: bearer arg from header = %v", seen["bearer"])
	}
}

func TestSuffixRoute_RawCtn_SlidingWindowRefreshesCookie(t *testing.T) {
	a := newTestAdapter(t, nil, nil, func(c *containerist.Core) {
		c.RegisterMod("ping", func(_ *containerist.Core, _ map[string]any) string {
			return "CTN: standard\n---\npong\n"
		})
	})
	a.SessionTTL = 1 * time.Hour

	payload := common.SessionPayload{"user_id": "alice"}
	encoded, _ := common.EncryptSession(payload)
	req := httptest.NewRequest("GET", "/ping.ctn", nil)
	req.AddCookie(&http.Cookie{Name: common.SessionCookieName, Value: encoded})
	w := httptest.NewRecorder()
	a.ServeHTTP(w, req)

	setCookie := w.Header().Get("Set-Cookie")
	if !strings.Contains(setCookie, "Max-Age=3600") {
		t.Errorf("sliding window cookie should be refreshed on .ctn; got %q", setCookie)
	}
}

func TestSuffixRoute_RawCtn_NoCookieForAnonymous(t *testing.T) {
	a := newTestAdapter(t, nil, nil, func(c *containerist.Core) {
		c.RegisterMod("ping", func(_ *containerist.Core, _ map[string]any) string {
			return "CTN: standard\n---\npong\n"
		})
	})

	req := httptest.NewRequest("GET", "/ping.ctn", nil)
	w := httptest.NewRecorder()
	a.ServeHTTP(w, req)

	if sc := w.Header().Get("Set-Cookie"); sc != "" {
		t.Errorf("anonymous .ctn must not get a cookie; got %q", sc)
	}
}

func TestSuffixRoute_HTMX_CanSetFlashAcrossRequests(t *testing.T) {
	var seenNotice any
	a := newTestAdapter(t,
		map[string]string{"index": "CTN: place\ncontainers:\n  - read-notice\n"},
		nil,
		func(c *containerist.Core) {
			c.RegisterMod("set-notice", func(_ *containerist.Core, _ map[string]any) string {
				// .htmx routes go through act dispatch — flash gets persisted.
				return "CTN: flash\nkey: notice\nmsg: from-htmx\n---\nCTN: standard\n---\nok\n"
			})
			c.RegisterMod("read-notice", func(_ *containerist.Core, args map[string]any) string {
				seenNotice = args["notice"]
				return "CTN: standard\n---\nok\n"
			})
		},
	)

	// Request 1: GET /set-notice.htmx — sets a flash via the .htmx route.
	req1 := httptest.NewRequest("GET", "/set-notice.htmx", nil)
	w1 := httptest.NewRecorder()
	a.ServeHTTP(w1, req1)

	var session *http.Cookie
	for _, c := range w1.Result().Cookies() {
		if c.Name == common.SessionCookieName {
			session = c
		}
	}
	if session == nil {
		t.Fatalf(".htmx must set the session cookie when an act queues a flash; headers: %v", w1.Header())
	}

	// Request 2: GET / — carrying that cookie. Mod sees the notice.
	req2 := httptest.NewRequest("GET", "/", nil)
	req2.AddCookie(session)
	w2 := httptest.NewRecorder()
	a.ServeHTTP(w2, req2)

	if seenNotice != "from-htmx" {
		t.Fatalf("flash set via .htmx not delivered to next request: %v", seenNotice)
	}
}

func TestSuffixRoute_HTMX_GetsBearerAndSessionFacts(t *testing.T) {
	var seen map[string]any
	a := newTestAdapter(t, nil,
		map[string]string{"standard": "{{body}}"},
		func(c *containerist.Core) {
			c.RegisterMod("inspect", func(_ *containerist.Core, args map[string]any) string {
				seen = args
				return "CTN: standard\n---\nok\n"
			})
		},
	)

	payload := common.SessionPayload{"user_id": "alice"}
	encoded, _ := common.EncryptSession(payload)
	req := httptest.NewRequest("GET", "/inspect.htmx", nil)
	req.AddCookie(&http.Cookie{Name: common.SessionCookieName, Value: encoded})
	req.Header.Set("Authorization", "Bearer tok456")
	w := httptest.NewRecorder()
	a.ServeHTTP(w, req)

	if seen["user"] != "alice" {
		t.Errorf(".htmx: user arg from session = %v", seen["user"])
	}
	if seen["bearer"] != "tok456" {
		t.Errorf(".htmx: bearer arg from header = %v", seen["bearer"])
	}
}
