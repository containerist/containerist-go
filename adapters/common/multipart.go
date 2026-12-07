package common

import (
	"io"
	"net/http"
	"strings"

	"containerist"
)

// IsMultipartRequest reports whether r carries a multipart/form-data
// body. Used by the PRG gate (multipart bypasses PRG — file bodies
// can't be stashed in a session cookie) and by request preparation (to
// decide whether to run multipart parsing).
func IsMultipartRequest(r *http.Request) bool {
	if r.Method != http.MethodPost && r.Method != http.MethodPut && r.Method != http.MethodPatch {
		return false
	}
	ct := r.Header.Get("Content-Type")
	if i := strings.Index(ct, ";"); i >= 0 {
		ct = ct[:i]
	}
	return strings.EqualFold(strings.TrimSpace(ct), "multipart/form-data")
}

// ExtractMultipartArgs parses a multipart/form-data body and returns
// arg-lifecycle position-6 facts: text fields under their name,
// uploaded files under "__file:<name>" as *containerist.UploadedFile.
//
// maxBytes is how many file bytes may stay in memory; 0 (the default)
// sends every non-empty file to a temp file (os.TempDir), which net/http
// removes when the request ends: no file is copied into the heap, and
// it is gone as soon as the mod has stored it. On parse
// error, returns whatever was parsed so far plus the error — callers
// decide whether to surface it (e.g. as a flash + redirect) or fall
// back to no-args.
//
// Reserved keys (q, trace) are dropped, matching RequestFacts.
func ExtractMultipartArgs(r *http.Request, maxBytes int64) (map[string]any, error) {
	if maxBytes < 0 {
		maxBytes = 0
	}
	// A file part bigger than what is left of maxBytes goes whole to a
	// temp file; with 0 that is every file with a byte in it.
	if err := r.ParseMultipartForm(maxBytes); err != nil {
		return nil, err
	}

	args := make(map[string]any)
	if r.MultipartForm == nil {
		return args, nil
	}

	for k, vs := range r.MultipartForm.Value {
		if k == "q" || k == "trace" {
			continue
		}
		if len(vs) > 0 {
			args[k] = vs[0]
		}
	}

	for k, headers := range r.MultipartForm.File {
		if k == "q" || k == "trace" || len(headers) == 0 {
			continue
		}
		fh := headers[0] // first occurrence wins, matching the field-merge convention
		args["__file:"+k] = containerist.NewUploadedFile(
			sanitizeFilename(fh.Filename), fh.Header.Get("Content-Type"), fh.Size,
			func() (io.ReadCloser, error) { return fh.Open() })
	}
	return args, nil
}

// sanitizeFilename strips path separators from a client-supplied
// filename. Pathological clients can put `..` or `/` in the Filename
// field — we collapse everything to its base.
func sanitizeFilename(name string) string {
	if i := strings.LastIndexAny(name, `/\`); i >= 0 {
		name = name[i+1:]
	}
	return name
}
