package fb

import (
	"crypto/sha256"
	"encoding/hex"
	"image"
	"strings"
	"testing"

	"containerist"
)

// folderCTN is a game floor whose list has one game row (first) and one
// folder row (an emulator's save dir). FOLDER is replaced by the folder row's extra fields, PI by the cursor.
const folderCTN = `CTN: screen-systems
selected: "nes"
name: "games"
focus: "right"
panelIndex: PI
systems:
  - system: "nes"
    filecount: 1
games:
  - name: "Mario.nes"
  - name: "FCEUmm"
FOLDER---
`

func folderBlock(panelIndex, folderFields string) string {
	s := strings.Replace(folderCTN, "PI", panelIndex, 1)
	return strings.Replace(s, "FOLDER", folderFields, 1)
}

// A folder row is drawn differently from the same row without folder.
func TestFolderRowRendersDifferently(t *testing.T) {
	for _, sz := range [][2]int{{800, 480}, {480, 320}} {
		plain := renderBG(t, folderBlock("0", ""), sz[0], sz[1])
		folder := renderBG(t, folderBlock("0", "    folder: 1\n"), sz[0], sz[1])
		if pixHash(plain) == pixHash(folder) {
			t.Fatalf("%dx%d: folder row draws like a game row", sz[0], sz[1])
		}
	}
}

// The cursor never sits on a folder: a focused folder row looks the same
// as the folder row with the cursor elsewhere.
func TestFolderRowIsNeverHighlighted(t *testing.T) {
	onFolder := renderBG(t, folderBlock("1", "    folder: 1\n"), 800, 480)
	// The cursor on a row past the list: no row is highlighted at all.
	noCursor := renderBG(t, folderBlock("9", "    folder: 1\n"), 800, 480)
	if pixHash(onFolder) != pixHash(noCursor) {
		t.Fatal("the folder row is drawn with the cursor")
	}
	// Control: a game row under the cursor is highlighted.
	onGame := renderBG(t, folderBlock("0", "    folder: 1\n"), 800, 480)
	if pixHash(onGame) == pixHash(noCursor) {
		t.Fatal("control: the game row's cursor draws nothing")
	}
}

// A folder with entries says how many: " (N files)" / " (1 file)".
func TestFolderLabelCountsEntries(t *testing.T) {
	cases := []struct {
		fields, want string
	}{
		{"", "FCEUmm"},
		{"    entries: 0\n", "FCEUmm"},
		{"    entries: 1\n", "FCEUmm (1 file)"},
		{"    entries: 12\n", "FCEUmm (12 files)"},
	}
	for _, c := range cases {
		m := map[string]any{"name": "FCEUmm", "folder": "1"}
		if n := strings.TrimSpace(strings.TrimPrefix(c.fields, "    entries:")); n != "" {
			m["entries"] = n
		}
		if got, folder := gameRow(m); got != c.want || !folder {
			t.Fatalf("%q: got %q folder %v, want %q", c.fields, got, folder, c.want)
		}
	}
	if got, folder := gameRow(map[string]any{"name": "Mario.nes", "entries": "3"}); got != "Mario.nes" || folder {
		t.Fatalf("a game row: got %q folder %v", got, folder)
	}
	with := renderBG(t, folderBlock("0", "    folder: 1\n    entries: 3\n"), 800, 480)
	without := renderBG(t, folderBlock("0", "    folder: 1\n"), 800, 480)
	if pixHash(with) == pixHash(without) {
		t.Fatal("entries draws nothing")
	}
}

// The nest view's cartridge column counts games only: a folder row adds
// nothing to the number above the list.
func TestNestColumnCountSkipsFolders(t *testing.T) {
	base := strings.Replace(nestCTN, "copyActive: 1\n", "", 1)
	withFolder := strings.Replace(base, "    both: 1\nnestGames:", "    both: 1\n  - name: \"Snes9x\"\n    folder: 1\nnestGames:", 1)
	withGame := strings.Replace(base, "    both: 1\nnestGames:", "    both: 1\n  - name: \"Snes9x\"\nnestGames:", 1)
	if withFolder == base || withGame == base {
		t.Fatal("fixture did not change")
	}
	// The count sits right-aligned on the column's title line; compare the
	// cartridge column's title strip (panelTop 28, the title line at +26).
	const y0, y1 = 40, 60
	const x0, x1 = 218, 496
	a := renderBG(t, base, 800, 480)
	f := renderBG(t, withFolder, 800, 480)
	g := renderBG(t, withGame, 800, 480)
	if stripHash(a, x0, y0, x1, y1) != stripHash(f, x0, y0, x1, y1) {
		t.Fatal("the folder row is counted")
	}
	if stripHash(a, x0, y0, x1, y1) == stripHash(g, x0, y0, x1, y1) {
		t.Fatal("control: a game row is not counted (or the strip is wrong)")
	}
}

// stripHash hashes one rectangle of img.
func stripHash(img *image.RGBA, x0, y0, x1, y1 int) string {
	var b []byte
	for y := y0; y < y1; y++ {
		b = append(b, img.Pix[img.PixOffset(x0, y):img.PixOffset(x1, y)]...)
	}
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

// A floor whose cartridge holds only saves (folders, no games) is not
// missing: it keeps an empty cartridge mark but is drawn like a present
// floor, not greyed out.
func TestSavesOnlyFloorIsNotMissing(t *testing.T) {
	saves := strings.Replace(missingCTN, "  - system: \"c64\"\n", "  - system: \"c64\"\n    saves: 1\n", 1)
	if saves == missingCTN {
		t.Fatal("fixture did not change")
	}
	got, missing := linkedFloors(containerist.ParseCTN(saves)[0]), linkedFloors(containerist.ParseCTN(missingCTN)[0])
	if got[0].Missing || !missing[0].Missing {
		t.Fatalf("saves-only floor missing = %v (control %v)", got[0].Missing, missing[0].Missing)
	}
	if got[0].Marks[0] {
		t.Fatal("saves-only floor has a filled cartridge mark")
	}
	if pixHash(render(t, saves, 800, 480)) == pixHash(render(t, missingCTN, 800, 480)) {
		t.Fatal("saves-only floor draws like a missing one")
	}
}
