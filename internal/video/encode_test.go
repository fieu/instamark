package video

import (
	"image"
	"image/color"
	"image/draw"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"instamark/internal/mediatest"
)

func TestFitIn(t *testing.T) {
	for _, tt := range []struct {
		name    string
		v       Video
		limit   int64
		ok      bool
		w, h    int // about
		fps     float64
		minimum int64 // Video bits per second
	}{
		{"a minute of 1080p", Video{Size: image.Pt(1920, 1080), FPS: 60, Duration: time.Minute}, 10e6, true, 1250, 704, 30, 1_100_000},
		{"in more room", Video{Size: image.Pt(1920, 1080), FPS: 30, Duration: time.Minute}, 50e6, true, 1920, 1080, 30, 6_000_000},
		{"upright", Video{Size: image.Pt(1080, 1920), FPS: 30, Duration: time.Minute}, 10e6, true, 704, 1250, 30, 1_100_000},
		{"ten minutes", Video{Size: image.Pt(1920, 1080), FPS: 30, Duration: 10 * time.Minute}, 10e6, true, 426, 240, 30, 70_000},
		{"small already", Video{Size: image.Pt(200, 100), FPS: 30, Duration: 10 * time.Minute}, 10e6, true, 200, 100, 30, 70_000},
		{"an hour", Video{Size: image.Pt(1920, 1080), FPS: 30, Duration: time.Hour}, 10e6, false, 0, 0, 0, 0},
	} {
		f, ok := tt.v.fitIn(tt.limit, tt.v.Duration)
		if ok != tt.ok || max(f.size.X-tt.w, tt.w-f.size.X, f.size.Y-tt.h, tt.h-f.size.Y) > 40 || f.size.X%2+f.size.Y%2 != 0 || f.fps != tt.fps || f.video < tt.minimum {
			t.Errorf("%s: %+v, %v", tt.name, f, ok)
		}
		if bytes := float64(f.video+f.audio) / 8 * tt.v.Duration.Seconds(); bytes > float64(tt.limit) {
			t.Errorf("%s: %v bytes", tt.name, bytes)
		}
	}
}

func TestExportLimit(t *testing.T) {
	ffmpeg := mediatest.FFmpeg(t)
	noisy := []string{"-f", "lavfi", "-i", "testsrc2=s=1280x720:r=60:d=8,noise=alls=30:allf=t", "-f", "lavfi", "-i", "sine=d=8", "-preset", "ultrafast", "-pix_fmt", "yuv420p"}
	calm := []string{"-f", "lavfi", "-i", "color=c=0x406080:s=640x360:d=3", "-pix_fmt", "yuv420p"}
	raw := []string{"-f", "lavfi", "-i", "testsrc2=s=640x360:d=4", "-c:v", "libx264", "-pix_fmt", "yuv420p", "-live", "1"} // tells no length, as a browser's recordings
	for _, tt := range []struct {
		name, file, speed string
		args              []string
		limit, least      int64
		part              Trim
	}{
		{"fastest", "a.mp4", "superfast", noisy, 1_000_000, 850_000, Trim{}},
		{"slowest", "a.mp4", "slow", noisy, 1_000_000, 850_000, Trim{}},
		{"tight", "a.mp4", "medium", noisy, 200_000, 150_000, Trim{}},
		{"roomy", "a.mp4", "veryfast", noisy, 12_000_000, 9_000_000, Trim{}}, // tries the usual quality first
		{"fits as it is", "a.mp4", "medium", calm, 10_000_000, 1000, Trim{}},
		{"no length", "a.mkv", "medium", raw, 150_000, 90_000, Trim{}},
		{"trimmed", "a.mp4", "medium", noisy, 1_000_000, 850_000, Trim{time.Second, 7 * time.Second}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			path := mediatest.Clip(t, ffmpeg, tt.file, tt.args...)
			v, err := Open(t.Context(), ffmpeg, path)
			if err != nil {
				t.Fatal(err)
			}
			if (v.Duration == 0) != (tt.name == "no length") {
				t.Fatalf("duration %v", v.Duration)
			}
			orange := color.RGBA{240, 120, 20, 255}
			mark := image.NewRGBA(image.Rectangle{Max: v.Size.Div(4)})
			draw.Draw(mark, mark.Rect, image.NewUniform(orange), image.Point{}, draw.Src)
			last := -1.0
			out, err := v.Export(t.Context(), ffmpeg, "", mark, v.Size.Div(4).Div(2).Mul(2), Encoding{Limit: tt.limit, Speed: tt.speed, Part: tt.part}, func(p float64) {
				if p < last {
					t.Errorf("progress went from %v to %v", last, p)
				}
				last = p
			})
			if err != nil {
				t.Fatal(err)
			}
			info, _ := os.Stat(out)
			got, err := Open(t.Context(), ffmpeg, out)
			if err != nil {
				t.Fatal(err)
			}
			t.Logf("%d bytes of %d, %v at %v fps", info.Size(), tt.limit, got.Size, got.FPS)
			if info.Size() > tt.limit || info.Size() < tt.least {
				t.Errorf("%d bytes, for a limit of %d", info.Size(), tt.limit)
			}
			want := v.Duration
			if tt.part.End > 0 {
				want = tt.part.End - tt.part.Start
			}
			if d := got.Duration - want; d.Abs() > 150*time.Millisecond || got.Duration == 0 {
				t.Errorf("lasts %v, want %v", got.Duration, want)
			}
			if c := mediatest.FullFrame(t, ffmpeg, out).At(got.Size.X*3/8, got.Size.Y*3/8); !mediatest.Near(c, orange, 25) {
				t.Errorf("the watermark is %v", c)
			}
			if n := mediatest.Files(t, filepath.Dir(path)); len(n) != 2 {
				t.Errorf("files left: %v", n)
			}
		})
	}
	t.Run("too long", func(t *testing.T) {
		path := mediatest.Clip(t, ffmpeg, "a.mp4", calm...)
		v, err := Open(t.Context(), ffmpeg, path)
		if err != nil {
			t.Fatal(err)
		}
		v.Duration = 3 * time.Hour
		_, err = v.Export(t.Context(), ffmpeg, "", v.Frame, image.Point{}, Encoding{Limit: 10_000_000, Speed: DefaultSpeed}, func(float64) {})
		if err == nil || !strings.Contains(err.Error(), "too long to fit in 10 MB") {
			t.Errorf("error %v", err)
		}
		if n := mediatest.Files(t, filepath.Dir(path)); len(n) != 1 {
			t.Errorf("files left: %v", n)
		}
	})
}
