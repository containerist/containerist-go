package fb

import (
	"bytes"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"containerist"
)

// setsCTN is the psx floor with two sets (Tekken 3.cue whole, Twisted
// Metal 2.cue one track short), a one-file game and a lone track no index
// claims. FOCUS and PI are replaced per case.
const setsCTN = `CTN: screen-systems
selected: "psx"
name: "games"
focus: "FOCUS"
panelIndex: PI
hotspotActive: 1
hotspotSsid: "RooK-1A2B"
status:
  - label: "Hotspot:"
    value: "RooK-1A2B (waiting)"
systems:
  - system: "psx"
    filecount: 10
osItems:
  - id: "os:connect"
    label: "Hotspot connect"
games:
  - name: "Metal Gear Solid.bin"
  - name: "Tekken 3.cue"
    files: 4
    members:
      - name: "Tekken 3 (Track 1).bin"
      - name: "Tekken 3 (Track 2).bin"
      - name: "Tekken 3 (Track 3).bin"
  - name: "Twisted Metal 2.cue"
    files: 3
    missing: 1
    members:
      - name: "Twisted Metal 2 (Track 1).bin"
      - name: "Twisted Metal 2 (Track 2).bin"
        missing: 1
  - name: "Wipeout 2097 (Track 1).bin"
---
`

func setsBlock(focus, pi string) string {
	return strings.Replace(strings.Replace(setsCTN, "FOCUS", focus, 1), "PI", pi, 1)
}

// setsNestCTN is the nest view of the psx floor (tabs below 640 wide): the
// cartridge has the sets, the stash a lone Tekken 3 track. FOCUS and PI are
// replaced per case; COPY by the copy fields.
const setsNestCTN = `CTN: screen-systems
selected: "psx"
name: "games"
focus: "FOCUS"
panelIndex: PI
nest: 1
tabs: 1
side: "rook"
nestIndex: 0
depotName: "stash"
hotspotActive: 1
hotspotSsid: "RooK-1A2B"
status:
  - label: "Hotspot:"
    value: "RooK-1A2B (waiting)"
linked:
  - system: "psx"
    cart: 1
    nest: 1
games:
  - name: "Metal Gear Solid.bin"
    both: 1
  - name: "Tekken 3.cue"
    files: 4
    members:
      - name: "Tekken 3 (Track 1).bin"
      - name: "Tekken 3 (Track 2).bin"
      - name: "Tekken 3 (Track 3).bin"
  - name: "Twisted Metal 2.cue"
    files: 3
    missing: 1
    members:
      - name: "Twisted Metal 2 (Track 1).bin"
      - name: "Twisted Metal 2 (Track 2).bin"
        missing: 1
nestGames:
  - name: "Gran Turismo 2.bin"
  - name: "Metal Gear Solid.bin"
    both: 1
  - name: "Tekken 3 (Track 1).bin"
COPY---
`

func setsNestBlock(focus, pi, copy string) string {
	s := strings.Replace(setsNestCTN, "FOCUS", focus, 1)
	return strings.Replace(strings.Replace(s, "PI", pi, 1), "COPY", copy, 1)
}

const setsCopying = `copyActive: 1
copyFrom: "cart"
copyGame: "Tekken 3.cue"
copyFile: "Tekken 3 (Track 2).bin"
copyFileNo: 2
copyFiles: 4
copyDone: 40
copyTotal: 100
`

// setsStopped and setsCopied are long outcomes: two lines, split after the
// game's name (outcomeLines).
const setsStopped = `copyFrom: "cart"
copyGame: "Destruction Derby Raw (Europe).cue"
copyMsg: "Destruction Derby Raw (Europe).cue: stash offline, stopped: 2 of 14"
copyMsgErr: 1
`

const setsCopied = `copyFrom: "cart"
copyGame: "Destruction Derby Raw (Europe).cue"
copyMsg: "copied Destruction Derby Raw (Europe).cue (14 files) to stash"
`

// dropMembers removes every members list (and its rows) from a fixture:
// the same rows, nothing to unfold.
func dropMembers(ctn string) string {
	var out []string
	in := false
	for _, ln := range strings.Split(ctn, "\n") {
		switch {
		case strings.TrimSpace(ln) == "members:":
			in = true
			continue
		case in && strings.HasPrefix(ln, "      "):
			continue
		}
		in = false
		out = append(out, ln)
	}
	return strings.Join(out, "\n")
}

var amberC = color.RGBA{0xff, 0xb0, 0x3c, 0xff}

