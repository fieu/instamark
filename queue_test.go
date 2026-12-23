package main

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"instamark/internal/mediatest"
	"instamark/internal/video"
)

// heard is what the app of batch played and notified.
var heard []string

// bars is the progress it showed on its icon.
var bars []mygo.ProgressBar

// batch opens an app with videos of the names and sizes given, and a text.
func batch(t *testing.T, sizes map[string]string, names ...string) (*app, *ui.Tester, string) {
	ffmpeg := mediatest.FFmpeg(t)
	dir := t.TempDir()
	var paths []string
	for _, name := range names {
		path := filepath.Join(dir, name)
		if size := sizes[name]; size == "" {
			os.WriteFile(path, []byte("not a video"), 0o600)
		} else if err := os.Rename(mediatest.Clip(t, ffmpeg, name, "-f", "lavfi", "-i", "testsrc2=d=2:s="+size, "-pix_fmt", "yuv420p"), path); err != nil {
			t.Fatal(err)
		}
		paths = append(paths, path)
	}
	a := newApp()
	a.findFFmpeg = func(context.Context, func(float64)) (string, error) { return ffmpeg, nil }
	t.Cleanup(a.stop)
	heard, bars = nil, nil
	a.showWork = func(p mygo.ProgressBar) { bars = append(bars, p) }
	a.play = func(s sound) { heard = append(heard, string(s)) }
	a.notify = func(title, body string) { heard = append(heard, title+": "+body) }
	a.text.Set("© Ada")
	a.styleOpen.Set(true)
	a.exportOpen.Set(true)
	tt := ui.NewTester(a.view, 940, 620)
	tt.DropFiles(ui.Point{X: 400, Y: 300}, paths...)
	settle(t, a, tt)
	return a, tt, dir
}

// checkBars checks that the icon's progress only grew, and is gone now.
func checkBars(t *testing.T) {
	t.Helper()
	n := len(bars) - 1
	if n < 1 || bars[n] != (mygo.ProgressBar{}) {
		t.Fatalf("progress %v does not end", bars)
	}
	last := 0.0
	for _, b := range bars[:n] {
		if b == (mygo.ProgressBar{}) && last == 0 {
			continue // before the export
		}
		if b.State != mygo.ProgressNormal || b.Value < last || b.Value > 1 {
			t.Fatalf("progress %v", bars)
		}
		last = b.Value
	}
	if last == 0 {
		t.Errorf("progress %v never moves", bars)
	}
}

func states(a *app) (all []itemState) {
	for _, it := range a.items.Peek() {
		all = append(all, it.state.Peek())
	}
	return all
}

