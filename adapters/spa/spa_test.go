package spa

import (
	"bytes"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"containerist"
	"containerist/adapters/common"
)

// newTestAdapter builds a spa.Adapter rooted at a temp dir with the
// given place files, plus the given mods/containers registered on Core.
func newTestAdapter(t *testing.T, places map[string]string, register func(*containerist.Core)) *Adapter {
	t.Helper()
	root := t.TempDir()
	placesDir := filepath.Join(root, "places")
	if err := os.MkdirAll(placesDir, 0755); err != nil {
		t.Fatalf("mkdir places: %v", err)
	}
	for name, src := range places {
		if err := os.WriteFile(filepath.Join(placesDir, name+".place"), []byte(src), 0644); err != nil {
			t.Fatalf("write place: %v", err)
		}
	}
	c := containerist.New()
	if register != nil {
		register(c)
	}
	return New(c, placesDir)
}

func do(a *Adapter, method, target string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, target, nil)
	w := httptest.NewRecorder()
	a.ServeHTTP(w, req)
	return w
}

func TestSpec_ResolvesPlaceAndReturnsCTN(t *testing.T) {
	a := newTestAdapter(t,
		map[string]string{
			"retropie--*": "CTN: place\n@args: system = {{2}}\nregions:\n  games:\n    mode: fixed\n    containers:\n      - \"retropie-games?system={{system}}\"\n",
		},
		nil,
	)

	w := do(a, "GET", "/places/retropie/nes.spec")
	if w.Code != 200 {
		t.Fatalf("status = %d; body:\n%s", w.Code, w.Body.String())
	}
	if ct := w.Header().Get("Content-Type"); !strings.HasPrefix(ct, "text/ctn") {
		t.Errorf("content-type = %q", ct)
	}

	blocks := containerist.ParseCTN(w.Body.String())
	if len(blocks) != 1 || blocks[0].Type != "place" {
		t.Fatalf("expected one CTN: place block; got %d:\n%s", len(blocks), w.Body.String())
	}
	fields := blocks[0].Fields.(map[string]any)
	if fields["name"] != "retropie--*" {
		t.Errorf("place name = %v", fields["name"])
	}
	// @args resolved against URL part 2 ("nes").
	atArgs, _ := fields["@args"].(map[string]any)
	if atArgs["system"] != "nes" {
		t.Errorf("@args.system = %v, want nes", atArgs["system"])
	}
	// The container's per-line arg resolved too.
	regions := fields["regions"].([]any)
	games := regions[0].(map[string]any)["containers"].([]any)
	c0 := games[0].(map[string]any)
	if c0["name"] != "retropie-games" {
		t.Errorf("container name = %v", c0["name"])
	}
	if a, _ := c0["args"].(map[string]any); a["system"] != "nes" {
		t.Errorf("container args = %#v", c0["args"])
	}
}

func TestSpec_IndexPlace(t *testing.T) {
	a := newTestAdapter(t,
		map[string]string{"index": "CTN: place\nregions:\n  cart:\n    mode: fixed\n    containers:\n      - cartridge-status\n"},
		nil,
	)
	w := do(a, "GET", "/places.spec")
	if w.Code != 200 {
		t.Fatalf("status = %d; body:\n%s", w.Code, w.Body.String())
	}
	fields := containerist.ParseCTN(w.Body.String())[0].Fields.(map[string]any)
	if fields["name"] != "index" {
		t.Errorf("name = %v, want index", fields["name"])
	}
}

func TestSpec_NoMatchIs404(t *testing.T) {
	a := newTestAdapter(t, map[string]string{"index": "CTN: place\ncontainers:\n  - x\n"}, nil)
	w := do(a, "GET", "/places/nonexistent/deep/path.spec")
	if w.Code != http.StatusNotFound {
		t.Errorf("status = %d, want 404", w.Code)
	}
}