func TestSetRowLabels(t *testing.T) {
	cases := []struct {
		row    map[string]any
		want   string
		folder bool
	}{
		{map[string]any{"name": "Metal Gear Solid.bin"}, "Metal Gear Solid.bin", false},
		{map[string]any{"name": "PCSX", "folder": "1", "entries": "3"}, "PCSX (3 files)", true},
		{map[string]any{"name": "PCSX", "folder": "1", "files": "4"}, "PCSX", true}, // a folder keeps its label
		{map[string]any{"name": "Tekken 3.cue", "files": "4"}, "Tekken 3.cue (4 files)", false},
		{map[string]any{"name": "Twisted Metal 2.cue", "files": "3", "missing": "1"}, "Twisted Metal 2.cue (2 of 3 files)", false},
		{map[string]any{"name": "One.bin", "files": "1"}, "One.bin", false},
	}
	for _, c := range cases {
		if got, folder := gameRow(c.row); got != c.want || folder != c.folder {
			t.Errorf("%v: got %q folder %v, want %q %v", c.row, got, folder, c.want, c.folder)
		}
	}
	// setRow: warn only when files are missing; members in order, missing marked.
	g := containerist.ParseCTN(setsBlock("left", "0"))[0]
	f, _ := g.Fields.(map[string]any)
	rows, _ := f["games"].([]any)
	if w, m := setRow(rows[0]); w || m != nil {
		t.Errorf("a plain row: warn %v members %v", w, m)
	}
	if w, m := setRow(rows[1]); w || len(m) != 3 || m[0].name != "Tekken 3 (Track 1).bin" || m[2].missing {
		t.Errorf("Tekken 3: warn %v members %v", w, m)
	}
	want := []member{{"Twisted Metal 2 (Track 1).bin", false}, {"Twisted Metal 2 (Track 2).bin", true}}
	if w, m := setRow(rows[2]); !w || !reflect.DeepEqual(m, want) {
		t.Errorf("Twisted Metal 2: warn %v members %v", w, m)
	}
}

func TestUnfoldInsertsMembersAfterTheSelection(t *testing.T) {
	members := [][]member{nil, {{"A (Track 1).bin", false}, {"A (Track 2).bin", true}}, nil}
	base := func() ([]string, listNote) {
		return []string{"x.bin", "A.cue (3 of 3 files)", "y.bin"}, listNote{dimmed: []bool{false, false, false}, warn: []bool{false, true, false}, both: []bool{true, false, false}}
	}
	items, note := base()
	got := unfold(items, &note, members, 1, true)
	if want := []string{"x.bin", "A.cue (3 of 3 files)", "  A (Track 1).bin", "  A (Track 2).bin (missing)", "y.bin"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("items %q, want %q", got, want)
	}
	if want := []bool{false, false, true, true, false}; !reflect.DeepEqual(note.dimmed, want) {
		t.Errorf("dimmed %v, want %v", note.dimmed, want)
	}
	if want := []bool{false, true, false, true, false}; !reflect.DeepEqual(note.warn, want) {
		t.Errorf("warn %v, want %v", note.warn, want)
	}
	if want := []bool{true, false, false, false, false}; !reflect.DeepEqual(note.both, want) {
		t.Errorf("both %v, want %v", note.both, want)
	}
	// A list without both marks gets none (its rows keep the plain gutter).
	items, note = base()
	note.both = nil
	unfold(items, &note, members, 1, true)
	if note.both != nil {
		t.Errorf("both appeared: %v", note.both)
	}
	// Not focused, or the selection on a one-file row: nothing unfolds.
	for _, c := range []struct {
		sel  int
		open bool
	}{{1, false}, {0, true}, {2, true}, {7, true}} {
		items, note := base()
		if got := unfold(items, &note, members, c.sel, c.open); len(got) != 3 || len(note.dimmed) != 3 {
			t.Errorf("sel %d open %v: unfolded to %q", c.sel, c.open, got)
		}
	}
}