func TestBatch(t *testing.T) {
	a, tt, dir := batch(t, map[string]string{"a.mp4": "640x360", "c.mp4": "360x640"}, "a.mp4", "b.mp4", "c.mp4")
	// The bad one is marked right away.
	if got, want := states(a), []itemState{waiting, unreadable, waiting}; !slices.Equal(got, want) {
		t.Fatalf("states %v, want %v", got, want)
	}
	if !tt.HasText("“b.mp4” is not a video") || !tt.HasText("0:02 · 640 × 360") || !tt.HasText("0:02 · 360 × 640") {
		t.Errorf("texts %q before the export", tt.Texts())
	}
	if !slices.Equal(heard, []string{"error"}) {
		t.Errorf("heard %q", heard)
	}
	heard = nil
	click(t, tt, "Add Watermark to 2 Videos")
	last := map[*item]float64{}
	for a.phase.Peek() == exporting {
		for _, it := range a.items.Peek() {
			if p := it.progress.Peek(); p < last[it] && p >= 0 {
				t.Errorf("%s went from %v to %v", it.name(), last[it], p)
			} else {
				last[it] = max(0, p)
			}
		}
		time.Sleep(time.Millisecond)
		tt.Frame()
	}
	tt.Frame()
	if got, want := states(a), []itemState{done, unreadable, done}; !slices.Equal(got, want) {
		t.Fatalf("states %v, want %v", got, want)
	}
	if want := []string{"success", "2 videos saved: Next to the originals"}; !slices.Equal(heard, want) {
		t.Errorf("heard %q, want %q", heard, want)
	}
	if !tt.HasText("2 videos saved") || tt.HasText("Try Failed Again") {
		t.Errorf("texts %q", tt.Texts())
	}
	want := []string{"a-instamark.mp4", "a.mp4", "b.mp4", "c-instamark.mp4", "c.mp4"}
	if got := mediatest.Files(t, dir); !slices.Equal(got, want) {
		t.Errorf("files %v, want %v", got, want)
	}
	checkBars(t)
	// Each has the watermark for its own size.
	for _, name := range []string{"a-instamark.mp4", "c-instamark.mp4"} {
		v, err := video.Open(t.Context(), a.ffmpeg, filepath.Join(dir, name))
		if err != nil {
			t.Fatal(err)
		}
		original, _ := video.Open(t.Context(), a.ffmpeg, filepath.Join(dir, name[:1]+".mp4"))
		in, out := 0, 0
		mark := a.rectIn(v.Size)
		for y := range v.Size.Y {
			for x := range v.Size.X {
				if !mediatest.Near(v.Frame.At(x, y), original.Frame.At(x, y), 40) {
					if x >= mark.Min.X-2 && x < mark.Max.X+2 && y >= mark.Min.Y-2 && y < mark.Max.Y+2 {
						in++
					} else {
						out++
					}
				}
			}
		}
		if in < 100 || out > in/10 {
			t.Errorf("%s: %d pixels changed in the watermark's place, %d elsewhere", name, in, out)
		}
	}

	// All of them show in Finder, or one.
	var shown []string
	a.reveal = func(paths []string) error { shown = paths; return nil }
	click(t, tt, revealLabel())
	if want := []string{filepath.Join(dir, "a-instamark.mp4"), filepath.Join(dir, "c-instamark.mp4")}; !slices.Equal(shown, want) {
		t.Errorf("shows %q, want %q", shown, want)
	}
	click(t, tt, "Show c.mp4")
	if want := []string{filepath.Join(dir, "c-instamark.mp4")}; !slices.Equal(shown, want) {
		t.Errorf("shows %q, want %q", shown, want)
	}

	// Another drop after a finished batch starts another.
	tt.DropFiles(ui.Point{X: 400, Y: 300}, filepath.Join(dir, "c.mp4"))
	settle(t, a, tt)
	if n := len(a.items.Peek()); n != 1 {
		t.Errorf("%d videos after another drop", n)
	}
	if u := tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

func TestBatchList(t *testing.T) {
	size := "320x180"
	a, tt, dir := batch(t, map[string]string{"a.mp4": size, "b.mp4": size, "c.mp4": size}, "a.mp4", "b.mp4", "c.mp4")
	shown := func() string { return filepath.Base(a.video.Peek().Path) }
	wait := func(name string) {
		t.Helper()
		for range 3000 {
			if a.video.Peek() != nil && shown() == name {
				return
			}
			time.Sleep(time.Millisecond)
			tt.Frame()
		}
		t.Fatalf("shows %s, want %s", shown(), name)
	}
	tt.DropFiles(ui.Point{X: 400, Y: 300}, filepath.Join(dir, "b.mp4")) // again
	wait("b.mp4")
	if n := len(a.items.Peek()); n != 3 {
		t.Errorf("%d videos after dropping one again", n)
	}
	click(t, tt, "Remove b.mp4")
	wait("c.mp4")
	click(t, tt, "a.mp4")
	wait("a.mp4")
	click(t, tt, "Remove c.mp4")
	if !tt.HasExactText("Add Watermark") || tt.HasText("1 video") {
		t.Errorf("texts %q with one video left", tt.Texts())
	}
	click(t, tt, "Remove the video")
	if !tt.HasText("Drop videos here") || len(a.items.Peek()) != 0 {
		t.Errorf("texts %q after clearing", tt.Texts())
	}
}

func TestBatchCanceled(t *testing.T) {
	a, tt, dir := batch(t, map[string]string{"a.mp4": "320x180", "b.mp4": "1920x1080", "c.mp4": "320x180"}, "a.mp4", "b.mp4", "c.mp4")
	click(t, tt, "Add Watermark to 3 Videos")
	for i := 0; a.items.Peek()[1].state.Peek() != working; i++ {
		if i > 10000 {
			t.Fatal("the second export never starts")
		}
		time.Sleep(time.Millisecond)
		tt.Frame()
	}
	click(t, tt, "Cancel")
	a.stop()
	tt.Frame()
	if got, want := states(a), []itemState{done, waiting, waiting}; !slices.Equal(got, want) {
		t.Fatalf("states %v, want %v", got, want)
	}
	checkBars(t)
	if len(heard) != 0 {
		t.Errorf("heard %q after canceling", heard)
	}
	if n := mediatest.Files(t, dir); len(n) != 4 {
		t.Errorf("files after canceling: %v", n)
	}
	// Going on does not export the first again, as it is done.
	click(t, tt, "Add Watermark to 2 Videos")
	settle(t, a, tt)
	want := []string{"a-instamark.mp4", "a.mp4", "b-instamark.mp4", "b.mp4", "c-instamark.mp4", "c.mp4"}
	if got := mediatest.Files(t, dir); !slices.Equal(got, want) {
		t.Errorf("files %v, want %v", got, want)
	}
	if want := []string{"success", "3 videos saved: Next to the originals"}; !slices.Equal(heard, want) {
		t.Errorf("heard %q, want %q", heard, want)
	}
	// With another look, they all are to be exported again.
	click(t, tt, "Change watermark")
	click(t, tt, "Top left")
	if !tt.HasText("Add Watermark to 3 Videos") {
		t.Errorf("texts %q after a change", tt.Texts())
	}
}

// TestBatchRetry takes a video away as the export starts, and gives it back.
func TestBatchRetry(t *testing.T) {
	size := "320x180"
	a, tt, dir := batch(t, map[string]string{"a.mp4": size, "b.mp4": size, "c.mp4": size}, "a.mp4", "b.mp4", "c.mp4")
	b, away := filepath.Join(dir, "b.mp4"), filepath.Join(t.TempDir(), "b.mp4")
	os.Rename(b, away)
	click(t, tt, "Add Watermark to 3 Videos")
	settle(t, a, tt)
	if want := []string{"warning", "2 of 3 videos saved: “b.mp4” cannot be found."}; !slices.Equal(heard, want) {
		t.Errorf("heard %q, want %q", heard, want)
	}
	if !tt.HasExactText("2 of 3 videos saved") {
		t.Errorf("texts %q", tt.Texts())
	}
	os.Rename(away, b)
	click(t, tt, "Try Failed Again")
	settle(t, a, tt)
	want := []string{"a-instamark.mp4", "a.mp4", "b-instamark.mp4", "b.mp4", "c-instamark.mp4", "c.mp4"}
	if got := mediatest.Files(t, dir); !slices.Equal(got, want) || !tt.HasExactText("3 videos saved") {
		t.Errorf("files %v, want %v; texts %q", got, want, tt.Texts())
	}
	if u := tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// TestBatchFolder saves two videos of one name into a folder.
func TestBatchFolder(t *testing.T) {
	a, tt, dir := batch(t, map[string]string{"a.mp4": "320x180", "b.mp4": "1920x1080"}, "a.mp4", "b.mp4")
	other := filepath.Join(t.TempDir(), "a.mp4")
	data, _ := os.ReadFile(filepath.Join(dir, "a.mp4"))
	os.WriteFile(other, data, 0o600)
	tt.DropFiles(ui.Point{X: 400, Y: 300}, other)
	settle(t, a, tt)

	out := t.TempDir()
	a.setFolder(filepath.Join(out, "gone"))
	tt.Frame()
	click(t, tt, "Add Watermark to 3 Videos")
	if a.phase.Peek() != editing || !tt.HasText("The folder “gone” cannot be found") {
		t.Errorf("texts %q without the folder", tt.Texts())
	}
	a.setFolder(out)
	tt.Frame()
	click(t, tt, "Add Watermark to 3 Videos")
	for a.items.Peek()[1].state.Peek() != working {
		time.Sleep(time.Millisecond)
		tt.Frame()
	}
	click(t, tt, "Cancel")
	a.stop()
	tt.Frame()
	if got, want := mediatest.Files(t, out), []string{"a-instamark.mp4"}; !slices.Equal(got, want) {
		t.Errorf("files %v after canceling, want %v", got, want)
	}
	click(t, tt, "Add Watermark to 2 Videos")
	settle(t, a, tt)
	if got, want := mediatest.Files(t, out), []string{"a-instamark-2.mp4", "a-instamark.mp4", "b-instamark.mp4"}; !slices.Equal(got, want) {
		t.Errorf("files %v, want %v", got, want)
	}
	if n := mediatest.Files(t, dir); len(n) != 2 {
		t.Errorf("files %v beside the originals", n)
	}
	if !tt.HasText("In the folder “" + filepath.Base(out) + "”") {
		t.Errorf("texts %q", tt.Texts())
	}

	// The menu goes back and forth.
	click(t, tt, "Change watermark")
	tt.Frame()
	choose := func(option string) {
		t.Helper()
		tt.Scroll(ui.Point{X: 800, Y: 300}, 0, 1000)
		menu, ok := tt.AccessByRole(ui.RolePopUpButton, "Save to")
		if !ok {
			t.Fatal("no menu")
		}
		tt.ClickAt(menu.Bounds.Center())
		click(t, tt, option)
	}
	choose("Next to the original")
	if a.folder.Peek() != "" || a.lastFolder.Peek() != out {
		t.Errorf("saves to %q, last %q", a.folder.Peek(), a.lastFolder.Peek())
	}
	choose(filepath.Base(out))
	if a.folder.Peek() != out {
		t.Errorf("saves to %q", a.folder.Peek())
	}
}

func TestRun(t *testing.T) {
	var queue []*item
	for _, seconds := range []time.Duration{10, 0, 30} {
		it := newItem("a.mp4")
		it.details.Set(&details{duration: seconds * time.Second})
		queue = append(queue, it)
	}
	if r := newRun(queue); !slices.Equal(r.lengths, []float64{10, 20, 30}) || r.total != 60 {
		t.Errorf("counts %v of %v", r.lengths, r.total)
	}
	queue[2].trim.Set(video.Trim{Start: 5 * time.Second, End: 11 * time.Second})
	if r := newRun(queue); !slices.Equal(r.lengths, []float64{10, 8, 6}) || r.total != 24 {
		t.Errorf("counts %v of %v with one trimmed", r.lengths, r.total)
	}
	if r := newRun([]*item{newItem("a.mp4"), newItem("b.mp4")}); r.total != 2 {
		t.Errorf("unknown lengths count %v", r.lengths)
	}
	for _, tt := range []struct {
		elapsed time.Duration
		p       float64
		want    string
	}{
		{2 * time.Second, 0.5, ""},
		{time.Minute, 0.01, ""},
		{10 * time.Second, 0.5, "less than a minute left"},
		{55 * time.Second, 0.5, "about 1 min left"},
		{time.Minute, 0.25, "about 3 min left"},
		{time.Hour, 0.25, "about 3 hours left"},
	} {
		if got := remaining(tt.elapsed, tt.p); got != tt.want {
			t.Errorf("%v at %v: %q, want %q", tt.elapsed, tt.p, got, tt.want)
		}
	}
}
