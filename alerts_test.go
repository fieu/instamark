package main

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

func TestSounds(t *testing.T) {
	all, err := loadSounds()
	if err != nil {
		t.Fatal(err)
	}
	for name, s := range all {
		if d := s.Duration().Seconds(); d < 0.2 || d > 1 {
			t.Errorf("%s lasts %v s", name, d)
		}
	}
}

func TestAlerts(t *testing.T) {
	// A single video that does well.
	a, tt, dir := batch(t, map[string]string{"a.mp4": "320x180"}, "a.mp4")
	click(t, tt, "Add Watermark")
	settle(t, a, tt)
	if want := []string{"success", "Video saved: a-instamark.mp4"}; !slices.Equal(heard, want) {
		t.Errorf("heard %q, want %q", heard, want)
	}

	// Files that do not open.
	heard = nil
	bad := filepath.Join(dir, "bad.svg")
	os.WriteFile(bad, []byte("not an SVG"), 0o600)
	tt.DropFiles(ui.Point{X: 400, Y: 300}, bad)
	if want := []string{"error"}; !slices.Equal(heard, want) {
		t.Errorf("heard %q after a bad SVG, want %q", heard, want)
	}

	// A video gone since it was opened.
	a, tt, dir = batch(t, map[string]string{"a.mp4": "320x180"}, "a.mp4")
	os.Remove(filepath.Join(dir, "a.mp4"))
	click(t, tt, "Add Watermark")
	settle(t, a, tt)
	if len(heard) != 2 || heard[0] != "error" || !tt.HasText("Add Watermark") {
		t.Errorf("heard %q after a failed export", heard)
	}
	if n := len(bars); n == 0 || bars[n-1] != (mygo.ProgressBar{}) {
		t.Errorf("progress %v after a failed export", bars)
	}
}
