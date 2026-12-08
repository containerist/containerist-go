package fb

import (
	"bytes"
	"fmt"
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
		{"ghost-rest", withMotion(setsBlock("right", "1"), "ghostRow: \"Crash Bandicoot.bin\"\nghostSide: \"cart\"\nghostAt: 1\n")},
		{"ghost-pinch5", withMotion(setsBlock("right", "1"), "ghostRow: \"Crash Bandicoot.bin\"\nghostSide: \"cart\"\nghostAt: 1\npinch: 5\n")},
		{"ghost-pinch10", withMotion(setsBlock("right", "1"), "ghostRow: \"Crash Bandicoot.bin\"\nghostSide: \"cart\"\nghostAt: 1\npinch: 10\n")},
		{"ghost-fold", withMotion(setsBlock("right", "1"), "ghostRow: \"Crash Bandicoot.bin\"\nghostSide: \"cart\"\nghostAt: 1\nghostFold: 1\n")},
		{"land-up", withMotion(setsNestBlock("right", "1", ""), "landGame: \"Gran Turismo 2.bin\"\nlandSide: \"nest\"\nlandDY: -6\nlandWhite: 1\n")},
		{"land-past", withMotion(setsNestBlock("right", "1", ""), "landGame: \"Gran Turismo 2.bin\"\nlandSide: \"nest\"\nlandDY: 3\nlandWhite: 1\n")},
		{"line-low", withMotion(nestCopied(), "lineDY: 6\n")},
		{"line-past", withMotion(nestCopied(), "lineDY: -3\n")},
		{"failbar-right", withMotion(nestCopyFailed(), "failBarOn: 1\nfailBar: 600\nfailBarDX: 3\n")},
		{"failbar-still", withMotion(nestCopyFailed(), "failBarOn: 1\nfailBar: 600\n")},
		{"power-line-low", withMotion(strings.Replace(powerCTN, "---\n", "powerMsg: \"Power off failed: denied\"\n---\n", 1), "lineDY: 6\n")},
	} {
		pngGolden(t, "motion", c.name, renderCloneAt(t, c.ctn, 800, 480), dir)
	}
}

// nestCopied is the nest view with a copy's outcome line; nestCopyFailed, a
// failed one.
func nestCopied() string {
	return setsNestBlock("right", "1", "copyGame: \"Gran Turismo 2.bin\"\ncopyMsg: \"Copied Gran Turismo 2.bin.\"\ncopyFrom: \"cart\"\n")
}

func nestCopyFailed() string {
	return setsNestBlock("right", "1", "copyGame: \"Gran Turismo 2.bin\"\ncopyMsg: \"Copy failed: the nest is full.\"\ncopyMsgErr: 1\ncopyFrom: \"cart\"\n")
}

// No motion and a zero motion draw the same frame.
func TestMotionZeroIsSettled(t *testing.T) {
	zero := "towerDX: 0\ntowerDY: 0\nlistDX: 0\nlistDY: 0\nbuttonDX: 0\npressStep: 0\nunroll: \"\"\nghostRow: \"\"\npinch: 0\nlandGame: \"\"\nlandDY: 0\nlineDY: 0\nfailBarDX: 0\n"
	for _, ctn := range []string{setsBlock("left", "0"), setsBlock("right", "1"), deleteCart()} {
		a, b := renderCloneAt(t, ctn, 800, 480), renderCloneAt(t, withMotion(ctn, zero), 800, 480)
		if !bytes.Equal(a.Pix, b.Pix) {
			t.Fatal("a zero motion changed the frame")
		}
	}
}

// A ghost row pushes the rows after it down by a row; folded, by half a row.
func TestGhostPushesRowsDown(t *testing.T) {
	base := setsBlock("right", "1")
	a := renderCloneAt(t, base, 800, 480)
	g := renderCloneAt(t, withMotion(base, "ghostRow: \"Crash Bandicoot.bin\"\nghostSide: \"cart\"\nghostAt: 1\n"), 800, 480)
	f := renderCloneAt(t, withMotion(base, "ghostRow: \"Crash Bandicoot.bin\"\nghostSide: \"cart\"\nghostAt: 1\nghostFold: 1\n"), 800, 480)
	if bytes.Equal(a.Pix, g.Pix) || bytes.Equal(a.Pix, f.Pix) || bytes.Equal(g.Pix, f.Pix) {
		t.Fatal("ghost, folded ghost and no ghost must all differ")
	}
	if d := diffBox(a, g); d.Min.X < 244 {
		t.Fatalf("the ghost reaches into the tower: %v", d)
	}
	// the row after the ghost (Tekken 3, text and rule) sits a row lower, half a row folded
	band := image.Rect(244, 90, 780, 110)
	if !sameBand(a, band, g, 22) || !sameBand(a, band, f, 11) {
		t.Fatal("the row after the ghost is not 22 px lower (11 folded)")
	}
	before := image.Rect(244, 46, 780, 68) // the row before it never moves
	if !sameBand(a, before, g, 0) || !sameBand(a, before, f, 0) {
		t.Fatal("the row before the ghost moved")
	}
}

