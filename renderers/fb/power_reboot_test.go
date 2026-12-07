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

// The Power off floor on a backend that can reboot (carter/core): the panel
// says so, the dialog has a Reboot button, and "rebooting" has its panel.
const powerRebootHead = `CTN: screen-systems
selected: "os:poweroff"
name: "games"
focus: "left"
panelIndex: 0
split: 1
status:
  - label: "Wi-Fi:"
    value: "not connected"
` + realOSItems + "canReboot: 1\n"

const powerRebootDialog = `choiceTitle: "POWER OFF"
choiceSubject: "Power off or reboot the RooK?"
choiceText: "The screen goes dark when done."
choiceCursor: 1
choiceButtons:
  - label: "Off"
  - label: "Reboot"
  - label: "Cancel"
`

var powerRebootCases = []struct{ name, ctn string }{
	{"power-reboot-panel", powerRebootHead + "---\n"},
	{"power-reboot-dialog", powerRebootHead + powerRebootDialog + "---\n"},
	{"rebooting", powerRebootHead + "rebooting: 1\n---\n"},
}

// The plain Power off panel (no canReboot) is pinned on its own: it must
// stay what it was before Reboot joined the dialog.
func TestPowerPanelWithoutReboot(t *testing.T) {
	plain := strings.Replace(powerRebootHead, "canReboot: 1\n", "", 1)
	h := sha256.New()
	for _, ctn := range []string{powerCTN, plain + "---\n", plain + `powerMsg: "Power off failed: denied"` + "\n---\n"} {
		h.Write([]byte(pixHash(render(t, ctn, 800, 480))))
	}
	checkGolden(t, "testdata/power.sha256", hex.EncodeToString(h.Sum(nil)), "the plain Power off panel changed")
}

// The three reboot cases (panel, dialog, rebooting) are pinned by one
// golden. POWER_PNG_DIR=<dir> also writes each as a PNG on the real
// background at 800x480 and 480x320, for review (nothing else reads it).
func TestPowerRebootScreens(t *testing.T) {
	h := sha256.New()
	for _, c := range powerRebootCases {
		h.Write([]byte(pixHash(render(t, c.ctn, 800, 480))))
		if dir := os.Getenv("POWER_PNG_DIR"); dir != "" {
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
	checkGolden(t, "testdata/power-reboot.sha256", hex.EncodeToString(h.Sum(nil)), "the Power off screens with Reboot changed")
}

// checkGolden compares got with the hash in path (-update rewrites it).
func checkGolden(t *testing.T, path, got, msg string) {
	t.Helper()
	if *update {
		os.MkdirAll("testdata", 0o755)
		os.WriteFile(path, []byte(got+"\n"), 0o644)
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("no golden yet: run go test -run %s -update (%v)", t.Name(), err)
	}
	if got != strings.TrimSpace(string(want)) {
		t.Fatal(msg)
	}
}

// canReboot changes the idle panel's line; rebooting replaces the panel.
func TestPowerRebootPanelStates(t *testing.T) {
	plain := pixHash(renderBG(t, strings.Replace(powerRebootHead, "canReboot: 1\n", "", 1)+"---\n", 800, 480))
	for _, c := range []struct{ name, ctn string }{powerRebootCases[0], powerRebootCases[2]} {
		if pixHash(renderBG(t, c.ctn, 800, 480)) == plain {
			t.Errorf("%s draws the same as the plain power panel", c.name)
		}
	}
	going := renderBG(t, powerRebootCases[2].ctn, 800, 480)
	if n := countIn(going, New().Accent, 244, 40, 700, 60); n < 40 {
		t.Fatalf("rebooting title missing: %d", n)
	}
	if pixHash(going) == pixHash(renderBG(t, powerRebootHead+"poweringOff: 1\n---\n", 800, 480)) {
		t.Fatal("rebooting draws the powering-off panel")
	}
}

// The three-button dialog (Off, Reboot, Cancel) is the generic choice panel:
// the cursor on Reboot fills Reboot, not Off or Cancel.
func TestPowerRebootDialogFillsReboot(t *testing.T) {
	accent := color.RGBAModel.Convert(New().Accent).(color.RGBA)
	img := renderBG(t, powerRebootCases[1].ctn, 800, 480)
	// Buttons at y=130 from x=244 (see TestPowerOffDialogUsesTheChoicePanel):
	// "Off" 3*7+28 = 49 wide, then 12 gap, "Reboot" 6*7+28 = 70, 12, Cancel 70.
	reboot := 244 + 49 + 12
	if img.RGBAAt(244+2, 132) == accent {
		t.Fatal("Off filled with the cursor on Reboot")
	}
	if got := img.RGBAAt(reboot+2, 132); got != accent {
		t.Fatalf("Reboot is not accent-filled: %v", got)
	}
	if img.RGBAAt(reboot+70+12+2, 132) == accent {
		t.Fatal("Cancel filled with the cursor on Reboot")
	}
}
