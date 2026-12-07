package containerist

import (
	"errors"
	"io"
)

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
// Memory model: the adapter does not copy the file into the heap. The
// mod reads it through Open; the bytes sit where the adapter put them
// (the web adapters: a temp file, removed when the request ends, so the
// file is gone as soon as the mod has stored it). A reader opened in the
// request may be read after it: an open file keeps its bytes until it
// is closed, so a mod that hands the reader to a background job lets
// that job close it.
type UploadedFile struct {
	// Filename as supplied by the client (untrusted; sanitize before
	// using as a filesystem name). May contain path separators on
	// pathological clients — adapters MUST strip path separators
	// before exposing to mods.
	Filename string

	// ContentType from the file part's headers (untrusted client claim).
	// Mods that need certainty about file type should sniff the content.
	ContentType string

	// Size is the file's length in bytes.
	Size int64

	open func() (io.ReadCloser, error)
}

// NewUploadedFile is how an adapter hands a mod a file: open returns a
// fresh reader of its bytes on each call.
func NewUploadedFile(filename, contentType string, size int64, open func() (io.ReadCloser, error)) *UploadedFile {
	return &UploadedFile{Filename: filename, ContentType: contentType, Size: size, open: open}
}

// Open returns a reader of the file's bytes; the caller closes it.
func (f *UploadedFile) Open() (io.ReadCloser, error) {
	if f.open == nil {
		return nil, errors.New("uploaded file has no content")
	}
	return f.open()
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
