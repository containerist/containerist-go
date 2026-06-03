package demo

import (
	"fmt"

	"containerist"
)

// Hello emits a standard CTN block addressed to name (default "world").
// Simplest mod shape: declared args in, CTN out. Mirrors containerist-ts
// modules/hello.ctn.ts and containerist-php modules/demo/hello.ctn.php.
func Hello(_ *containerist.Core, args map[string]any) string {
	name, _ := args["name"].(string)
	if name == "" {
		name = "world"
	}
	return fmt.Sprintf(
		"CTN: standard\nclass: salutation\n---\n## Hello, %s\n\nWelcome to Containerist.\n",
		name,
	)
}
