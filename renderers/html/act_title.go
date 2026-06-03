package html

import (
	"strings"

	"containerist"
)

// actTitle handles CTN: title blocks (ACTS-SPEC §6.7).
//
// Writes the `value` field into Response.Head["title"]. Last-write-wins
// — a more-specific block later in the stream supersedes a header
// default earlier in the stream.
//
// The page-wrap layer at the adapter reads Head["title"] when assembling
// the outer HTML shell.
func actTitle(b containerist.Block, resp *Response, out *strings.Builder, skins SkinLoader) {
	_ = out
	_ = skins
	if v := readStringField(b.Fields, "value"); v != "" {
		if resp.Head == nil {
			resp.Head = map[string]string{}
		}
		resp.Head["title"] = v
	}
}
