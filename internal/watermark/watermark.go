// Package watermark makes watermarks of texts and images, and places them on
// pictures.
package watermark

import (
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"math"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	xdraw "golang.org/x/image/draw"
	"golang.org/x/image/math/f64"
)

// Watermark is artwork: an SVG file, drawn sharp at any size, or a picture to
// scale, of a text or from a file.
type Watermark struct {
	W, H    float64
	svg     *ui.SVG
	picture *image.RGBA
	smaller []*image.RGBA // the picture halved, again and again

	// What draw made last, which a drag shows again at every move.
	drawn        *image.RGBA
	drawnOpacity float64
}

const (
	maxTextRunes = 100
	textWidth    = 4000 // about how wide a text's picture is, in pixels
	maxTextSize  = 500  // and its largest font size, for a short text
	outlineWidth = 0.05 // of the font size
)

// FromImage reads an SVG, PNG, JPG or BMP.
func FromImage(data []byte) (*Watermark, error) {
	mark, err := fromPicture(data)
	if errors.Is(err, image.ErrFormat) {
		return fromSVG(data)
	}
	return mark, err
}

// Unsupported lists what of an SVG file is not drawn.
func (wm *Watermark) Unsupported() []string {
	if wm.svg == nil {
		return nil
	}
	return wm.svg.Unsupported()
}

func fromSVG(data []byte) (*Watermark, error) {
	svg, err := ui.ParseSVG(data)
	if err != nil {
		return nil, err
	}
	w, h := svg.Size()
	if w <= 0 || h <= 0 {
		return nil, errors.New("the SVG has no size")
	}
	return &Watermark{W: float64(w), H: float64(h), svg: svg}, nil
}

// FromText returns nil for a text with nothing to see. The text is drawn
// once and then scaled, as fonts space their letters otherwise at other sizes:
// drawn anew at each, it would not keep its proportions.
func FromText(text string, f Font, c s.Color, shadow, outline bool) *Watermark {
	runes := []rune(strings.TrimSpace(text))
	runes = runes[:min(len(runes), maxTextRunes)]
	var escaped bytes.Buffer
	if err := xml.EscapeText(&escaped, []byte(string(runes))); err != nil {
		return nil
	}
	element := func(c s.Color, size int, stroke string) string {
		return fmt.Sprintf(`<text x="%[1]d" y="%[2]d" font-family="%[3]s" font-weight="%[4]d" font-size="%[1]d" fill="#%02[5]x%02[6]x%02[7]x"%[8]s>%[9]s</text>`,
			size, 2*size, f.family(), f.Weight, c.R, c.G, c.B, stroke, escaped.Bytes())
	}
	// draw draws the text on a canvas with room to spare, and crops it. An outline
	// is the same text below it, with a stroke.
	draw := func(size int) *image.RGBA {
		w, h := (len(runes)+2)*size*3/2, 3*size
		below := ""
		if outline {
			shade := contrast(c)
			below = element(s.Color{R: shade, G: shade, B: shade}, size, fmt.Sprintf(` stroke="#%02[1]x%02[1]x%02[1]x" stroke-width="%[2]g" stroke-linejoin="round"`, shade, 2*outlineWidth*float64(size)))
		}
		svg, err := ui.ParseSVG(fmt.Appendf(nil,
			`<svg xmlns="http://www.w3.org/2000/svg" width="%d" height="%d">%s%s</svg>`, w, h, below, element(c, size, "")))
		if err != nil {
			return nil
		}
		img := svg.Image(w, h, nil)
		ink := inkBounds(img)
		if ink.Empty() {
			return nil
		}
		return img.SubImage(ink).(*image.RGBA)
	}
	const trial = 20
	img := draw(trial)
	if img == nil {
		return nil
	}
	size := min(maxTextSize, max(trial, trial*textWidth/img.Rect.Dx()))
	if img = draw(size); img == nil {
		return nil
	}
	if shadow {
		img = withShadow(img, size, c)
	}
	return &Watermark{W: float64(img.Rect.Dx()), H: float64(img.Rect.Dy()), picture: img}
}

// contrast is the gray that a text of the color c stands out on: black or, for a
// dark text, white.
func contrast(c s.Color) uint8 {
	if 299*int(c.R)+587*int(c.G)+114*int(c.B) < 90*1000 {
		return 255
	}
	return 0
}