func TestContainer_GET_WithArgs(t *testing.T) {
	var seen any
	a := newTestAdapter(t, nil, func(c *containerist.Core) {
		c.RegisterMod("retropie-games", func(_ *containerist.Core, args map[string]any) string {
			seen = args["system"]
			return "CTN: retropie-games\nsystem: " + args["system"].(string) + "\n---\n"
		})
	})

	w := do(a, "GET", "/retropie-games.ctn?system=snes")
	if w.Code != 200 {
		t.Fatalf("status = %d", w.Code)
	}
	if seen != "snes" {
		t.Errorf("mod saw system=%v, want snes", seen)
	}
	if ct := w.Header().Get("Content-Type"); !strings.HasPrefix(ct, "text/ctn") {
		t.Errorf("content-type = %q, want text/ctn", ct)
	}
	if !strings.Contains(w.Body.String(), "CTN: retropie-games") {
		t.Errorf("body missing block:\n%s", w.Body.String())
	}
}

func TestContainer_StaticCopy(t *testing.T) {
	a := newTestAdapter(t, nil, func(c *containerist.Core) {
		c.RegisterContainer("copy-cart-state-retropie", func() (string, error) {
			return "CTN: copy\n---\nRetroPie cartridge detected\n", nil
		})
	})
	w := do(a, "GET", "/copy-cart-state-retropie.ctn")
	if w.Code != 200 {
		t.Fatalf("status = %d", w.Code)
	}
	if !strings.Contains(w.Body.String(), "RetroPie cartridge detected") {
		t.Errorf("static container body missing:\n%s", w.Body.String())
	}
}

// P2 mutation: a POST returns the mod's CTN stream verbatim (flash +
// fresh content blocks). No auto-PRG, no 303 — the mod runs inline.
func TestContainer_POST_P2Mutation(t *testing.T) {
	var modCalled bool
	var seenGame any
	a := newTestAdapter(t, nil, func(c *containerist.Core) {
		c.RegisterMod("retropie-delete-game", func(_ *containerist.Core, args map[string]any) string {
			modCalled = true
			seenGame = args["game"]
			return "CTN: flash\nkey: notice\nmsg: Deleted mario.nes from snes.\n---\n" +
				"CTN: retropie-games\nsystem: snes\nhasGames: 1\n---\n"
		})
	})

	body := strings.NewReader("system=snes&game=mario.nes")
	req := httptest.NewRequest("POST", "/retropie-delete-game.ctn", body)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	w := httptest.NewRecorder()
	a.ServeHTTP(w, req)

	if !modCalled {
		t.Fatalf("mod must run inline on POST (no PRG); status %d", w.Code)
	}
	if w.Code == http.StatusSeeOther {
		t.Errorf("SPA POST must not produce a 303 redirect")
	}
	if seenGame != "mario.nes" {
		t.Errorf("POST body not delivered: game=%v", seenGame)
	}
	blocks := containerist.ParseCTN(w.Body.String())
	if len(blocks) != 2 || blocks[0].Type != "flash" || blocks[1].Type != "retropie-games" {
		t.Fatalf("P2 stream not relayed verbatim; got %d blocks:\n%s", len(blocks), w.Body.String())
	}
}

func TestContainer_Multipart_Upload(t *testing.T) {
	var seenFile *containerist.UploadedFile
	var seenSystem any
	a := newTestAdapter(t, nil, func(c *containerist.Core) {
		c.RegisterMod("retropie-upload-game", func(_ *containerist.Core, args map[string]any) string {
			if f, ok := containerist.UploadedFileFromArgs(args, "game"); ok {
				seenFile = f
			}
			seenSystem = args["system"]
			return "CTN: flash\nkey: notice\nmsg: uploaded\n---\n"
		})
	})

	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	_ = mw.WriteField("system", "nes")
	fw, _ := mw.CreateFormFile("game", "mario.nes")
	_, _ = fw.Write([]byte("PRG-ROM-bytes"))
	_ = mw.Close()

	req := httptest.NewRequest("POST", "/retropie-upload-game.ctn", &buf)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	w := httptest.NewRecorder()
	a.ServeHTTP(w, req)

	if w.Code != 200 {
		t.Fatalf("status = %d", w.Code)
	}
	if seenSystem != "nes" {
		t.Errorf("text field not extracted: %v", seenSystem)
	}
	if seenFile == nil || seenFile.Size != int64(len("PRG-ROM-bytes")) {
		t.Errorf("uploaded file not delivered to mod: %#v", seenFile)
	}
}

