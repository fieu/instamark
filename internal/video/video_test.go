package video

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/color"
	"image/draw"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"instamark/internal/ffmpeg"
	"instamark/internal/mediatest"
)

func TestExport(t *testing.T) {
	ffmpeg := mediatest.FFmpeg(t)
	const gray = "color=c=0x406080:r=25:d=2:s="
	tone := []string{"-f", "lavfi", "-i", "sine=d=2"}
	bt709 := []string{"-vf", "scale=out_color_matrix=bt709:out_range=tv", "-colorspace", "bt709", "-color_primaries", "bt709", "-color_trc", "bt709"}
	rotated := mediatest.Clip(t, ffmpeg, "flat.mp4", "-f", "lavfi", "-i", gray+"640x360", "-pix_fmt", "yuv420p")
	tests := []struct {
		name, file string
		args       []string
		size       image.Point
		audio      bool
	}{
		{"landscape with audio", "a.mp4", append(append([]string{"-f", "lavfi", "-i", gray + "640x360"}, tone...), "-pix_fmt", "yuv420p"), image.Pt(640, 360), true},
		{"bt709", "a.mov", append([]string{"-f", "lavfi", "-i", gray + "1280x720", "-pix_fmt", "yuv420p"}, bt709...), image.Pt(1280, 720), false},
		{"rotated", "a.mp4", []string{"-display_rotation", "90", "-i", rotated, "-c", "copy"}, image.Pt(360, 640), false},
		{"odd size", "a.mkv", []string{"-f", "lavfi", "-i", gray + "641x361", "-pix_fmt", "yuv444p"}, image.Pt(640, 360), false},
		{"wide pixels", "a.mp4", []string{"-f", "lavfi", "-i", gray + "320x360", "-vf", "setsar=2", "-pix_fmt", "yuv420p"}, image.Pt(640, 360), false},
		{"full range", "a.mp4", []string{"-f", "lavfi", "-i", gray + "640x360", "-vf", "scale=out_range=pc", "-pix_fmt", "yuvj420p"}, image.Pt(640, 360), false},
		{"under a second", "a.mp4", []string{"-f", "lavfi", "-i", "color=c=0x406080:r=25:d=0.4:s=640x360", "-pix_fmt", "yuv420p"}, image.Pt(640, 360), false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			ctx := t.Context()
			path := mediatest.Clip(t, ffmpeg, tt.file, tt.args...)
			v, err := Open(ctx, ffmpeg, path)
			if err != nil {
				t.Fatal(err)
			}
			if v.Size != tt.size || v.Duration == 0 {
				t.Fatalf("size %v, duration %v", v.Size, v.Duration)
			}
			orange := color.RGBA{240, 120, 20, 255}
			mark := image.NewRGBA(image.Rect(0, 0, 100, 60))
			draw.Draw(mark, mark.Bounds(), image.NewUniform(orange), image.Point{}, draw.Src)
			at := image.Pt(200, 100)
			last := -1.0
			out, err := v.Export(ctx, ffmpeg, "", mark, at, Encoding{Speed: DefaultSpeed}, func(p float64) { last = p })
			if err != nil {
				t.Fatal(err)
			}
			if want := filepath.Join(filepath.Dir(path), "a-instamark.mp4"); out != want {
				t.Errorf("saved %s, want %s", out, want)
			}
			if last < 0.5 { // the last frame's start, well short of the end in a short clip
				t.Errorf("progress ended at %v", last)
			}
			got, err := Open(ctx, ffmpeg, out)
			if err != nil {
				t.Fatal(err)
			}
			if d := got.Duration - v.Duration; d.Abs() > 100*time.Millisecond || got.Size != v.Size {
				t.Errorf("exported %v %v, from %v %v", got.Size, got.Duration, v.Size, v.Duration)
			}
			frame := mediatest.FullFrame(t, ffmpeg, out)
			if c := frame.At(250, 130); !mediatest.Near(c, orange, 6) {
				t.Errorf("the watermark is %v, want %v", c, orange)
			}
			for _, p := range []image.Point{{194, 130}, {306, 130}, {250, 94}, {250, 166}, {tt.size.X - 1, tt.size.Y - 1}} {
				if c := frame.At(p.X, p.Y); !mediatest.Near(c, v.Frame.At(0, 0), 6) {
					t.Errorf("%v outside the watermark is %v, want %v", p, c, v.Frame.At(0, 0))
				}
			}
			info, _ := exec.Command(ffmpeg, "-hide_banner", "-i", out).CombinedOutput()
			if has := bytes.Contains(info, []byte("Audio: aac")); has != tt.audio {
				t.Errorf("audio %v, want %v", has, tt.audio)
			}
			if again, err := v.Export(ctx, ffmpeg, "", mark, at, Encoding{Speed: DefaultSpeed}, func(float64) {}); err != nil || filepath.Base(again) != "a-instamark-2.mp4" {
				t.Errorf("a second export saved %s, %v", again, err)
			}
			if n := mediatest.Files(t, filepath.Dir(path)); len(n) != 3 {
				t.Errorf("files left: %v", n)
			}
		})
	}
}

