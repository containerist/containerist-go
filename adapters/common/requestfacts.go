package common

import (
	"net/http"
	"strings"
)

// RequestFacts extracts query string + POST body args from an HTTP
// request, per arg-lifecycle spec steps 5 and 6. POST body parsing is
// limited to application/x-www-form-urlencoded (multipart and raw
// bodies are not auto-extracted at the floor — multipart goes through
// ExtractMultipartArgs).
//
// Reserved keys "q" (Apache rewrite) and "trace" (dev flag) are
// dropped — they are routing/diagnostic facts, not mod inputs.
//
// On collision, POST body wins over query string (later in the
// lifecycle ordering).
func RequestFacts(r *http.Request) map[string]any {
	args := make(map[string]any)
	for k, vs := range r.URL.Query() {
		if k == "q" || k == "trace" {
			continue
		}
		if len(vs) > 0 {
			args[k] = vs[0]
		}
	}
	if r.Method == http.MethodPost || r.Method == http.MethodPut || r.Method == http.MethodPatch {
		ct := r.Header.Get("Content-Type")
		// Allow trailing parameters (charset, boundary), e.g.
		// "application/x-www-form-urlencoded; charset=utf-8".
		bareCT := ct
		if i := strings.Index(bareCT, ";"); i >= 0 {
			bareCT = bareCT[:i]
		}
		bareCT = strings.TrimSpace(strings.ToLower(bareCT))

		switch {
		case bareCT == "application/x-www-form-urlencoded" || bareCT == "":
			if err := r.ParseForm(); err == nil {
				for k, vs := range r.PostForm {
					if k == "q" || k == "trace" {
						continue
					}
					if len(vs) > 0 {
						args[k] = vs[0]
					}
				}
			}
		case bareCT == "multipart/form-data":
			// Parsed in ExtractMultipartArgs (separate helper because
			// it returns typed UploadedFile values, not just strings).
		}
	}
	return args
}
