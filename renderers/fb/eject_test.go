package fb

import (
	"image"
	"image/color"
	"strings"
	"testing"
)

const ejectCTN = `CTN: screen-systems
selected: "os:eject"
name: "games"
focus: "left"
panelIndex: 0
split: 1
cartState: "mounted"
status:
  - label: "Wi-Fi:"
    value: "not connected"
  - label: "Cartridge:"
    value: "mounted"
    active: 1
osItems:
  - id: "os:eject"
    label: "Eject cartridge"
---
`

// ejectIn is ejectCTN for another cartState, with that state's words.
func ejectIn(state, words string) string {
	return strings.NewReplacer(`cartState: "mounted"`, `cartState: "`+state+`"`, "value: \"mounted\"\n    active: 1\n", "value: \""+words+"\"\n").Replace(ejectCTN)
}

func TestEjectPanelPerState(t *testing.T) {
	r := New()
	mounted := renderBG(t, ejectCTN, 960, 360)
	if n := countIn(mounted, r.Accent, 244, 30, 700, 60); n < 40 {
		t.Fatalf("eject title missing: %d", n)
	}
	released := renderBG(t, ejectIn("released", "ejected – safe to remove"), 960, 360)
	absent := renderBG(t, ejectIn("absent", "none"), 960, 360)
	if pixHash(released) == pixHash(mounted) || pixHash(absent) == pixHash(released) {
		t.Fatal("mounted, released and absent must draw different panels")
	}
}

func TestSplitTowerDiffersFromClosed(t *testing.T) {
	home := "CTN: screen-systems\nselected: \"home\"\nname: \"games\"\nfocus: \"left\"\npanelIndex: 0\n---\n"
	plain := pixHash(renderBG(t, home, 960, 360))
	split := pixHash(renderBG(t, strings.Replace(home, "---\n", "split: 1\n---\n", 1), 960, 360))
	if plain == split {
		t.Fatal("split must draw a gap between GAMES and SYSTEM")
	}
}

func TestFooterCartState(t *testing.T) {
	home := "CTN: screen-systems\nselected: \"home\"\nname: \"games\"\nfocus: \"left\"\npanelIndex: 0\n" + stWifi
	plain := renderBG(t, home+"---\n", 960, 360)
	with := renderBG(t, home+itMounted+"---\n", 960, 360)
	r := New()
	// the footer line sits at height-12; the cartridge text is right of the Wi-Fi text
	if countIn(with, r.Accent, 200, 360-20, 600, 360) <= countIn(plain, r.Accent, 200, 360-20, 600, 360) {
		t.Fatal("mounted cartridge state must add accent text to the footer")
	}
}

func TestBuildTowerRowsSplitMarksSystemHeader(t *testing.T) {
	for _, sel := range []string{"home", "nes", "os"} {
		rows := buildTowerRows(sel, "games", []towerFloor{{ID: "nes", Label: "nes"}}, []towerFloor{{ID: "os:eject", Label: "Eject cartridge"}}, true)
		n := 0
		for _, rw := range rows {
			if rw.gapAbove {
				n++
				if rw.label != "SYSTEM" {
					t.Fatalf("%s: gap above %q, want SYSTEM", sel, rw.label)
				}
			}
		}
		if n != 1 {
			t.Fatalf("%s: %d gaps, want 1", sel, n)
		}
	}
}

// A disabled SYSTEM item (no cartridge to eject or clone) is drawn like a
// missing floor: greyed, even when selected.
func TestBuildTowerRowsDisabledOSItem(t *testing.T) {
	items := []towerFloor{{ID: "os:eject", Label: "Eject cartridge", Missing: true}, {ID: "os:exit", Label: "Exit to shell"}}
	rows := buildTowerRows("os:eject", "no cartridge", nil, items, true)
	got := map[string]bool{}
	for _, rw := range rows {
		if rw.kind == kItem {
			got[rw.label] = rw.missing
		}
	}
	if !got["EJECT CARTRIDGE"] || got["EXIT TO SHELL"] {
		t.Fatalf("missing flags = %v", got)
	}
}

// A dialog draws its key hint on the footer line from the panel's edge on:
// the cartridge state then takes its own line above the Wi-Fi status.
func TestFooterCartStateClearsDialogHint(t *testing.T) {
	r := New()
	dialog := strings.Replace(ejectCTN, "---\n", `choiceTitle: "EJECT"
choiceCursor: 0
choiceButtons:
  - label: "Eject"
  - label: "Cancel"
---
`, 1)
	img := renderBG(t, dialog, 960, 360)
	// Behind the open dialog the footer is dimmed.
	dot := image.NewRGBA(image.Rect(0, 0, 1, 1))
	dot.Set(0, 0, r.Accent)
	r.dim(dot)
	dimAccent := dot.RGBAAt(0, 0)
	if n := countIn(img, dimAccent, 244, 360-20, 960, 360); n != 0 {
		t.Fatalf("cartridge state runs into the dialog hint: %d accent pixels", n)
	}
	if n := countIn(img, dimAccent, 20, 360-40, 240, 360-20); n == 0 {
		t.Fatal("cartridge state missing above the Wi-Fi line")
	}
}