// Classic list: the focused set row unfolds; an unfocused list, or a
// selection on a one-file row, draws as if the set had no members.
func TestClassicUnfold(t *testing.T) {
	same := func(ctn string) bool {
		return pixHash(renderBG(t, ctn, 800, 480)) == pixHash(renderBG(t, dropMembers(ctn), 800, 480))
	}
	if dropMembers(setsCTN) == setsCTN {
		t.Fatal("fixture did not change")
	}
	if same(setsBlock("right", "1")) {
		t.Error("focused on Tekken 3: nothing unfolds")
	}
	if same(setsBlock("right", "2")) {
		t.Error("focused on Twisted Metal 2: nothing unfolds")
	}
	if !same(setsBlock("left", "1")) {
		t.Error("the tower has focus: the set unfolds anyway")
	}
	if !same(setsBlock("right", "0")) {
		t.Error("a one-file row is selected: a set unfolds")
	}
}

// Tabs view and both nest-view columns unfold too, each only when its list
// has focus.
func TestNestAndTabsUnfold(t *testing.T) {
	same := func(ctn string, w, h int) bool {
		return pixHash(renderBG(t, ctn, w, h)) == pixHash(renderBG(t, dropMembers(ctn), w, h))
	}
	if same(setsNestBlock("right", "1", ""), 480, 320) {
		t.Error("tabs, focused on Tekken 3: nothing unfolds")
	}
	if !same(setsNestBlock("tabs", "1", ""), 480, 320) {
		t.Error("tabs focused: the set unfolds anyway")
	}
	if same(setsNestBlock("right", "1", ""), 800, 480) {
		t.Error("nest view, cartridge column focused on Tekken 3: nothing unfolds")
	}
	if !same(setsNestBlock("nest", "1", ""), 800, 480) {
		t.Error("nest view, the nest column focused: the cartridge's set unfolds")
	}
	// A set in the nest column unfolds when that column has focus.
	nestSet := strings.Replace(setsNestBlock("nest", "0", ""), "  - name: \"Gran Turismo 2.bin\"\n", "  - name: \"Gran Turismo 2.cue\"\n    files: 3\n    members:\n      - name: \"Gran Turismo 2 (Track 1).bin\"\n      - name: \"Gran Turismo 2 (Track 2).bin\"\n", 1)
	if same(nestSet, 800, 480) {
		t.Error("nest column focused on a set: nothing unfolds")
	}
	if !same(strings.Replace(nestSet, `focus: "nest"`, `focus: "left"`, 1), 800, 480) {
		t.Error("the tower has focus: the nest column's set unfolds anyway")
	}
}

// Member rows are not counted: the number above the cartridge column stays.
func TestUnfoldKeepsTheNestCount(t *testing.T) {
	open := renderBG(t, setsNestBlock("right", "1", ""), 800, 480)
	shut := renderBG(t, dropMembers(setsNestBlock("right", "1", "")), 800, 480)
	const y0, y1 = 40, 60
	const x0, x1 = 218, 496
	if stripHash(open, x0, y0, x1, y1) != stripHash(shut, x0, y0, x1, y1) {
		t.Fatal("the unfolded members are counted")
	}
	if pixHash(open) == pixHash(shut) {
		t.Fatal("control: nothing unfolded")
	}
}

// An incomplete set's row is amber; a complete list draws no amber at all.
func TestIncompleteRowIsAmber(t *testing.T) {
	img := renderBG(t, setsBlock("left", "0"), 800, 480)
	if n := countIn(img, amberC, 244, 0, 800, 480); n < 40 {
		t.Fatalf("the incomplete row has only %d amber pixels", n)
	}
	whole := strings.Replace(strings.Replace(setsBlock("left", "0"), "    missing: 1\n", "", 1), "        missing: 1\n", "", 1)
	if whole == setsBlock("left", "0") {
		t.Fatal("fixture did not change")
	}
	if n := countIn(renderBG(t, whole, 800, 480), amberC, 0, 0, 800, 480); n != 0 {
		t.Fatalf("a complete list draws %d amber pixels", n)
	}
	// The focused selection is yellow, not amber. Row 2's band at 800x480:
	// the list starts at baseline 72 (panelTop 28 + 44), 22 px a row, so its
	// text sits in y 104..121 (between the row rules at 103 and 125).
	r := New()
	const y0, y1 = 104, 122
	sel := renderBG(t, setsBlock("right", "2"), 800, 480)
	if n := countIn(sel, r.Accent, 244, y0, 800, y1); n == 0 {
		t.Error("the selected incomplete row is not yellow")
	}
	if n := countIn(sel, amberC, 244, y0, 800, y1); n != 0 {
		t.Errorf("the selected incomplete row has %d amber pixels", n)
	}
	// Control: the same row, the list unfocused, is amber in that band.
	if n := countIn(renderBG(t, setsBlock("left", "2"), 800, 480), amberC, 244, y0, 800, y1); n == 0 {
		t.Error("control: the unselected incomplete row has no amber in the band")
	}
}

