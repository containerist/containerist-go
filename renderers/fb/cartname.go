package fb

import (
	"image"
	"image/color"
	"strings"

	"containerist"
)

// The cartridge's German name, top left above the tower (cartName / cartCode
// in the screen block; see the field list at the top of screen.go).
const (
	cartNameTop   = 6  // px from the canvas top to the first line's box
	cartNamePitch = 14 // px per line (the 7x13 font)
	cartNameGap   = 4  // px kept clear above the roof (or the tab row)
)

// cartNameLines wraps the cartridge's full name ("... · CODE") into lines of
// at most cols columns and at most maxLines lines. The code stays on the last
// line with the word before it, never alone. When the name needs more lines
// than there are, the last line takes the rest of the name, cut in the middle
// (clipMiddle), and always ends in " · CODE". nil when no line fits.
func cartNameLines(full, code string, cols, maxLines int) []string {
	if maxLines <= 0 || cols < 8 {
		return nil
	}
	s, code := ascii(full), ascii(code) // measure what is drawn
	tail := ""
	if code != "" && strings.HasSuffix(s, " · "+code) {
		s, tail = strings.TrimSuffix(s, " · "+code), " · "+code
	}
	words := strings.Fields(s)
	if len(words) == 0 {
		return []string{strings.TrimSpace(tail[min(len(tail), 1):])}
	}
	glued := append([]string(nil), words...)
	if n := len(glued) - 1; tail != "" {
		glued[n] = clipMiddle(glued[n], cols-len([]rune(tail))) + tail
	} else {
		glued[n] = clipMiddle(glued[n], cols)
	}
	var lines []string
	var starts []int // the word each line begins with
	cur := ""
	for i, w := range glued {
		if i < len(glued)-1 {
			w = clipMiddle(w, cols)
		}
		switch {
		case cur == "":
			cur = w
			starts = append(starts, i)
		case len([]rune(cur))+1+len([]rune(w)) <= cols:
			cur += " " + w
		default:
			lines = append(lines, cur)
			cur = w
			starts = append(starts, i)
		}
	}
	lines = append(lines, cur)
	if len(lines) <= maxLines {
		return lines
	}
	rest := strings.Join(words[starts[maxLines-1]:], " ")
	last := clipMiddle(rest, cols-len([]rune(tail))) + tail
	return append(lines[:maxLines-1:maxLines-1], last)
}

// drawCartName draws the name at the canvas's top left, in the foreground,
// into the strip above limit (the y where the tower's roof, or its tab row,
// begins): as many lines as fit, the code always shown, the label muted (as
// in the footer). No cartName, nothing.
func (r *Renderer) drawCartName(img *image.RGBA, b containerist.Block, x, cols, limit int) {
	name := readStringField(b.Fields, "cartName")
	if name == "" {
		return
	}
	n := (limit - cartNameGap - cartNameTop) / cartNamePitch
	muted := color.RGBA{0x88, 0x88, 0x88, 0xff}
	for i, ln := range cartNameBlock(name, readStringField(b.Fields, "cartCode"), cols, n) {
		y := cartNameTop + 11 + i*cartNamePitch
		if i == 0 && strings.HasPrefix(ln, cartNameLabel) {
			r.drawText(img, cartNameLabel, x, y, muted)
			ln, x0 := strings.TrimPrefix(ln, cartNameLabel), x+len(cartNameLabel)*7
			r.drawText(img, ln, x0, y, r.Foreground)
			continue
		}
		r.drawText(img, ln, x, y, r.Foreground)
	}
}

// cartNameLabel says what the name is: without it, a stranger reads
// "Verlorenes Signalnetz nach dem Absturz" as a message.
const cartNameLabel = "Cartridge:"

// cartNameBlock is the label and the name in at most maxLines lines: the
// label on a line of its own when the whole name still fits below it, else
// leading the first line ("Cartridge: Verlorenes ...").
func cartNameBlock(full, code string, cols, maxLines int) []string {
	if name := cartNameLines(full, code, cols, maxLines); len(cartNameLines(full, code, cols, maxLines+1)) <= maxLines-1 {
		return append([]string{cartNameLabel}, name...)
	}
	return cartNameLines(cartNameLabel+" "+full, code, cols, maxLines)
}
