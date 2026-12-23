package app

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"instamark/internal/mediatest"
)

func TestSavedLooks(t *testing.T) {
	a, tt, _ := batch(t, map[string]string{"a.mp4": "640x360"}, "a.mp4")
	dir := t.TempDir()
	a.settingsPath = filepath.Join(dir, "settings.json")
	frame := func() { tt.Frame(); tt.Frame() }
	name := func(name string) {
		t.Helper()
		frame()
		for range maxLookName {
			tt.Key(0, ui.KeyEnd)
			tt.Key(0, ui.KeyBackspace)
		}
		tt.Type(name)
		frame()
	}
	choose := func(item string) {
		t.Helper()
		click(t, tt, "Saved watermarks")
		frame()
		click(t, tt, item)
		frame()
	}

	a.size.Set(40)
	a.color.Set(s.Hex("#ff8800"))
	frame()
	click(t, tt, "Save this watermark")
	name("YouTube")
	click(t, tt, "Keep the name")
	frame()
	if !tt.HasExactText("YouTube") || tt.HasExactText("Save") || tt.HasExactText("Update") {
		t.Fatalf("texts %q after saving", tt.Texts())
	}
	// Another, with an image.
	logo, err := newLogo("logo.svg", []byte(testSVG))
	if err != nil {
		t.Fatal(err)
	}
	a.logo.Set(logo)
	a.kind.Set(imageMark)
	a.size.Set(20)
	a.repeat.Set(true)
	frame()
	if !tt.HasExactText("YouTube, edited") || !tt.HasExactText("Update") {
		t.Errorf("texts %q after a change", tt.Texts())
	}
	choose("Save as New…")
	name("Drafts")
	tt.Key(0, ui.KeyEnter)
	frame()

	a.text.Set("Something else")
	choose("YouTube")
	if a.kind.Peek() != textMark || a.text.Peek() != "© Ada" || a.size.Peek() != 40 || a.repeat.Peek() || a.color.Peek() != s.Hex("#ff8800") || a.logo.Peek() == nil {
		t.Errorf("YouTube is %+v", ui.Untrack(a.look))
	}
	choose("Drafts")
	if a.kind.Peek() != imageMark || a.size.Peek() != 20 || !a.repeat.Peek() || a.text.Peek() != "© Ada" {
		t.Errorf("Drafts is %+v", ui.Untrack(a.look))
	}

	// A change stays out of the saved look until it is updated.
	a.opacity.Set(50)
	frame()
	if l := a.looks.Peek()[1]; l.Opacity != 70 {
		t.Errorf("a change is saved by itself: %+v", l)
	}
	choose("Drafts")
	if a.opacity.Peek() != 70 {
		t.Error("choosing a changed look does not bring it back")
	}
	a.opacity.Set(50)
	frame()
	click(t, tt, "Update the saved watermark")
	frame()
	if looks := a.looks.Peek(); len(looks) != 2 || looks[1].Opacity != 50 || looks[1].Text != "" || looks[0].Image != nil {
		t.Errorf("saved %+v", looks)
	}
	a.undoLast()
	frame()
	if a.looks.Peek()[1].Opacity != 70 || !tt.HasExactText("Drafts, edited") {
		t.Errorf("texts %q after undoing the update", tt.Texts())
	}

	// A name that is taken replaces its look, but is none to rename to.
	choose("Rename…")
	name("YouTube")
	if !disabled(t, tt, "Keep the name") {
		t.Error("renames to a name taken")
	}
	name("Clients")
	tt.Key(0, ui.KeyEnter)
	frame()
	if !tt.HasText("Clients") || a.looks.Peek()[1].Name != "Clients" {
		t.Errorf("texts %q after renaming", tt.Texts())
	}
	choose("Save as New…")
	name("YouTube")
	if !tt.HasExactText("Replace") {
		t.Errorf("texts %q for a name taken", tt.Texts())
	}
	tt.Key(0, ui.KeyEscape)
	frame()
	if len(a.looks.Peek()) != 2 || a.looks.Peek()[0].Image != nil {
		t.Error("Escape goes wrong")
	}

	// Deleting can be undone, from the message or the keyboard.
	for _, undo := range []func(){func() { click(t, tt, "Undo") }, func() { tt.Key(ui.Cmd, ui.KeyZ) }} {
		choose("Delete “Clients”")
		if len(a.looks.Peek()) != 1 || a.kind.Peek() != imageMark || !tt.HasText("“Clients” deleted") {
			t.Fatalf("deleting goes wrong, texts %q", tt.Texts())
		}
		undo()
		frame()
		if len(a.looks.Peek()) != 2 || a.lastLook.Peek() != "Clients" {
			t.Fatal("undoing goes wrong")
		}
	}
	choose("Delete “Clients”")

	b := testApp("ffmpeg")
	if err := b.loadSettings(a.settingsPath); err != nil {
		t.Fatal(err)
	}
	if looks := b.looks.Peek(); len(looks) != 1 || looks[0].Name != "YouTube" || looks[0].Size != 40 {
		t.Errorf("restored %+v", looks)
	}
	if got := mediatest.Files(t, dir); !slices.Equal(got, []string{"settings.json", "watermarks.json"}) {
		t.Errorf("files %v", got)
	}
	os.WriteFile(a.looksPath(), []byte("[{"), 0o600)
	if err := testApp("ffmpeg").loadSettings(a.settingsPath); err == nil {
		t.Error("no error for a damaged file")
	}
	if u := tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// Files from before a watermark could be turned or outlined show it as it was.
func TestOlderFiles(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "settings.json")
	const old = `"text": "© Ada", "font": "Poppins", "color": "#ffffffff", "shadow": true, "x": 1, "y": 1, "inset": true, "size": 25, "opacity": 70`
	os.WriteFile(path, []byte(`{`+old+`, "repeat": false}`), 0o600)
	os.WriteFile(filepath.Join(dir, "watermarks.json"), []byte(`[{"name": "Once", `+old+`, "repeat": false}, {"name": "All over", `+old+`, "repeat": true}]`), 0o600)
	a := testApp("ffmpeg")
	if err := a.loadSettings(path); err != nil {
		t.Fatal(err)
	}
	tt := ui.NewTester(a.view, 940, 620)
	tt.Frame()
	check := func(name string, repeat bool, angle float64) {
		t.Helper()
		if p := a.peekPlacement(); p.Repeat != repeat || p.Angle != angle || a.outline.Peek() {
			t.Errorf("%s is %+v, outline %v", name, p, a.outline.Peek())
		}
		if shown := ui.Untrack(a.lookName); shown != name {
			t.Errorf("%s shows as %q", name, shown)
		}
	}
	check("Once", false, 0)
	a.angle.Set(33)
	a.repeatAngle.Set(-5)
	a.outline.Set(true)
	a.useLook("All over")
	check("All over", true, 20)
	a.useLook("Once")
	check("Once", false, 0)
}

func TestSavedTurn(t *testing.T) {
	a := testApp("ffmpeg")
	a.settingsPath = filepath.Join(t.TempDir(), "settings.json")
	ui.NewTester(a.view, 940, 620)
	a.text.Set("© Ada")
	a.angle.Set(30)
	a.outline.Set(true)
	a.saveLook("Tilted")

	b := testApp("ffmpeg")
	if err := b.loadSettings(a.settingsPath); err != nil {
		t.Fatal(err)
	}
	ui.NewTester(b.view, 940, 620)
	b.useLook("Tilted")
	if b.angle.Peek() != 30 || !b.outline.Peek() {
		t.Errorf("restored %+v", ui.Untrack(b.look))
	}
}
