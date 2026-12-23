package watermark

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
					r := Placement{Preset(pos), size, 100, false, 0}.Place(frame, mark[0], mark[1])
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
		if got := (Placement{Preset(i), 10, 100, false, 0}).Place(image.Pt(1000, 1000), 7, 7); got != want[i] {
			t.Errorf("place %d: %v, want %v", i, got, want[i])
		}
	}
}

func TestDragged(t *testing.T) {
	frame := image.Pt(1920, 1080)
	for _, size := range []float64{5, 25, 100} {
		for _, to := range []image.Point{{0, 0}, {300, 200}, {-500, 90000}, {90000, -500}} {
			p := Placement{Preset(4), size, 100, false, 0}
			mark := p.Place(frame, 300, 100).Size()
			p.Position = Dragged(to, mark, frame)
			r := p.Place(frame, 300, 100)
			want := image.Pt(min(max(to.X, 0), frame.X-mark.X), min(max(to.Y, 0), frame.Y-mark.Y))
			if d := want.Sub(r.Min); d.X < 0 || d.X > 2 || d.Y < 0 || d.Y > 2 || !r.In(image.Rectangle{Max: frame}) {
				t.Errorf("size %v dragged to %v is at %v, want %v", size, to, r, want)
			}
		}
	}
}

func BenchmarkPreview(b *testing.B) {
	wm := FromText("© Sample Studio", Fonts[0], s.Hex("#ffffff"), false, false)
	frame := image.NewRGBA(image.Rect(0, 0, 1200, 675))
	for b.Loop() {
		wm.Preview(frame, image.Pt(3840, 2160), Placement{Preset(8), 50, 70, false, 0})
	}
}

func BenchmarkRepeat(b *testing.B) {
	wm := FromText("© Sample Studio", Fonts[0], s.Hex("#ffffff"), false, false)
	full := image.Pt(3840, 2160)
	for name, k := range map[string]float64{"preview": 0.3125, "export": 1} {
		for _, size := range []float64{5, 25, 100} {
			b.Run(fmt.Sprint(name, size), func(b *testing.B) {
				for b.Loop() {
					wm.drawn = nil
					wm.Over(full, k, Placement{Preset(8), size, 70, true, 20})
				}
			})
		}
	}
}

