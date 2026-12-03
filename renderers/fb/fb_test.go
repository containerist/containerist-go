package fb

import "testing"

// The two cartridge scenarios that are part of the screen testing
// routine (mirroring the simulator's "retropie" and "retropie-min"):
// a full 15-system cartridge (exercises the scrolling "+N more" path)
// and a small 2-system cartridge (exercises the empty-filler path).
var (
	fullSystems = mkFloors("nes", "snes", "gb", "gba", "genesis", "n64",
		"psx", "mastersystem", "gamegear", "atari2600", "arcade",
		"neogeo", "pcengine", "dreamcast", "mame")
	minSystems = mkFloors("nes", "snes")
	osItems    = []towerFloor{{ID: "os:connect", Label: "Direct connect"}, {ID: "os:wifi", Label: "Wi-Fi connect"}}
)

func mkFloors(names ...string) []towerFloor {
	out := make([]towerFloor, len(names))
	for i, n := range names {
		out[i] = towerFloor{ID: n, Label: n}
	}
	return out
}

func counts(rows []towerRow) (header, item, more, empty int) {
	for _, r := range rows {
		switch r.kind {
		case kHeader:
			header++
		case kItem:
			item++
		case kMore:
			more++
		case kEmpty:
			empty++
		}
	}
	return
}

func activeLabel(rows []towerRow) string {
	for _, r := range rows {
		if r.active {
			return r.label
		}
	}
	return ""
}

// The invariant the whole "fixed height" design rests on: every state of
// every scenario is exactly towerHeight layers tall.
func TestTowerAlwaysFixedHeight(t *testing.T) {
	cases := []struct {
		name     string
		systems  []towerFloor
		selected string
	}{
		{"full/top-system", fullSystems, "nes"},
		{"full/mid-system", fullSystems, "n64"},
		{"full/bottom-system", fullSystems, "snes"},
		{"full/system-root", fullSystems, "os"},
		{"full/connect", fullSystems, "os:connect"},
		{"full/wifi", fullSystems, "os:wifi"},
		{"min/top-system", minSystems, "nes"},
		{"min/bottom-system", minSystems, "snes"},
		{"min/system-root", minSystems, "os"},
		{"min/connect", minSystems, "os:connect"},
	}
	for _, c := range cases {
		rows := buildTowerRows(c.selected, "GAMES", c.systems, osItems, false)
		if len(rows) != towerHeight {
			t.Errorf("%s: got %d rows, want %d", c.name, len(rows), towerHeight)
		}
	}
}

// A full cartridge in GAMES mode scrolls: a fixed window of systems with
// a "+N more" indicator, the SYSTEM tab pinned below, no empty padding.
func TestFullCartridgeGamesScrolls(t *testing.T) {
	rows := buildTowerRows("snes", "GAMES", fullSystems, osItems, false)

	if rows[0].kind != kHeader || rows[0].label != "GAMES" || !rows[0].open {
		t.Errorf("row 0 should be the open GAMES header, got %+v", rows[0])
	}
	last := rows[len(rows)-1]
	if last.kind != kHeader || last.label != "SYSTEM" || last.hint != 1 {
		t.Errorf("last row should be the SYSTEM scent tab (↓), got %+v", last)
	}
	_, _, more, empty := counts(rows)
	if more == 0 {
		t.Error("a 15-system cartridge should show a +N more indicator")
	}
	if empty != 0 {
		t.Errorf("a full cartridge should not pad with empty floors, got %d", empty)
	}
	if got := activeLabel(rows); got != "SNES" {
		t.Errorf("selected system should be active, got %q", got)
	}
}

// A short cartridge in GAMES mode pads with empty, unselectable floors so
// the tower stays full height — and never scrolls.
func TestShortCartridgePadsWithEmptyFloors(t *testing.T) {
	rows := buildTowerRows("snes", "GAMES", minSystems, osItems, false)

	header, item, more, empty := counts(rows)
	if more != 0 {
		t.Errorf("a 2-system cartridge should not scroll, got %d more-rows", more)
	}
	if item != 2 {
		t.Errorf("want 2 system items, got %d", item)
	}
	// GAMES header + SYSTEM scent tab = 2 headers; the rest of the window
	// after the 2 systems is empty filler.
	if header != 2 {
		t.Errorf("want 2 headers (GAMES + SYSTEM tab), got %d", header)
	}
	if want := gamesWindow - 2; empty != want {
		t.Errorf("want %d empty floors, got %d", want, empty)
	}
	last := rows[len(rows)-1]
	if last.kind != kHeader || last.label != "SYSTEM" {
		t.Errorf("SYSTEM scent tab should be pinned at the bottom, got %+v", last)
	}
}

