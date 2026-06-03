// Package source is the source renderer: a .place file's text dumped
// verbatim as text/plain.
//
// Per dispatch table: serves the .place URL suffix. Useful for
// inspecting which place file matched and what its contents are —
// the equivalent of `cat places/foo.place` via HTTP.
//
// Read-only and stateless. Reads from disk on every call (no caching
// at this layer; OS page cache handles repeat reads).
package source

import (
	"os"
	"path/filepath"
)

// Response is the renderer's realm-neutral output.
type Response struct {
	Status      int
	ContentType string
	Body        string
}

// Renderer reads .place file source from a places directory.
type Renderer struct {
	PlacesDir string
}

// New returns a source renderer reading from placesDir.
func New(placesDir string) *Renderer {
	return &Renderer{PlacesDir: placesDir}
}

// RenderPattern reads <PlacesDir>/<pattern>.place and returns its
// raw text. A missing file returns a 404 response with empty body.
func (r *Renderer) RenderPattern(pattern string) Response {
	path := filepath.Join(r.PlacesDir, pattern+".place")
	raw, err := os.ReadFile(path)
	if err != nil {
		return Response{
			Status:      404,
			ContentType: "text/plain; charset=utf-8",
		}
	}
	return Response{
		Status:      200,
		ContentType: "text/plain; charset=utf-8",
		Body:        string(raw),
	}
}
