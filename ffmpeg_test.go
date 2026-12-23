package main

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"
)

func testFFmpeg(t *testing.T) string {
	t.Helper()
	path := os.Getenv("INSTAMARK_FFMPEG") // to test another build
	if path == "" {
		for _, p := range installedFFmpeg() {
			if exec.Command(p, "-version").Run() == nil {
				return p
			}
		}
		t.Skip("no ffmpeg installed")
	}
	return path
}

// clip makes a video in a directory of its own.
func clip(t *testing.T, ffmpeg, name string, args ...string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)
	args = append([]string{"-v", "error", "-y"}, args...)
	if out, err := exec.Command(ffmpeg, append(args, path)...).CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	return path
}

func files(t *testing.T, dir string) (names []string) {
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

func fullFrame(t *testing.T, ffmpeg, path string) image.Image {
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

func near(a, b color.Color, tolerance int) bool {
	x, y := color.RGBAModel.Convert(a).(color.RGBA), color.RGBAModel.Convert(b).(color.RGBA)
	for _, d := range []int{int(x.R) - int(y.R), int(x.G) - int(y.G), int(x.B) - int(y.B)} {
		if max(d, -d) > tolerance {
			return false
		}
	}
	return true
}

func TestExport(t *testing.T) {
	ffmpeg := testFFmpeg(t)
	const gray = "color=c=0x406080:r=25:d=2:s="
	tone := []string{"-f", "lavfi", "-i", "sine=d=2"}
	bt709 := []string{"-vf", "scale=out_color_matrix=bt709:out_range=tv", "-colorspace", "bt709", "-color_primaries", "bt709", "-color_trc", "bt709"}
	rotated := clip(t, ffmpeg, "flat.mp4", "-f", "lavfi", "-i", gray+"640x360", "-pix_fmt", "yuv420p")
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
			path := clip(t, ffmpeg, tt.file, tt.args...)
			v, err := openVideo(ctx, ffmpeg, path)
			if err != nil {
				t.Fatal(err)
			}
			if v.size != tt.size || v.duration == 0 {
				t.Fatalf("size %v, duration %v", v.size, v.duration)
			}
			orange := color.RGBA{240, 120, 20, 255}
			mark := image.NewRGBA(image.Rect(0, 0, 100, 60))
			draw.Draw(mark, mark.Bounds(), image.NewUniform(orange), image.Point{}, draw.Src)
			at := image.Pt(200, 100)
			last := -1.0
			out, err := v.export(ctx, ffmpeg, "", mark, at, encoding{speed: defaultSpeed}, func(p float64) { last = p })
			if err != nil {
				t.Fatal(err)
			}
			if want := filepath.Join(filepath.Dir(path), "a-instamark.mp4"); out != want {
				t.Errorf("saved %s, want %s", out, want)
			}
			if last < 0.5 { // the last frame's start, well short of the end in a short clip
				t.Errorf("progress ended at %v", last)
			}
			got, err := openVideo(ctx, ffmpeg, out)
			if err != nil {
				t.Fatal(err)
			}
			if d := got.duration - v.duration; d.Abs() > 100*time.Millisecond || got.size != v.size {
				t.Errorf("exported %v %v, from %v %v", got.size, got.duration, v.size, v.duration)
			}
			frame := fullFrame(t, ffmpeg, out)
			if c := frame.At(250, 130); !near(c, orange, 6) {
				t.Errorf("the watermark is %v, want %v", c, orange)
			}
			for _, p := range []image.Point{{194, 130}, {306, 130}, {250, 94}, {250, 166}, {tt.size.X - 1, tt.size.Y - 1}} {
				if c := frame.At(p.X, p.Y); !near(c, v.frame.At(0, 0), 6) {
					t.Errorf("%v outside the watermark is %v, want %v", p, c, v.frame.At(0, 0))
				}
			}
			info, _ := exec.Command(ffmpeg, "-hide_banner", "-i", out).CombinedOutput()
			if has := bytes.Contains(info, []byte("Audio: aac")); has != tt.audio {
				t.Errorf("audio %v, want %v", has, tt.audio)
			}
			if again, err := v.export(ctx, ffmpeg, "", mark, at, encoding{speed: defaultSpeed}, func(float64) {}); err != nil || filepath.Base(again) != "a-instamark-2.mp4" {
				t.Errorf("a second export saved %s, %v", again, err)
			}
			if n := files(t, filepath.Dir(path)); len(n) != 3 {
				t.Errorf("files left: %v", n)
			}
		})
	}
}

func TestExportCanceled(t *testing.T) {
	ffmpeg := testFFmpeg(t)
	path := clip(t, ffmpeg, "a.mp4", "-f", "lavfi", "-i", "testsrc2=s=1920x1080:d=20", "-preset", "ultrafast", "-pix_fmt", "yuv420p")
	v, err := openVideo(t.Context(), ffmpeg, path)
	if err != nil {
		t.Fatal(err)
	}
	for _, enc := range []encoding{{speed: defaultSpeed}, {limit: 1_000_000, speed: defaultSpeed}} {
		ctx, cancel := context.WithCancel(t.Context())
		_, err = v.export(ctx, ffmpeg, "", image.NewRGBA(image.Rect(0, 0, 10, 10)), image.Point{}, enc, func(p float64) {
			if p >= 0 {
				cancel()
			}
		})
		if !errors.Is(err, context.Canceled) {
			t.Errorf("error %v", err)
		}
		if n := files(t, filepath.Dir(path)); len(n) != 1 {
			t.Errorf("files left: %v", n)
		}
	}
}

