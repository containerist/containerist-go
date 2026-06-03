package html

import (
	"strings"

	"containerist"
)

// actContentType handles CTN: content-type blocks (ACTS-SPEC §6.4).
//
// Reads the `value` field into Response.ContentType. Typical use:
// a feed mod overrides the default text/html for application/rss+xml
// or similar.
//
// Does not emit body content — content-type is a header directive
// alongside the actual content (which the next block carries).
func actContentType(b containerist.Block, resp *Response, out *strings.Builder, skins SkinLoader) {
	_ = out
	_ = skins
	if v := readStringField(b.Fields, "value"); v != "" {
		resp.ContentType = v
	}
}