func TestContainer_NotFoundIs404(t *testing.T) {
	a := newTestAdapter(t, nil, nil)
	w := do(a, "GET", "/no-such-thing.ctn")
	if w.Code != http.StatusNotFound {
		t.Errorf("status = %d, want 404", w.Code)
	}
}

func TestEvents_NotImplemented(t *testing.T) {
	a := newTestAdapter(t, nil, nil)
	w := do(a, "GET", "/anything.events")
	if w.Code != http.StatusNotImplemented {
		t.Errorf("status = %d, want 501", w.Code)
	}
}

// Pure-wire server: paths with no recognized CTN suffix are 404. The
// browser's client-side routes (e.g. /retropie/nes) and index.html are
// the bundle host's job, not this server's — the floater only ever asks
// this server for .spec / .ctn / .events.
func TestUnknownSuffix_Is404(t *testing.T) {
	a := newTestAdapter(t, map[string]string{"index": "CTN: place\ncontainers:\n  - x\n"}, nil)
	for _, p := range []string{"/", "/retropie/nes", "/index.html"} {
		w := do(a, "GET", p)
		if w.Code != http.StatusNotFound {
			t.Errorf("path %q: status = %d, want 404", p, w.Code)
		}
	}
}

func TestSession_SlidingWindowAndAnonymous(t *testing.T) {
	a := newTestAdapter(t, nil, func(c *containerist.Core) {
		c.RegisterMod("ping", func(_ *containerist.Core, _ map[string]any) string {
			return "CTN: standard\n---\npong\n"
		})
	})
	a.SessionTTL = 1 * time.Hour

	// Anonymous request: no cookie should be written.
	w := do(a, "GET", "/ping.ctn")
	if sc := w.Header().Get("Set-Cookie"); sc != "" {
		t.Errorf("anonymous request must not get a cookie; got %q", sc)
	}

	// Request carrying a session: cookie refreshed (sliding window).
	payload := common.SessionPayload{"user_id": "alice"}
	encoded, _ := common.EncryptSession(payload)
	req := httptest.NewRequest("GET", "/ping.ctn", nil)
	req.AddCookie(&http.Cookie{Name: common.SessionCookieName, Value: encoded})
	w2 := httptest.NewRecorder()
	a.ServeHTTP(w2, req)
	if !strings.Contains(w2.Header().Get("Set-Cookie"), "Max-Age=3600") {
		t.Errorf("sliding window cookie not refreshed; got %q", w2.Header().Get("Set-Cookie"))
	}
}

func TestSession_BearerReachesMod(t *testing.T) {
	var seen any
	a := newTestAdapter(t, nil, func(c *containerist.Core) {
		c.RegisterMod("inspect", func(_ *containerist.Core, args map[string]any) string {
			seen = args["bearer"]
			return "CTN: standard\n---\nok\n"
		})
	})
	req := httptest.NewRequest("GET", "/inspect.ctn", nil)
	req.Header.Set("Authorization", "Bearer tok789")
	w := httptest.NewRecorder()
	a.ServeHTTP(w, req)
	if seen != "tok789" {
		t.Errorf("bearer arg = %v, want tok789", seen)
	}
}

