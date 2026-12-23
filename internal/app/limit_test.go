package app

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestCustomLimit(t *testing.T) {
	a, tt, dir := batch(t, map[string]string{"a.mp4": "320x180"}, "a.mp4")
	choose := func(option string) {
		t.Helper()
		tt.Scroll(ui.Point{X: 800, Y: 300}, 0, 1000)
		menu, ok := tt.AccessByRole(ui.RolePopUpButton, "File size")
		if !ok {
			t.Fatalf("no menu, texts %q", tt.Texts())
		}
		tt.ClickAt(menu.Bounds.Center())
		click(t, tt, option)
		tt.Frame()
	}
	enter := func(text string) {
		t.Helper()
		tt.Scroll(ui.Point{X: 800, Y: 300}, 0, 1000)
		if err := tt.Focus("File size in MB"); err != nil {
			t.Fatalf("%v, texts %q", err, tt.Texts())
		}
		tt.Key(0, ui.KeyEnd)
		for range 8 {
			tt.Key(0, ui.KeyBackspace)
		}
		tt.Type(text)
		tt.Frame()
	}
	const refusal = "Type a file size from 8 to 250 MB, without decimals."

	// Without a number, or with a wrong one, nothing is exported.
	choose("Custom…")
	for _, typed := range []string{"", "7", "251", "35.5", "-35", "lots"} {
		enter(typed)
		a.exportOpen.Set(false)
		tt.Frame()
		if !tt.HasText("Custom file size not set") {
			t.Errorf("%q: texts %q once folded", typed, tt.Texts())
		}
		tt.Key(ui.Cmd, ui.KeyEnter)
		tt.Frame()
		if a.phase.Peek() != editing || !a.exportOpen.Peek() || !tt.HasText(refusal) {
			t.Fatalf("%q: phase %v, texts %q", typed, a.phase.Peek(), tt.Texts())
		}
	}

	for _, typed := range []string{"8", "250", "35"} {
		enter(typed)
		if a.limit.Peek() != typed || tt.HasText(refusal) {
			t.Errorf("typed %q for %q, texts %q", typed, a.limit.Peek(), tt.Texts())
		}
	}
	a.exportOpen.Set(false)
	tt.Frame()
	if !tt.HasText("Under 35 MB · Balanced") {
		t.Errorf("texts %q once folded", tt.Texts())
	}
	a.exportOpen.Set(true)
	tt.Frame()
	click(t, tt, "Add Watermark")
	settle(t, a, tt)
	if info, err := os.Stat(filepath.Join(dir, "a-instamark.mp4")); err != nil || info.Size() > 35_000_000 {
		t.Fatalf("exported %v, %v, texts %q", info, err, tt.Texts())
	}

	// Another limit is another export.
	click(t, tt, "Change watermark")
	tt.Frame()
	a.items.Peek()[0].state.Set(done)
	enter("40")
	if a.left() != 1 {
		t.Error("another limit leaves the video done")
	}

	// Leaving a wrong number for one of the menu's is a way out.
	enter("7")
	tt.Key(ui.Cmd, ui.KeyEnter)
	tt.Frame()
	choose("Under 20 MB")
	if _, there := tt.AccessByRole(ui.RoleTextField, "File size in MB"); there || a.limit.Peek() != "20" || tt.HasText(refusal) {
		t.Errorf("limit %q, texts %q", a.limit.Peek(), tt.Texts())
	}
	choose("Custom…")
	if a.limit.Peek() != "20" || a.typedLimit.Peek() != "20" {
		t.Errorf("limit %q, typed %q, to start from 20", a.limit.Peek(), a.typedLimit.Peek())
	}
	if u := tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
	if e := tt.StaticEffects(); len(e) > 0 {
		t.Errorf("effects that follow nothing: %v", e)
	}
}

// A number that is not finished, or not one, is as it was after a restart, and
// not a limit nobody chose.
func TestCustomLimitRestored(t *testing.T) {
	for typed, want := range map[string]string{
		"35": "Under 35 MB", "20": "Under 20 MB",
		"300": "Custom file size not set", "1000": "Custom file size not set", "7": "Custom file size not set", "": "Custom file size not set",
	} {
		path := filepath.Join(t.TempDir(), "settings.json")
		open := func() (*app, *ui.Tester) {
			a := testApp("ffmpeg")
			if err := a.loadSettings(path); err != nil {
				t.Fatal(err)
			}
			tt := ui.NewTester(func() {
				a.view()
				a.limitMenu("")
				ui.Text(a.limitName)
			}, 940, 620)
			return a, tt
		}
		a, tt := open()
		menu, _ := tt.AccessByRole(ui.RolePopUpButton, "File size")
		tt.ClickAt(menu.Bounds.Center())
		click(t, tt, "Custom…")
		tt.Frame()
		for _, r := range typed {
			tt.Type(string(r))
			tt.Frame()
		}
		if a.typedLimit.Peek() != typed {
			t.Fatalf("typed %q for %q", a.typedLimit.Peek(), typed)
		}
		if err := a.saveSettings(); err != nil {
			t.Fatal(err)
		}
		if _, tt = open(); !tt.HasText(want) {
			t.Errorf("%q: texts %q after a restart, want %q", typed, tt.Texts(), want)
		}
	}
}

func TestNewEncoding(t *testing.T) {
	for limit, want := range map[string]int64{"": 0, "10": 10_000_000, "250": 250_000_000} {
		if got := newEncoding(limit, "slow"); got.Limit != want || got.Speed != "slow" {
			t.Errorf("%q: %+v, want a limit of %d", limit, got, want)
		}
	}
}