// withShadow puts a soft shadow around a text of a font size, dark or, for a
// dark text, light.
func withShadow(text *image.RGBA, size int, c s.Color) *image.RGBA {
	// The shadow is blurred at a fraction of the size, which nobody can tell.
	k := max(1, size/40)
	reach := max(2, size/k/6) // in its pixels
	w, h := text.Rect.Dx()/k+2*reach+1, text.Rect.Dy()/k+2*reach+1
	small := image.NewRGBA(image.Rect(0, 0, w, h))
	inner := image.Rect(reach, reach, reach+max(1, text.Rect.Dx()/k), reach+max(1, text.Rect.Dy()/k))
	xdraw.ApproxBiLinear.Scale(small, inner, text, text.Rect, draw.Src, nil)
	alpha, next := make([]int, w*h), make([]int, w*h)
	for i := range alpha {
		alpha[i] = int(small.Pix[4*i+3])
	}
	// Three box blurs are about a Gaussian one.
	r := max(1, reach/3)
	blur := func(lines, length, line, step int) {
		for l := range lines {
			sum := 0
			for i := -r; i < length; i++ {
				if i+r < length {
					sum += alpha[l*line+(i+r)*step]
				}
				if i-r-1 >= 0 {
					sum -= alpha[l*line+(i-r-1)*step]
				}
				if i >= 0 {
					next[l*line+i*step] = sum / (2*r + 1)
				}
			}
		}
		alpha, next = next, alpha
	}
	for range 3 {
		blur(h, w, w, 1)
		blur(w, h, 1, w)
	}
	shade := int(contrast(c))
	for i, a := range alpha {
		a = min(255, a*2) * 3 / 4
		v := uint8(a * shade / 255)
		copy(small.Pix[4*i:], []uint8{v, v, v, uint8(a)})
	}
	out := image.NewRGBA(image.Rect(0, 0, w*k, h*k))
	xdraw.ApproxBiLinear.Scale(out, out.Rect, small, small.Rect, draw.Src, nil)
	draw.Draw(out, text.Rect.Sub(text.Rect.Min).Add(image.Pt(reach*k, reach*k)), text, text.Rect.Min, draw.Over)
	return out.SubImage(inkBounds(out)).(*image.RGBA)
}

// inkBounds is the smallest rectangle holding every visible pixel.
func inkBounds(img *image.RGBA) image.Rectangle {
	b := img.Bounds()
	ink := image.Rectangle{Min: b.Max, Max: b.Min}
	for y := b.Min.Y; y < b.Max.Y; y++ {
		row := img.Pix[img.PixOffset(b.Min.X, y):img.PixOffset(b.Max.X, y)]
		for x := range b.Dx() {
			if row[x*4+3] != 0 {
				ink.Min.X, ink.Max.X = min(ink.Min.X, b.Min.X+x), max(ink.Max.X, b.Min.X+x+1)
				ink.Min.Y, ink.Max.Y = min(ink.Min.Y, y), max(ink.Max.Y, y+1)
			}
		}
	}
	if ink.Min.X >= ink.Max.X {
		return image.Rectangle{}
	}
	return ink
}

// Position is where a watermark is along the room it has to move in: 0 at the
// left or top, 1 at the right or bottom. That room is the whole frame, or the
// frame within a margin when inset. Being relative, it holds as the watermark's
// size changes: one in a corner stays there.
type Position struct {
	X, Y  float64
	Inset bool
}

// Preset is one of the nine positions of the grid, in rows from the top left.
func Preset(i int) Position { return Position{float64(i%3) / 2, float64(i/3) / 2, true} }

// Dragged is the position of a watermark of the size mark whose corner was
// dragged to at, kept inside the frame.
func Dragged(at image.Point, mark, frame image.Point) Position {
	along := func(at, room int) float64 {
		if room <= 0 {
			return 0
		}
		return min(1, max(0, float64(at)/float64(room)))
	}
	return Position{X: along(at.X, frame.X-mark.X), Y: along(at.Y, frame.Y-mark.Y)}
}

// Placement is where a watermark goes and how it looks there.
type Placement struct {
	Position Position
	Size     float64 // percent of the frame it fits within
	Opacity  float64 // percent
	Repeat   bool    // all over the frame, whatever the position
	Angle    float64 // degrees, rising to the right
}

