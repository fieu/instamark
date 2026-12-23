package app

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"testing"

	"github.com/egoist/mygo/ui"
)

var onWindow = ui.Point{X: 400, Y: 300}

// plant makes files that are no videos, but for their names, and returns their
// folder.
func plant(t *testing.T, names ...string) string {
	t.Helper()
	dir := t.TempDir()
	for _, name := range names {
		path := filepath.Join(dir, filepath.FromSlash(name))
		if err := errors.Join(os.MkdirAll(filepath.Dir(path), 0o700), os.WriteFile(path, []byte("x"), 0o600)); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func listed(a *app) (paths []string) {
	for _, it := range a.items.Peek() {
		paths = append(paths, it.path)
	}
	return paths
}

func TestVideosIn(t *testing.T) {
	dir := plant(t, "b.mp4", "a.MOV", "c/d.webm", "logo.png", "notes.txt", "mp4", ".instamark-1.mp4", ".hidden/e.mp4",
		"a-instamark.mp4", "a-instamark-2.mp4", "my-instamark-clip.mp4")
	want := []string{"a.MOV", "b.mp4", "c/d.webm", "my-instamark-clip.mp4"}
	for i, name := range want {
		want[i] = filepath.Join(dir, filepath.FromSlash(name))
	}
	if runtime.GOOS != "windows" { // where links need a permission
		os.Symlink(dir, filepath.Join(dir, "loop"))
		os.Symlink(filepath.Join(dir, "b.mp4"), filepath.Join(dir, "link.mp4"))
	}
	if got, err := videosIn(t.Context(), dir); err != nil || !slices.Equal(got, want) {
		t.Errorf("videos %q, %v, want %q", got, err, want)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if got, err := videosIn(ctx, dir); !errors.Is(err, context.Canceled) || got != nil {
		t.Errorf("videos %q, %v once canceled", got, err)
	}
}

func TestDropFolders(t *testing.T) {
	a, tt, dir := batch(t, map[string]string{"a.mp4": "320x180", "b.mp4": "320x180"}, "a.mp4", "b.mp4")
	a.clear()
	os.WriteFile(filepath.Join(dir, "inside.svg"), []byte(testSVG), 0o600)
	a.kind.Set(textMark)
	a.logo.Set(nil)
	tt.Frame()

	// A folder alone, whose image is no watermark.
	tt.DropFiles(onWindow, dir)
	settle(t, a, tt)
	both := []string{filepath.Join(dir, "a.mp4"), filepath.Join(dir, "b.mp4")}
	if got := listed(a); !slices.Equal(got, both) || a.logo.Peek() != nil || a.phase.Peek() != editing {
		t.Fatalf("listed %q, image %v, phase %v", got, a.logo.Peek(), a.phase.Peek())
	}

	// Folders with files, one of them listed already, and an image.
	other, svg := plant(t, "c.mp4"), filepath.Join(plant(t), "Logo.svg")
	os.WriteFile(svg, []byte(testSVG), 0o600)
	loose := filepath.Join(plant(t, "d.mp4"), "d.mp4")
	tt.DropFiles(onWindow, dir, both[0], other, loose, svg)
	settle(t, a, tt)
	want := append(slices.Clone(both), filepath.Join(other, "c.mp4"), loose)
	if got := listed(a); !slices.Equal(got, want) {
		t.Errorf("listed %q, want %q", got, want)
	}
	if a.kind.Peek() != imageMark || a.logo.Peek() == nil || a.logo.Peek().name != "Logo.svg" {
		t.Error("an image dropped beside a folder is not the watermark")
	}

	// One without videos changes nothing.
	tt.DropFiles(onWindow, plant(t, "e.txt"))
	settle(t, a, tt)
	if got := listed(a); !slices.Equal(got, want) || !tt.HasText("There are no videos to add in") {
		t.Errorf("listed %q, texts %q", got, tt.Texts())
	}
	if u := tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

func TestDropBadFolder(t *testing.T) {
	a := testApp("ffmpeg")
	t.Cleanup(a.stop)
	tt := ui.NewTester(a.view, 940, 620)
	tt.DropFiles(onWindow, plant(t))
	settle(t, a, tt)
	if a.phase.Peek() != empty || len(listed(a)) > 0 || !tt.HasText("There are no videos to add in") {
		t.Errorf("listed %q, texts %q for an empty folder", listed(a), tt.Texts())
	}

	if runtime.GOOS == "windows" || os.Getuid() == 0 {
		t.Skip("every folder can be read")
	}
	locked := plant(t, "a.mp4")
	os.Chmod(locked, 0)
	t.Cleanup(func() { os.Chmod(locked, 0o700) })
	tt.DropFiles(onWindow, locked)
	settle(t, a, tt)
	if a.phase.Peek() != empty || len(listed(a)) > 0 || !tt.HasText("Could not read the folder") {
		t.Errorf("listed %q, texts %q for a locked folder", listed(a), tt.Texts())
	}
}

// While folders are read, nothing is exported or added, and it can be stopped.
func TestCancelScan(t *testing.T) {
	a, tt, dir := batch(t, map[string]string{"a.mp4": "320x180"}, "a.mp4")
	other := plant(t, "b.mp4")
	a.addFrom([]string{other}, func() { t.Error("went on after it was canceled") })
	tt.Frame()
	a.export()
	a.drop([]string{filepath.Join(other, "b.mp4")})
	if a.phase.Peek() != editing || len(listed(a)) != 1 {
		t.Errorf("phase %v, listed %q while reading", a.phase.Peek(), listed(a))
	}
	a.endScan()
	a.jobs.Wait()
	tt.Frame()
	if want := []string{filepath.Join(dir, "a.mp4")}; !slices.Equal(listed(a), want) || disabled(t, tt, "Add Watermark") {
		t.Errorf("listed %q, texts %q after canceling", listed(a), tt.Texts())
	}

	a = testApp("ffmpeg")
	tt = ui.NewTester(a.view, 940, 620)
	a.addFrom([]string{other}, func() { t.Error("went on after it was canceled") })
	a.stopWork() // the opening view's Cancel
	a.stop()
	tt.Frame()
	if !tt.HasText("Drop videos here") || a.scanning.Peek() {
		t.Errorf("texts %q after canceling", tt.Texts())
	}
}