// SYSTEM (OS) expanded: GAMES collapses to a top tab, SYSTEM becomes the
// open header, sub-items follow, padded to height. Holds regardless of
// cartridge size.
func TestOSExpandedLayout(t *testing.T) {
	for _, sys := range [][]towerFloor{fullSystems, minSystems} {
		rows := buildTowerRows("os:connect", "GAMES", sys, osItems, false)

		if rows[0].kind != kHeader || rows[0].label != "GAMES" || rows[0].open || rows[0].hint != -1 {
			t.Errorf("row 0 should be the GAMES scent tab (↑), got %+v", rows[0])
		}
		if rows[1].kind != kHeader || rows[1].label != "SYSTEM" || !rows[1].open {
			t.Errorf("row 1 should be the open SYSTEM header, got %+v", rows[1])
		}
		if got := activeLabel(rows); got != "DIRECT CONNECT" {
			t.Errorf("Direct connect should be active, got %q", got)
		}
		if _, _, more, _ := counts(rows); more != 0 {
			t.Error("OS group should never scroll for the current item set")
		}
	}
}

// Home is the closed cartridge: both group tabs, an empty face between,
// no active floor. Each open group keeps the OTHER group's label as its
// inner-edge tab (information scent) — ↑/↓ pass through home en route.
func TestHomeAndScent(t *testing.T) {
	home := buildTowerRows("home", "GAMES", fullSystems, osItems, false)
	if len(home) != towerHeight {
		t.Fatalf("home: got %d rows, want %d", len(home), towerHeight)
	}
	if home[0].kind != kHeader || home[0].label != "GAMES" || home[0].open || home[0].hint != -1 {
		t.Errorf("home top should be the GAMES tab (↑), got %+v", home[0])
	}
	last := home[len(home)-1]
	if last.kind != kHeader || last.label != "SYSTEM" || last.open || last.hint != 1 {
		t.Errorf("home bottom should be the SYSTEM tab (↓), got %+v", last)
	}
	if activeLabel(home) != "" {
		t.Error("home should have no active floor")
	}

	// GAMES open → SYSTEM scent tab (↓) at the bottom.
	games := buildTowerRows("snes", "GAMES", fullSystems, osItems, false)
	if g := games[len(games)-1]; g.kind != kHeader || g.label != "SYSTEM" || g.hint != 1 {
		t.Errorf("GAMES-open bottom should be the SYSTEM scent tab (↓), got %+v", g)
	}
	// SYSTEM open → GAMES scent tab (↑) at the top.
	sys := buildTowerRows("os:connect", "GAMES", fullSystems, osItems, false)
	if s := sys[0]; s.kind != kHeader || s.label != "GAMES" || s.hint != -1 {
		t.Errorf("SYSTEM-open top should be the GAMES scent tab (↑), got %+v", s)
	}
}

// windowList is the shared scroll window used by both the tower and the
// right panel: it shows all items when they fit, else a window centred on
// the selection with "+N more" indicators at clipped edges. The selected
// index must always be visible.
func TestWindowList(t *testing.T) {
	// Fits: all items, no indicators.
	if got := windowList(2, 0, 5); len(got) != 2 || got[0].index != 0 || got[1].index != 1 {
		t.Errorf("windowList(2,0,5) = %+v, want the 2 items", got)
	}
	// Overflows, selection at top: items then a "+N more" (down).
	top := windowList(15, 0, 5)
	if len(top) != 5 {
		t.Fatalf("windowList(15,0,5) len = %d, want 5", len(top))
	}
	if top[4].index != -1 || top[4].moreDir != 1 {
		t.Errorf("expected a down '+more' at the bottom, got %+v", top[4])
	}
	// Selection at bottom: "+N more" (up) then items.
	bot := windowList(15, 14, 5)
	if bot[0].index != -1 || bot[0].moreDir != -1 {
		t.Errorf("expected an up '+more' at the top, got %+v", bot[0])
	}
	// Selection in the middle: indicators at both ends, selection visible.
	for _, sel := range []int{3, 7, 10} {
		w := windowList(15, sel, 5)
		if len(w) != 5 {
			t.Fatalf("windowList(15,%d,5) len = %d", sel, len(w))
		}
		visible := false
		for _, s := range w {
			if s.index == sel {
				visible = true
			}
		}
		if !visible {
			t.Errorf("windowList(15,%d,5): selection not visible: %+v", sel, w)
		}
	}
}

// The SYSTEM landing floor ("os") is itself selectable: its header is
// both open and active.
func TestSystemRootSelectable(t *testing.T) {
	rows := buildTowerRows("os", "GAMES", fullSystems, osItems, false)
	if rows[1].label != "SYSTEM" || !rows[1].open || !rows[1].active {
		t.Errorf("the SYSTEM header should be open and active when selected, got %+v", rows[1])
	}
	if got := activeLabel(rows); got != "SYSTEM" {
		t.Errorf("SYSTEM should be the active floor, got %q", got)
	}
}
