package fb

import (
	"image/color"
	"testing"
)

const stashHome = "CTN: screen-systems\nselected: \"home\"\nname: \"games\"\nfocus: \"left\"\npanelIndex: 0\n"

// The stash's room is in the footer whenever the field is there: it differs
// from the footer without it, at every size.
func TestFooterStashFree(t *testing.T) {
	for _, sz := range [][2]int{{800, 480}, {960, 360}, {480, 320}} {
		for _, extra := range []string{"", "cartState: \"mounted\"\n", "hotspotActive: 1\nhotspotSsid: \"RooK-1A2B\"\ncartState: \"released\"\n"} {
			without := renderBG(t, stashHome+extra+"---\n", sz[0], sz[1])
			with := renderBG(t, stashHome+extra+"stashFree: \"7.4 GB\"\n---\n", sz[0], sz[1])
			if pixHash(without) == pixHash(with) {
				t.Fatalf("%dx%d %q: stashFree draws nothing", sz[0], sz[1], extra)
			}
		}
	}
}

// On a wide canvas Stash follows Cartridge on the Wi-Fi line; at 480x320 the
// cartridge part wraps to line 2 and Stash goes with it, so line 1 is untouched.
func TestFooterStashFreeWraps(t *testing.T) {
	muted := color.RGBA{0x88, 0x88, 0x88, 0xff}
	base := stashHome + "hotspotActive: 1\nhotspotSsid: \"RooK-1A2B\"\ncartState: \"released\"\n"
	wide0 := renderBG(t, base+"---\n", 960, 360)
	wide1 := renderBG(t, base+"stashFree: \"7.4 GB\"\n---\n", 960, 360)
	if n := countIn(wide1, muted, 20, 360-20, 960, 360) - countIn(wide0, muted, 20, 360-20, 960, 360); n < 20 {
		t.Fatalf("wide: Stash not on the Wi-Fi line: %d", n)
	}
	n0 := renderBG(t, base+"---\n", 480, 320)
	n1 := renderBG(t, base+"stashFree: \"7.4 GB\"\n---\n", 480, 320)
	// line 1 (Wi-Fi, y 308) unchanged; line 2 (y 292) gains the text
	if countIn(n1, muted, 0, 320-20, 480, 320) != countIn(n0, muted, 0, 320-20, 480, 320) {
		t.Fatal("narrow: Stash drawn on the Wi-Fi line")
	}
	if countIn(n1, muted, 0, 320-36, 480, 320-20) <= countIn(n0, muted, 0, 320-36, 480, 320-20) {
		t.Fatal("narrow: Stash missing on line 2")
	}
	// "Cartridge: ejected – safe to remove  ·  Stash: 7.4 GB free" is 59 cols
	// of 64 at 480: it fits on line 2; nothing may reach past the width.
	for y := 0; y < 320; y++ {
		if n1.RGBAAt(479, y) != n0.RGBAAt(479, y) {
			t.Fatal("narrow: text at the right edge")
		}
	}
}

// In a dialog (hint row) the Stash part joins the Cartridge line above the hints.
func TestFooterStashFreeInDialog(t *testing.T) {
	base := "CTN: screen-systems\nselected: \"os:eject\"\nname: \"games\"\nfocus: \"left\"\npanelIndex: 0\nsplit: 1\n" +
		"hotspotActive: 1\nhotspotSsid: \"RooK-1A2B\"\ncartState: \"mounted\"\n" + realOSItems +
		"choiceTitle: \"EJECT\"\nchoiceCursor: 0\nchoiceButtons:\n  - label: \"Eject\"\n  - label: \"Cancel\"\n"
	without := renderBG(t, base+"---\n", 960, 360)
	with := renderBG(t, base+"stashFree: \"158.1 GB\"\n---\n", 960, 360)
	if pixHash(without) == pixHash(with) {
		t.Fatal("dialog footer: stashFree draws nothing")
	}
	// the hint row (y 348) is untouched
	for x := 0; x < 960; x++ {
		for y := 360 - 20; y < 360; y++ {
			if with.RGBAAt(x, y) != without.RGBAAt(x, y) {
				t.Fatalf("dialog footer: Stash on the hint row at (%d,%d)", x, y)
			}
		}
	}
}

// On a narrow canvas where the line above the footer would touch the tower,
// Stash goes to the panel's left edge on that line instead of being dropped.
func TestFooterStashFreeNarrowNextToTower(t *testing.T) {
	base := "CTN: screen-systems\nselected: \"nes\"\nname: \"games\"\nfocus: \"left\"\npanelIndex: 0\ntabs: 1\nside: \"left\"\n" +
		"hotspotActive: 1\nhotspotSsid: \"RooK-1A2B\"\nclientConnected: 1\ncartState: \"mounted\"\n"
	without := renderBG(t, base+"---\n", 480, 320)
	with := renderBG(t, base+"stashFree: \"7.4 GB\"\n---\n", 480, 320)
	diff := func(x0, y0, x1, y1 int) int {
		n := 0
		for y := y0; y < y1; y++ {
			for x := x0; x < x1; x++ {
				if with.RGBAAt(x, y) != without.RGBAAt(x, y) {
					n++
				}
			}
		}
		return n
	}
	if n := diff(244, 320-12-16-12, 480, 320-12-16+4); n < 20 {
		t.Fatalf("Stash missing right of the tower: %d", n)
	}
	if n := diff(0, 0, 244, 320); n != 0 {
		t.Fatalf("tower region changed: %d", n)
	}
	if n := diff(0, 0, 480, 320-12-16-12); n != 0 {
		t.Fatalf("something above the Stash line changed: %d", n)
	}
}
