package demo

import (
	"fmt"

	"containerist"
)

// NotFound emits a CTN: error control-flow block. The Web Stacker sets
// HTTP status and continues rendering so the error is visible in the
// page body (skin/error.html). Takes `resource` (default "page").
// Mirrors containerist-ts modules/not-found.ctn.ts and containerist-php
// modules/demo/not-found.ctn.php.
func NotFound(_ *containerist.Core, args map[string]any) string {
	resource, _ := args["resource"].(string)
	if resource == "" {
		resource = "page"
	}
	return fmt.Sprintf(
		"CTN: error\ncode: 404\nmessage: %s not found\ndetail: no %s matched the requested URL.\n",
		resource,
		resource,
	)
}
