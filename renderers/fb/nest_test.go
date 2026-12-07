package fb

import (
	"crypto/sha256"
	"encoding/hex"
	"flag"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"os"
	"strings"
	"testing"
	"unicode/utf8"

	"containerist"
)

var update = flag.Bool("update", false, "rewrite testdata golden hashes")

const classicCTN = `CTN: screen-systems
selected: "snes"
name: "games"
focus: "right"
panelIndex: 1
hotspotActive: 1
hotspotSsid: "RooK-1A2B"
hotspotClients: 0
status:
  - label: "Hotspot:"
    value: "RooK-1A2B (waiting)"
systems:
  - system: "gb"
    filecount: 2
  - system: "nes"
    filecount: 3
  - system: "snes"
    filecount: 3
osItems:
  - id: "os:connect"
    label: "Hotspot connect"
games:
  - name: "Super Mario World.sfc"
  - name: "Super Metroid.sfc"
  - name: "Zelda - A Link to the Past.sfc"
---
`

func render(t *testing.T, ctn string, w, h int) *image.RGBA {
	t.Helper()
	r := New()
	r.Width, r.Height = w, h
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	r.drawScreenSystems(img, containerist.ParseCTN(ctn)[0], 40)
	return img
}

func pixHash(img *image.RGBA) string {
	sum := sha256.Sum256(img.Pix)
	return hex.EncodeToString(sum[:])
}

func TestClassicScreenUnchanged(t *testing.T) {
	got := pixHash(render(t, classicCTN, 800, 480))
	const path = "testdata/classic.sha256"
	if *update {
		os.MkdirAll("testdata", 0o755)
		os.WriteFile(path, []byte(got+"\n"), 0o644)
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("no golden yet: run go test -run TestClassicScreenUnchanged -update (%v)", err)
	}
	if got != strings.TrimSpace(string(want)) {
		t.Fatal("the classic screen changed — the refactor must be pixel-identical")
	}
}

const nestCTN = `CTN: screen-systems
selected: "snes"
name: "games"
focus: "nest"
panelIndex: 0
nest: 1
nestIndex: 0
hotspotActive: 1
hotspotSsid: "RooK-1A2B"
status:
  - label: "Hotspot:"
    value: "RooK-1A2B (waiting)"
linked:
  - system: "c64"
    nest: 1
  - system: "snes"
    cart: 1
    nest: 1
games:
  - name: "Super Mario World.sfc"
    both: 1
nestGames:
  - name: "F-Zero.sfc"
  - name: "Super Mario World.sfc"
    both: 1
copyActive: 1
copyFrom: "cart"
copyGame: "Super Metroid.sfc"
copyDone: 50
copyTotal: 100
---
`

// roofC is the tower roof's colour: only a tower draws it.
var roofC = color.RGBA{0x24, 0x24, 0x2c, 0xff}

func TestNestLayoutHasNoRightTower(t *testing.T) {
	img := render(t, strings.Replace(nestCTN, `focus: "nest"`, `focus: "left"`, 1), 800, 480)
	if countIn(img, roofC, 0, 0, 250, 480) == 0 {
		t.Fatal("control: the cartridge tower's roof is missing")
	}
	if n := countIn(img, roofC, 250, 0, 800, 480); n != 0 {
		t.Fatalf("a tower is drawn right of the cartridge tower: %d roof pixels", n)
	}
}

// The wide nest view's tower has the normal screen's geometry: tx 20, tw 150,
// depth 34; towerTop = (480-(9*30+17))/2+17 = 113, towerBot = 113+270 = 383.
func TestNestTowerHasTheNormalGeometry(t *testing.T) {
	line := color.RGBA{0x2d, 0x2d, 0x35, 0xff}
	img := render(t, strings.Replace(nestCTN, `focus: "nest"`, `focus: "left"`, 1), 800, 480)
	for _, y := range []int{150, 250, 350} {
		if got := img.RGBAAt(169, y); got != line {
			t.Fatalf("no front right edge at x 169, y %d: %v", y, got)
		}
		if got := img.RGBAAt(20, y); got != line {
			t.Fatalf("no front left edge at x 20, y %d: %v", y, got)
		}
	}
	// the side plane's back edge: x = 170+34 = 204, from towerTop-17
	if got := img.RGBAAt(204, 200); got != line {
		t.Fatalf("no side-plane back edge at x 204: %v", got)
	}
}

func TestNestListsAreWider(t *testing.T) {
	r := New()
	muted := color.RGBA{0x88, 0x88, 0x88, 0xff}
	accent := color.RGBAModel.Convert(r.Accent).(color.RGBA)
	// The source rule (panelTop+6..+8 = y 34..35) spans each list's width:
	// cartridge [218, 495), nest [511, 788). Before: [160, 392) and [408, 640).
	img := render(t, strings.Replace(nestCTN, `focus: "nest"`, `focus: "right"`, 1), 800, 480)
	for _, x := range []int{218, 400, 494} {
		if got := img.RGBAAt(x, 34); got != accent {
			t.Fatalf("cartridge rule missing at x %d: %v", x, got)
		}
	}
	if got := img.RGBAAt(500, 34); got == accent {
		t.Fatal("cartridge rule runs into the gutter")
	}
	for _, x := range []int{511, 700, 787} {
		if got := img.RGBAAt(x, 34); got != muted {
			t.Fatalf("nest rule missing at x %d: %v", x, got)
		}
	}
}

// marksCTN has a nest-only (c64), a cart-only (nes) and a shared (snes)
// floor. Rows: header y 113..143, c64 143..173, nes 173..203, snes 203..233.
// Marks: cartridge x [134,140), nest x [144,150), y [y0+12, y0+18).
const marksCTN = `CTN: screen-systems
selected: "snes"
name: "games"
focus: "left"
nest: 1
linked:
  - system: "c64"
    nest: 1
  - system: "nes"
    cart: 1
  - system: "snes"
    cart: 1
    nest: 1
---
`

const markCartX, markNestX = 134, 144 // markDY (12) is the renderer's

