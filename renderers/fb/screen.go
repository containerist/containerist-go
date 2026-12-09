// Screen rendering for the on-rook "cartridge tower" — the carter-bare
// surface. Everything specific to that screen lives here; the rest of
// the package (fb.go) is the generic CTN→PNG renderer.
//
// It draws ONE block type, `screen-systems`, emitted by carter
// ScreenSystems mod. That block is the contract between the mod (which
// fetches keymaker data) and this renderer. Schema:
//
//	selected        string   focused floor id: "home" | <system name> |
//	                         "os" | "os:connect" | "os:wifi" | "os:nest" | "os:clone" | "os:extras" |
//	                         "os:poweroff" | "os:eject"
//	focus           string   "left" (tower) | "right" (panel)
//	panelIndex      int      selected item index within the right panel
//	name            string   the GAMES header label: "games" (a role, not the name)
//	cartName        string   the cartridge's full German name incl. " · CODE":
//	                         top left above the tower, wrapped to its width, in as
//	                         many lines as fit (the code always shown); empty → nothing
//	cartCode        string   the 4-char code at the end of cartName (kept whole when
//	                         the name is clipped); the released eject panel names the
//	                         cartridge with cartName too
//	connected       flag     upstream Wi-Fi joined
//	ssid            string   upstream Wi-Fi SSID
//	hotspotActive   flag     the rook's own AP is up
//	hotspotSsid     string   the AP SSID (RooK-XXXX)
//	hotspotClients  int      devices associated to the AP
//	systems[]       {system, filecount}  GAMES group floors
//	osItems[]       {id, label, disabled}  SYSTEM group sub-items;
//	                           disabled (nothing to act on) → greyed, no ›
//	games[]         {name, folder, entries, files, missing, members}  right panel when
//	                           a system is selected;
//	                           folder (an emulator's save dir) → dimmed, never
//	                           highlighted, not in the nest view's count;
//	                           entries (visible files in the folder) → " (N files)";
//	                           files (a set: an index and its files, > 1) → " (N files)";
//	                           missing (of those) → " (P of N files)", amber;
//	                           members[] {name, missing}  the set's files but the index:
//	                           the focused list's selected set unfolds them under it,
//	                           indented, dimmed, not counted (missing → amber " (missing)")
//	networks[]      {ssid, saved, away}  right panel when "os:wifi" is
//	                           selected; saved → "name *", away (saved,
//	                           not seen by the scan) → dimmed, "not in range"
//	wifiMsg / wifiMsgErr       last on-screen join's outcome (os:wifi)
//	clientConnected flag       a carter-rich browser is polling (the Wi-Fi footer
//	                         counts it as a connected laptop)
//	entry           flag       the keyboard is open (os:wifi password, os:nest address)
//	entrySsid / entryText      the network being joined + typed text
//	entryTitle / entryLabel / entryHint   optional keyboard texts; defaults
//	                         "WI-FI PASSWORD" / "Network:" /
//	                         "A/Enter type  B/Bksp delete  Start join"
//	entryRow / entryCol        keyboard cursor
//	keys[]          {label, row}  keyboard keys, row by row (last = actions)
//	disconnectSsid / disconnectCursor   the disconnect dialog is open for
//	                         this network; cursor 0 = Disconnect, 1 = Cancel
//	knownSsid / knownCursor  the saved-network dialog is open for this
//	                         network; cursor 0 = Connect, 1 = Cancel,
//	                         2 = Retype password
//	connectMode     string   connect panel (home / os:connect): "hotspot" (default
//	                         when absent) | "wifi" (hotspot off, on a Wi-Fi) | "none"
//	connectSsid / connectUrl / connectQr   connect panel: hotspot → the AP's SSID, its
//	                         URL and the Wi-Fi-join QR; wifi → the joined network's
//	                         SSID and the .local URL (no QR)
//	connectUrlAlt   string   wifi: the same address by IP, drawn muted under connectUrl
//	osName / osSummary                     SYSTEM-root info panel ("os")
//	systemLabel     string   the SYSTEM header and the landing's title (absent → "SYSTEM")
//	osLabel / osNameDefault  the landing's "OS:" and the name shown when osName is empty
//	modeLine        string   the landing's mode line, its fallback included (absent →
//	                         mode + " (RAM mode failed: " + modeFallback + ")")
//	settingsNote    string   the line settingsDirty draws
//	connectTitle / connectWordJoin / connectWordBrowse / connectWordScan /
//	connectWordOnWifi / connectWordOr / connectWordNone   the connect panel's
//	                         words for its connectMode
//	wifiAwayText / wifiConnectedText / emptyText   os:wifi: the list's marks
//	                         ("not in range", "connected", "(empty)")
//	disconnectTitle / disconnectTag / disconnectLines[] {text} / disconnectButtons[] {label}
//	knownTitle / knownTag / knownLines[] {text} / knownButtons[] {label}   the two
//	                         Wi-Fi dialogs' words (each absent one → the renderer's own)
//	nests[]         {name, saved, away, current, currentText}  right panel when "os:nest" is
//	                         selected; saved → "name *", away → dimmed "not found",
//	                         current (the connected nest) → tagged "connected", or
//	                         with currentText (e.g. "active") that text
//	panelTitle      string   the list panels' title (os:wifi, os:nest, os:extras; absent →
//	                         "WI-FI" / "NEST" / "EXTRAS")
//	nestAwayText / nestConnectedText   os:nest: the away mark ("not found") and the
//	                         connected tag ("connected"); absent → the renderer's own
//	nestMsg / nestMsgErr       last on-screen nest change's outcome (os:nest)
//	choiceTitle / choiceSubject / choiceTag / choiceText   the os:nest dialog:
//	                         heading, the nest's label, its tag ("connected" |
//	                         "saved" | ""), the dialog's line
//	choiceButtons[] {label}  dialog buttons, left to right (Cancel last); the
//	                         dialog is open when this is non-empty
//	choiceCursor    int      selected button index
//	                         (the choice fields also carry the os:poweroff confirm,
//	                         with a Reboot button where the backend can)
//	extras[]        {name}   right panel when "os:extras" is selected: the
//	                         Extras items (exit to shell, restart in cartridge mode
//	                         or in RAM mode)
//	restarting      flag     os:extras: a restart was confirmed; "ram": in RAM
//	                         mode, any other value: in cartridge mode
//	restartMsg      string   os:extras: a failed restart's error (red)
//	                         (the choice fields also carry the os:extras RESTART confirm)
//	mode            string   SYSTEM landing ("os"): the boot mode in the producer's
//	                         words, "RAM mode" | "Cartridge mode"
//	modeFallback    string   why RAM mode failed (cartridge mode as a fallback);
//	                         appended to the mode line
//	settingsDirty   flag     RAM mode: settings changed and not saved to the
//	                         cartridge → "Settings: not saved" line
//	poweringOff     flag     os:poweroff: the shutdown was confirmed
//	rebooting       flag     os:poweroff: the dialog's Reboot was confirmed
//	canReboot       flag     os:poweroff: the backend can reboot (the panel says so)
//	powerMsg        string   os:poweroff: a failed shutdown's or reboot's error
//	powerTitle / powerLines[] {text}  os:poweroff: the panel's words for its
//	                         state (idle: the first line, then the rest muted;
//	                         powering off / rebooting: one under the other)
//	split           flag     the backend can swap cartridges: GAMES and SYSTEM
//	                         are drawn as two blocks with a gap between
//	status[]        {label, value, active}  the footer's words, in order: the
//	                         connection, then "Cartridge:", then "Stash:" (parts
//	                         after the first wrap with the line); active → the
//	                         value in accent. ssid / connected / hotspot* /
//	                         clientConnected / cartState / stashFree no longer
//	                         pick the footer's words (other uses below)
//	cartState       string   mounted | unmounted | released | absent | busy | self
//	                         on os:eject it picks the panel (eject / pull out / insert)
//	stashFree       string   the stash's room, e.g. "7.4 GB" (the footer's words
//	                         are in status)
//	osDetail        string   SYSTEM landing ("os"), when swappable: size + partitions
//	ejectMsg / ejectMsgErr     os:eject: the last eject's outcome; err → red
//	ejectTitle / ejectLines[] {text}  os:eject: the panel's words for its state
//	                         (absent → the renderer's own, by cartState)
//	                         (the choice fields also carry the os:eject confirm)
//	clonePhase      string   os:clone (clone.go): "idle" | "reading" | "writing" | "growing" |
//	                         "ids" | "naming" | "checking" | "done" | "unverified" | "error" | "stuck"
//	clonePct / cloneLeft     int 0..100 of the phase / time left "m:ss" (absent = unknown);
//	                         checking at 0 → "Checking..." (the real check reports none)
//	cloneErr        string   the last job's error (red; with an image held: "Write failed: ...")
//	cloneSrcMap / cloneRamMap / cloneTgtMap   the three block maps: 154 chars
//	                         (11 x 14 cells) of " " unknown, "." empty, "d" data,
//	                         "r" read, "w" written, "*" the current cell
//	cloneSrcIn      flag     the source is in the reader (solid brick, IN marks)
//	cloneSrcCode / cloneSrcName / cloneSrcFiles / cloneSrcUsed   the source:
//	                         code, cartname, game files, used size label (only when known)
//	cloneImage      string   the image's size in RAM ("5.7 GB"); absent = no image
//	cloneTgtCode / cloneTgtName / cloneTgtKind / cloneTgtFiles / cloneTgtSize   the
//	                         card in the reader as a target; kind "retropie" | "blank" |
//	                         "other" (present = a target is in)
//	cloneRefusal    string   why that target cannot be written (red; any state with an
//	                         image held and a target in, the hint then without "OK write")
//	cloneNewName / cloneNewCode   the last clone's cartname
//	cloneDlg        string   "erase" → the erase dialog over the maps (the discard
//	                         dialogs come as the choice fields)
//	cloneConfirm    string   the number the erase dialog asks for ("142"; a wheel per digit)
//	cloneWheels / cloneWheel / cloneConfirmLen   the erase dialog's digits, the
//	                         one the cursor is on, how many
//	cloneMsg / cloneMsgErr   the last clone action's outcome ("Wrong number"; not
//	                         repeated when it is the refusal shown)
//	cloneNeedsRAM   flag     Cartridge mode: the description and "Clone needs RAM mode"
//	nest            flag     three-column view: one tower | cartridge games |
//	                         nest games (needs a canvas ≥ 640 wide)
//	nestOffline / nestLoading  flags  the nest side is unknown: the nest list
//	                         shows "nest offline" / "loading nest..." (the
//	                         depotName, lowercased, in place of nest) and the
//	                         floors drop their nest mark
//	nestIndex       int      selected item within the nest list
//	linked[]        {system, cart, saves, nest}  the floor list; each floor carries two
//	                         marks (cartridge, nest): filled = that side has the
//	                         system's games, outlined = it lacks them. saves = the
//	                         cartridge holds only save folders (outlined mark, not
//	                         greyed). A floor neither side has is greyed out.
//	games[].both / nestGames[]{name, both}  "on both sides" mark
//	nestGames[]{files, missing, members}  a set, as in games[]
//	copyActive / copyFrom / copyGame / copyDone / copyTotal / copyMsg / copyMsgErr
//	copyFile / copyFileNo / copyFiles  a set's copy: the file it is on and its
//	                         number of copyFiles (only while it runs, copyFiles > 1)
//	replaceGame / replaceCursor  the replace dialog (0 = Replace, 1 = Cancel)
//	deleteGame / deleteSide / deleteFiles / deleteCursor  the DELETE? dialog over
//	                         the list it deletes from: side "cart" | "stash" (which
//	                         list it covers; the words are deleteFrom), a
//	                         set's files besides its index (absent = a lone game),
//	                         0 = Delete, 1 = Cancel
//	deleteFrom      string   the dialog's "from the cartridge" | "from the stash", as given
//	deleteFilesText string   the dialog's files line ("and its 3 files"); absent = none
//	focus           also "nest" (nest list) | "tabs"
//	depotName       string   what the depot is called on screen: "STASH" | "NEST"
//	                         (the producer names it; empty → "NEST", older producers)
//	tabs / side     flag / "rook"|"nest"  narrow canvas (<640) with nest: a ROOK | NEST
//	                         tab row over the tower; the panel shows the side's list
//
// Keep these names in sync with modules/carter/screen-systems.go (the
// producer); a mismatch fails silently — the field just reads empty.
package fb

import (
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"strconv"
	"strings"

	qrcode "github.com/skip2/go-qrcode"

	"containerist"
)

// The screen tower is a two-group accordion (GAMES + SYSTEM) drawn as a
// fixed-height stack of layers. These describe one layer each.
const (
	towerHeight = 9 // the tower is always this many layers tall: SYSTEM expanded = GAMES tab + SYSTEM header + 7 items
	// Limit: SYSTEM holds at most towerHeight-2 (7) items. More items grow the
	// tower past towerHeight, and floorHeight no longer fits it above the footer
	// at 320 px. TestSystemTowerIsNineFloors guards today's 7.
	gamesWindow   = 7  // visible game-system slots when GAMES is expanded (= towerHeight - GAMES header - SYSTEM tab)
	towerGap      = 6  // px of background between GAMES and SYSTEM on a split tower
	headerPitch   = 9  // px per letter in a group header: 7 + 2 between bold letters
	subLineHeight = 18 // px a nest-view column header grows by for its name line
)

