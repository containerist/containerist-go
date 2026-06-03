package html

import (
	"strings"

	"containerist"
)

// actRedirect handles CTN: redirect blocks (ACTS-SPEC §6.3).
//
// Reads:
//   - `to`     — destination URL (required for a real redirect).
//   - `status` — HTTP status, default 302.
//
// Sets Response.Redirect and Response.Status. Subsequent blocks are
// not rendered — the dispatch loop short-circuits when Response.Redirect
// becomes non-empty. Side effects from preceding blocks (session
// mutations, flash entries) remain in the Response.
func actRedirect(b containerist.Block, resp *Response, out *strings.Builder, skins SkinLoader) {
	_ = out
	_ = skins
	to := readStringField(b.Fields, "to")
	if to == "" {
		return
	}
	status := readIntField(b.Fields, "status")
	if status == 0 {
		status = 302
	}
	resp.Redirect = to
	resp.Status = status
}
