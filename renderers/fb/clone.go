package fb

import (
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"math"
	"strings"

	"containerist"
)

// The os:clone panel (the clone* fields at the top of screen.go): three
// columns, SOURCE · RAM · TARGET. Each is a cartridge drawn as a floor-less
// tower block (drawBrick) over its block map (drawCloneMap); under them the
// job's status lines and the key hint. The geometry is K's mockup v3 at the
// device's 480x320 (cloneGeometry at scale 1), measured from the panel's own
// origin (px, panelTop); a roomier panel scales the bricks and maps, not the
// text.
const (
	cloneMapCols     = 11 // a map is 11 x 14 cells (rook.CloneCells = 154)
	cloneMapRows     = 14 //
	cloneLinePx      = 14 // px per status line
	cloneStatusLines = 3  // the status lines a state needs (writing: %, time left, steps)
	cloneMaxScale    = 3  // the bricks and maps grow no further
)

// cloneGeo is the panel's geometry at one scale.
type cloneGeo struct {
	s       float64 // the scale (1 = the mockup)
	pitch   int     // px between the columns' left edges (first at px+4)
	bw, bh  int     // a brick's front
	d       int     // its receding side (rise d/2)
	by, my  int     // the bricks' front top, the maps' top
	cell    int     // a map cell, then 1 px of gap
	textTop int     // the first status line's baseline
}

// cloneGeometry scales the mockup (bricks at panelTop+60, maps at +136,
// status at +232) to fill the panel: the largest scale in 1..cloneMaxScale
// at which the columns fit the width and the maps leave the status lines
// and the key hint their room.
func cloneGeometry(w, h, px, panelTop int) cloneGeo {
	at := func(s float64) cloneGeo {
		n := func(v float64) int { return int(math.Round(v * s)) }
		g := cloneGeo{s: s, pitch: n(80), bw: n(40), bh: n(50), d: 2 * n(6), cell: int(5 * s)}
		g.by = panelTop + 34 + n(26)
		g.my = g.by + g.bh + 26
		g.textTop = g.my + cloneMapRows*(g.cell+1) + 12
		return g
	}
	fits := func(g cloneGeo) bool {
		width := px + 4 + 2*g.pitch + max(g.bw+g.d, cloneMapCols*(g.cell+1)+3)
		return width <= w-12 && g.textTop+(cloneStatusLines-1)*cloneLinePx <= h-42
	}
	g := at(1)
	for s := 1.25; s <= cloneMaxScale; s += 0.25 {
		next := at(s)
		if !fits(next) {
			break
		}
		g = next
	}
	return g
}

var (
	cloneTeal    = color.RGBA{0x2a, 0xa1, 0x98, 0xff} // RAM: outline, fill, map
	cloneGreen   = color.RGBA{0x5f, 0xd0, 0x68, 0xff} // the target's written cells
	clonePlate   = color.RGBA{0xf2, 0xf2, 0xf2, 0xff} // the label plate
	cloneYelSide = color.RGBA{0xae, 0x95, 0x00, 0xff} // a yellow brick's side (the tower's selSide)
	cloneGrey    = brickColors{front: color.RGBA{0x3c, 0x3c, 0x46, 0xff}, side: color.RGBA{0x24, 0x24, 0x2c, 0xff}, roof: color.RGBA{0x50, 0x50, 0x5a, 0xff}}
)

// Map cell colours (rook's cell chars: ' ' unknown, '.' empty, 'd' data,
// 'r' read, 'w' written, '*' the current cell), lit and dimmed (the
// column's cartridge is out of the reader).
var (
	cellUnknown = color.RGBA{0x11, 0x11, 0x14, 0xff}
	cellEmpty   = color.RGBA{0x1e, 0x1e, 0x24, 0xff}
	cellData    = color.RGBA{0x55, 0x55, 0x5f, 0xff}
	cellDataDim = color.RGBA{0x2a, 0x2a, 0x30, 0xff}
	cellReadDim = color.RGBA{0x6e, 0x5e, 0x00, 0xff} // the tower's hdrSide
	cellWDim    = color.RGBA{0x2f, 0x68, 0x34, 0xff}
)

// brickColors are a solid brick's three faces.
type brickColors struct{ front, side, roof color.Color }

