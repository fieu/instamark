package main

import (
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"instamark/internal/mediatest"
	"instamark/internal/video"
)

func TestTrim(t *testing.T) {
	size := "320x180"
	a, tt, dir := batch(t, map[string]string{"a.mp4": size, "b.mp4": size}, "a.mp4", "b.mp4")
	show := func(name string) {
		t.Helper()
		click(t, tt, name)
		for i := 0; filepath.Base(a.video.Peek().Path) != name; i++ {
			if i > 5000 {
				t.Fatalf("%s never shows", name)
			}
			time.Sleep(time.Millisecond)
			tt.Frame()
		}
		tt.Frame()
	}
	at := func(seconds float64) { a.at.Set(seconds); tt.Frame() }
	trims := func() (all []video.Trim) {
		for _, it := range a.items.Peek() {
			all = append(all, it.trim.Peek())
		}
		return all
	}
	check := func(want ...video.Trim) {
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
	check(video.Trim{Start: 500 * ms, End: 1500 * ms}, video.Trim{})
	if !tt.HasExactText("0:00.5 to 0:01.5") {
		t.Errorf("texts %q once trimmed", tt.Texts())
	}
	click(t, tt, "Reset")
	check(video.Trim{}, video.Trim{})
	at(0.4)
	tt.Key(0, ui.KeyI)
	at(1.4)
	tt.Key(0, ui.KeyO)
	check(video.Trim{Start: 400 * ms, End: 1400 * ms}, video.Trim{})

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
	check(video.Trim{Start: 400 * ms, End: 1400 * ms}, video.Trim{})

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
	check(video.Trim{Start: 400 * ms, End: 1400 * ms}, video.Trim{Start: time.Second})

	click(t, tt, "Add Watermark to 2 Videos")
	tt.Key(0, ui.KeyI) // not now
	settle(t, a, tt)
	check(video.Trim{Start: 400 * ms, End: 1400 * ms}, video.Trim{Start: time.Second})
	for _, name := range []string{"a-instamark.mp4", "b-instamark.mp4"} {
		v, err := video.Open(t.Context(), a.ffmpeg, filepath.Join(dir, name))
		if err != nil {
			t.Fatal(err)
		}
		if d := v.Duration - time.Second; d.Abs() > 80*ms {
			t.Errorf("%s lasts %v", name, v.Duration)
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
