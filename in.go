package containerist

// InDecl is one @in declaration — the required flag and an optional default.
//
// Per IN-SPEC.md §4 the qualifier set is {required, optional, default}.
// We model `optional` as the zero-value (Required=false, Default=nil),
// since IN-SPEC §5.4 specifies that an absent optional with no default
// is simply not extracted.
type InDecl struct {
	Required bool
	Default  any
}

// InSchema is a mod's @in declaration: name → InDecl.
//
// The carrier in Go (per IN-in-Go.md) is intentionally NOT comment-parsed
// at runtime. Mods construct the schema explicitly in code and register
// it alongside the mod function via RegisterModWithSchema. Codegen (via
// wire-gen) can later derive the schema from struct tags; the runtime
// API stays the same.
type InSchema map[string]InDecl

// MissingInputError is returned by ResolveIn when a required input is
// missing or empty.
type MissingInputError string

// Error implements the error interface.
func (e MissingInputError) Error() string {
	return "missing required input: " + string(e)
}

// ResolveIn applies a schema to caller-supplied args.
//
// Semantics per IN-SPEC.md §5:
//   - Unknown keys are filtered out (§5.2): not in schema → not in result.
//   - Missing-or-empty keys (§5.3: absent | nil | "" — but NOT 0 or false)
//     are filled from `default` when provided, else trigger MissingInputError
//     for required declarations, else are silently omitted.
//   - Other values pass through.
//
// Returns (filtered map, nil) on success or (nil, MissingInputError("name"))
// on the first missing required input.
func ResolveIn(args map[string]any, schema InSchema) (map[string]any, error) {
	out := make(map[string]any, len(schema))
	for name, decl := range schema {
		v, present := args[name]
		empty := !present || v == nil || v == ""
		if empty {
			if decl.Default != nil {
				out[name] = decl.Default
				continue
			}
			if decl.Required {
				return nil, MissingInputError(name)
			}
			// Optional with no default: omitted from output per §5.4.
			continue
		}
		out[name] = v
	}
	return out, nil
}
