package app

import (
	"bytes"
	"image/color"
	"os"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/ui"

	"instamark/internal/mediatest"
	"instamark/internal/video"
)

// TestPictures drops each kind of image and exports a video with it.
func TestPictures(t *testing.T) {
	for _, format := range []string{"png", "jpg", "bmp"} {
		t.Run(format, func(t *testing.T) {
			right := color.Color(mediatest.Blue)
			if format == "png" {
				right = color.NRGBA{}
			}
			a, tt, dir := batch(t, map[string]string{"a.mp4": "640x360"}, "a.mp4")
			path := filepath.Join(t.TempDir(), "Logo."+format)
			os.WriteFile(path, mediatest.Encoded(t, format, mediatest.Halves(200, 100, right)), 0o600)
			tt.DropFiles(ui.Point{X: 400, Y: 300}, path)
			a.opacity.Set(100)
			tt.Frame()
			if a.kind.Peek() != imageMark || !tt.HasText("Logo."+format) || len(a.items.Peek()) != 1 {
				t.Fatalf("texts %q", tt.Texts())
			}
			click(t, tt, "Add Watermark")
			settle(t, a, tt)
			before, err := video.Open(t.Context(), a.ffmpeg, filepath.Join(dir, "a.mp4"))
			if err != nil {
				t.Fatal(err)
			}
			after, err := video.Open(t.Context(), a.ffmpeg, filepath.Join(dir, "a-instamark.mp4"))
			if err != nil {
				t.Fatal(err)
			}
			r := a.rectIn(after.Size)
			y := (r.Min.Y + r.Max.Y) / 2
			if got := after.Frame.At(r.Min.X+r.Dx()/4, y); !mediatest.Near(got, mediatest.Red, 25) {
				t.Errorf("left half %v", got)
			}
			x, want := r.Min.X+r.Dx()*3/4, right
			if format == "png" {
				want = before.Frame.At(x, y) // the video shows through
			}
			if got := after.Frame.At(x, y); !mediatest.Near(got, want, 25) {
				t.Errorf("right half %v, want %v", got, want)
			}
		})
	}
}

func TestPictureSettings(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	data := mediatest.Encoded(t, "png", mediatest.Halves(20, 10, mediatest.Blue))
	a := testApp("ffmpeg")
	a.settingsPath, a.unsaved = path, true
	l, err := newLogo("logo.png", data)
	if err != nil {
		t.Fatal(err)
	}
	a.logo.Set(l)
	a.kind.Set(imageMark)
	if err := a.saveSettings(); err != nil {
		t.Fatal(err)
	}
	b := testApp("ffmpeg")
	if err := b.loadSettings(path); err != nil {
		t.Fatal(err)
	}
	if l := b.logo.Peek(); b.kind.Peek() != imageMark || l == nil || l.name != "logo.png" || l.mark.W != 20 || l.mark.H != 10 || !bytes.Equal(l.data, data) {
		t.Errorf("restored %+v", l)
	}
}