// floorHeight is one floor's height in px: 30 on a normal screen, smaller
// on a short one so the towerHeight floors fit between the roof and the
// footer's two lines (the cartridge state wraps onto a second line on a
// narrow canvas, and is dropped when the tower reaches it): 23 at 320 px
// high. 113 px = roof 17 + split gap 6 + the footer's 90, halved around the
// centred tower (bottom = h/2 + 4.5*floorH + 11.5 <= h - 45).
func floorHeight(screenH int) int {
	if h := (screenH - 113) / towerHeight; h < 30 {
		return h
	}
	return 30
}

const (
	kHeader = iota // a group header: GAMES (label) or SYSTEM (selectable)
	kItem          // a selectable floor (a game system or an OS sub-item)
	kMore          // a "+N more" scroll indicator
	kEmpty         // an empty, unselectable filler floor
)

// towerFloor is one navigable floor's identity + display label.
type towerFloor struct {
	ID, Label string
	Missing   bool   // linked floor neither side has (nest view), or a disabled SYSTEM item
	Marks     []bool // nest view: per side (cartridge, then nest), has the system; nil = no marks
}

// towerRow is one rendered layer of the tower.
type towerRow struct {
	kind             int
	label            string
	missing          bool   // linked floor neither side has, or a disabled item: drawn as an empty slot
	marks            []bool // presence marks (see towerFloor.Marks)
	active           bool   // the selected floor (bright yellow)
	open             bool   // active group's header (dark yellow) vs collapsed tab (grey)
	hint             int    // collapsed-tab chevron: -1 opens above, +1 opens below
	moreDir, moreCnt int
	gapAbove         bool // split tower: a towerGap of background above this row (the SYSTEM header)
}

// winSlot is one visible slot of a windowed list: either an item (by
// index) or a "+N more" indicator at a clipped edge.
type winSlot struct {
	index   int // item index, or -1 for a "+N more" indicator
	moreDir int // -1 = more above, +1 = more below
	moreCnt int
}

// windowList computes the visible slots for an n-item list with the
// selection at sel, shown through a fixed window of `win` slots: all
// items when they fit, otherwise a window centred on the selection with
// "+N more" indicators at the clipped edge(s). Shared by the tower
// (game systems) and the right panel (games / Wi-Fi) so they scroll
// identically.
func windowList(n, sel, win int) []winSlot {
	if win < 1 {
		win = 1
	}
	var out []winSlot
	if n <= win {
		for i := 0; i < n; i++ {
			out = append(out, winSlot{index: i})
		}
		return out
	}
	if sel < 0 {
		sel = 0
	}
	if sel > n-1 {
		sel = n - 1
	}
	center := win / 2
	switch {
	case sel <= center: // near top: items, then ▼
		for i := 0; i < win-1; i++ {
			out = append(out, winSlot{index: i})
		}
		out = append(out, winSlot{index: -1, moreDir: 1, moreCnt: n - (win - 1)})
	case sel >= n-1-center: // near bottom: ▲, then items
		out = append(out, winSlot{index: -1, moreDir: -1, moreCnt: n - (win - 1)})
		for i := n - (win - 1); i < n; i++ {
			out = append(out, winSlot{index: i})
		}
	default: // middle: ▲, items centred on the selection, ▼
		mid := win - 2
		s0 := sel - (mid-1)/2
		out = append(out, winSlot{index: -1, moreDir: -1, moreCnt: s0})
		for i := s0; i < s0+mid; i++ {
			out = append(out, winSlot{index: i})
		}
		out = append(out, winSlot{index: -1, moreDir: 1, moreCnt: n - (s0 + mid)})
	}
	return out
}

// drawTri draws a small filled triangle centred at cx (dir: -1 up, +1 down).
func (r *Renderer) drawTri(img *image.RGBA, cx, y, dir int, c color.Color) {
	for i := 0; i < 4; i++ {
		hw := 3 - i // down: widest at top
		if dir < 0 {
			hw = i // up: widest at bottom
		}
		draw.Draw(img, image.Rect(cx-hw, y+i, cx+hw+1, y+i+1), &image.Uniform{c}, image.Point{}, draw.Src)
	}
}

// buildTowerRows computes the fixed-height (towerHeight) accordion layers
// for the screen, given the selection and the two groups' floors. Pure —
// no drawing — so it is unit-tested (fb_test.go). The OS group is the
// "os" root floor (the SYSTEM landing) plus the "os:"-prefixed osItems.
//
// GAMES expanded: GAMES header, the systems in a fixed gamesWindow-slot
// window (scrolling when long, empty-padded when short), then the
// collapsed SYSTEM tab pinned at the bottom. SYSTEM expanded: collapsed
// GAMES tab on top, the (selectable) SYSTEM header, its sub-items, then
// empty floors to the fixed height. At most towerHeight-2 (7) items: more grow
// the tower, which floorHeight no longer fits above the footer at 320 px.
//
// split (a backend that can swap cartridges): the SYSTEM header carries
// gapAbove, so drawTower draws GAMES and SYSTEM as two separate blocks —
// the cartridge apart from the machine that reads it.
func buildTowerRows(selected, gamesLabel string, systems, osItems []towerFloor, split bool) []towerRow {
	// Home (the seam): the cartridge is shut — GAMES tab on top, SYSTEM tab
	// at the bottom, an empty face between (the explore prompt is drawn
	// over it). ↑ opens GAMES, ↓ opens SYSTEM.
	if selected == "home" {
		rows := []towerRow{{kind: kHeader, label: gamesLabel, hint: -1}}
		for len(rows) < towerHeight-1 {
			rows = append(rows, towerRow{kind: kEmpty})
		}
		return append(rows, towerRow{kind: kHeader, label: "SYSTEM", hint: 1, gapAbove: split})
	}

	osMode := selected == "os" || strings.HasPrefix(selected, "os:")
	var rows []towerRow
	if !osMode {
		rows = append(rows, towerRow{kind: kHeader, label: gamesLabel, open: true})

		n := len(systems)
		sel := 0
		for i, s := range systems {
			if s.ID == selected {
				sel = i
				break
			}
		}
		sysRow := func(i int) towerRow {
			return towerRow{kind: kItem, label: strings.ToUpper(systems[i].Label), active: systems[i].ID == selected, missing: systems[i].Missing, marks: systems[i].Marks}
		}
		win := make([]towerRow, 0, gamesWindow)
		for _, sl := range windowList(n, sel, gamesWindow) {
			if sl.index < 0 {
				win = append(win, towerRow{kind: kMore, moreDir: sl.moreDir, moreCnt: sl.moreCnt})
			} else {
				win = append(win, sysRow(sl.index))
			}
		}
		for len(win) < gamesWindow { // short cartridge → empty slots
			win = append(win, towerRow{kind: kEmpty})
		}
		rows = append(rows, win...)
		// Scent: SYSTEM is the bottom floor so it's discoverable from here
		// (↓ passes through home — the closed cartridge — on the way).
		rows = append(rows, towerRow{kind: kHeader, label: "SYSTEM", hint: 1, gapAbove: split})
	} else {
		// Scent: GAMES stays the top floor (↑ passes through home).
		rows = append(rows, towerRow{kind: kHeader, label: gamesLabel, hint: -1})
		rows = append(rows, towerRow{kind: kHeader, label: "SYSTEM", open: true, active: selected == "os", gapAbove: split})
		for _, it := range osItems {
			rows = append(rows, towerRow{kind: kItem, label: strings.ToUpper(it.Label), active: it.ID == selected, missing: it.Missing})
		}
		for len(rows) < towerHeight {
			rows = append(rows, towerRow{kind: kEmpty})
		}
	}
	return rows
}

// labelSystem names the SYSTEM header with the producer's systemLabel (as
// given; absent → "SYSTEM"). It is every header after the first row (the
// GAMES header or tab).
func labelSystem(rows []towerRow, b containerist.Block) []towerRow {
	label := readStringField(b.Fields, "systemLabel")
	if label == "" {
		return rows
	}
	for i := 1; i < len(rows); i++ {
		if rows[i].kind == kHeader {
			rows[i].label = label
		}
	}
	return rows
}

