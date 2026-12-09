package fb

import (
	"crypto/sha256"
	"encoding/hex"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"containerist"
)

// The SYSTEM > Extras list, its RESTART dialog, and the boot-mode lines on
// the SYSTEM landing (carter/core). Producer: screen-systems.go.
const extrasHead = `CTN: screen-systems
selected: "os:extras"
name: "games"
focus: "right"
panelIndex: 1
split: 1
status:
  - label: "Wi-Fi:"
    value: "not connected"
` + realOSItems + `extras:
  - name: "Exit to shell"
  - name: "Restart in cartridge mode"
`

const extrasRestartDialog = `choiceTitle: "RESTART"
choiceSubject: "Restart in cartridge mode?"
choiceText: "Afterwards: RAM mode again."
choiceCursor: 0
choiceButtons:
  - label: "Restart"
  - label: "Cancel"
`

const modeHead = `CTN: screen-systems
selected: "os"
name: "games"
focus: "left"
panelIndex: 0
split: 1
status:
  - label: "Wi-Fi:"
    value: "not connected"
` + realOSItems + `osName: "RetroPie"
osSummary: "15 systems, 27 games"
`

var extrasCases = []struct{ name, ctn string }{
	{"extras-list", extrasHead + "---\n"},
	{"extras-restart-dialog", extrasHead + extrasRestartDialog + "---\n"},
	{"extras-restarting", extrasHead + "restarting: 1\n---\n"},
	{"extras-restart-failed", extrasHead + "restartMsg: \"restart failed: no tryboot\"\n---\n"},
	{"mode-ram-dirty", modeHead + "mode: \"RAM mode\"\nsettingsDirty: 1\n---\n"},
	{"mode-cartridge-fallback", modeHead + "mode: \"Cartridge mode\"\nmodeFallback: \"too little RAM (812000 kB, need 2148576 kB)\"\n---\n"},
}

// renderDevice is renderBG in the live screen's palette (cmd/carter-server),
// for the review PNGs.
func renderDevice(t *testing.T, ctn string, w, h int) *image.RGBA {
	t.Helper()
	r := New()
	r.Width, r.Height = w, h
	r.Background = color.RGBA{0x0c, 0x0c, 0x0e, 0xff}
	r.Foreground = color.RGBA{0xf3, 0xf0, 0xe7, 0xff}
	r.Accent = color.RGBA{0xff, 0xe0, 0x00, 0xff}
	r.OnAccent = color.RGBA{0x18, 0x15, 0x00, 0xff}
	r.Secondary = color.RGBA{0xc7, 0x7d, 0xff, 0xff}
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	draw.Draw(img, img.Bounds(), &image.Uniform{r.Background}, image.Point{}, draw.Src)
	r.drawScreenSystems(img, containerist.ParseCTN(ctn)[0], 40)
	return img
}

// The six cases (list, dialog, restarting, failed, two mode lines) are
// pinned by one golden. EXTRAS_PNG_DIR=<dir> also writes each as a
// PNG on the real background, for review (nothing else reads it).
func TestExtrasAndModeScreens(t *testing.T) {
	h := sha256.New()
	for _, c := range extrasCases {
		h.Write([]byte(pixHash(render(t, c.ctn, 800, 480))))
		if dir := os.Getenv("EXTRAS_PNG_DIR"); dir != "" {
			for _, sz := range [][2]int{{800, 480}, {480, 320}} {
				f, err := os.Create(filepath.Join(dir, c.name+"-"+itoa(sz[0])+".png"))
				if err != nil {
					t.Fatal(err)
				}
				if err := png.Encode(f, renderDevice(t, c.ctn, sz[0], sz[1])); err != nil {
					t.Fatal(err)
				}
				f.Close()
			}
		}
	}
	got := hex.EncodeToString(h.Sum(nil))
	const path = "testdata/extras.sha256"
	if *update {
		os.MkdirAll("testdata", 0o755)
		os.WriteFile(path, []byte(got+"\n"), 0o644)
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("no golden yet: run go test -run Extras -update (%v)", err)
	}
	if got != strings.TrimSpace(string(want)) {
		t.Fatal("the Extras or mode screens changed")
	}
}

func itoa(n int) string { return strconv.Itoa(n) }

// The RESTART dialog is the generic choice panel, and "restarting" and a
// failure each change the panel.
func TestExtrasPanelStates(t *testing.T) {
	list := pixHash(renderBG(t, extrasCases[0].ctn, 800, 480))
	for _, c := range extrasCases[1:4] {
		if pixHash(renderBG(t, c.ctn, 800, 480)) == list {
			t.Errorf("%s draws the same as the plain list", c.name)
		}
	}
	r := New()
	if n := countIn(renderBG(t, extrasCases[1].ctn, 800, 480), r.Accent, 244, 40, 700, 60); n < 40 {
		t.Errorf("RESTART dialog title missing: %d", n)
	}
}

// "restarting: ram" says RAM mode: not the list, not the cartridge line.
func TestExtrasRestartingRAM(t *testing.T) {
	ram := pixHash(renderBG(t, extrasHead+"restarting: ram\n---\n", 800, 480))
	if ram == pixHash(renderBG(t, extrasCases[0].ctn, 800, 480)) || ram == pixHash(renderBG(t, extrasCases[2].ctn, 800, 480)) {
		t.Error("restarting: ram draws like the list or like the cartridge restart")
	}
}

// The mode lines show on the SYSTEM landing only when the producer sends them.
func TestModeLines(t *testing.T) {
	plain := pixHash(renderBG(t, modeHead+"---\n", 800, 480))
	for _, c := range extrasCases[4:] {
		if pixHash(renderBG(t, c.ctn, 800, 480)) == plain {
			t.Errorf("%s draws the same as a landing without mode", c.name)
		}
	}
}

// K's rule: the tower is always towerHeight (9) floors, GAMES or SYSTEM
// open. SYSTEM holds today's 7 items: GAMES tab + SYSTEM header + 7.
func TestSystemTowerIsNineFloors(t *testing.T) {
	var items []towerFloor
	for _, id := range []string{"connect", "wifi", "nest", "clone", "extras", "poweroff", "eject"} {
		items = append(items, towerFloor{ID: "os:" + id, Label: id})
	}
	sys := buildTowerRows("os", "GAMES", minSystems, items, true)
	games := buildTowerRows("nes", "GAMES", fullSystems, items, true)
	if len(sys) != towerHeight || len(games) != towerHeight || towerHeight != 9 {
		t.Fatalf("SYSTEM %d rows, GAMES %d rows, want %d", len(sys), len(games), towerHeight)
	}
	for _, rw := range sys {
		if rw.kind == kEmpty {
			t.Fatalf("7 items should fill the SYSTEM tower with no empty floor: %+v", sys)
		}
	}
}

// Nine floors must clear the footer on a short screen.
func TestFloorHeightFitsShortScreens(t *testing.T) {
	if got := floorHeight(480); got != 30 {
		t.Errorf("480 px high: floor %d, want 30", got)
	}
	if got := floorHeight(320); got >= 30 || got*towerHeight+towerGap+17 > 320-40 {
		t.Errorf("320 px high: floor %d does not clear the footer", got)
	}
}