// markAt reports a mark's look at (x, y0+markDY): "filled" (centre in c),
// "outline" (muted border, hollow centre) or "none".
func markAt(img *image.RGBA, x, y0 int, c color.Color) string {
	muted := color.RGBA{0x88, 0x88, 0x88, 0xff}
	want := color.RGBAModel.Convert(c).(color.RGBA)
	y := y0 + markDY
	switch {
	case img.RGBAAt(x+2, y+2) == want && img.RGBAAt(x+3, y+3) == want && img.RGBAAt(x, y) == want && img.RGBAAt(x+5, y+5) == want:
		return "filled"
	case img.RGBAAt(x, y) == muted && img.RGBAAt(x+5, y+5) == muted && img.RGBAAt(x+2, y+2) != muted:
		return "outline"
	}
	return "none"
}

func TestNestFloorsShowTwoMarks(t *testing.T) {
	r := New()
	img := renderBG(t, marksCTN, 800, 480)
	cases := []struct {
		name       string
		y0         int
		cart, nest string
		c          color.Color
	}{
		{"c64 (nest only)", 143, "outline", "filled", r.Foreground},
		{"nes (cart only)", 173, "filled", "outline", r.Foreground},
		{"snes (both, selected)", 203, "filled", "filled", r.OnAccent},
	}
	for _, k := range cases {
		if got := markAt(img, markCartX, k.y0, k.c); got != k.cart {
			t.Errorf("%s: cartridge mark %s, want %s", k.name, got, k.cart)
		}
		if got := markAt(img, markNestX, k.y0, k.c); got != k.nest {
			t.Errorf("%s: nest mark %s, want %s", k.name, got, k.nest)
		}
	}
}

func TestNestFloorsAreNotGreyedWhenOneSideHasThem(t *testing.T) {
	r := New()
	img := renderBG(t, marksCTN, 800, 480)
	// c64 (nest only) and nes (cart only): normal foreground labels.
	for _, y0 := range []int{143, 173} {
		if countIn(img, r.Foreground, 34, y0+5, 130, y0+25) == 0 {
			t.Fatalf("floor at y %d is greyed out", y0)
		}
	}
}

func TestNestOfflineDrawsOnlyTheCartridgeMark(t *testing.T) {
	r := New()
	for _, flag := range []string{"nestOffline", "nestLoading"} {
		img := renderBG(t, strings.Replace(marksCTN, "nest: 1\n", "nest: 1\n"+flag+": 1\n", 1), 800, 480)
		if got := markAt(img, markCartX, 173, r.Foreground); got != "filled" {
			t.Fatalf("%s: nes cartridge mark %s, want filled", flag, got)
		}
		if got := markAt(img, markNestX, 173, r.Foreground); got != "none" {
			t.Fatalf("%s: nes nest mark %s, want none", flag, got)
		}
	}
}

func TestPlainScreenHasNoMarks(t *testing.T) {
	r := New()
	plain := `CTN: screen-systems
selected: "snes"
name: "games"
focus: "left"
systems:
  - system: "nes"
  - system: "snes"
---
`
	img := renderBG(t, plain, 800, 480)
	// nes is row 1 (y 143..173) here.
	if got := markAt(img, markCartX, 143, r.Foreground); got != "none" {
		t.Fatalf("plain screen draws a cartridge mark: %s", got)
	}
}

func TestLongFloorLabelStopsBeforeTheMarks(t *testing.T) {
	r := New()
	ctn := strings.Replace(marksCTN, `system: "nes"`, `system: "mame-libretro-extra"`, 1)
	img := renderBG(t, ctn, 800, 480)
	// The label stops at least 4px before the cartridge mark (x 134); the
	// unclipped 19-char label would run to x 167.
	if n := countIn(img, r.Foreground, 126, 173+3, markCartX, 173+30); n != 0 {
		t.Fatalf("label runs into the marks: %d foreground pixels in x 126..134", n)
	}
	if got := markAt(img, markCartX, 173, r.Foreground); got != "filled" {
		t.Fatalf("the cartridge mark is %s under a long label", got)
	}
	// MAME-LIBRETRO (13 chars) fits whole.
	full := renderBG(t, strings.Replace(marksCTN, `system: "nes"`, `system: "mame-libretro"`, 1), 800, 480)
	cut := renderBG(t, strings.Replace(marksCTN, `system: "nes"`, `system: "mame-libretrX"`, 1), 800, 480)
	if pixHash(full) == pixHash(cut) {
		t.Fatal("control: different labels render the same")
	}
	if countIn(full, r.Foreground, 34+12*7, 173+5, 34+13*7, 173+25) == 0 {
		t.Fatal("MAME-LIBRETRO lost its last letter")
	}
}

func TestNestLayoutIgnoredOnSmallScreen(t *testing.T) {
	small := render(t, nestCTN, 480, 320)
	classic := render(t, strings.Replace(nestCTN, "nest: 1\n", "", 1), 480, 320)
	if pixHash(small) != pixHash(classic) {
		t.Fatal("the 480x320 screen must ignore the nest layout")
	}
}

func TestNestOfflineDoesNotPanic(t *testing.T) {
	render(t, strings.Replace(nestCTN, "nest: 1\n", "nest: 1\nnestOffline: 1\n", 1), 800, 480)
	render(t, strings.Replace(nestCTN, "copyActive: 1\n", "replaceGame: \"Tetris.gb\"\nreplaceCursor: 1\n", 1), 800, 480)
}

func TestBuildTowerRowsMarksMissing(t *testing.T) {
	floors := []towerFloor{{ID: "c64", Label: "c64", Missing: true}, {ID: "snes", Label: "snes"}}
	rows := buildTowerRows("snes", "GAMES", floors, nil, false)
	var missing, present int
	for _, rw := range rows {
		if rw.kind == kItem && rw.missing {
			missing++
		} else if rw.kind == kItem {
			present++
		}
	}
	if missing != 1 || present != 1 {
		t.Fatalf("missing %d present %d, want 1 and 1", missing, present)
	}
}