func TestOpenNotVideo(t *testing.T) {
	ffmpeg := testFFmpeg(t)
	path := filepath.Join(t.TempDir(), "notes.txt")
	os.WriteFile(path, []byte("hello"), 0o600)
	if _, err := openVideo(t.Context(), ffmpeg, path); err == nil || !strings.Contains(err.Error(), "notes.txt") {
		t.Errorf("error %v", err)
	}
	audio := clip(t, ffmpeg, "a.m4a", "-f", "lavfi", "-i", "sine=d=2")
	if _, err := openVideo(t.Context(), ffmpeg, audio); err == nil {
		t.Error("a sound opens as a video")
	}
}

// zipped makes an archive as the builds come in, with a program and more.
func zipped(t *testing.T, name, program string) []byte {
	t.Helper()
	var archive bytes.Buffer
	w := zip.NewWriter(&archive)
	for _, f := range [][2]string{{"doc/ffmpeg.html", "a page"}, {"bin/ffprobe.exe", "another program"}, {name, program}} {
		out, err := w.Create(f[0])
		if err != nil {
			t.Fatal(err)
		}
		out.Write([]byte(f[1]))
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return archive.Bytes()
}

func TestDownload(t *testing.T) {
	archive := zipped(t, "ffmpeg-9.1/bin/ffmpeg.exe", "a program")
	sum := sha256.Sum256(archive)
	status := http.StatusOK
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(status)
		w.Write(archive)
	}))
	defer server.Close()

	dir := t.TempDir()
	dst := filepath.Join(dir, "ffmpeg")
	bad := build{server.URL, strings.Repeat("0", 64)}
	good := build{server.URL, hex.EncodeToString(sum[:])}
	if err := bad.download(t.Context(), dst, func(float64) {}); err == nil {
		t.Error("a file with another hash is accepted")
	}
	status = http.StatusNotFound
	if err := good.download(t.Context(), dst, func(float64) {}); err == nil {
		t.Error("an error page is accepted")
	}
	if n := files(t, dir); len(n) != 0 {
		t.Errorf("files left: %v", n)
	}
	status = http.StatusOK
	if err := good.download(t.Context(), dst, func(float64) {}); err != nil {
		t.Fatal(err)
	}
	if data, _ := os.ReadFile(dst); string(data) != "a program" {
		t.Errorf("downloaded %q", data)
	}

	archive = zipped(t, "README", "no program")
	sum = sha256.Sum256(archive)
	if err := (build{server.URL, hex.EncodeToString(sum[:])}).download(t.Context(), dst, func(float64) {}); err == nil {
		t.Error("an archive without ffmpeg is accepted")
	}
}

// TestNewerFFmpeg has the build that an earlier version of the app downloaded.
func TestNewerFFmpeg(t *testing.T) {
	archive := zipped(t, "ffmpeg", "a newer program")
	online := false
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		if !online {
			w.WriteHeader(http.StatusNotFound)
		}
		w.Write(archive)
	}))
	defer server.Close()
	platform := runtime.GOOS + "/" + runtime.GOARCH
	was, had := builds[platform]
	t.Cleanup(func() {
		if delete(builds, platform); had {
			builds[platform] = was
		}
	})
	sum := sha256.Sum256(archive)
	builds[platform] = build{server.URL, hex.EncodeToString(sum[:])}

	dir := t.TempDir()
	exe := ""
	if runtime.GOOS == "windows" {
		exe = ".exe"
	}
	old := filepath.Join(dir, "ffmpeg-6.1.1"+exe)
	os.WriteFile(old, []byte("an old program"), 0o700)
	if _, err := findFFmpeg(t.Context(), nil, dir, func(float64) {}); err == nil {
		t.Error("the old build is used")
	}
	online = true
	path, err := findFFmpeg(t.Context(), nil, dir, func(float64) {})
	if err != nil {
		t.Fatal(err)
	}
	if data, _ := os.ReadFile(path); string(data) != "a newer program" {
		t.Errorf("found %q", data)
	}
	if got, want := files(t, dir), []string{"ffmpeg-9.1" + exe}; !slices.Equal(got, want) {
		t.Errorf("files %v, want %v", got, want)
	}
}

// TestRealDownload downloads the build for this machine and exports with it.
//
//	INSTAMARK_DOWNLOAD=1 go test -run RealDownload
func TestRealDownload(t *testing.T) {
	if os.Getenv("INSTAMARK_DOWNLOAD") == "" {
		t.Skip("INSTAMARK_DOWNLOAD is not set")
	}
	dir := t.TempDir()
	ffmpeg, err := findFFmpeg(t.Context(), nil, dir, func(float64) {})
	if err != nil {
		t.Fatal(err)
	}
	if again, err := findFFmpeg(t.Context(), nil, dir, func(float64) { t.Error("downloaded twice") }); again != ffmpeg || err != nil {
		t.Fatal(again, err)
	}
	t.Setenv("INSTAMARK_FFMPEG", ffmpeg)
	t.Run("Export", TestExport)
	t.Run("ExportLimit", TestExportLimit)
	t.Run("FrameAt", TestFrameAt)
}