// sameBand reports whether b, dy px lower, shows what a shows in band.
func sameBand(a *image.RGBA, band image.Rectangle, b *image.RGBA, dy int) bool {
	for y := band.Min.Y; y < band.Max.Y; y++ {
		for x := band.Min.X; x < band.Max.X; x++ {
			if a.RGBAAt(x, y) != b.RGBAAt(x, y+dy) {
				return false
			}
		}
	}
	return true
}

// outcome fills the ghost and landing for its own side only, and shifts both
// past the selection by the rows its unfolded set added.
func TestListNoteOutcome(t *testing.T) {
	list := []any{
		map[string]any{"name": "A.bin"}, map[string]any{"name": "B.bin"}, map[string]any{"name": "C.bin"},
	}
	ghost := motion{ghost: "X.bin", ghostSide: "cart", ghostAt: 2, pinch: 5, ghostFold: true}
	land := motion{landGame: "C.bin", landSide: "nest", landDY: -6, landWhite: true}
	for _, c := range []struct {
		name          string
		mo            motion
		side          string
		unfolded, sel int
		ghost         string
		ghostAt       int
		landAt        int
	}{
		{"ghost on its side", ghost, "cart", 0, 5, "X.bin", 2, -1},
		{"ghost on the other side", ghost, "nest", 0, 5, "", 0, -1},
		{"ghost after sel shifts", ghost, "cart", 3, 1, "X.bin", 5, -1},
		{"ghost at sel stays", ghost, "cart", 3, 2, "X.bin", 2, -1},
		{"ghost before sel stays", ghost, "cart", 3, 3, "X.bin", 2, -1},
		{"land after sel shifts", land, "nest", 3, 1, "", 0, 5},
		{"land before sel stays", land, "nest", 3, 2 + 1, "", 0, 2},
		{"land on the other side", land, "cart", 0, 0, "", 0, -1},
		{"land game missing", motion{landGame: "Z.bin", landSide: "cart", landDY: 3, landWhite: true}, "cart", 0, 0, "", 0, -1},
		{"cart landing", motion{landGame: "A.bin", landSide: "cart", landDY: 3}, "cart", 3, 1, "", 0, 0},
	} {
		n := listNote{}.outcome(c.mo, c.side, list, c.unfolded, c.sel)
		if n.ghost != c.ghost || n.landAt != c.landAt || c.ghost != "" && n.ghostAt != c.ghostAt {
			t.Errorf("%s: ghost %q at %d, landAt %d; want %q at %d, %d", c.name, n.ghost, n.ghostAt, n.landAt, c.ghost, c.ghostAt, c.landAt)
		}
	}
	n := listNote{}.outcome(land, "nest", list, 0, 0)
	if n.landDY != -6 || !n.landWhite {
		t.Errorf("landing lost its offset or white: %d %v", n.landDY, n.landWhite)
	}
	n = listNote{}.outcome(ghost, "cart", list, 0, 5)
	if n.pinch != 5 || !n.ghostFold {
		t.Errorf("ghost lost its pinch or fold: %d %v", n.pinch, n.ghostFold)
	}
}

