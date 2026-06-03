package spa

import (
	"fmt"
	"net/http"

	"containerist"
)

// serveSpec handles GET /api/places{path}.spec.
//
// parts is the SplitPath of the path after the API prefix, e.g.
// ["places","retropie","nes"] for /api/places/retropie/nes.spec. The
// leading "places" segment is the namespace marker; the remainder is
// the user's navigation path, resolved to a place pattern.
//
// /api/places.spec (parts == ["places"]) resolves the index place.
func (a *Adapter) serveSpec(w http.ResponseWriter, r *http.Request, parts []string) {
	if len(parts) == 0 || parts[0] != "places" {
		http.NotFound(w, r)
		return
	}
	navParts := parts[1:]

	if containerist.IsHeadless(a.PlacesDir) {
		http.NotFound(w, r)
		return
	}
	pattern := containerist.ResolvePlace(navParts, containerist.FilePlaceExists(a.PlacesDir))
	if pattern == "" {
		http.NotFound(w, r)
		return
	}
	p, err := containerist.LoadPlace(a.PlacesDir, pattern, navParts)
	if err != nil {
		http.Error(w, fmt.Sprintf("place load: %v", err), http.StatusInternalServerError)
		return
	}

	_, sess := a.prepareRequest(r)
	resp := a.Spec.RenderPlace(a.Core, p, navParts)
	a.persistSession(w, sess)
	writeCTN(w, resp.Status, resp.ContentType, resp.Body)
}
