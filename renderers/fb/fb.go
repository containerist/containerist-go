// Package fb is a framebuffer renderer: CTN → PNG image bytes.
//
// Proves out the Containerist 5.2 architectural promise: the same CTN
// the html renderer turns into HTML, the fb renderer turns into a
// rendered raster image. One Core, one place, two surface formats.
//
// Designed for the on-device screen use case (e.g. a 480×320 TFT
// connected to a RooK), but the output (PNG) is universally
// inspectable via a browser - making it easy to verify visually
// without writing to actual framebuffer hardware.
//
// Layout: title bar at top, then a vertical stack of block renderings.
// Each block gets a colored header (block type) followed by its
// fields and body. Special-case rendering for the well-known block
// types `cartridge-status` and `error`; everything else falls through
// to the generic skin layout.
//
// Text rendering uses `golang.org/x/image/font/basicfont.Face7x13` -
// a fixed-pitch 7×13 ASCII bitmap font built into the x/image module.
// No external font files. Good enough for the spike.
package fb

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"strconv"
	"strings"

	"golang.org/x/image/font"
	"golang.org/x/image/font/basicfont"
	"golang.org/x/image/math/fixed"

	qrcode "github.com/skip2/go-qrcode"

	"containerist"
)

// Response is the renderer's realm-neutral output.
type Response struct {
	Status      int
	ContentType string
	Body        []byte
}

// Renderer renders CTN to a PNG-encoded raster image.
//
// All fields are exported so callers can override defaults
// (canvas size, colors, title) without subclassing.
type Renderer struct {
	Width, Height int
	Background    color.Color
	Foreground    color.Color
	Accent        color.Color
	OnAccent      color.Color // text drawn on top of Accent (e.g. the title bar)
	Secondary     color.Color // secondary accent for list/nav items
	Title         string
}

// New returns a renderer with sensible defaults for a small TFT-shaped
// canvas (480×320, dark theme).
func New() *Renderer {
	return &Renderer{
		Width:      480,
		Height:     320,
		Background: color.RGBA{0x1a, 0x1c, 0x1f, 0xff},
		Foreground: color.RGBA{0xea, 0xea, 0xea, 0xff},
		Accent:     color.RGBA{0x2a, 0xa1, 0x98, 0xff},
		OnAccent:   color.RGBA{0xff, 0xff, 0xff, 0xff},
		Secondary:  color.RGBA{0xc7, 0x7d, 0xff, 0xff},
		Title:      "FLASHER",
	}
}

// RenderPlace composes a Place and draws each block in declaration order.
//
// parts and requestArgs follow the same arg-lifecycle convention as
// the html renderer's RenderPlace.
func (r *Renderer) RenderPlace(c *containerist.Core, p containerist.Place, parts []string, requestArgs map[string]any) Response {
	img := image.NewRGBA(image.Rect(0, 0, r.Width, r.Height))
	draw.Draw(img, img.Bounds(), &image.Uniform{r.Background}, image.Point{}, draw.Src)

	// Title: a slim breadcrumb in the accent color on the normal
	// background — no filled bar; it doesn't need the prominence.
	r.drawText(img, r.Title, 12, 16, r.Accent)

	y := 28

	for _, region := range p.Regions {
		if region.Mode != "fixed" && region.Mode != "" {
			y = r.drawLine(img, fmt.Sprintf("[region %q mode %q: deferred]", region.Name, region.Mode), y, r.Foreground)
			continue
		}

		for _, ref := range region.Containers {
			if ref.Prefix != "" {
				y = r.drawLine(img, fmt.Sprintf("[%s ref: %s - deferred]", ref.Prefix, ref.Name), y, r.Foreground)
				continue
			}

			// Same arg precedence as html renderer.
			args := stringMapToAnyMap(p.Args)
			for k, v := range containerist.ResolveArgs(ref.RawArgs, parts, p.Args) {
				args[k] = v
			}
			for k, v := range requestArgs {
				args[k] = v
			}

			ctn := c.Ctn(ref.Name, args)
			for _, b := range containerist.ParseCTN(ctn) {
				y = r.dispatchBlock(img, b, y)
				if y >= r.Height-8 {
					// Out of vertical space; truncate.
					return r.encode(img)
				}
			}
		}
	}

	return r.encode(img)
}

