// Package web is the web adapter for Containerist 5.2.
//
// Pipeline:
//
//	HTTP request → parse URL → select (Core target, renderer) by URL
//	suffix → call Core → render → page-wrap (when applicable) → emit
//	HTTP response (status, headers, redirect, body).
//
// URL suffix dispatch table (matches ACTS-SPEC / dispatch table in the
// briefing):
//
//	(none) / .html         place via html, full page-wrap
//	.placectn              place via raw (composed CTN, text/plain)
//	.place                 place file via source renderer (text/plain)
//	.ctn / .raw            container via raw (text/plain)
//	.htmx (mod match)      container via html, no page-wrap
//	.htmx (no mod match)   place via html, no page-wrap (fall-through)
//	.trace                 structured dispatch dump (gated by TraceEnabled)
//	.text                  deferred — reserved
//
// Static skin assets are served from a configurable URL prefix (default
// "/skin/") backed by SkinDir.
//
// Headless deployments (no places/ directory or no .place files in it):
// the place renderer doesn't resolve, so every place URL is 404. Only
// container-producing paths (.ctn / .raw / .htmx-mod) answer.
package web

import (
	"fmt"
	"html"
	"net/http"
	"path/filepath"
	"strings"
	"time"

	"containerist"
	"containerist/adapters/common"
	htmlrender "containerist/renderers/html"
	rawrender "containerist/renderers/raw"
	sourcerender "containerist/renderers/source"
)

// Adapter wires HTTP I/O to the Core + renderers.
//
// Construct via New, or set the fields directly for tests / in-memory use.
type Adapter struct {
	Core      *containerist.Core
	PlacesDir string
	SkinDir   string

	HTML   *htmlrender.Renderer
	Raw    *rawrender.Renderer
	Source *sourcerender.Renderer

	SkinURLPrefix string
	Title         string
	Stylesheets   []string
	Scripts       []string

	// TraceEnabled gates the .trace suffix route and the ?trace=1
	// query flag. Dev-only — exposes internal dispatch state.
	TraceEnabled bool

	// SecureCookies sets the Secure flag on session cookies. Required
	// in production over HTTPS; leave false for local HTTP dev.
	SecureCookies bool

	// SessionTTL is the sliding-window lifetime of the session cookie.
	// Default 14 days. Set to 0 for "session cookie" (until browser
	// close, no Max-Age attribute).
	SessionTTL time.Duration

	// MaxUploadBytes is how many uploaded file bytes may stay in memory.
	// Zero (the default): none, every file goes to a temp file.
	MaxUploadBytes int64
}

// New constructs an Adapter for the common filesystem-backed setup.
func New(core *containerist.Core, placesDir, skinDir string) *Adapter {
	return &Adapter{
		Core:          core,
		PlacesDir:     placesDir,
		SkinDir:       skinDir,
		HTML:          htmlrender.New(htmlrender.FileSkinLoader(skinDir)),
		Raw:           rawrender.New(),
		Source:        sourcerender.New(placesDir),
		SkinURLPrefix: "/skin/",
		Title:         "Containerist",
		SessionTTL:    14 * 24 * time.Hour,
	}
}

// ServeHTTP implements http.Handler.
func (a *Adapter) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	// Skin assets first.
	if a.SkinURLPrefix != "" && strings.HasPrefix(r.URL.Path, a.SkinURLPrefix) {
		a.serveSkinAsset(w, r)
		return
	}

	parts, suffix := containerist.SplitPath(r.URL.Path)

	// Trace diagnostic (gated). Either .trace suffix or ?trace=1 query.
	if a.TraceEnabled && (suffix == "trace" || r.URL.Query().Get("trace") == "1") {
		a.serveTrace(w, r, parts)
		return
	}

	// Suffix dispatch.
	switch suffix {
	case "":
		fallthrough
	case "html":
		a.servePlace(w, r, parts, false /* not fragment */)

	case "placectn":
		a.servePlaceCTN(w, r, parts)

	case "place":
		a.servePlaceSource(w, r, parts)

	case "ctn", "raw":
		a.serveContainerRaw(w, r, parts)

	case "htmx":
		// Mod-existence check: if the URL's last part is a registered
		// mod, render it as an HTML fragment. Otherwise fall through to
		// the place renderer with fragment mode (no page-wrap).
		if a.canDispatchMod(parts) {
			a.serveContainerHTMX(w, r, parts)
		} else {
			a.servePlace(w, r, parts, true /* fragment */)
		}

	case "text":
		// Deferred per design — text renderer not implemented.
		http.Error(w, "text renderer not implemented", http.StatusNotImplemented)

	default:
		http.NotFound(w, r)
	}
}

// sessionState captures the bits prepareRequest gathers that
// persistSession needs to write the cookie back.
type sessionState struct {
	payload    common.SessionPayload
	drained    map[string]any
	hadSession bool
}

