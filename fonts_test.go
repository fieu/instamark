package main

import (
	"math"
	"os"
	"testing"

	s "github.com/egoist/mygo/style"
)

// TestFonts checks that every font loads, draws text of its own rather than
// the system's, and is not cut off.
func TestFonts(t *testing.T) {
	if err := loadFonts(); err != nil {
		t.Fatal(err)
	}
	black := s.Hex("#000000")
	seen := map[float64]string{}
	for _, f := range fonts {
		wm := textWatermark("Sample Studio", f, black, false, false)
		if wm == nil {
			t.Fatalf("%s draws nothing", f.name)
		}
		ratio := math.Round(wm.w/wm.h*1000) / 1000
		if other := seen[ratio]; other != "" {
			t.Errorf("%s looks like %s", f.name, other)
		}
		seen[ratio] = f.name
		// Ink at an edge of the canvas would be cut: the picture is cropped
		// from it, so its corner tells how much room was left.
		for _, text := range []string{"WWWWWWWWWWWWWWWW", "ÅÉfgjpqy", "f", "@", "MMMMMMMMMMMMMMMMMMMMMMMMMMMMMMMMMMMMMMMM"} {
			wm := textWatermark(text, f, black, false, false)
			img := wm.picture
			if at := img.Rect.Min; at.X <= 0 || at.Y <= 0 {
				t.Errorf("%s: %q is cut off at %v", f.name, text, at)
			}
			if img.Rect.Max.X*4 >= img.Stride {
				t.Errorf("%s: %q is cut off at the right", f.name, text)
			}
		}
		if f.file != "" {
			if _, err := os.Stat("fonts/licenses/" + f.file + ".txt"); err != nil {
				t.Errorf("%s has no license: %v", f.name, err)
			}
		}
	}
}

func TestMain(m *testing.M) {
	if err := loadFonts(); err != nil {
		panic(err)
	}
	os.Exit(m.Run())
}