// dispatchBlock routes a block to a per-type drawing function and
// returns the next y coordinate.
func (r *Renderer) dispatchBlock(img *image.RGBA, b containerist.Block, y int) int {
	switch b.Type {
	case "cartridge-status":
		return r.drawCartridgeStatus(img, b, y)
	case "error":
		return r.drawError(img, b, y)
	case "flash-message":
		return r.drawFlashMessage(img, b, y)
	case "screen-systems":
		return r.drawScreenSystems(img, b, y)
	case "wifi-status":
		return r.drawWifiStatus(img, b, y)
	case "wifi-list":
		return r.drawWifiList(img, b, y)
	case "retropie-systems":
		return r.drawRetropieSystems(img, b, y)
	case "retropie-games":
		return r.drawRetropieGames(img, b, y)
	case "flash-form":
		return r.drawLine(img, "[ flash-form - interactive only ]", y+4, color.RGBA{0x66, 0x66, 0x66, 0xff}) + 4
	case "redirect", "content-type", "session", "flash", "title":
		// Side-effect acts - no visible output on the screen.
		return y
	default:
		return r.drawGenericBlock(img, b, y)
	}
}

// drawCartridgeStatus renders a colored state indicator + key flags.
func (r *Renderer) drawCartridgeStatus(img *image.RGBA, b containerist.Block, y int) int {
	state := readStringField(b.Fields, "state")
	stateColor := r.Foreground
	switch state {
	case "absent":
		stateColor = color.RGBA{0x99, 0x99, 0x99, 0xff}
	case "present":
		stateColor = color.RGBA{0xb5, 0x89, 0x00, 0xff}
	case "retropie":
		stateColor = r.Accent
	case "busy":
		stateColor = color.RGBA{0xdc, 0x32, 0x2f, 0xff}
	}

	// State stripe down the left edge.
	stripe := image.Rect(0, y, 4, y+44)
	draw.Draw(img, stripe, &image.Uniform{stateColor}, image.Point{}, draw.Src)

	r.drawText(img, "CARTRIDGE", 12, y+12, color.RGBA{0x99, 0x99, 0x99, 0xff})

	label := ""
	switch state {
	case "absent":
		label = "no cartridge inserted"
	case "present":
		label = "cartridge present"
	case "retropie":
		label = "RetroPie cartridge"
	case "busy":
		label = "FLASHING…"
	default:
		label = state
	}
	r.drawTextLarge(img, label, 12, y+32, stateColor)

	y += 50

	// Tiny flag readout: present / mounted / retropie / busy
	flagsLine := fmt.Sprintf("present=%s  mounted=%s  retropie=%s  busy=%s",
		readStringField(b.Fields, "presentLabel"),
		readStringField(b.Fields, "mountedLabel"),
		readStringField(b.Fields, "isRetroPieLabel"),
		readStringField(b.Fields, "busyLabel"),
	)
	r.drawText(img, flagsLine, 12, y+10, color.RGBA{0x88, 0x88, 0x88, 0xff})
	y += 18

	// Systems list (one line per).
	if systems, ok := b.Fields.(map[string]any)["systems"].([]any); ok {
		for _, s := range systems {
			m, ok := s.(map[string]any)
			if !ok {
				continue
			}
			sys, _ := m["system"].(string)
			fc, _ := m["filecount"].(string)
			line := fmt.Sprintf("  %s - %s file(s)", sys, fc)
			r.drawText(img, line, 12, y+10, r.Secondary)
			y += 14
		}
	}

	return y + 8
}

// drawError renders a red-bordered error banner.
func (r *Renderer) drawError(img *image.RGBA, b containerist.Block, y int) int {
	code := readStringField(b.Fields, "code")
	msg := readStringField(b.Fields, "message")
	red := color.RGBA{0xdc, 0x32, 0x2f, 0xff}

	stripe := image.Rect(0, y, 4, y+32)
	draw.Draw(img, stripe, &image.Uniform{red}, image.Point{}, draw.Src)

	r.drawText(img, "ERROR "+code, 12, y+12, red)
	r.drawText(img, msg, 12, y+26, r.Foreground)
	return y + 40
}

