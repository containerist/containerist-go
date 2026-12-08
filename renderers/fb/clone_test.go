package fb

import (
	"bytes"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"containerist"
)

// The os:clone floor's states, as carter's writeClone emits them (maps are
// 154 chars of rook's cells). The maps follow K's mockup v3: data with
// gaps, the source read up to a cell, the target's old content.
const cloneN = cloneMapCols * cloneMapRows

func cloneEmptyCell(k int) bool { return k%23 > 16 || k > cloneN*8/10 }

// srcMap: read up to pos (the current cell '*'), data / empty after.
func srcMap(pos int) string {
	var b strings.Builder
	for k := 0; k < cloneN; k++ {
		switch {
		case k == pos:
			b.WriteByte('*')
		case cloneEmptyCell(k):
			b.WriteByte('.')
		case k < pos:
			b.WriteByte('r')
		default:
			b.WriteByte('d')
		}
	}
	return b.String()
}

// ramMap: the first n cells read, then the current one, then unknown.
func ramMap(n int) string {
	if n >= cloneN {
		return strings.Repeat("r", cloneN)
	}
	return strings.Repeat("r", n) + "*" + strings.Repeat(" ", cloneN-n-1)
}

// tgtMap: written up to pos, the target's old content after.
func tgtMap(pos int) string {
	var b strings.Builder
	for k := 0; k < cloneN; k++ {
		switch {
		case k == pos:
			b.WriteByte('*')
		case k < pos && cloneEmptyCell(k):
			b.WriteByte('.')
		case k < pos:
			b.WriteByte('w')
		case k%17 < 9 && k < cloneN*9/10:
			b.WriteByte('d')
		default:
			b.WriteByte('.')
		}
	}
	return b.String()
}

