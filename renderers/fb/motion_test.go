package fb

import (
	"bytes"
	"image"
	"image/color"
	"os"
	"strings"
	"testing"
)

// withMotion adds motion fields to a fixture's block.
func withMotion(ctn, fields string) string {
	return strings.Replace(ctn, "---\n", fields+"---\n", 1)
}

// One PNG golden per motion frame at 800x480 (testdata/motion/); -update
// rewrites them. MOTION_PNG_DIR=<dir> also writes each there for review.
func TestMotionGoldens(t *testing.T) {
	dir := os.Getenv("MOTION_PNG_DIR")
	stash := deleteStashSet()
	for _, c := range []struct{ name, ctn string }{
		{"tower-down", withMotion(setsBlock("left", "0"), "towerDY: 3\n")},
		{"tower-left", withMotion(setsBlock("left", "0"), "towerDX: -3\n")},
		{"list-down", withMotion(setsBlock("right", "1"), "listDY: 3\n")},
		{"list-right", withMotion(setsBlock("right", "1"), "listDX: 3\n")},
		{"button-left", withMotion(deleteCart(), "buttonDX: -3\n")},
		{"press-1", withMotion(deleteCart(), "pressStep: 1\n")},
		{"press-2", withMotion(deleteCart(), "pressStep: 2\n")},
		{"unroll-half", withMotion(deleteCart(), "unroll: \"half\"\n")},
		{"unroll-past", withMotion(deleteCart(), "unroll: \"past\"\n")},
		{"stash-half", withMotion(stash, "unroll: \"half\"\n")},
	} {
		pngGolden(t, "motion", c.name, renderCloneAt(t, c.ctn, 800, 480), dir)
	}
}

// No motion and a zero motion draw the same frame.
func TestMotionZeroIsSettled(t *testing.T) {
	zero := "towerDX: 0\ntowerDY: 0\nlistDX: 0\nlistDY: 0\nbuttonDX: 0\npressStep: 0\nunroll: \"\"\n"
	for _, ctn := range []string{setsBlock("left", "0"), setsBlock("right", "1"), deleteCart()} {
		a, b := renderCloneAt(t, ctn, 800, 480), renderCloneAt(t, withMotion(ctn, zero), 800, 480)
		if !bytes.Equal(a.Pix, b.Pix) {
			t.Fatal("a zero motion changed the frame")
		}
	}
}

// A tower nudge moves only the tower: the panel column stays as it is.
func TestTowerNudgeStaysInTheTower(t *testing.T) {
	a := renderCloneAt(t, setsBlock("left", "0"), 800, 480)
	b := renderCloneAt(t, withMotion(setsBlock("left", "0"), "towerDY: 3\n"), 800, 480)
	if bytes.Equal(a.Pix, b.Pix) {
		t.Fatal("the nudge drew nothing")
	}
	if d := diffBox(a, b); d.Min.X < 20-3 || d.Max.X > 244 {
		t.Fatalf("the nudge reaches out of the tower: %v", d)
	}
}

// The unroll's half shows the top of the dialog; below it the dimmed screen.
func TestUnrollHalfCutsTheDialog(t *testing.T) {
	yellow := color.RGBA{0xff, 0xe0, 0x00, 0xff} // renderCloneAt's accent
	full := renderCloneAt(t, deleteCart(), 800, 480)
	half := renderCloneAt(t, withMotion(deleteCart(), "unroll: \"half\"\n"), 800, 480)
	// The title (top) is there in both; the buttons (lower) only when whole.
	if countIn(half, yellow, 244, 20, 788, 40) == 0 {
		t.Fatal("the half lost the title")
	}
	if countIn(full, yellow, 244, 120, 788, 160) == 0 || countIn(half, yellow, 244, 120, 788, 160) != 0 {
		t.Fatal("the half shows the buttons")
	}
}

// diffBox is the bounds of the pixels that differ between a and b.
func diffBox(a, b *image.RGBA) image.Rectangle {
	var box image.Rectangle
	for y := a.Rect.Min.Y; y < a.Rect.Max.Y; y++ {
		for x := a.Rect.Min.X; x < a.Rect.Max.X; x++ {
			if a.RGBAAt(x, y) != b.RGBAAt(x, y) {
				box = box.Union(image.Rect(x, y, x+1, y+1))
			}
		}
	}
	return box
}