// drawFlashMessage renders a notice or error banner from a flash entry.
func (r *Renderer) drawFlashMessage(img *image.RGBA, b containerist.Block, y int) int {
	kind := readStringField(b.Fields, "kind")
	bg := color.RGBA{0x2a, 0xa1, 0x98, 0xff}
	if kind == "error" {
		bg = color.RGBA{0xdc, 0x32, 0x2f, 0xff}
	}
	stripe := image.Rect(0, y, 4, y+20)
	draw.Draw(img, stripe, &image.Uniform{bg}, image.Point{}, draw.Src)
	r.drawText(img, b.Body, 12, y+12, r.Foreground)
	return y + 26
}

// drawGenericBlock renders any block whose type lacks a dedicated
// drawer. Shows the type label, then key=value pairs from Fields,
// then the body - whatever's present.
func (r *Renderer) drawGenericBlock(img *image.RGBA, b containerist.Block, y int) int {
	r.drawText(img, "["+b.Type+"]", 12, y+10, color.RGBA{0x99, 0x99, 0x99, 0xff})
	y += 14
	if m, ok := b.Fields.(map[string]any); ok {
		for k, v := range m {
			if k == "body" || strings.HasPrefix(k, "has") {
				continue
			}
			line := fmt.Sprintf("  %s = %v", k, v)
			for _, w := range wrapLines(line, (r.Width-24)/7) {
				r.drawText(img, w, 12, y+10, r.Foreground)
				y += 14
			}
		}
	}
	if b.Body != "" {
		for _, line := range wrapLines(b.Body, (r.Width-24)/7) {
			r.drawText(img, line, 12, y+10, r.Foreground)
			y += 14
		}
	}
	return y + 4
}

// The screen tower is a two-group accordion (GAMES + SYSTEM) drawn as a
// fixed-height stack of layers. These describe one layer each.
const (
	towerHeight = 7 // the tower is always this many layers tall
	gamesWindow = 5 // visible game-system slots when GAMES is expanded (= towerHeight - GAMES header - SYSTEM tab)
)

const (
	kHeader = iota // a group header: GAMES (label) or SYSTEM (selectable)
	kItem          // a selectable floor (a game system or an OS sub-item)
	kMore          // a "+N more" scroll indicator
	kEmpty         // an empty, unselectable filler floor
)

// towerFloor is one navigable floor's identity + display label.
type towerFloor struct{ ID, Label string }

