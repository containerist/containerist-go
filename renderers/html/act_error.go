package html

import (
	"strings"

	"containerist"
)

// actError handles CTN: error blocks (ACTS-SPEC §6.2).
//
// Reads the `code` field into Response.Status (default 500), then
// renders the error block via its skin pair if one exists. Render
// continues with subsequent blocks — error is not short-circuiting,
// unlike redirect.
func actError(b containerist.Block, resp *Response, out *strings.Builder, skins SkinLoader) {
	code := readIntField(b.Fields, "code")
	if code == 0 {
		code = 500
	}
	resp.Status = code
	out.WriteString(renderSkin(b, skins))
}
