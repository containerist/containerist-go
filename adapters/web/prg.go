package web

import (
	"net/http"
	"strings"

	"containerist"
	"containerist/adapters/common"
)

// Auto-PRG (POST → 303 → GET) helpers per ACTS-SPEC §7.1.
//
// A non-HTMX, non-Bearer POST to a place URL (whose place does NOT
// declare `prg: off`) is stashed in the session under
// `_prg_pending[<place_name>]`. The adapter emits 303 See Other to
// the same URL stripped of query. The next GET to that URL consumes
// the stash, overlays it onto arg-lifecycle position 6, and proceeds
// to the mod as if the POST had landed directly. From the mod's
// perspective the args look identical — uniform-invocation pillar
// preserved.
//
// Three bypass conditions skip PRG entirely (the POST runs the mod
// synchronously, returning the response body):
//   - HX-Request: true header — HTMX wants the response, not a redirect
//   - Authorization: Bearer …  — M2M client wants the response
//   - place declares `prg: off` in frontmatter
//
// Suffix routes (.ctn / .raw / .htmx) are mod-routes, not place-routes,
// and are not subject to PRG. They handle POST inline like a direct
// API call.

// shouldAutoPRG reports whether a POST should be stashed-and-redirected
// rather than dispatched directly to the place.
//
// Returns false for any request that isn't an opt-in PRG candidate —
// non-POSTs, HTMX requests, Bearer-authenticated requests, and places
// that declare `prg: off`.
func shouldAutoPRG(r *http.Request, p containerist.Place) bool {
	if r.Method != http.MethodPost {
		return false
	}
	if strings.EqualFold(r.Header.Get("HX-Request"), "true") {
		return false
	}
	if _, hasBearer := common.ParseAuthorizationBearer(r); hasBearer {
		return false
	}
	if prg, ok := p.Raw["prg"].(string); ok && prg == "off" {
		return false
	}
	// Multipart bodies can't be stashed in a session cookie (size
	// limits). Bypass PRG; the mod handles the POST inline. Authors
	// of upload-handling places SHOULD still declare `prg: off`
	// explicitly for clarity, but the framework guarantees correctness.
	if common.IsMultipartRequest(r) {
		return false
	}
	return true
}

// prgCanonicalURL strips the query string from a URL path. Used as the
// 303 Location target — the GET request that follows uses no query
// arguments; everything submitted comes from the consumed stash.
func prgCanonicalURL(rawPath string) string {
	if i := strings.Index(rawPath, "?"); i >= 0 {
		return rawPath[:i]
	}
	return rawPath
}

// prgStashPost stores POST body args into payload under the given
// place name. Overwrites any existing stash for that place (a refresh
// of the form re-submission is the latest intent — older stashes
// belong to abandoned attempts).
//
// Mutates payload in place. Caller is responsible for persisting it
// via writeSessionCookie.
func prgStashPost(payload common.SessionPayload, placeName string, postArgs map[string]any) {
	pending, _ := payload["_prg_pending"].(map[string]any)
	if pending == nil {
		pending = map[string]any{}
	}
	pending[placeName] = postArgs
	payload["_prg_pending"] = pending
}

// prgConsumePending drains and returns the stash for placeName, if any.
// Mutates payload in place: removes that slot from _prg_pending; if
// the map becomes empty after removal, removes _prg_pending entirely.
//
// Returns (consumed map, true) if a stash was found and consumed,
// otherwise (nil, false).
func prgConsumePending(payload common.SessionPayload, placeName string) (map[string]any, bool) {
	pending, _ := payload["_prg_pending"].(map[string]any)
	if pending == nil {
		return nil, false
	}
	slot, ok := pending[placeName].(map[string]any)
	if !ok {
		return nil, false
	}
	delete(pending, placeName)
	if len(pending) == 0 {
		delete(payload, "_prg_pending")
	} else {
		payload["_prg_pending"] = pending
	}
	return slot, true
}