// drawScreenSystems renders the "cartridge tower" screen: systems as
// stacked floors of the cartridge (selected one highlighted) on the
// left, and the selected system's games in a side panel on the right.
func (r *Renderer) drawScreenSystems(img *image.RGBA, b containerist.Block, top int) int {
	f, _ := b.Fields.(map[string]any)
	if readStringField(b.Fields, "nest") != "" && r.Width >= 640 {
		return r.drawNestScreen(img, b, top)
	}
	selected := readStringField(b.Fields, "selected")
	// Focus: "left" = the tower, "right" = the panel list. panelIndex is
	// the selected item within the right panel.
	focusRight := readStringField(b.Fields, "focus") == "right"
	panelIndex := readIntField(b.Fields, "panelIndex")
	// A laptop counts as connected via an active carter-rich browser or an
	// associated AP station. Used by the footer and the home panel.
	connected := readStringField(b.Fields, "clientConnected") != "" || readIntField(b.Fields, "hotspotClients") > 0
	muted := color.RGBA{0x88, 0x88, 0x88, 0xff}
	line := color.RGBA{0x2d, 0x2d, 0x35, 0xff}

	asSlice := func(v any) []any { s, _ := v.([]any); return s }
	mstr := func(v any, k string) string {
		m, _ := v.(map[string]any)
		s, _ := m[k].(string)
		return s
	}
	strSlice := func(arr []any, key string) []string {
		out := make([]string, 0, len(arr))
		for _, v := range arr {
			out = append(out, mstr(v, key))
		}
		return out
	}
	depot := depotLabel(b)
	// The tower layers (pure layout logic, unit-tested in fb_test.go).
	gamesLabel := strings.ToUpper(readStringField(b.Fields, "name"))
	if gamesLabel == "" {
		gamesLabel = "GAMES"
	}
	// ROOK | NEST tabs (narrow canvas, nest configured): a tab row above the
	// tower; on game floors the tower is the linked floor list of the side.
	tabs := readStringField(b.Fields, "tabs") != "" && r.Width < 640
	nestSide := tabs && readStringField(b.Fields, "side") == "nest"
	nestData := tabs && readStringField(b.Fields, "nest") != ""
	var systems []towerFloor
	if nestData {
		systems = linkedFloors(b)
		if nestSide {
			gamesLabel = depot
		}
	} else {
		for _, s := range asSlice(f["systems"]) {
			name := mstr(s, "system")
			systems = append(systems, towerFloor{ID: name, Label: name})
		}
	}
	var osItems []towerFloor
	for _, it := range asSlice(f["osItems"]) {
		osItems = append(osItems, towerFloor{ID: mstr(it, "id"), Label: mstr(it, "label"), Missing: mstr(it, "disabled") != ""})
	}
	split := readStringField(b.Fields, "split") != ""
	rows := labelSystem(buildTowerRows(selected, gamesLabel, systems, osItems, split), b)

	tx := 20
	floorH := floorHeight(r.Height)
	mo := readMotion(b)
	geom := towerGeom{tx: tx, tw: 150, floorH: floorH, depth: 34, nudgeX: mo.towerDX, nudgeY: mo.towerDY}
	const tabH = 20
	if tabs {
		geom.dy = tabH // room for the tab row between the roof and the top edge
	}
	focusTabs := tabs && readStringField(b.Fields, "focus") == "tabs"
	towerTop, towerBot := r.drawTower(img, rows, geom, focusRight || focusTabs, muted, line)
	fr := tx + 150
	roof := towerTop - geom.depth/2 // the roof's top; the tab row sits above it, the tower shifted down by tabH
	if tabs {
		roof -= tabH + 2 // the tab row's top
	}
	r.drawCartName(img, b, tx, 150/7, roof)
	if tabs {
		side := "rook"
		if nestSide {
			side = "nest"
		}
		r.drawTabs(img, tx, 150, towerTop-geom.depth/2-tabH-2, tabH, side, depot, focusTabs, muted)
	}

	// Home: the explore prompt on the cartridge's (empty) face.
	if selected == "home" {
		lines := []string{"press up/down", "to explore", "cartridge"}
		midBot := towerBot - floorH // the SYSTEM tab's top (and the gap's, when split)
		if split {
			midBot -= towerGap
		}
		midY := (towerTop + floorH + midBot) / 2 // centre of the empty middle
		lineH := 20
		startY := midY - lineH + 4
		cx := (tx + fr) / 2
		for i, ln := range lines {
			r.drawText(img, ln, cx-len(ln)*7/2, startY+i*lineH, muted)
		}
	}

	// ── right: panel for the selected floor ────────────────────────
	// Anchored high (just under the title breadcrumb), independent of the
	// now-centred tower, so the list keeps its full odd row count (a
	// scrolled selection always sits dead-centre — see drawPanelList).
	px := 244
	panelTop := top - 12
	hintRow := false // the panel draws its key hint on the footer line (from px on)
	// The footer wraps a part into the panel column at narrow widths: the
	// panel's status line then sits a line higher (listNote.lift).
	lift := 0
	if r.drawWifiFooter(nil, b, tx, r.Width-12, px, towerBot, muted) {
		lift = 16
	}
	// An open dialog is drawn on its own layer, over this screen dimmed.
	var layer *image.RGBA
	if dialogFields(b) {
		layer = r.newLayer()
		if !r.drawScreenDialog(layer, b, selected, tabs, nestData, px, panelTop, muted, line, mo) {
			layer = nil
		}
	}
	hintRow = layer != nil
	switch {
	case selected == "os":
		r.drawSystemPanel(img, b, px, panelTop, muted, line)
	case selected == "home" && connected:
		// A laptop is already connected — the join QR has done its job;
		// just confirm it (minimal). The explicit "Hotspot connect" floor
		// still always shows the full join screen.
		r.drawConnectedPanel(img, b, px, panelTop, muted, line)
	case selected == "home", selected == "os:connect":
		r.drawConnectPanel(img, b, px, panelTop, muted, line)
	case selected == "os:clone":
		hintRow = r.drawClonePanel(img, b, px, panelTop, muted, line) || hintRow
	case selected == "os:extras":
		note := listNote{text: readStringField(b.Fields, "restartMsg"), err: readStringField(b.Fields, "restartMsg") != ""}
		switch readStringField(b.Fields, "restarting") {
		case "":
		case "ram":
			note = listNote{text: "Restarting in RAM mode..."}
		default:
			note = listNote{text: "Restarting in cartridge mode..."}
		}
		r.drawPanelList(img, orStr(readStringField(b.Fields, "panelTitle"), "EXTRAS"), strSlice(asSlice(f["extras"]), "name"), panelIndex, focusRight, px, r.Width-12, panelTop, muted, line, note.lifted(lift).moved(mo))
	case selected == "os:poweroff":
		r.drawPowerPanel(img, b, readStringField(b.Fields, "poweringOff") != "", readStringField(b.Fields, "rebooting") != "", readStringField(b.Fields, "canReboot") != "", readStringField(b.Fields, "powerMsg"), mo.lineDY, px, panelTop, muted)
	case selected == "os:eject":
		r.drawEjectPanel(img, b, readStringField(b.Fields, "cartState"), readStringField(b.Fields, "ejectMsg"), readStringField(b.Fields, "ejectMsgErr") != "", readStringField(b.Fields, "cartName"), mo.lineDY, px, panelTop, muted)
	case selected == "os:nest":
		note := listNote{text: readStringField(b.Fields, "nestMsg"), err: readStringField(b.Fields, "nestMsgErr") != "",
			awayText: orStr(readStringField(b.Fields, "nestAwayText"), "not found"), currentTag: readStringField(b.Fields, "nestConnectedText"), emptyText: readStringField(b.Fields, "emptyText")}
		// Clip names so " *" plus the longest suffix (" - connected" / "  not found")
		// still fits the panel. The current tag follows the row, not the name:
		// two nests may share a name.
		nameMax := (r.Width-12-px)/7 - 14
		names := strSlice(asSlice(f["nests"]), "name")
		for i := range names {
			names[i] = clipText(names[i], nameMax)
		}
		for _, n := range asSlice(f["nests"]) {
			note.saved = append(note.saved, fieldSet(n, "saved"))
			note.away = append(note.away, fieldSet(n, "away"))
			note.currentAt = append(note.currentAt, fieldSet(n, "current"))
			note.currentText = append(note.currentText, readStringField(n, "currentText"))
		}
		r.drawPanelList(img, orStr(readStringField(b.Fields, "panelTitle"), "NEST"), names, panelIndex, focusRight, px, r.Width-12, panelTop, muted, line, note.lifted(lift).moved(mo))
	case selected == "os:wifi":
		note := listNote{text: readStringField(b.Fields, "wifiMsg"), err: readStringField(b.Fields, "wifiMsgErr") != "",
			awayText: readStringField(b.Fields, "wifiAwayText"), currentTag: readStringField(b.Fields, "wifiConnectedText"), emptyText: readStringField(b.Fields, "emptyText")}
		for _, n := range asSlice(f["networks"]) {
			note.saved = append(note.saved, fieldSet(n, "saved"))
			note.away = append(note.away, fieldSet(n, "away"))
		}
		if readStringField(b.Fields, "connected") != "" {
			note.current = readStringField(b.Fields, "ssid") // tagged "connected" in the list
		}
		r.drawPanelList(img, orStr(readStringField(b.Fields, "panelTitle"), "WI-FI"), strSlice(asSlice(f["networks"]), "ssid"), panelIndex, focusRight, px, r.Width-12, panelTop, muted, line, note.lifted(lift).moved(mo))
	case nestData && selected != "":
		// tabs on a game floor: the current side's list in the one panel
		note := listNote{clip: true}
		list, index, side := asSlice(f["games"]), panelIndex, "cart"
		if nestSide {
			list, index, side = asSlice(f["nestGames"]), readIntField(b.Fields, "nestIndex"), "nest"
		}
		items, members := gameRows(list, &note, true)
		n0 := len(items)
		items = unfold(items, &note, members, index, focusRight)
		note = note.outcome(mo, side, list, len(items)-n0, index)
		pr := r.Width - 12
		applyCopyStatus(b, &note, (pr-px)/7)
		note.failed(mo)
		offline, loading := readStringField(b.Fields, "nestOffline") != "", readStringField(b.Fields, "nestLoading") != ""
		switch {
		case nestSide && (offline || loading):
			word := strings.ToLower(depotLabel(b))
			msg := word + " offline"
			if loading {
				msg = "loading " + word + "..."
			}
			r.drawText(img, msg, px+(pr-px-len(msg)*7)/2, r.Height/2, muted)
		default:
			r.drawPanelList(img, strings.ToUpper(selected), items, index, focusRight, px, pr, panelTop, muted, line, note.lifted(lift).moved(mo))
		}
	default: // a game system
		note := listNote{clip: true}
		games := asSlice(f["games"])
		items, members := gameRows(games, &note, false)
		n0 := len(items)
		items = unfold(items, &note, members, panelIndex, focusRight)
		note = note.outcome(mo, "cart", games, len(items)-n0, panelIndex)
		pr := r.Width - 12
		applyCopyStatus(b, &note, (pr-px)/7) // no depot: only a delete's outcome
		r.drawPanelList(img, strings.ToUpper(selected), items, panelIndex, focusRight, px, pr, panelTop, muted, line, note.lifted(lift).moved(mo))
	}
	footerRight := r.Width - 12
	if hintRow {
		footerRight = px - 14
	}
	r.drawWifiFooter(img, b, tx, footerRight, px, towerBot, muted)
	if layer != nil {
		r.overlayDialog(img, layer, px-dialogPad, r.Width-12+dialogPad, panelTop, mo)
	}
	return r.Height
}

// dialogFields reports whether the block carries an open dialog; the floor
// decides whether it shows (drawScreenDialog).
func dialogFields(b containerist.Block) bool {
	f, _ := b.Fields.(map[string]any)
	if cb, _ := f["choiceButtons"].([]any); len(cb) > 0 {
		return true
	}
	for _, k := range []string{"entry", "disconnectSsid", "knownSsid", "replaceGame", "deleteGame"} {
		if readStringField(b.Fields, k) != "" {
			return true
		}
	}
	return false
}

// drawScreenDialog draws the classic screen's open dialog on img, a layer
// (overlayDialog puts it over the screen); false when the selected floor
// shows none.
func (r *Renderer) drawScreenDialog(img *image.RGBA, b containerist.Block, selected string, tabs, nestData bool, px, panelTop int, muted, line color.Color, mo motion) bool {
	f, _ := b.Fields.(map[string]any)
	asSlice := func(v any) []any { s, _ := v.([]any); return s }
	var labels []string
	for _, v := range asSlice(f["choiceButtons"]) {
		labels = append(labels, fieldStr(v, "label"))
	}
	game := selected != "" && selected != "os" && selected != "home" && !strings.HasPrefix(selected, "os:")
	pr := r.Width - 12
	switch {
	case readStringField(b.Fields, "entry") != "" && (selected == "os:nest" || selected == "os:wifi"):
		r.drawKeyboardPanel(img, b, keyRows(asSlice(f["keys"])), px, panelTop, muted, line)
	case len(labels) > 0 && (selected == "os:clone" || selected == "os:extras" || selected == "os:poweroff" || selected == "os:eject" || selected == "os:nest"):
		r.drawChoicePanel(img, readStringField(b.Fields, "choiceTitle"), readStringField(b.Fields, "choiceSubject"), readStringField(b.Fields, "choiceTag"), readStringField(b.Fields, "choiceText"), labels, readIntField(b.Fields, "choiceCursor"), choiceHint(tabs), px, panelTop, muted, line, mo)
	case selected == "os:wifi" && readStringField(b.Fields, "disconnectSsid") != "":
		r.drawDisconnectPanel(img, b, readStringField(b.Fields, "disconnectSsid"), readStringField(b.Fields, "hotspotSsid"), readIntField(b.Fields, "disconnectCursor"), choiceHint(tabs), px, panelTop, muted, line)
	case selected == "os:wifi" && readStringField(b.Fields, "knownSsid") != "":
		r.drawKnownPanel(img, b, readStringField(b.Fields, "knownSsid"), readIntField(b.Fields, "knownCursor"), choiceHint(tabs), px, panelTop, muted, line)
	case game && nestData && readStringField(b.Fields, "replaceGame") != "":
		r.drawReplacePanel(img, readStringField(b.Fields, "replaceGame"), readIntField(b.Fields, "replaceCursor"), px, pr, panelTop, muted, line, mo)
	case game && readStringField(b.Fields, "deleteGame") != "":
		r.drawDeleteFields(img, b, px, pr, panelTop, muted, line)
	default:
		return false
	}
	return true
}

// linkedFloors reads the nest view's linked floor list. Each floor carries
// its presence marks: cartridge, then nest — only the cartridge's while the
// nest side is unknown (offline / loading). A floor is greyed (Missing) only
// when no known side has it.
func linkedFloors(b containerist.Block) []towerFloor {
	f, _ := b.Fields.(map[string]any)
	linked, _ := f["linked"].([]any)
	nestKnown := readStringField(b.Fields, "nestOffline") == "" && readStringField(b.Fields, "nestLoading") == ""
	var out []towerFloor
	for _, s := range linked {
		name, cart, nst := fieldStr(s, "system"), fieldSet(s, "cart"), fieldSet(s, "nest")
		saves := fieldSet(s, "saves") // the cartridge holds only saves: an empty mark, but there
		marks := []bool{cart}
		if nestKnown {
			marks = append(marks, nst)
		}
		out = append(out, towerFloor{ID: name, Label: name, Missing: !cart && !saves && !(nestKnown && nst), Marks: marks})
	}
	return out
}

// fieldStr reads key k of the map v as a string ("" when absent).
func fieldStr(v any, k string) string {
	m, _ := v.(map[string]any)
	s, _ := m[k].(string)
	return s
}

// drawNestScreen renders the three-column view: one tower (the normal
// screen's geometry, its floors marked cartridge / nest), the cartridge's
// games, and nest's games. The tower is the linked floor list (spec
// decision 8).
func (r *Renderer) drawNestScreen(img *image.RGBA, b containerist.Block, top int) int {
	depot := depotLabel(b)
	f, _ := b.Fields.(map[string]any)
	selected := readStringField(b.Fields, "selected")
	focus := readStringField(b.Fields, "focus")
	muted := color.RGBA{0x88, 0x88, 0x88, 0xff}
	line := color.RGBA{0x2d, 0x2d, 0x35, 0xff}
	asSlice := func(v any) []any { s, _ := v.([]any); return s }

	// The tower sits where the normal screen has it; the footer keeps the
	// nest view's margin.
	const tx, tw, depth, margin, gutter = 20, 150, 34, 12, 8
	floorH := floorHeight(r.Height)
	gamesLabel := strings.ToUpper(readStringField(b.Fields, "name"))
	if gamesLabel == "" {
		gamesLabel = "GAMES"
	}
	rows := labelSystem(buildTowerRows(selected, gamesLabel, linkedFloors(b), nil, false), b)
	offline := readStringField(b.Fields, "nestOffline") != ""
	loading := readStringField(b.Fields, "nestLoading") != ""

	mo := readMotion(b)
	_, towerBot := r.drawTower(img, rows, towerGeom{tx: tx, tw: tw, floorH: floorH, depth: depth, nudgeX: mo.towerDX, nudgeY: mo.towerDY}, focus != "left", muted, line)
	// The cartridge's name heads the CARTRIDGE column here (one line under
	// the source), not the strip above the tower.

	// The two lists share the width right of the tower evenly.
	panelTop := top - 12
	c2x, c3r := tx+tw+depth+14, r.Width-margin
	mid := (c2x + c3r) / 2
	c2r, c3x := mid-gutter, mid+gutter
	title := strings.ToUpper(selected)

	cartNote := listNote{clip: true, source: "CARTRIDGE", sourceOn: focus == "left" || focus == "right"}
	nestNote := listNote{clip: true, source: depot, sourceOn: focus == "nest"}
	if name := readStringField(b.Fields, "cartName"); name != "" {
		if ln := cartNameLines(name, readStringField(b.Fields, "cartCode"), (c2r-c2x)/7, 1); len(ln) == 1 {
			cartNote.sub = ln[0]
		}
		cartNote.subLine, nestNote.subLine = true, true // both lists start on the same row
	}
	cartRaw, nestRaw := asSlice(f["games"]), asSlice(f["nestGames"])
	cartItems, cartMembers := gameRows(cartRaw, &cartNote, true)
	n0 := len(cartItems)
	cartItems = unfold(cartItems, &cartNote, cartMembers, readIntField(b.Fields, "panelIndex"), focus == "right")
	cartNote = cartNote.outcome(mo, "cart", cartRaw, len(cartItems)-n0, readIntField(b.Fields, "panelIndex"))
	nestItems, nestMembers := gameRows(nestRaw, &nestNote, true)
	n0 = len(nestItems)
	nestItems = unfold(nestItems, &nestNote, nestMembers, readIntField(b.Fields, "nestIndex"), focus == "nest")
	nestNote = nestNote.outcome(mo, "nest", nestRaw, len(nestItems)-n0, readIntField(b.Fields, "nestIndex"))

	// Copy progress / outcome goes on the TARGET column.
	target, cells := &nestNote, (c3r-c3x)/7
	if readStringField(b.Fields, "copyFrom") == "nest" {
		target, cells = &cartNote, (c2r-c2x)/7
	}
	applyCopyStatus(b, target, cells)
	target.failed(mo)

	deleting := readStringField(b.Fields, "deleteGame") != ""
	stashDelete := deleting && readStringField(b.Fields, "deleteSide") == "stash"
	// An open dialog is drawn on its own layer, over this screen dimmed: the
	// cartridge column's, or the nest column's for a stash delete.
	var layer *image.RGBA
	lx0, lx1 := c2x, c2r
	if dialogFields(b) {
		layer = r.newLayer()
		switch rg := readStringField(b.Fields, "replaceGame"); {
		case rg != "":
			r.drawReplacePanel(layer, rg, readIntField(b.Fields, "replaceCursor"), c2x, c2r, panelTop, muted, line, mo)
		case stashDelete:
			r.drawDeleteFields(layer, b, c3x, c3r, panelTop, muted, line)
			lx0, lx1 = c3x, c3r
		case deleting:
			r.drawDeleteFields(layer, b, c2x, c2r, panelTop, muted, line)
		default:
			layer = nil
		}
	}
	r.drawPanelList(img, title, cartItems, readIntField(b.Fields, "panelIndex"), focus == "right", c2x, c2r, panelTop, muted, line, cartNote.moved(mo))
	if offline || loading {
		// the message replaces the nest list, centred in column 3
		word := strings.ToLower(depot)
		msg := word + " offline"
		if loading {
			msg = "loading " + word + "..."
		}
		var sc color.Color = muted
		if nestNote.sourceOn {
			sc = r.Accent
		}
		r.drawTextLarge(img, depot, c3x, panelTop, sc)
		draw.Draw(img, image.Rect(c3x, panelTop+6, c3r, panelTop+8), &image.Uniform{sc}, image.Point{}, draw.Src)
		r.drawText(img, msg, c3x+(c3r-c3x-len(msg)*7)/2, r.Height/2, muted)
	} else {
		r.drawPanelList(img, title, nestItems, readIntField(b.Fields, "nestIndex"), focus == "nest", c3x, c3r, panelTop, muted, line, nestNote.moved(mo))
	}

	r.drawWifiFooter(img, b, margin, r.Width-12, margin, towerBot, muted)
	if layer != nil {
		r.overlayDialog(img, layer, lx0-dialogPad, lx1+dialogPad, panelTop-14, mo) // over the column's source line too
	}
	return r.Height
}

