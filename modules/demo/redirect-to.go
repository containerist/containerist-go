package demo

import (
	"fmt"

	"containerist"
)

// RedirectTo emits a CTN: redirect control-flow block. The Web Stacker
// intercepts it and issues an HTTP redirect; CLI just prints the CTN.
// Takes `to` (default "/") and `status` (default 302). Mirrors
// containerist-ts modules/redirect-to.ctn.ts and containerist-php
// modules/demo/redirect-to.ctn.php.
func RedirectTo(_ *containerist.Core, args map[string]any) string {
	to, _ := args["to"].(string)
	if to == "" {
		to = "/"
	}
	status, ok := args["status"].(int)
	if !ok {
		// accept stringified status from URL/CLI args
		if s, sok := args["status"].(string); sok {
			if n, err := fmt.Sscanf(s, "%d", &status); err != nil || n != 1 {
				status = 302
			}
		} else {
			status = 302
		}
	}
	return fmt.Sprintf("CTN: redirect\nto: %s\nstatus: %d\n", to, status)
}