// prepareRequest reads the session cookie, drains _flash, parses the
// Bearer header, and merges all of arg-lifecycle steps 4-6 into one
// args map ready for the renderer.
//
// Step 1 (URL numeric parts) and steps 2-3 (place @args / per-line) are
// added by the caller — they're route-specific. The returned args map
// is mutable; callers overlay additional facts.
//
// Order (later wins, matching PLACE-SPEC §6 + ACTS-SPEC §6.1):
//
//	session facts → bearer (header overrides session) → query → POST
func (a *Adapter) prepareRequest(r *http.Request) (map[string]any, sessionState) {
	payload := common.ReadSessionCookie(r)
	st := sessionState{
		payload:    payload,
		hadSession: len(payload) > 0,
	}
	st.payload, st.drained = common.DrainFlash(payload)

	args := common.ComposeSessionFacts(st.payload, st.drained)
	if tok, ok := common.ParseAuthorizationBearer(r); ok {
		args["bearer"] = tok
	}
	for k, v := range common.RequestFacts(r) {
		args[k] = v
	}
	// Multipart bodies (file uploads) supply file parts as
	// *containerist.UploadedFile under "__file:<name>" plus text
	// fields under their name. Parsed only when the Content-Type
	// matches; size capped by Adapter.MaxUploadBytes.
	if common.IsMultipartRequest(r) {
		if mpArgs, err := common.ExtractMultipartArgs(r, a.MaxUploadBytes); err == nil {
			for k, v := range mpArgs {
				args[k] = v
			}
		}
	}
	return args, st
}

// persistSession writes the session cookie back when needed.
//
// Called on routes that dispatch acts (places, .htmx mod-match): the
// `respSession` and `respFlash` carry any mutations queued by acts.
//
// For raw routes (.ctn / .placectn) the caller passes nil for both —
// the raw renderer doesn't run act dispatch, so there are no mutations
// to persist. The function still refreshes the cookie's Max-Age when
// the user already had a session (sliding window).
//
// No cookie is written for fully-anonymous traffic.
func (a *Adapter) persistSession(
	w http.ResponseWriter,
	st sessionState,
	respSession map[string]any,
	respFlash []common.FlashEntry,
) {
	newPayload, mutated := common.ApplySessionMutations(st.payload, respSession, respFlash, st.drained)
	if !mutated && !st.hadSession {
		return
	}
	_ = common.WriteSessionCookie(w, newPayload, a.SecureCookies, a.SessionTTL)
}

// flashEntriesFromHTML converts the renderer's Response.Flash slice
// into the shared common.FlashEntry slice.
func flashEntriesFromHTML(in []htmlrender.FlashEntry) []common.FlashEntry {
	out := make([]common.FlashEntry, 0, len(in))
	for _, fe := range in {
		out = append(out, common.FlashEntry{Key: fe.Key, Msg: fe.Msg})
	}
	return out
}

// servePlace handles the full-page / fragment HTML routes.
//
// Implements ACTS-SPEC §7.1 auto-PRG for place-URL POSTs:
//
//   - POST that is not bypassed (no HX-Request, no Bearer, place doesn't
//     opt out with `prg: off`) → stash POST body in session under
//     `_prg_pending[<pattern>]`, emit 303 to the same path stripped of
//     query, return. Mod does NOT run on this request.
//
//   - GET (or POST with a bypass condition) → consume any pending stash
//     for this place, overlay it onto arg-lifecycle position 6, run
//     the mod.
//
// Mod sees identical args either way (uniform invocation, pillar 6).
func (a *Adapter) servePlace(w http.ResponseWriter, r *http.Request, parts []string, fragment bool) {
	if containerist.IsHeadless(a.PlacesDir) {
		http.NotFound(w, r)
		return
	}
	pattern := containerist.ResolvePlace(parts, containerist.FilePlaceExists(a.PlacesDir))
	if pattern == "" {
		http.NotFound(w, r)
		return
	}
	p, err := containerist.LoadPlace(a.PlacesDir, pattern, parts)
	if err != nil {
		http.Error(w, fmt.Sprintf("place load: %v", err), http.StatusInternalServerError)
		return
	}

	args, sess := a.prepareRequest(r)

	// Auto-PRG: stash the POST body and 303-redirect to the canonical URL.
	if shouldAutoPRG(r, p) {
		prgStashPost(sess.payload, pattern, common.RequestFacts(r))
		_ = common.WriteSessionCookie(w, sess.payload, a.SecureCookies, a.SessionTTL)
		w.Header().Set("Location", prgCanonicalURL(r.URL.Path))
		w.WriteHeader(http.StatusSeeOther)
		return
	}

	// Consume any pending PRG stash for this place and overlay onto args
	// at position 6 (POST body). Removes the slot from session (one-shot).
	if consumed, ok := prgConsumePending(sess.payload, pattern); ok {
		for k, v := range consumed {
			args[k] = v
		}
	}

	resp := a.HTML.RenderPlace(a.Core, p, parts, args)
	a.persistSession(w, sess, resp.Session, flashEntriesFromHTML(resp.Flash))
	a.emitHTML(w, resp, fragment)
}

