package fb

import (
	"image/color"
	"strings"
	"testing"
)

const powerCTN = `CTN: screen-systems
selected: "os:poweroff"
name: "games"
focus: "left"
panelIndex: 0
status:
  - label: "Wi-Fi:"
    value: "not connected"
---
`

// The "Power off" floor shows its own panel: an accent title, no dialog.
func TestPowerOffPanel(t *testing.T) {
	r := New()
	accent := color.RGBAModel.Convert(r.Accent).(color.RGBA)
	img := renderBG(t, powerCTN, 800, 480)
	if n := countIn(img, r.Accent, 244, 40, 700, 60); n < 40 {
		t.Fatalf("power-off title missing: %d", n)
	}
	if img.RGBAAt(244+2, 132) == accent {
		t.Fatal("no dialog button without choiceButtons")
	}
}

// The confirm dialog on the power floor is the generic choice panel.
func TestPowerOffDialogUsesTheChoicePanel(t *testing.T) {
	r := New()
	accent := color.RGBAModel.Convert(r.Accent).(color.RGBA)
	ctn := strings.Replace(powerCTN, "---\n", `choiceTitle: "POWER OFF"
choiceSubject: "Shut down the RooK now?"
choiceText: "The screen goes dark when done."
choiceCursor: 1
choiceButtons:
  - label: "Power off"
  - label: "Cancel"
---
`, 1)
	// Buttons at y=130 (see TestChoiceDialogFillsTheSelectedButton);
	// "Power off" is 9*7+28 = 91 wide from x=244.
	img := renderBG(t, ctn, 800, 480)
	if img.RGBAAt(244+2, 132) == accent {
		t.Fatal("Power off must not be filled when the cursor is on Cancel")
	}
	if got := img.RGBAAt(244+91+12+2, 132); got != accent {
		t.Fatalf("Cancel is not accent-filled: %v", got)
	}
}

// poweringOff replaces the panel; powerMsg (a failed shutdown) shows in red.
func TestPoweringOffAndFailurePanels(t *testing.T) {
	plain := pixHash(renderBG(t, powerCTN, 800, 480))
	going := renderBG(t, strings.Replace(powerCTN, "---\n", "poweringOff: 1\n---\n", 1), 800, 480)
	if pixHash(going) == plain {
		t.Fatal("poweringOff draws the same panel as the plain floor")
	}
	if n := countIn(going, New().Accent, 244, 40, 700, 60); n < 40 {
		t.Fatalf("powering-off title missing: %d", n)
	}
	failed := renderBG(t, strings.Replace(powerCTN, "---\n", `powerMsg: "Power off failed: denied"`+"\n---\n", 1), 800, 480)
	if n := countIn(failed, errorRed, 244, 0, 790, 480); n < 20 {
		t.Fatalf("failure message not drawn in red: %d", n)
	}
}
