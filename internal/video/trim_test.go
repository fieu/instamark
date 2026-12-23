package video

import (
	"bytes"
	"image"
	"image/color"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"instamark/internal/mediatest"
)

// TestExportTrimmed cuts a part out of a video that turns from red to blue as
// its sound starts, after two seconds of four.
func TestExportTrimmed(t *testing.T) {
	ffmpeg := mediatest.FFmpeg(t)
	path := mediatest.RedThenBlue(t, ffmpeg, "a.mp4", "-f", "lavfi", "-i", "sine=d=2,adelay=2000")
	original, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	const ms = time.Millisecond
	both := Trim{1300 * ms, 3100 * ms}
	for _, tt := range []struct {
		name   string
		enc    Encoding
		length time.Duration
		turns  float64 // when it does, in seconds
	}{
		{"balanced", Encoding{Speed: DefaultSpeed, Part: both}, 1800 * ms, 0.7},
		{"best", Encoding{Speed: "slow", Part: both}, 1800 * ms, 0.7},
		{"chip", Encoding{Speed: OnChip, Part: both}, 1800 * ms, 0.7},
		{"start alone", Encoding{Speed: DefaultSpeed, Part: Trim{Start: 1300 * ms}}, 2700 * ms, 0.7},
		{"end alone", Encoding{Speed: DefaultSpeed, Part: Trim{End: 3100 * ms}}, 3100 * ms, 2},
		{"limited", Encoding{Limit: 60_000, Speed: DefaultSpeed, Part: both}, 1800 * ms, 0.7},
		{"limited, on the chip", Encoding{Limit: 60_000, Speed: OnChip, Part: both}, 1800 * ms, 0.7},
		{"fits as it is", Encoding{Limit: 10_000_000, Speed: DefaultSpeed, Part: both}, 1800 * ms, 0.7},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			v, err := Open(t.Context(), ffmpeg, path)
			if err != nil {
				t.Fatal(err)
			}
			last := 0.0
			out, err := v.Export(t.Context(), ffmpeg, t.TempDir(), image.NewRGBA(image.Rect(0, 0, 10, 10)), image.Point{}, tt.enc, func(p float64) { last = p })
			if err != nil {
				t.Fatal(err)
			}
			if last < 0.9 && tt.name != "fits as it is" { // which stops at the first try
				t.Errorf("progress ended at %v", last)
			}
			got, err := Open(t.Context(), ffmpeg, out)
			if err != nil {
				t.Fatal(err)
			}
			if d := got.Duration - tt.length; d.Abs() > 80*ms {
				t.Errorf("lasts %v, want %v", got.Duration, tt.length)
			}
			if info, _ := os.Stat(out); tt.enc.Limit > 0 && info.Size() > tt.enc.Limit {
				t.Errorf("%d bytes, for a limit of %d", info.Size(), tt.enc.Limit)
			}
			for at, want := range map[float64]color.Color{0: mediatest.Red, tt.turns - 0.08: mediatest.Red, tt.turns + 0.08: mediatest.Blue, tt.length.Seconds() - 0.1: mediatest.Blue} {
				if frame, err := got.FrameAt(t.Context(), ffmpeg, at); err != nil || !mediatest.Near(frame.At(320, 180), want, 25) {
					t.Errorf("at %v: %v, want %v", at, err, want)
				}
			}
			if at := soundStarts(t, ffmpeg, out); max(at-tt.turns, tt.turns-at) > 0.08 {
				t.Errorf("the sound starts at %v, want %v", at, tt.turns)
			}
		})
	}
	t.Cleanup(func() { // once they are all done
		if now, _ := os.ReadFile(path); !bytes.Equal(now, original) {
			t.Error("the original changed")
		}
	})
}

