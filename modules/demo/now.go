package demo

import (
	"fmt"
	"time"

	"containerist"
)

// Now emits a CTN block of type "now" (not "standard") with the
// current timestamp. Distinct type so the Web Stacker can pick up a
// companion skin/now.html + skin/now.css pair.
func Now(_ *containerist.Core, _ map[string]any) string {
	return fmt.Sprintf(
		"CTN: now\n---\nIt is now **%s**.\n",
		time.Now().Format("2006-01-02 15:04:05 MST"),
	)
}