// hdrFront is the tower's dark yellow: the active group header and the parked
// (unfocused) selected floor. The active tab shares it when focus is elsewhere.
var hdrFront = color.RGBA{0xae, 0x95, 0x00, 0xff}

// choiceHint is the dialog key hint; the tab layout's 226px panel needs a
// shorter one. Everything else keeps the long text.
func choiceHint(tabs bool) string {
	if tabs {
		return "<-/-> choose  A ok  B cancel"
	}
	return "<- -> choose  A/Enter confirm  B cancel"
}

// applyCopyStatus puts the copy progress line (or the last outcome) on note;
// cells is the column's width in font cells.
func applyCopyStatus(b containerist.Block, note *listNote, cells int) {
	if readStringField(b.Fields, "copyActive") != "" {
		done, total := readIntField(b.Fields, "copyDone"), readIntField(b.Fields, "copyTotal")
		if total > 0 {
			note.frac = float64(done) / float64(total)
		}
		note.text = copyLine(b, cells)
		note.bar = true
	} else if msg := readStringField(b.Fields, "copyMsg"); msg != "" {
		note.text, note.err = msg, readStringField(b.Fields, "copyMsgErr") != ""
	}
	note.textName = readStringField(b.Fields, "copyGame")
}

// copyLine is the running copy's status text. A set names the file it is
// on and its number; the percent is of all the copy's bytes either way, so
// it never drops back between files. A set's line fits cells: the count and
// percent stay whole and the name loses its middle, keeping most of its end:
// the track tells the files apart, the start is the set row's name. A
// one-file line is clipped by the panel, as before.
func copyLine(b containerist.Block, cells int) string {
	done, total := readIntField(b.Fields, "copyDone"), readIntField(b.Fields, "copyTotal")
	pct := 0
	if total > 0 {
		pct = done * 100 / total
	}
	if n := readIntField(b.Fields, "copyFiles"); n > 1 {
		head, tail := fmt.Sprintf("copying %d/%d ", readIntField(b.Fields, "copyFileNo"), n), fmt.Sprintf(" %d%%", pct)
		return head + clipKeepEnd(readStringField(b.Fields, "copyFile"), cells-len(head)-len(tail)) + tail
	}
	return fmt.Sprintf("copying %s %d%%", readStringField(b.Fields, "copyGame"), pct)
}

// depotLabel is what the depot is called on screen: the producer's word
// (depotName), NEST for older producers that don't send it.
func depotLabel(b containerist.Block) string {
	if d := strings.ToUpper(readStringField(b.Fields, "depotName")); d != "" {
		return d
	}
	return "NEST"
}

// drawTabs draws the ROOK | NEST tab row over a tower front [tx, tx+tw): the
// active side like an active floor (accent fill, dark text), the other muted.
// With focus on the tabs the active one also gets a 2px foreground outline.
func (r *Renderer) drawTabs(img *image.RGBA, tx, tw, y, h int, side, depot string, focused bool, muted color.Color) {
	fill := func(x0, y0, x1, y1 int, c color.Color) {
		draw.Draw(img, image.Rect(x0, y0, x1, y1), &image.Uniform{c}, image.Point{}, draw.Src)
	}
	idle := color.RGBA{0x18, 0x18, 0x1e, 0xff} // same as a collapsed tower tab
	half := tw / 2
	for i, label := range []string{"ROOK", depot} {
		x0 := tx + i*half
		x1 := x0 + half - 2
		if i == 1 {
			x1 = tx + tw
		}
		active := (i == 0) == (side != "nest")
		bg, fg := color.Color(idle), muted
		if active {
			bg, fg = hdrFront, r.OnAccent // parked, like the tower's unfocused selection
			if focused {
				bg = r.Accent
			}
		}
		if active && focused {
			// 2px foreground outline, then a 1px background gap, then the fill:
			// the gap keeps the outline readable against a light accent.
			fill(x0, y, x1, y+h, r.Foreground)
			fill(x0+2, y+2, x1-2, y+h-2, r.Background)
			fill(x0+3, y+3, x1-3, y+h-3, bg)
		} else {
			fill(x0, y, x1, y+h, bg)
		}
		r.drawText(img, label, x0+(x1-x0-len(label)*7)/2, y+h-6, fg)
	}
}

// drawReplacePanel asks whether to replace a cartridge game with nest's
// differing copy: [Replace] [Cancel], the cursor's button in yellow.
func (r *Renderer) drawReplacePanel(img *image.RGBA, game string, cursor, px, pr, panelTop int, muted, line color.Color, mo motion) {
	r.drawTextLarge(img, "REPLACE?", px, panelTop+18, r.Accent)
	hline(img, px, pr, panelTop+27, r.Foreground)
	cols := (pr - px) / 7
	y := panelTop + 52
	r.drawText(img, clipMiddle(game, cols), px, y, r.Foreground)
	r.drawText(img, "is on the cartridge", px, y+22, muted)
	r.drawText(img, "with another size.", px, y+44, muted)
	by := y + 80
	for i, label := range []string{"Replace", "Cancel"} {
		bx := px + i*76 // two 70px buttons fit a 152px column
		bg, fg := line, r.Foreground
		if i == cursor {
			bg, fg = r.Accent, r.OnAccent
		}
		r.drawButton(img, image.Rect(bx, by-14, bx+70, by+8), label, (70-len(label)*7)/2, 16, bg, fg, i == cursor, mo)
	}
}

// drawDeleteFields draws the DELETE? dialog from the block's delete fields.
func (r *Renderer) drawDeleteFields(img *image.RGBA, b containerist.Block, px, pr, panelTop int, muted, line color.Color) {
	r.drawDeletePanel(img, readStringField(b.Fields, "deleteGame"), readStringField(b.Fields, "deleteFrom"), readStringField(b.Fields, "deleteFilesText"), readIntField(b.Fields, "deleteCursor"), px, pr, panelTop, muted, line, readMotion(b))
}

// drawDeletePanel asks before deleting a game from the cartridge or the
// stash, drawn like drawReplacePanel: the game, where from, a set's other
// files (the producer's words; no line when empty), then [Delete] [Cancel],
// the cursor's button in yellow.
func (r *Renderer) drawDeletePanel(img *image.RGBA, game, from, filesText string, cursor, px, pr, panelTop int, muted, line color.Color, mo motion) {
	r.drawTextLarge(img, "DELETE?", px, panelTop+18, r.Accent)
	hline(img, px, pr, panelTop+27, r.Foreground)
	cols := (pr - px) / 7
	y := panelTop + 52
	r.drawText(img, clipMiddle(game, cols), px, y, r.Foreground)
	r.drawText(img, from, px, y+22, muted)
	if filesText != "" {
		r.drawText(img, filesText, px, y+44, muted)
	}
	by := y + 80
	for i, label := range []string{"Delete", "Cancel"} {
		bx := px + i*76 // two 70px buttons fit a 152px column
		bg, fg := line, r.Foreground
		if i == cursor {
			bg, fg = r.Accent, r.OnAccent
		}
		r.drawButton(img, image.Rect(bx, by-14, bx+70, by+8), label, (70-len(label)*7)/2, 16, bg, fg, i == cursor, mo)
	}
}

// towerGeom places a tower: front rectangle at [tx, tx+tw), floorH per
// layer, a side plane `depth` wide sheared 2:1 on its right.
type towerGeom struct {
	tx, tw, floorH, depth int
	dy                    int // shift the whole tower down (room for the tab row)
	nudgeX, nudgeY        int // px the selected floor sits off its place (motion)
}

// Presence marks (nest view): small squares just left of the chevron,
// cartridge first. markX is the cartridge mark's offset left of the front's
// right edge; the chevron sits at fr-16.
const (
	markSize = 6
	markGap  = 4
	markX    = 36 // fr-36: cartridge mark; fr-26: nest mark; ends fr-20
	markDY   = 12 // from the floor's top: centred on the label's capitals
)

