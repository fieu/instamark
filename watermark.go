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
)

// watermark is artwork with no margin around it, drawn at any size without
// losing sharpness. Text and SVG files both become one.
type watermark struct {
	svg  *ui.SVG
	w, h float64
}

const (
	maxTextRunes = 100
	textSize     = 100 // font size of the SVG a text becomes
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
	return &watermark{svg, float64(w), float64(h)}, nil
}

// textWatermark returns nil for a text with nothing to see. It draws the text
// on an oversized canvas to find its visible bounds, then makes an SVG of
// exactly those.
func textWatermark(text string, c s.Color) *watermark {
	text = strings.TrimSpace(text)
	if text == "" {
		return nil
	}
	runes := []rune(text)
	runes = runes[:min(len(runes), maxTextRunes)]
	var escaped bytes.Buffer
	if err := xml.EscapeText(&escaped, []byte(string(runes))); err != nil {
		return nil
	}

	cut := func(view image.Rectangle) *watermark {
		wm, err := svgWatermark(fmt.Appendf(nil,
			`<svg xmlns="http://www.w3.org/2000/svg" width="%d" height="%d" viewBox="%d %d %[1]d %[2]d">`+
				`<text x="0" y="0" font-family="system-ui, sans-serif" font-weight="600" font-size="%[5]d" fill="#%02x%02x%02x">%s</text></svg>`,
			view.Dx(), view.Dy(), view.Min.X, view.Min.Y, textSize, c.R, c.G, c.B, escaped.Bytes()))
		if err != nil {
			return nil
		}
		return wm
	}
	canvas := image.Rect(-textSize, -2*textSize, (len(runes)+2)*textSize*3/2, textSize)
	wm := cut(canvas)
	if wm == nil {
		return nil
	}
	ink := inkBounds(wm.svg.Image(canvas.Dx(), canvas.Dy(), nil))
	if ink.Empty() {
		return nil
	}
	return cut(ink.Add(canvas.Min))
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

// placement is where a watermark goes and how it looks there.
type placement struct {
	position int     // 0 to 8: rows from the top left to the bottom right
	size     float64 // percent of the frame it fits within
	opacity  float64 // percent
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
	along := func(cell int, frame, size float64) int {
		at := margin + float64(cell)/2*(frame-2*margin-size)
		return max(0, int(at)&^1)
	}
	x, y := along(p.position%3, fw, rw), along(p.position/3, fh, rh)
	return image.Rect(x, y, x+int(rw), y+int(rh))
}

// draw renders the watermark at size with its opacity applied.
func (wm *watermark) draw(size image.Point, opacity float64) *image.RGBA {
	img := wm.svg.Image(size.X, size.Y, color.Black)
	out := image.NewRGBA(img.Bounds())
	alpha := image.NewUniform(color.Alpha{uint8(math.Round(255 * opacity / 100))})
	draw.DrawMask(out, out.Bounds(), img, image.Point{}, alpha, image.Point{}, draw.Src)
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
	r := p.place(full, wm.w, wm.h)
	k := float64(frame.Bounds().Dx()) / float64(full.X)
	at := func(v int) int { return int(math.Round(float64(v) * k)) }
	r = image.Rect(at(r.Min.X), at(r.Min.Y), max(at(r.Max.X), at(r.Min.X)+1), max(at(r.Max.Y), at(r.Min.Y)+1))
	draw.Draw(out, r, wm.draw(r.Size(), p.opacity), image.Point{}, draw.Over)
	return out
}