func TestExportCanceled(t *testing.T) {
	ffmpeg := mediatest.FFmpeg(t)
	path := mediatest.Clip(t, ffmpeg, "a.mp4", "-f", "lavfi", "-i", "testsrc2=s=1920x1080:d=20", "-preset", "ultrafast", "-pix_fmt", "yuv420p")
	v, err := Open(t.Context(), ffmpeg, path)
	if err != nil {
		t.Fatal(err)
	}
	for _, enc := range []Encoding{{Speed: DefaultSpeed}, {Limit: 1_000_000, Speed: DefaultSpeed}} {
		ctx, cancel := context.WithCancel(t.Context())
		_, err = v.Export(ctx, ffmpeg, "", image.NewRGBA(image.Rect(0, 0, 10, 10)), image.Point{}, enc, func(p float64) {
			if p >= 0 {
				cancel()
			}
		})
		if !errors.Is(err, context.Canceled) {
			t.Errorf("error %v", err)
		}
		if n := mediatest.Files(t, filepath.Dir(path)); len(n) != 1 {
			t.Errorf("files left: %v", n)
		}
	}
}

func TestOpenNotVideo(t *testing.T) {
	ffmpeg := mediatest.FFmpeg(t)
	path := filepath.Join(t.TempDir(), "notes.txt")
	os.WriteFile(path, []byte("hello"), 0o600)
	if _, err := Open(t.Context(), ffmpeg, path); err == nil || !strings.Contains(err.Error(), "notes.txt") {
		t.Errorf("error %v", err)
	}
	audio := mediatest.Clip(t, ffmpeg, "a.m4a", "-f", "lavfi", "-i", "sine=d=2")
	if _, err := Open(t.Context(), ffmpeg, audio); err == nil {
		t.Error("a sound opens as a video")
	}
}

// TestRealDownload downloads the build for this machine and exports with it.
//
//	INSTAMARK_DOWNLOAD=1 go test -run RealDownload ./internal/video
func TestRealDownload(t *testing.T) {
	if os.Getenv("INSTAMARK_DOWNLOAD") == "" {
		t.Skip("INSTAMARK_DOWNLOAD is not set")
	}
	dir := t.TempDir()
	program, err := ffmpeg.Find(t.Context(), dir, func(float64) {})
	if err != nil {
		t.Fatal(err)
	}
	if again, err := ffmpeg.Find(t.Context(), dir, func(float64) { t.Error("downloaded twice") }); again != program || err != nil {
		t.Fatal(again, err)
	}
	t.Setenv("INSTAMARK_FFMPEG", program)
	t.Run("Export", TestExport)
	t.Run("ExportLimit", TestExportLimit)
	t.Run("FrameAt", TestFrameAt)
}

func TestFrameAt(t *testing.T) {
	ffmpeg := mediatest.FFmpeg(t)
	flat := mediatest.RedThenBlue(t, ffmpeg, "flat.mp4")
	for name, path := range map[string]string{
		"plain":       flat,
		"upright":     mediatest.Clip(t, ffmpeg, "a.mp4", "-display_rotation", "90", "-i", flat, "-c", "copy"),
		"longer song": mediatest.RedThenBlue(t, ffmpeg, "b.mp4", "-f", "lavfi", "-i", "sine=d=4.7"),
	} {
		v, err := Open(t.Context(), ffmpeg, path)
		if err != nil {
			t.Fatal(name, err)
		}
		for at, want := range map[float64]color.Color{0: mediatest.Red, v.At: v.Frame.At(9, 9), 1.9: mediatest.Red, 2.1: mediatest.Blue, v.Duration.Seconds(): mediatest.Blue} {
			frame, err := v.FrameAt(t.Context(), ffmpeg, at)
			if err != nil {
				t.Errorf("%s at %v: %v", name, at, err)
			} else if frame.Rect != v.Frame.Rect || !mediatest.Near(frame.At(9, 9), want, 12) {
				t.Errorf("%s at %v: %v %v, want %v", name, at, frame.Rect, frame.At(9, 9), want)
			}
		}
	}
}