const missingCTN = `CTN: screen-systems
selected: "c64"
name: "games"
focus: "left"
nest: 1
linked:
  - system: "c64"
  - system: "snes"
    cart: 1
    nest: 1
---
`

// A floor neither side has (shouldn't happen in the linked list) is greyed,
// with an accent outline when selected.
func TestNestSelectedMissingFloorIsMutedWithOutline(t *testing.T) {
	r := New()
	accent := color.RGBAModel.Convert(r.Accent).(color.RGBA)
	img := render(t, missingCTN, 800, 480)
	// Tower: tx=20, tw=150, floorH=30; towerTop=113; c64 is row 1: y 143..173.
	y0 := 113 + 30
	if got := img.RGBAAt(20+148-30, y0+25); got == accent {
		t.Fatal("a selected floor neither side has must not be filled bright")
	}
	if got := img.RGBAAt(20+1, y0+15); got != accent {
		t.Fatalf("selected missing floor has no accent outline: %v", got)
	}
	if got := img.RGBAAt(20+60, y0+2); got != accent {
		t.Fatalf("selected missing floor has no accent top outline: %v", got)
	}
	// Control: with the cartridge having c64 the floor is the bright active one.
	img = render(t, strings.Replace(missingCTN, `  - system: "c64"`+"\n", `  - system: "c64"`+"\n    cart: 1\n", 1), 800, 480)
	if got := img.RGBAAt(20+100, y0+25); got != accent {
		t.Fatal("present selected floor should be bright")
	}
}

func TestNestOfflineReplacesTheNestList(t *testing.T) {
	r := New()
	sec := color.RGBAModel.Convert(r.Secondary).(color.RGBA)
	has := func(img *image.RGBA) bool {
		for x := 511; x < 788; x++ {
			for y := 40; y < 440; y++ {
				if img.RGBAAt(x, y) == sec {
					return true
				}
			}
		}
		return false
	}
	if !has(render(t, nestCTN, 800, 480)) {
		t.Fatal("control: the nest list should draw in column 3")
	}
	for _, flag := range []string{"nestOffline", "nestLoading"} {
		img := render(t, strings.Replace(nestCTN, "nest: 1\n", "nest: 1\n"+flag+": 1\n", 1), 800, 480)
		if has(img) {
			t.Fatalf("%s: nest game names must not be drawn", flag)
		}
	}
	render(t, strings.Replace(nestCTN, "copyActive: 1\n", "replaceGame: \"Tetris.gb\"\nreplaceCursor: 1\n", 1), 800, 480)
}

const classicLongGamesCTN = `CTN: screen-systems
selected: "snes"
name: "games"
focus: "right"
panelIndex: 0
systems:
  - system: "snes"
    filecount: 2
games:
  - name: "Super Mario World - Special Edition (Europe) (Rev 1).sfc"
  - name: "Short.sfc"
---
`

const classicLongWifiCTN = `CTN: screen-systems
selected: "os:wifi"
name: "games"
focus: "right"
panelIndex: 0
status:
  - label: "Wi-Fi:"
    value: "not connected"
osItems:
  - id: "os:wifi"
    label: "Wi-Fi connect"
networks:
  - ssid: "some long network name"
    saved: 1
  - ssid: "an extremely long network name that overflows"
---
`

// The classic game list clips like the nest view's: no name runs past the
// list's right edge (Width-12).
func TestClassicLongGameNamesClip(t *testing.T) {
	img := render(t, classicLongGamesCTN, 480, 320)
	bg := img.RGBAAt(479, 0)
	for y := 0; y < 300; y++ { // above the footer
		for x := 480 - 12; x < 480; x++ {
			if img.RGBAAt(x, y) != bg {
				t.Fatalf("drawn at (%d,%d): a long game name runs off the edge", x, y)
			}
		}
	}
}

// The Wi-Fi list stays unclipped (its "*" and away markers follow the name).
func TestClassicLongWifiNamesUnchanged(t *testing.T) {
	sum := sha256.Sum256([]byte(pixHash(render(t, classicLongWifiCTN, 480, 320))))
	got := hex.EncodeToString(sum[:])
	const path = "testdata/classic-long-wifi.sha256"
	if *update {
		os.WriteFile(path, []byte(got+"\n"), 0o644)
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("no golden yet (%v)", err)
	}
	if got != strings.TrimSpace(string(want)) {
		t.Fatal("the classic Wi-Fi list with long names changed: it stays unclipped")
	}
}

func TestClipTextCutsOnRunes(t *testing.T) {
	cases := []struct {
		in   string
		n    int
		want string
	}{
		{"Pokémon Red Version", 10, "Pokémon..."},
		{"Pokémon", 7, "Pokémon"}, // 7 runes, 8 bytes: fits
		{"日本語のゲーム名前です", 8, "日本語のゲ..."},
		{"plain ascii name here", 10, "plain a..."},
	}
	for _, k := range cases {
		got := clipText(k.in, k.n)
		if got != k.want {
			t.Errorf("clipText(%q, %d) = %q, want %q", k.in, k.n, got, k.want)
		}
		if !utf8.ValidString(got) {
			t.Errorf("clipText(%q, %d) = %q: invalid UTF-8", k.in, k.n, got)
		}
	}
}

// ── ROOK | NEST tabs (narrow canvases) ─────────────────────────────────────

const tabsCTN = `CTN: screen-systems
selected: "snes"
name: "games"
focus: "tabs"
panelIndex: 0
nest: 1
tabs: 1
side: "rook"
nestIndex: 0
hotspotActive: 1
hotspotSsid: "RooK-1A2B"
status:
  - label: "Hotspot:"
    value: "RooK-1A2B (waiting)"
linked:
  - system: "c64"
    cart: 1
  - system: "snes"
    cart: 1
    nest: 1
games:
  - name: "Super Mario World.sfc"
    both: 1
  - name: "Super Metroid.sfc"
nestGames:
  - name: "F-Zero.sfc"
  - name: "Super Mario World.sfc"
    both: 1
---
`

