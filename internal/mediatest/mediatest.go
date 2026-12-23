// Package mediatest makes and inspects the videos and pictures of tests.
package mediatest

import (
	"bytes"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"golang.org/x/image/bmp"
)

// FFmpeg is the ffmpeg to test with. Without one the test is skipped.
func FFmpeg(t *testing.T) string {
	t.Helper()
	path := os.Getenv("INSTAMARK_FFMPEG") // to test another build
	if path == "" {
		var err error
		if path, err = exec.LookPath("ffmpeg"); err != nil {
			t.Skip("no ffmpeg installed")
		}
	}
	return path
}

// Clip makes a video in a directory of its own.
func Clip(t *testing.T, ffmpeg, name string, args ...string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)
	args = append([]string{"-v", "error", "-y"}, args...)
	if out, err := exec.Command(ffmpeg, append(args, path)...).CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	return path
}

// Files lists the names in a folder.
func Files(t *testing.T, dir string) (names []string) {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		names = append(names, e.Name())
	}
	return names
}

// FullFrame is the first frame of a video, in its own size.
func FullFrame(t *testing.T, ffmpeg, path string) image.Image {
	t.Helper()
	out, err := exec.Command(ffmpeg, "-v", "error", "-i", path, "-frames:v", "1", "-f", "image2pipe", "-c:v", "png", "-").Output()
	if err != nil {
		t.Fatal(err)
	}
	img, err := png.Decode(bytes.NewReader(out))
	if err != nil {
		t.Fatal(err)
	}
	return img
}

// Near tells whether two colors differ by no more than tolerance in each part.
func Near(a, b color.Color, tolerance int) bool {
	x, y := color.RGBAModel.Convert(a).(color.RGBA), color.RGBAModel.Convert(b).(color.RGBA)
	for _, d := range []int{int(x.R) - int(y.R), int(x.G) - int(y.G), int(x.B) - int(y.B)} {
		if max(d, -d) > tolerance {
			return false
		}
	}
	return true
}

// Halves is a picture with a red left half and a clear or blue right one.
func Halves(w, h int, right color.Color) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			if x < w/2 {
				img.Set(x, y, Red)
			} else {
				img.Set(x, y, right)
			}
		}
	}
	return img
}

// Encoded is a picture as a png, jpg or bmp file.
func Encoded(t *testing.T, format string, img image.Image) []byte {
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

// Red and Blue are the colors that RedThenBlue and Halves have.
var Red, Blue = color.RGBA{255, 0, 0, 255}, color.RGBA{0, 0, 255, 255}

// RedThenBlue is a video red for two seconds, then blue for two.
func RedThenBlue(t *testing.T, ffmpeg, name string, more ...string) string {
	args := []string{"-f", "lavfi", "-i", "color=red:s=640x360:d=2[a];color=blue:s=640x360:d=2[b];[a][b]concat"}
	return Clip(t, ffmpeg, name, append(append(args, more...), "-pix_fmt", "yuv420p")...)
}
