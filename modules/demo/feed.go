package demo

import "containerist"

// Feed emits a CTN: content-type block wrapping a tiny RSS document.
// The Web Stacker's control-flow interception serves it as
// application/rss+xml, bypassing the skinner and page wrap. Mirrors
// containerist-ts modules/feed.ctn.ts and containerist-php
// modules/demo/feed.ctn.php.
func Feed(_ *containerist.Core, _ map[string]any) string {
	return `CTN: content-type
value: application/rss+xml; charset=utf-8
---
<?xml version="1.0" encoding="UTF-8"?>
<rss version="2.0">
  <channel>
    <title>Containerist demo</title>
    <link>http://localhost:8080/</link>
    <description>A tiny feed.</description>
  </channel>
</rss>
`
}