// countIn counts pixels of colour c inside [x0,x1) x [y0,y1).
func countIn(img *image.RGBA, c color.Color, x0, y0, x1, y1 int) int {
	want := color.RGBAModel.Convert(c).(color.RGBA)
	n := 0
	for x := x0; x < x1; x++ {
		for y := y0; y < y1; y++ {
			if img.RGBAAt(x, y) == want {
				n++
			}
		}
	}
	return n
}

func TestTabsRowMarksTheActiveSide(t *testing.T) {
	r := New()
	// Tab row: above the tower's front face (x 20..170), y 30..70 clear of the floors.
	rook := render(t, tabsCTN, 480, 320)
	if countIn(rook, r.Accent, 20, 30, 95, 70) == 0 {
		t.Fatal("side rook: no accent fill at the ROOK tab")
	}
	if countIn(rook, r.Accent, 95, 30, 170, 70) != 0 {
		t.Fatal("side rook: accent fill at the NEST tab")
	}
	nest := render(t, strings.Replace(tabsCTN, `side: "rook"`, `side: "nest"`, 1), 480, 320)
	if countIn(nest, r.Accent, 95, 30, 170, 70) == 0 || countIn(nest, r.Accent, 20, 30, 95, 70) != 0 {
		t.Fatal("side nest: accent fill must move to the NEST tab")
	}
	// Focus on the tabs adds an outline; with the tower focused there is none.
	if countIn(rook, r.Foreground, 20, 30, 95, 70) <= countIn(render(t, strings.Replace(tabsCTN, `focus: "tabs"`, `focus: "left"`, 1), 480, 320), r.Foreground, 20, 30, 95, 70) {
		t.Fatal("focus tabs: the active tab has no selection outline")
	}
}

func TestTabsSideNestShowsNestSide(t *testing.T) {
	r := New()
	sec := r.Secondary
	nestCTN := strings.Replace(strings.Replace(tabsCTN, `side: "rook"`, `side: "nest"`, 1), `focus: "tabs"`, `focus: "left"`, 1)
	rookCTN := strings.Replace(tabsCTN, `focus: "tabs"`, `focus: "left"`, 1)
	nest, rook := render(t, nestCTN, 480, 320), render(t, rookCTN, 480, 320)

	// Panel lists differ: cart has 2 games, nest has F-Zero + the both-marked one.
	if pixHash(nest) == pixHash(rook) {
		t.Fatal("side nest draws the same as side rook")
	}
	if countIn(nest, sec, 244, 60, 470, 140) == 0 {
		t.Fatal("side nest: no nest game names in the panel")
	}
	// The tower header reads NEST: equal to a rook-side header named "nest".
	named := render(t, strings.Replace(rookCTN, `name: "games"`, `name: "nest"`, 1), 480, 320)
	hdr := func(img *image.RGBA) string {
		var sub []byte
		for y := 85; y < 108; y++ {
			for x := 20; x < 170; x++ {
				p := img.RGBAAt(x, y)
				sub = append(sub, p.R, p.G, p.B)
			}
		}
		return string(sub)
	}
	if hdr(nest) != hdr(named) {
		t.Fatal("side nest: tower header does not read NEST")
	}
	if hdr(rook) == hdr(named) {
		t.Fatal("control: side rook header must stay GAMES")
	}
	// c64 (row 1, y 108..131: floorHeight(320) = 23, towerTop 65 + the 20 px tab row, header 85..108) has no nest copy: both sides draw it normally,
	// with a filled cartridge mark and an outlined nest mark.
	for side, img := range map[string]*image.RGBA{"nest": renderBG(t, nestCTN, 480, 320), "rook": renderBG(t, rookCTN, 480, 320)} {
		if countIn(img, r.Foreground, 34, 108+5, 130, 131) == 0 {
			t.Fatalf("side %s: c64 floor is greyed out", side)
		}
		if got := markAt(img, markCartX, 108, r.Foreground); got != "filled" {
			t.Fatalf("side %s: c64 cartridge mark %s, want filled", side, got)
		}
		if got := markAt(img, markNestX, 108, r.Foreground); got != "outline" {
			t.Fatalf("side %s: c64 nest mark %s, want outline", side, got)
		}
	}
}

func TestTabsNestOfflineShowsMessage(t *testing.T) {
	r := New()
	base := strings.Replace(strings.Replace(tabsCTN, `side: "rook"`, `side: "nest"`, 1), `focus: "tabs"`, `focus: "left"`, 1)
	if countIn(render(t, base, 480, 320), r.Secondary, 244, 40, 470, 300) == 0 {
		t.Fatal("control: nest names should draw")
	}
	for _, flag := range []string{"nestOffline", "nestLoading"} {
		img := render(t, strings.Replace(base, "nest: 1\n", "nest: 1\n"+flag+": 1\n", 1), 480, 320)
		if countIn(img, r.Secondary, 244, 40, 470, 300) != 0 {
			t.Fatalf("%s: list text pixels remain in the panel", flag)
		}
		if countIn(img, color.RGBA{0x88, 0x88, 0x88, 0xff}, 244, 140, 470, 175) == 0 {
			t.Fatalf("%s: no message drawn", flag)
		}
	}
}

func TestTabsReplaceAndCopyFitNarrowPanel(t *testing.T) {
	r := New()
	rep := render(t, strings.Replace(tabsCTN, "nest: 1\n", "nest: 1\nreplaceGame: \"Super Mario World.sfc\"\nreplaceCursor: 1\n", 1), 480, 320)
	if countIn(rep, r.Accent, 244, 150, 470, 200) == 0 {
		t.Fatal("replace dialog buttons missing in the narrow panel")
	}
	msg := render(t, strings.Replace(tabsCTN, "nest: 1\n", "nest: 1\ncopyMsg: \"copy failed\"\ncopyMsgErr: 1\n", 1), 480, 320)
	if countIn(msg, errorRed, 244, 320-60, 470, 320-24) == 0 { // the status line sits at the column bottom
		t.Fatal("copy error line missing")
	}
}

