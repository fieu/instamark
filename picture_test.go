package main

import (
	"bytes"
	"encoding/binary"
	"hash/crc32"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/ui"
	"golang.org/x/image/bmp"
)

// halves is a picture with a red left half and a clear or blue right one.
func halves(w, h int, right color.Color) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			if x < w/2 {
				img.Set(x, y, red)
			} else {
				img.Set(x, y, right)
			}
		}
	}
	return img
}

func encoded(t *testing.T, format string, img image.Image) []byte {
	t.Helper()
	var out bytes.Buffer
	var err error
	switch format {
	case "png":
		err = png.Encode(&out, img)
	case "jpg":
		err = jpeg.Encode(&out, img, &jpeg.Options{Quality: 95})
	case "bmp":
		err = bmp.Encode(&out, img)
	}
	if err != nil {
		t.Fatal(err)
	}
	return out.Bytes()
}

// TestPictures drops each kind of image and exports a video with it.
func TestPictures(t *testing.T) {
	for _, format := range []string{"png", "jpg", "bmp"} {
		t.Run(format, func(t *testing.T) {
			right := color.Color(blue)
			if format == "png" {
				right = color.NRGBA{}
			}
			a, tt, dir := batch(t, map[string]string{"a.mp4": "640x360"}, "a.mp4")
			path := filepath.Join(t.TempDir(), "Logo."+format)
			os.WriteFile(path, encoded(t, format, halves(200, 100, right)), 0o600)
			tt.DropFiles(ui.Point{X: 400, Y: 300}, path)
			a.opacity.Set(100)
			tt.Frame()
			if a.kind.Peek() != imageMark || !tt.HasText("Logo."+format) || len(a.items.Peek()) != 1 {
				t.Fatalf("texts %q", tt.Texts())
			}
			click(t, tt, "Add Watermark")
			settle(t, a, tt)
			before, err := openVideo(t.Context(), a.ffmpeg, filepath.Join(dir, "a.mp4"))
			if err != nil {
				t.Fatal(err)
			}
			after, err := openVideo(t.Context(), a.ffmpeg, filepath.Join(dir, "a-instamark.mp4"))
			if err != nil {
				t.Fatal(err)
			}
			r := a.rectIn(after.size)
			y := (r.Min.Y + r.Max.Y) / 2
			if got := after.frame.At(r.Min.X+r.Dx()/4, y); !near(got, red, 25) {
				t.Errorf("left half %v", got)
			}
			x, want := r.Min.X+r.Dx()*3/4, right
			if format == "png" {
				want = before.frame.At(x, y) // the video shows through
			}
			if got := after.frame.At(x, y); !near(got, want, 25) {
				t.Errorf("right half %v, want %v", got, want)
			}
		})
	}
}

func TestPictureOrientation(t *testing.T) {
	plain := encoded(t, "jpg", halves(80, 40, blue))
	// Where the red half is once upright: left, top, right or bottom.
	for o, want := range map[int]string{0: "left", 1: "left", 2: "right", 3: "right", 4: "left", 5: "top", 6: "top", 7: "bottom", 8: "bottom", 9: "left"} {
		for _, order := range []binary.AppendByteOrder{binary.BigEndian, binary.LittleEndian} {
			exif := []byte("Exif\x00\x00MM\x00\x2a")
			if order == binary.AppendByteOrder(binary.LittleEndian) {
				exif = []byte("Exif\x00\x00II\x2a\x00")
			}
			exif = order.AppendUint32(exif, 8)
			exif = order.AppendUint16(exif, 1)
			exif = order.AppendUint16(exif, 0x0112)
			exif = order.AppendUint16(exif, 3)
			exif = order.AppendUint32(exif, 1)
			exif = order.AppendUint16(exif, uint16(o))
			exif = append(exif, 0, 0)
			data := append([]byte{0xff, 0xd8, 0xff, 0xe1}, binary.BigEndian.AppendUint16(nil, uint16(len(exif)+2))...)
			data = append(append(data, exif...), plain[2:]...)
			wm, err := pictureWatermark(data)
			if err != nil {
				t.Fatal(err)
			}
			w, h := int(wm.w), int(wm.h)
			at := map[string]image.Point{"left": {w / 8, h / 2}, "right": {w * 7 / 8, h / 2}, "top": {w / 2, h / 8}, "bottom": {w / 2, h * 7 / 8}}[want]
			if got := wm.picture.At(at.X, at.Y); !near(got, red, 25) || (w > h) != (want == "left" || want == "right") {
				t.Errorf("orientation %d: %v by %v, %v at the %s", o, w, h, got, want)
			}
			// Cut short, it is an error or a picture, never a crash.
			for n := range len(exif) + 10 {
				orientation(data[:n])
			}
		}
	}
}

func TestPictureSizes(t *testing.T) {
	wm, err := pictureWatermark(encoded(t, "png", image.NewGray(image.Rect(0, 0, 8000, 1000))))
	if err != nil || wm.w != maxPicture || wm.h != maxPicture/8 {
		t.Errorf("%+v, %v", wm, err)
	}
	// A small file that claims to be huge.
	bomb := encoded(t, "png", image.NewGray(image.Rect(0, 0, 1, 1)))
	binary.BigEndian.PutUint32(bomb[16:], 1<<20)
	binary.BigEndian.PutUint32(bomb[20:], 1<<20)
	binary.BigEndian.PutUint32(bomb[29:], crc32.ChecksumIEEE(bomb[12:29]))
	if _, err := imageWatermark(bomb); err != errPictureTooLarge {
		t.Errorf("huge picture: %v", err)
	}
	if _, err := imageWatermark(bomb[:40]); err == nil {
		t.Error("a cut file is a logo")
	}
}

func BenchmarkPicture(b *testing.B) {
	var data bytes.Buffer
	png.Encode(&data, image.NewGray(image.Rect(0, 0, 4000, 3000)))
	wm, err := pictureWatermark(data.Bytes())
	if err != nil {
		b.Fatal(err)
	}
	b.ResetTimer()
	for i := range b.N {
		wm.draw(image.Pt(600+i%2, 450), 70)
	}
}

func TestPictureSettings(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	data := encoded(t, "png", halves(20, 10, blue))
	a := newApp()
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
	b := newApp()
	if err := b.loadSettings(path); err != nil {
		t.Fatal(err)
	}
	if l := b.logo.Peek(); b.kind.Peek() != imageMark || l == nil || l.name != "logo.png" || l.mark.w != 20 || l.mark.h != 10 || !bytes.Equal(l.data, data) {
		t.Errorf("restored %+v", l)
	}
}
