package common

import (
	"io"
	"mime/multipart"
	"net/http"
	"strings"

	"containerist"
)

// MaxMultipartBodyBytes caps the in-memory buffer for multipart
// uploads. Adapters that need larger uploads pass a larger maxBytes to
// ExtractMultipartArgs. The default keeps memory bounded for typical
// RetroPie ROMs and config files.
const MaxMultipartBodyBytes = 32 << 20 // 32 MiB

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
// Memory cap from maxBytes (0 → MaxMultipartBodyBytes). On parse
// error, returns whatever was parsed so far plus the error — callers
// decide whether to surface it (e.g. as a flash + redirect) or fall
// back to no-args.
//
// Reserved keys (q, trace) are dropped, matching RequestFacts.
func ExtractMultipartArgs(r *http.Request, maxBytes int64) (map[string]any, error) {
	if maxBytes <= 0 {
		maxBytes = MaxMultipartBodyBytes
	}
	// r.ParseMultipartForm buffers up to maxBytes in memory, spills
	// the rest to /tmp. We want in-memory only for the floor, so
	// pass maxBytes as the in-memory cap; over-cap parts spill to
	// disk but we still serve them via os.ReadFile.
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
		fileBytes, ferr := readMultipartFile(fh)
		if ferr != nil {
			// Skip this file but keep going — partial parse is more
			// useful than total failure.
			continue
		}
		args["__file:"+k] = &containerist.UploadedFile{
			Filename:    sanitizeFilename(fh.Filename),
			ContentType: fh.Header.Get("Content-Type"),
			Content:     fileBytes,
		}
	}
	return args, nil
}

// readMultipartFile reads one multipart file part into memory.
func readMultipartFile(fh *multipart.FileHeader) ([]byte, error) {
	f, err := fh.Open()
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return io.ReadAll(f)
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
