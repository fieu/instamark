package main

import (
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"instamark/internal/mediatest"
)

// hdrClip makes an HDR video of a color.
func hdrClip(t *testing.T, ffmpeg, transfer string, c color.Color) string {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 640, 360))
	draw.Draw(img, img.Rect, image.NewUniform(c), image.Point{}, draw.Src)
	path := filepath.Join(t.TempDir(), "frame.png")
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := png.Encode(f, toHDR(img, transfer)); err != nil {
		t.Fatal(err)
	}
	return mediatest.Clip(t, ffmpeg, "a.mov", "-loop", "1", "-t", "2", "-i", path, "-vf", "scale=out_color_matrix=bt2020:out_range=tv,format=yuv420p10le,setparams=color_primaries=bt2020:color_trc="+transfer,
		"-c:v", "libx265", "-x265-params", "log-level=error", "-tag:v", "hvc1", "-color_primaries", "bt2020", "-color_trc", transfer, "-colorspace", "bt2020nc", "-color_range", "tv")
}

func TestHDR(t *testing.T) {
	ffmpeg := mediatest.FFmpeg(t)
	if !canHEVC(t.Context(), ffmpeg) {
		t.Skip("no libx265")
	}
	blue, orange := color.RGBA{60, 100, 140, 255}, color.RGBA{200, 120, 60, 255}
	for _, transfer := range []string{hlg, pq} {
		for _, tt := range []struct {
			name string
			enc  encoding
			hdr  bool
		}{
			{"balanced", encoding{speed: defaultSpeed}, true},
			{"chip", encoding{speed: onChip}, true},
			{"no chip", encoding{speed: "superfast"}, true}, // what stands in for one
			{"limited", encoding{speed: defaultSpeed, limit: 10_000_000}, false},
			{"trimmed", encoding{speed: defaultSpeed, part: trim{500 * time.Millisecond, 1500 * time.Millisecond}}, true},
			{"trimmed, on the chip", encoding{speed: onChip, part: trim{500 * time.Millisecond, 1500 * time.Millisecond}}, true},
			{"trimmed and limited", encoding{speed: defaultSpeed, limit: 10_000_000, part: trim{500 * time.Millisecond, 1500 * time.Millisecond}}, false},
		} {
			t.Run(transfer+" "+tt.name, func(t *testing.T) {
				t.Parallel()
				path := hdrClip(t, ffmpeg, transfer, blue)
				v, err := openVideo(t.Context(), ffmpeg, path)
				if err != nil {
					t.Fatal(err)
				}
				if v.transfer != transfer || !mediatest.Near(v.frame.At(300, 200), blue, 13) {
					t.Errorf("opened as %q, %v, want %v", v.transfer, v.frame.At(300, 200), blue)
				}
				mark := image.NewRGBA(image.Rect(0, 0, 100, 60))
				draw.Draw(mark, mark.Rect, image.NewUniform(orange), image.Point{}, draw.Src)
				out, err := v.export(t.Context(), ffmpeg, "", mark, image.Pt(200, 100), tt.enc, func(float64) {})
				if err != nil {
					t.Fatal(err)
				}
				got, err := openVideo(t.Context(), ffmpeg, out)
				if err != nil {
					t.Fatal(err)
				}
				want := 2 * time.Second
				if tt.enc.part != (trim{}) {
					want = time.Second
				}
				if d := got.duration - want; d.Abs() > 80*time.Millisecond {
					t.Errorf("lasts %v, want %v", got.duration, want)
				}
				if (got.transfer == transfer) != tt.hdr {
					t.Errorf("exported as %q", got.transfer)
				}
				// The preview of HLG is off by up to 14 itself, as its curve works on
				// each color alone, and the quickest encoder by a little more.
				if c := got.frame.At(250, 130); !mediatest.Near(c, orange, 17) {
					t.Errorf("the watermark is %v, want %v", c, orange)
				}
				if c := got.frame.At(500, 300); !mediatest.Near(c, blue, 14) {
					t.Errorf("the video is %v, want %v", c, blue)
				}
				info, _ := exec.Command(ffmpeg, "-hide_banner", "-i", out).CombinedOutput()
				tags := []string{"Video: h264", "yuv420p(tv, bt709"}
				if tt.hdr {
					tags = []string{"hvc1", "yuv420p10le(tv, bt2020nc/bt2020/" + transfer}
				}
				for _, s := range tags {
					if !strings.Contains(string(info), s) {
						t.Errorf("no %q in %s", s, info)
					}
				}
			})
		}
	}
}

// TestChip exports with the video chip, or without one if this computer has
// none that ffmpeg can use.
func TestChip(t *testing.T) {
	ffmpeg := mediatest.FFmpeg(t)
	path := mediatest.Clip(t, ffmpeg, "a.mp4", "-f", "lavfi", "-i", "color=c=0x406080:r=25:d=2:s=640x360", "-pix_fmt", "yuv420p")
	v, err := openVideo(t.Context(), ffmpeg, path)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("chip: %v", v.hardware(t.Context(), ffmpeg, false))
	orange := color.RGBA{240, 120, 20, 255}
	mark := image.NewRGBA(image.Rect(0, 0, 100, 60))
	draw.Draw(mark, mark.Rect, image.NewUniform(orange), image.Point{}, draw.Src)
	check := func() {
		t.Helper()
		out, err := v.export(t.Context(), ffmpeg, "", mark, image.Pt(200, 100), encoding{speed: onChip}, func(float64) {})
		if err != nil {
			t.Fatal(err)
		}
		if c := mediatest.FullFrame(t, ffmpeg, out).At(250, 130); !mediatest.Near(c, orange, 8) {
			t.Errorf("the watermark is %v", c)
		}
	}
	check()
	// One that fails gives way to the processor.
	old := chips
	defer func() { chips = old; chipFound.Clear() }()
	chipFound.Clear()
	chips = map[string][][]string{"darwin": {{"none"}}, "windows": {{"none"}}, "linux": {{"none"}}}
	if args := v.hardware(t.Context(), ffmpeg, false); args != nil {
		t.Errorf("found %v", args)
	}
	check()
}
