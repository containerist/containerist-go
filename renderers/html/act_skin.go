package html

import (
	"bytes"
	"fmt"
	"html"
	"strings"
	"sync"

	"github.com/cbroglie/mustache"
	"github.com/yuin/goldmark"

	"containerist"
)

// actSkin is the default act (ACTS-SPEC §5.1).
//
// For any block whose type has no dedicated act, the renderer applies
// skin/<type>.html via Mustache. Missing skin or render error produce
// visible placeholders rather than 500ing the whole page — partial
// render is more useful than total failure (briefing's "control-flow
// is data").
func actSkin(b containerist.Block, resp *Response, out *strings.Builder, skins SkinLoader) {
	_ = resp
	out.WriteString(renderSkin(b, skins))
}

// renderSkin is shared by act_skin and act_error (both render through
// the skin pair when one exists for the block type).
func renderSkin(b containerist.Block, skins SkinLoader) string {
	tpl, ok := skins.LoadSkin(b.Type)
	if !ok {
		return fmt.Sprintf(
			"<!-- no skin for type %q -->\n<div class=\"ctn-unknown ctn-%s\">%s</div>\n",
			b.Type, html.EscapeString(b.Type), html.EscapeString(b.Body),
		)
	}
	ctx := buildContext(b)
	rendered, err := mustache.Render(tpl, ctx)
	if err != nil {
		return fmt.Sprintf(
			"<!-- skin render error for %q: %s -->\n<div class=\"ctn-render-error\">%s</div>\n",
			b.Type, html.EscapeString(err.Error()), html.EscapeString(b.Body),
		)
	}
	return rendered
}

// buildContext assembles the mustache rendering context for one block.
// Field values from the block's frontmatter are exposed by name. The
// reserved keys body, markdown, type are always populated:
//
//   - {{body}}     — HTML-escaped raw body text
//   - {{{body}}}   — raw body text without escaping
//   - {{{markdown}}} — body rendered as Markdown → HTML
//   - {{type}}     — the block's CTN type
//
// Authors who don't want markdown rendering should use {{{body}}}.
func buildContext(b containerist.Block) map[string]any {
	ctx := map[string]any{}
	if m, ok := b.Fields.(map[string]any); ok {
		for k, v := range m {
			ctx[k] = v
		}
	}
	ctx["body"] = b.Body
	ctx["markdown"] = renderMarkdown(b.Body)
	ctx["type"] = b.Type
	return ctx
}

// markdown is the package-wide goldmark instance.
var (
	mdOnce sync.Once
	md     goldmark.Markdown
)

func renderMarkdown(src string) string {
	if src == "" {
		return ""
	}
	mdOnce.Do(func() { md = goldmark.New() })
	var buf bytes.Buffer
	if err := md.Convert([]byte(src), &buf); err != nil {
		return html.EscapeString(src)
	}
	return buf.String()
}