// drawTower draws the cartridge as an isometric tower: front rectangle + a
// side plane sheared up 2:1 (depth) + a top face (roof). It is top-anchored
// from a fixed roof so the GAMES header stays put across an accordion
// switch (see cartridge.svg), and vertically centred in the screen. parked
// dims the selected floor (focus is elsewhere). Returns the front's top and
// bottom y.
func (r *Renderer) drawTower(img *image.RGBA, rows []towerRow, g towerGeom, parked bool, muted, line color.Color) (towerTop, towerBot int) {
	tx, tw, floorH, depth := g.tx, g.tw, g.floorH, g.depth // side-face rise = depth/2
	fr := tx + tw

	selSide := color.RGBA{0xae, 0x95, 0x00, 0xff}    // selected item's shaded side
	darkSide := color.RGBA{0x06, 0x06, 0x08, 0xff}   // shaded side of a dark floor
	panelFront := color.RGBA{0x18, 0x18, 0x1e, 0xff} // collapsed-tab front
	panelSide := color.RGBA{0x10, 0x10, 0x14, 0xff}  // collapsed-tab shaded side
	panelTopC := color.RGBA{0x24, 0x24, 0x2c, 0xff}  // roof (lit top)
	hdrSide := color.RGBA{0x6e, 0x5e, 0x00, 0xff}    // its shaded side

	fill := func(x0, y0, x1, y1 int, c color.Color) {
		draw.Draw(img, image.Rect(x0, y0, x1, y1), &image.Uniform{c}, image.Point{}, draw.Src)
	}
	lhline := func(x0, x1, yy int, c color.Color) { fill(x0, yy, x1, yy+1, c) }
	tri := func(cx, y, dir int, c color.Color) { r.drawTri(img, cx, y, dir, c) }

	// Vertically centre the tower in the screen. Its visual extent runs
	// from the roof's top (depth/2 above the front) to the front bottom;
	// centring that bounding box sits the front a touch low, balancing the
	// roof's weight up top.
	// A split tower (a row with gapAbove) is two blocks: every row from
	// the first gapAbove one on sits towerGap lower, with background
	// between.
	gapAt, gap := len(rows), 0
	for j, rw := range rows {
		if rw.gapAbove {
			gapAt, gap = j, towerGap
			break
		}
	}
	rowY := func(j int) int {
		if j >= gapAt {
			return towerTop + j*floorH + gap
		}
		return towerTop + j*floorH
	}
	boundingH := len(rows)*floorH + gap + depth/2
	towerTop = (r.Height-boundingH)/2 + depth/2 + g.dy
	towerBot = towerTop + len(rows)*floorH + gap
	// blocks: the front's [top, bottom) of each prism (one, or two when split)
	blocks := [][2]int{{towerTop, towerBot}}
	if gap > 0 {
		blocks = [][2]int{{towerTop, rowY(gapAt) - gap}, {rowY(gapAt), towerBot}}
	}

	sx := func(x, i int) int { return x + i } // the i-th column of a receding edge from x
	sideX := fr                               // the side plane starts at the front's right edge
	// sideBand fills the side parallelogram for a front band [yA,yB).
	sideBand := func(yA, yB int, c color.Color) {
		for i := 0; i <= depth; i++ {
			s := i / 2
			x := sx(sideX, i)
			fill(x, yA-s, x+1, yB-s, c)
		}
	}
	// diagFrom draws a 2px receding edge/groove up (2:1) from (x,y).
	diagFrom := func(x, y int, c color.Color) {
		for i := 0; i <= depth; i++ {
			s := i / 2
			x2 := sx(x, i)
			fill(x2, y-s, x2+1, y-s+2, c)
		}
	}
	// roof fills the top face: the front-top edge sheared up.
	roof := func(y int, c color.Color) {
		for i := 0; i <= depth; i++ {
			s := i / 2
			fill(sx(tx, i), y-s, sx(fr, i), y-s+2, c)
		}
	}

	rowSide := func(rw towerRow) color.Color {
		switch {
		case rw.kind == kItem && rw.missing:
			return darkSide // neither side has the floor: never lit, even when selected
		case rw.active && parked:
			return hdrSide // parked selection (focus is elsewhere)
		case rw.active:
			return selSide
		case rw.kind == kHeader && rw.open:
			return hdrSide
		case rw.kind == kHeader:
			return panelSide
		default:
			return darkSide
		}
	}

	// The selected floor is drawn last, on top, where the motion puts it
	// (g.nudgeX, g.nudgeY); its own place first gets the idle look.
	idle := func(rw towerRow) towerRow { rw.active = false; return rw }

	// side faces first (so the front edges sit on top of them)
	for j, rw := range rows {
		y0 := rowY(j)
		sideBand(y0, y0+floorH, rowSide(idle(rw)))
	}
	roof(towerTop, panelTopC)

	// fronts: each row's face + groove, then its content.
	frontRow := func(rw towerRow, y0 int) {
		var front, txt color.Color
		switch {
		case rw.kind == kItem && rw.missing:
			// linked floor neither side has: muted, even when selected (the
			// selection is shown by an accent outline below)
			front, txt = r.Background, muted
		case rw.active && parked:
			front, txt = hdrFront, r.OnAccent // parked: dimmed to the group-header dark yellow
		case rw.active:
			front, txt = r.Accent, r.OnAccent // selected: bright yellow, black text
		case rw.kind == kHeader && rw.open:
			front, txt = hdrFront, r.OnAccent // active group header: dark yellow, black text
		case rw.kind == kHeader:
			front, txt = panelFront, muted // collapsed tab: grey
		default:
			front, txt = r.Background, r.Foreground // idle item / empty / "+N more"
		}
		fill(tx, y0, fr, y0+floorH, front)
		fill(tx, y0, fr, y0+2, line) // groove on the front
		diagFrom(sideX, y0, line)    // groove receding onto the side

		if rw.kind == kItem && rw.missing && rw.active {
			// 1px accent outline just inside the face marks the selection
			fill(tx+1, y0+2, fr-1, y0+3, r.Accent)
			fill(tx+1, y0+floorH-1, fr-1, y0+floorH, r.Accent)
			fill(tx+1, y0+2, tx+2, y0+floorH, r.Accent)
			fill(fr-2, y0+2, fr-1, y0+floorH, r.Accent)
		}
		lx := tx + 14 // label x
		chevron := func() {
			r.drawText(img, ">", fr-16, y0+20, txt)
			r.drawText(img, ">", fr-15, y0+20, txt) // faux-bold chevron
		}
		switch rw.kind {
		case kEmpty:
			// an empty cartridge slot — groove only, no content.
		case kMore:
			tri(tx+20, y0+12, rw.moreDir, muted)
			r.drawText(img, fmt.Sprintf("+%d more", rw.moreCnt), tx+34, y0+20, muted)
		case kHeader:
			// group headers: bold, 2 px between letters (bold glyphs at
			// the normal pitch melt together), so a long cartridge label
			// ("NO CART") still fits beside the hint. A longer one
			// (a card's OS name) is clipped short of the hint/chevron.
			for i, ch := range ascii(clipText(rw.label, (fr-22-lx)/headerPitch)) {
				r.drawText(img, string(ch), lx+i*headerPitch, y0+21, txt)
				r.drawText(img, string(ch), lx+i*headerPitch+1, y0+21, txt) // "bold" via x+1 overdraw
			}
			if rw.active {
				chevron()
			} else if rw.hint != 0 { // collapsed tab → which way it opens
				tri(fr-22, y0+13, rw.hint, muted)
			}
		case kItem:
			label := rw.label
			if len(rw.marks) > 0 {
				// the marks and chevron win: the label stops markGap short of them
				label = clipText(label, (fr-markX-markGap-lx)/7)
				for i, has := range rw.marks {
					mx, my := fr-markX+i*(markSize+markGap), y0+markDY
					if has {
						fill(mx, my, mx+markSize, my+markSize, txt)
						continue
					}
					fill(mx, my, mx+markSize, my+1, muted)
					fill(mx, my+markSize-1, mx+markSize, my+markSize, muted)
					fill(mx, my, mx+1, my+markSize, muted)
					fill(mx+markSize-1, my, mx+markSize, my+markSize, muted)
				}
			}
			r.drawText(img, label, lx, y0+20, txt)
			if rw.active && !rw.missing {
				chevron()
			}
		}
	}
	for j, rw := range rows {
		frontRow(idle(rw), rowY(j))
	}
	for j, rw := range rows {
		if !rw.active {
			continue
		}
		tx, fr, sideX = tx+g.nudgeX, fr+g.nudgeX, sideX+g.nudgeX // the closures draw from these
		y0 := rowY(j) + g.nudgeY
		sideBand(y0, y0+floorH, rowSide(rw))
		frontRow(rw, y0)
		tx, fr, sideX = tx-g.nudgeX, fr-g.nudgeX, sideX-g.nudgeX
	}

	// outline per block: front rectangle + receding edges; the roof's back
	// edges on the top block (a lower block's top hides under the one above)
	backX := sx(sideX, depth) // the side plane's back edge
	for _, bl := range blocks {
		top, bot := bl[0], bl[1]
		lhline(tx, fr, top, line)
		lhline(tx, fr, bot, line)
		fill(tx, top, tx+1, bot, line)
		fill(fr-1, top, fr, bot, line)
		diagFrom(sideX, top, line)
		diagFrom(sideX, bot-1, line)
		fill(backX, top-depth/2, backX+1, bot-depth/2, line)
	}
	diagFrom(tx, towerTop, line)
	lhline(sx(tx, depth), sx(fr, depth), towerTop-depth/2, line)
	return towerTop, towerBot
}

// drawWifiFooter pins the status line to the bottom-left at x. It draws the
// producer's words, the block's status[] {label, value, active}: the first
// part at x, the further ones on the same line after "  ·  ". A label is
// muted; a value is accent when active, else muted. A block without status
// draws nothing. right is where that must end — the canvas edge, or the
// panel's left edge while a dialog draws its key hint on this line. When it
// doesn't fit there, it takes the line above, but only clear of the tower
// (towerBot); otherwise it is left out for that frame. It reports whether
// a line above the footer's own reaches into the panel column (panelX on):
// the panel's status line must then sit higher. A nil img lays it out
// without drawing (footerLift).
func (r *Renderer) drawWifiFooter(img *image.RGBA, b containerist.Block, x, right, panelX, towerBot int, muted color.Color) (inPanel bool) {
	text := func(s string, x, y int, c color.Color) {
		if img != nil {
			r.drawText(img, s, x, y, c)
		}
	}
	wy := r.Height - 12
	// The producer's words: status[] {label, value, active}. A block
	// without them draws no footer text.
	type statusPart struct {
		label, value string
		color        color.Color
	}
	var parts []statusPart
	items, _ := b.Fields.(map[string]any)["status"].([]any)
	for _, it := range items {
		m, _ := it.(map[string]any)
		l, _ := m["label"].(string)
		v, _ := m["value"].(string)
		var c color.Color = muted
		if fieldSet(m, "active") {
			c = r.Accent
		}
		parts = append(parts, statusPart{l, v, c})
	}
	if len(parts) == 0 {
		return false
	}
	label, val := parts[0].label, parts[0].value
	text(label, x, wy, muted)
	text(val, x+(len(label)+1)*7, wy, parts[0].color)

	// The further parts follow on the same line, each after a dot. A part
	// that doesn't fit the canvas (narrow screens, long SSIDs) starts the
	// next line up, without the dot; a line that would touch the tower is
	// left out for that frame.
	cx, cy := x+(len(label)+1+runeLen(ascii(val)))*7, wy
	part := func(plabel, pval string, pcolor color.Color) bool {
		const sep = "  ·  "
		w := (len(plabel) + 1 + runeLen(ascii(pval))) * 7
		if cx+runeLen(sep)*7+w > right {
			// Only the hint row's own line is bound by right; the lines
			// above it have the whole canvas.
			cx, cy = x, cy-16
			if cy < wy {
				right = r.Width - 12
			}
			if cy-13 <= towerBot { // glyph top (ascent 11, plus a 2px clearance) would touch the tower
				// Never over the tower: the panel's left edge, right of
				// it, is empty down here.
				cx = panelX
				if panelX <= x || cx+w > r.Width-12 {
					return false
				}
			}
		} else {
			text(sep, cx, cy, muted)
			cx += runeLen(sep) * 7
		}
		text(plabel, cx, cy, muted)
		text(pval, cx+(len(plabel)+1)*7, cy, pcolor)
		inPanel = inPanel || cy < wy && cx+w > panelX
		cx += w
		return true
	}
	for _, p := range parts[1:] {
		part(p.label, p.value, p.color)
	}
	return inPanel
}

func runeLen(s string) int { return len([]rune(s)) }