const cloneHead = `CTN: screen-systems
selected: "os:clone"
name: "games"
focus: "left"
panelIndex: 0
split: 1
hotspotActive: 1
hotspotSsid: "RooK-1A2B"
cartName: "Zitterndes Ladelevel im Nebel bei Nacht · 9VP4"
cartCode: "9VP4"
cartState: "mounted"
status:
  - label: "Hotspot:"
    value: "RooK-1A2B (waiting)"
  - label: "Cartridge:"
    value: "mounted"
    active: 1
osItems:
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

const (
	cloneSrc    = "cloneSrcCode: \"9VP4\"\ncloneSrcName: \"Zitterndes Ladelevel im Nebel bei Nacht · 9VP4\"\ncloneSrcFiles: 142\n"
	cloneImg    = cloneSrc + "cloneSrcUsed: \"3.1 GB\"\ncloneImage: \"5.7 GB\"\n"
	cloneTarget = "cloneTgtCode: \"VFJU\"\ncloneTgtName: \"Verlorenes Signalnetz · VFJU\"\ncloneTgtKind: \"retropie\"\ncloneTgtFiles: 142\ncloneTgtSize: \"29.8 GB\"\ncloneConfirm: \"142\"\n"
)

func cloneCTN(phase, fields string, src, ram, tgt string) string {
	maps := ""
	if src != "" {
		maps += "cloneSrcMap: \"" + src + "\"\n"
	}
	if ram != "" {
		maps += "cloneRamMap: \"" + ram + "\"\n"
	}
	if tgt != "" {
		maps += "cloneTgtMap: \"" + tgt + "\"\n"
	}
	return cloneHead + "clonePhase: \"" + phase + "\"\n" + fields + maps + "---\n"
}

var cloneCases = []struct{ name, ctn string }{
	{"idle", cloneCTN("idle", cloneSrc+"cloneSrcIn: 1\n", "", "", "")},
	{"reading", cloneCTN("reading", cloneSrc+"cloneSrcIn: 1\nclonePct: 30\ncloneLeft: \"7:12\"\n", srcMap(46), ramMap(46), "")},
	{"ready-src-in", cloneCTN("idle", cloneImg+"cloneSrcIn: 1\n", srcMap(cloneN), ramMap(cloneN), strings.Repeat(" ", cloneN))},
	{"reader-empty", cloneCTN("idle", cloneImg, srcMap(cloneN), ramMap(cloneN), strings.Repeat(" ", cloneN))},
	{"erase", cloneCTN("idle", cloneImg+cloneTarget+"cloneDlg: \"erase\"\ncloneWheels: \"140\"\ncloneWheel: 1\ncloneConfirmLen: 3\n", srcMap(cloneN), ramMap(cloneN), tgtMap(-1))},
	{"writing", cloneCTN("writing", cloneImg+cloneTarget+"clonePct: 61\ncloneLeft: \"2:41\"\n", srcMap(cloneN), ramMap(cloneN), tgtMap(94))},
	{"checking", cloneCTN("checking", cloneImg+cloneTarget+"clonePct: 40\ncloneNewName: \"Stilles Pixelmoor · K2TQ\"\ncloneNewCode: \"K2TQ\"\n", srcMap(cloneN), ramMap(cloneN), tgtMap(cloneN))},
	{"done", cloneCTN("done", cloneImg+"cloneTgtCode: \"K2TQ\"\ncloneTgtName: \"Stilles Pixelmoor · K2TQ\"\ncloneTgtKind: \"retropie\"\ncloneTgtFiles: 142\ncloneTgtSize: \"29.8 GB\"\ncloneNewName: \"Stilles Pixelmoor · K2TQ\"\ncloneNewCode: \"K2TQ\"\n", srcMap(cloneN), ramMap(cloneN), tgtMap(cloneN))},
	{"unverified", cloneCTN("unverified", cloneImg+"cloneTgtCode: \"K2TQ\"\ncloneTgtName: \"Stilles Pixelmoor · K2TQ\"\ncloneTgtKind: \"retropie\"\ncloneTgtFiles: 142\ncloneTgtSize: \"29.8 GB\"\ncloneNewName: \"Stilles Pixelmoor · K2TQ\"\ncloneNewCode: \"K2TQ\"\n", srcMap(cloneN), ramMap(cloneN), tgtMap(cloneN))},
	{"error", cloneCTN("error", cloneImg+cloneTarget+"cloneErr: \"the card stopped answering\"\n", srcMap(cloneN), ramMap(cloneN), tgtMap(70))},
	{"needs-ram", cloneHead + "cloneNeedsRAM: 1\n---\n"},
	{"done-refused", cloneCTN("done", cloneImg+cloneTarget+"cloneRefusal: \"Too small: needs 4.7 GB\"\ncloneNewName: \"Stilles Pixelmoor · K2TQ\"\ncloneNewCode: \"K2TQ\"\n", srcMap(cloneN), ramMap(cloneN), strings.Repeat(".", cloneN))},
}

// renderClone draws a case as the device does: 480x320, the live screen's
// palette, the screen block at RenderPlace's top (28).
func renderClone(t *testing.T, ctn string) *image.RGBA {
	t.Helper()
	return renderCloneAt(t, ctn, 480, 320)
}

// renderCloneAt is renderClone on a w x h canvas (rio: 512x300).
func renderCloneAt(t *testing.T, ctn string, w, h int) *image.RGBA {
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
	r.drawScreenSystems(img, containerist.ParseCTN(ctn)[0], 28)
	return img
}

// One PNG golden per state at 480x320 (testdata/clone/<state>.png) and at
// rio's 512x300 (512-<state>.png) and at 960x360 (960-<state>.png); -update rewrites them. CLONE_PNG_DIR=<dir> also writes each, and the classic screen at
// the same size, there for review.
func TestClonePanelGoldens(t *testing.T) {
	dir := os.Getenv("CLONE_PNG_DIR")
	save := func(path string, img image.Image) {
		var buf bytes.Buffer
		if err := png.Encode(&buf, img); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, buf.Bytes(), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for _, sz := range []struct {
		prefix string
		w, h   int
	}{{"", 480, 320}, {"512-", 512, 300}, {"960-", 960, 360}, {"800-", 800, 480}, {"1024-", 1024, 600}} {
		for _, c := range cloneCases {
			cloneGolden(t, sz.prefix+c.name, renderCloneAt(t, c.ctn, sz.w, sz.h), dir, save)
		}
	}
	if dir != "" {
		save(filepath.Join(dir, "classic-480.png"), renderClone(t, classicCTN))
	}
}

// cloneGolden compares got with testdata/clone/<name>.png (-update writes
// it), and writes a copy to dir when set.
func cloneGolden(t *testing.T, name string, got *image.RGBA, dir string, save func(string, image.Image)) {
	t.Helper()
	path := filepath.Join("testdata", "clone", name+".png")
	if *update {
		os.MkdirAll(filepath.Dir(path), 0o755)
		save(path, got)
	}
	if dir != "" {
		save(filepath.Join(dir, "clone-"+name+".png"), got)
	}
	f, err := os.Open(path)
	if err != nil {
		t.Fatalf("%s: no golden yet: run go test -run ClonePanelGoldens -update (%v)", name, err)
	}
	want, err := png.Decode(f)
	f.Close()
	if err != nil {
		t.Fatal(err)
	}
	w := image.NewRGBA(want.Bounds())
	draw.Draw(w, w.Bounds(), want, image.Point{}, draw.Src)
	if !bytes.Equal(w.Pix, got.Pix) {
		t.Errorf("%s: the clone panel changed", name)
	}
}

// Every state draws differently.
func TestCloneStatesDiffer(t *testing.T) {
	seen := map[string]string{}
	for _, c := range cloneCases {
		h := pixHash(renderClone(t, c.ctn))
		if prev, ok := seen[h]; ok {
			t.Errorf("%s draws the same as %s", c.name, prev)
		}
		seen[h] = c.name
	}
}

// The status words per state (K's words), and the keys.
func TestCloneViewWords(t *testing.T) {
	r := New()
	muted := color.RGBA{0x88, 0x88, 0x88, 0xff}
	words := func(ctn string) (string, string) {
		v := r.cloneViewOf(containerist.ParseCTN(ctn)[0], muted)
		var s []string
		for _, l := range v.lines {
			s = append(s, l.text)
		}
		return strings.Join(s, " | "), v.hint
	}
	for _, c := range []struct{ name, ctn, text, hint string }{
		{"idle", cloneCases[0].ctn, "Read this cartridge: Zitterndes Ladelevel im Nebel bei Nacht · 9VP4, 142 game files", "OK read"},
		{"idle used", cloneCTN("idle", cloneSrc+"cloneSrcIn: 1\ncloneSrcUsed: \"3.1 GB\"\n", "", "", ""), "Read this cartridge: Zitterndes Ladelevel im Nebel bei Nacht · 9VP4, 142 game files, 3.1 GB used", "OK read"},
		{"reading", cloneCases[1].ctn, "Reading 30% | 7:12 left", "B cancel"},
		{"ready", cloneCases[2].ctn, "Image ready: 9VP4, 5.7 GB. | Eject it, insert the one to write.", "X discard image"},
		{"reader empty", cloneCases[3].ctn, "Image ready: 9VP4, 5.7 GB. | Reader empty. Insert the one to write.", "X discard image"},
		{"target in", cloneCTN("idle", cloneImg+cloneTarget, "", "", ""), "Image ready: 9VP4, 5.7 GB. | Write it onto Verlorenes Signalnetz · VFJU", "OK write  X discard image"},
		{"refused", cloneCTN("idle", cloneImg+cloneTarget+"cloneRefusal: \"Too small\"\n", "", "", ""), "Image ready: 9VP4, 5.7 GB. | Too small", "X discard image"},
		{"writing", cloneCases[5].ctn, "Writing 61% | 2:41 left | then: grow, new IDs, name", ""},
		{"naming", cloneCTN("naming", cloneImg+cloneTarget, "", "", ""), "New name", ""},
		{"checking", cloneCases[6].ctn, "Checking 40%", "B abort"},
		{"done", cloneCases[7].ctn, "Cloned: Stilles Pixelmoor · K2TQ | Insert the next card.", "X discard image"},
		{"unverified", cloneCases[8].ctn, "Cloned, not verified: Stilles Pixelmoor · K2TQ | Insert the next card.", "X discard image"},
		{"write error", cloneCases[9].ctn, "Write failed: the card stopped answering. This card needs to be written again.", "OK write  X discard image"},
		{"write error, card out", cloneCTN("error", cloneImg+"cloneErr: \"the target is gone\"\n", "", "", ""), "Write failed: the target is gone. This card needs to be written again.", "X discard image"},
		{"write error, refused", cloneCTN("error", cloneImg+cloneTarget+"cloneErr: \"the target is gone\"\ncloneRefusal: \"Too small\"\n", "", "", ""), "Write failed: the target is gone. This card needs to be written again. | Too small", "X discard image"},
		{"stuck", cloneCTN("stuck", cloneImg+cloneTarget+"cloneErr: \"power-cycle the rook\"\n", "", "", ""), "power-cycle the rook", "X discard image"},
		{"done, next card", cloneCTN("done", cloneImg+cloneTarget+"cloneNewName: \"Stilles Pixelmoor · K2TQ\"\ncloneNewCode: \"K2TQ\"\n", "", "", ""), "Cloned: Stilles Pixelmoor · K2TQ", "OK write  X discard image"},
		{"done, refused", cloneCases[11].ctn, "Cloned: Stilles Pixelmoor · K2TQ | Too small: needs 4.7 GB", "X discard image"},
		{"unverified, refused", cloneCTN("unverified", cloneImg+cloneTarget+"cloneRefusal: \"Too small\"\ncloneNewCode: \"K2TQ\"\n", "", "", ""), "Cloned, not verified: K2TQ | Too small", "X discard image"},
		{"refused, ok pressed", cloneCTN("idle", cloneImg+cloneTarget+"cloneRefusal: \"Too small\"\ncloneMsg: \"Too small\"\ncloneMsgErr: 1\n", "", "", ""), "Image ready: 9VP4, 5.7 GB. | Too small", "X discard image"},
		{"checking, no progress", cloneCTN("checking", cloneImg+cloneTarget+"cloneNewCode: \"K2TQ\"\n", "", "", ""), "Checking...", "B abort"},
		{"read error", cloneCTN("error", cloneSrc+"cloneSrcIn: 1\ncloneErr: \"Not enough RAM for this cartridge (read 3.0 of ~5.9 GB)\"\n", "", "", ""), "Not enough RAM for this cartridge (read 3.0 of ~5.9 GB)", ""},
		{"msg", cloneCTN("idle", cloneSrc+"cloneSrcIn: 1\ncloneMsg: \"A clone is running\"\ncloneMsgErr: 1\n", "", "", ""), "Read this cartridge: Zitterndes Ladelevel im Nebel bei Nacht · 9VP4, 142 game files | A clone is running", "OK read"},
	} {
		text, hint := words(c.ctn)
		if text != c.text || hint != c.hint {
			t.Errorf("%s: got %q / %q, want %q / %q", c.name, text, hint, c.text, c.hint)
		}
	}
}

// While checking, the card in the reader is the copy: yellow, with the new
// code (the producer names it from the reseed on), though the target's
// fields still carry the old one.
func TestCloneCheckingShowsTheNewCode(t *testing.T) {
	v := New().cloneViewOf(containerist.ParseCTN(cloneCases[6].ctn)[0], color.RGBA{0x88, 0x88, 0x88, 0xff})
	if v.tgt.ghost || v.tgt.label != "K2TQ" || v.tgt.faces.front != New().Accent || !v.tgtIn {
		t.Fatalf("checking target = %+v, in %v", v.tgt, v.tgtIn)
	}
}

// The erase dialog draws the producer's number and a wheel per digit:
// a 4-digit number draws one wheel more than a 3-digit one.
func TestCloneEraseUsesTheProducersNumber(t *testing.T) {
	three := renderClone(t, cloneCases[4].ctn)
	four := renderClone(t, strings.Replace(cloneCases[4].ctn, `cloneConfirm: "142"`, `cloneConfirm: "1420"`, 1))
	mutedPixels := func(img *image.RGBA) int { return countIn(img, color.RGBA{0x88, 0x88, 0x88, 0xff}, 300, 250, 474, 272) }
	if mutedPixels(four) <= mutedPixels(three) {
		t.Fatal("a fourth wheel is not drawn")
	}
}

// A discard dialog on os:clone is the choice panel, drawn instead of the
// columns.
func TestCloneDiscardIsChoicePanel(t *testing.T) {
	dlg := strings.Replace(cloneCases[3].ctn, "---\n", `cloneDlg: "discard-image"