// An outcome line keeps its words whole and shortens the game's name in it:
// what happened is at the ends ("copied ...", "... stopped after 2 of 4 files").
func TestClipAround(t *testing.T) {
	game := "Destruction Derby Raw (Europe).cue"
	cases := []struct {
		s, name    string
		n          int
		start, end string // the words that must stay whole
	}{
		{"copied Short.sfc to nest", "Short.sfc", 39, "copied Short.sfc to nest", ""},
		{"copied " + game + " (14 files) to stash", game, 39, "copied Destr", ".cue (14 files) to stash"},
		{game + ": nest offline, copy stopped after 2 of 14 files", game, 56, "Des", ": nest offline, copy stopped after 2 of 14 files"},
		{"copying " + game + " 37%", game, 32, "copying Destr", " 37%"},
		// the name isn't in it: cut from the end, as before
		{"could not copy Other.cue: its file list could not be read", game, 30, "could not copy Other.cue: i", "..."},
	}
	for _, c := range cases {
		got := clipAround(c.s, c.name, c.n)
		if runeLen(got) > c.n || !strings.HasPrefix(got, c.start) || !strings.HasSuffix(got, c.end) {
			t.Errorf("clipAround(%q, %d) = %q (%d runes): want %q ... %q", c.s, c.n, got, runeLen(got), c.start, c.end)
		}
	}
}

// A long outcome splits after the game's name; a short one stays one line.
func TestOutcomeLines(t *testing.T) {
	game := "Destruction Derby Raw (Europe).cue"
	cases := []struct {
		s, name string
		n       int
		want    []string
	}{
		{"copied Short.sfc to nest", "Short.sfc", 32, []string{"copied Short.sfc to nest"}},
		{game + ": stash offline, stopped: 2 of 14", game, 32, []string{"Destruction Derby Ra...rope).cue", "stash offline, stopped: 2 of 14"}},
		{"copied " + game + " (14 files) to stash", game, 32, []string{"copied Destruction Der...pe).cue", "(14 files) to stash"}},
		{game + ": stash offline, stopped: 2 of 14", game, 55, []string{game, "stash offline, stopped: 2 of 14"}},
		{"could not copy Other.cue: its file list could not be read", game, 32, []string{"could not copy Other.cue: its..."}},
	}
	for _, c := range cases {
		got := outcomeLines(c.s, c.name, c.n)
		if !reflect.DeepEqual(got, c.want) {
			t.Errorf("outcomeLines(%q, %d) = %q, want %q", c.s, c.n, got, c.want)
		}
		for _, l := range got {
			if runeLen(l) > c.n {
				t.Errorf("outcomeLines(%q, %d): %q is longer than %d", c.s, c.n, l, c.n)
			}
		}
	}
}

func TestCopyLine(t *testing.T) {
	b := containerist.ParseCTN(nestCTN)[0]
	if got := copyLine(b, 80); got != "copying Super Metroid.sfc 50%" {
		t.Errorf("one file: %q", got)
	}
	if got := copyLine(b, 12); got != "copying Super Metroid.sfc 50%" {
		t.Errorf("one file, narrow: %q (the panel clips it, as before)", got)
	}
	b = containerist.ParseCTN(setsNestBlock("right", "1", setsCopying))[0]
	if got := copyLine(b, 80); got != "copying 2/4 Tekken 3 (Track 2).bin 40%" {
		t.Errorf("a set: %q", got)
	}
	// A long name in a narrow column: the count and percent stay whole, the
	// name loses its middle, so its track stays readable.
	long := strings.Replace(setsCopying, `copyFile: "Tekken 3 (Track 2).bin"`, `copyFile: "Final Fantasy VII (Disc 1) (Track 02).bin"`, 1)
	b = containerist.ParseCTN(setsNestBlock("right", "1", long))[0]
	got := copyLine(b, 39) // the 800-wide nest column: (788-511)/7
	if !strings.HasPrefix(got, "copying 2/4 ") || !strings.HasSuffix(got, "%") || !strings.Contains(got, "(Track 02).bin") || runeLen(got) > 39 {
		t.Errorf("a set, narrow: %q", got)
	}
	// The 480 tabs panel, (468-244)/7: 16 cells for the name, still whole ends.
	got = copyLine(b, 32)
	if !strings.HasPrefix(got, "copying 2/4 ") || !strings.HasSuffix(got, " 40%") || !strings.Contains(got, "02).bin") || runeLen(got) != 32 {
		t.Errorf("a set, 480: %q", got)
	}
}

