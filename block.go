package containerist

import (
	"strings"

	"gopkg.in/yaml.v3"
)

// Block is one parsed CTN block.
//
// Fields is declared as any rather than map[string]any because the spec
// (CTN-SPEC §4.2.3) permits top-level scalars and sequences, not only
// mappings. In practice virtually every block uses a mapping; consumers
// type-assert as appropriate.
type Block struct {
	Type   string
	Fields any
	Body   string
}

// ParseCTN parses a CTN document into an ordered list of blocks per
// CTN-SPEC §4.
//
// Behavior:
//   - Line endings \r\n and bare \r normalize to \n before framing (§4.3).
//   - Input without the substring "CTN:" becomes one implicit "standard"
//     block with the entire input as body (§4.1).
//   - Frontmatter parses as YAML 1.2, then is walked under the failsafe
//     schema so every scalar is a string (§8.2).
//   - Malformed YAML in a block surfaces via a {_yaml_error: message}
//     map in Fields; subsequent blocks still parse (§4.5).
func ParseCTN(s string) []Block {
	if s == "" {
		return nil
	}

	s = strings.ReplaceAll(s, "\r\n", "\n")
	s = strings.ReplaceAll(s, "\r", "\n")

	if !strings.Contains(s, "CTN:") {
		return []Block{{
			Type:   "standard",
			Fields: map[string]any{},
			Body:   s,
		}}
	}

	var blocks []Block
	var segment []string
	for _, line := range strings.Split(s, "\n") {
		if strings.HasPrefix(line, "CTN:") {
			if segment != nil {
				blocks = append(blocks, parseSegment(segment))
			}
			segment = []string{line}
			continue
		}
		if segment != nil {
			segment = append(segment, line)
		}
		// lines before the first "CTN:" are the discarded prefix (§4.2)
	}
	if segment != nil {
		blocks = append(blocks, parseSegment(segment))
	}
	return blocks
}

// parseSegment consumes the lines of one block (starting with its
// "CTN: <type>" header) and produces a Block.
func parseSegment(lines []string) Block {
	typ := strings.TrimSpace(strings.TrimPrefix(lines[0], "CTN:"))

	sepIdx := -1
	for i := 1; i < len(lines); i++ {
		if strings.TrimSpace(lines[i]) == "---" {
			sepIdx = i
			break
		}
	}

	var yamlRegion, body string
	if sepIdx == -1 {
		yamlRegion = strings.Join(lines[1:], "\n")
	} else {
		yamlRegion = strings.Join(lines[1:sepIdx], "\n")
		body = strings.TrimRight(strings.Join(lines[sepIdx+1:], "\n"), "\n")
	}

	fields := parseFrontmatter(yamlRegion)
	// Per CTN-SPEC §4.5: on YAML parse error (signaled by the _yaml_error
	// sentinel key), the body is zeroed — a block with broken frontmatter
	// MUST NOT ship its body to downstream consumers as if it were valid.
	if m, ok := fields.(map[string]any); ok {
		if _, bad := m["_yaml_error"]; bad {
			body = ""
		}
	}

	return Block{Type: typ, Fields: fields, Body: body}
}

// parseFrontmatter parses a YAML region with failsafe normalization.
// An empty region, or one that parses to null, becomes an empty mapping.
func parseFrontmatter(s string) any {
	if strings.TrimSpace(s) == "" {
		return map[string]any{}
	}

	var node yaml.Node
	if err := yaml.Unmarshal([]byte(s), &node); err != nil {
		return map[string]any{"_yaml_error": err.Error()}
	}

	v := failsafe(&node)
	if v == nil {
		return map[string]any{}
	}
	return v
}

// failsafe walks a yaml.Node tree and returns a Go value under the
// CTN-SPEC §8.2 failsafe schema: scalars become strings, sequences
// become []any, mappings become map[string]any.
//
// This bypasses yaml.v3's default core-schema type resolution (which
// would turn "true" into bool, "42" into int, "2026-01-04" into time)
// and gives us the spec-mandated shape directly from the parse tree.
func failsafe(n *yaml.Node) any {
	if n == nil {
		return nil
	}
	switch n.Kind {
	case yaml.DocumentNode:
		if len(n.Content) == 0 {
			return nil
		}
		return failsafe(n.Content[0])
	case yaml.ScalarNode:
		return n.Value
	case yaml.SequenceNode:
		out := make([]any, len(n.Content))
		for i, c := range n.Content {
			out[i] = failsafe(c)
		}
		return out
	case yaml.MappingNode:
		out := make(map[string]any, len(n.Content)/2)
		for i := 0; i+1 < len(n.Content); i += 2 {
			out[n.Content[i].Value] = failsafe(n.Content[i+1])
		}
		return out
	case yaml.AliasNode:
		return failsafe(n.Alias)
	}
	return nil
}