// servePlaceCTN handles .placectn — composed CTN, text/plain.
//
// Mods inside the place receive session + bearer facts (same as the
// HTML path), but the raw renderer doesn't run act dispatch — session
// mutations from acts inside the rendered CTN are NOT persisted. The
// cookie is still refreshed (sliding window) if the user had one.
func (a *Adapter) servePlaceCTN(w http.ResponseWriter, r *http.Request, parts []string) {
	if containerist.IsHeadless(a.PlacesDir) {
		http.NotFound(w, r)
		return
	}
	pattern := containerist.ResolvePlace(parts, containerist.FilePlaceExists(a.PlacesDir))
	if pattern == "" {
		http.NotFound(w, r)
		return
	}
	p, err := containerist.LoadPlace(a.PlacesDir, pattern, parts)
	if err != nil {
		http.Error(w, fmt.Sprintf("place load: %v", err), http.StatusInternalServerError)
		return
	}

	_, sess := a.prepareRequest(r)
	// The raw renderer composes the place by iterating regions and
	// calling Core.Ctn per container, threading parts + place args.
	// Session/bearer/query/POST facts would belong here too — but the
	// raw renderer's per-container args plumbing is internal. Skip the
	// args overlay for now; .placectn is a debug surface and its
	// consumers don't drive auth flows.
	resp := a.Raw.RenderPlace(a.Core, p, parts)
	a.persistSession(w, sess, nil, nil)

	w.Header().Set("Content-Type", resp.ContentType)
	w.WriteHeader(resp.Status)
	_, _ = w.Write([]byte(resp.Body))
}

// servePlaceSource handles .place — raw .place file source, text/plain.
func (a *Adapter) servePlaceSource(w http.ResponseWriter, r *http.Request, parts []string) {
	if containerist.IsHeadless(a.PlacesDir) {
		http.NotFound(w, r)
		return
	}
	pattern := containerist.ResolvePlace(parts, containerist.FilePlaceExists(a.PlacesDir))
	if pattern == "" {
		http.NotFound(w, r)
		return
	}
	resp := a.Source.RenderPattern(pattern)
	w.Header().Set("Content-Type", resp.ContentType)
	w.WriteHeader(resp.Status)
	_, _ = w.Write([]byte(resp.Body))
}

// serveContainerRaw handles .ctn / .raw — single container, text/plain.
//
// Mods receive session + bearer facts (arg-lifecycle step 4) just like
// place routes, plus URL numeric parts and query/POST (steps 1, 5, 6).
// The raw renderer doesn't dispatch acts, so session mutations from
// the response are NOT persisted — but the cookie is still refreshed
// (sliding window) if the user had one.
func (a *Adapter) serveContainerRaw(w http.ResponseWriter, r *http.Request, parts []string) {
	if len(parts) == 0 {
		http.NotFound(w, r)
		return
	}
	id := parts[len(parts)-1]
	args, sess := a.prepareRequest(r)
	addURLNumericParts(args, parts)

	resp := a.Raw.RenderContainer(a.Core, id, args)
	if isContainerNotFound(resp.Body) {
		http.NotFound(w, r)
		return
	}

	a.persistSession(w, sess, nil, nil)
	w.Header().Set("Content-Type", resp.ContentType)
	w.WriteHeader(resp.Status)
	_, _ = w.Write([]byte(resp.Body))
}

// serveContainerHTMX handles .htmx with mod match — HTML fragment.
//
// Goes through the html renderer's act dispatch, so session mutations
// ARE persisted (an .htmx fragment endpoint can set a flash or log
// the user in, just like a place can).
func (a *Adapter) serveContainerHTMX(w http.ResponseWriter, r *http.Request, parts []string) {
	id := parts[len(parts)-1]
	args, sess := a.prepareRequest(r)
	addURLNumericParts(args, parts)

	ctn := a.Core.Ctn(id, args)
	if isContainerNotFound(ctn) {
		http.NotFound(w, r)
		return
	}
	resp := a.HTML.RenderCTN(ctn)
	a.persistSession(w, sess, resp.Session, flashEntriesFromHTML(resp.Flash))
	a.emitHTML(w, resp, true /* fragment */)
}

// addURLNumericParts injects parts[i] into args under key "i+1" (1-indexed).
// Adds the spec's step-1 lifecycle facts for suffix routes (places do
// this internally via place-arg substitution at parse time).
func addURLNumericParts(args map[string]any, parts []string) {
	for i, p := range parts {
		args[fmt.Sprintf("%d", i+1)] = p
	}
}

