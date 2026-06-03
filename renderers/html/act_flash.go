package html

import (
	"strings"

	"containerist"
)

// actFlash handles CTN: flash blocks (ACTS-SPEC §6.6).
//
// FLOOR STUB (5.2 deferred per design): flash storage is not implemented
// in this spike. The act queues entries on Response.Flash for forward-
// compatibility but the adapter does not actually persist them.
//
// Fields:
//   - key: the name under which the message is stored (default "flash").
//   - msg: the message string.
func actFlash(b containerist.Block, resp *Response, out *strings.Builder, skins SkinLoader) {
	_ = out
	_ = skins
	key := readStringField(b.Fields, "key")
	if key == "" {
		key = "flash"
	}
	msg := readStringField(b.Fields, "msg")
	if msg == "" {
		return
	}
	resp.Flash = append(resp.Flash, FlashEntry{Key: key, Msg: msg})
}
