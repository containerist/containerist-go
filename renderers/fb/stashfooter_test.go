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
