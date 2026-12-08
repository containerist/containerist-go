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
	"sync"

	"golang.org/x/image/font"
	"golang.org/x/image/font/basicfont"
	"golang.org/x/image/math/fixed"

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
	Title         string      // the top line; "" (the default) draws none: the framework names no instance

	lastMu  sync.Mutex
	last    Response // the last frame RenderPlace drew
	lastKey string   // what it was drawn from (frameKey)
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
	}
}

// RenderPlace composes a Place and draws each block in declaration order.
//
// parts and requestArgs follow the same arg-lifecycle convention as
// the html renderer's RenderPlace.
func (r *Renderer) RenderPlace(c *containerist.Core, p containerist.Place, parts []string, requestArgs map[string]any) Response {
	// Ask every container first: the picture follows from the CTN and the
	// canvas alone, so an unchanged place returns the last frame undrawn.
	var pieces []placePiece
	for _, region := range p.Regions {
		if region.Mode != "fixed" && region.Mode != "" {
			pieces = append(pieces, placePiece{line: fmt.Sprintf("[region %q mode %q: deferred]", region.Name, region.Mode)})
			continue
		}

		for _, ref := range region.Containers {
			if ref.Prefix != "" {
				pieces = append(pieces, placePiece{line: fmt.Sprintf("[%s ref: %s - deferred]", ref.Prefix, ref.Name)})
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

			pieces = append(pieces, placePiece{ctn: c.Ctn(ref.Name, args)})
		}
	}

	key := r.frameKey(pieces)
	r.lastMu.Lock()
	defer r.lastMu.Unlock()
	if r.last.Body != nil && key == r.lastKey {
		return r.last
	}
	r.last, r.lastKey = r.drawPieces(pieces), key
	return r.last
}

// placePiece is one container's CTN, or the line drawn in its stead.
type placePiece struct{ line, ctn string }

// frameKey is everything a frame is drawn from: the canvas and the pieces.
func (r *Renderer) frameKey(pieces []placePiece) string {
	var k strings.Builder
	fmt.Fprintf(&k, "%d %d %v %v %v %v %v %q\n", r.Width, r.Height, r.Background, r.Foreground, r.Accent, r.OnAccent, r.Secondary, r.Title)
	for _, pc := range pieces {
		fmt.Fprintf(&k, "%q %d\n%s", pc.line, len(pc.ctn), pc.ctn)
	}
	return k.String()
}

// drawPieces draws the title and the pieces top to bottom.
func (r *Renderer) drawPieces(pieces []placePiece) Response {
	img := image.NewRGBA(image.Rect(0, 0, r.Width, r.Height))
	draw.Draw(img, img.Bounds(), &image.Uniform{r.Background}, image.Point{}, draw.Src)

	// Title: a slim breadcrumb in the accent color on the normal
	// background — no filled bar; it doesn't need the prominence.
	r.drawText(img, r.Title, 12, 16, r.Accent)

	y := 28
	for _, pc := range pieces {
		if pc.ctn == "" && pc.line != "" {
			y = r.drawLine(img, pc.line, y, r.Foreground)
			continue
		}
		for _, b := range containerist.ParseCTN(pc.ctn) {
			y = r.dispatchBlock(img, b, y)
			if y >= r.Height-8 {
				// Out of vertical space; truncate.
				return r.encode(img)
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

// germanASCII: the 7x13 font is ASCII-only, so every text is drawn the way
// German is written without umlauts: ä is two columns, "ae". An em dash,
// which basicfont lacks (it would draw a box), is "-".
var germanASCII = strings.NewReplacer("—", "-", "ä", "ae", "ö", "oe", "ü", "ue", "Ä", "Ae", "Ö", "Oe", "Ü", "Ue", "ß", "ss")

// ascii is the text as drawText draws it, the one definition: drawText
// applies it, and every helper that counts columns (clipText, clipMiddle,
// wrapLines, cartNameLines) applies it first, so what is measured is what
// is drawn. "·" and "–" stay: drawText gives each one 7px cell, as wide as
// they count.
func ascii(s string) string { return germanASCII.Replace(s) }

func (r *Renderer) drawText(img *image.RGBA, text string, x, y int, c color.Color) {
	text = ascii(text)
	d := &font.Drawer{
		Dst:  img,
		Src:  &image.Uniform{c},
		Face: basicfont.Face7x13,
		Dot:  fixed.P(x, y),
	}
	if !strings.ContainsAny(text, "·–") {
		d.DrawString(text)
		return
	}
	// basicfont is ASCII-only: an en dash becomes "-", a middle dot is
	// drawn as a 2×2 dot at mid x-height, each in its own 7px cell.
	for _, part := range strings.SplitAfter(strings.ReplaceAll(text, "–", "-"), "·") {
		seg, dot := strings.CutSuffix(part, "·")
		d.DrawString(seg)
		if dot {
			cx := d.Dot.X.Round() + 2
			draw.Draw(img, image.Rect(cx, y-5, cx+2, y-3), d.Src, image.Point{}, draw.Src)
			d.Dot.X += fixed.I(7)
		}
	}
}

// drawRising draws an outcome line dy px below its place (motion), cut to
// the line's own box: it rises out of nothing, over nothing else.
func (r *Renderer) drawRising(img *image.RGBA, s string, x, y, dy int, c color.Color) {
	if dy == 0 {
		r.drawText(img, s, x, y, c)
		return
	}
	box := image.Rect(0, y-12, r.Width, y+4).Intersect(img.Bounds())
	r.drawText(img.SubImage(box).(*image.RGBA), s, x, y+dy, c)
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

// orStr is s, or fallback when the producer sent none.
func orStr(s, fallback string) string {
	if s == "" {
		return fallback
	}
	return s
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
	for _, raw := range strings.Split(ascii(s), "\n") {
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