// drawPanelList renders a right-panel list (games, Wi-Fi networks) with
// the same windowed-scroll pattern as the tower: a fixed visible window
// centred on the selection with "+N more" indicators at clipped edges.
// The selected item is yellow when the panel has focus; every selectable
// item is otherwise violet.
func (r *Renderer) drawPanelList(img *image.RGBA, title string, items []string, sel int, focused bool, px, pr, panelTop int, muted, line color.Color, note listNote) {
	top := panelTop + 44
	if note.source != "" {
		// Nest view: the source names the column (CARTRIDGE / NEST) on the top
		// line, bright while its list or tower has focus; the folder sits
		// under it, small, with its item count.
		var sc color.Color = muted
		if note.sourceOn {
			sc = r.Accent
		}
		r.drawTextLarge(img, note.source, px, panelTop, sc)
		draw.Draw(img, image.Rect(px, panelTop+6, pr, panelTop+8), &image.Uniform{sc}, image.Point{}, draw.Src)
		off := 0
		if note.subLine {
			r.drawText(img, note.sub, px, panelTop+24, r.Foreground)
			off = subLineHeight
		}
		r.drawText(img, title, px, panelTop+26+off, r.Foreground)
		n := 0 // games only: a folder is not counted
		for i := range items {
			if i >= len(note.dimmed) || !note.dimmed[i] {
				n++
			}
		}
		count := fmt.Sprintf("%d", n)
		r.drawText(img, count, pr-len(count)*7, panelTop+26+off, muted)
		hline(img, px, pr, panelTop+33+off, line)
		top = panelTop + 52 + off
	} else {
		r.drawTextLarge(img, title, px, panelTop+18, r.Accent)
		hline(img, px, pr, panelTop+27, r.Foreground)
	}

	// The status line (Wi-Fi / nest outcome, copy progress) sits at the
	// bottom of the column, under a rule, clear of the footer line. The nest
	// view reserves its room even when empty, so the list never jumps.
	// A long outcome takes two lines, the upper one above the usual line, so
	// the bottom edge stays put (outcomeLines).
	bottom := r.Height - 12
	if note.text != "" || note.source != "" {
		bottom = r.Height - 60
	}
	lines := []string{clipAround(note.text, note.textName, (pr-px)/7)}
	if !note.bar {
		lines = outcomeLines(note.text, note.textName, (pr-px)/7)
	}
	up := (len(lines) - 1) * 14
	if note.text != "" {
		bottom -= up + note.lift
		sy := r.Height - 38 - note.lift // the last line; the bar under it
		hline(img, px, pr, sy-18-up, line)
		c := r.Accent
		if note.err {
			c = errorRed
		}
		dy := note.lineDY
		if note.bar {
			dy = 0 // progress never rises
		}
		for i, l := range lines {
			r.drawRising(img, l, px, sy-up+i*14, dy, c)
		}
		if note.bar {
			w := pr - px
			filled := int(float64(w) * note.frac)
			draw.Draw(img, image.Rect(px, sy+5, px+w, sy+8), &image.Uniform{line}, image.Point{}, draw.Src)
			draw.Draw(img, image.Rect(px, sy+5, px+filled, sy+8), &image.Uniform{r.Accent}, image.Point{}, draw.Src)
		}
		if !note.bar && note.failBar {
			w, x := pr-px, px+note.failDX
			draw.Draw(img, image.Rect(x, sy+5, x+w, sy+8), &image.Uniform{line}, image.Point{}, draw.Src)
			draw.Draw(img, image.Rect(x, sy+5, x+int(float64(w)*note.failFrac), sy+8), &image.Uniform{errorRed}, image.Point{}, draw.Src)
		}
	}
	const rowH = 22
	nx := px // a list that marks "on both sides" leads its rows with a gutter
	if len(note.both) > 0 {
		nx = px + 12
	}
	// ghost draws the deleted row at y (motion: it is gone from items) and
	// returns where the next row goes: a row lower, half a row when folded.
	ghost := func(y int) int {
		if note.ghostFold {
			return y + rowH/2
		}
		name := note.ghost
		if note.clip {
			name = clipRow(name, (pr-nx)/7-2, 0, false)
		}
		c := r.Secondary
		if focused {
			c = r.Accent // the cursor was on it
		}
		r.drawText(img, name, nx, y, c)
		hline(img, px, pr, y+9, line)
		if p := note.pinch; p > 0 {
			bg := &image.Uniform{r.Background}
			draw.Draw(img, image.Rect(px, y-12, pr, y-12+p), bg, image.Point{}, draw.Src)
			draw.Draw(img, image.Rect(px, y+10-p, pr, y+10), bg, image.Point{}, draw.Src)
			if p >= 10 {
				hline(img, px, pr, y-1, r.Foreground)
			}
		}
		return y + rowH
	}
	if len(items) == 0 {
		empty := note.emptyText
		if empty == "" {
			empty = "(empty)"
		}
		if note.ghost != "" {
			ghost(top)
		} else {
			r.drawText(img, empty, px, top, muted)
		}
		return
	}
	win := (bottom - top) / rowH
	if win < 1 {
		win = 1
	}
	if win > 1 && win%2 == 0 {
		win-- // odd window → a scrolled selection always sits dead-centre
	}
	// A ghost is a slot of its own, the cursor on it: the window is laid
	// out as the frame before the delete drew it, and only the fold moves.
	n, wsel, ghostAt := len(items), sel, -1
	if note.ghost != "" {
		ghostAt = min(max(note.ghostAt, 0), len(items))
		n, wsel = n+1, ghostAt
	}
	y := top
	for _, ws := range windowList(n, wsel, win) {
		if ws.index < 0 { // "+N more" indicator
			r.drawTri(img, px+4, y-7, ws.moreDir, muted)
			r.drawText(img, fmt.Sprintf("+%d more", ws.moreCnt), px+16, y, muted)
			y += rowH
			continue
		}
		if ws.index == ghostAt {
			y = ghost(y)
			continue
		}
		sl := ws // sl.index: the row in items, past the ghost's slot
		if ghostAt >= 0 && ws.index > ghostAt {
			sl.index--
		}
		away := sl.index < len(note.away) && note.away[sl.index]
		c := r.Secondary // violet: selectable but not selected
		if away || sl.index < len(note.dimmed) && note.dimmed[sl.index] {
			c = muted // a saved network from another place, or a folder: dimmed
		}
		if sl.index < len(note.warn) && note.warn[sl.index] {
			c = warnAmber // an incomplete set, or its missing file
		}
		if focused && sl.index == sel && note.ghost == "" && !(sl.index < len(note.dimmed) && note.dimmed[sl.index]) {
			c = r.Accent // yellow: the focused selection (no ">" — nothing to action yet)
		}
		name := items[sl.index]
		if sl.index < len(note.saved) && note.saved[sl.index] {
			name += " *" // saved: joins without a password
		}
		// A list that marks "on both sides" leads every row with a gutter (nx):
		// the mark sits there, so it reads as the row's, not the next column's.
		if note.clip { // game lists; the Wi-Fi list stays unclipped
			tail := 0
			if sl.index < len(note.tail) {
				tail = note.tail[sl.index]
			}
			name = clipRow(name, (pr-nx)/7-2, tail, sl.index < len(note.member) && note.member[sl.index])
		}
		if (note.landDY != 0 || note.landWhite) && sl.index == note.landAt {
			lc := c
			if note.landWhite {
				lc = r.Foreground
			}
			r.drawText(img, name, nx, y+note.landDY, lc)
		} else if focused && sl.index == sel {
			r.drawText(img, name, nx+note.dx, y+note.dy, c) // the motion moves the focused selection
		} else {
			r.drawText(img, name, nx, y, c)
		}
		if away {
			at := note.awayText
			if at == "" {
				at = "not in range"
			}
			r.drawText(img, at, nx+(len(name)+2)*7, y, muted)
		}
		if sl.index < len(note.currentAt) && note.currentAt[sl.index] || note.current != "" && items[sl.index] == note.current {
			// The joined network: " - connected" right after its name.
			tx := nx + (len(items[sl.index])+1)*7
			hline(img, tx, tx+7, y-4, c) // a dash in the name's colour (the font has no em dash)
			tag := note.currentTag
			if tag == "" {
				tag = "connected"
			}
			if sl.index < len(note.currentText) && note.currentText[sl.index] != "" {
				tag = note.currentText[sl.index]
			}
			r.drawText(img, tag, tx+14, y, r.Accent)
		}
		if sl.index < len(note.both) && note.both[sl.index] {
			draw.Draw(img, image.Rect(px, y-8, px+5, y-3), &image.Uniform{r.Secondary}, image.Point{}, draw.Src)
		}
		hline(img, px, pr, y+9, line)
		y += rowH
	}
}

// gameRow reads one games[] row: its label and whether it is a folder (an
// emulator's save dir: dimmed, never highlighted, not counted). A folder
// with entries says how many; the suffix is this one line. A set (a game
// of several files) says how many, and how many of them are there when
// some are missing.
func gameRow(g any) (label string, folder bool) {
	label, folder = fieldStr(g, "name"), fieldSet(g, "folder")
	if !folder {
		files, _ := strconv.Atoi(fieldStr(g, "files"))
		missing, _ := strconv.Atoi(fieldStr(g, "missing"))
		switch {
		case files > 1 && missing > 0:
			label += fmt.Sprintf(" (%d of %d files)", files-missing, files)
		case files > 1:
			label += fmt.Sprintf(" (%d files)", files)
		}
		return label, folder
	}
	switch n, _ := strconv.Atoi(fieldStr(g, "entries")); {
	case n <= 0:
	case n == 1:
		label += " (1 file)"
	default:
		label += fmt.Sprintf(" (%d files)", n)
	}
	return label, folder
}

// member is one file of a set, under its index's row when unfolded.
type member struct {
	name    string
	missing bool
}

// setRow reads a row's set: whether it is incomplete (amber) and its
// members (nil: one file, nothing to unfold).
func setRow(g any) (warn bool, members []member) {
	m, _ := g.(map[string]any)
	list, _ := m["members"].([]any)
	for _, v := range list {
		members = append(members, member{fieldStr(v, "name"), fieldSet(v, "missing")})
	}
	// amber exactly when the label says "P of N files"
	files, _ := strconv.Atoi(fieldStr(g, "files"))
	n, _ := strconv.Atoi(fieldStr(g, "missing"))
	return files > 1 && n > 0 && !fieldSet(g, "folder"), members
}

// gameRows reads a games[] / nestGames[] list into its labels and the
// note's per-row marks, plus each row's set members for unfold. both: the
// list marks "on both sides" (the nest view and tabs; the classic list
// draws no gutter for it).
func gameRows(list []any, note *listNote, both bool) ([]string, [][]member) {
	var items []string
	var members [][]member
	for _, g := range list {
		name, folder := gameRow(g)
		warn, ms := setRow(g)
		items = append(items, name)
		members = append(members, ms)
		note.dimmed = append(note.dimmed, folder)
		note.warn = append(note.warn, warn)
		note.tail = append(note.tail, len(name)-len(fieldStr(g, "name"))) // gameRow's count
		note.member = append(note.member, false)
		if both {
			note.both = append(note.both, fieldStr(g, "both") != "")
		}
	}
	return items, members
}

// unfold shows the selected set's files as rows right under it, while its
// list has focus. They come after the selection, so sel still points at the
// set; dimmed, they are neither counted nor highlighted, and carry no both
// mark (the set's row has it).
func unfold(items []string, note *listNote, members [][]member, sel int, open bool) []string {
	if !open || sel < 0 || sel >= len(members) || len(members[sel]) == 0 {
		return items
	}
	at := sel + 1
	var rows []string
	var warn []bool
	var tail []int
	for _, m := range members[sel] {
		label, t := "  "+m.name, 0
		if m.missing {
			label += " (missing)"
			t = len(" (missing)")
		}
		rows = append(rows, label)
		warn = append(warn, m.missing)
		tail = append(tail, t)
	}
	dimmed := make([]bool, len(rows))
	for i := range dimmed {
		dimmed[i] = true
	}
	note.dimmed = insertAt(note.dimmed, at, dimmed)
	note.warn = insertAt(note.warn, at, warn)
	note.tail = insertAt(note.tail, at, tail)
	note.member = insertAt(note.member, at, dimmed) // all true: every row is a member
	if len(note.both) > 0 {
		note.both = insertAt(note.both, at, make([]bool, len(rows)))
	}
	return insertAt(items, at, rows)
}

// insertAt returns s with v inserted at index i (s padded with zero values
// when it is shorter).
func insertAt[T any](s []T, i int, v []T) []T {
	for len(s) < i {
		var zero T
		s = append(s, zero)
	}
	out := make([]T, 0, len(s)+len(v))
	out = append(out, s[:i]...)
	out = append(out, v...)
	return append(out, s[i:]...)
}

// listNote is the extras of a panel list. Wi-Fi: an optional status line
// above it, the currently joined network to tag, and per row whether the
// network is saved ("name *") and away (saved, not seen by the scan).
// Games: per row whether it is dimmed (a folder, not a game).
type listNote struct {
	text        string
	err         bool
	current     string   // Wi-Fi: the joined network, tagged by name
	currentAt   []bool   // nest: per row, connected (tagged by row: names may repeat)
	currentText []string // nest: per row, the tag instead of "connected" ("" = default)
	saved       []bool
	away        []bool
	awayText    string // the away marker's text; empty = "not in range"
	currentTag  string // the current row's tag; empty = "connected" (nest: currentText per row wins)
	emptyText   string // an empty list's line; empty = "(empty)"
	dimmed      []bool
	clip        bool    // clip names to the column (game lists)
	both        []bool  // game exists on both sides (nest view): a mark leading the row
	bar         bool    // draw a progress bar under the status line
	frac        float64 // the bar's fill, 0..1
	source      string  // nest view: the column's source (CARTRIDGE / NEST) above the folder
	sub         string  // nest view: a line under the source (the cartridge's name)
	subLine     bool    // nest view: reserve that line (both columns, so the lists align)
	sourceOn    bool    // the source's list or tower has focus
	warn        []bool  // games: amber (an incomplete set, a missing member); the focused selection stays yellow
	tail        []int   // games: bytes at the row's end kept whole when clipped ("(4 files)", "(missing)")
	member      []bool  // games: a set's file, clipped keeping its end ("(Track 02).bin")
	textName    string  // the game named in text: the part a clip shortens (clipAround)
	lift        int     // px the status line moves up: the footer wrapped into the column
	dx, dy      int     // px the focused selection sits off its row (motion)
	ghost       string  // a deleted row still drawn (motion): at ghostAt, the selection's yellow on it
	ghostAt     int
	pinch       int  // px cut off the ghost's top and bottom; 10 draws the line
	ghostFold   bool // the ghost's slot half high, empty
	landAt      int  // the row dropping into place (motion); -1 none
	landDY      int
	landWhite   bool
	lineDY      int     // px the outcome line sits below its place (motion)
	failBar     bool    // a failed copy's bar under the line (motion)
	failFrac    float64 // the failed bar's red part, 0..1
	failDX      int     // px the failed bar sits sideways
}

// failed puts the motion's failed-copy bar (red at its last fill, shaking)
// under n's line, the copy's target.
func (n *listNote) failed(mo motion) {
	if mo.failBarOn {
		n.failBar, n.failFrac, n.failDX = true, float64(min(max(mo.failBar, 0), 1000))/1000, mo.failBarDX
	}
}

// lifted is n with its status line lift px higher.
func (n listNote) lifted(lift int) listNote {
	n.lift = lift
	return n
}

// moved is n with its focused selection off its place as the motion says.
func (n listNote) moved(mo motion) listNote {
	n.dx, n.dy = mo.listDX, mo.listDY
	n.lineDY = mo.lineDY
	return n
}

// outcome is n with the motion's outcome for the list side ("cart" | "nest"):
// the deleted row's ghost and the copied row's landing. list is the list's
// raw rows; unfolded rows (a set's members, after sel) shift what follows.
func (n listNote) outcome(mo motion, side string, list []any, unfolded, sel int) listNote {
	n.landAt = -1
	if mo.ghost != "" && mo.ghostSide == side {
		n.ghost, n.ghostAt, n.pinch, n.ghostFold = mo.ghost, mo.ghostAt, mo.pinch, mo.ghostFold
		if n.ghostAt > sel {
			n.ghostAt += unfolded
		}
	}
	if mo.landGame != "" && mo.landSide == side {
		for i, g := range list {
			if fieldStr(g, "name") == mo.landGame {
				n.landAt, n.landDY, n.landWhite = i, mo.landDY, mo.landWhite
				if i > sel {
					n.landAt += unfolded
				}
				break
			}
		}
	}
	return n
}

var errorRed = color.RGBA{0xff, 0x5c, 0x5c, 0xff}

// warnAmber marks what is there but not whole: a set missing files. Not red:
// nothing failed, and what is there still copies.
var warnAmber = color.RGBA{0xff, 0xb0, 0x3c, 0xff}

// clipText shortens s to at most n characters (runes: the 7x13 font draws one
// cell per rune), marking the cut with "...". It never cuts inside a rune.
func clipText(s string, n int) string {
	s = ascii(s) // measure what is drawn
	rs := []rune(s)
	if len(rs) <= n || n < 4 {
		return s
	}
	return string(rs[:n-3]) + "..."
}

// fieldSet reports whether key k of the map v holds a set flag.
func fieldSet(v any, k string) bool {
	m, _ := v.(map[string]any)
	s := fmt.Sprint(m[k])
	return s != "" && s != "0" && s != "false" && s != "<nil>"
}

