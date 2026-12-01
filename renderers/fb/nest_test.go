package fb

import (
	"crypto/sha256"
	"encoding/hex"
	"flag"
	"image"
	"image/color"
	"os"
	"strings"
	"testing"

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
