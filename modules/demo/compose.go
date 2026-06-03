package demo

import "containerist"

// Compose emits two sibling CTN blocks by sub-dispatching to hello and
// now via the Core. Shows that a mod can call other mods through
// c.Ctn() and concatenate their output — blocks stay flat (pillar 3),
// never nested. Mirrors containerist-ts modules/compose.ctn.ts and
// containerist-php modules/demo/compose.ctn.php.
func Compose(c *containerist.Core, args map[string]any) string {
	greeting := c.Ctn("hello", args)
	ts := c.Ctn("now", nil)
	return greeting + ts
}