// brick is one column's cartridge. ghost: not in the reader (or no
// cartridge): a dashed outline in edge, the label in edge. Solid: the
// faces, a label plate with the code, filled from the legs up by fill to
// frac (0..1).
type brick struct {
	ghost  bool
	edge   color.Color // ghost outline
	faces  brickColors
	label  string
	fill   color.Color
	frac   float64
	onFill string // ghost: a label drawn on a full fill instead (the image's size)
}

// drawBrick draws a cartridge at front top-left (x, y) in g's size: the
// tower's 2:1 arithmetic (side face, receding edges, sheared roof) at g.d,
// no studs, outlined in line like the tower. The plate keeps the text's
// height.
func (r *Renderer) drawBrick(img *image.RGBA, x, y int, b brick, line color.Color, g cloneGeo) {
	w, h, d := g.bw, g.bh, g.d
	fr := x + w
	pt := y + int(math.Round(7*g.s)) // the plate's top
	fill := func(x0, y0, x1, y1 int, c color.Color) {
		draw.Draw(img, image.Rect(x0, y0, x1, y1), &image.Uniform{c}, image.Point{}, draw.Src)
	}
	dot := func(px, py int, c color.Color) { fill(px, py, px+1, py+1, c) }
	label := func(s string, baseline int, c color.Color) {
		s = clipText(s, (w-4)/7)
		r.drawText(img, s, x+(w-len(s)*7)/2, baseline, c)
	}

	if b.ghost {
		on := func(k int) bool { return (k>>1)%2 == 0 } // 2-px runs
		for k := x; k < fr; k++ {
			if on(k) {
				dot(k, y, b.edge)
				dot(k, y+h-1, b.edge)
			}
		}
		for k := y; k < y+h; k++ {
			if on(k) {
				dot(x, k, b.edge)
				dot(fr-1, k, b.edge)
				dot(fr+d, k-d/2, b.edge)
			}
		}
		for i := 0; i <= d; i++ {
			if on(i) {
				s := i / 2
				dot(fr+i, y-s, b.edge)
				dot(x+i, y-s, b.edge)
				dot(fr+i, y+h-1-s, b.edge)
			}
		}
		for k := x + d; k < fr+d; k++ {
			if on(k) {
				dot(k, y-d/2, b.edge)
			}
		}
		if b.frac > 0 {
			fh := int(float64(h-2)*b.frac + 0.5)
			fill(x+2, y+h-1-fh, fr-2, y+h-1, b.fill)
		}
		if b.frac >= 1 && b.onFill != "" {
			label(b.onFill, pt+14, r.Background)
		} else if b.label != "" {
			label(b.label, pt+14, b.edge)
		}
		return
	}

	for i := 0; i <= d; i++ { // side face
		fill(fr+i, y-i/2, fr+i+1, y+h-i/2, b.faces.side)
	}
	fill(x, y, fr, y+h, b.faces.front)
	if b.frac > 0 { // filling from the legs up
		fh := int(float64(h)*b.frac + 0.5)
		fill(x, y+h-fh, fr, y+h, b.fill)
	}
	for i := 0; i <= d; i++ { // roof: the front's top edge sheared up
		fill(x+i, y-i/2, fr+i, y-i/2+1, b.faces.roof)
	}
	fill(x+3, pt, fr-3, pt+15, clonePlate)
	if b.label != "" {
		label(b.label, pt+12, color.Black)
	}
	fill(x+w/2-1, y+h-int(math.Round(17*g.s)), x+w/2+1, y+h, line) // the slot between the legs
	// outline, as the tower's
	fill(x, y, fr, y+1, line)
	fill(x, y+h-1, fr, y+h, line)
	fill(x, y, x+1, y+h, line)
	fill(fr-1, y, fr, y+h, line)
	for i := 0; i <= d; i++ {
		s := i / 2
		dot(fr+i, y-s, line)
		dot(fr+i, y+h-1-s, line)
		dot(x+i, y-s, line)
	}
	fill(fr+d, y-d/2, fr+d+1, y+h-d/2, line)
	fill(x+d, y-d/2, fr+d+1, y-d/2+1, line)
}

