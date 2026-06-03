package containerist

// UploadedFile is a single file received via multipart/form-data.
//
// The web adapter, when it detects a multipart body, parses form parts
// and injects file parts into the mod's args under the key
// "__file:<form-field-name>". Form text parts merge into args normally.
//
// Lives in the Core package (not realm-specific) because non-web
// adapters could plausibly use the same shape (CLI upload, MCP file
// attachment, etc.).
//
// Memory model: the file Content is buffered in memory by the adapter.
// Adapters MUST enforce a configurable size cap to bound memory; the
// default is 32 MiB. Mods that need streaming or larger bodies are out
// of scope for the floor — see PLACE-in-Go.md (file upload section)
// for the limitation and the deferred path.
type UploadedFile struct {
	// Filename as supplied by the client (untrusted; sanitize before
	// using as a filesystem name). May contain path separators on
	// pathological clients — adapters MUST strip path separators
	// before exposing to mods.
	Filename string

	// ContentType from the file part's headers (untrusted client claim).
	// Mods that need certainty about file type should sniff Content.
	ContentType string

	// Content is the file bytes buffered into memory. Empty when the
	// adapter encountered an error reading; mods should check len()
	// before forwarding upstream.
	Content []byte
}

// UploadedFileFromArgs is a typed accessor for mods. Returns the file
// under "__file:<name>" plus a boolean indicating presence. Returns
// false when the arg is absent OR the value is not an *UploadedFile —
// no panic on type mismatch.
func UploadedFileFromArgs(args map[string]any, name string) (*UploadedFile, bool) {
	v, ok := args["__file:"+name]
	if !ok {
		return nil, false
	}
	f, ok := v.(*UploadedFile)
	if !ok || f == nil {
		return nil, false
	}
	return f, true
}
