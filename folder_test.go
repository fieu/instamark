package main

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestCopy(t *testing.T) {
	a, tt, dir := batch(t, map[string]string{"a.mp4": "320x180", "b.mp4": "320x180"}, "a.mp4")
	var copied string
	var refused error
	a.copyFile = func(path string) error { copied = path; return refused }
	click(t, tt, "Add Watermark")
	settle(t, a, tt)
	out := filepath.Join(dir, "a-instamark.mp4")
	click(t, tt, "Copy to Clipboard")
	tt.Frame()
	if copied != out || !tt.HasText("Copied") {
		t.Errorf("copied %q, texts %q", copied, tt.Texts())
	}
	tt.Advance(3 * time.Second)
	refused = errors.New("busy")
	click(t, tt, "Copy to Clipboard")
	tt.Frame()
	if !tt.HasText("Could not copy the video: busy") || tt.HasText("Copied") {
		t.Errorf("texts %q when the clipboard refuses", tt.Texts())
	}
	os.Remove(out)
	click(t, tt, "Copy to Clipboard")
	tt.Frame()
	if !tt.HasText("moved or deleted") {
		t.Errorf("texts %q without the file", tt.Texts())
	}
	if u := tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}

	// Two have no such button.
	a, tt, _ = batch(t, map[string]string{"a.mp4": "320x180", "b.mp4": "320x180"}, "a.mp4", "b.mp4")
	click(t, tt, "Add Watermark to 2 Videos")
	settle(t, a, tt)
	if !tt.HasText("2 videos saved") || tt.HasText("Copy to Clipboard") {
		t.Errorf("texts %q for two videos", tt.Texts())
	}
}
