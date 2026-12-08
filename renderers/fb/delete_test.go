package fb

import (
	"bytes"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// deleteCart is the DELETE? dialog over the classic psx list (no depot):
// a one-file cartridge game, the cursor on Cancel.
func deleteCart() string {
	return strings.Replace(setsBlock("right", "0"), "games:\n", `deleteGame: "Metal Gear Solid.bin"
deleteSide: "cart"
deleteFrom: "from the cartridge"
deleteCursor: 1
games:
`, 1)
}

// deleteStashSet is the dialog over the stash's psx list: a set of three
// files besides its index (tabs below 640 wide, three columns above).
func deleteStashSet() string {
	s := setsNestBlock("nest", "0", `deleteGame: "Tekken 3.cue"
deleteSide: "stash"
deleteFiles: 3
deleteFrom: "from the stash"
deleteFilesText: "and its 3 files"
deleteCursor: 1
`)
	return strings.Replace(s, `side: "rook"`, `side: "nest"`, 1)
}

// tabsFocus turns a nest-view fixture's focus "nest" into the tabs layout's
// "right" (the panel shows the side's list).
func tabsFocus(ctn string) string {
	return strings.Replace(ctn, `focus: "nest"`, `focus: "right"`, 1)
}

// One PNG golden per case at 480x320 and 800x480 (testdata/delete/);
// -update rewrites them. DELETE_PNG_DIR=<dir> also writes each there for review.
func TestDeletePanelGoldens(t *testing.T) {
	dir := os.Getenv("DELETE_PNG_DIR")
	for _, sz := range []struct {
		prefix string
		w, h   int
	}{{"480-", 480, 320}, {"800-", 800, 480}} {
		stash := deleteStashSet()
		if sz.w < 640 {
			stash = tabsFocus(stash)
		}
		for _, c := range []struct{ name, ctn string }{
			{"cart", deleteCart()},
			{"stash-set", stash},
		} {
			deleteGolden(t, sz.prefix+c.name, renderCloneAt(t, c.ctn, sz.w, sz.h), dir)
		}
	}
}

// deleteGolden compares got with testdata/delete/<name>.png (-update writes
// it), and writes a copy to dir when set.
func deleteGolden(t *testing.T, name string, got *image.RGBA, dir string) {
	t.Helper()
	pngGolden(t, "delete", name, got, dir)
}

// pngGolden compares got with testdata/<folder>/<name>.png (-update writes
// it), and writes a copy to dir as <folder>-<name>.png when set.
func pngGolden(t *testing.T, folder, name string, got *image.RGBA, dir string) {
	t.Helper()
	save := func(path string) {
		var buf bytes.Buffer
		if err := png.Encode(&buf, got); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, buf.Bytes(), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	path := filepath.Join("testdata", folder, name+".png")
	if *update {
		os.MkdirAll(filepath.Dir(path), 0o755)
		save(path)
	}
	if dir != "" {
		save(filepath.Join(dir, folder+"-"+name+".png"))
	}
	f, err := os.Open(path)
	if err != nil {
		t.Fatalf("%s: no golden yet: run go test -update (%v)", name, err)
	}
	want, err := png.Decode(f)
	f.Close()
	if err != nil {
		t.Fatal(err)
	}
	w := image.NewRGBA(want.Bounds())
	draw.Draw(w, w.Bounds(), want, image.Point{}, draw.Src)
	if !bytes.Equal(w.Pix, got.Pix) {
		t.Errorf("%s/%s: the picture changed", folder, name)
	}
}

// The dialog replaces the list it deletes from: the classic panel, the
// tabs panel, and on the wide view the stash's column (the cartridge list
// stays). The cursor's button (Cancel, the second) is accent-filled.
func TestDeletePanelPlacement(t *testing.T) {
	r := New()
	// panelTop = 40-12 = 28: the title at +18, the buttons around +132.
	cart := renderBG(t, deleteCart(), 480, 320)
	if countIn(cart, r.Accent, 244, 30, 468, 50) < 40 {
		t.Fatal("classic: no DELETE? title in the panel")
	}
	if countIn(cart, r.Accent, 244+76, 150, 244+146, 166) < 200 {
		t.Fatal("classic: Cancel is not the accent-filled button")
	}
	if countIn(cart, r.Accent, 244, 150, 244+70, 166) > 40 {
		t.Fatal("classic: Delete is filled with the cursor on Cancel")
	}
	if pixHash(cart) == pixHash(renderBG(t, setsBlock("right", "0"), 480, 320)) {
		t.Fatal("classic: the dialog draws nothing")
	}
	narrow := renderBG(t, tabsFocus(deleteStashSet()), 480, 320)
	if countIn(narrow, r.Accent, 244, 30, 468, 50) < 40 {
		t.Fatal("tabs: no DELETE? title in the panel")
	}
	wide := renderBG(t, deleteStashSet(), 800, 480)
	if countIn(wide, r.Accent, 511, 30, 788, 50) < 40 {
		t.Fatal("wide: no DELETE? title in the stash column")
	}
	if countIn(wide, r.Accent, 218, 30, 495, 50) > 0 {
		t.Fatal("wide: the dialog covers the cartridge column")
	}
}

// A set adds the muted "and its N files" line; a lone game has none.
func TestDeletePanelSetLine(t *testing.T) {
	set := renderBG(t, tabsFocus(deleteStashSet()), 480, 320)
	alone := renderBG(t, strings.Replace(tabsFocus(deleteStashSet()), "deleteFilesText: \"and its 3 files\"\n", "", 1), 480, 320)
	// the third text line sits at panelTop+52+44 = 124 (baseline)
	muted := color.RGBA{0x88, 0x88, 0x88, 0xff}
	if countIn(set, muted, 244, 112, 468, 128) == 0 {
		t.Fatal("set: no files line")
	}
	if countIn(alone, muted, 244, 112, 468, 128) != 0 {
		t.Fatal("lone game: a files line is drawn")
	}
}

// With no depot the classic list carries the copy line for a delete's
// outcome: red on error, at the column's bottom.
func TestClassicListShowsTheDeleteOutcome(t *testing.T) {
	plain := setsBlock("right", "0")
	refused := strings.Replace(plain, "games:\n", "copyGame: \"Metal Gear Solid.bin\"\ncopyMsg: \"could not delete Metal Gear Solid.bin: busy\"\ncopyMsgErr: 1\ngames:\n", 1)
	if countIn(renderBG(t, refused, 480, 320), errorRed, 244, 320-60, 470, 320-24) == 0 {
		t.Fatal("no red outcome line on the classic list")
	}
	if countIn(renderBG(t, plain, 480, 320), errorRed, 244, 0, 470, 320) != 0 {
		t.Fatal("red on the plain classic list")
	}
}
