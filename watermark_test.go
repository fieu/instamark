package main

import (
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"math"
	"testing"

	s "github.com/egoist/mygo/style"
)

func TestPlace(t *testing.T) {
	for _, frame := range []image.Point{{1920, 1080}, {1080, 1920}, {101, 57}} {
		for _, mark := range [][2]float64{{100, 100}, {5000, 20}, {20, 5000}} {
			for _, size := range []float64{5, 25, 100} {
				for pos := range 9 {
					r := placement{preset(pos), size, 100, false}.place(frame, mark[0], mark[1])
					if !r.In(image.Rectangle{Max: frame}) || r.Empty() {
						t.Errorf("frame %v mark %v size %v position %d: %v is outside", frame, mark, size, pos, r)
					}
					if r.Min.X%2 != 0 || r.Min.Y%2 != 0 {
						t.Errorf("%v starts on an odd pixel", r)
					}
				}
			}
		}
	}
	want := [9]image.Rectangle{}
	for i := range want {
		x, y := []int{40, 450, 860}[i%3], []int{40, 450, 860}[i/3]
		want[i] = image.Rect(x, y, x+100, y+100)
		if got := (placement{preset(i), 10, 100, false}).place(image.Pt(1000, 1000), 7, 7); got != want[i] {
			t.Errorf("%s: %v, want %v", positions[i], got, want[i])
		}
	}
}

func TestDragged(t *testing.T) {
	frame := image.Pt(1920, 1080)
	for _, size := range []float64{5, 25, 100} {
		for _, to := range []image.Point{{0, 0}, {300, 200}, {-500, 90000}, {90000, -500}} {
			p := placement{preset(4), size, 100, false}
			mark := p.place(frame, 300, 100).Size()
			p.position = dragged(to, mark, frame)
			r := p.place(frame, 300, 100)
			want := image.Pt(min(max(to.X, 0), frame.X-mark.X), min(max(to.Y, 0), frame.Y-mark.Y))
			if d := want.Sub(r.Min); d.X < 0 || d.X > 2 || d.Y < 0 || d.Y > 2 || !r.In(image.Rectangle{Max: frame}) {
				t.Errorf("size %v dragged to %v is at %v, want %v", size, to, r, want)
			}
		}
	}
}

func BenchmarkPreview(b *testing.B) {
	wm := textWatermark("© Sample Studio", fonts[0], s.Hex("#ffffff"), false)
	frame := image.NewRGBA(image.Rect(0, 0, 1200, 675))
	for b.Loop() {
		wm.preview(frame, image.Pt(3840, 2160), placement{preset(8), 50, 70, false})
	}
}

func BenchmarkRepeat(b *testing.B) {
	wm := textWatermark("© Sample Studio", fonts[0], s.Hex("#ffffff"), false)
	full := image.Pt(3840, 2160)
	for name, k := range map[string]float64{"preview": 0.3125, "export": 1} {
		for _, size := range []float64{minSize, 25, 100} {
			b.Run(fmt.Sprint(name, size), func(b *testing.B) {
				for b.Loop() {
					wm.drawn = nil
					wm.over(full, k, placement{preset(8), size, 70, true})
				}
			})
		}
	}
}

