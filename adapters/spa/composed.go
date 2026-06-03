package spa

import (
	"net/http"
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
func (a *Adapter) serveContainer(w http.ResponseWriter, r *http.Request, parts []string) {
	if len(parts) == 0 {
		http.NotFound(w, r)
		return
	}
	name := parts[len(parts)-1]

	args, sess := a.prepareRequest(r)
	resp := a.Raw.RenderContainer(a.Core, name, args)
	if isContainerNotFound(resp.Body) {
		http.NotFound(w, r)
		return
	}

	a.persistSession(w, sess)
	// The raw renderer labels its output text/plain; on the SPA wire it
	// is CTN. Re-label so the client's content-type expectations hold.
	writeCTN(w, resp.Status, "text/ctn; charset=utf-8", resp.Body)
}
