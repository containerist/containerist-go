package common

import (
	"bytes"
	"mime/multipart"
	"net/http/httptest"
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
	if string(f.Content) != "PRG-ROM-bytes" {
		t.Errorf("file content = %q", string(f.Content))
	}
}