// keyRows groups the keyboard's keys[] ({row, label}) into rows of labels.
func keyRows(items []any) [][]string {
	var keys [][]string
	for _, k := range items {
		m, _ := k.(map[string]any)
		rowS, _ := m["row"].(string)
		label, _ := m["label"].(string)
		row, _ := strconv.Atoi(rowS)
		for len(keys) <= row {
			keys = append(keys, nil)
		}
		keys[row] = append(keys[row], label)
	}
	return keys
}

// fieldOr returns the block's string field k, or def when it is empty.
func fieldOr(b containerist.Block, k, def string) string {
	if s := readStringField(b.Fields, k); s != "" {
		return s
	}
	return def
}

// drawKeyboardPanel renders the Wi-Fi password keyboard: the network,
// the typed text (shown in clear — it's typed on a d-pad, so the user
// needs to see mistakes), and the key grid with the cursor key in yellow.
// Each row's keys split the panel width evenly.
func (r *Renderer) drawKeyboardPanel(img *image.RGBA, b containerist.Block, keys [][]string, px, panelTop int, muted, line color.Color) {
	right := r.Width - 12
	width := right - px
	r.drawTextLarge(img, fieldOr(b, "entryTitle", "WI-FI PASSWORD"), px, panelTop+18, r.Accent)
	hline(img, px, right, panelTop+27, r.Foreground)

	y := panelTop + 46
	r.drawText(img, fieldOr(b, "entryLabel", "Network:"), px, y, muted)
	r.drawText(img, clipText(readStringField(b.Fields, "entrySsid"), width/7-9), px+9*7, y, r.Foreground)

	// Input box; when the text overflows, show its tail.
	y += 12
	fill := func(x0, y0, x1, y1 int, c color.Color) {
		draw.Draw(img, image.Rect(x0, y0, x1, y1), &image.Uniform{c}, image.Point{}, draw.Src)
	}
	fill(px, y, right, y+22, line)
	text := readStringField(b.Fields, "entryText")
	if max := (width-16)/7 - 1; len(text) > max && max > 0 {
		text = text[len(text)-max:]
	}
	r.drawText(img, text, px+6, y+15, r.Foreground)
	r.drawText(img, "_", px+6+len(text)*7, y+15, r.Accent)
	y += 34

	curRow := readIntField(b.Fields, "entryRow")
	curCol := readIntField(b.Fields, "entryCol")
	hintY := r.Height - 12
	kh := 28
	if len(keys) > 0 {
		if fit := (hintY - 18 - y) / len(keys); fit < kh {
			kh = fit
		}
	}
	for ri, row := range keys {
		if len(row) == 0 {
			continue
		}
		kw := width / len(row)
		for ci, label := range row {
			x0 := px + ci*kw
			bg, fg := line, r.Foreground
			if ri == curRow && ci == curCol {
				bg, fg = r.Accent, r.OnAccent
			}
			fill(x0+1, y+1, x0+kw-1, y+kh-1, bg)
			r.drawText(img, label, x0+(kw-len(label)*7)/2, y+kh/2+5, fg)
		}
		y += kh
	}
	r.drawText(img, clipText(fieldOr(b, "entryHint", "A/Enter type  B/Bksp delete  Start join"), width/7), px, hintY, muted)
}

// dialogWords are a Wi-Fi dialog's words: the producer's <prefix>Title,
// <prefix>Tag, <prefix>Lines[] {text}, <prefix>Buttons[] {label}, each
// absent one the renderer's own.
type dialogWords struct {
	title, tag     string
	lines, buttons []string
}

func readDialogWords(b containerist.Block, prefix string, def dialogWords) dialogWords {
	w := dialogWords{
		title:   fieldOr(b, prefix+"Title", def.title),
		tag:     fieldOr(b, prefix+"Tag", def.tag),
		lines:   fieldList(b, prefix+"Lines", "text"),
		buttons: fieldList(b, prefix+"Buttons", "label"),
	}
	if len(w.lines) == 0 {
		w.lines = def.lines
	}
	if len(w.buttons) == 0 {
		w.buttons = def.buttons
	}
	return w
}

// fieldList reads the block's list field k of one-key maps ({key: value})
// as its values; nil when absent.
func fieldList(b containerist.Block, k, key string) []string {
	f, _ := b.Fields.(map[string]any)
	items, _ := f[k].([]any)
	var out []string
	for _, it := range items {
		m, _ := it.(map[string]any)
		s, _ := m[key].(string)
		out = append(out, s)
	}
	return out
}

// drawWifiDialog draws a Wi-Fi dialog over the list: the title, the network
// and its tag after a dash (accent), the sentence's lines, the buttons. The
// first button keeps an accent label while not selected when primary; the
// third (Retype password) sits apart at the right edge.
func (r *Renderer) drawWifiDialog(img *image.RGBA, ssid string, w dialogWords, primary bool, cursor int, hint string, px, panelTop int, muted, line color.Color, mo motion) {
	right := r.Width - 12
	r.drawTextLarge(img, w.title, px, panelTop+18, r.Accent)
	hline(img, px, right, panelTop+27, r.Foreground)

	y := panelTop + 46
	ssid = clipText(ssid, (right-px)/7-(len(w.tag)+3))
	r.drawText(img, ssid, px, y, r.Foreground)
	tx := px + (len(ssid)+1)*7
	hline(img, tx, tx+7, y-4, r.Foreground)
	r.drawText(img, w.tag, tx+14, y, r.Accent)

	y += 30 - 18
	for _, ln := range w.lines {
		y += 18
		r.drawText(img, ln, px, y, r.Foreground)
	}

	y += 26
	x := px
	for i, label := range w.buttons {
		bw := len(label)*7 + 28
		if i == 2 {
			x = max(x+24, right-bw) // set apart from the two dialog buttons
		}
		bg, fg := line, r.Foreground
		if i == 0 && primary {
			fg = r.Accent
		}
		if i == cursor {
			bg, fg = r.Accent, r.OnAccent
		}
		r.drawButton(img, image.Rect(x, y, x+bw, y+26), label, 14, 17, bg, fg, i == cursor, mo)
		x += bw + 12
	}
	r.drawText(img, clipText(hint, (right-px)/7), px, r.Height-12, muted)
}

// drawDisconnectPanel asks before leaving the joined network: the rook is
// single-radio, so disconnecting switches it back to its own hotspot.
// Two buttons; cursor 0 = Disconnect, 1 = Cancel. The words are the
// producer's disconnect* fields (dialogWords), else these.
func (r *Renderer) drawDisconnectPanel(img *image.RGBA, b containerist.Block, ssid, hotspot string, cursor int, hint string, px, panelTop int, muted, line color.Color) {
	back := "to its own hotspot."
	if hotspot != "" {
		back = "to its own hotspot " + hotspot + "."
	}
	w := readDialogWords(b, "disconnect", dialogWords{title: "WI-FI", tag: "connected",
		lines: []string{"Disconnect? The RooK switches back", back}, buttons: []string{"Disconnect", "Cancel"}})
	r.drawWifiDialog(img, ssid, w, false, cursor, hint, px, panelTop, muted, line, readMotion(b))
}

// drawKnownPanel offers to join a saved network without typing its
// password again. Connect is the primary button (accent label even when
// not selected), Cancel the secondary, Retype password sits apart at the
// right edge. Cursor 0 = Connect, 1 = Cancel, 2 = Retype password. The
// words are the producer's known* fields (dialogWords), else these.
func (r *Renderer) drawKnownPanel(img *image.RGBA, b containerist.Block, ssid string, cursor int, hint string, px, panelTop int, muted, line color.Color) {
	w := readDialogWords(b, "known", dialogWords{title: "WI-FI", tag: "saved",
		lines: []string{"The RooK knows this network."}, buttons: []string{"Connect", "Cancel", "Retype password"}})
	r.drawWifiDialog(img, ssid, w, true, cursor, hint, px, panelTop, muted, line, readMotion(b))
}

// drawChoicePanel is the generic choice dialog (Nest connect): the layout of
// drawKnownPanel with caller-supplied title, subject, tag, sentence and
// buttons. The first button keeps an accent label while not selected; the
// selected one is accent-filled.
func (r *Renderer) drawChoicePanel(img *image.RGBA, title, subject, tag, text string, buttons []string, cursor int, hint string, px, panelTop int, muted, line color.Color, mo motion) {
	right := r.Width - 12
	cols := (right - px) / 7
	r.drawTextLarge(img, title, px, panelTop+18, r.Accent)
	hline(img, px, right, panelTop+27, r.Foreground)

	y := panelTop + 46
	subject = clipText(subject, cols-len(tag)-3)
	r.drawText(img, subject, px, y, r.Foreground)
	if tag != "" {
		tx := px + (len(subject)+1)*7
		hline(img, tx, tx+7, y-4, r.Foreground)
		r.drawText(img, tag, tx+14, y, r.Accent)
	}

	y += 30
	r.drawText(img, clipText(text, cols), px, y, r.Foreground)

	y += 26
	x := px
	for i, label := range buttons {
		label = clipText(label, cols-4)
		w := len(label)*7 + 28
		bg, fg := line, r.Foreground
		if i == 0 {
			fg = r.Accent
		}
		if i == cursor {
			bg, fg = r.Accent, r.OnAccent
		}
		r.drawButton(img, image.Rect(x, y, x+w, y+26), label, 14, 17, bg, fg, i == cursor, mo)
		x += w + 12
	}
	r.drawText(img, clipText(hint, cols), px, r.Height-12, muted)
}

// drawSystemPanel renders the SYSTEM landing view: what the OS is and a
// quick summary of the cartridge. Shown when the SYSTEM header itself is
// selected (before drilling into a sub-item).
func (r *Renderer) drawSystemPanel(img *image.RGBA, b containerist.Block, px, panelTop int, muted, line color.Color) {
	r.drawTextLarge(img, fieldOr(b, "systemLabel", "SYSTEM"), px, panelTop+18, r.Accent)
	hline(img, px, r.Width-12, panelTop+27, r.Foreground)

	y := panelTop + 46
	osName := fieldOr(b, "osName", fieldOr(b, "osNameDefault", "RetroPie"))
	osLabel := fieldOr(b, "osLabel", "OS:")
	r.drawText(img, osLabel, px, y, muted)
	r.drawText(img, osName, px+(runeLen(osLabel)+1)*7, y, r.Foreground)
	y += 24

	summary := readStringField(b.Fields, "osSummary")
	if summary != "" {
		r.drawText(img, summary, px, y, r.Secondary)
		y += 18
	}
	// boot mode (RAM mode, carter/core)
	if mode := readStringField(b.Fields, "mode"); mode != "" {
		text := readStringField(b.Fields, "modeLine") // the producer's words, e.g. "RAM mode"
		if text == "" {                               // an older producer: the mode and why RAM mode failed
			text = mode
			if fb := readStringField(b.Fields, "modeFallback"); fb != "" {
				text += " (RAM mode failed: " + fb + ")"
			}
		}
		for _, ln := range wrapLines(text, (r.Width-12-px)/7) {
			r.drawText(img, ln, px, y, muted)
			y += 18
		}
	}
	if readStringField(b.Fields, "settingsDirty") != "" {
		for _, ln := range wrapLines(fieldOr(b, "settingsNote", "Settings: not saved (boot cartridge out)"), (r.Width-12-px)/7) {
			r.drawText(img, ln, px, y, r.Accent)
			y += 18
		}
	}
	// size + partitions (a backend that can swap cartridges)
	if detail := readStringField(b.Fields, "osDetail"); detail != "" {
		for _, ln := range wrapLines(detail, (r.Width-12-px)/7) {
			r.drawText(img, ln, px, y, muted)
			y += 18
		}
	}
}

// drawPowerPanel renders the "Power off" view: → asks to shut the RooK
// down (or reboot it, when canReboot). Once confirmed (going, rebooting) it
// says what happens next; msg is a failed shutdown's or reboot's error, in red.
//
// The words are the producer's powerTitle / powerLines[] {text} for the
// state it is in (else the literals below): going and rebooting draw the
// lines one under the other; idle draws the first, then the rest muted.
func (r *Renderer) drawPowerPanel(img *image.RGBA, b containerist.Block, going, rebooting, canReboot bool, msg string, dy, px, panelTop int, muted color.Color) {
	right := r.Width - 12
	y := panelTop + 46
	title, lines := readStringField(b.Fields, "powerTitle"), fieldList(b, "powerLines", "text")
	if rebooting || going {
		if title == "" || len(lines) == 0 {
			title, lines = "REBOOTING", []string{"The screen comes back by itself."}
			if !rebooting {
				title, lines = "POWERING OFF", []string{"Wait for the screen to go dark,", "then pull the cartridge."}
			}
		}
		r.drawTextLarge(img, title, px, panelTop+18, r.Accent)
		hline(img, px, right, panelTop+27, r.Foreground)
		for _, ln := range lines {
			r.drawText(img, ln, px, y, r.Foreground)
			y += 18
		}
		return
	}
	if title == "" || len(lines) == 0 {
		ask := "Press > to shut down the RooK."
		if canReboot {
			ask = "Press > to power off or reboot."
		}
		title, lines = "POWER OFF", []string{ask, "Pull the cartridge only once", "the screen is dark."}
	}
	r.drawTextLarge(img, title, px, panelTop+18, r.Accent)
	hline(img, px, right, panelTop+27, r.Foreground)
	r.drawText(img, lines[0], px, y, r.Foreground)
	y += 28
	for _, ln := range lines[1:] {
		r.drawText(img, ln, px, y, muted)
		y += 18
	}
	if msg != "" {
		r.drawRising(img, clipText(msg, (right-px)/7), px, r.Height-38, dy, errorRed)
	}
}

