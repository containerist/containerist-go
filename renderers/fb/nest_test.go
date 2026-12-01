package fb

import (
	"crypto/sha256"
	"encoding/hex"
	"flag"
	"image"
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
