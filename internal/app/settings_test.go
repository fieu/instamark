package app

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"instamark/internal/mediatest"
	"instamark/internal/video"
	"instamark/internal/watermark"
)

func TestSettings(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "settings.json")
	svg := filepath.Join(t.TempDir(), "logo.svg")
	os.WriteFile(svg, []byte(testSVG), 0o600)
	open := func() (*app, *ui.Tester) {
		a := testApp("ffmpeg")
		if err := a.loadSettings(path); err != nil {
			t.Fatal(err)
		}
		return a, ui.NewTester(a.view, 940, 620)
	}

	a, tt := open()
	tt.Advance(2 * saveDelay)
	if n := mediatest.Files(t, dir); len(n) != 0 {
		t.Errorf("saved %v before any change", n)
	}
	tt.DropFiles(ui.Point{X: 400, Y: 300}, svg)
	a.text.Set("© Ada")
	a.font.Set("Pacifico")
	a.color.Set(s.Hex("#12345678"))
	a.position.Set(watermark.Position{X: 0.123, Y: 1})
	a.size.Set(41.5)
	a.opacity.Set(33)
	a.repeat.Set(true)
	a.shadow.Set(false)
	a.outline.Set(true)
	a.angle.Set(-12.5)
	a.repeatAngle.Set(45)
	a.limit.Set("20")
	a.speed.Set("slow")
	a.setFolder("/Volumes/Work/Done")
	a.lastLook.Set("YouTube")
	a.styleOpen.Set(true)
	a.exportOpen.Set(true)
	tt.Advance(2 * saveDelay)
	want := a.settings()
	os.Remove(svg) // the settings hold their own copy

	b, tt := open()
	if got := b.settings(); !reflect.DeepEqual(got, want) || got.ImageName != "logo.svg" {
		t.Errorf("restored %+v, want %+v", got, want)
	}
	if b.mark.Peek() == nil {
		t.Error("the SVG shows no watermark")
	}

	// A change right before quitting, saved without the timer.
	b.kind.Set(textMark)
	tt.Frame()
	if err := b.saveSettings(); err != nil {
		t.Fatal(err)
	}
	if c, _ := open(); c.kind.Peek() != textMark || c.logo.Peek() == nil {
		t.Error("the last change is lost, or the SVG with it")
	}
	if n := mediatest.Files(t, dir); len(n) != 1 {
		t.Errorf("files left: %v", n)
	}
}

func TestSettingsDamaged(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	defaults := testApp("ffmpeg").settings()
	for data, valid := range map[string]bool{
		"":          false,
		`{"text": `: false,
		`{}`:        true,
		`{"limitMB": "7", "speed": "warp", "font": "Gone", "color": "mauve", "svg": "bm90IGFuIFNWRw=="}`: true,
	} {
		os.WriteFile(path, []byte(data), 0o600)
		a := testApp("ffmpeg")
		if err := a.loadSettings(path); (err == nil) != valid {
			t.Errorf("%s: error %v", data, err)
		}
		if got := a.settings(); !reflect.DeepEqual(got, defaults) {
			t.Errorf("%s: %+v, want the defaults", data, got)
		}
	}
	os.WriteFile(path, []byte(`{"x": -4, "y": 9, "size": 1e9, "opacity": -1, "angle": 500, "repeatAngle": -500}`), 0o600)
	a := testApp("ffmpeg")
	a.loadSettings(path)
	if got := a.settings(); got.X != 0 || got.Y != 1 || got.Size != 100 || got.Opacity != minOpacity || got.Angle != watermark.MaxAngle || got.RepeatAngle != -watermark.MaxAngle {
		t.Errorf("out of range: %+v", got)
	}
}

func TestSettingsOldSpeeds(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	for old, want := range map[string]string{"superfast": video.OnChip, "veryfast": video.OnChip, "medium": "medium", "slow": "slow", "hardware": video.OnChip} {
		os.WriteFile(path, []byte(`{"speed": "`+old+`"}`), 0o600)
		a := testApp("ffmpeg")
		if err := a.loadSettings(path); err != nil || a.speed.Peek() != want {
			t.Errorf("%s: %v, %v", old, a.speed.Peek(), err)
		}
	}
}

func TestSettingsLimit(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	for saved, want := range map[string]string{
		"": "", "10": "10", "8": "8", "35": "35", "250": "250",
		"7": "", "251": "", "0": "", "-35": "", "35.5": "", "35 MB": "", "custom": "", "99999999999999999999": "",
	} {
		os.WriteFile(path, []byte(`{"limitMB": "`+saved+`"}`), 0o600)
		a := testApp("ffmpeg")
		if err := a.loadSettings(path); err != nil || a.limit.Peek() != want {
			t.Errorf("%q: restored %q, %v, want %q", saved, a.limit.Peek(), err, want)
		}
	}
}