choiceTitle: "DISCARD IMAGE"
choiceSubject: "Discard image: Zitterndes Ladelevel · 9VP4, 5.7 GB?"
choiceText: "The source cartridge keeps its game files."
choiceCursor: 0
choiceButtons:
  - label: "Discard"
  - label: "Cancel"
---
`, 1)
	plain := renderClone(t, cloneCases[3].ctn)
	img := renderClone(t, dlg)
	if pixHash(img) == pixHash(plain) {
		t.Fatal("the discard dialog is not drawn")
	}
	// the columns are gone: no teal RAM brick
	if n := countIn(img, cloneTeal, 244, 60, 480, 240); n != 0 {
		t.Fatalf("columns drawn under the choice dialog: %d teal pixels", n)
	}
}

// Every status line stays inside the panel, even with long names.
func TestCloneLinesFitThePanel(t *testing.T) {
	long := strings.Repeat("Sehr lange Namen ", 8) + "· ABCD"
	lines := wrapClipped([]cloneLine{{"Read this cartridge: " + long + ", 142 game files", nil, false}, {"A clone is running", nil, false}}, 32, 3)
	if len(lines) != 3 {
		t.Fatalf("%d lines, want 3", len(lines))
	}
	for _, l := range lines {
		if runeLen(l.text) > 32 {
			t.Errorf("%q is wider than the panel", l.text)
		}
	}
	if !strings.HasSuffix(lines[2].text, "...") {
		t.Errorf("the cut is not marked: %q", lines[2].text)
	}
}

// rio's 512x300: the key hint takes the footer line, and every state's full
// status (the done name, the whole write-failed sentence, the time left)
// fits the lines above it, uncut.
func TestCloneStatusFitsShortScreen(t *testing.T) {
	const w, h, panelTop = 512, 300, 28 - 12
	hintY, lines, hintRow := cloneTextLayout(h, cloneGeometry(w, h, 244, panelTop).textTop)
	if !hintRow || hintY != h-12 || lines < cloneStatusLines {
		t.Fatalf("512x300: hint %d (row %v), %d lines", hintY, hintRow, lines)
	}
	if _, l, row := cloneTextLayout(320, cloneGeometry(480, 320, 244, panelTop).textTop); row || l != cloneStatusLines {
		t.Fatalf("480x320: %d lines (row %v), want %d above the footer", l, row, cloneStatusLines)
	}
	cols := (w - 12 - 244) / 7
	r := New()
	for _, c := range cloneCases {
		v := r.cloneViewOf(containerist.ParseCTN(c.ctn)[0], color.RGBA{0x88, 0x88, 0x88, 0xff})
		n := 0
		for _, p := range v.lines {
			n += len(wrapWords(ascii(p.text), cols))
		}
		if n > lines {
			t.Errorf("%s: %d status lines, %d fit at 512x300", c.name, n, lines)
		}
	}
}

// rio's 512x300: the erase dialog's box (its right border, x 504-505)
// ends 24 px above the bottom, clear of the footer.
func TestCloneEraseClearsTheFooter(t *testing.T) {
	img := renderCloneAt(t, cloneCases[4].ctn, 512, 300)
	accent := color.RGBA{0xff, 0xe0, 0x00, 0xff} // renderCloneAt's palette
	if n := countIn(img, accent, 504, 300-24, 506, 300); n != 0 {
		t.Fatalf("the erase box reaches the footer: %d accent pixels", n)
	}
	if n := countIn(img, accent, 504, 150, 506, 300-24); n == 0 {
		t.Fatal("no erase box")
	}
}