// TestRepeat checks that a repeated watermark leaves no part of the frame
// without one, never lies over itself, and is in the preview as in the export.
func TestRepeat(t *testing.T) {
	svg, err := svgWatermark([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="10" height="10"><rect width="10" height="10"/></svg>`))
	if err != nil {
		t.Fatal(err)
	}
	text := textWatermark("© Sample Studio", fonts[0], s.Hex("#ffffff"), false)
	for _, frame := range []image.Point{{1920, 1080}, {1080, 1920}, {642, 358}} {
		for name, wm := range map[string]*watermark{"text": text, "square": svg} {
			for _, size := range []float64{minSize, 25, 100} {
				p := placement{preset(0), size, 50, true}
				img, at := wm.over(frame, 1, p)
				if at != (image.Point{}) || img.Rect.Size() != frame {
					t.Fatalf("%v %s %v: %v at %v", frame, name, size, img.Rect, at)
				}
				for i := 3; i < len(img.Pix); i += 4 {
					if img.Pix[i] > 130 {
						t.Fatalf("%v %s %v: watermarks overlap", frame, name, size)
					}
				}
				// No clear square is much larger than a watermark and its gap.
				r := p.place(frame, wm.w, wm.h)
				gap := math.Sqrt(float64(r.Dx()*r.Dy())) / 2
				cell := int(1.5 * (float64(r.Dy()) + 2*gap))
				for y := 0; y+cell <= frame.Y; y += max(1, cell/2) {
					for x := 0; x+cell <= frame.X; x += max(1, cell/2) {
						if inkBounds(img.SubImage(image.Rect(x, y, x+cell, y+cell)).(*image.RGBA)).Empty() {
							t.Fatalf("%v %s %v: nothing in the %d pixels from %d,%d", frame, name, size, cell, x, y)
						}
					}
				}
				// Averaged over blocks, the half-size preview is as the export.
				half, _ := wm.over(frame, 0.5, p)
				const block = 16
				for y := 0; y+block <= half.Rect.Dy(); y += block {
					for x := 0; x+block <= half.Rect.Dx(); x += block {
						small, large := 0, 0
						for j := range block {
							for i := range block {
								small += int(half.RGBAAt(x+i, y+j).A)
							}
						}
						for j := range 2 * block {
							for i := range 2 * block {
								large += int(img.RGBAAt(2*x+i, 2*y+j).A)
							}
						}
						if d := small/(block*block) - large/(4*block*block); max(d, -d) > 24 {
							t.Fatalf("%v %s %v: preview differs by %d at %d,%d", frame, name, size, d, x, y)
						}
					}
				}
			}
		}
	}
}

func TestTextWatermark(t *testing.T) {
	white := s.Hex("#ffffff")
	for _, blank := range []string{"", "  \n"} {
		if textWatermark(blank, fonts[0], white, false) != nil {
			t.Errorf("%q makes a watermark", blank)
		}
	}
	for _, text := range []string{"Ada", `<b> & "co"`, "🎬", "日本語", "MMMMMMMMMMMMMMMMMMMMWWWWWWWWWWWWWWWWWWWW", "gjpqÅ", "bad \x00 byte"} {
		wm := textWatermark(text, fonts[0], white, false)
		if wm == nil {
			t.Errorf("%q makes no watermark", text)
			continue
		}
		if ink := inkBounds(wm.picture); ink != wm.picture.Rect {
			t.Errorf("%q: ink %v of %v", text, ink, wm.picture.Rect)
		}
		if wm.w > 2*textWidth {
			t.Errorf("%q is %v wide", text, wm.w)
		}
	}
	// Letters that look the same from both sides show whole at both ends,
	// whatever the size.
	for _, height := range []int{12, 40, 150} {
		wm := textWatermark("oooooooooooooooo", fonts[0], white, false)
		img := wm.draw(image.Pt(int(wm.w/wm.h*float64(height)), height), 100)
		var left, right int
		for y := range height {
			for x := range height / 2 {
				left += int(img.RGBAAt(x, y).A)
				right += int(img.RGBAAt(img.Rect.Dx()-1-x, y).A)
			}
		}
		if d := left - right; max(d, -d)*20 > left {
			t.Errorf("at %d high, the ends have %d and %d ink", height, left, right)
		}
	}
	short, long := textWatermark("a", fonts[0], white, false), textWatermark("a < b", fonts[0], white, false)
	if long.w <= short.w*2 {
		t.Errorf("text after < is lost: %v and %v wide", short.w, long.w)
	}
	red := textWatermark("I", fonts[0], s.Hex("#ff0000"), false).draw(image.Pt(20, 60), 50)
	if c := red.RGBAAt(10, 30); c.A < 120 || c.A > 135 || c.R != c.A || c.G != 0 {
		t.Errorf("half opaque red is %v", c)
	}
}

func TestSVGWatermarkErrors(t *testing.T) {
	for _, data := range []string{"", "not an svg", "<svg"} {
		if _, err := svgWatermark([]byte(data)); err == nil {
			t.Errorf("%q is accepted", data)
		}
	}
}

func TestTextShadow(t *testing.T) {
	for _, tt := range []struct {
		text, on string
		dark     bool // the shadow
	}{{"#ffffff", "#ffffff", true}, {"#ffff00", "#ffffff", true}, {"#000000", "#000000", false}} {
		c := s.Hex(tt.text)
		plain, wm := textWatermark("Ada", fonts[0], c, false), textWatermark("Ada", fonts[0], c, true)
		if ink := inkBounds(wm.picture); ink != wm.picture.Rect || wm.w <= plain.w || wm.w > plain.w*1.3 {
			t.Errorf("%s: %v by %v, ink %v, without a shadow %v by %v", tt.text, wm.w, wm.h, ink, plain.w, plain.h)
		}
		// Text on its own color shows only by its shadow.
		on := s.Hex(tt.on)
		frame := image.NewRGBA(image.Rect(0, 0, 640, 360))
		draw.Draw(frame, frame.Rect, image.NewUniform(color.RGBA{on.R, on.G, on.B, 255}), image.Point{}, draw.Src)
		p := placement{position: preset(4), size: 50, opacity: 100}
		most := 0
		out := wm.preview(frame, frame.Rect.Size(), p)
		for i := 0; i < len(out.Pix); i += 4 {
			d := int(out.Pix[i]) - int(on.R)
			if tt.dark {
				d = -d
			}
			if d < 0 {
				t.Fatalf("%s: a shadow the wrong way", tt.text)
			}
			most = max(most, d)
		}
		if most < 90 {
			t.Errorf("%s stands out by %d", tt.text, most)
		}
	}
}

func BenchmarkText(b *testing.B) {
	for _, shadow := range []bool{false, true} {
		b.Run(fmt.Sprint(shadow), func(b *testing.B) {
			for range b.N {
				textWatermark("© Sample Studio", fonts[0], s.Hex("#ffffff"), shadow)
			}
		})
	}
}