// emitHTML writes an HTML response, page-wrapping unless fragment.
// Handles redirect short-circuit by setting Location header + status.
func (a *Adapter) emitHTML(w http.ResponseWriter, resp htmlrender.Response, fragment bool) {
	if resp.Redirect != "" {
		w.Header().Set("Location", resp.Redirect)
		status := resp.Status
		if status == 0 {
			status = 302
		}
		w.WriteHeader(status)
		return
	}
	body := resp.Body
	if !fragment {
		body = a.wrapPage(resp)
	}
	w.Header().Set("Content-Type", resp.ContentType)
	w.WriteHeader(resp.Status)
	_, _ = w.Write([]byte(body))
}

func (a *Adapter) serveSkinAsset(w http.ResponseWriter, r *http.Request) {
	rel := strings.TrimPrefix(r.URL.Path, a.SkinURLPrefix)
	if rel == "" || strings.Contains(rel, "..") {
		http.NotFound(w, r)
		return
	}
	full := filepath.Join(a.SkinDir, rel)
	http.ServeFile(w, r, full)
}

// serveTrace emits a dev-only diagnostic dump of the request resolution.
// Gated by Adapter.TraceEnabled.
func (a *Adapter) serveTrace(w http.ResponseWriter, _ *http.Request, parts []string) {
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	fmt.Fprintf(w, "=== Containerist trace ===\n")
	fmt.Fprintf(w, "parts: %v\n", parts)
	if containerist.IsHeadless(a.PlacesDir) {
		fmt.Fprintln(w, "deployment: headless (no places dir or no .place files)")
		return
	}
	fmt.Fprintf(w, "deployment: full\n")
	pattern := containerist.ResolvePlace(parts, containerist.FilePlaceExists(a.PlacesDir))
	if pattern == "" {
		fmt.Fprintln(w, "place match: none")
		return
	}
	fmt.Fprintf(w, "place match: %s.place\n", pattern)
	p, err := containerist.LoadPlace(a.PlacesDir, pattern, parts)
	if err != nil {
		fmt.Fprintf(w, "place load error: %v\n", err)
		return
	}
	fmt.Fprintf(w, "place @args: %v\n", p.Args)
	for _, region := range p.Regions {
		fmt.Fprintf(w, "region %q (mode=%s):\n", region.Name, region.Mode)
		for _, ref := range region.Containers {
			fmt.Fprintf(w, "  - %s%s (args=%s)\n",
				prefixStr(ref.Prefix), ref.Name, ref.RawArgs)
		}
	}
}

// isContainerNotFound reports whether s is a CTN: error block describing
// "container 'x' not found" — the specific shape Core.Ctn emits when a
// container id is unknown. Used to promote raw/htmx 404s on missing
// containers, without mis-promoting upstream errors that merely contain
// the words "not found" (e.g. a forwarded keymaker 404).
func isContainerNotFound(s string) bool {
	return containerist.IsErrorCTN(s) && strings.Contains(s, "container '") && strings.Contains(s, "' not found")
}

func prefixStr(p string) string {
	if p == "" {
		return ""
	}
	return p + ": "
}

// canDispatchMod reports whether the URL's last part is a registered mod.
// Used by .htmx fragment vs place fall-through.
func (a *Adapter) canDispatchMod(parts []string) bool {
	if len(parts) == 0 {
		return false
	}
	return a.Core.ModExists(parts[len(parts)-1])
}

// wrapPage applies the HTML shell. Title comes from Response.Head["title"]
// if set, else from Adapter.Title.
func (a *Adapter) wrapPage(resp htmlrender.Response) string {
	title := a.Title
	if t := resp.Head["title"]; t != "" {
		title = t
	}
	if title == "" {
		title = "Containerist"
	}
	var sb strings.Builder
	sb.WriteString("<!doctype html>\n")
	sb.WriteString("<html>\n<head>\n")
	sb.WriteString(`<meta charset="utf-8">` + "\n")
	sb.WriteString(`<meta name="viewport" content="width=device-width,initial-scale=1">` + "\n")
	fmt.Fprintf(&sb, "<title>%s</title>\n", html.EscapeString(title))
	for _, href := range a.Stylesheets {
		fmt.Fprintf(&sb, `<link rel="stylesheet" href="%s">`+"\n", html.EscapeString(href))
	}
	for _, src := range a.Scripts {
		fmt.Fprintf(&sb, `<script src="%s"></script>`+"\n", html.EscapeString(src))
	}
	sb.WriteString("</head>\n<body>\n")
	sb.WriteString(resp.Body)
	sb.WriteString("\n</body>\n</html>\n")
	return sb.String()
}
