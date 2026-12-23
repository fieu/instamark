package main

import (
	"image"
	"testing"

	s "github.com/egoist/mygo/style"
)

func TestPlace(t *testing.T) {
	for _, frame := range []image.Point{{1920, 1080}, {1080, 1920}, {101, 57}} {
		for _, mark := range [][2]float64{{100, 100}, {5000, 20}, {20, 5000}} {
			for _, size := range []float64{5, 25, 100} {
				for pos := range 9 {
					r := placement{pos, size, 100}.place(frame, mark[0], mark[1])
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
		if got := (placement{i, 10, 100}).place(image.Pt(1000, 1000), 7, 7); got != want[i] {
			t.Errorf("%s: %v, want %v", positions[i], got, want[i])
		}
	}
}

func TestTextWatermark(t *testing.T) {
	white := s.Hex("#ffffff")
	for _, blank := range []string{"", "  \n"} {
		if textWatermark(blank, white) != nil {
			t.Errorf("%q makes a watermark", blank)
		}
	}
	for _, text := range []string{"Ada", `<b> & "co"`, "🎬", "日本語", "MMMMMMMMMMMMMMMMMMMMWWWWWWWWWWWWWWWWWWWW", "gjpqÅ", "bad \x00 byte"} {
		wm := textWatermark(text, white)
		if wm == nil {
			t.Errorf("%q makes no watermark", text)
			continue
		}
		// Tight bounds: ink reaches every edge, give or take antialiasing.
		img := wm.svg.Image(int(wm.w), int(wm.h), nil)
		if ink := inkBounds(img); ink.Dx() < int(wm.w)-2 || ink.Dy() < int(wm.h)-2 {
			t.Errorf("%q: ink %v of %vx%v", text, ink, wm.w, wm.h)
		}
	}
	short, long := textWatermark("a", white), textWatermark("a < b", white)
	if long.w <= short.w*2 {
		t.Errorf("text after < is lost: %v and %v wide", short.w, long.w)
	}
	red := textWatermark("I", s.Hex("#ff0000")).draw(image.Pt(20, 60), 50)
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
