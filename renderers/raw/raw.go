// Package raw is the raw renderer: CTN → text/plain passthrough.
//
// Per ACTS-SPEC / dispatch table: serves .ctn / .raw (single container)
// and .placectn (composed place CTN). No acts dispatch, no skinning,
// no page-wrap — the bytes the Core produced are the bytes the client
// receives. Useful for federation producers, debugging, and any
// consumer that wants the CTN wire format directly.
package raw

import (
	"strings"

	"containerist"
)

// Response is the renderer's realm-neutral output.
type Response struct {
	Status      int
	ContentType string
	Body        string
}

// Renderer is the raw renderer. Stateless — a single instance is safe
// to share across goroutines.
type Renderer struct{}

// New returns a raw renderer.
func New() *Renderer { return &Renderer{} }

// RenderContainer dispatches one container via Core.Ctn and returns
// the resulting CTN verbatim as text/plain.
//
// The CTN may itself be a CTN: error block — the adapter inspects
// Response.Body with containerist.IsErrorCTN to decide on HTTP 404,
// or passes through the raw block. This renderer doesn't translate
// errors; it just relays.
func (r *Renderer) RenderContainer(c *containerist.Core, id string, args map[string]any) Response {
	return Response{
		Status:      200,
		ContentType: "text/plain; charset=utf-8",
		Body:        c.Ctn(id, args),
	}
}

// RenderPlace composes a Place into CTN by iterating regions and
// calling Core.Ctn for each container ref. Returns the assembled
// CTN as text/plain — without acts dispatch.
//
// Used for the .placectn URL suffix: "show me what the place
// produces, before the html renderer touches it."
func (r *Renderer) RenderPlace(c *containerist.Core, p containerist.Place, parts []string) Response {
	var sb strings.Builder
	for _, region := range p.Regions {
		// Only fixed-mode regions compose containers (fluid modes stubbed).
		if region.Mode != "fixed" && region.Mode != "" {
			continue
		}
		for _, ref := range region.Containers {
			// Skip prefixed refs (htmx / federation) at the raw layer.
			if ref.Prefix != "" {
				continue
			}
			// Per-container args = place @args + per-line args (later wins).
			args := stringMapToAnyMap(p.Args)
			for k, v := range containerist.ResolveArgs(ref.RawArgs, parts, p.Args) {
				args[k] = v
			}
			ctn := c.Ctn(ref.Name, args)
			sb.WriteString(ctn)
			if !strings.HasSuffix(ctn, "\n") {
				sb.WriteString("\n")
			}
		}
	}
	return Response{
		Status:      200,
		ContentType: "text/plain; charset=utf-8",
		Body:        sb.String(),
	}
}

func stringMapToAnyMap(in map[string]string) map[string]any {
	out := make(map[string]any, len(in))
	for k, v := range in {
		out[k] = v
	}
	return out
}
