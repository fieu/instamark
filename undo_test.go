package main

import (
	"path/filepath"
	"slices"
	"testing"

	"github.com/egoist/mygo/ui"
)

func names(a *app) (all []string) {
	for _, it := range a.items.Peek() {
		all = append(all, it.name())
	}
	return all
}

func TestUndoVideos(t *testing.T) {
	size := "320x180"
	a, tt, dir := batch(t, map[string]string{"a.mp4": size, "b.mp4": size, "c.mp4": size}, "a.mp4", "b.mp4", "c.mp4")
	all := []string{"a.mp4", "b.mp4", "c.mp4"}
	undo := func() {
		t.Helper()
		tt.Key(ui.Cmd, ui.KeyZ)
		settle(t, a, tt)
	}
	click(t, tt, "Remove b.mp4")
	settle(t, a, tt)
	if !tt.HasText("“b.mp4” removed") || len(names(a)) != 2 {
		t.Errorf("%v, texts %q", names(a), tt.Texts())
	}
	undo()
	if !slices.Equal(names(a), all) {
		t.Errorf("%v after undoing", names(a))
	}
	undo() // nothing
	click(t, tt, "Clear")
	tt.Frame()
	if !tt.HasText("Drop videos here") || !tt.HasText("3 videos removed") {
		t.Errorf("texts %q after clearing", tt.Texts())
	}
	undo()
	if !slices.Equal(names(a), all) || a.video.Peek() == nil || a.phase.Peek() != editing {
		t.Errorf("%v, phase %v after undoing", names(a), a.phase.Peek())
	}

	// Those added since stay.
	click(t, tt, "Clear")
	tt.DropFiles(ui.Point{X: 400, Y: 300}, filepath.Join(dir, "c.mp4"))
	settle(t, a, tt)
	click(t, tt, "Undo")
	settle(t, a, tt)
	if !slices.Equal(names(a), all) {
		t.Errorf("%v after undoing with another added", names(a))
	}

	// Finished ones come back finished, unless the watermark is another by now.
	click(t, tt, "Add Watermark to 3 Videos")
	settle(t, a, tt)
	click(t, tt, "Clear")
	undo()
	if a.phase.Peek() != saved || !tt.HasText("3 videos saved") {
		t.Errorf("phase %v, texts %q", a.phase.Peek(), tt.Texts())
	}
	click(t, tt, "Remove a.mp4")
	a.size.Set(60)
	tt.Frame()
	undo()
	if got := states(a); !slices.Equal(got, []itemState{waiting, waiting, waiting}) {
		t.Errorf("states %v", got)
	}
	// Starting over is no loss to undo.
	click(t, tt, "Remove a.mp4")
	a.reset()
	undo()
	if len(names(a)) != 0 {
		t.Errorf("%v come back", names(a))
	}
}

func TestKeys(t *testing.T) {
	a, tt, _ := batch(t, map[string]string{"a.mp4": "640x360"}, "a.mp4")
	click(t, tt, "Center")
	box, _ := tt.Find("Preview")
	tt.ClickAt(ui.Point{X: box.X + 4, Y: box.Y + box.H/2})
	was := a.markRect().Min
	tt.Key(0, ui.KeyRight)
	tt.Key(0, ui.KeyDown)
	small := a.markRect().Min.Sub(was)
	if small.X < 1 || small.Y < 1 || small.X > 4 || small.Y > 4 {
		t.Errorf("nudged by %v", small)
	}
	tt.Key(ui.Shift, ui.KeyLeft)
	if d := a.markRect().Min.Sub(was); d.X > -10 {
		t.Errorf("nudged back to %v", d)
	}
	for range 60 {
		tt.Key(ui.Shift, ui.KeyLeft)
	}
	if x := a.markRect().Min.X; x != 0 {
		t.Errorf("nudged out to %v", x)
	}

	// Numbers to type.
	for typed, want := range map[string]float64{"40": 40, "12,5 %": 12.5, "900": 100, "1": minSize, "x": 33} {
		a.size.Set(33)
		tt.Frame()
		click(t, tt, "Type the size")
		tt.Frame()
		for range 4 {
			tt.Key(0, ui.KeyEnd)
			tt.Key(0, ui.KeyBackspace)
		}
		tt.Type(typed)
		tt.Key(0, ui.KeyEnter)
		tt.Frame()
		if a.size.Peek() != want {
			t.Errorf("typed %q for %v, want %v", typed, a.size.Peek(), want)
		}
	}

	tt.Key(ui.Cmd, ui.KeyEnter)
	if a.phase.Peek() != exporting {
		t.Fatalf("phase %v after the shortcut", a.phase.Peek())
	}
	tt.Key(ui.Cmd, ui.KeyZ)
	settle(t, a, tt)
	if a.phase.Peek() != saved || !tt.HasText("Video saved") || tt.HasText("Placement") {
		t.Errorf("texts %q once saved", tt.Texts())
	}
	click(t, tt, "Change watermark")
	tt.Frame()
	if !tt.HasText("Placement") || a.left() != 1 {
		t.Errorf("texts %q", tt.Texts())
	}
	if u := tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

func TestFolded(t *testing.T) {
	a, tt, _ := batch(t, map[string]string{"a.mp4": "320x180"}, "a.mp4")
	a.styleOpen.Set(false)
	a.exportOpen.Set(false)
	tt.Frame()
	tt.Frame()
	if !tt.HasText("System font · shadow · shown once") || !tt.HasText("Original quality · Balanced\nNext to the original") {
		t.Errorf("texts %q", tt.Texts())
	}
	// What goes wrong in a folded part opens it.
	a.setFolder(filepath.Join(t.TempDir(), "gone"))
	tt.Frame()
	click(t, tt, "Add Watermark")
	tt.Frame()
	if !a.exportOpen.Peek() {
		t.Error("the folder to choose anew is out of sight")
	}
	a.clear()
	tt.Frame()
	if !tt.HasText("Your watermark") {
		t.Errorf("texts %q on the start screen", tt.Texts())
	}
}
