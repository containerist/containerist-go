package fb

import (
	"image"
	"image/color"
	"image/draw"

	"containerist"
)

// motion is one frame of the screen's animation. The producer keeps the
// clock (carter: a step every 66 ms) and says per frame where things are;
// the renderer draws that frame and nothing else. Block fields:
//
//	towerDX, towerDY  the selected floor, px off its place
//	listDX, listDY    the focused list's selected row, px off its place
//	buttonDX          the dialog cursor's button face, px sideways
//	pressStep         1: the cursor's button sunk into its shadow, light;
//	                  2: sunk, yellow again
//	unroll            "half": the dialog's top half; "past": whole, 3 px
//	                  low; "" settled
//	ghostRow          a deleted row still drawn, in list ghostSide ("cart" |
//	                  "nest"), at index ghostAt, yellow
//	pinch             px cut off the ghost's top and bottom; 10 draws a line
//	ghostFold         flag: the ghost's slot half a row high, empty
//	landGame          the copied row dropping into place, in list landSide
//	landDY            its px off its place; landWhite: drawn white
//	lineDY            px every outcome line sits below its place, cut to
//	                  the line's own box
//	failBarOn         flag: the failed copy's bar under its line
//	failBar           that bar's red part, permille (0..1000)
//	failBarDX         px the bar sits sideways
//
// An open dialog always dims what is behind it.
type motion struct {
	towerDX, towerDY   int
	listDX, listDY     int
	buttonDX           int
	press              int
	unroll             string
	ghost, ghostSide   string // the deleted row, drawn at ghostAt in that list ("cart" | "nest")
	ghostAt            int
	pinch              int  // px cut off the ghost's top and bottom; 10 draws the line
	ghostFold          bool // the ghost's slot half high, empty
	landGame           string
	landSide           string
	landDY             int
	landWhite          bool
	lineDY             int // px every outcome line sits below its place
	failBarOn          bool
	failBar, failBarDX int // the failed copy's bar: shown, permille, px sideways
}

func readMotion(b containerist.Block) motion {
	return motion{
		towerDX: readIntField(b.Fields, "towerDX"), towerDY: readIntField(b.Fields, "towerDY"),
		listDX: readIntField(b.Fields, "listDX"), listDY: readIntField(b.Fields, "listDY"),
		buttonDX: readIntField(b.Fields, "buttonDX"),
		press:    readIntField(b.Fields, "pressStep"),
		unroll:   readStringField(b.Fields, "unroll"),
		ghost:    readStringField(b.Fields, "ghostRow"), ghostSide: readStringField(b.Fields, "ghostSide"),
		ghostAt: readIntField(b.Fields, "ghostAt"), pinch: readIntField(b.Fields, "pinch"),
		ghostFold: readStringField(b.Fields, "ghostFold") != "",
		landGame:  readStringField(b.Fields, "landGame"), landSide: readStringField(b.Fields, "landSide"),
		landDY: readIntField(b.Fields, "landDY"), landWhite: readStringField(b.Fields, "landWhite") != "",
		lineDY: readIntField(b.Fields, "lineDY"), failBarOn: readStringField(b.Fields, "failBarOn") != "",
		failBar: readIntField(b.Fields, "failBar"), failBarDX: readIntField(b.Fields, "failBarDX"),
	}
}

const (
	pressDepth = 3  // px a pressed button sinks; its shadow's offset
	unrollPast = 3  // px the unrolled dialog overshoots
	dimKeep    = 32 // % of each colour kept behind an open dialog
	dialogPad  = 6  // px of the dialog's box around what it draws
	hintStrip  = 24 // the bottom rows holding a dialog's key hint
)

var (
	buttonShadow    = color.RGBA{0x10, 0x10, 0x1a, 0xff}
	buttonShadowCur = color.RGBA{0x6e, 0x5e, 0x00, 0xff} // under the cursor's yellow
)

// drawButton draws a dialog button: its face, the label at (lx, ly) from
// the face's top left, and a hard shadow pressDepth px down-right. The
// cursor's button (cur) takes the motion's sideways nudge and press.
func (r *Renderer) drawButton(img *image.RGBA, face image.Rectangle, label string, lx, ly int, bg, fg color.Color, cur bool, mo motion) {
	var sh color.Color = buttonShadow
	if cur {
		sh = buttonShadowCur
	}
	var off image.Point
	switch {
	case cur && mo.press > 0:
		off = image.Pt(pressDepth, pressDepth) // the face covers its shadow
		if mo.press == 1 {
			bg = r.Foreground
		}
	case cur:
		off.X = mo.buttonDX
	}
	if off.Y == 0 {
		draw.Draw(img, face.Add(image.Pt(pressDepth, pressDepth)), &image.Uniform{sh}, image.Point{}, draw.Src)
	}
	f := face.Add(off)
	draw.Draw(img, f, &image.Uniform{bg}, image.Point{}, draw.Src)
	r.drawText(img, label, f.Min.X+lx, f.Min.Y+ly, fg)
}

// newLayer is a blank canvas for a dialog.
func (r *Renderer) newLayer() *image.RGBA {
	l := image.NewRGBA(image.Rect(0, 0, r.Width, r.Height))
	draw.Draw(l, l.Bounds(), &image.Uniform{r.Background}, image.Point{}, draw.Src)
	return l
}

// overlayDialog puts the dialog drawn on layer over img: img is dimmed, then
// the dialog's box (the columns [x0, x1), from y0 or what it draws, if
// higher, down, with dialogPad around) lands on it, cut to the motion's
// unroll. The key hint
// on the bottom rows lands as drawn.
func (r *Renderer) overlayDialog(img, layer *image.RGBA, x0, x1, y0 int, mo motion) {
	r.dim(img)
	x0, x1 = max(x0, 0), min(x1, r.Width)
	bg := color.RGBAModel.Convert(r.Background).(color.RGBA)
	drawn := func(x, y int) bool { return layer.RGBAAt(x, y) != bg }
	top, bot := -1, -1
	for y := 0; y < r.Height-hintStrip; y++ {
		for x := x0; x < x1; x++ {
			if drawn(x, y) {
				if top < 0 {
					top = y
				}
				bot = y
				break
			}
		}
	}
	for y := max(r.Height-hintStrip, 0); y < r.Height; y++ {
		for x := x0; x < x1; x++ {
			if drawn(x, y) {
				img.SetRGBA(x, y, layer.RGBAAt(x, y))
			}
		}
	}
	if top < 0 {
		return
	}
	box := image.Rect(x0, max(min(top-dialogPad, y0), 0), x1, min(bot+1+dialogPad, r.Height))
	shift := 0
	switch mo.unroll {
	case "half":
		box.Max.Y = box.Min.Y + box.Dy()/2
	case "past":
		shift = unrollPast
	}
	draw.Draw(img, box.Add(image.Pt(0, shift)), layer, box.Min, draw.Src)
}

// dim fades img toward the background, keeping dimKeep % of each colour.
func (r *Renderer) dim(img *image.RGBA) {
	bg := color.RGBAModel.Convert(r.Background).(color.RGBA)
	keep := func(c, b uint8) uint8 { return uint8((int(c)*dimKeep + int(b)*(100-dimKeep)) / 100) }
	p := img.Pix
	for i := 0; i+3 < len(p); i += 4 {
		p[i], p[i+1], p[i+2] = keep(p[i], bg.R), keep(p[i+1], bg.G), keep(p[i+2], bg.B)
	}
}
