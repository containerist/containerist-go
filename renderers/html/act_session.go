package html

import (
	"strings"

	"containerist"
)

// actSession handles CTN: session blocks (ACTS-SPEC §6.5).
//
// FLOOR STUB (5.2 deferred per design): session backing store is not
// implemented in this spike. The act reads `set:` and `clear:` fields
// into Response.Session for forward-compatibility (the adapter would
// perform the mutations if a session store were wired), but no actual
// session state is mutated.
//
// Fields:
//   - set:   mapping of name → value to write into the session.
//   - clear: sequence of names to clear from the session.
func actSession(b containerist.Block, resp *Response, out *strings.Builder, skins SkinLoader) {
	_ = out
	_ = skins
	fields, ok := b.Fields.(map[string]any)
	if !ok {
		return
	}
	if resp.Session == nil {
		resp.Session = map[string]any{}
	}
	if setMap, ok := fields["set"].(map[string]any); ok {
		for k, v := range setMap {
			resp.Session[k] = v
		}
	}
	if clearList, ok := fields["clear"].([]any); ok {
		for _, k := range clearList {
			if name, ok := k.(string); ok {
				resp.Session[name] = nil // signal: clear
			}
		}
	}
}