// A ghost with nothing else in the list, or after the last row, is drawn;
// in the nest view it sits in its own column.
func TestGhostEdges(t *testing.T) {
	g := "ghostRow: \"Crash Bandicoot.bin\"\nghostSide: \"cart\"\n"
	empty := "CTN: screen-systems\nselected: \"psx\"\nname: \"games\"\nfocus: \"right\"\npanelIndex: 0\n---\n"
	a, b := renderCloneAt(t, empty, 800, 480), renderCloneAt(t, withMotion(empty, g+"ghostAt: 0\n"), 800, 480)
	if d := diffBox(a, b); d.Empty() || d.Min.X < 244 || d.Min.Y < 44 {
		t.Fatalf("an empty list's ghost: %v", d)
	}
	base := setsBlock("right", "1")
	a = renderCloneAt(t, base, 800, 480)
	b = renderCloneAt(t, withMotion(base, g+"ghostAt: 9\n"), 800, 480)
	if d := diffBox(a, b); d.Empty() || d.Min.X < 244 || d.Max.Y < 224 {
		t.Fatalf("a trailing ghost must draw a row after the last: %v", d)
	}
	nest := setsNestBlock("right", "1", "")
	a = renderCloneAt(t, nest, 800, 480)
	b = renderCloneAt(t, withMotion(nest, "ghostRow: \"Old.bin\"\nghostSide: \"nest\"\nghostAt: 0\n"), 800, 480)
	if d := diffBox(a, b); d.Empty() || d.Min.X < 500 {
		t.Fatalf("the nest ghost must stay in the depot column: %v", d)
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

// A rising line moves only the line: nothing outside its box changes.
func TestLineRiseStaysInItsBox(t *testing.T) {
	base := nestCopied()
	a := renderCloneAt(t, base, 800, 480)
	b := renderCloneAt(t, withMotion(base, "lineDY: 6\n"), 800, 480)
	d := diffBox(a, b)
	if d.Empty() || d.Dy() > 20 {
		t.Fatalf("the rise reaches out of its line: %v", d)
	}
	// the line's baseline is Height-38; its box runs 12 above to 4 below,
	// and the rise is cut there (unclipped, 6 px down reaches 448)
	if y := 480 - 38; d.Min.Y < y-12 || d.Max.Y > y+4 {
		t.Fatalf("the rise is not cut to its box (%d..%d): %v", y-12, y+4, d)
	}
}

// Progress never rises and a failed bar never shows over it.
func TestFailBarSkipsProgress(t *testing.T) {
	base := setsNestBlock("right", "1", setsCopying)
	a := renderCloneAt(t, base, 800, 480)
	b := renderCloneAt(t, withMotion(base, "failBarOn: 1\nfailBar: 600\nlineDY: 6\n"), 800, 480)
	if !bytes.Equal(a.Pix, b.Pix) {
		t.Fatalf("a copy in progress changed: %v", diffBox(a, b))
	}
	if countIn(b, errorRed, 244, 440, 800, 452) != 0 {
		t.Fatal("red in the progress bar's rows")
	}
	if countIn(b, color.RGBA{45, 45, 53, 255}, 244, 446, 800, 452) == 0 {
		t.Fatal("no progress bar track drawn: the check is vacuous")
	}
}

// scrolledGames is a classic game floor of n games, Game 00.bin up, the
// cursor on row sel; skip leaves that row out (the list after a delete).
func scrolledGames(n, sel, skip int) string {
	var b strings.Builder
	fmt.Fprintf(&b, "CTN: screen-systems\nselected: \"psx\"\nname: \"games\"\nfocus: \"right\"\npanelIndex: %d\ngames:\n", sel)
	for i := 0; i < n; i++ {
		if i != skip {
			fmt.Fprintf(&b, "  - name: \"Game %02d.bin\"\n", i)
		}
	}
	return b.String() + "---\n"
}

// A ghost lays the window out as the frame before the delete did: the
// deleted row still a slot, so on a scrolled list nothing above it moves,
// the "+N more" counts stay, and the list below it stays too. Only the
// count in the header (one game fewer) differs.
func TestGhostKeepsTheScrolledWindow(t *testing.T) {
	for _, at := range []int{3, 15, 28} { // near the top, the middle, near the bottom
		before := renderCloneAt(t, scrolledGames(30, at, -1), 800, 480)
		ghost := renderCloneAt(t, withMotion(scrolledGames(30, min(at, 28), at), fmt.Sprintf("ghostRow: \"Game %02d.bin\"\nghostSide: \"cart\"\nghostAt: %d\n", at, at)), 800, 480)
		if d := diffBox(before, ghost); d.Max.Y > 40 {
			t.Errorf("ghost at %d: the window moved under the header: %v", at, d)
		}
	}
}

// The tabs view shakes a failed copy's bar red, like the nest view.
func TestFailBarInTabs(t *testing.T) {
	a := renderCloneAt(t, nestCopyFailed(), 480, 320)
	b := renderCloneAt(t, withMotion(nestCopyFailed(), "failBarOn: 1\nfailBar: 600\nfailBarDX: 3\n"), 480, 320)
	if d := diffBox(a, b); d.Empty() || d.Min.Y < 320-60 {
		t.Fatalf("no failed bar under the tab's line: %v", d)
	}
	if countIn(b, errorRed, 0, 320-38+5, 480, 320-38+8) <= countIn(a, errorRed, 0, 320-38+5, 480, 320-38+8) {
		t.Fatal("the failed bar is not red")
	}
}