// drawEjectPanel renders the "Eject cartridge" view per cartridge state:
// → asks to eject a present cartridge; after the eject it says to pull it
// out; with none in the slot it asks for one. msg is the last eject's
// outcome, in red when err (e.g. the cartridge is in use).
//
// The words are the producer's ejectTitle / ejectLines[] {text} (else the
// literals below, by state).
func (r *Renderer) drawEjectPanel(img *image.RGBA, b containerist.Block, state, msg string, err bool, name string, dy, px, panelTop int, muted color.Color) {
	right := r.Width - 12
	title, body := readStringField(b.Fields, "ejectTitle"), fieldList(b, "ejectLines", "text")
	if title == "" {
		title, body = "EJECT CARTRIDGE", []string{"Press > to eject the cartridge."}
		switch state {
		case "released":
			body = []string{"It is safe to remove now."}
			if name != "" { // an ejected cartridge is still that cartridge
				body = []string{name + " ejected. It is safe to remove now."}
			}
			title = "PULL OUT THE CARTRIDGE"
		case "absent":
			title, body = "INSERT A CARTRIDGE", nil
		}
	}
	// a title too wide for a narrow panel wraps (large font: 12px per char)
	titleLines := wrapLines(title, (right-px)/12)
	for i, ln := range titleLines {
		r.drawTextLarge(img, ln, px, panelTop+18+i*20, r.Accent)
	}
	extra := (len(titleLines) - 1) * 20
	hline(img, px, right, panelTop+27+extra, r.Foreground)
	y := panelTop + 46 + extra
	if len(body) > 0 {
		for _, para := range body {
			for _, ln := range wrapLines(para, (right-px)/7) {
				r.drawText(img, ln, px, y, r.Foreground)
				y += 16
			}
		}
		y += 12
	}
	if msg == "" {
		return
	}
	var c color.Color = muted
	if err {
		c = errorRed
	}
	for _, ln := range wrapLines(msg, (right-px)/7) {
		r.drawRising(img, ln, px, y, dy, c)
		y += 18
	}
}

// drawConnectedPanel is the home panel once a laptop is connected: a
// minimal confirmation, since the join SSID/QR have done their job. The
// URL stays as a reference (e.g. for adding another device).
func (r *Renderer) drawConnectedPanel(img *image.RGBA, b containerist.Block, px, panelTop int, muted, line color.Color) {
	r.drawTextLarge(img, "CONNECTED", px, panelTop+18, r.Accent)
	hline(img, px, r.Width-12, panelTop+27, r.Foreground)
	y := panelTop + 50
	r.drawText(img, "A laptop is connected.", px, y, r.Foreground)
	y += 26
	if url := readStringField(b.Fields, "connectUrl"); url != "" {
		r.drawText(img, url, px, y, r.Accent)
	}
	// The bird fills the otherwise empty rest of the panel, centred
	// between the URL and the screen's bottom edge.
	w, h := len(rookBird[0])*rookBirdScale, len(rookBird)*rookBirdScale
	top := y + 8
	drawBitmap(img, rookBird, px+(r.Width-12-px-w)/2, top+(r.Height-12-top-h)/2, rookBirdScale, r.Accent)
}

// rookBird is the RooK sign (bird, no wordmark) as a 1-bit bitmap,
// downsampled from rook_logo_v1-0-0_sign_color and hand-tuned so the
// eye's slanted hole, the split beak and the pads' holes survive at this
// size. Kept as ASCII so it can be read and touched up in place.
var rookBird = []string{
	".....#..................................................",
	"......###..........##...................................",
	".......####.........####................................",
	"........######......########............................",
	".........#######.....##########.........................",
	"..........#########...############......................",
	"...........##########..############.....................",
	"...#######...#########..############....................",
	"....#######...########..#############...................",
	"......######...########..#############..................",
	".......#######..########..###########...................",
	".......................................##...............",
	"......................................######............",
	"..###################........#######..##.#####..........",
	"....################..#####..##...##..##....####........",
	"......#############..###.....##...##..##......####......",
	".........#########..###......###..##..##........###.....",
	"...........######..###..###..####.##..######......##....",
	".............###..###..####..#######....#########..##...",
	".................###..###....#######.........#########..",
	"................###..###.........................#####..",
	"......####.....###..###..##.........................###.",
	"......#..########...##..####..##..##.###################",
	"......#..########...##.#####..##..##.##........#######..",
	"......####....###...##.####...##..##.############.......",
	"...............##...##.###...###..##.######.............",
	"...............##...##.##...###..###....................",
	"...............##...##.#...###..###.....................",
	"..............####..##....###..###......................",
	"..............#..#..##....##...##.......................",
	"..............#..#..##....##...##.......................",
	"..............####..##....##...###......................",
	"....................##....##....###.....................",
	"...................####...##......####..................",
	"...................#..#..####.....#..#..................",
	"...................#..#..#..#.....#..#..................",
	"...................####..#..#.....####..................",
	".........................####...........................",
}

// rookBirdScale is the screen pixels per bitmap cell (56x38 -> 168x114).
const rookBirdScale = 3

// drawBitmap draws a '#'/'.' bitmap at (x,y), each '#' as a scale x scale
// block in c; '.' cells are left untouched (transparent).
func drawBitmap(img *image.RGBA, rows []string, x, y, scale int, c color.Color) {
	for j, row := range rows {
		for i := 0; i < len(row); i++ {
			if row[i] == '#' {
				draw.Draw(img, image.Rect(x+i*scale, y+j*scale, x+(i+1)*scale, y+(j+1)*scale), &image.Uniform{c}, image.Point{}, draw.Src)
			}
		}
	}
}

// drawConnectPanel renders the connect view in the right panel, by
// connectMode. "hotspot" (also when the field is absent): the rook's own
// hotspot SSID to join, the URL to point a browser at, and a Wi-Fi-join QR
// a phone can scan. "wifi": the hotspot is off and the rook is on a Wi-Fi
// network, so the network's name and where carter answers on it (no QR: it
// would need the password). "none": no network at all. Values are clipped
// in the middle to the panel's width.
func (r *Renderer) drawConnectPanel(img *image.RGBA, b containerist.Block, px, panelTop int, muted, line color.Color) {
	mode := readStringField(b.Fields, "connectMode")
	ssid := readStringField(b.Fields, "connectSsid")
	url := readStringField(b.Fields, "connectUrl")
	qr := readStringField(b.Fields, "connectQr")
	cols := (r.Width - 12 - px) / 7 // the panel's width in basicfont's 7px cells

	title := readStringField(b.Fields, "connectTitle")
	if title == "" {
		title = "HOTSPOT CONNECT"
		if mode == "wifi" || mode == "none" {
			title = "CONNECT"
		}
	}
	r.drawTextLarge(img, title, px, panelTop+18, r.Accent)
	hline(img, px, r.Width-12, panelTop+27, r.Foreground)

	y := panelTop + 44
	if mode == "none" {
		for _, ln := range wrapWords(fieldOr(b, "connectWordNone", "No network. Join a Wi-Fi under SYSTEM, WI-FI CONNECT."), cols) {
			r.drawText(img, ln, px, y, r.Foreground)
			y += 16
		}
		return
	}
	// label + value pairs.
	pair := func(label, value string, valueColor color.Color) {
		r.drawText(img, label, px, y, muted)
		y += 13
		if value == "" {
			value = "—"
		}
		r.drawText(img, clipMiddle(value, cols), px, y, valueColor)
		y += 22
	}
	if mode == "wifi" {
		pair(fieldOr(b, "connectWordOnWifi", "ON WI-FI"), ssid, r.Foreground)
		r.drawText(img, fieldOr(b, "connectWordBrowse", "THEN BROWSE TO"), px, y, muted)
		y += 13
		if url == "" {
			url = "—"
		}
		r.drawText(img, clipMiddle(url, cols), px, y, r.Accent)
		if alt := readStringField(b.Fields, "connectUrlAlt"); alt != "" {
			y += 14
			r.drawText(img, clipMiddle(fieldOr(b, "connectWordOr", "or")+" "+alt, cols), px, y, muted)
		}
		return
	}
	pair(fieldOr(b, "connectWordJoin", "JOIN WI-FI"), ssid, r.Foreground)
	pair(fieldOr(b, "connectWordBrowse", "THEN BROWSE TO"), url, r.Accent)

	// Wi-Fi-join QR, centred in the remaining panel width.
	if qr != "" {
		size := 116
		qx := px + (r.Width-12-px-size)/2
		r.drawQR(img, qr, qx, y+2, size)
		r.drawText(img, fieldOr(b, "connectWordScan", "scan to join Wi-Fi"), px, y+size+18, muted)
	}
}

// wrapWords breaks s at spaces into lines of at most n runes (a longer
// word gets its own line).
func wrapWords(s string, n int) []string {
	var out []string
	cur := ""
	for _, w := range strings.Fields(s) {
		switch {
		case cur == "":
			cur = w
		case len([]rune(cur))+1+len([]rune(w)) <= n:
			cur += " " + w
		default:
			out = append(out, cur)
			cur = w
		}
	}
	if cur != "" {
		out = append(out, cur)
	}
	return out
}

// hline is a package-level helper mirroring the closure in
// drawScreenSystems, for use from sibling draw methods.
func hline(img *image.RGBA, x0, x1, y int, c color.Color) {
	draw.Draw(img, image.Rect(x0, y, x1, y+1), &image.Uniform{c}, image.Point{}, draw.Src)
}

// drawQR renders a QR code for payload at (x,y), scaled to ~size px
// square (white modules + quiet zone, so it reads on a dark panel).
func (r *Renderer) drawQR(img *image.RGBA, payload string, x, y, size int) {
	if payload == "" {
		return
	}
	q, err := qrcode.New(payload, qrcode.Medium)
	if err != nil {
		return
	}
	qi := q.Image(size)
	bnds := qi.Bounds()
	draw.Draw(img, image.Rect(x, y, x+bnds.Dx(), y+bnds.Dy()), qi, bnds.Min, draw.Src)
}

// clipMiddle shortens a game name to at most n runes the way the macOS
// Finder does: about two thirds of the room keep the start, "..." marks the
// cut, the rest keeps the end ("Destruction Derby ...sc 2).chd"), so names
// that differ only at the end stay apart. Never cuts inside a rune.
func clipMiddle(s string, n int) string {
	s = ascii(s) // measure what is drawn
	rs := []rune(s)
	if len(rs) <= n || n < 4 {
		return s
	}
	keep := n - 3
	head := (keep*2 + 2) / 3
	return string(rs[:head]) + "..." + string(rs[len(rs)-(keep-head):])
}

// clipAround fits a status line s into n runes by shortening the game name
// in it (clipMiddle) and keeping the words around it whole: what happened
// is at the ends ("copied ...", "... copy stopped after 2 of 4 files"). A
// line without the name, or with no room left for it, is cut from the end
// (clipText).
func clipAround(s, name string, n int) string {
	s, name = ascii(s), ascii(name)
	if runeLen(s) <= n {
		return s
	}
	i := strings.Index(s, name)
	if name == "" || i < 0 {
		return clipText(s, n)
	}
	before, after := s[:i], s[i+len(name):]
	room := n - runeLen(before) - runeLen(after)
	if room < 4 {
		return clipText(s, n)
	}
	return before + clipMiddle(name, room) + after
}

// outcomeLines lays out an outcome s in n cells: one line when it fits;
// else two, split after the game's name: what leads up to it and the name
// (shortened in the middle), then the rest ("copied Destruction De...cue" /
// "(14 files) to stash"). The second line is cut from the end if it must
// be. Without the name, or nothing after it: one line (clipAround).
func outcomeLines(s, name string, n int) []string {
	s, name = ascii(s), ascii(name)
	i := strings.Index(s, name)
	if runeLen(s) <= n || name == "" || i < 0 {
		return []string{clipAround(s, name, n)}
	}
	before := s[:i]
	rest := strings.TrimLeft(strings.TrimPrefix(s[i+len(name):], ":"), " ,")
	room := n - runeLen(before)
	if rest == "" || room < 4 {
		return []string{clipAround(s, name, n)}
	}
	return []string{before + clipMiddle(name, room), clipText(rest, n)}
}

// clipRow clips a game list row to n runes. Its last tail bytes (a count,
// "(missing)") stay whole and only the name before them is cut: clipMiddle
// for a game; a set's file (member) sits under its set's row, which names
// the start, so it keeps its indent and its end ("  ...(Track 02).bin").
func clipRow(s string, n, tail int, member bool) string {
	if len([]rune(ascii(s))) <= n {
		return ascii(s)
	}
	clip := clipMiddle
	if member {
		clip = func(s string, n int) string {
			ind := len(s) - len(strings.TrimLeft(s, " "))
			rs := []rune(ascii(s[ind:]))
			if n-ind < 4 || len(rs) <= n-ind {
				return ascii(s)
			}
			return s[:ind] + "..." + string(rs[len(rs)-(n-ind-3):])
		}
	}
	if tail <= 0 || tail >= len(s) || n-tail < 4 {
		return clip(s, n)
	}
	return clip(s[:len(s)-tail], n-tail) + s[len(s)-tail:]
}

// clipKeepEnd is clipMiddle weighted to the end: a set's files share their
// start, so the end ("(Track 02).bin") is what tells them apart. A quarter
// of the room goes to the head.
func clipKeepEnd(s string, n int) string {
	s = ascii(s)
	rs := []rune(s)
	if len(rs) <= n || n < 4 {
		return s
	}
	keep := n - 3
	head := keep / 4
	return string(rs[:head]) + "..." + string(rs[len(rs)-(keep-head):])
}
