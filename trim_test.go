package main

import (
	"bytes"
	"image"
	"image/color"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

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
	both := trim{1300 * ms, 3100 * ms}
	for _, tt := range []struct {
		name   string
		enc    encoding
		length time.Duration
		turns  float64 // when it does, in seconds
	}{
		{"balanced", encoding{speed: defaultSpeed, part: both}, 1800 * ms, 0.7},
		{"best", encoding{speed: "slow", part: both}, 1800 * ms, 0.7},
		{"chip", encoding{speed: onChip, part: both}, 1800 * ms, 0.7},
		{"start alone", encoding{speed: defaultSpeed, part: trim{start: 1300 * ms}}, 2700 * ms, 0.7},
		{"end alone", encoding{speed: defaultSpeed, part: trim{end: 3100 * ms}}, 3100 * ms, 2},
		{"limited", encoding{limit: 60_000, speed: defaultSpeed, part: both}, 1800 * ms, 0.7},
		{"limited, on the chip", encoding{limit: 60_000, speed: onChip, part: both}, 1800 * ms, 0.7},
		{"fits as it is", encoding{limit: 10_000_000, speed: defaultSpeed, part: both}, 1800 * ms, 0.7},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			v, err := openVideo(t.Context(), ffmpeg, path)
			if err != nil {
				t.Fatal(err)
			}
			last := 0.0
			out, err := v.export(t.Context(), ffmpeg, t.TempDir(), image.NewRGBA(image.Rect(0, 0, 10, 10)), image.Point{}, tt.enc, func(p float64) { last = p })
			if err != nil {
				t.Fatal(err)
			}
			if last < 0.9 && tt.name != "fits as it is" { // which stops at the first try
				t.Errorf("progress ended at %v", last)
			}
			got, err := openVideo(t.Context(), ffmpeg, out)
			if err != nil {
				t.Fatal(err)
			}
			if d := got.duration - tt.length; d.Abs() > 80*ms {
				t.Errorf("lasts %v, want %v", got.duration, tt.length)
			}
			if info, _ := os.Stat(out); tt.enc.limit > 0 && info.Size() > tt.enc.limit {
				t.Errorf("%d bytes, for a limit of %d", info.Size(), tt.enc.limit)
			}
			for at, want := range map[float64]color.Color{0: mediatest.Red, tt.turns - 0.08: mediatest.Red, tt.turns + 0.08: mediatest.Blue, tt.length.Seconds() - 0.1: mediatest.Blue} {
				if frame, err := got.frameAt(t.Context(), ffmpeg, at); err != nil || !mediatest.Near(frame.At(320, 180), want, 25) {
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
		part       trim
		length     time.Duration
		turns      float64
	}{
		{"broadcast", broadcast, trim{2500 * ms, 4500 * ms}, 2 * time.Second, 0.5},
		{"held at the start", held, trim{2 * time.Second, 5 * time.Second}, 3 * time.Second, 1},
		{"held at the end", held, trim{end: 5 * time.Second}, 5 * time.Second, 3},
		{"held at both, for a limit", held, trim{2 * time.Second, 5 * time.Second}, 3 * time.Second, 1},
		{"late sound", late, trim{2 * time.Second, 5 * time.Second}, 3 * time.Second, 1},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			v, err := openVideo(t.Context(), ffmpeg, tt.path)
			if err != nil {
				t.Fatal(err)
			}
			enc := encoding{speed: defaultSpeed, part: tt.part}
			if strings.HasSuffix(tt.name, "limit") {
				enc.limit = 100_000
			}
			out, err := v.export(t.Context(), ffmpeg, t.TempDir(), image.NewRGBA(image.Rect(0, 0, 10, 10)), image.Point{}, enc, func(float64) {})
			if err != nil {
				t.Fatal(err)
			}
			got, err := openVideo(t.Context(), ffmpeg, out)
			if err != nil {
				t.Fatal(err)
			}
			if d := got.duration - tt.length; d.Abs() > 80*ms {
				t.Errorf("lasts %v, want %v", got.duration, tt.length)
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
	v, err := openVideo(t.Context(), ffmpeg, path)
	if err != nil {
		t.Fatal(err)
	}
	out, err := v.export(t.Context(), ffmpeg, "", image.NewRGBA(image.Rect(0, 0, 10, 10)), image.Point{}, encoding{speed: defaultSpeed, part: trim{end: time.Second}}, func(float64) {})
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
	v, err := openVideo(t.Context(), ffmpeg, path)
	if err != nil {
		t.Fatal(err)
	}
	for _, limit := range []int64{0, 10_000_000} {
		_, err = v.export(t.Context(), ffmpeg, "", image.NewRGBA(image.Rect(0, 0, 10, 10)), image.Point{}, encoding{limit: limit, speed: defaultSpeed, part: trim{start: 2 * time.Second}}, func(float64) {})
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
		got, want trim
	}{
		{"a start", trim{}.startingAt(3*s, whole, least), trim{3 * s, 0}},
		{"an end", trim{}.endingAt(7*s, whole, least), trim{0, 7 * s}},
		{"both", trim{3 * s, 0}.endingAt(7*s, whole, least), trim{3 * s, 7 * s}},
		{"a start past the end", trim{0, 4 * s}.startingAt(6*s, whole, least), trim{6 * s, 0}},
		{"an end before the start", trim{6 * s, 0}.endingAt(4*s, whole, least), trim{0, 4 * s}},
		{"a start at the end", trim{0, 4 * s}.startingAt(4*s, whole, least), trim{4 * s, 0}},
		{"a start at the very end", trim{}.startingAt(whole, whole, least), trim{whole - least, 0}},
		{"an end at the very start", trim{}.endingAt(0, whole, least), trim{0, least}},
		{"an end at the very end", trim{3 * s, 5 * s}.endingAt(whole, whole, least), trim{3 * s, 0}},
		{"a start in a tiny video", trim{}.startingAt(least/2, least/2, least), trim{}},
		{"an end in a tiny video", trim{}.endingAt(0, least/2, least), trim{}},
	} {
		if tt.got != tt.want {
			t.Errorf("%s: %v, want %v", tt.name, tt.got, tt.want)
		}
	}
}

func TestTrim(t *testing.T) {
	size := "320x180"
	a, tt, dir := batch(t, map[string]string{"a.mp4": size, "b.mp4": size}, "a.mp4", "b.mp4")
	show := func(name string) {
		t.Helper()
		click(t, tt, name)
		for i := 0; filepath.Base(a.video.Peek().path) != name; i++ {
			if i > 5000 {
				t.Fatalf("%s never shows", name)
			}
			time.Sleep(time.Millisecond)
			tt.Frame()
		}
		tt.Frame()
	}
	at := func(seconds float64) { a.at.Set(seconds); tt.Frame() }
	trims := func() (all []trim) {
		for _, it := range a.items.Peek() {
			all = append(all, it.trim.Peek())
		}
		return all
	}
	check := func(want ...trim) {
		t.Helper()
		if got := trims(); !slices.Equal(got, want) {
			t.Errorf("trims %v, want %v", got, want)
		}
	}
	const ms = time.Millisecond

	// With the pointer, and with the keys.
	if !disabled(t, tt, "Reset") || !tt.HasExactText("Whole video") {
		t.Errorf("texts %q before a trim", tt.Texts())
	}
	at(0.5)
	click(t, tt, "Set Start")
	at(1.5)
	click(t, tt, "Set End")
	check(trim{500 * ms, 1500 * ms}, trim{})
	if !tt.HasExactText("0:00.5 to 0:01.5") {
		t.Errorf("texts %q once trimmed", tt.Texts())
	}
	click(t, tt, "Reset")
	check(trim{}, trim{})
	at(0.4)
	tt.Key(0, ui.KeyI)
	at(1.4)
	tt.Key(0, ui.KeyO)
	check(trim{400 * ms, 1400 * ms}, trim{})

	// The arrows move along the timeline finely enough to choose a time.
	if err := tt.Focus("Time"); err != nil {
		t.Fatal(err)
	}
	for _, press := range []struct {
		mods ui.Modifiers
		key  ui.Key
		want float64
	}{{0, ui.KeyRight, 1.1}, {0, ui.KeyDown, 1}, {ui.Shift, ui.KeyLeft, 0}, {ui.Shift, ui.KeyUp, 1}} {
		if press.want == 1.1 {
			at(1)
		}
		tt.Key(press.mods, press.key)
		if got := a.at.Peek(); max(got-press.want, press.want-got) > 0.001 {
			t.Errorf("%v goes to %v, want %v", press.key, got, press.want)
		}
	}
	if step := seekStep(time.Hour); step != 1 {
		t.Errorf("steps of %v in an hour", step)
	}

	// A text takes the letters itself.
	if err := tt.Focus("Watermark text"); err != nil {
		t.Fatal(err)
	}
	at(1)
	tt.Type("io")
	tt.Key(0, ui.KeyI)
	check(trim{400 * ms, 1400 * ms}, trim{})

	// Each has its own.
	show("b.mp4")
	if !tt.HasExactText("Whole video") {
		t.Errorf("texts %q for the other video", tt.Texts())
	}
	at(1)
	click(t, tt, "Set Start")
	show("a.mp4")
	if !tt.HasExactText("0:00.4 to 0:01.4") {
		t.Errorf("texts %q back at the first", tt.Texts())
	}
	check(trim{400 * ms, 1400 * ms}, trim{start: time.Second})

	click(t, tt, "Add Watermark to 2 Videos")
	tt.Key(0, ui.KeyI) // not now
	settle(t, a, tt)
	check(trim{400 * ms, 1400 * ms}, trim{start: time.Second})
	for _, name := range []string{"a-instamark.mp4", "b-instamark.mp4"} {
		v, err := openVideo(t.Context(), a.ffmpeg, filepath.Join(dir, name))
		if err != nil {
			t.Fatal(err)
		}
		if d := v.duration - time.Second; d.Abs() > 80*ms {
			t.Errorf("%s lasts %v", name, v.duration)
		}
	}

	// Another trim is another export of that video alone.
	click(t, tt, "Reset")
	if got, want := states(a), []itemState{waiting, done}; !slices.Equal(got, want) || a.phase.Peek() != editing {
		t.Fatalf("states %v, want %v, in phase %v", got, want, a.phase.Peek())
	}
	tt.Frame()
	click(t, tt, "Add Watermark")
	settle(t, a, tt)
	want := []string{"a-instamark-2.mp4", "a-instamark.mp4", "a.mp4", "b-instamark.mp4", "b.mp4"}
	if got := mediatest.Files(t, dir); !slices.Equal(got, want) {
		t.Errorf("files %v, want %v", got, want)
	}
	if u := tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
	if e := tt.StaticEffects(); len(e) > 0 {
		t.Errorf("effects that follow nothing at %v", e)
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
