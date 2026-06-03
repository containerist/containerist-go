// Package placespec is the place-spec renderer for the SPA wire.
//
// It serializes a resolved Place as a single "CTN: place" block
// describing a screen's STRUCTURE: regions in declaration order, each
// with an ordered list of container refs and their resolved per-line
// args. It does NOT compose container content — the floater fetches
// each container itself via the spa adapter's .ctn endpoint.
//
// The block's frontmatter is emitted as YAML (via yaml.Marshal of typed
// structs) so it round-trips through containerist.ParseCTN. The "@args"
// key is YAML-reserved-prefixed and is quoted by the emitter.
//
// Refresh hints: a place author expresses auto-refresh by adding a
// reserved per-line arg named "refresh" (e.g.
// "retropie-games?system={{system}}&refresh=5s"). The renderer lifts it
// out of the container's args into a distinct "refresh" field, so it
// drives the floater's polling without ever reaching the mod.
package placespec

import (
	"fmt"
	"strings"

	"containerist"

	"gopkg.in/yaml.v3"
)

// Response is the renderer's realm-neutral output (mirrors raw.Response).
type Response struct {
	Status      int
	ContentType string
	Body        string
}

// Renderer is the place-spec renderer. Stateless — safe to share.
type Renderer struct{}

// New returns a place-spec renderer.
func New() *Renderer { return &Renderer{} }

// placeSpec is the wire frontmatter for a "CTN: place" block. Field
// order here is the emitted key order: name, @args, title, regions.
type placeSpec struct {
	Name    string            `yaml:"name"`
	AtArgs  map[string]string `yaml:"@args,omitempty"`
	Title   string            `yaml:"title,omitempty"`
	Columns []string          `yaml:"columns,omitempty"`
	Regions []regionSpec      `yaml:"regions,omitempty"`
}

type regionSpec struct {
	Name       string          `yaml:"name"`
	Containers []containerSpec `yaml:"containers"`
}

type containerSpec struct {
	Name    string            `yaml:"name"`
	Args    map[string]string `yaml:"args,omitempty"`
	Refresh string            `yaml:"refresh,omitempty"`
}

// RenderPlace serializes a resolved Place as a single CTN: place block.
//
// c is unused (no composition happens here) but kept for signature
// symmetry with the other renderers. parts are the URL parts, threaded
// into per-line arg resolution alongside the place's @args bindings.
func (r *Renderer) RenderPlace(_ *containerist.Core, p containerist.Place, parts []string) Response {
	spec := placeSpec{
		Name:    p.Name,
		AtArgs:  p.Args,
		Regions: make([]regionSpec, 0, len(p.Regions)),
	}
	if t, ok := p.Raw["title"].(string); ok && t != "" {
		spec.Title = t
	}
	// `columns:` — the ordered stack-ref chain for this view (the SPA
	// column cascade). A place may declare columns instead of (or beside)
	// regions; the client seeds its column stack from these.
	if raw, ok := p.Raw["columns"].([]any); ok {
		for _, c := range raw {
			if s, ok := c.(string); ok {
				spec.Columns = append(spec.Columns, s)
			}
		}
	}

	for _, region := range p.Regions {
		rs := regionSpec{
			Name:       region.Name,
			Containers: make([]containerSpec, 0, len(region.Containers)),
		}
		for _, ref := range region.Containers {
			cs := containerSpec{Name: ref.Name}
			resolved := containerist.ResolveArgs(ref.RawArgs, parts, p.Args)
			if refresh, ok := resolved["refresh"]; ok {
				cs.Refresh = refresh
				delete(resolved, "refresh")
			}
			if len(resolved) > 0 {
				cs.Args = resolved
			}
			rs.Containers = append(rs.Containers, cs)
		}
		spec.Regions = append(spec.Regions, rs)
	}

	front, err := yaml.Marshal(spec)
	if err != nil {
		// Should not happen for these plain types; surface as a CTN error.
		return Response{
			Status:      500,
			ContentType: "text/ctn; charset=utf-8",
			Body:        fmt.Sprintf("CTN: error\ncode: 500\nmessage: place spec marshal: %v\n---\n", err),
		}
	}

	var sb strings.Builder
	sb.WriteString("CTN: place\n")
	sb.Write(front)
	sb.WriteString("---\n")
	return Response{
		Status:      200,
		ContentType: "text/ctn; charset=utf-8",
		Body:        sb.String(),
	}
}
