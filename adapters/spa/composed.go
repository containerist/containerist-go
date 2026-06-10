package spa

import (
	"net/http"

	"containerist"
	"containerist/adapters/common"
)

// serveContainer handles GET/POST /api/{name}.ctn.
//
// The namespace is flat: {name} is a mod or static container id (mod
// wins on collision, per Core.Ctn). Args come from the query string
// (GET) or the form/multipart body (POST) via prepareRequest.
//
// For a GET, the response is the container's CTN (one or more blocks).
// For a POST, the mod's P2 response — flash/navigate act-like blocks
// plus fresh content blocks — is relayed verbatim; the floater
// interprets it client-side. The raw renderer runs no act dispatch, so
// only the sliding-window session cookie is persisted.
//
// Exception: a form POST carrying a hidden _return field opts into
// Post-Redirect-Get (no-JS browser path). The adapter stashes the
// mod's CTN: flash blocks in the session and 303s to _return. The
// refreshed-content CTN is discarded — the follow-up GET re-renders
// the page. Programmatic/XHR callers send no _return and keep
// receiving verbatim CTN, so the realm-neutral wire contract is
// unchanged for them.
func (a *Adapter) serveContainer(w http.ResponseWriter, r *http.Request, parts []string) {
	if len(parts) == 0 {
		http.NotFound(w, r)
		return
	}
	name := parts[len(parts)-1]

	args, st := a.prepareRequest(r)
	// `_return` is a reserved wire arg (WIRE-SPEC §6): the adapter
	// consumes it and it must never reach the mod. Schema filtering
	// would drop it for schema-registered mods, but a schema-less mod
	// receives args unfiltered — so delete it here, unconditionally.
	ret, _ := args["_return"].(string)
	delete(args, "_return")
	resp := a.Raw.RenderContainer(a.Core, name, args)
	if isContainerNotFound(resp.Body) {
		http.NotFound(w, r)
		return
	}

	// No-JS browser PRG (opt-in). A form POST carrying a hidden `_return`
	// field gets Post-Redirect-Get: stash the mod's CTN: flash blocks in
	// the session, then 303 to the return URL. The refreshed-content CTN
	// is discarded — the follow-up GET re-renders the page. Programmatic
	// and XHR callers send no `_return` and receive the CTN verbatim, so
	// the realm-neutral wire contract is unchanged for them.
	if r.Method == http.MethodPost && isSafeReturnPath(ret) {
		payload, _ := common.ApplySessionMutations(st.payload, nil, extractFlash(resp.Body), st.drained)
		_ = common.WriteSessionCookie(w, payload, a.SecureCookies, a.SessionTTL)
		w.Header().Set("Location", ret)
		w.WriteHeader(http.StatusSeeOther)
		return
	}

	a.persistSession(w, st)
	// The raw renderer labels its output text/plain; on the SPA wire it
	// is CTN. Re-label so the client's content-type expectations hold.
	writeCTN(w, resp.Status, "text/ctn; charset=utf-8", resp.Body)
}

// isSafeReturnPath reports whether s is a safe same-origin redirect target.
// Accepts a relative path beginning with "/" but rejects protocol-relative
// URLs ("//host/...") and absolute URLs ("scheme://..."), which could redirect
// users off-origin (open redirect).
func isSafeReturnPath(s string) bool {
	if len(s) == 0 || s[0] != '/' {
		return false
	}
	if len(s) > 1 && s[1] == '/' {
		return false // protocol-relative //host/path
	}
	for i := 0; i+2 < len(s); i++ {
		if s[i] == ':' && s[i+1] == '/' && s[i+2] == '/' {
			return false // absolute URL with scheme
		}
	}
	return true
}

// extractFlash pulls CTN: flash blocks out of a mod's output and converts
// them to session FlashEntry values for stashing during PRG.
func extractFlash(ctn string) []common.FlashEntry {
	var out []common.FlashEntry
	for _, b := range containerist.ParseCTN(ctn) {
		if b.Type != "flash" {
			continue
		}
		m, ok := b.Fields.(map[string]any)
		if !ok {
			continue
		}
		key, _ := m["key"].(string)
		if key == "" {
			continue
		}
		msg, _ := m["msg"].(string)
		out = append(out, common.FlashEntry{Key: key, Msg: msg})
	}
	return out
}