// TestTrimSources cuts videos whose pictures do not come at an even pace from
// the start of a file that is easy to seek in.
func TestTrimSources(t *testing.T) {
	ffmpeg := mediatest.FFmpeg(t)
	const ms = time.Millisecond
	turning := func(name string, more ...string) string { // from red to blue as its sound starts, at 3 of 6 seconds
		return mediatest.Clip(t, ffmpeg, name, append([]string{"-f", "lavfi", "-i", "color=red:s=320x180:d=3[a];color=blue:s=320x180:d=3[b];[a][b]concat",
			"-f", "lavfi", "-i", "sine=d=3,adelay=3000", "-pix_fmt", "yuv420p", "-c:v", "libx264"}, more...)...)
	}
	broadcast := turning("a.mts", "-g", "50", "-sc_threshold", "0")
	held := turning("held.mp4", "-vf", "select='lt(t,1)+gte(t,3)*lt(t,3.5)'", "-fps_mode", "vfr") // as a screen recording
	late := turning("late.mp4", "-af", "atrim=start=3")
	for _, tt := range []struct {
		name, path string
		part       Trim
		length     time.Duration
		turns      float64
	}{
		{"broadcast", broadcast, Trim{2500 * ms, 4500 * ms}, 2 * time.Second, 0.5},
		{"held at the start", held, Trim{2 * time.Second, 5 * time.Second}, 3 * time.Second, 1},
		{"held at the end", held, Trim{End: 5 * time.Second}, 5 * time.Second, 3},
		{"held at both, for a limit", held, Trim{2 * time.Second, 5 * time.Second}, 3 * time.Second, 1},
		{"late sound", late, Trim{2 * time.Second, 5 * time.Second}, 3 * time.Second, 1},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			v, err := Open(t.Context(), ffmpeg, tt.path)
			if err != nil {
				t.Fatal(err)
			}
			enc := Encoding{Speed: DefaultSpeed, Part: tt.part}
			if strings.HasSuffix(tt.name, "limit") {
				enc.Limit = 100_000
			}
			out, err := v.Export(t.Context(), ffmpeg, t.TempDir(), image.NewRGBA(image.Rect(0, 0, 10, 10)), image.Point{}, enc, func(float64) {})
			if err != nil {
				t.Fatal(err)
			}
			got, err := Open(t.Context(), ffmpeg, out)
			if err != nil {
				t.Fatal(err)
			}
			if d := got.Duration - tt.length; d.Abs() > 80*ms {
				t.Errorf("lasts %v, want %v", got.Duration, tt.length)
			}
			// As a player shows it: the last picture until then.
			shown := func(at float64) color.Color {
				path := filepath.Join(t.TempDir(), "frame.png")
				if log, err := exec.Command(ffmpeg, "-v", "error", "-i", out, "-vf", "fps=50:start_time=0,trim=end="+strconv.FormatFloat(at, 'f', 2, 64), "-update", "1", path).CombinedOutput(); err != nil {
					t.Fatalf("%v: %s", err, log)
				}
				return mediatest.FullFrame(t, ffmpeg, path).At(160, 90)
			}
			for at, want := range map[float64]color.Color{0.06: mediatest.Red, tt.turns - 0.08: mediatest.Red, tt.turns + 0.08: mediatest.Blue} {
				if c := shown(at); !mediatest.Near(c, want, 25) {
					t.Errorf("at %v: %v, want %v", at, c, want)
				}
			}
			if tt.path == late { // whose sound has no silence to find the end of
				return
			}
			if at := soundStarts(t, ffmpeg, out); max(at-tt.turns, tt.turns-at) > 0.08 {
				t.Errorf("the sound starts at %v, want %v", at, tt.turns)
			}
		})
	}
}

func TestTrimChapters(t *testing.T) {
	ffmpeg := mediatest.FFmpeg(t)
	chapters := filepath.Join(t.TempDir(), "chapters.txt")
	os.WriteFile(chapters, []byte(";FFMETADATA1\n[CHAPTER]\nTIMEBASE=1/1\nSTART=0\nEND=2\n[CHAPTER]\nTIMEBASE=1/1\nSTART=2\nEND=4\n"), 0o600)
	path := mediatest.Clip(t, ffmpeg, "a.mp4", "-f", "lavfi", "-i", "testsrc2=s=320x180:d=4", "-i", chapters, "-map_metadata", "1", "-pix_fmt", "yuv420p")
	v, err := Open(t.Context(), ffmpeg, path)
	if err != nil {
		t.Fatal(err)
	}
	out, err := v.Export(t.Context(), ffmpeg, "", image.NewRGBA(image.Rect(0, 0, 10, 10)), image.Point{}, Encoding{Speed: DefaultSpeed, Part: Trim{End: time.Second}}, func(float64) {})
	if err != nil {
		t.Fatal(err)
	}
	info, _ := exec.Command(ffmpeg, "-hide_banner", "-i", out).CombinedOutput()
	if !strings.Contains(string(info), "Chapter #0:0: start 0.000000, end 1.000000") || strings.Contains(string(info), "Chapter #0:1") {
		t.Errorf("chapters outlast the part: %s", info)
	}
}