// drawCloneMap draws a block map (cloneMapCols x cloneMapRows cells, one
// char each, cell px square; missing chars are unknown) at (x, y). read is
// the colour of a read cell (accent on the source, teal in RAM); dim: the
// cartridge is out.
func (r *Renderer) drawCloneMap(img *image.RGBA, x, y, cell int, cells string, read color.Color, dim bool) {
	for k := 0; k < cloneMapCols*cloneMapRows; k++ {
		ch := byte(' ')
		if k < len(cells) {
			ch = cells[k]
		}
		var c color.Color = cellUnknown
		switch {
		case ch == '.' && !dim:
			c = cellEmpty
		case ch == 'd':
			c = cellData
			if dim {
				c = cellDataDim
			}
		case ch == 'r':
			c = read
			if dim {
				c = cellReadDim
			}
		case ch == 'w':
			c = cloneGreen
			if dim {
				c = cellWDim
			}
		case ch == '*':
			c = r.Foreground
			if dim {
				c = color.RGBA{0x88, 0x88, 0x88, 0xff}
			}
		}
		cx, cy := x+(k%cloneMapCols)*(cell+1), y+(k/cloneMapCols)*(cell+1)
		draw.Draw(img, image.Rect(cx, cy, cx+cell, cy+cell), &image.Uniform{c}, image.Point{}, draw.Src)
	}
}

// cloneLine is a status paragraph, wrapped to the panel in its colour.
type cloneLine struct {
	text string
	c    color.Color
	rise bool // the outcome line: it rises into place (motion)
}

// cloneView is what the panel shows for the block's clone* fields: the
// three bricks, which are in the reader, the maps' dimming, the status
// paragraphs and the key hint. Pure (no drawing), so the states are
// unit-tested.
type cloneView struct {
	src, ram, tgt  brick
	srcIn, tgtIn   bool
	srcDim, tgtDim bool
	lines          []cloneLine
	hint           string
	erase          bool // the erase dialog is open
}

// cloneWriteSteps are the write phases after the copy itself (no keys).
var cloneWriteSteps = map[string]string{"growing": "Growing", "ids": "New IDs", "naming": "New name"}

