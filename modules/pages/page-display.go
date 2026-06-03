package pages

import "containerist"

// PageDisplay renders a page from containers/pages/<page>.txt. Enables
// the common site pattern — drop a .txt into containers/pages/, URL
// /<page> serves it — as a pure user-space mod, no Core extension.
//
// Paired with stacks/*.txt, a one-part catch-all that binds the URL
// part to the `page` arg. Explicit stacks (e.g. hello--*.txt, now.txt)
// still win by STACK-SPEC §4.3 priority (fewer wildcards beats more).
//
// Scope is implicit in the id: containerist.LoadContainersFromDir
// registers with path-relative ids, so a container under
// containers/pages/ is only reachable via "pages/<id>". Top-level
// containers are NOT served by pages. If the page isn't found,
// sub-dispatch to `not-found` (transclusion, pillar 2).
func PageDisplay(c *containerist.Core, args map[string]any) string {
	page, _ := args["page"].(string)
	content := c.Ctn("pages/"+page, nil)
	if !containerist.IsErrorCTN(content) {
		return content
	}
	return c.Ctn("not-found", map[string]any{"resource": "page"})
}
