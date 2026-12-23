package main

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

const testSVG = `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 100 50"><rect width="100" height="50" fill="red"/></svg>`

// settle runs frames until the work under way has shown its result.
func settle(t *testing.T, a *app, tt *ui.Tester) {
	t.Helper()
	for deadline := time.Now().Add(30 * time.Second); a.phase.Peek() == opening || a.phase.Peek() == exporting; {
		if time.Now().After(deadline) {
			t.Fatal("still busy")
		}
		runtime.Gosched()
		time.Sleep(time.Millisecond)
		tt.Frame()
	}
	tt.Frame()
}

func click(t *testing.T, tt *ui.Tester, name string) {
	t.Helper()
	if err := tt.Click(name); err != nil {
		t.Fatalf("%v, texts %q", err, tt.Texts())
	}
}

func disabled(t *testing.T, tt *ui.Tester, name string) bool {
	t.Helper()
	b, ok := tt.AccessByRole(ui.RoleButton, name)
	if !ok {
		t.Fatalf("no button %q, texts %q", name, tt.Texts())
	}
	return b.Disabled
}

func TestView(t *testing.T) {
	ffmpeg := testFFmpeg(t)
	path := clip(t, ffmpeg, "clip.mp4", "-f", "lavfi", "-i", "testsrc2=s=640x360:d=2", "-pix_fmt", "yuv420p")
	svg := filepath.Join(t.TempDir(), "Logo.SVG")
	os.WriteFile(svg, []byte(testSVG), 0o600)

	a := newApp()
	a.findFFmpeg = func(context.Context, func(float64)) (string, error) { return ffmpeg, nil }
	tt := ui.NewTester(a.view, 940, 620)
	middle := ui.Point{X: 400, Y: 300}
	if !tt.HasText("Drop a video here") {
		t.Fatalf("texts %q", tt.Texts())
	}
	if !tt.DropFiles(middle, path) {
		t.Fatal("the window takes no files")
	}
	settle(t, a, tt)
	if !disabled(t, tt, "Add Watermark") {
		t.Error("can export without a watermark")
	}
	click(t, tt, "Watermark text")
	tt.Type("© Ada")
	if disabled(t, tt, "Add Watermark") {
		t.Error("cannot export with a text")
	}
	click(t, tt, "Top left")
	if a.position.Peek() != 0 {
		t.Errorf("position %d", a.position.Peek())
	}
	click(t, tt, "Add Watermark")
	settle(t, a, tt)
	if !tt.HasText("clip-instamark.mp4") {
		t.Fatalf("texts %q", tt.Texts())
	}

	// Another look is another export.
	tt.DropFiles(middle, svg)
	if a.kind.Peek() != svgMark || !tt.HasText("Logo.SVG") {
		t.Errorf("texts %q after dropping an SVG", tt.Texts())
	}
	click(t, tt, "Add Watermark")
	settle(t, a, tt)
	if !tt.HasText("clip-instamark-2.mp4") {
		t.Errorf("texts %q", tt.Texts())
	}

	tt.DropFiles(middle, filepath.Join(t.TempDir(), "gone.mp4"))
	settle(t, a, tt)
	if !tt.HasText("gone.mp4") || a.video.Peek() == nil {
		t.Errorf("texts %q after a bad video", tt.Texts())
	}
	click(t, tt, "Change Video")
	if !tt.HasText("Drop a video here") || tt.HasText("gone.mp4") {
		t.Errorf("texts %q after a reset", tt.Texts())
	}
	if u := tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
	a.stop()
}

func TestFFmpegMissing(t *testing.T) {
	a := newApp()
	tries := 0
	a.findFFmpeg = func(context.Context, func(float64)) (string, error) {
		tries++
		return "", errors.New("no network")
	}
	tt := ui.NewTester(a.view, 940, 620)
	tt.DropFiles(ui.Point{X: 400, Y: 300}, "clip.mp4")
	settle(t, a, tt)
	if !tt.HasText("no network") {
		t.Errorf("texts %q", tt.Texts())
	}
	click(t, tt, "Try Again")
	settle(t, a, tt)
	if tries != 2 {
		t.Errorf("%d tries", tries)
	}
}

func TestCancelOpening(t *testing.T) {
	a := newApp()
	a.findFFmpeg = func(ctx context.Context, progress func(float64)) (string, error) {
		progress(0.5)
		<-ctx.Done()
		return "", ctx.Err()
	}
	tt := ui.NewTester(a.view, 940, 620)
	tt.DropFiles(ui.Point{X: 400, Y: 300}, "clip.mp4")
	click(t, tt, "Cancel")
	a.stop()
	tt.Frame()
	if !tt.HasText("Drop a video here") || a.problem.Peek() != "" {
		t.Errorf("texts %q after canceling", tt.Texts())
	}
}