// cloneViewOf reads the block's clone* fields into the view.
func (r *Renderer) cloneViewOf(b containerist.Block, muted color.Color) cloneView {
	f := func(k string) string { return readStringField(b.Fields, k) }
	phase, img := f("clonePhase"), f("cloneImage")
	pct := readIntField(b.Fields, "clonePct")
	var v cloneView
	v.srcIn = f("cloneSrcIn") != ""
	v.tgtIn = f("cloneTgtKind") != ""
	yellow := brickColors{front: r.Accent, side: cloneYelSide, roof: r.Accent}
	or := func(s, def string) string {
		if s == "" {
			return def
		}
		return s
	}

	// SOURCE: solid while in the reader, else dashed with its code.
	v.src = brick{ghost: true, edge: muted, label: or(f("cloneSrcCode"), "?")}
	if v.srcIn {
		v.src = brick{faces: yellow, label: f("cloneSrcCode")}
	}
	v.srcDim = !v.srcIn
	// RAM: teal, dashed, filling while read; full with the image's size.
	v.ram = brick{ghost: true, edge: cloneTeal, fill: cloneTeal}
	switch {
	case phase == "reading":
		v.ram.frac = float64(pct) / 100
	case img != "":
		v.ram.frac, v.ram.onFill = 1, compactSize(img)
	}
	// TARGET: grey with its own code; filling yellow while written; the
	// copy yellow with its new code.
	tgtCode := f("cloneTgtCode")
	v.tgt = brick{ghost: true, edge: muted, label: "?"}
	v.tgtDim = true
	newCode := f("cloneNewCode")
	switch {
	case phase == "writing" || cloneWriteSteps[phase] != "":
		frac := 1.0
		if phase == "writing" {
			frac = float64(pct) / 100
		}
		v.tgt = brick{faces: cloneGrey, label: or(tgtCode, "?"), fill: r.Accent, frac: frac}
		v.tgtIn, v.tgtDim = true, false
	case phase == "checking": // the card in the reader, named from the reseed on
		v.tgt = brick{faces: yellow, label: or(newCode, or(tgtCode, "?"))}
		v.tgtIn, v.tgtDim = true, false
	case (phase == "done" || phase == "unverified") && (!v.tgtIn || newCode == "" || tgtCode == newCode):
		v.tgt = brick{faces: yellow, label: or(newCode, or(tgtCode, "?"))}
		v.tgtDim = !v.tgtIn
	case v.tgtIn:
		v.tgt = brick{faces: cloneGrey, label: or(tgtCode, "?")}
		v.tgtDim = false
	}

	add := func(text string, c color.Color) { v.lines = append(v.lines, cloneLine{text: text, c: c}) }
	// nextTarget is the hint with an image held: OK writes a card in the
	// reader unless it is refused, and then the refusal says why.
	refusal := f("cloneRefusal")
	nextTarget := func(tgtIn bool) string {
		switch {
		case tgtIn && refusal != "":
			add(refusal, errorRed)
		case tgtIn:
			return "OK write  X discard image"
		}
		return "X discard image"
	}
	left := func() {
		if l := f("cloneLeft"); l != "" {
			add(l+" left", muted)
		}
	}
	switch {
	case phase == "reading":
		add(fmt.Sprintf("Reading %d%%", pct), r.Foreground)
		left()
		v.hint = "B cancel"
	case phase == "writing":
		add(fmt.Sprintf("Writing %d%%", pct), r.Foreground)
		left()
		add("then: grow, new IDs, name", muted)
	case cloneWriteSteps[phase] != "":
		add(cloneWriteSteps[phase], r.Foreground)
	case phase == "checking":
		if pct == 0 { // clone_check.sh reports no progress: only the sim's has a %
			add("Checking...", r.Foreground)
		} else {
			add(fmt.Sprintf("Checking %d%%", pct), r.Foreground)
		}
		left()
		v.hint = "B abort"
	case phase == "error" || phase == "stuck":
		reason := f("cloneErr")
		if phase == "error" && img != "" {
			reason = "Write failed: " + strings.TrimSuffix(reason, ".") + ". This card needs to be written again."
		}
		add(reason, errorRed)
		switch {
		case phase == "error" && img != "": // the card can be written again
			v.hint = nextTarget(v.tgtIn)
		case img != "":
			v.hint = "X discard image"
		}
	case phase == "done" || phase == "unverified":
		// one paragraph, so the name follows the label on a short screen
		if phase == "done" {
			add("Cloned: "+or(f("cloneNewName"), newCode), r.Foreground)
		} else {
			add("Cloned, not verified: "+or(f("cloneNewName"), newCode), r.Accent)
		}
		v.hint = "X discard image"
		if v.tgtIn && tgtCode != newCode {
			v.hint = nextTarget(true)
		} else {
			add("Insert the next card.", muted)
		}
	case img != "":
		add("Image ready: "+or(f("cloneSrcCode"), "?")+", "+img+".", r.Foreground)
		switch {
		case v.tgtIn && refusal == "":
			add("Write it onto "+or(f("cloneTgtName"), cloneTargetWords(b)), muted)
		case v.tgtIn: // nextTarget says the refusal
		case v.srcIn:
			add("Eject it, insert the one to write.", muted)
		default:
			add("Reader empty. Insert the one to write.", muted)
		}
		v.hint = nextTarget(v.tgtIn)
	case f("cloneSrcName") != "":
		text := fmt.Sprintf("Read this cartridge: %s, %s", f("cloneSrcName"), gameFilesText(readIntField(b.Fields, "cloneSrcFiles")))
		if used := f("cloneSrcUsed"); used != "" {
			text += ", " + used + " used"
		}
		add(text, r.Foreground)
		v.hint = "OK read"
	default:
		add("Insert the cartridge to clone.", muted)
	}
	// a refusal the panel already says (ok on a refused target) is not repeated
	if msg := f("cloneMsg"); msg != "" && f("cloneDlg") != "erase" && (msg != refusal || !v.tgtIn) {
		c := muted
		if f("cloneMsgErr") != "" {
			c = errorRed
		}
		add(msg, c)
		v.lines[len(v.lines)-1].rise = true
	}
	v.erase = f("cloneDlg") == "erase"
	return v
}

// gameFilesText is "N game files" (one: "1 game file").
func gameFilesText(n int) string {
	if n == 1 {
		return "1 game file"
	}
	return fmt.Sprintf("%d game files", n)
}

// compactSize fits a size label onto a brick: "5.7 GB" → "5.7G".
func compactSize(s string) string {
	return strings.NewReplacer(" GB", "G", " MB", "M").Replace(s)
}

