// Package spa is the SPA adapter: CTN-over-HTTP for the Floater client.
//
// carter-server is pure wire: every route is a CTN endpoint and
// APIPrefix defaults to "" (the adapter owns all paths). Routing is by
// suffix + the places/ / stacks/ namespaces. All responses are CTN
// (text/ctn):
//
//	GET  /places{path}.spec   place spec (structure only) via placespec
//	GET  /{name}.ctn[?args]   single container/mod via raw
//	POST /{name}.ctn          mutation (form/multipart body) via raw
//	GET  /{name}.events       SSE placeholder — 501 for now
//
// The floater bundle is served separately (Vite dev / static host in
// prod) — this server does not serve it. For a future single-origin
// deployment, set APIPrefix to "/api/" and mount a static handler on
// the rest.
//
// Unlike adapters/web, the SPA adapter does NOT page-wrap, serve skins,
// run auto-PRG, dispatch .htmx, or honor the suffix-zoo. The floater
// does its own routing; everything is a fetch. Mutations follow the P2
// pattern: the mod returns a CTN stream (flash/navigate act-like blocks
// + fresh content blocks) which the raw renderer relays verbatim — the
// floater interprets it client-side. No server-side act dispatch is
// needed, so (as with web's raw routes) only the sliding-window session
// cookie is persisted.
//
// Shared HTTP machinery (session crypto, Bearer, multipart, urlencoded
// facts) comes from adapters/common.
package spa

import (
	"net/http"
	"strings"
	"time"

	"containerist"
	"containerist/adapters/common"
	"containerist/renderers/placespec"
	rawrender "containerist/renderers/raw"
)

// Adapter wires HTTP I/O to the Core + the spec/raw renderers.
type Adapter struct {
	Core      *containerist.Core
	PlacesDir string

	Spec *placespec.Renderer
	Raw  *rawrender.Renderer

	// APIPrefix is an optional URL prefix this adapter answers under.
	// Default "" means the adapter owns every path (pure-wire server).
	// Set to e.g. "/api/" for a single-origin deployment that also
	// serves a static bundle; requests outside the prefix then 404.
	APIPrefix string

	// SecureCookies sets the Secure flag on session cookies. Required
	// in production over HTTPS; leave false for local HTTP dev.
	SecureCookies bool

	// SessionTTL is the sliding-window lifetime of the session cookie.
	// Default 14 days. Zero → session cookie (until browser close).
	SessionTTL time.Duration

	// MaxUploadBytes is how many uploaded file bytes may stay in memory.
	// Zero (the default): none, every file goes to a temp file.
	MaxUploadBytes int64
}

// New constructs an Adapter for the common filesystem-backed setup.
func New(core *containerist.Core, placesDir string) *Adapter {
	return &Adapter{
		Core:       core,
		PlacesDir:  placesDir,
		Spec:       placespec.New(),
		Raw:        rawrender.New(),
		SessionTTL: 14 * 24 * time.Hour,
	}
}

// ServeHTTP implements http.Handler.
func (a *Adapter) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if a.APIPrefix != "" && !strings.HasPrefix(r.URL.Path, a.APIPrefix) {
		http.NotFound(w, r)
		return
	}
	rest := strings.TrimPrefix(r.URL.Path, a.APIPrefix)
	parts, suffix := containerist.SplitPath(rest)

	switch suffix {
	case "spec":
		a.serveSpec(w, r, parts)
	case "ctn":
		a.serveContainer(w, r, parts)
	case "events":
		// Reserved for SSE. Deferred per the design doc.
		http.Error(w, "events endpoint not implemented", http.StatusNotImplemented)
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
// Bearer header, and merges query + POST/multipart body into one args
// map ready for Core.Ctn. Mirrors adapters/web minus the PRG path.
//
// Order (later wins): session facts → bearer → query → POST → multipart.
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
	if common.IsMultipartRequest(r) {
		if mpArgs, err := common.ExtractMultipartArgs(r, a.MaxUploadBytes); err == nil {
			for k, v := range mpArgs {
				args[k] = v
			}
		}
	}
	return args, st
}

// persistSession refreshes the session cookie (sliding window) and
// applies any drained-flash clearing. The SPA wire carries no
// server-side act dispatch, so respSession/respFlash are always nil —
// the parameters are kept for symmetry and future use.
func (a *Adapter) persistSession(w http.ResponseWriter, st sessionState) {
	newPayload, mutated := common.ApplySessionMutations(st.payload, nil, nil, st.drained)
	if !mutated && !st.hadSession {
		return
	}
	_ = common.WriteSessionCookie(w, newPayload, a.SecureCookies, a.SessionTTL)
}

// isContainerNotFound reports whether s is the specific CTN: error block
// Core.Ctn emits for an unknown container id (so we promote it to a 404
// without mis-promoting upstream errors that merely say "not found").
func isContainerNotFound(s string) bool {
	return containerist.IsErrorCTN(s) &&
		strings.Contains(s, "container '") &&
		strings.Contains(s, "' not found")
}

func writeCTN(w http.ResponseWriter, status int, contentType, body string) {
	w.Header().Set("Content-Type", contentType)
	w.WriteHeader(status)
	_, _ = w.Write([]byte(body))
}
