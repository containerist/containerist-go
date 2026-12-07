package common

import (
	"bytes"
	"io"
	"mime/multipart"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"containerist"
)

func TestIsMultipartRequest(t *testing.T) {
	cases := []struct {
		method, ct string
		want       bool
	}{
		{"POST", "multipart/form-data; boundary=xxx", true},
		{"POST", "MULTIPART/Form-Data", true},
		{"POST", "application/x-www-form-urlencoded", false},
		{"GET", "multipart/form-data; boundary=xxx", false},
		{"POST", "", false},
	}
	for _, tc := range cases {
		r := httptest.NewRequest(tc.method, "/", strings.NewReader(""))
		if tc.ct != "" {
			r.Header.Set("Content-Type", tc.ct)
		}
		got := IsMultipartRequest(r)
		if got != tc.want {
			t.Errorf("IsMultipartRequest(%s, %q) = %v, want %v", tc.method, tc.ct, got, tc.want)
		}
	}
}

func TestExtractMultipartArgs_FileAndFields(t *testing.T) {
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	_ = mw.WriteField("system", "nes")
	fw, err := mw.CreateFormFile("game", "../../etc/mario.nes")
	if err != nil {
		t.Fatalf("CreateFormFile: %v", err)
	}
	_, _ = fw.Write([]byte("PRG-ROM-bytes"))
	_ = mw.Close()

	req := httptest.NewRequest("POST", "/", &body)
	req.Header.Set("Content-Type", mw.FormDataContentType())

	args, err := ExtractMultipartArgs(req, 0)
	if err != nil {
		t.Fatalf("ExtractMultipartArgs: %v", err)
	}
	if args["system"] != "nes" {
		t.Errorf("text field not extracted: %v", args["system"])
	}
	f, ok := containerist.UploadedFileFromArgs(args, "game")
	if !ok {
		t.Fatalf("file not extracted under __file:game")
	}
	if f.Filename != "mario.nes" {
		t.Errorf("filename should be sanitized to basename; got %q", f.Filename)
	}
	if f.Size != int64(len("PRG-ROM-bytes")) {
		t.Errorf("size = %d", f.Size)
	}
	rc, err := f.Open()
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer rc.Close()
	// not copied into memory: the default sends the file to a temp file
	if _, onDisk := rc.(*os.File); !onDisk {
		t.Errorf("file is held as %T, want a temp file", rc)
	}
	if b, _ := io.ReadAll(rc); string(b) != "PRG-ROM-bytes" {
		t.Errorf("file content = %q", b)
	}
	if err := req.MultipartForm.RemoveAll(); err != nil { // what net/http does when the request ends
		t.Fatalf("RemoveAll: %v", err)
	}
	if _, err := f.Open(); err == nil {
		t.Error("the temp file outlived the request")
	}
}

// A reader opened in the request reads on after the temp file is
// removed: a background job (a flash) holds the bytes until it closes.
func TestExtractMultipartArgs_OpenReaderOutlivesTheRequest(t *testing.T) {
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	fw, _ := mw.CreateFormFile("image", "card.img")
	_, _ = fw.Write([]byte("image-bytes"))
	_ = mw.Close()
	req := httptest.NewRequest("POST", "/", &body)
	req.Header.Set("Content-Type", mw.FormDataContentType())

	args, err := ExtractMultipartArgs(req, 0)
	if err != nil {
		t.Fatalf("ExtractMultipartArgs: %v", err)
	}
	f, _ := containerist.UploadedFileFromArgs(args, "image")
	rc, err := f.Open()
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer rc.Close()
	_ = req.MultipartForm.RemoveAll()
	if b, _ := io.ReadAll(rc); string(b) != "image-bytes" {
		t.Errorf("read after the request = %q", b)
	}
}