// TestRepeat checks that a repeated watermark leaves no part of the frame
// without one, never lies over itself, and is in the preview as in the export.
func TestRepeat(t *testing.T) {
	svg, err := fromSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="10" height="10"><rect width="10" height="10"/></svg>`))
	if err != nil {
		t.Fatal(err)
	}
	text := FromText("© Sample Studio", Fonts[0], s.Hex("#ffffff"), false, false)
	for _, at := range []struct {
		frame image.Point
		angle float64
	}{{image.Pt(1920, 1080), 20}, {image.Pt(1080, 1920), 20}, {image.Pt(642, 358), 20}, {image.Pt(642, 358), 0}, {image.Pt(642, 358), -55}, {image.Pt(642, 358), 90}} {
		frame := at.frame
		for name, wm := range map[string]*Watermark{"text": text, "square": svg} {
			for _, size := range []float64{5, 25, 100} {
				p := Placement{Preset(0), size, 50, true, at.angle}
				img, at := wm.Over(frame, 1, p)
				if at != (image.Point{}) || img.Rect.Size() != frame {
					t.Fatalf("%v %s %v: %v at %v", frame, name, size, img.Rect, at)
				}
				for i := 3; i < len(img.Pix); i += 4 {
					if img.Pix[i] > 130 {
						t.Fatalf("%v %s %v: watermarks overlap", frame, name, size)
					}
				}
				// No clear square is much larger than a watermark and its gap.
				r := p.Place(frame, wm.W, wm.H)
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
				half, _ := wm.Over(frame, 0.5, p)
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
		if FromText(blank, Fonts[0], white, false, false) != nil {
			t.Errorf("%q makes a watermark", blank)
		}
	}
	for _, text := range []string{"Ada", `<b> & "co"`, "🎬", "日本語", "MMMMMMMMMMMMMMMMMMMMWWWWWWWWWWWWWWWWWWWW", "gjpqÅ", "bad \x00 byte"} {
		wm := FromText(text, Fonts[0], white, false, false)
		if wm == nil {
			t.Errorf("%q makes no watermark", text)
			continue
		}
		if ink := inkBounds(wm.picture); ink != wm.picture.Rect {
			t.Errorf("%q: ink %v of %v", text, ink, wm.picture.Rect)
		}
		if wm.W > 2*textWidth {
			t.Errorf("%q is %v wide", text, wm.W)
		}
	}
	// Letters that look the same from both sides show whole at both ends,
	// whatever the size.
	for _, height := range []int{12, 40, 150} {
		wm := FromText("oooooooooooooooo", Fonts[0], white, false, false)
		img := wm.draw(image.Pt(int(wm.W/wm.H*float64(height)), height), 100)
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
	short, long := FromText("a", Fonts[0], white, false, false), FromText("a < b", Fonts[0], white, false, false)
	if long.W <= short.W*2 {
		t.Errorf("text after < is lost: %v and %v wide", short.W, long.W)
	}
	red := FromText("I", Fonts[0], s.Hex("#ff0000"), false, false).draw(image.Pt(20, 60), 50)
	if c := red.RGBAAt(10, 30); c.A < 120 || c.A > 135 || c.R != c.A || c.G != 0 {
		t.Errorf("half opaque red is %v", c)
	}
}

func TestSVGWatermarkErrors(t *testing.T) {
	for _, data := range []string{"", "not an svg", "<svg"} {
		if _, err := fromSVG([]byte(data)); err == nil {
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
		plain, wm := FromText("Ada", Fonts[0], c, false, false), FromText("Ada", Fonts[0], c, true, false)
		if ink := inkBounds(wm.picture); ink != wm.picture.Rect || wm.W <= plain.W || wm.W > plain.W*1.3 {
			t.Errorf("%s: %v by %v, ink %v, without a shadow %v by %v", tt.text, wm.W, wm.H, ink, plain.W, plain.H)
		}
		// Text on its own color shows only by its shadow.
		on := s.Hex(tt.on)
		frame := image.NewRGBA(image.Rect(0, 0, 640, 360))
		draw.Draw(frame, frame.Rect, image.NewUniform(color.RGBA{on.R, on.G, on.B, 255}), image.Point{}, draw.Src)
		p := Placement{Position: Preset(4), Size: 50, Opacity: 100}
		most := 0
		out := wm.Preview(frame, frame.Rect.Size(), p)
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
				FromText("© Sample Studio", Fonts[0], s.Hex("#ffffff"), shadow, false)
			}
		})
	}
}

func TestTextOutline(t *testing.T) {
	for _, tt := range []struct {
		color string
		shade uint8 // of the outline
	}{{"#ffffff", 0}, {"#ffff00", 0}, {"#000000", 255}} {
		c := s.Hex(tt.color)
		plain, wm := FromText("Ada", Fonts[0], c, false, false), FromText("Ada", Fonts[0], c, false, true)
		// It is as wide on every side, so none of it is cut off.
		dw, dh := wm.W-plain.W, wm.H-plain.H
		if ink := inkBounds(wm.picture); ink != wm.picture.Rect || dw < plain.H/20 || dw > plain.H/3 || math.Abs(dw-dh) > plain.H/50 {
			t.Errorf("%s: %v by %v, ink %v, without an outline %v by %v", tt.color, wm.W, wm.H, ink, plain.W, plain.H)
		}
		// Both the color and the outline are there, and solid.
		inside, around := 0, 0
		for i := 0; i < len(wm.picture.Pix); i += 4 {
			switch px := wm.picture.Pix[i : i+4]; {
			case px[0] == c.R && px[1] == c.G && px[2] == c.B && px[3] == 255:
				inside++
			case px[0] == tt.shade && px[1] == tt.shade && px[2] == tt.shade && px[3] == 255:
				around++
			}
		}
		if all := int(wm.W * wm.H); inside < all/20 || around < all/20 {
			t.Errorf("%s: %d pixels of the text and %d of the outline, of %d", tt.color, inside, around, all)
		}
		if both := FromText("Ada", Fonts[0], c, true, true); both.W <= wm.W || both.H <= wm.H {
			t.Errorf("%s: no shadow around the outline", tt.color)
		}
	}
	// A long text is drawn smaller, and its outline with it.
	share := func(text string) float64 {
		plain := FromText(text, Fonts[0], s.Hex("#ffffff"), false, false)
		return FromText(text, Fonts[0], s.Hex("#ffffff"), false, true).H/plain.H - 1
	}
	if short, long := share("Ada"), share("Ada Ada Ada Ada Ada Ada Ada Ada Ada Ada"); math.Abs(short-long) > 0.03 {
		t.Errorf("the outline adds %.3f to a short text and %.3f to a long one", short, long)
	}
}

func TestTurned(t *testing.T) {
	for _, frame := range []image.Point{{1920, 1080}, {1080, 1920}, {101, 57}} {
		for _, mark := range [][2]float64{{100, 100}, {5000, 20}, {20, 5000}, {300, 100}} {
			for _, size := range []float64{5, 25, 100} {
				for angle := -MaxAngle; angle <= MaxAngle; angle += 7.5 {
					for pos := range 9 {
						r := Placement{Preset(pos), size, 100, false, angle}.Place(frame, mark[0], mark[1])
						if !r.In(image.Rectangle{Max: frame}) || r.Empty() || r.Min.X%2 != 0 || r.Min.Y%2 != 0 {
							t.Fatalf("frame %v mark %v size %v angle %v position %d: %v", frame, mark, size, angle, pos, r)
						}
					}
				}
			}
		}
	}
	// It keeps its size as it turns, while there is room.
	for angle, want := range map[float64]image.Point{0: {200, 100}, 90: {100, 200}, -90: {100, 200}, 45: {213, 213}, -45: {213, 213}} {
		r := Placement{Preset(4), 20, 100, false, angle}.Place(image.Pt(1000, 1000), 2, 1)
		if r.Size() != want {
			t.Errorf("at %v degrees it takes %v, want %v", angle, r.Size(), want)
		}
	}
	// A dragged one goes to the very edges.
	p := Placement{Preset(4), 25, 100, false, 30}
	frame := image.Pt(1920, 1080)
	p.Position = Dragged(image.Pt(9999, -9999), p.Place(frame, 300, 100).Size(), frame)
	if r := p.Place(frame, 300, 100); r.Min.Y != 0 || r.Max.X < frame.X-1 || r.Max.X > frame.X {
		t.Errorf("dragged to the top right it is at %v", r)
	}
}

func TestTurnedPicture(t *testing.T) {
	bar, err := fromSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="300" height="60"><rect width="300" height="60" fill="red"/></svg>`))
	if err != nil {
		t.Fatal(err)
	}
	frame := image.Pt(1280, 720)
	for _, angle := range []float64{30, -30, 90} {
		p := Placement{Preset(8), 40, 100, false, angle}
		img, at := bar.Over(frame, 1, p)
		r := p.Place(frame, bar.W, bar.H)
		if at != r.Min || img.Rect.Size() != r.Size() {
			t.Errorf("%v degrees: drawn %v at %v, placed at %v", angle, img.Rect, at, r)
		}
		if ink := inkBounds(img); ink.Dx() < r.Dx()-3 || ink.Dy() < r.Dy()-3 {
			t.Errorf("%v degrees: ink %v of %v", angle, ink, img.Rect)
		}
		// 512 by 102 pixels, all still there.
		area, soft := 0.0, 0
		for i := 3; i < len(img.Pix); i += 4 {
			area += float64(img.Pix[i]) / 255
			if a := img.Pix[i]; a > 40 && a < 215 {
				soft++
			}
		}
		if math.Abs(area-512*102)/(512*102) > 0.02 {
			t.Errorf("%v degrees: covers %.0f pixels", angle, area)
		}
		if angle != 90 && soft < 500 {
			t.Errorf("%v degrees: only %d soft pixels along the edges", angle, soft)
		}
		// Where it is seen is where it can be held.
		for y := 0; y < img.Rect.Dy(); y += 5 {
			for x := 0; x < img.Rect.Dx(); x += 5 {
				a := img.RGBAAt(x, y).A
				// To a pixel, along its edges.
				here := at.Add(image.Pt(x, y))
				if a == 255 && !p.Holds(frame, bar.W, bar.H, here, 1) || a == 0 && p.Holds(frame, bar.W, bar.H, here, -1) {
					t.Fatalf("%v degrees: held wrongly at %d,%d, where the opacity is %d", angle, x, y, a)
				}
			}
		}
		half, _ := bar.Over(frame, 0.5, p)
		if d := half.Rect.Size().Mul(2).Sub(img.Rect.Size()); max(d.X, -d.X, d.Y, -d.Y) > 2 {
			t.Errorf("%v degrees: the half-size preview is %v, the export %v", angle, half.Rect, img.Rect)
		}
	}
	// A positive angle rises to the right.
	img, _ := bar.Over(frame, 1, Placement{Preset(4), 40, 100, false, 30})
	if size := img.Rect.Size(); img.RGBAAt(size.X-40, 40).A == 0 || img.RGBAAt(40, 40).A != 0 {
		t.Error("30 degrees does not rise to the right")
	}
}

// In a small preview a turned watermark is whole, wherever it is.
func TestTurnedPreviewWhole(t *testing.T) {
	black := image.NewRGBA(image.Rect(0, 0, 27, 100))
	draw.Draw(black, black.Rect, image.Black, image.Point{}, draw.Src)
	bar := &Watermark{W: 27, H: 100, picture: black}
	for pos := range 9 {
		// 15 by 54 pixels of the video, so 5 by 17 of the preview.
		img, _ := bar.Over(image.Pt(1920, 1080), 0.3125, Placement{Preset(pos), 5, 100, false, 90})
		area := 0
		for i := 3; i < len(img.Pix); i += 4 {
			area += int(img.Pix[i])
		}
		if area /= 255; area < 84 || area > 86 {
			t.Errorf("place %d: %d of 85 pixels in a picture of %v", pos, area, img.Rect.Size())
		}
	}
}