// A clipped row keeps its count or "(missing)" whole; a set's file keeps
// its track.
func TestClipRow(t *testing.T) {
	cases := []struct {
		s      string
		n      int
		tail   int
		member bool
		want   string
	}{
		{"Short.sfc (4 files)", 31, 10, false, "Short.sfc (4 files)"},
		{"Twisted Metal 2.cue (2 of 3 files)", 31, len(" (2 of 3 files)"), false, "Twisted M....cue (2 of 3 files)"},
		{"  Twisted Metal 2 (Track 2).bin (missing)", 31, len(" (missing)"), true, "  ... 2 (Track 2).bin (missing)"},
		{"  Twisted Metal 2 (Track 02).bin (missing)", 28, len(" (missing)"), true, "  ...Track 02).bin (missing)"}, // the 480 tabs panel
		{"  Twisted Metal 2 (Track 1).bin", 27, 0, true, "  ... Metal 2 (Track 1).bin"},
		{"Super Mario World - Special Edition.sfc", 20, 0, false, "Super Mario ...n.sfc"},
		{"A very long name (12 of 13 files)", 16, len(" (12 of 13 files)"), false, "A very lo...les)"}, // no room: clipped whole
	}
	for _, c := range cases {
		got := clipRow(c.s, c.n, c.tail, c.member)
		if got != c.want || runeLen(got) > c.n {
			t.Errorf("clipRow(%q, %d) = %q, want %q", c.s, c.n, got, c.want)
		}
	}
}

// One PNG golden per case at 480x320 and 1024x600 (testdata/sets/);
// -update rewrites them. SETS_PNG_DIR=<dir> also writes each there for review.
func TestSetsGoldens(t *testing.T) {
	dir := os.Getenv("SETS_PNG_DIR")
	cases := []struct{ name, ctn string }{
		{"classic-sets", setsBlock("left", "1")},
		{"classic-sets-open", setsBlock("right", "1")},
		{"classic-sets-incomplete-open", setsBlock("right", "2")},
		{"nest-sets-open", setsNestBlock("right", "1", "")},
		{"nest-sets-copying", setsNestBlock("right", "1", setsCopying)},
		{"nest-sets-stopped", setsNestBlock("right", "1", setsStopped)},
		{"nest-sets-copied", setsNestBlock("right", "1", setsCopied)},
		// at 480 the footer wraps its stash part into the column: the outcome moves up
		{"nest-sets-copied-footer", strings.Replace(setsNestBlock("right", "1", setsCopied+"cartState: \"mounted\"\nstashFree: \"180.7 GB\"\n"),
			"(waiting)\"\n", "(waiting)\"\n  - label: \"Cartridge:\"\n    value: \"mounted\"\n    active: 1\n  - label: \"Stash:\"\n    value: \"180.7 GB free\"\n    active: 1\n", 1)},
	}
	for _, sz := range []struct {
		prefix string
		w, h   int
	}{{"480-", 480, 320}, {"1024-", 1024, 600}} {
		for _, c := range cases {
			setsGolden(t, sz.prefix+c.name, renderCloneAt(t, c.ctn, sz.w, sz.h), dir)
		}
	}
}

// setsGolden compares got with testdata/sets/<name>.png (-update writes
// it), and writes a copy to dir when set.
func setsGolden(t *testing.T, name string, got *image.RGBA, dir string) {
	t.Helper()
	save := func(path string) {
		var buf bytes.Buffer
		if err := png.Encode(&buf, got); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, buf.Bytes(), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	path := filepath.Join("testdata", "sets", name+".png")
	if *update {
		os.MkdirAll(filepath.Dir(path), 0o755)
		save(path)
	}
	if dir != "" {
		save(filepath.Join(dir, "sets-"+name+".png"))
	}
	f, err := os.Open(path)
	if err != nil {
		t.Fatalf("%s: no golden yet: run go test -run SetsGoldens -update (%v)", name, err)
	}
	want, err := png.Decode(f)
	f.Close()
	if err != nil {
		t.Fatal(err)
	}
	w := image.NewRGBA(want.Bounds())
	draw.Draw(w, w.Bounds(), want, image.Point{}, draw.Src)
	if !bytes.Equal(w.Pix, got.Pix) {
		t.Errorf("%s: the screen changed", name)
	}
}