func TestTabsOffGameFloorsOnlyAddTheRow(t *testing.T) {
	const home = `CTN: screen-systems
selected: "home"
name: "games"
focus: "left"
nest: 1
tabs: 1
side: "rook"
---
`
	img := render(t, home, 480, 320)
	if countIn(img, hdrFront, 20, 30, 95, 70) == 0 {
		t.Fatal("home: tab row missing")
	}
}

// TestTabsSamplePNGs writes review images when TABS_PNG_DIR is set.
func TestTabsSamplePNGs(t *testing.T) {
	dir := os.Getenv("TABS_PNG_DIR")
	if dir == "" {
		t.Skip("TABS_PNG_DIR not set")
	}
	write := func(name, ctn string, w, h int) {
		f, err := os.Create(dir + "/" + name)
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		if err := png.Encode(f, renderBG(t, ctn, w, h)); err != nil {
			t.Fatal(err)
		}
	}
	write("tabs-rook.png", tabsCTN, 480, 320)
	write("tabs-nest.png", strings.Replace(strings.Replace(tabsCTN, `side: "rook"`, `side: "nest"`, 1), `focus: "tabs"`, `focus: "right"`, 1), 480, 320)
	write("tabs-replace.png", strings.Replace(strings.Replace(strings.Replace(tabsCTN, `side: "rook"`, `side: "nest"`, 1), `focus: "tabs"`, `focus: "right"`, 1), "nest: 1\n", "nest: 1\nreplaceGame: \"Super Mario World.sfc\"\nreplaceCursor: 0\n", 1), 480, 320)
}

func TestTabsParkedWhenFocusElsewhere(t *testing.T) {
	r := New()
	img := render(t, strings.Replace(tabsCTN, `focus: "tabs"`, `focus: "right"`, 1), 480, 320)
	if countIn(img, r.Accent, 20, 30, 170, 70) != 0 {
		t.Fatal("unfocused tabs must not use the bright accent")
	}
	if countIn(img, hdrFront, 20, 30, 95, 70) == 0 || countIn(img, hdrFront, 95, 30, 170, 70) != 0 {
		t.Fatal("the active tab should be the parked dark yellow, only on ROOK")
	}
	// Focused: outline, 1px dark gap, then the accent fill.
	foc := render(t, tabsCTN, 480, 320)
	var y int
	for y = 30; y < 70 && foc.RGBAAt(40, y) != color.RGBAModel.Convert(r.Foreground).(color.RGBA); y++ {
	}
	if foc.RGBAAt(40, y+2) != color.RGBAModel.Convert(r.Background).(color.RGBA) || foc.RGBAAt(40, y+3) != color.RGBAModel.Convert(r.Accent).(color.RGBA) {
		t.Fatal("focus outline lacks the dark gap before the fill")
	}
}

func TestNarrowChoiceHintFits(t *testing.T) {
	if n := len(choiceHint(true)); n > (480-12-244)/7 {
		t.Fatalf("narrow hint is %d chars, panel holds %d", n, (480-12-244)/7)
	}
	if choiceHint(false) != "<- -> choose  A/Enter confirm  B cancel" {
		t.Fatal("the wide hint text changed")
	}
}

// renderBG is render on the real renderer's dark background. The golden
// tests hash render()'s untouched canvas, so it must stay as it is; review
// PNGs and colour probes against the true backdrop use this one.
func renderBG(t *testing.T, ctn string, w, h int) *image.RGBA {
	t.Helper()
	r := New()
	r.Width, r.Height = w, h
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	draw.Draw(img, img.Bounds(), &image.Uniform{r.Background}, image.Point{}, draw.Src)
	r.drawScreenSystems(img, containerist.ParseCTN(ctn)[0], 40)
	return img
}

func TestReplaceDialogShowsTheGameName(t *testing.T) {
	r := New()
	rep := `replaceGame: "Super Mario World.sfc"` + "\nreplaceCursor: 0\n"
	// panelTop = 40-12 = 28; the name sits at panelTop+52 (baseline), text rows ~y 70..82.
	narrow := renderBG(t, strings.Replace(tabsCTN, "nest: 1\n", "nest: 1\n"+rep, 1), 480, 320)
	wide := renderBG(t, strings.Replace(nestCTN, "copyActive: 1\n", rep, 1), 800, 480)
	if n := countIn(narrow, r.Foreground, 244, 68, 470, 84); n < 40 {
		t.Fatalf("narrow replace dialog: game name row has only %d bright pixels", n)
	}
	if n := countIn(wide, r.Foreground, 218, 68, 495, 84); n < 40 {
		t.Fatalf("wide replace dialog: game name row has only %d bright pixels", n)
	}
}

func TestNestReplaceSamplePNG(t *testing.T) {
	dir := os.Getenv("TABS_PNG_DIR")
	if dir == "" {
		t.Skip("TABS_PNG_DIR not set")
	}
	f, err := os.Create(dir + "/nest-replace.png")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	ctn := strings.Replace(nestCTN, "copyActive: 1\n", "replaceGame: \"Super Mario World.sfc\"\nreplaceCursor: 0\n", 1)
	if err := png.Encode(f, renderBG(t, ctn, 800, 480)); err != nil {
		t.Fatal(err)
	}
}

const nestFloorCTN = `CTN: screen-systems
selected: "os:nest"
name: "games"
focus: "right"
panelIndex: 0
osItems:
  - id: "os:nest"
    label: "Nest connect"
nests:
  - name: "Living room"
    current: 1
    saved: 1
  - name: "Attic"
    saved: 1
    away: 1
  - name: "Garage"
  - name: "Enter address..."
---
`

func TestNestFloorListShowsNestsAndMutesAway(t *testing.T) {
	r := New()
	muted := color.RGBA{0x88, 0x88, 0x88, 0xff}
	img := renderBG(t, nestFloorCTN, 800, 480)
	if n := countIn(img, r.Accent, 244, 40, 700, 80); n < 40 {
		t.Fatalf("NEST title missing: %d accent pixels", n)
	}
	if n := countIn(img, r.Secondary, 244, 60, 700, 240); n < 40 {
		t.Fatalf("nest rows missing: %d secondary pixels", n)
	}
	away := countIn(img, muted, 244, 60, 700, 240)
	plain := countIn(renderBG(t, strings.Replace(nestFloorCTN, "    away: 1\n", "", 1), 800, 480), muted, 244, 60, 700, 240)
	if away-plain < 30 {
		t.Fatalf("the away row is not muted: %d vs %d muted pixels", away, plain)
	}
}

