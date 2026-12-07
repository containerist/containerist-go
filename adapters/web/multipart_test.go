package web

import (
	"bytes"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"testing"

	"containerist"
)

// buildMultipartRequest builds an HTTP request with a multipart body
// containing the given text fields and one file (name, filename, content).
func buildMultipartRequest(t *testing.T, target string, fields map[string]string, fileName, fileFilename, fileContent string) *http.Request {
	t.Helper()
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	for k, v := range fields {
		_ = mw.WriteField(k, v)
	}
	if fileName != "" {
		fw, err := mw.CreateFormFile(fileName, fileFilename)
		if err != nil {
			t.Fatalf("CreateFormFile: %v", err)
		}
		_, _ = fw.Write([]byte(fileContent))
	}
	_ = mw.Close()

	req := httptest.NewRequest("POST", target, &body)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	return req
}

func TestMultipart_FileReachesMod(t *testing.T) {
	var seenFile *containerist.UploadedFile
	var seenContent string
	var seenSystem any
	a := newTestAdapter(t,
		map[string]string{"index": "CTN: place\ncontainers:\n  - capture\n"},
		map[string]string{"standard": "{{body}}"},
		func(c *containerist.Core) {
			c.RegisterMod("capture", func(_ *containerist.Core, args map[string]any) string {
				if f, ok := containerist.UploadedFileFromArgs(args, "game"); ok {
					seenFile = f
					if rc, err := f.Open(); err == nil {
						b, _ := io.ReadAll(rc)
						_ = rc.Close()
						seenContent = string(b)
					}
				}
				seenSystem = args["system"]
				return "CTN: standard\n---\nok\n"
			})
		},
	)

	req := buildMultipartRequest(t, "/",
		map[string]string{"system": "nes"},
		"game", "mario.nes", "PRG-ROM-bytes",
	)
	w := httptest.NewRecorder()
	a.ServeHTTP(w, req)

	if seenSystem != "nes" {
		t.Errorf("text field not extracted: %v", seenSystem)
	}
	if seenFile == nil {
		t.Fatalf("file not extracted")
	}
	if seenFile.Filename != "mario.nes" {
		t.Errorf("filename = %q", seenFile.Filename)
	}
	if seenContent != "PRG-ROM-bytes" {
		t.Errorf("file content = %q", seenContent)
	}
}

func TestMultipart_BypassesAutoPRG(t *testing.T) {
	// Plain POST (form-urlencoded) → PRG kicks in, 303 returned.
	// Multipart POST → bypass; mod runs inline.
	var modCalled bool
	a := newTestAdapter(t,
		map[string]string{"index": "CTN: place\ncontainers:\n  - capture\n"},
		map[string]string{"standard": "{{body}}"},
		func(c *containerist.Core) {
			c.RegisterMod("capture", func(_ *containerist.Core, _ map[string]any) string {
				modCalled = true
				return "CTN: standard\n---\nok\n"
			})
		},
	)

	req := buildMultipartRequest(t, "/", nil, "f", "blob.bin", "bytes")
	w := httptest.NewRecorder()
	a.ServeHTTP(w, req)

	if !modCalled {
		t.Errorf("multipart POST should bypass PRG (mod should run inline); got status %d", w.Code)
	}
	if w.Code == http.StatusSeeOther {
		t.Errorf("multipart POST must not produce auto-PRG 303; got %d", w.Code)
	}
}

func TestMultipart_FilenameSanitized(t *testing.T) {
	var seenFile *containerist.UploadedFile
	a := newTestAdapter(t,
		map[string]string{"index": "CTN: place\ncontainers:\n  - capture\n"},
		nil,
		func(c *containerist.Core) {
			c.RegisterMod("capture", func(_ *containerist.Core, args map[string]any) string {
				if f, ok := containerist.UploadedFileFromArgs(args, "f"); ok {
					seenFile = f
				}
				return "CTN: standard\n---\nok\n"
			})
		},
	)

	req := buildMultipartRequest(t, "/", nil, "f", "../../etc/passwd", "x")
	w := httptest.NewRecorder()
	a.ServeHTTP(w, req)

	if seenFile == nil {
		t.Fatalf("file not extracted")
	}
	if seenFile.Filename != "passwd" {
		t.Errorf("filename should be sanitized to basename; got %q", seenFile.Filename)
	}
}

func TestMultipart_TextFieldsAlsoFlowThrough(t *testing.T) {
	var args map[string]any
	a := newTestAdapter(t,
		map[string]string{"index": "CTN: place\ncontainers:\n  - capture\n"},
		nil,
		func(c *containerist.Core) {
			c.RegisterMod("capture", func(_ *containerist.Core, a map[string]any) string {
				args = a
				return "CTN: standard\n---\nok\n"
			})
		},
	)

	req := buildMultipartRequest(t, "/",
		map[string]string{"system": "nes", "name": "mario.nes"},
		"f", "blob.bin", "bytes",
	)
	w := httptest.NewRecorder()
	a.ServeHTTP(w, req)

	if args["system"] != "nes" {
		t.Errorf("system = %v", args["system"])
	}
	if args["name"] != "mario.nes" {
		t.Errorf("name = %v", args["name"])
	}
	if _, ok := args["__file:f"]; !ok {
		t.Errorf("file should also be present")
	}
}