// A no-JS browser form POST carrying a hidden _return field opts into
// PRG: the mod runs, its CTN: flash is stashed in the session, and the
// adapter 303s to _return. The refreshed-content CTN is discarded.
func TestContainer_POST_NoJSFormPRG(t *testing.T) {
	a := newTestAdapter(t, nil, func(c *containerist.Core) {
		c.RegisterMod("delete-thing", func(_ *containerist.Core, _ map[string]any) string {
			return "CTN: flash\nkey: notice\nmsg: Deleted.\n---\n" +
				"CTN: thing-list\nhasThings: 0\n---\n"
		})
	})

	body := strings.NewReader("_return=%2Fthings&id=7")
	req := httptest.NewRequest("POST", "/delete-thing.ctn", body)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	w := httptest.NewRecorder()
	a.ServeHTTP(w, req)

	if w.Code != http.StatusSeeOther {
		t.Fatalf("no-JS form POST must 303; got %d, body:\n%s", w.Code, w.Body.String())
	}
	if loc := w.Header().Get("Location"); loc != "/things" {
		t.Errorf("expected Location /things, got %q", loc)
	}
	if len(w.Result().Cookies()) == 0 {
		t.Errorf("expected a session cookie carrying the stashed flash")
	}
}

// Without _return (the programmatic / rich / curl path) the same POST
// returns the mod's CTN verbatim — no 303. Regression guard for the
// existing P2 behavior.
func TestContainer_POST_NoReturn_VerbatimCTN(t *testing.T) {
	a := newTestAdapter(t, nil, func(c *containerist.Core) {
		c.RegisterMod("delete-thing", func(_ *containerist.Core, _ map[string]any) string {
			return "CTN: flash\nkey: notice\nmsg: Deleted.\n---\n"
		})
	})

	body := strings.NewReader("id=7")
	req := httptest.NewRequest("POST", "/delete-thing.ctn", body)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	w := httptest.NewRecorder()
	a.ServeHTTP(w, req)

	if w.Code == http.StatusSeeOther {
		t.Fatalf("a POST without _return must not 303")
	}
	if blocks := containerist.ParseCTN(w.Body.String()); len(blocks) != 1 || blocks[0].Type != "flash" {
		t.Errorf("expected verbatim flash CTN; got:\n%s", w.Body.String())
	}
}

// _return values that are not same-origin relative paths must NOT be honored:
// the adapter falls through to verbatim CTN rather than redirecting off-origin.
func TestContainer_POST_OffOriginReturn_Ignored(t *testing.T) {
	a := newTestAdapter(t, nil, func(c *containerist.Core) {
		c.RegisterMod("delete-thing", func(_ *containerist.Core, _ map[string]any) string {
			return "CTN: flash\nkey: notice\nmsg: Deleted.\n---\n"
		})
	})

	for _, bad := range []string{"https://evil.example/steal", "//evil.example/steal", "http://evil.example", ""} {
		body := strings.NewReader("_return=" + url.QueryEscape(bad) + "&id=7")
		req := httptest.NewRequest("POST", "/delete-thing.ctn", body)
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		w := httptest.NewRecorder()
		a.ServeHTTP(w, req)
		if w.Code == http.StatusSeeOther {
			t.Errorf("_return=%q must not trigger a 303; got %d", bad, w.Code)
		}
	}
}

// _return is a reserved wire arg (WIRE-SPEC §6): the adapter consumes it
// and it must never reach the mod — including a schema-less mod, which
// otherwise receives args unfiltered (Core.Ctn only filters when a
// schema is registered).
func TestContainer_POST_ReturnNotForwardedToMod(t *testing.T) {
	var seen map[string]any
	a := newTestAdapter(t, nil, func(c *containerist.Core) {
		c.RegisterMod("delete-thing", func(_ *containerist.Core, args map[string]any) string {
			seen = args
			return "CTN: flash\nkey: notice\nmsg: Deleted.\n---\n"
		})
	})

	body := strings.NewReader("_return=%2Fthings&id=7")
	req := httptest.NewRequest("POST", "/delete-thing.ctn", body)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	w := httptest.NewRecorder()
	a.ServeHTTP(w, req)

	if w.Code != http.StatusSeeOther {
		t.Fatalf("PRG must still fire after the arg is consumed; got %d", w.Code)
	}
	if _, ok := seen["_return"]; ok {
		t.Errorf("_return must not be forwarded to the mod; mod saw args %v", seen)
	}
	if seen["id"] != "7" {
		t.Errorf("ordinary args must still reach the mod; mod saw args %v", seen)
	}
}