// The cursor sits on row 2 so the accent in rows 0/1 can only be the tag.
func TestNestFloorConnectedTagAndNotFoundText(t *testing.T) {
	r := New()
	muted := color.RGBA{0x88, 0x88, 0x88, 0xff}
	cur := strings.Replace(nestFloorCTN, "panelIndex: 0", "panelIndex: 2", 1)
	with := renderBG(t, cur, 800, 480)
	without := renderBG(t, strings.Replace(cur, "    current: 1\n", "", 1), 800, 480)
	if d := countIn(with, r.Accent, 244, 60, 700, 240) - countIn(without, r.Accent, 244, 60, 700, 240); d < 20 {
		t.Fatalf("the connected tag adds only %d accent pixels", d)
	}
	// "Attic *" is 7 chars wide; the away text starts at px+9*7 = 307.
	noAway := renderBG(t, strings.Replace(cur, "    away: 1\n", "", 1), 800, 480)
	if n := countIn(noAway, muted, 307, 60, 700, 240); n != 0 {
		t.Fatalf("control: %d muted pixels after the name without away", n)
	}
	if n := countIn(with, muted, 307, 60, 700, 240); n < 20 {
		t.Fatalf("the away text is not drawn: %d muted pixels", n)
	}
	// The text is "not found", not Wi-Fi's "not in range": same list as os:wifi differs there.
	wifi := strings.NewReplacer("os:nest", "os:wifi", "nests:", "networks:", `name: "`, `ssid: "`, "    current: 1\n", "").Replace(cur)
	wf := renderBG(t, wifi, 800, 480)
	if countIn(wf, muted, 307, 60, 700, 240) < 20 {
		t.Fatal("control: the Wi-Fi away text is missing")
	}
	same := true
	for x := 307; x < 700 && same; x++ {
		for y := 60; y < 240; y++ {
			if without.RGBAAt(x, y) != wf.RGBAAt(x, y) {
				same = false
				break
			}
		}
	}
	if same {
		t.Fatal("the nest away text is the same as Wi-Fi's 'not in range'")
	}
}

func TestNestFloorLongNameStaysInPanel(t *testing.T) {
	muted := color.RGBA{0x88, 0x88, 0x88, 0xff}
	r := New()
	long := strings.Repeat("abcdefghij", 6)
	ctn := strings.Replace(strings.Replace(nestFloorCTN, "Attic", long, 1), "panelIndex: 0", "panelIndex: 2", 1)
	// panel right edge at 480-12 = 468: nothing may be drawn in the 12px margin.
	img := renderBG(t, ctn, 480, 320)
	for _, c := range []color.Color{muted, r.Accent, r.Secondary, r.Foreground} {
		if n := countIn(img, c, 468, 60, 480, 240); n != 0 {
			t.Fatalf("long name overflows the panel: %d pixels of %v past the edge", n, c)
		}
	}
	long2 := strings.Replace(ctn, "Living room", long, 1)
	if n := countIn(renderBG(t, long2, 480, 320), r.Accent, 468, 60, 480, 240); n != 0 {
		t.Fatalf("long connected name overflows: %d", n)
	}
}

func TestChoiceDialogFillsTheSelectedButton(t *testing.T) {
	r := New()
	accent := color.RGBAModel.Convert(r.Accent).(color.RGBA)
	ctn := `CTN: screen-systems
selected: "os:nest"
name: "games"
focus: "right"
panelIndex: 0
choiceTitle: "NEST"
choiceSubject: "Living room"
choiceTag: "connected"
choiceText: "Disconnect from this nest?"
choiceCursor: 1
choiceButtons:
  - label: "Disconnect"
  - label: "Cancel"
---
`
	// panelTop=28; buttons at y=28+46+30+26=130, 26 high; Disconnect is 98 wide from x=244.
	img := renderBG(t, ctn, 800, 480)
	if got := img.RGBAAt(244+2, 132); got == accent {
		t.Fatal("the first button must not be filled when the cursor is on the second")
	}
	if got := img.RGBAAt(244+98+12+2, 132); got != accent {
		t.Fatalf("the selected button is not accent-filled: %v", got)
	}
	if n := countIn(img, r.Accent, 244, 40, 700, 60); n < 40 {
		t.Fatalf("choice title missing: %d", n)
	}
	// Cursor 0: the fill moves.
	img0 := renderBG(t, strings.Replace(ctn, "choiceCursor: 1", "choiceCursor: 0", 1), 800, 480)
	if img0.RGBAAt(244+2, 132) != accent || img0.RGBAAt(244+98+12+2, 132) == accent {
		t.Fatal("cursor 0 should fill the first button only")
	}
}

const nestKeyboardCTN = `CTN: screen-systems
selected: "os:nest"
name: "games"
focus: "right"
panelIndex: 0
entry: 1
entrySsid: "10.0.0.5"
entryText: "nest.local"
entryRow: 0
entryCol: 0
keys:
  - row: 0
    label: "a"
  - row: 0
    label: "b"
  - row: 1
    label: "c"
---
`

func TestKeyboardLabelsAreConfigurable(t *testing.T) {
	def := renderBG(t, nestKeyboardCTN, 800, 480)
	custom := renderBG(t, strings.Replace(nestKeyboardCTN, "entry: 1\n", "entry: 1\nentryTitle: \"NEST ADDRESS\"\nentryLabel: \"Host:\"\nentryHint: \"A type\"\n", 1), 800, 480)
	if pixHash(def) == pixHash(custom) {
		t.Fatal("entryTitle/entryLabel/entryHint were ignored")
	}
	// title row (panelTop+18 baseline, large font) differs
	same := true
	for x := 244; x < 700 && same; x++ {
		for y := 28; y < 50; y++ {
			if def.RGBAAt(x, y) != custom.RGBAAt(x, y) {
				same = false
				break
			}
		}
	}
	if same {
		t.Fatal("the title row did not change with entryTitle")
	}
}