// On a narrow canvas a long Wi-Fi + cartridge line doesn't fit: the
// cartridge state takes its own line instead of running off the edge.
func TestFooterCartStateWrapsOnNarrowCanvas(t *testing.T) {
	muted := color.RGBA{0x88, 0x88, 0x88, 0xff}
	ctn := "CTN: screen-systems\nselected: \"home\"\nname: \"games\"\nfocus: \"left\"\npanelIndex: 0\nhotspotActive: 1\nhotspotSsid: \"RooK-1A2B\"\ncartState: \"released\"\n" + stWait + itReleased + "---\n"
	// "Hotspot: RooK-1A2B (waiting)" ends at x=216; with "  ·  Cartridge:
	// ejected – safe to remove" the line would need 68 columns of 64.
	img := renderBG(t, ctn, 480, 320)
	if n := countIn(img, muted, 230, 320-20, 480, 320); n != 0 {
		t.Fatalf("cartridge state on the Wi-Fi line of a narrow canvas: %d", n)
	}
	if n := countIn(img, muted, 20, 320-36, 240, 320-20); n < 40 {
		t.Fatalf("cartridge state missing above the Wi-Fi line: %d", n)
	}
	// the wide canvas keeps it on the one line
	wide := renderBG(t, ctn, 960, 360)
	if n := countIn(wide, muted, 230, 360-20, 600, 360); n < 40 {
		t.Fatalf("wide canvas: cartridge state not on the Wi-Fi line: %d", n)
	}
}

// basicfont is ASCII-only: the footer's "·" and "–" must not draw the
// replacement box. The dot is a 2×2 square; the dash is a hyphen.
func TestDrawTextMiddleDotAndEnDash(t *testing.T) {
	r := New()
	white := color.RGBA{0xff, 0xff, 0xff, 0xff}
	text := func(s string) *image.RGBA {
		img := image.NewRGBA(image.Rect(0, 0, 40, 20))
		r.drawText(img, s, 0, 15, white)
		return img
	}
	if n := countIn(text("·"), white, 0, 0, 40, 20); n != 4 {
		t.Fatalf("middle dot: %d pixels, want a 2x2 dot", n)
	}
	if pixHash(text("a–b")) != pixHash(text("a-b")) {
		t.Fatal("en dash must draw as a hyphen")
	}
	if pixHash(text("a·b")) == pixHash(text("a b")) {
		t.Fatal("middle dot drew nothing")
	}
}

// The real swappable SYSTEM menu: 7 items, a 9-row split tower that reaches
// down to the footer.
const realOSItems = `osItems:
  - id: "os:connect"
    label: "Hotspot connect"
  - id: "os:wifi"
    label: "Wi-Fi connect"
  - id: "os:nest"
    label: "Nest connect"
  - id: "os:eject"
    label: "Eject cartridge"
  - id: "os:clone"
    label: "Clone cartridge"
  - id: "os:extras"
    label: "Extras..."
  - id: "os:poweroff"
    label: "Power off"
`

// The cartridge footer never draws over the tower: when its own line above
// the Wi-Fi status would reach the tower, it is left out for that frame.
func TestFooterCartStateNeverOverTheTower(t *testing.T) {
	base := "CTN: screen-systems\nselected: \"os:eject\"\nname: \"games\"\nfocus: \"left\"\npanelIndex: 0\nsplit: 1\n" +
		"hotspotActive: 1\nhotspotSsid: \"RooK-1A2B\"\n" + realOSItems +
		"choiceTitle: \"EJECT\"\nchoiceCursor: 0\nchoiceButtons:\n  - label: \"Eject\"\n  - label: \"Cancel\"\n"
	for _, sz := range [][2]int{{960, 360}, {480, 320}} {
		for _, st := range []struct{ state, item string }{{"mounted", itMounted}, {"released", itReleased}} {
			with := renderBG(t, base+"cartState: \""+st.state+"\"\n"+stWait+st.item+"---\n", sz[0], sz[1])
			without := renderBG(t, base+stWait+"---\n", sz[0], sz[1])
			// Narrowed on purpose: the old blanket area check encoded the 7-floor
			// geometry. This fails only when the footer overwrites non-background
			// tower pixels (relies on New().Background being the render background).
			// the tower's area: front + side, roof to the canvas bottom less the footer line;
			// a footer in the empty background below the tower is fine
			bg := New().Background
			for x := 0; x < 244; x++ {
				for y := 0; y < sz[1]-24; y++ {
					if with.RGBAAt(x, y) != without.RGBAAt(x, y) && without.RGBAAt(x, y) != bg {
						t.Fatalf("%dx%d %s: footer drawn over the tower at (%d,%d)", sz[0], sz[1], st.state, x, y)
					}
				}
			}
		}
	}
}

// A card-supplied header label (the GAMES header names the cartridge's OS)
// is clipped short of the hint/chevron: 16 cells at the 150 px front.
func TestTowerHeaderLabelClipped(t *testing.T) {
	home := "CTN: screen-systems\nselected: \"home\"\nfocus: \"left\"\npanelIndex: 0\nsplit: 1\nname: \"%s\"\n---\n"
	long := renderBG(t, strings.Replace(home, "%s", "ABCDEFGHIJKLMNOPQRSTUVWXYZ", 1), 960, 360)
	clipped := renderBG(t, strings.Replace(home, "%s", "ABCDEFGHIJKLM...", 1), 960, 360)
	if pixHash(long) != pixHash(clipped) {
		t.Fatal("a long header label must draw as its clipped form")
	}
}