// cloneTargetWords describes the target card in the reader: "142 game
// files, 29.8 GB card" (RetroPie), "blank, 29.8 GB card", "29.8 GB card".
func cloneTargetWords(b containerist.Block) string {
	card := readStringField(b.Fields, "cloneTgtSize") + " card"
	switch readStringField(b.Fields, "cloneTgtKind") {
	case "retropie":
		return gameFilesText(readIntField(b.Fields, "cloneTgtFiles")) + ", " + card
	case "blank":
		return "blank, " + card
	}
	return card
}

// wrapClipped wraps the paragraphs to cols and keeps at most max lines; a
// paragraph that runs past the last line ends it in "...".
func wrapClipped(paras []cloneLine, cols, max int) []cloneLine {
	var out []cloneLine
	for _, p := range paras {
		for _, ln := range wrapWords(ascii(p.text), cols) {
			if len(out) == max {
				last := []rune(out[max-1].text)
				out[max-1].text = string(last[:min(len(last), cols-3)]) + "..."
				return out
			}
			out = append(out, cloneLine{clipText(ln, cols), p.c, p.rise})
		}
	}
	return out
}

// drawClonePanel renders the os:clone floor (spec 2026-12-04-clone,
// decision 10): the three columns, the status lines, the key hint above the
// footer, and the erase dialog over the maps. Cartridge mode: the old
// description and "Clone needs RAM mode". On a short canvas (rio's 512x300)
// the key hint takes the footer line, as a dialog's does, so the status keeps
// its cloneStatusLines; hintRow reports that.
func (r *Renderer) drawClonePanel(img *image.RGBA, b containerist.Block, px, panelTop int, muted, line color.Color) (hintRow bool) {
	right := r.Width - 12
	cols := (right - px) / 7
	r.drawTextLarge(img, "CLONE CARTRIDGE", px, panelTop+18, r.Accent)
	hline(img, px, right, panelTop+27, r.Foreground)
	if readStringField(b.Fields, "cloneNeedsRAM") != "" {
		y := panelTop + 46
		r.drawText(img, "Clone this cartridge onto", px, y, r.Foreground)
		y += 18
		r.drawText(img, "a blank RooK cartridge.", px, y, r.Foreground)
		y += 28
		r.drawText(img, "Clone needs RAM mode", px, y, muted)
		return false
	}

	v := r.cloneViewOf(b, muted)
	g := cloneGeometry(r.Width, r.Height, px, panelTop)
	bricks := []brick{v.src, v.ram, v.tgt}
	in := []bool{v.srcIn, false, v.tgtIn}
	for j, name := range []string{"SOURCE", "RAM", "TARGET"} {
		cx := px + 4 + j*g.pitch
		r.drawBrick(img, cx, g.by, bricks[j], line, g)
		mid := cx + (g.bw+g.d)/2
		c := muted
		if in[j] {
			c = r.Accent
			r.drawTri(img, mid-6, g.by+g.bh+2, -1, r.Accent)
			r.drawTri(img, mid+6, g.by+g.bh+2, -1, r.Accent)
		}
		r.drawText(img, name, mid-len(name)*7/2, g.by+g.bh+19, c)
	}
	mx := px + 4 + 3
	r.drawCloneMap(img, mx, g.my, g.cell, readStringField(b.Fields, "cloneSrcMap"), r.Accent, v.srcDim)
	r.drawCloneMap(img, mx+g.pitch, g.my, g.cell, readStringField(b.Fields, "cloneRamMap"), cloneTeal, false)
	r.drawCloneMap(img, mx+2*g.pitch, g.my, g.cell, readStringField(b.Fields, "cloneTgtMap"), r.Accent, v.tgtDim)

	textTop := g.textTop
	hintY, lines, hintRow := cloneTextLayout(r.Height, textTop)
	if v.erase { // the dialog says it all: no status under it on a tall screen
		r.drawEraseDialog(img, b, px, textTop-232, muted)
		return false // the dialog has its own hint
	}
	rise := readMotion(b).lineDY
	for i, ln := range wrapClipped(v.lines, cols, lines) {
		dy := 0
		if ln.rise {
			dy = rise
		}
		r.drawRising(img, ln.text, px, textTop+i*cloneLinePx, dy, ln.c)
	}
	if v.hint == "" {
		return false // the footer keeps its line
	}
	r.drawText(img, clipText(v.hint, cols), px, hintY, muted)
	return hintRow
}