// TestTrimNoPicture keeps a part where the sound goes on without the picture.
func TestTrimNoPicture(t *testing.T) {
	ffmpeg := mediatest.FFmpeg(t)
	path := mediatest.Clip(t, ffmpeg, "a.mp4", "-f", "lavfi", "-i", "testsrc2=s=320x180:d=1", "-f", "lavfi", "-i", "sine=d=4", "-pix_fmt", "yuv420p")
	v, err := Open(t.Context(), ffmpeg, path)
	if err != nil {
		t.Fatal(err)
	}
	for _, limit := range []int64{0, 10_000_000} {
		_, err = v.Export(t.Context(), ffmpeg, "", image.NewRGBA(image.Rect(0, 0, 10, 10)), image.Point{}, Encoding{Limit: limit, Speed: DefaultSpeed, Part: Trim{Start: 2 * time.Second}}, func(float64) {})
		if err == nil || !strings.Contains(err.Error(), "no picture") {
			t.Errorf("error %v", err)
		}
	}
	if n := mediatest.Files(t, filepath.Dir(path)); len(n) != 1 {
		t.Errorf("files left: %v", n)
	}
}

func TestTrimSetters(t *testing.T) {
	const s = time.Second
	whole, least := 10*s, s/10
	for _, tt := range []struct {
		name      string
		got, want Trim
	}{
		{"a start", Trim{}.StartingAt(3*s, whole, least), Trim{3 * s, 0}},
		{"an end", Trim{}.EndingAt(7*s, whole, least), Trim{0, 7 * s}},
		{"both", Trim{3 * s, 0}.EndingAt(7*s, whole, least), Trim{3 * s, 7 * s}},
		{"a start past the end", Trim{0, 4 * s}.StartingAt(6*s, whole, least), Trim{6 * s, 0}},
		{"an end before the start", Trim{6 * s, 0}.EndingAt(4*s, whole, least), Trim{0, 4 * s}},
		{"a start at the end", Trim{0, 4 * s}.StartingAt(4*s, whole, least), Trim{4 * s, 0}},
		{"a start at the very end", Trim{}.StartingAt(whole, whole, least), Trim{whole - least, 0}},
		{"an end at the very start", Trim{}.EndingAt(0, whole, least), Trim{0, least}},
		{"an end at the very end", Trim{3 * s, 5 * s}.EndingAt(whole, whole, least), Trim{3 * s, 0}},
		{"a start in a tiny video", Trim{}.StartingAt(least/2, least/2, least), Trim{}},
		{"an end in a tiny video", Trim{}.EndingAt(0, least/2, least), Trim{}},
	} {
		if tt.got != tt.want {
			t.Errorf("%s: %v, want %v", tt.name, tt.got, tt.want)
		}
	}
}

// soundStarts returns when the silence that a video starts with ends.
func soundStarts(t *testing.T, ffmpeg, path string) float64 {
	t.Helper()
	log, err := exec.Command(ffmpeg, "-hide_banner", "-i", path, "-af", "silencedetect=n=-40dB:d=0.2", "-vn", "-f", "null", "-").CombinedOutput()
	m := regexp.MustCompile(`silence_end: ([\d.]+)`).FindSubmatch(log)
	if err != nil || m == nil {
		t.Fatalf("%v: %s", err, log)
	}
	at, _ := strconv.ParseFloat(string(m[1]), 64)
	return at
}
