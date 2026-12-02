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

func TestNestLayoutDrawsTheRightTower(t *testing.T) {
	// Focus on the nest tower: its selected floor is drawn in the accent colour.
	img := render(t, strings.Replace(nestCTN, `focus: "nest"`, `focus: "nestTower"`, 1), 800, 480)
	accent := color.RGBAModel.Convert(New().Accent).(color.RGBA)
	found := false
	for x := 800 - 12 - 110; x < 800-12; x++ {
		for y := 60; y < 440; y++ {
			if img.RGBAAt(x, y) == accent {
				found = true
			}
		}
	}
	if !found {
		t.Fatal("no selected floor drawn in the right-hand nest tower")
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
	rows := buildTowerRows("snes", "GAMES", floors, nil)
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
    nest: 1
  - system: "snes"
    cart: 1
    nest: 1
nestGames:
  - name: "Boulder Dash.d64"
---
`

func TestNestSelectedMissingFloorIsMutedWithOutline(t *testing.T) {
	r := New()
	accent := color.RGBAModel.Convert(r.Accent).(color.RGBA)
	img := render(t, missingCTN, 800, 480)
	// Cart tower: tx=12, tw=110, floorH=30; towerTop=(480-(7*30+12))/2+12=141;
	// the c64 floor is row 1: y 171..201.
	y0 := 141 + 30
	if got := img.RGBAAt(12+100, y0+25); got == accent {
		t.Fatal("a selected floor the cart lacks must not be filled bright")
	}
	if got := img.RGBAAt(12+1, y0+15); got != accent {
		t.Fatalf("selected missing floor has no accent outline: %v", got)
	}
	if got := img.RGBAAt(12+60, y0+2); got != accent {
		t.Fatalf("selected missing floor has no accent top outline: %v", got)
	}
	// Control: the nest tower has c64, so its floor is the bright active one.
	nestTx := 800 - 12 - 110
	img = render(t, strings.Replace(missingCTN, `focus: "left"`, `focus: "nestTower"`, 1), 800, 480)
	if got := img.RGBAAt(nestTx+100, y0+25); got != accent {
		t.Fatal("present selected floor should still be bright")
	}
}

func TestNestOfflineReplacesTheNestList(t *testing.T) {
	r := New()
	sec := color.RGBAModel.Convert(r.Secondary).(color.RGBA)
	has := func(img *image.RGBA) bool {
		for x := 408; x < 640; x++ {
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
osItems:
  - id: "os:wifi"
    label: "Wi-Fi connect"
networks:
  - ssid: "some long network name"
    saved: 1
  - ssid: "an extremely long network name that overflows"
---
`

func TestClassicLongNamesUnchanged(t *testing.T) {
	a := pixHash(render(t, classicLongGamesCTN, 480, 320))
	b := pixHash(render(t, classicLongWifiCTN, 480, 320))
	sum := sha256.Sum256([]byte(a + b))
	got := hex.EncodeToString(sum[:])
	const path = "testdata/classic-long.sha256"
	if *update {
		os.WriteFile(path, []byte(got+"\n"), 0o644)
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("no golden yet (%v)", err)
	}
	if got != strings.TrimSpace(string(want)) {
		t.Fatal("classic lists with long names changed: clipping must stay nest-only")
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
		for y := 83; y < 113; y++ {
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
	// c64 (row 1, y 113..143) has no nest copy: muted label on nest, normal on rook.
	if countIn(nest, r.Foreground, 20, 113, 170, 143) != 0 || countIn(nest, color.RGBA{0x88, 0x88, 0x88, 0xff}, 20, 113, 170, 143) == 0 {
		t.Fatal("side nest: floor without a nest copy is not muted")
	}
	if countIn(rook, r.Foreground, 20, 113, 170, 143) == 0 {
		t.Fatal("control: side rook c64 floor should be drawn normally")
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
	if n := countIn(wide, r.Foreground, 160, 68, 400, 84); n < 40 {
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

func TestNestColumnsNameTheirSourceAndKeepStatusAtTheBottom(t *testing.T) {
	r := New()
	// Columns at 800 wide: cartridge [160, 392), nest [408, 640).
	cart := render(t, strings.Replace(nestCTN, `focus: "nest"`, `focus: "right"`, 1), 800, 480)
	if countIn(cart, r.Accent, 160, 0, 392, 25) == 0 {
		t.Fatal("focused cartridge column: CARTRIDGE not bright on the top line")
	}
	if countIn(cart, r.Accent, 408, 0, 640, 25) != 0 {
		t.Fatal("unfocused nest column: NEST should be muted")
	}
	nst := render(t, nestCTN, 800, 480)
	if countIn(nst, r.Accent, 408, 0, 640, 25) == 0 || countIn(nst, r.Accent, 160, 0, 392, 25) != 0 {
		t.Fatal("focus on nest: only NEST should be bright")
	}
	// Copy progress (copyFrom cart) goes to the bottom of the nest column,
	// never the list's first row.
	if countIn(nst, r.Accent, 408, 480-60, 640, 480-24) == 0 {
		t.Fatal("copy status missing at the bottom of the nest column")
	}
	done := render(t, strings.Replace(strings.Replace(nestCTN, "copyActive: 1\n", "copyMsg: \"copied X to nest\"\n", 1), `focus: "nest"`, `focus: "right"`, 1), 800, 480)
	if countIn(done, r.Accent, 408, 480-60, 640, 480-24) == 0 {
		t.Fatal("copy outcome missing at the bottom of the nest column")
	}
	if countIn(done, r.Accent, 408, 30, 640, 90) != 0 { // the whole head of the (unfocused) nest column
		t.Fatal("first list row of the nest column must hold a game, not the status")
	}
}
