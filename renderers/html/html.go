// Package html is the HTML renderer for Containerist 5.2.
//
// It composes a Place into HTML by iterating regions in declaration
// order, calling Core.Ctn for each container reference, parsing the
// returned CTN into blocks, and dispatching each block to an act
// handler.
//
// The seven core acts live in sibling files (one act = one file =
// one block type — ACTS-SPEC §5):
//
//	act_skin.go         — default; mustache-render skin/<type>.html
//	act_error.go        — set status, render error block
//	act_redirect.go     — set Redirect + status, short-circuit
//	act_content_type.go — override Response.ContentType
//	act_session.go      — queue session mutations (stub)
//	act_flash.go        — queue flash entries (stub)
//	act_title.go        — write Head["title"]
//
// The renderer is realm-free — it returns a Response describing the
// effect. The web adapter performs the HTTP emit.
//
// Multi-region places get `<div data-region="name">…</div>` wrappers
// around each region's body. Single-region places (the normalized
// "main" region from a `containers:` form) emit no wrapper.
package html

import (
	"fmt"
	"html"
	"strconv"
	"strings"

	"containerist"
)

// Renderer renders Place objects to HTML.
type Renderer struct {
	skins SkinLoader
}

// New returns a renderer backed by skinLoader.
func New(skinLoader SkinLoader) *Renderer {
	return &Renderer{skins: skinLoader}
}

// RenderPlace composes a Place and dispatches blocks to acts.
//
// parts are the URL parts at request time, threaded through to
// per-line arg resolution. The Place's Args (from @args) were already
// substituted at parse time.
//
// Short-circuits on the first redirect; side effects from preceding
// blocks (session, flash, title, content-type) remain in the Response
// so the adapter can perform them before sending the redirect.
// RenderPlace composes a Place into HTML.
//
// requestArgs is the adapter-resolved arg bag for this request (query
// string and POST body keys). It is overlaid onto each container's args
// after place @args and per-line args, matching the arg-lifecycle spec
// steps 5 and 6 (later wins).
//
// Pass nil for requestArgs when there are no request-derived facts
// (e.g. internal Ctn-from-Ctn calls in tests).
func (r *Renderer) RenderPlace(c *containerist.Core, p containerist.Place, parts []string, requestArgs map[string]any) Response {
	resp := newResponse()
	var out strings.Builder

	multiRegion := len(p.Regions) > 1
regionLoop:
	for _, region := range p.Regions {
		// Stub: only `fixed` mode composes containers. Fluid modes are
		// parse-recognized but renderer-deferred (see design doc).
		if region.Mode != "fixed" && region.Mode != "" {
			fmt.Fprintf(&out, "<!-- region %q mode %q: deferred (fluid composition not in spike scope) -->\n",
				html.EscapeString(region.Name), html.EscapeString(region.Mode))
			continue
		}

		if multiRegion {
			fmt.Fprintf(&out, `<div data-region="%s">`+"\n", html.EscapeString(region.Name))
		}
		for _, ref := range region.Containers {
			if ref.Prefix == "htmx" {
				fmt.Fprintf(&out, "<!-- htmx ref (deferred): %s -->\n", html.EscapeString(ref.Name))
				continue
			}
			if strings.HasPrefix(ref.Prefix, "http") {
				fmt.Fprintf(&out, "<!-- federation ref (deferred): %s -->\n",
					html.EscapeString(ref.Prefix+":"+ref.Name))
				continue
			}

			// Per-container args, arg-lifecycle order (later wins):
			//   2. place @args
			//   3. per-line container-ref args
			//   5+6. query string + POST body  (passed in as requestArgs)
			args := stringMapToAnyMap(p.Args)
			for k, v := range containerist.ResolveArgs(ref.RawArgs, parts, p.Args) {
				args[k] = v
			}
			for k, v := range requestArgs {
				args[k] = v
			}

			ctn := c.Ctn(ref.Name, args)
			for _, b := range containerist.ParseCTN(ctn) {
				r.dispatchBlock(b, &resp, &out)
				if resp.Redirect != "" {
					break regionLoop
				}
			}
		}
		if multiRegion {
			out.WriteString("</div>\n")
		}
	}
	resp.Body = out.String()
	return resp
}

// RenderCTN renders a CTN string directly with no place composition.
// Used by the .htmx fragment path and tests.
func (r *Renderer) RenderCTN(ctn string) Response {
	resp := newResponse()
	var out strings.Builder
	for _, b := range containerist.ParseCTN(ctn) {
		r.dispatchBlock(b, &resp, &out)
		if resp.Redirect != "" {
			break
		}
	}
	resp.Body = out.String()
	return resp
}

// dispatchBlock routes a block to its act handler.
//
// One act = one file. Files in this package: act_*.go. The default
// (skin) handles any block whose type lacks a dedicated act.
func (r *Renderer) dispatchBlock(b containerist.Block, resp *Response, out *strings.Builder) {
	switch b.Type {
	case "error":
		actError(b, resp, out, r.skins)
	case "redirect":
		actRedirect(b, resp, out, r.skins)
	case "content-type":
		actContentType(b, resp, out, r.skins)
	case "session":
		actSession(b, resp, out, r.skins)
	case "flash":
		actFlash(b, resp, out, r.skins)
	case "title":
		actTitle(b, resp, out, r.skins)
	default:
		actSkin(b, resp, out, r.skins)
	}
}

// readIntField extracts an int from a CTN block's Fields map. Values
// may arrive as int (from YAML core schema) or string (from failsafe
// schema). Returns 0 when the key is absent or not parseable.
func readIntField(fields any, key string) int {
	m, ok := fields.(map[string]any)
	if !ok {
		return 0
	}
	switch v := m[key].(type) {
	case int:
		return v
	case string:
		n, _ := strconv.Atoi(v)
		return n
	}
	return 0
}

// readStringField extracts a string from a CTN block's Fields map.
// Returns "" when absent or non-string.
func readStringField(fields any, key string) string {
	m, ok := fields.(map[string]any)
	if !ok {
		return ""
	}
	if s, ok := m[key].(string); ok {
		return s
	}
	return ""
}

func stringMapToAnyMap(in map[string]string) map[string]any {
	out := make(map[string]any, len(in))
	for k, v := range in {
		out[k] = v
	}
	return out
}