func TestNestFloorSamplePNGs(t *testing.T) {
	// NEST_PNG names a directory to write sample PNGs into (a manual check).
	dir := os.Getenv("NEST_PNG")
	if dir == "" {
		t.Skip("NEST_PNG not set")
	}
	write := func(name, ctn string) {
		f, err := os.Create(dir + "/" + name)
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		if err := png.Encode(f, renderBG(t, ctn, 800, 480)); err != nil {
			t.Fatal(err)
		}
	}
	write("nest-floor.png", strings.Replace(nestFloorCTN, "---\n", "nestMsg: \"Could not reach Attic\"\nnestMsgErr: 1\n---\n", 1))
	write("nest-choice.png", `CTN: screen-systems
selected: "os:nest"
name: "games"
focus: "right"
choiceTitle: "NEST"
choiceSubject: "Living room"
choiceTag: "saved"
choiceText: "Connect to this nest?"
choiceCursor: 0
choiceButtons:
  - label: "Connect"
  - label: "Forget"
  - label: "Cancel"
---
`)
	write("nest-address.png", strings.Replace(nestKeyboardCTN, "entry: 1\n", "entry: 1\nentryTitle: \"NEST ADDRESS\"\nentryLabel: \"Address:\"\nentryHint: \"A/Enter type  B/Bksp delete  Start connect\"\n", 1))
}

// Two nests with the same name: only the row marked current gets the
// "connected" tag (the tag follows the row, not the name).
func TestNestFloorConnectedTagFollowsRowNotName(t *testing.T) {
	twins := func(current int) string {
		rows := ""
		for i := 0; i < 2; i++ {
			rows += "  - name: \"Twin\"\n"
			if i == current {
				rows += "    current: 1\n"
			}
		}
		return `CTN: screen-systems
selected: "os:nest"
name: "games"
focus: "right"
panelIndex: 2
osItems:
  - id: "os:nest"
    label: "Nest connect"
nests:
` + rows + `  - name: "Enter address..."
---
`
	}
	none := renderBG(t, twins(-1), 800, 480)
	// band is the y range where img differs from none in the list area.
	band := func(img *image.RGBA) (y0, y1, n int) {
		y0, y1 = 1<<30, -1
		for x := 244; x < 700; x++ {
			for y := 40; y < 300; y++ {
				if img.RGBAAt(x, y) != none.RGBAAt(x, y) {
					n++
					y0, y1 = min(y0, y), max(y1, y)
				}
			}
		}
		return y0, y1, n
	}
	a0, a1, an := band(renderBG(t, twins(0), 800, 480))
	b0, b1, bn := band(renderBG(t, twins(1), 800, 480))
	if an < 20 || bn < 20 {
		t.Fatalf("the connected tag adds only %d / %d pixels", an, bn)
	}
	const rowH = 22
	if a1-a0 >= rowH || b1-b0 >= rowH {
		t.Fatalf("the tag spans more than one row: first y %d..%d, second y %d..%d", a0, a1, b0, b1)
	}
	if b0 <= a1 {
		t.Fatalf("current: 1 on the second row tags y %d..%d, not below the first row's %d..%d", b0, b1, a0, a1)
	}
}

// A nest row's optional currentText replaces the default "connected" tag
// (carter's stash says "active").
func TestNestFloorCurrentTextReplacesTheTag(t *testing.T) {
	doc := func(extra string) string {
		return `CTN: screen-systems
selected: "os:nest"
name: "games"
focus: "right"
panelIndex: 2
osItems:
  - id: "os:nest"
    label: "Nest connect"
nests:
  - name: "Stash"
    current: 1
` + extra + `  - name: "Enter address..."
---
`
	}
	none := renderBG(t, strings.Replace(doc(""), "    current: 1\n", "", 1), 800, 480)
	width := func(img *image.RGBA) (x0, x1 int) {
		x0, x1 = 1<<30, -1
		for x := 244; x < 700; x++ {
			for y := 40; y < 300; y++ {
				if img.RGBAAt(x, y) != none.RGBAAt(x, y) {
					x0, x1 = min(x0, x), max(x1, x)
				}
			}
		}
		return
	}
	d0, d1 := width(renderBG(t, doc(""), 800, 480))
	a0, a1 := width(renderBG(t, doc("    currentText: \"active\"\n"), 800, 480))
	if d1 < 0 || a1 < 0 || a0 != d0 {
		t.Fatalf("tag extents: default %d..%d, active %d..%d", d0, d1, a0, a1)
	}
	if want := d1 - 3*7; a1 != want { // "active" is 3 glyphs shorter than "connected"
		t.Fatalf("active tag ends at x=%d, want %d (default ends %d)", a1, want, d1)
	}
}

func TestNestColumnsNameTheirSourceAndKeepStatusAtTheBottom(t *testing.T) {
	r := New()
	// Columns at 800 wide: cartridge [218, 495), nest [511, 788).
	cart := render(t, strings.Replace(nestCTN, `focus: "nest"`, `focus: "right"`, 1), 800, 480)
	if countIn(cart, r.Accent, 218, 0, 495, 25) == 0 {
		t.Fatal("focused cartridge column: CARTRIDGE not bright on the top line")
	}
	if countIn(cart, r.Accent, 511, 0, 788, 25) != 0 {
		t.Fatal("unfocused nest column: NEST should be muted")
	}
	nst := render(t, nestCTN, 800, 480)
	if countIn(nst, r.Accent, 511, 0, 788, 25) == 0 || countIn(nst, r.Accent, 218, 0, 495, 25) != 0 {
		t.Fatal("focus on nest: only NEST should be bright")
	}
	// Copy progress (copyFrom cart) goes to the bottom of the nest column,
	// never the list's first row.
	if countIn(nst, r.Accent, 511, 480-60, 788, 480-24) == 0 {
		t.Fatal("copy status missing at the bottom of the nest column")
	}
	done := render(t, strings.Replace(strings.Replace(nestCTN, "copyActive: 1\n", "copyMsg: \"copied X to nest\"\n", 1), `focus: "nest"`, `focus: "right"`, 1), 800, 480)
	if countIn(done, r.Accent, 511, 480-60, 788, 480-24) == 0 {
		t.Fatal("copy outcome missing at the bottom of the nest column")
	}
	if countIn(done, r.Accent, 511, 30, 788, 90) != 0 { // the whole head of the (unfocused) nest column
		t.Fatal("first list row of the nest column must hold a game, not the status")
	}
}