// cloneTextLayout places the key hint and says how many status lines fit
// above it (each a font line, 12 px, clear of it): the hint just above the
// footer, or on the footer line (hintRow) when that leaves fewer than
// cloneStatusLines. textTop is the first status line's baseline.
func cloneTextLayout(h, textTop int) (hintY, lines int, hintRow bool) {
	fit := func(hintY int) int { return max((hintY-12-textTop)/cloneLinePx+1, 1) }
	hintY = h - 30
	if fit(hintY) < cloneStatusLines {
		hintY, hintRow = h-12, true
	}
	return hintY, fit(hintY), hintRow
}

// drawEraseDialog is the erase confirm over the maps, framed like K's
// mockup: ERASE in red, the target's name and what is on it, then "Type
// <cloneConfirm>:" (the producer's number, verbatim) and a wheel per digit, the one the cursor is on in accent with a
// triangle above it. cloneMsg ("Wrong number") takes the key hint's line.
func (r *Renderer) drawEraseDialog(img *image.RGBA, b containerist.Block, px, panelTop int, muted color.Color) {
	fill := func(x0, y0, x1, y1 int, c color.Color) {
		draw.Draw(img, image.Rect(x0, y0, x1, y1), &image.Uniform{c}, image.Point{}, draw.Src)
	}
	// The box ends at panelTop+276, or 24 px above the canvas's bottom when
	// that is higher (a short screen): clear of the footer. Every row below
	// is laid out from that.
	panelTop = min(panelTop, r.Height-24-276)
	x0, y0, x1, y1 := px-2, panelTop+180, r.Width-6, panelTop+276
	fill(x0, y0, x1, y1, r.Background)
	fill(x0, y0, x1, y0+2, r.Accent)
	fill(x0, y1-2, x1, y1, r.Accent)
	fill(x0, y0, x0+2, y1, r.Accent)
	fill(x1-2, y0, x1, y1, r.Accent)

	tx, cols := px+8, (x1-8-px-8)/7
	for i, ch := range "ERASE" {
		r.drawText(img, string(ch), tx+i*headerPitch, panelTop+198, errorRed)
		r.drawText(img, string(ch), tx+i*headerPitch+1, panelTop+198, errorRed)
	}
	subject := readStringField(b.Fields, "cloneTgtName")
	if subject == "" {
		subject = readStringField(b.Fields, "cloneTgtCode")
	}
	if subject == "" {
		subject = "Card in the reader"
	}
	r.drawText(img, clipMiddle(subject, cols), tx, panelTop+214, r.Foreground)
	r.drawText(img, clipText(cloneTargetWords(b), cols), tx, panelTop+228, muted)

	wheels, confirm := readStringField(b.Fields, "cloneWheels"), readStringField(b.Fields, "cloneConfirm")
	n := len(confirm) // a wheel per digit of the number asked for
	typ := "Type " + confirm + ":"
	r.drawText(img, typ, tx, panelTop+250, r.Foreground)
	cur := readIntField(b.Fields, "cloneWheel")
	for j := 0; j < n; j++ {
		dg := "0"
		if j < len(wheels) {
			dg = wheels[j : j+1]
		}
		bx := tx + (len(typ)+1)*7 + j*18
		c, tc := muted, r.Foreground
		if j == cur {
			c, tc = r.Accent, r.Accent
			r.drawTri(img, bx+7, panelTop+233, -1, r.Accent)
		}
		fill(bx, panelTop+238, bx+14, panelTop+239, c)
		fill(bx, panelTop+254, bx+14, panelTop+255, c)
		fill(bx, panelTop+238, bx+1, panelTop+255, c)
		fill(bx+13, panelTop+238, bx+14, panelTop+255, c)
		r.drawText(img, dg, bx+4, panelTop+250, tc)
	}
	if msg := readStringField(b.Fields, "cloneMsg"); msg != "" {
		c := muted
		if readStringField(b.Fields, "cloneMsgErr") != "" {
			c = errorRed
		}
		r.drawRising(img, clipText(msg, cols), tx, panelTop+268, readMotion(b).lineDY, c)
		return
	}
	r.drawText(img, clipText("OK check  B cancel", cols), tx, panelTop+268, muted)
}