// The 404 promotion is deliberately narrow (WIRE-SPEC §9.2): only the
// Core's own container-not-found block becomes a transport 404. A
// mod-emitted CTN: error that merely says "not found" stays in-band at 200.
func TestContainer_ModEmittedNotFoundError_StaysInBand(t *testing.T) {
	a := newTestAdapter(t, nil, func(c *containerist.Core) {
		c.RegisterMod("lookup", func(_ *containerist.Core, _ map[string]any) string {
			return "CTN: error\ncode: 404\nmessage: system not found\n---\n"
		})
	})

	w := do(a, "GET", "/lookup.ctn")
	if w.Code != http.StatusOK {
		t.Fatalf("mod-emitted error must stay in-band at 200; got %d", w.Code)
	}
	if !strings.Contains(w.Body.String(), "CTN: error") {
		t.Errorf("expected the error block in the body; got:\n%s", w.Body.String())
	}
}

// APIPrefix (WIRE-SPEC §3.1): requests outside the prefix are 404; the
// same route inside the prefix resolves.
func TestAPIPrefix_OutsideIs404_InsideResolves(t *testing.T) {
	a := newTestAdapter(t, nil, func(c *containerist.Core) {
		c.RegisterMod("status", func(_ *containerist.Core, _ map[string]any) string {
			return "CTN: status\nok: 1\n---\n"
		})
	})
	a.APIPrefix = "/api/"

	if w := do(a, "GET", "/status.ctn"); w.Code != http.StatusNotFound {
		t.Errorf("outside the prefix must 404; got %d", w.Code)
	}
	if w := do(a, "GET", "/api/status.ctn"); w.Code != http.StatusOK || !strings.Contains(w.Body.String(), "CTN: status") {
		t.Errorf("inside the prefix must resolve; got %d:\n%s", w.Code, w.Body.String())
	}
}

// Flash round-trip on the wire (WIRE-SPEC §6 + §8): a PRG POST stashes
// the mod's flash; the next request carrying the session cookie sees it
// injected as a position-4 fact; the request after that does not (one-shot).
func TestFlash_PRGStash_InjectedOnceThenCleared(t *testing.T) {
	a := newTestAdapter(t, nil, func(c *containerist.Core) {
		c.RegisterMod("delete-thing", func(_ *containerist.Core, _ map[string]any) string {
			return "CTN: flash\nkey: notice\nmsg: Deleted.\n---\n"
		})
		c.RegisterMod("echo-notice", func(_ *containerist.Core, args map[string]any) string {
			notice, _ := args["notice"].(string)
			return "CTN: echo\nnotice: \"" + notice + "\"\n---\n"
		})
	})

	body := strings.NewReader("_return=%2Fthings")
	post := httptest.NewRequest("POST", "/delete-thing.ctn", body)
	post.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	w1 := httptest.NewRecorder()
	a.ServeHTTP(w1, post)
	cookies := w1.Result().Cookies()
	if w1.Code != http.StatusSeeOther || len(cookies) == 0 {
		t.Fatalf("PRG setup failed: code %d, %d cookies", w1.Code, len(cookies))
	}

	get1 := httptest.NewRequest("GET", "/echo-notice.ctn", nil)
	for _, c := range cookies {
		get1.AddCookie(c)
	}
	w2 := httptest.NewRecorder()
	a.ServeHTTP(w2, get1)
	if !strings.Contains(w2.Body.String(), `notice: "Deleted."`) {
		t.Fatalf("first request after PRG must see the flash as a fact; got:\n%s", w2.Body.String())
	}

	get2 := httptest.NewRequest("GET", "/echo-notice.ctn", nil)
	for _, c := range w2.Result().Cookies() {
		get2.AddCookie(c)
	}
	w3 := httptest.NewRecorder()
	a.ServeHTTP(w3, get2)
	if !strings.Contains(w3.Body.String(), `notice: ""`) {
		t.Errorf("flash is one-shot; second request must not see it; got:\n%s", w3.Body.String())
	}
}
