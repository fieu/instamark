package app

import (
	"image"
	"image/draw"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	xdraw "golang.org/x/image/draw"

	"instamark/icons"
	"instamark/internal/watermark"
)

var appIcon = ui.MustParseSVG(icons.App)

// titleBar is the top of a column, which moves the window. The window's own
// buttons are over it: at the left on a Mac, at the right on Windows. A low one
// is no higher than it must be where the buttons are not over it. The others
// have the app's name at the left, and content in the middle.
func titleBar(low bool, content func()) {
	bar := ui.Current().TitleBar()
	ui.Row().DragWindow().Style(s.Dynamic(func() s.Attr {
		b := bar.Get()
		height := max(b.Height, 20)
		if low && b.Right == 0 {
			height = 20
		}
		return s.Of(s.Width(s.Fill), s.Height(height), s.Shrink(0), s.Align(s.Center), s.Gap(12))
	})).Children(func() {
		if low {
			return
		}
		// The sides share the room left, so that content is in the middle, and a
		// long one is cut off before the name.
		ui.Row().Style(s.Grow(1), s.Gap(6), s.Align(s.Center)).Children(func() {
			ui.Image(appIcon).Style(s.Width(22), s.Height(22), s.Shrink(0), s.Dynamic(func() s.Attr {
				b := bar.Get()
				// Clear of the buttons, less the stage's side and the icon's empty edge.
				return s.Margin(0, 0, 0, max(0, b.Left+b.ControlsLeft-28)-2)
			}))
			ui.Text("Instamark").Style(heading(13), muted, s.Shrink(0), s.MaxLines(1))
		})
		content()
		ui.Box().Style(s.Grow(1))
	})
}

// screen shows the video in the middle of the stage, with the watermark.
func (a *app) screen() {
	preview := ui.NewMemo(func() *ui.Bitmap {
		v := a.video.Get()
		if v == nil {
			return nil
		}
		return ui.NewBitmap(a.mark.Get().Preview(a.frame.Get(), v.Size, a.placement()))
	})
	light := ui.NewMemo(func() *ui.Bitmap {
		if frame := a.frame.Get(); frame != nil {
			return ui.NewBitmap(glow(frame))
		}
		return nil
	})
	el := ui.Box().Role(ui.RoleImage).Label("Preview").Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0))
	el.Draw(func(p *ui.Painter, r ui.Rect) {
		b, v := preview.Peek(), a.video.Peek()
		if b == nil || v == nil {
			return
		}
		w, h := float32(v.Size.X), float32(v.Size.Y)
		scale := min(r.W/w, r.H/h)
		w, h = w*scale, h*scale
		at := ui.Rect{X: r.X + (r.W-w)/2, Y: r.Y + (r.H-h)/2, W: w, H: h}
		if l := light.Peek(); l != nil {
			// The picture is glowSize of the glow's, the rest is around it.
			k := max(w, h) / glowSize * glowRoom
			p.Image(l, ui.Rect{X: at.X - k, Y: at.Y - k, W: w + 2*k, H: h + 2*k}, ui.FillBox)
			p.Shadow(at, corner, 0, 6, 20, 0, s.RGBA(0, 0, 0, 0.35))
		}
		p.Clip(at, corner, func() { p.Image(b, at, ui.FillBox) })
	})
	ui.Effect(func() {
		preview.Get()
		light.Get()
		el.Repaint()
	})
	a.draggable(el)
}

const (
	glowSize = 48 // pixels of the longer side of the frame in its glow
	glowRoom = 12 // and around it
)

// glow is the light a frame throws around it: the frame, small and blurred.
func glow(frame *image.RGBA) *image.RGBA {
	size := frame.Rect.Size()
	k := float64(glowSize) / float64(max(size.X, size.Y))
	w, h := max(1, int(float64(size.X)*k+0.5)), max(1, int(float64(size.Y)*k+0.5))
	img := image.NewRGBA(image.Rect(0, 0, w+2*glowRoom, h+2*glowRoom))
	xdraw.ApproxBiLinear.Scale(img, image.Rect(glowRoom, glowRoom, glowRoom+w, glowRoom+h), frame, frame.Rect, draw.Src, nil)
	const r = 3
	pass := func(lines, length, line, step int) {
		out := make([]uint8, len(img.Pix))
		for l := range lines {
			for i := range length {
				for c := range 4 {
					sum := 0
					for j := max(0, i-r); j <= min(length-1, i+r); j++ {
						sum += int(img.Pix[l*line+j*step+c])
					}
					out[l*line+i*step+c] = uint8(sum / (2*r + 1))
				}
			}
		}
		img.Pix = out
	}
	for range 3 {
		pass(img.Rect.Dy(), img.Rect.Dx(), img.Stride, 4)
		pass(img.Rect.Dx(), img.Rect.Dy(), 4, img.Stride)
	}
	for i := range img.Pix {
		img.Pix[i] = uint8(int(img.Pix[i]) * 85 / 100)
	}
	return img
}

func rule() {
	ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Shrink(0), s.Background(s.Palette.Border))
}

// positionPicker is a small picture of the video with the places for a
// watermark.
func (a *app) positionPicker() {
	ui.Column().Style(s.Width(s.Fill), s.Height(88), s.Padding(4), s.Radius(corner), s.Background(s.Palette.Surface), s.BorderWidth(1), s.BorderColor(s.Palette.Border)).Children(func() {
		for row := range 3 {
			ui.Row().Style(s.Grow(1), s.Width(s.Fill)).Children(func() {
				for col := range 3 {
					i := row*3 + col
					here := func() bool { return a.position.Get() == watermark.Preset(i) }
					ui.Button("").Label(positions[i]).Tooltip(positions[i]).Checked(here).
						OnClick(func() { a.position.Set(watermark.Preset(i)) }).
						Style(s.Grow(1), s.Height(s.Fill), s.Padding(0), center, s.BorderWidth(0), s.Background(s.Transparent),
							s.Checked(s.Background(s.Transparent)), s.Hover(s.Background(s.Palette.SurfaceHover))).
						Children(func() {
							ui.Box().Style(ui.Animate(&ui.Transition{Animation: ui.Snappy, Size: true, Colors: true}), s.Dynamic(func() s.Attr {
								if here() {
									return s.Of(s.Width(34), s.Height(10), s.Radius(corner/3), s.Background(s.Palette.Accent))
								}
								return s.Of(s.Width(5), s.Height(5), s.Radius(3), s.Background(s.Palette.BorderStrong))
							}))
						})
				}
			})
		}
	})
}

// tick is the mark of a finished export.
func tick() {
	ui.Box().Style(s.Width(26), s.Height(26), s.Shrink(0), s.Radius(13), s.Background(s.Palette.Accent),
		ui.Animate(&ui.Transition{Animation: ui.Bouncy}), s.Enter(s.Opacity(0), s.Scale(0.3))).
		Draw(func(p *ui.Painter, r ui.Rect) {
			var line ui.Path
			line.MoveTo(r.X+8, r.Y+13.5).LineTo(r.X+11.7, r.Y+17).LineTo(r.X+18, r.Y+9.5)
			p.StrokePath(&line, 2, s.Palette.AccentText)
		})
}