const (
	MaxAngle           = 90.0 // to either side
	DefaultRepeatAngle = 20.0 // of a repeated watermark
)

// turned is the size of what holds a rectangle, w by h, turned by an angle.
func turned(w, h, angle float64) (tw, th float64) {
	sin, cos := math.Sincos(angle * math.Pi / 180)
	sin, cos = math.Abs(sin), math.Abs(cos)
	const less = 1e-6 // than a pixel, which only comes of rounding
	return math.Ceil(w*cos + h*sin - less), math.Ceil(h*cos + w*sin - less)
}

// upright is the watermark's size in a frame before it is turned. The angle does
// not change it, unless the turned watermark would not fit.
func (p Placement) upright(frame image.Point, w, h float64) (rw, rh float64) {
	fw, fh := float64(frame.X), float64(frame.Y)
	margin := p.margin(frame)
	scale := min(
		min(fw*p.Size/100, fw-2*margin)/w,
		min(fh*p.Size/100, fh-2*margin)/h,
	)
	if !p.Repeat && p.Angle != 0 {
		tw, th := turned(w*scale, h*scale, p.Angle)
		scale *= min(1, (fw-2*margin)/tw, (fh-2*margin)/th)
	}
	return max(1, math.Round(w*scale)), max(1, math.Round(h*scale))
}

// margin is the room an inset position leaves at the frame's edges.
func (p Placement) margin(frame image.Point) float64 {
	return 0.04 * float64(min(frame.X, frame.Y))
}

// Holds tells whether the point at of a frame is on a single watermark, or
// within slack of it.
func (p Placement) Holds(frame image.Point, w, h float64, at image.Point, slack float64) bool {
	r := p.Place(frame, w, h)
	rw, rh := p.upright(frame, w, h)
	sin, cos := math.Sincos(p.Angle * math.Pi / 180)
	x := float64(at.X) - float64(r.Min.X+r.Max.X)/2
	y := float64(at.Y) - float64(r.Min.Y+r.Max.Y)/2
	return math.Abs(x*cos-y*sin) <= rw/2+slack && math.Abs(x*sin+y*cos) <= rh/2+slack
}

// Place returns the rectangle in a frame that holds the watermark, turned if it
// is a single one. The preview and the export both use it, so they agree. Its
// corner is on even pixels, where a video's halved color planes have theirs.
func (p Placement) Place(frame image.Point, w, h float64) image.Rectangle {
	fw, fh := float64(frame.X), float64(frame.Y)
	rw, rh := p.upright(frame, w, h)
	if !p.Repeat {
		rw, rh = turned(rw, rh, p.Angle)
	}
	inset := 0.0
	if p.Position.Inset {
		inset = p.margin(frame)
	}
	along := func(at, frame, size float64) int {
		return max(0, int(inset+at*(frame-2*inset-size))&^1)
	}
	x, y := along(p.Position.X, fw, rw), along(p.Position.Y, fh, rh)
	return image.Rect(x, y, x+int(rw), y+int(rh))
}

// draw renders the watermark at size with its opacity applied. The image is
// not to be changed.
func (wm *Watermark) draw(size image.Point, opacity float64) *image.RGBA {
	if wm.drawn != nil && wm.drawn.Rect.Size() == size && wm.drawnOpacity == opacity {
		return wm.drawn
	}
	var img *image.RGBA
	if wm.picture != nil {
		img = image.NewRGBA(image.Rectangle{Max: size})
		src := wm.picture
		for _, half := range wm.smaller { // a large one takes long to scale
			if half.Rect.Dx() >= size.X && half.Rect.Dy() >= size.Y {
				src = half
			}
		}
		xdraw.BiLinear.Scale(img, img.Rect, src, src.Rect, draw.Src, nil)
	} else {
		img = wm.svg.Image(size.X, size.Y, color.Black)
	}
	out := image.NewRGBA(img.Bounds())
	alpha := image.NewUniform(color.Alpha{uint8(math.Round(255 * opacity / 100))})
	draw.DrawMask(out, out.Bounds(), img, image.Point{}, alpha, image.Point{}, draw.Src)
	wm.drawn, wm.drawnOpacity = out, opacity
	return out
}

