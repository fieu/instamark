package main

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func TestSavedLooks(t *testing.T) {
	a, tt, _ := batch(t, map[string]string{"a.mp4": "640x360"}, "a.mp4")
	dir := t.TempDir()
	a.settingsPath = filepath.Join(dir, "settings.json")
	frame := func() { tt.Frame(); tt.Frame() }
	save := func(name string) {
		t.Helper()
		click(t, tt, "Save this watermark")
		frame()
		for range maxLookName {
			tt.Key(0, ui.KeyEnd)
			tt.Key(0, ui.KeyBackspace)
		}
		tt.Type(name)
		frame()
		click(t, tt, "Save the watermark")
		frame()
	}
	choose := func(name string) {
		t.Helper()
		menu, ok := tt.AccessByRole(ui.RolePopUpButton, "Saved watermarks")
		if !ok {
			t.Fatalf("no menu, texts %q", tt.Texts())
		}
		tt.ClickAt(menu.Bounds.Center())
		click(t, tt, name)
		frame()
	}

	a.size.Set(40)
	a.color.Set(s.Hex("#ff8800"))
	frame()
	save("YouTube")
	if !tt.HasExactText("YouTube") || !tt.HasExactText("Delete") {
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
	if !tt.HasText("Save…") {
		t.Errorf("texts %q after a change", tt.Texts())
	}
	save("Drafts")

	a.text.Set("Something else")
	choose("YouTube")
	if a.kind.Peek() != textMark || a.text.Peek() != "© Ada" || a.size.Peek() != 40 || a.repeat.Peek() || a.color.Peek() != s.Hex("#ff8800") || a.logo.Peek() == nil {
		t.Errorf("YouTube is %+v", ui.Untrack(a.look))
	}
	choose("Drafts")
	if a.kind.Peek() != imageMark || a.size.Peek() != 20 || !a.repeat.Peek() || a.text.Peek() != "© Ada" {
		t.Errorf("Drafts is %+v", ui.Untrack(a.look))
	}

	// Saving under the same name, which is suggested, replaces it.
	a.opacity.Set(50)
	frame()
	click(t, tt, "Save this watermark")
	frame()
	if !tt.HasExactText("Replace") {
		t.Errorf("texts %q for a name taken", tt.Texts())
	}
	tt.Key(0, ui.KeyEnter)
	frame()
	if looks := a.looks.Peek(); len(looks) != 2 || looks[1].Opacity != 50 || looks[1].Text != "" || looks[0].Image != nil {
		t.Errorf("saved %+v", looks)
	}
	click(t, tt, "Delete “Drafts”")
	frame()
	if len(a.looks.Peek()) != 1 || a.kind.Peek() != imageMark {
		t.Error("deleting goes wrong")
	}
	// Escape saves nothing.
	click(t, tt, "Save this watermark")
	frame()
	tt.Key(0, ui.KeyEscape)
	frame()
	if len(a.looks.Peek()) != 1 || tt.HasText("Do not save") {
		t.Error("Escape goes wrong")
	}

	b := newApp()
	if err := b.loadSettings(a.settingsPath); err != nil {
		t.Fatal(err)
	}
	if looks := b.looks.Peek(); len(looks) != 1 || looks[0].Name != "YouTube" || looks[0].Size != 40 {
		t.Errorf("restored %+v", looks)
	}
	if got := files(t, dir); !slices.Equal(got, []string{"settings.json", "watermarks.json"}) {
		t.Errorf("files %v", got)
	}
	os.WriteFile(a.looksPath(), []byte("[{"), 0o600)
	if err := newApp().loadSettings(a.settingsPath); err == nil {
		t.Error("no error for a damaged file")
	}
	if u := tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}
