package demo

import (
	"fmt"

	"containerist"
)

// Echo emits a CTN block that echoes whatever args it received. Useful
// for eyeballing arg-parsing behavior from the CLI.
func Echo(_ *containerist.Core, args map[string]any) string {
	out := "CTN: standard\nclass: echo\nargs:\n"
	if len(args) == 0 {
		return out + "(no args)\n"
	}
	for k, v := range args {
		out += fmt.Sprintf("- %s: %v\n", k, v)
	}
	return out
}
