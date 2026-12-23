package main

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

// watermark is artwork: an SVG file, drawn sharp at any size, or a picture to
// scale, of a text or from a file.
type watermark struct {
	w, h    float64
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
)

func svgWatermark(data []byte) (*watermark, error) {
	svg, err := ui.ParseSVG(data)
	if err != nil {
		return nil, err
	}
	w, h := svg.Size()
	if w <= 0 || h <= 0 {
		return nil, errors.New("the SVG has no size")
	}
	return &watermark{w: float64(w), h: float64(h), svg: svg}, nil
}

// textWatermark returns nil for a text with nothing to see. The text is drawn
// once and then scaled, as fonts space their letters otherwise at other sizes:
// drawn anew at each, it would not keep its proportions.
func textWatermark(text string, f font, c s.Color, shadow bool) *watermark {
	runes := []rune(strings.TrimSpace(text))
	runes = runes[:min(len(runes), maxTextRunes)]
	var escaped bytes.Buffer
	if err := xml.EscapeText(&escaped, []byte(string(runes))); err != nil {
		return nil
	}
	// draw draws the text on a canvas with room to spare, and crops it.
	draw := func(size int) *image.RGBA {
		w, h := (len(runes)+2)*size*3/2, 3*size
		svg, err := ui.ParseSVG(fmt.Appendf(nil,
			`<svg xmlns="http://www.w3.org/2000/svg" width="%d" height="%d">`+
				`<text x="%d" y="%d" font-family="%[5]s" font-weight="%[6]d" font-size="%[3]d" fill="#%02[7]x%02[8]x%02[9]x">%[10]s</text></svg>`,
			w, h, size, 2*size, f.family(), f.weight, c.R, c.G, c.B, escaped.Bytes()))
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
	return &watermark{w: float64(img.Rect.Dx()), h: float64(img.Rect.Dy()), picture: img}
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
	shade := 0
	if 299*int(c.R)+587*int(c.G)+114*int(c.B) < 90*1000 {
		shade = 255
	}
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

// position is where a watermark is along the room it has to move in: 0 at the
// left or top, 1 at the right or bottom. That room is the whole frame, or the
// frame within a margin when inset. Being relative, it holds as the watermark's
// size changes: one in a corner stays there.
type position struct {
	x, y  float64
	inset bool
}

// preset is one of the nine positions of the grid, in rows from the top left.
func preset(i int) position { return position{float64(i%3) / 2, float64(i/3) / 2, true} }

// dragged is the position of a watermark of the size mark whose corner was
// dragged to at, kept inside the frame.
func dragged(at image.Point, mark, frame image.Point) position {
	along := func(at, room int) float64 {
		if room <= 0 {
			return 0
		}
		return min(1, max(0, float64(at)/float64(room)))
	}
	return position{x: along(at.X, frame.X-mark.X), y: along(at.Y, frame.Y-mark.Y)}
}

// placement is where a watermark goes and how it looks there.
type placement struct {
	position position
	size     float64 // percent of the frame it fits within
	opacity  float64 // percent
	repeat   bool    // all over the frame, whatever the position
}

// place returns the watermark's rectangle in a frame. The preview and the
// export both use it, so they agree. Its corner is on even pixels, where a
// video's halved color planes have theirs.
func (p placement) place(frame image.Point, w, h float64) image.Rectangle {
	fw, fh := float64(frame.X), float64(frame.Y)
	margin := 0.04 * min(fw, fh)
	scale := min(
		min(fw*p.size/100, fw-2*margin)/w,
		min(fh*p.size/100, fh-2*margin)/h,
	)
	rw, rh := max(1, math.Round(w*scale)), max(1, math.Round(h*scale))
	inset := 0.0
	if p.position.inset {
		inset = margin
	}
	along := func(at, frame, size float64) int {
		return max(0, int(inset+at*(frame-2*inset-size))&^1)
	}
	x, y := along(p.position.x, fw, rw), along(p.position.y, fh, rh)
	return image.Rect(x, y, x+int(rw), y+int(rh))
}

// draw renders the watermark at size with its opacity applied. The image is
// not to be changed.
func (wm *watermark) draw(size image.Point, opacity float64) *image.RGBA {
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

// over returns the picture to lay over a video of the size full shown at the
// scale k, and where its corner goes. The preview and the export both use it.
func (wm *watermark) over(full image.Point, k float64, p placement) (*image.RGBA, image.Point) {
	at := func(v int) int { return int(math.Round(float64(v) * k)) }
	r := p.place(full, wm.w, wm.h)
	if p.repeat {
		return wm.pattern(image.Pt(at(full.X), at(full.Y)), float64(r.Dx())*k, float64(r.Dy())*k, p.opacity), image.Point{}
	}
	r = image.Rect(at(r.Min.X), at(r.Min.Y), max(at(r.Max.X), at(r.Min.X)+1), max(at(r.Max.Y), at(r.Min.Y)+1))
	return wm.draw(r.Size(), p.opacity), r.Min
}

const slant = -20 * math.Pi / 180 // of a repeated watermark, rising to the right

// pattern fills a picture of the size frame with the watermark, w by h, in
// slanted rows around its center, every other row shifted by half a step.
func (wm *watermark) pattern(frame image.Point, w, h, opacity float64) *image.RGBA {
	sin, cos := math.Sincos(slant)
	mark := wm.draw(image.Pt(max(1, int(math.Round(w))), max(1, int(math.Round(h)))), opacity)

	// One slanted watermark, to copy. The clear edge around the straight one
	// keeps its sides smooth.
	const edge = 2
	src := image.NewRGBA(image.Rectangle{Max: mark.Rect.Size().Add(image.Pt(2*edge, 2*edge))})
	draw.Draw(src, mark.Rect.Add(image.Pt(edge, edge)), mark, image.Point{}, draw.Src)
	sw, sh := float64(src.Rect.Dx()), float64(src.Rect.Dy())
	tw, th := math.Ceil(sw*cos-sh*sin), math.Ceil(sh*cos-sw*sin) // sin is negative
	tile := image.NewRGBA(image.Rect(0, 0, int(tw), int(th)))
	xdraw.BiLinear.Transform(tile, f64.Aff3{
		cos, -sin, (tw - sw*cos + sh*sin) / 2,
		sin, cos, (th - sw*sin - sh*cos) / 2,
	}, src, src.Rect, draw.Src, nil)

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

// preview draws the watermark over frame, a smaller copy of a video of the
// size full.
func (wm *watermark) preview(frame *image.RGBA, full image.Point, p placement) *image.RGBA {
	out := image.NewRGBA(frame.Bounds())
	copy(out.Pix, frame.Pix)
	if wm == nil {
		return out
	}
	img, at := wm.over(full, float64(frame.Bounds().Dx())/float64(full.X), p)
	draw.Draw(out, img.Rect.Add(at), img, image.Point{}, draw.Over)
	return out
}