// The "on both sides" mark leads its row (K, 2026-12-02): at the right edge
// the cartridge list's mark read as part of the NEST list beside it. Lists
// with marks indent every name so the names stay aligned.
func TestBothMarkLeadsTheRow(t *testing.T) {
	sec := color.RGBAModel.Convert(New().Secondary).(color.RGBA)
	img := render(t, strings.Replace(nestCTN, `focus: "nest"`, `focus: "left"`, 1), 800, 480)
	for _, col := range []struct {
		name   string
		px, pr int
	}{{"cartridge", 218, 495}, {"nest", 511, 788}} {
		if n := countIn(img, sec, col.pr-10, 40, col.pr, 420); n != 0 {
			t.Errorf("%s: %d mark pixels at the right edge", col.name, n)
		}
		if n := countIn(img, sec, col.px, 40, col.px+6, 420); n == 0 {
			t.Errorf("%s: no mark at the row's start", col.name)
		}
		// names start after the mark's gutter: nothing between mark and name
		if n := countIn(img, sec, col.px+6, 40, col.px+12, 420); n != 0 {
			t.Errorf("%s: %d pixels in the gutter after the mark", col.name, n)
		}
	}
}

// The producer names the depot: a block with depotName "STASH" draws the
// nest view and the tab row differently from one without (which says NEST,
// as older producers do).
func TestDepotNameIsDrawn(t *testing.T) {
	stash := func(ctn string) string {
		return strings.Replace(ctn, "CTN: screen-systems\n", "CTN: screen-systems\ndepotName: \"STASH\"\n", 1)
	}
	cases := []struct {
		name string
		ctn  string
		w, h int
	}{
		{"wide nest view", nestCTN, 800, 480},
		{"narrow tab row", tabsCTN, 480, 320},
		{"narrow nest side", strings.Replace(tabsCTN, `side: "rook"`, `side: "nest"`, 1), 480, 320},
	}
	for _, c := range cases {
		if pixHash(renderBG(t, c.ctn, c.w, c.h)) == pixHash(renderBG(t, stash(c.ctn), c.w, c.h)) {
			t.Errorf("%s: depotName STASH draws the same as no depotName", c.name)
		}
	}
	// an explicit NEST is the default
	if pixHash(renderBG(t, nestCTN, 800, 480)) != pixHash(renderBG(t, strings.Replace(nestCTN, "CTN: screen-systems\n", "CTN: screen-systems\ndepotName: \"NEST\"\n", 1), 800, 480)) {
		t.Error("depotName NEST differs from no depotName")
	}
}

// The offline / loading message names the depot: "stash offline" is not
// "nest offline". Only the message band is compared, so the column title
// (already the depot's name) does not count.
func TestOfflineMessageNamesTheDepot(t *testing.T) {
	stash := func(ctn string) string {
		return strings.Replace(ctn, "CTN: screen-systems\n", "CTN: screen-systems\ndepotName: \"STASH\"\n", 1)
	}
	gray := color.RGBA{0x88, 0x88, 0x88, 0xff}
	narrow := strings.Replace(strings.Replace(tabsCTN, `side: "rook"`, `side: "nest"`, 1), `focus: "tabs"`, `focus: "left"`, 1)
	cases := []struct {
		name           string
		ctn            string
		w, h           int
		x0, y0, x1, y1 int
	}{
		{"wide", nestCTN, 800, 480, 511, 200, 788, 280},
		{"narrow", narrow, 480, 320, 244, 140, 470, 175},
	}
	for _, c := range cases {
		for _, flag := range []string{"nestOffline", "nestLoading"} {
			ctn := strings.Replace(c.ctn, "nest: 1\n", "nest: 1\n"+flag+": 1\n", 1)
			nestN := countIn(render(t, ctn, c.w, c.h), gray, c.x0, c.y0, c.x1, c.y1)
			stashN := countIn(render(t, stash(ctn), c.w, c.h), gray, c.x0, c.y0, c.x1, c.y1)
			if nestN == 0 || nestN == stashN {
				t.Errorf("%s %s: message pixels nest=%d stash=%d: the message does not name the depot", c.name, flag, nestN, stashN)
			}
		}
	}
}

// TestClipMiddleKeepsTheEnd: like the macOS Finder, a long game name keeps
// about two thirds of its room for the start and the rest for the end, so a
// dozen "Destruction Derby Raw (Europe) (Disc N)" rows stay apart.
func TestClipMiddleKeepsTheEnd(t *testing.T) {
	cases := []struct {
		in   string
		n    int
		want string
	}{
		{"Destruction Derby Raw (Europe) (Disc 2).chd", 30, "Destruction Derby ...sc 2).chd"},
		{"Pokémon Red Version", 10, "Pokém...on"},
		{"Pokémon", 7, "Pokémon"},
		{"日本語のゲーム名前です", 8, "日本語の...す"},
		{"abc", 3, "abc"},
	}
	for _, k := range cases {
		got := clipMiddle(k.in, k.n)
		if got != k.want {
			t.Errorf("clipMiddle(%q, %d) = %q, want %q", k.in, k.n, got, k.want)
		}
		if n := len([]rune(got)); n > k.n {
			t.Errorf("clipMiddle(%q, %d) = %q: %d runes", k.in, k.n, got, n)
		}
	}
}