// towerRow is one rendered layer of the tower.
type towerRow struct {
	kind             int
	label            string
	active           bool // the selected floor (bright yellow)
	open             bool // active group's header (dark yellow) vs collapsed tab (grey)
	hint             int  // collapsed-tab chevron: -1 opens above, +1 opens below
	moreDir, moreCnt int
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
// empty floors to the fixed height.
func buildTowerRows(selected, gamesLabel string, systems, osItems []towerFloor) []towerRow {
	// Home (the seam): the cartridge is shut — GAMES tab on top, SYSTEM tab
	// at the bottom, an empty face between (the explore prompt is drawn
	// over it). ↑ opens GAMES, ↓ opens SYSTEM.
	if selected == "home" {
		rows := []towerRow{{kind: kHeader, label: gamesLabel, hint: -1}}
		for len(rows) < towerHeight-1 {
			rows = append(rows, towerRow{kind: kEmpty})
		}
		return append(rows, towerRow{kind: kHeader, label: "SYSTEM", hint: 1})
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
			return towerRow{kind: kItem, label: strings.ToUpper(systems[i].Label), active: systems[i].ID == selected}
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
		rows = append(rows, towerRow{kind: kHeader, label: "SYSTEM", hint: 1})
	} else {
		// Scent: GAMES stays the top floor (↑ passes through home).
		rows = append(rows, towerRow{kind: kHeader, label: gamesLabel, hint: -1})
		rows = append(rows, towerRow{kind: kHeader, label: "SYSTEM", open: true, active: selected == "os"})
		for _, it := range osItems {
			rows = append(rows, towerRow{kind: kItem, label: strings.ToUpper(it.Label), active: it.ID == selected})
		}
		for len(rows) < towerHeight {
			rows = append(rows, towerRow{kind: kEmpty})
		}
	}
	return rows
}

// drawScreenSystems renders the "cartridge tower" screen: systems as
// stacked floors of the cartridge (selected one highlighted) on the
// left, and the selected system's games in a side panel on the right.
func (r *Renderer) drawScreenSystems(img *image.RGBA, b containerist.Block, top int) int {
	f, _ := b.Fields.(map[string]any)
	selected := readStringField(b.Fields, "selected")
	// Focus: "left" = the tower, "right" = the panel list. panelIndex is
	// the selected item within the right panel.
	focusRight := readStringField(b.Fields, "focus") == "right"
	panelIndex := readIntField(b.Fields, "panelIndex")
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
	fill := func(x0, y0, x1, y1 int, c color.Color) {
		draw.Draw(img, image.Rect(x0, y0, x1, y1), &image.Uniform{c}, image.Point{}, draw.Src)
	}
	lhline := func(x0, x1, yy int, c color.Color) { fill(x0, yy, x1, yy+1, c) }

	// ── left: the cartridge as an isometric tower ──────────────────
	// Front rectangle + a right-side plane sheared up-right 2:1 (depth) +
	// a top face (roof). Drawn top-anchored from a fixed roof so the GAMES
	// header stays put across an accordion switch. See cartridge.svg.
	tx, tw := 20, 150
	floorH := 30
	depth := 34 // side-face depth; rise = depth/2 (the 2:1 shear)
	fr := tx + tw

	selSide := color.RGBA{0xae, 0x95, 0x00, 0xff}    // selected item's shaded side
	darkSide := color.RGBA{0x06, 0x06, 0x08, 0xff}   // shaded side of a dark floor
	panelFront := color.RGBA{0x18, 0x18, 0x1e, 0xff} // collapsed-tab front
	panelSide := color.RGBA{0x10, 0x10, 0x14, 0xff}  // collapsed-tab shaded side
	panelTopC := color.RGBA{0x24, 0x24, 0x2c, 0xff}  // roof (lit top)
	hdrFront := color.RGBA{0xae, 0x95, 0x00, 0xff}   // active group header front (dark yellow)
	hdrSide := color.RGBA{0x6e, 0x5e, 0x00, 0xff}    // its shaded side

	// The tower layers (pure layout logic, unit-tested in fb_test.go).
	gamesLabel := strings.ToUpper(readStringField(b.Fields, "name"))
	if gamesLabel == "" {
		gamesLabel = "GAMES"
	}
	var systems []towerFloor
	for _, s := range asSlice(f["systems"]) {
		name := mstr(s, "system")
		systems = append(systems, towerFloor{ID: name, Label: name})
	}
	var osItems []towerFloor
	for _, it := range asSlice(f["osItems"]) {
		osItems = append(osItems, towerFloor{ID: mstr(it, "id"), Label: mstr(it, "label")})
	}
	rows := buildTowerRows(selected, gamesLabel, systems, osItems)

	// Vertically centre the tower in the screen. Its visual extent runs
	// from the roof's top (depth/2 above the front) to the front bottom;
	// centring that bounding box sits the front a touch low, balancing the
	// roof's weight up top.
	boundingH := len(rows)*floorH + depth/2
	towerTop := (r.Height-boundingH)/2 + depth/2
	towerBot := towerTop + len(rows)*floorH

	// sideBand fills the right-side parallelogram for a front band [yA,yB).
	sideBand := func(yA, yB int, c color.Color) {
		for i := 0; i <= depth; i++ {
			s := i / 2
			fill(fr+i, yA-s, fr+i+1, yB-s, c)
		}
	}
	// diagFrom draws a 2px receding edge/groove up-right (2:1) from (x,y).
	diagFrom := func(x, y int, c color.Color) {
		for i := 0; i <= depth; i++ {
			s := i / 2
			fill(x+i, y-s, x+i+1, y-s+2, c)
		}
	}
	// roof fills the top face: the front-top edge sheared up-right.
	roof := func(y int, c color.Color) {
		for i := 0; i <= depth; i++ {
			s := i / 2
			fill(tx+i, y-s, fr+i, y-s+2, c)
		}
	}
	tri := func(cx, y, dir int, c color.Color) { r.drawTri(img, cx, y, dir, c) }

	rowSide := func(rw towerRow) color.Color {
		switch {
		case rw.active && focusRight:
			return hdrSide // parked selection (focus is in the panel)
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

	// right-side faces first (so the front edges sit on top of them)
	for j, rw := range rows {
		y0 := towerTop + j*floorH
		sideBand(y0, y0+floorH, rowSide(rw))
	}
	roof(towerTop, panelTopC)

	// fronts: each row's face + groove, then its content.
	for j, rw := range rows {
		y0 := towerTop + j*floorH
		var front, txt color.Color
		switch {
		case rw.active && focusRight:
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
		diagFrom(fr, y0, line)       // groove receding onto the side

		switch rw.kind {
		case kEmpty:
			// an empty cartridge slot — groove only, no content.
		case kMore:
			tri(tx+20, y0+12, rw.moreDir, muted)
			r.drawText(img, fmt.Sprintf("+%d more", rw.moreCnt), tx+34, y0+20, muted)
		case kHeader:
			// group headers use the large font: its wider letter tracking
			// reads better than the squeezed normal font.
			r.drawTextLarge(img, rw.label, tx+14, y0+21, txt)
			if rw.active {
				r.drawText(img, ">", fr-16, y0+20, txt)
				r.drawText(img, ">", fr-15, y0+20, txt)
			} else if rw.hint != 0 { // collapsed tab → which way it opens
				tri(fr-22, y0+13, rw.hint, muted)
			}
		case kItem:
			r.drawText(img, rw.label, tx+14, y0+20, txt)
			if rw.active {
				r.drawText(img, ">", fr-16, y0+20, txt)
				r.drawText(img, ">", fr-15, y0+20, txt) // faux-bold chevron
			}
		}
	}

	// outline: front rectangle + receding edges + roof back edges
	lhline(tx, fr, towerTop, line)
	lhline(tx, fr, towerBot, line)
	fill(tx, towerTop, tx+1, towerBot, line)
	fill(fr-1, towerTop, fr, towerBot, line)
	diagFrom(fr, towerTop, line)
	diagFrom(fr, towerBot-1, line)
	diagFrom(tx, towerTop, line)
	lhline(tx+depth, fr+depth, towerTop-depth/2, line) // roof back edge
	fill(fr+depth, towerTop-depth/2, fr+depth+1, towerBot-depth/2, line)

	// Home: the explore prompt on the cartridge's (empty) face.
	if selected == "home" {
		lines := []string{"press up/down", "to explore", "cartridge"}
		midY := (towerTop + floorH + towerBot - floorH) / 2 // centre of the empty middle
		lineH := 20
		startY := midY - lineH + 4
		cx := (tx + fr) / 2
		for i, ln := range lines {
			r.drawText(img, ln, cx-len(ln)*7/2, startY+i*lineH, muted)
		}
	}

	// Connection status pinned to the bottom. The rook is single-radio, so
	// it's either on an upstream network OR serving its own hotspot:
	//   upstream joined      → "Wi-Fi: <ssid>"               (active)
	//   hotspot, ≥1 device   → "Hotspot: <ssid> (N connected)" (active)
	//   hotspot, no device   → "Hotspot: <ssid> (waiting)"     (muted)
	//   neither              → "Wi-Fi: not connected"          (muted)
	{
		wy := r.Height - 12
		upSSID := readStringField(b.Fields, "ssid")
		upConnected := readStringField(b.Fields, "connected") != ""
		hsActive := readStringField(b.Fields, "hotspotActive") != ""
		hsSSID := readStringField(b.Fields, "hotspotSsid")
		hsClients := readIntField(b.Fields, "hotspotClients")

		label, val := "Wi-Fi:", "not connected"
		var valColor color.Color = muted
		switch {
		case upConnected && upSSID != "":
			val, valColor = upSSID, r.Accent
		case hsActive && hsClients > 0:
			label, valColor = "Hotspot:", r.Accent
			val = fmt.Sprintf("%s (%d connected)", hsSSID, hsClients)
		case hsActive:
			label = "Hotspot:"
			val = hsSSID + " (waiting)"
		}
		r.drawText(img, label, tx, wy, muted)
		r.drawText(img, val, tx+(len(label)+1)*7, wy, valColor)
	}

	// ── right: panel for the selected floor ────────────────────────
	// Anchored high (just under the title breadcrumb), independent of the
	// now-centred tower, so the list keeps its full odd row count (a
	// scrolled selection always sits dead-centre — see drawPanelList).
	px := 244
	panelTop := top - 12
	switch {
	case selected == "os":
		r.drawSystemPanel(img, b, px, panelTop, muted, line)
	case selected == "home", selected == "os:connect":
		r.drawConnectPanel(img, b, px, panelTop, muted, line)
	case selected == "os:clone":
		r.drawClonePanel(img, b, px, panelTop, muted, line)
	case selected == "os:wifi":
		r.drawPanelList(img, "WI-FI", strSlice(asSlice(f["networks"]), "ssid"), panelIndex, focusRight, px, panelTop, muted, line)
	default: // a game system
		r.drawPanelList(img, strings.ToUpper(selected), strSlice(asSlice(f["games"]), "name"), panelIndex, focusRight, px, panelTop, muted, line)
	}
	return r.Height
}

// drawPanelList renders a right-panel list (games, Wi-Fi networks) with
// the same windowed-scroll pattern as the tower: a fixed visible window
// centred on the selection with "+N more" indicators at clipped edges.
// The selected item is yellow when the panel has focus; every selectable
// item is otherwise violet.
func (r *Renderer) drawPanelList(img *image.RGBA, title string, items []string, sel int, focused bool, px, panelTop int, muted, line color.Color) {
	r.drawTextLarge(img, title, px, panelTop+18, r.Accent)
	hline(img, px, r.Width-12, panelTop+27, r.Foreground)

	top := panelTop + 44
	if len(items) == 0 {
		r.drawText(img, "(empty)", px, top, muted)
		return
	}
	const rowH = 22
	win := (r.Height - 12 - top) / rowH
	if win < 1 {
		win = 1
	}
	if win > 1 && win%2 == 0 {
		win-- // odd window → a scrolled selection always sits dead-centre
	}
	y := top
	for _, sl := range windowList(len(items), sel, win) {
		if sl.index < 0 { // "+N more" indicator
			r.drawTri(img, px+4, y-7, sl.moreDir, muted)
			r.drawText(img, fmt.Sprintf("+%d more", sl.moreCnt), px+16, y, muted)
			y += rowH
			continue
		}
		c := r.Secondary // violet: selectable but not selected
		if focused && sl.index == sel {
			c = r.Accent // yellow: the focused selection (no ">" — nothing to action yet)
		}
		r.drawText(img, items[sl.index], px, y, c)
		hline(img, px, r.Width-12, y+9, line)
		y += rowH
	}
}

// drawSystemPanel renders the SYSTEM landing view: what the OS is and a
// quick summary of the cartridge. Shown when the SYSTEM header itself is
// selected (before drilling into a sub-item).
func (r *Renderer) drawSystemPanel(img *image.RGBA, b containerist.Block, px, panelTop int, muted, line color.Color) {
	r.drawTextLarge(img, "SYSTEM", px, panelTop+18, r.Accent)
	hline(img, px, r.Width-12, panelTop+27, r.Foreground)

	y := panelTop + 46
	osName := readStringField(b.Fields, "osName")
	if osName == "" {
		osName = "RetroPie"
	}
	r.drawText(img, "OS:", px, y, muted)
	r.drawText(img, osName, px+4*7, y, r.Foreground)
	y += 24

	summary := readStringField(b.Fields, "osSummary")
	if summary != "" {
		r.drawText(img, summary, px, y, r.Secondary)
	}
}

// drawClonePanel renders the "Clone cartridge" view: the X-Copy-style
// clone action. Informational for now — there's no clone flow wired yet.
func (r *Renderer) drawClonePanel(img *image.RGBA, b containerist.Block, px, panelTop int, muted, line color.Color) {
	r.drawTextLarge(img, "CLONE CARTRIDGE", px, panelTop+18, r.Accent)
	hline(img, px, r.Width-12, panelTop+27, r.Foreground)
	y := panelTop + 46
	r.drawText(img, "Clone this cartridge onto", px, y, r.Foreground)
	y += 18
	r.drawText(img, "a blank RooK cartridge.", px, y, r.Foreground)
	y += 28
	r.drawText(img, "(not available yet)", px, y, muted)
}

// drawConnectPanel renders the settings/connect view in the right panel:
// the rook's hotspot SSID to join, the URL to point a browser at, and a
// Wi-Fi-join QR a phone can scan. Shown when the "OS: RETROPIE" base is
// the selection.
func (r *Renderer) drawConnectPanel(img *image.RGBA, b containerist.Block, px, panelTop int, muted, line color.Color) {
	ssid := readStringField(b.Fields, "connectSsid")
	url := readStringField(b.Fields, "connectUrl")
	qr := readStringField(b.Fields, "connectQr")

	r.drawTextLarge(img, "HOTSPOT CONNECT", px, panelTop+18, r.Accent)
	hline(img, px, r.Width-12, panelTop+27, r.Foreground)

	y := panelTop + 44
	// label + value pairs.
	pair := func(label, value string, valueColor color.Color) {
		r.drawText(img, label, px, y, muted)
		y += 13
		if value == "" {
			value = "—"
		}
		r.drawText(img, value, px, y, valueColor)
		y += 22
	}
	pair("JOIN WI-FI", ssid, r.Foreground)
	pair("THEN BROWSE TO", url, r.Accent)

	// Wi-Fi-join QR, centred in the remaining panel width.
	if qr != "" {
		size := 116
		qx := px + (r.Width-12-px-size)/2
		r.drawQR(img, qr, qx, y+2, size)
		r.drawText(img, "scan to join Wi-Fi", px, y+size+18, muted)
	}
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

// drawWifiStatus renders the current Wi-Fi connection (or "not connected").
func (r *Renderer) drawWifiStatus(img *image.RGBA, b containerist.Block, y int) int {
	r.drawText(img, "WIFI", 12, y+12, color.RGBA{0x99, 0x99, 0x99, 0xff})
	y += 18
	connected := readStringField(b.Fields, "connected") != ""
	ssid := readStringField(b.Fields, "ssid")
	if connected && ssid != "" {
		r.drawText(img, "  Wi-Fi: ", 12, y+10, color.RGBA{0x88, 0x88, 0x88, 0xff})
		r.drawText(img, ssid, 12+9*7, y+10, r.Accent)
	} else {
		r.drawText(img, "  Wi-Fi: not connected", 12, y+10, color.RGBA{0x99, 0x99, 0x99, 0xff})
	}
	return y + 22
}

// drawWifiList renders a stacked list of SSIDs.
func (r *Renderer) drawWifiList(img *image.RGBA, b containerist.Block, y int) int {
	r.drawText(img, "WIFI", 12, y+12, color.RGBA{0x99, 0x99, 0x99, 0xff})
	y += 18

	networks, _ := b.Fields.(map[string]any)["networks"].([]any)
	if len(networks) == 0 {
		r.drawText(img, "  (no networks visible yet)", 12, y+10, color.RGBA{0x99, 0x99, 0x99, 0xff})
		return y + 18
	}

	for _, n := range networks {
		m, ok := n.(map[string]any)
		if !ok {
			continue
		}
		ssid, _ := m["ssid"].(string)
		r.drawText(img, "  * "+ssid, 12, y+10, r.Foreground)
		y += 14
	}
	return y + 6
}

// drawRetropieSystems renders the system list with file counts.
func (r *Renderer) drawRetropieSystems(img *image.RGBA, b containerist.Block, y int) int {
	r.drawText(img, "RETROPIE SYSTEMS", 12, y+12, color.RGBA{0x99, 0x99, 0x99, 0xff})
	y += 18

	if systems, ok := b.Fields.(map[string]any)["systems"].([]any); ok {
		for _, s := range systems {
			m, ok := s.(map[string]any)
			if !ok {
				continue
			}
			sys, _ := m["system"].(string)
			fc, _ := m["filecount"].(string)
			r.drawText(img, fmt.Sprintf("  * %s  (%s file(s))", sys, fc), 12, y+10, r.Foreground)
			y += 14
		}
	}
	if empty, ok := b.Fields.(map[string]any)["emptySystems"].([]any); ok && len(empty) > 0 {
		r.drawText(img, "  empty:", 12, y+10, color.RGBA{0x88, 0x88, 0x88, 0xff})
		y += 14
		for _, e := range empty {
			if s, ok := e.(string); ok {
				r.drawText(img, "    * "+s, 12, y+10, color.RGBA{0x88, 0x88, 0x88, 0xff})
				y += 14
			}
		}
	}
	return y + 6
}

// drawRetropieGames renders the per-system game list.
func (r *Renderer) drawRetropieGames(img *image.RGBA, b containerist.Block, y int) int {
	system := readStringField(b.Fields, "system")
	r.drawText(img, "GAMES - "+strings.ToUpper(system), 12, y+12, color.RGBA{0x99, 0x99, 0x99, 0xff})
	y += 18

	games, _ := b.Fields.(map[string]any)["games"].([]any)
	if len(games) == 0 {
		r.drawText(img, "  (no games)", 12, y+10, color.RGBA{0x99, 0x99, 0x99, 0xff})
		return y + 14
	}
	for _, g := range games {
		m, ok := g.(map[string]any)
		if !ok {
			continue
		}
		name, _ := m["name"].(string)
		r.drawText(img, "  * "+name, 12, y+10, r.Foreground)
		y += 14
	}
	return y + 6
}

func (r *Renderer) drawLine(img *image.RGBA, text string, y int, c color.Color) int {
	r.drawText(img, text, 12, y+10, c)
	return y + 16
}

func (r *Renderer) drawText(img *image.RGBA, text string, x, y int, c color.Color) {
	d := &font.Drawer{
		Dst:  img,
		Src:  &image.Uniform{c},
		Face: basicfont.Face7x13,
		Dot:  fixed.P(x, y),
	}
	d.DrawString(text)
}

// drawTextLarge draws the same 7×13 font but doubled in width for a
// "big" effect - basicfont has no large face built in.
func (r *Renderer) drawTextLarge(img *image.RGBA, text string, x, y int, c color.Color) {
	for i, ch := range text {
		r.drawText(img, string(ch), x+i*12, y, c)
		r.drawText(img, string(ch), x+i*12+1, y, c) // simple "bold" via x+1 overdraw
	}
}

func (r *Renderer) encode(img *image.RGBA) Response {
	var buf bytes.Buffer
	_ = png.Encode(&buf, img)
	return Response{
		Status:      200,
		ContentType: "image/png",
		Body:        buf.Bytes(),
	}
}

func readStringField(fields any, key string) string {
	m, ok := fields.(map[string]any)
	if !ok {
		return ""
	}
	if s, ok := m[key].(string); ok {
		return s
	}
	return ""
}

// readIntField parses a field's value as an int (0 if absent/invalid).
func readIntField(fields any, key string) int {
	n, _ := strconv.Atoi(readStringField(fields, key))
	return n
}

func stringMapToAnyMap(in map[string]string) map[string]any {
	out := make(map[string]any, len(in))
	for k, v := range in {
		out[k] = v
	}
	return out
}

// wrapLines splits s into lines no longer than maxCols characters.
// Naive whitespace-aware wrap; good enough for status text.
func wrapLines(s string, maxCols int) []string {
	if maxCols < 1 {
		maxCols = 60
	}
	var out []string
	for _, raw := range strings.Split(s, "\n") {
		line := strings.TrimRight(raw, " \t\r")
		for len(line) > maxCols {
			// Find the last space before maxCols.
			cut := maxCols
			if i := strings.LastIndex(line[:maxCols], " "); i > maxCols/2 {
				cut = i
			}
			out = append(out, line[:cut])
			line = strings.TrimLeft(line[cut:], " ")
		}
		out = append(out, line)
	}
	return out
}
