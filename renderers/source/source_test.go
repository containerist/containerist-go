package source

import (
	"os"
	"path/filepath"
	"testing"
)

func TestRenderPattern_ExistingFile(t *testing.T) {
	dir := t.TempDir()
	src := "CTN: place\ncontainers:\n  - hello\n"
	if err := os.WriteFile(filepath.Join(dir, "index.place"), []byte(src), 0644); err != nil {
		t.Fatalf("write: %v", err)
	}

	resp := New(dir).RenderPattern("index")
	if resp.Status != 200 {
		t.Errorf("status = %d", resp.Status)
	}
	if resp.Body != src {
		t.Errorf("body mismatch:\ngot:  %q\nwant: %q", resp.Body, src)
	}
	if resp.ContentType != "text/plain; charset=utf-8" {
		t.Errorf("content-type = %q", resp.ContentType)
	}
}

func TestRenderPattern_MissingFile_Returns404(t *testing.T) {
	dir := t.TempDir()
	resp := New(dir).RenderPattern("nope")
	if resp.Status != 404 {
		t.Errorf("status = %d, want 404", resp.Status)
	}
}
