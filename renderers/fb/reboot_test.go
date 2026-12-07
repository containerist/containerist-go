package fb

import (
	"crypto/sha256"
	"encoding/hex"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const rebootCTN = `CTN: screen-systems
selected: "os:reboot"
name: "games"
focus: "left"
panelIndex: 0
---
`

// The "Reboot" floor shows its own panel: an accent title, no dialog.
func TestRebootPanel(t *testing.T) {
	r := New()
	accent := color.RGBAModel.Convert(r.Accent).(color.RGBA)
	img := renderBG(t, rebootCTN, 800, 480)
	if n := countIn(img, r.Accent, 244, 40, 700, 60); n < 40 {
		t.Fatalf("reboot title missing: %d", n)
	}
	if img.RGBAAt(244+2, 132) == accent {
		t.Fatal("no dialog button without choiceButtons")
	}
	if pixHash(img) == pixHash(renderBG(t, powerCTN, 800, 480)) {
		t.Fatal("the reboot floor draws the power-off panel")
	}
}

// The confirm dialog on the reboot floor is the generic choice panel.
func TestRebootDialogUsesTheChoicePanel(t *testing.T) {
	r := New()
	accent := color.RGBAModel.Convert(r.Accent).(color.RGBA)
	ctn := strings.Replace(rebootCTN, "---\n", rebootDialog+"---\n", 1)
	// Buttons at y=130 (see TestChoiceDialogFillsTheSelectedButton);
	// "Reboot" is 6*7+28 = 70 wide from x=244.
	img := renderBG(t, ctn, 800, 480)
	if img.RGBAAt(244+2, 132) == accent {
		t.Fatal("Reboot must not be filled when the cursor is on Cancel")
	}
	if got := img.RGBAAt(244+70+12+2, 132); got != accent {
		t.Fatalf("Cancel is not accent-filled: %v", got)
	}
}

// rebooting replaces the panel; rebootMsg (a failed reboot) shows in red.
func TestRebootingAndFailurePanels(t *testing.T) {
	plain := pixHash(renderBG(t, rebootCTN, 800, 480))
	going := renderBG(t, strings.Replace(rebootCTN, "---\n", "rebooting: 1\n---\n", 1), 800, 480)
	if pixHash(going) == plain {
		t.Fatal("rebooting draws the same panel as the plain floor")
	}
	if n := countIn(going, New().Accent, 244, 40, 700, 60); n < 40 {
		t.Fatalf("rebooting title missing: %d", n)
	}
	failed := renderBG(t, strings.Replace(rebootCTN, "---\n", `rebootMsg: "reboot failed: denied"`+"\n---\n", 1), 800, 480)
	if n := countIn(failed, errorRed, 244, 0, 790, 480); n < 20 {
		t.Fatalf("failure message not drawn in red: %d", n)
	}
}

// The SYSTEM floors with Reboot (carter/core: a backend that can reboot),
// right before Power off.
const rebootOSItems = `osItems:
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
  - id: "os:reboot"
    label: "Reboot"
  - id: "os:poweroff"
    label: "Power off"
`

const rebootHead = `CTN: screen-systems
selected: "os:reboot"
name: "games"
focus: "left"
panelIndex: 0
split: 1
` + rebootOSItems

const rebootDialog = `choiceTitle: "REBOOT"
choiceSubject: "Reboot the RooK now?"
choiceText: "It comes back in a minute."
choiceCursor: 1
choiceButtons:
  - label: "Reboot"
  - label: "Cancel"
`

var rebootCases = []struct{ name, ctn string }{
	{"reboot-panel", rebootHead + "---\n"},
	{"reboot-dialog", rebootHead + rebootDialog + "---\n"},
	{"rebooting", rebootHead + "rebooting: 1\n---\n"},
	{"reboot-failed", rebootHead + "rebootMsg: \"reboot failed: denied\"\n---\n"},
}

// The four reboot cases (panel, dialog, rebooting, failed) are pinned by
// one golden. REBOOT_PNG_DIR=<dir> also writes each as a PNG on the real
// background at 800x480 and 480x320, for review (nothing else reads it).
func TestRebootScreens(t *testing.T) {
	h := sha256.New()
	for _, c := range rebootCases {
		h.Write([]byte(pixHash(render(t, c.ctn, 800, 480))))
		if dir := os.Getenv("REBOOT_PNG_DIR"); dir != "" {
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
	const path = "testdata/reboot.sha256"
	if *update {
		os.MkdirAll("testdata", 0o755)
		os.WriteFile(path, []byte(got+"\n"), 0o644)
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("no golden yet: run go test -run RebootScreens -update (%v)", err)
	}
	if got != strings.TrimSpace(string(want)) {
		t.Fatal("the reboot screens changed")
	}
}
