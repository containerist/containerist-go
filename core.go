package containerist

import (
	"fmt"
	"strings"
)

// Mod is the calling convention for CTN-emitting mods.
//
// A mod receives the Core (for sub-dispatch via c.Ctn) and a map of
// declared arguments. It returns its CTN output as a string.
//
// A mod that detects malformed input should encode the error as a
// "CTN: error" block in its returned string rather than panic.
// Per the Containerist 5.1 contract, Ctn() always returns a CTN string
// — never a Go error sentinel.
type Mod func(c *Core, args map[string]any) string

// ContainerLoader returns the CTN source of a static container.
//
// Invoked each time the container is dispatched. A caller that wants
// caching wraps the loader itself.
type ContainerLoader func() (string, error)

// Core is the realm-free CTN producer.
//
// It registers mods and static containers; it does not know about
// HTTP, CLI, files, or any realm. Realm adapters (separate packages)
// wrap the Core's public API.
//
// The zero value is not valid. Construct via New.
type Core struct {
	mods           map[string]Mod
	schemas        map[string]InSchema // optional, keyed by mod name
	containers     map[string]ContainerLoader
	containerStems map[string][]string
}

// New returns an empty Core.
func New() *Core {
	return &Core{
		mods:           make(map[string]Mod),
		schemas:        make(map[string]InSchema),
		containers:     make(map[string]ContainerLoader),
		containerStems: make(map[string][]string),
	}
}

// RegisterMod adds a CTN-emitting mod under name with no @in schema.
// Args reach the mod verbatim; the mod is responsible for any validation.
//
// A later registration with the same name overwrites the earlier one
// (and clears any schema previously attached).
func (c *Core) RegisterMod(name string, fn Mod) {
	c.mods[name] = fn
	delete(c.schemas, name)
}

// RegisterModWithSchema adds a CTN-emitting mod with an @in schema.
// The schema is enforced before the mod body runs:
//
//   - Required inputs missing or empty → Ctn returns CTN: error code:400.
//   - Defaults are applied to absent/empty keys.
//   - Unknown keys are filtered out (do not reach the mod).
//
// See ResolveIn for the precise semantics (mirrors IN-SPEC §5).
func (c *Core) RegisterModWithSchema(name string, fn Mod, schema InSchema) {
	c.mods[name] = fn
	c.schemas[name] = schema
}

// ModSchema returns the registered @in schema for a mod, or nil if
// the mod has no schema (registered via RegisterMod).
func (c *Core) ModSchema(name string) InSchema {
	return c.schemas[name]
}

// RegisterContainer adds a static container source under id.
//
// If id contains a "/" (e.g. "pages/first-page"), the bare stem
// ("first-page") is also indexed so Ctn can resolve a stem-only
// request when unambiguous.
func (c *Core) RegisterContainer(id string, loader ContainerLoader) {
	c.containers[id] = loader
	if i := strings.LastIndex(id, "/"); i >= 0 {
		stem := id[i+1:]
		c.containerStems[stem] = append(c.containerStems[stem], id)
	}
}

// ModExists reports whether a name is registered as a mod.
func (c *Core) ModExists(name string) bool {
	_, ok := c.mods[name]
	return ok
}

// IsContainerMod is an alias for ModExists kept for legacy callers
// during the 4.x→5.x migration. At 5.x there is only one kind of mod.
func (c *Core) IsContainerMod(name string) bool { return c.ModExists(name) }

// Ctn is the single entry point for invoking a container (5.1+).
//
// ALWAYS returns a CTN string. On any failure (missing required input,
// missing id, ambiguous stem, mod panic), the returned string is a
// "CTN: error" block describing the failure. Never throws, never
// returns a Go error sentinel.
//
// Lookup order (pillar 7 — namespace-flat):
//
//  1. Mod with this name. The mod runs (panic-recovered) and returns CTN.
//  2. Static container at the exact id.
//  3. Stem fallback: if id has no "/" and exactly one registered
//     container has that bare stem, return it. Ambiguous (≥2 matches)
//     produces a "CTN: error" block naming all candidates.
//
// Static containers carry no @in; their content is returned verbatim.
// Callers can echo the result without type-checking; the acts layer
// (html renderer) renders any embedded error blocks inline.
func (c *Core) Ctn(id string, args map[string]any) string {
	if fn, ok := c.mods[id]; ok {
		if schema, has := c.schemas[id]; has {
			filtered, err := ResolveIn(args, schema)
			if err != nil {
				return ErrorBlock(400, err.Error())
			}
			args = filtered
		}
		return invokeMod(fn, c, args)
	}
	if loader, ok := c.containers[id]; ok {
		s, err := loader()
		if err != nil {
			return ErrorBlock(500, fmt.Sprintf("container '%s' load failed: %s", id, err.Error()))
		}
		return s
	}
	if !strings.Contains(id, "/") {
		if matches, ok := c.containerStems[id]; ok {
			if len(matches) > 1 {
				return ErrorBlock(500,
					fmt.Sprintf("ambiguous stem '%s' matches multiple containers: %s",
						id, strings.Join(matches, ", ")))
			}
			s, err := c.containers[matches[0]]()
			if err != nil {
				return ErrorBlock(500, fmt.Sprintf("container '%s' load failed: %s", matches[0], err.Error()))
			}
			return s
		}
	}
	return ErrorBlock(404, fmt.Sprintf("container '%s' not found", id))
}

// invokeMod calls a mod with panic recovery. A panic becomes a
// "CTN: error" block per the 5.1 contract.
func invokeMod(fn Mod, c *Core, args map[string]any) (result string) {
	defer func() {
		if r := recover(); r != nil {
			result = ErrorBlock(500, fmt.Sprintf("mod panic: %v", r))
		}
	}()
	return fn(c, args)
}

// ErrorBlock returns a well-formed "CTN: error" block string.
// Exposed so callers (renderers, adapters, mods) emit error CTN
// consistently. Body section is empty; consumers display the message
// from the field.
func ErrorBlock(code int, message string) string {
	return fmt.Sprintf("CTN: error\ncode: %d\nmessage: %s\n---\n", code, yamlQuoteScalar(message))
}

// yamlQuoteScalar renders s as a YAML double-quoted scalar so an error
// message containing ':', '"', or newlines stays valid CTN frontmatter
// (an unquoted "msg: a: b" parses as a nested mapping and fails).
func yamlQuoteScalar(s string) string {
	var b strings.Builder
	b.WriteByte('"')
	for _, r := range s {
		switch r {
		case '"':
			b.WriteString(`\"`)
		case '\\':
			b.WriteString(`\\`)
		case '\n':
			b.WriteString(`\n`)
		case '\t':
			b.WriteString(`\t`)
		case '\r':
			b.WriteString(`\r`)
		default:
			b.WriteRune(r)
		}
	}
	b.WriteByte('"')
	return b.String()
}

// IsErrorCTN reports whether s begins with a "CTN: error" block header.
// Used by the CLI adapter to derive its exit code (1 on error, 0 otherwise).
func IsErrorCTN(s string) bool {
	return strings.HasPrefix(s, "CTN: error\n") || strings.HasPrefix(s, "CTN: error\r\n")
}

// ModNames returns the names of all registered mods in unspecified order.
func (c *Core) ModNames() []string {
	out := make([]string, 0, len(c.mods))
	for k := range c.mods {
		out = append(out, k)
	}
	return out
}

// ContainerIDs returns the ids of all registered static containers.
func (c *Core) ContainerIDs() []string {
	out := make([]string, 0, len(c.containers))
	for k := range c.containers {
		out = append(out, k)
	}
	return out
}