// Over returns the picture to lay over a video of the size full shown at the
// scale k, and where its corner goes. The preview and the export both use it.
func (wm *Watermark) Over(full image.Point, k float64, p Placement) (*image.RGBA, image.Point) {
	at := func(v int) int { return int(math.Round(float64(v) * k)) }
	r := p.Place(full, wm.W, wm.H)
	if p.Repeat {
		return wm.pattern(image.Pt(at(full.X), at(full.Y)), float64(r.Dx())*k, float64(r.Dy())*k, p), image.Point{}
	}
	r = image.Rect(at(r.Min.X), at(r.Min.Y), max(at(r.Max.X), at(r.Min.X)+1), max(at(r.Max.Y), at(r.Min.Y)+1))
	if p.Angle == 0 {
		return wm.draw(r.Size(), p.Opacity), r.Min
	}
	w, h := p.upright(full, wm.W, wm.H)
	mark := wm.draw(whole(w*k, h*k), p.Opacity)
	// Rounded at another scale, r may be a pixel too small for it.
	tw, th := turned(float64(mark.Rect.Dx()), float64(mark.Rect.Dy()), p.Angle)
	return turn(mark, image.Pt(int(tw), int(th)), p.Angle), r.Min
}

// whole is a size in whole pixels, at least one.
func whole(w, h float64) image.Point {
	return image.Pt(max(1, int(math.Round(w))), max(1, int(math.Round(h))))
}

const softEdge = 2 // pixels, clear, around what is turned, which keep its sides smooth

// turn draws mark turned by an angle in the middle of a picture of the given
// size.
func turn(mark *image.RGBA, size image.Point, angle float64) *image.RGBA {
	src := image.NewRGBA(image.Rectangle{Max: mark.Rect.Size().Add(image.Pt(2*softEdge, 2*softEdge))})
	draw.Draw(src, mark.Rect.Add(image.Pt(softEdge, softEdge)), mark, image.Point{}, draw.Src)
	sin, cos := math.Sincos(-angle * math.Pi / 180) // the picture's y goes down
	sw, sh := float64(src.Rect.Dx()), float64(src.Rect.Dy())
	tw, th := float64(size.X), float64(size.Y)
	out := image.NewRGBA(image.Rectangle{Max: size})
	xdraw.BiLinear.Transform(out, f64.Aff3{
		cos, -sin, (tw - sw*cos + sh*sin) / 2,
		sin, cos, (th - sw*sin - sh*cos) / 2,
	}, src, src.Rect, draw.Src, nil)
	return out
}

// pattern fills a picture of the size frame with the watermark, w by h, in
// rows at its angle around the center, every other one shifted by half a step.
func (wm *Watermark) pattern(frame image.Point, w, h float64, p Placement) *image.RGBA {
	sin, cos := math.Sincos(-p.Angle * math.Pi / 180)
	mark := wm.draw(whole(w, h), p.Opacity)

	// One turned watermark, to copy.
	tw, th := turned(float64(mark.Rect.Dx()+2*softEdge), float64(mark.Rect.Dy()+2*softEdge), p.Angle)
	tile := turn(mark, image.Pt(int(tw), int(th)), p.Angle)

	out := image.NewRGBA(image.Rectangle{Max: frame})
	gap := math.Sqrt(w*h) / 2
	dx, dy := w+gap, h+gap
	fw, fh := float64(frame.X), float64(frame.Y)
	reach := math.Hypot(fw, fh) / 2
	rows, cols := int(math.Ceil(reach/dy))+1, int(math.Ceil(reach/dx))+1
	for row := -rows; row <= rows; row++ {
		for col := -cols; col <= cols; col++ {
			x, y := (float64(col)+float64(row&1)/2)*dx, float64(row)*dy
			corner := image.Pt(
				int(math.Round(fw/2+x*cos-y*sin-tw/2)),
				int(math.Round(fh/2+x*sin+y*cos-th/2)),
			)
			draw.Draw(out, tile.Rect.Add(corner), tile, image.Point{}, draw.Over)
		}
	}
	return out
}

// Preview draws the watermark over frame, a smaller copy of a video of the
// size full.
func (wm *Watermark) Preview(frame *image.RGBA, full image.Point, p Placement) *image.RGBA {
	out := image.NewRGBA(frame.Bounds())
	copy(out.Pix, frame.Pix)
	if wm == nil {
		return out
	}
	img, at := wm.Over(full, float64(frame.Bounds().Dx())/float64(full.X), p)
	draw.Draw(out, img.Rect.Add(at), img, image.Point{}, draw.Over)
	return out
}
