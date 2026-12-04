package fb

import (
	"image"
	"strings"
	"testing"
	"unicode/utf8"
)

const cartNameFull = "Zitterndes Ladelevel im Takt · 9VP4"

func TestCartNameLinesWraps(t *testing.T) {
	got := cartNameLines(cartNameFull, "9VP4", 21, 5)
	want := []string{"Zitterndes Ladelevel", "im Takt · 9VP4"}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Fatalf("got %q want %q", got, want)
	}
}

// The code never stands alone: it keeps its word.
func TestCartNameLinesCodeNeverAlone(t *testing.T) {
	got := cartNameLines("Stille Bonuswelt bei Nacht · Q4RX", "Q4RX", 21, 5)
	last := got[len(got)-1]
	if strings.TrimSpace(strings.TrimSuffix(last, "Q4RX")) == "·" || last == "Q4RX" || !strings.HasSuffix(last, "Q4RX") || len(got) < 2 {
		t.Fatalf("lines %q", got)
	}
	for _, l := range got {
		if utf8.RuneCountInString(l) > 21 {
			t.Fatalf("line too long %q", l)
		}
	}
}

// Too little room: only the first lines fit, the last is cut in the middle,
// the code always shows.
func TestCartNameLinesClips(t *testing.T) {
	one := cartNameLines(cartNameFull, "9VP4", 21, 1)
	if len(one) != 1 || utf8.RuneCountInString(one[0]) > 21 || !strings.HasSuffix(one[0], " · 9VP4") || !strings.Contains(one[0], "...") {
		t.Fatalf("one line: %q", one)
	}
	long := "Nächtliches Signalbrücke Drifthöhle bei Nacht und Nebel · AB23"
	two := cartNameLines(long, "AB23", 21, 2)
	if len(two) != 2 || !strings.HasSuffix(two[1], " · AB23") || utf8.RuneCountInString(two[1]) > 21 {
		t.Fatalf("two lines: %q", two)
	}
	if got := cartNameLines(cartNameFull, "9VP4", 21, 0); got != nil {
		t.Fatalf("no room: %q", got)
	}
}

// The font is ASCII-only: drawText draws umlauts as ae/oe/ue and ß as ss,
// in every text (names, game names, SSIDs, OS names).
func TestDrawTextTransliterates(t *testing.T) {
	r := New()
	draw := func(s string) *image.RGBA {
		img := image.NewRGBA(image.Rect(0, 0, 200, 20))
		r.drawText(img, s, 2, 14, r.Foreground)
		return img
	}
	for _, c := range [][2]string{
		{"Müde", "Muede"},
		{"Ärger Öl Übel", "Aerger Oel Uebel"},
		{"Drifthöhle Straße", "Drifthoehle Strasse"},
		{"Müde · AB23", "Muede · AB23"},
	} {
		if pixHash(draw(c[0])) != pixHash(draw(c[1])) {
			t.Fatalf("%q does not draw like %q", c[0], c[1])
		}
	}
}

const nameHome = "CTN: screen-systems\nselected: \"home\"\nname: \"games\"\nfocus: \"left\"\npanelIndex: 0\nsplit: 1\ncartState: \"mounted\"\n"
const nameFields = "cartName: \"" + cartNameFull + "\"\ncartCode: \"9VP4\"\n"

// The name draws at every size, only in the strip above the tower's roof and
// left of the panel: the tower and everything else stay put.
func TestCartNameAboveTheTower(t *testing.T) {
	for _, sz := range [][2]int{{960, 360}, {800, 480}, {480, 320}} {
		w, h := sz[0], sz[1]
		without := renderBG(t, nameHome+"---\n", w, h)
		with := renderBG(t, nameHome+nameFields+"---\n", w, h)
		roof := (h - (towerHeight*floorHeight(h) + towerGap + 17)) / 2
		n := 0
		for y := 0; y < h; y++ {
			for x := 0; x < w; x++ {
				if without.RGBAAt(x, y) != with.RGBAAt(x, y) {
					n++
					if y >= roof || x >= 20+150+34 {
						t.Fatalf("%dx%d: pixel changed at %d,%d (roof %d)", w, h, x, y, roof)
					}
				}
			}
		}
		if n < 40 {
			t.Fatalf("%dx%d: name draws %d pixels", w, h, n)
		}
	}
}

// No name, nothing drawn (the goldens stay).
func TestCartNameEmptyDrawsNothing(t *testing.T) {
	a := renderBG(t, nameHome+"---\n", 480, 320)
	b := renderBG(t, nameHome+"cartName: \"\"\ncartCode: \"\"\n---\n", 480, 320)
	if pixHash(a) != pixHash(b) {
		t.Fatal("empty cartName changed the screen")
	}
}

// At 480x320 a long name takes two lines, not one.
func TestCartNameWrapsAt480(t *testing.T) {
	r := New()
	short := renderBG(t, nameHome+"cartName: \"Kurz · AB23\"\ncartCode: \"AB23\"\n---\n", 480, 320)
	long := renderBG(t, nameHome+nameFields+"---\n", 480, 320)
	// line 2 sits 14 px below line 1 (baselines 17 and 31)
	if countIn(short, r.Foreground, 0, 20, 180, 34) != 0 {
		t.Fatal("short name leaks onto line 2")
	}
	if countIn(long, r.Foreground, 0, 20, 180, 34) < 20 {
		t.Fatal("long name did not wrap to line 2")
	}
}

// With the ROOK|NEST tab row there is less room: it never touches the tabs.
func TestCartNameWithTabs(t *testing.T) {
	split := strings.Replace(tabsCTN, "nest: 1\n", "nest: 1\nsplit: 1\n", 1) // a swappable backend: the tower is taller
	without := renderBG(t, split, 480, 320)
	with := renderBG(t, strings.Replace(split, "nest: 1\n", "nest: 1\n"+nameFields, 1), 480, 320)
	n := 0
	for y := 0; y < 44; y++ {
		for x := 0; x < 480; x++ {
			if without.RGBAAt(x, y) != with.RGBAAt(x, y) {
				n++
			}
		}
	}
	if n < 40 {
		t.Fatalf("name not drawn above the tabs: %d pixels", n)
	}
	for y := 44; y < 320; y++ {
		for x := 0; x < 480; x++ {
			if without.RGBAAt(x, y) != with.RGBAAt(x, y) {
				t.Fatalf("name reached %d,%d", x, y)
			}
		}
	}
}

// The wide nest view has the same tower: the name sits above it too.
func TestCartNameInNestView(t *testing.T) {
	without := renderBG(t, nestCTN, 800, 480)
	with := renderBG(t, strings.Replace(nestCTN, "nest: 1\n", "nest: 1\n"+nameFields, 1), 800, 480)
	if pixHash(without) == pixHash(with) {
		t.Fatal("nest view: name draws nothing")
	}
}

// An ejected cartridge's panel names it.
func TestEjectPanelNamesTheCartridge(t *testing.T) {
	base := "CTN: screen-systems\nselected: \"os:eject\"\nname: \"no cartridge\"\nfocus: \"left\"\npanelIndex: 0\nsplit: 1\ncartState: \"released\"\n" + realOSItems
	a := renderBG(t, base+"---\n", 960, 360)
	b := renderBG(t, base+nameFields+"---\n", 960, 360)
	if countIn(a, New().Foreground, 240, 60, 940, 110) >= countIn(b, New().Foreground, 240, 60, 940, 110) {
		t.Fatal("released panel does not name the cartridge")
	}
}
