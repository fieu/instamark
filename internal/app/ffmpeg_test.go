package app

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"instamark/internal/mediatest"
)

// without opens an app that has no ffmpeg. Each download it asks for ends with
// what the test sends, or once canceled.
func without(t *testing.T) (a *app, tt *ui.Tester, downloads *int, end chan error) {
	t.Helper()
	a = newApp()
	t.Cleanup(a.stop)
	downloads, end = new(int), make(chan error)
	a.findFFmpeg = func(context.Context) (string, error) { return "", nil }
	a.getFFmpeg = func(ctx context.Context, progress func(float64)) (string, error) {
		*downloads++
		progress(0.5)
		select {
		case err := <-end:
			if err != nil {
				return "", err
			}
			return "the program", nil
		case <-ctx.Done():
			return "", ctx.Err()
		}
	}
	tt = ui.NewTester(a.view, 940, 620)
	until(t, tt, func() bool { return a.phase.Peek() == missing })
	return a, tt, downloads, end
}

func until(t *testing.T, tt *ui.Tester, done func() bool) {
	t.Helper()
	for deadline := time.Now().Add(30 * time.Second); !done(); tt.Frame() {
		if time.Now().After(deadline) {
			t.Fatalf("still waiting, texts %q", tt.Texts())
		}
		time.Sleep(time.Millisecond)
	}
	tt.Frame()
}

func TestNoFFmpeg(t *testing.T) {
	a, tt, downloads, _ := without(t)
	for _, key := range []ui.Key{ui.KeyO, ui.KeyZ} {
		tt.Key(ui.Cmd, key)
	}
	tt.Key(ui.Cmd, ui.KeyEnter)
	tt.Key(0, ui.KeyEscape)
	tt.DropFiles(onWindow, plant(t, "a.mp4"))
	tt.Frame()
	if a.phase.Peek() != missing || !tt.HasText("Instamark needs ffmpeg") || !tt.HasText("The files you dropped open once ffmpeg is there.") {
		t.Errorf("phase %v, texts %q", a.phase.Peek(), tt.Texts())
	}
	if *downloads != 0 {
		t.Error("downloads unasked")
	}
	b, ok := tt.AccessByRole(ui.RoleButton, "Download ffmpeg")
	if !ok || b.Description == "" {
		t.Errorf("the button says %+v", b)
	}
	if u := tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

func TestDownloadFFmpeg(t *testing.T) {
	a, tt, downloads, end := without(t)
	tt.Key(0, ui.KeyEnter) // the button has the focus
	until(t, tt, func() bool { return a.progress.Peek() == 0.5 })
	if !tt.HasText("Downloading ffmpeg") || !slices.Contains(bar(tt), "Downloading ffmpeg, needed only once…") {
		t.Errorf("texts %q, progress %q", tt.Texts(), bar(tt))
	}
	click(t, tt, "Cancel")
	a.jobs.Wait()
	tt.Frame()
	if a.phase.Peek() != missing || a.problem.Peek() != "" {
		t.Errorf("phase %v, problem %q after canceling", a.phase.Peek(), a.problem.Peek())
	}

	click(t, tt, "Download ffmpeg")
	end <- errors.New("no network")
	until(t, tt, func() bool { return a.phase.Peek() == missing })
	if !tt.HasText("no network") {
		t.Errorf("texts %q after a failure", tt.Texts())
	}

	click(t, tt, "Download ffmpeg")
	end <- nil
	until(t, tt, func() bool { return a.phase.Peek() == empty })
	if !tt.HasText("Drop videos here") || a.ffmpeg != "the program" || a.problem.Peek() != "" || *downloads != 3 {
		t.Errorf("ffmpeg %q, %d downloads, texts %q", a.ffmpeg, *downloads, tt.Texts())
	}
}

// bar lists what the progress bars are called.
func bar(tt *ui.Tester) (names []string) {
	for _, x := range tt.AccessAll() {
		if x.Role == ui.RoleProgress {
			names = append(names, x.Name)
		}
	}
	return names
}

// Files dropped on the question and during the download open after it.
func TestDroppedBeforeFFmpeg(t *testing.T) {
	program := mediatest.FFmpeg(t)
	video := mediatest.Clip(t, program, "a.mp4", "-f", "lavfi", "-i", "testsrc2=d=1:s=320x180", "-pix_fmt", "yuv420p")
	older, svg := filepath.Join(t.TempDir(), "older.svg"), filepath.Join(t.TempDir(), "logo.svg")
	os.WriteFile(older, []byte(testSVG), 0o600)
	os.WriteFile(svg, []byte(testSVG), 0o600)

	a, tt, _, _ := without(t)
	end := make(chan bool)
	a.getFFmpeg = func(context.Context, func(float64)) (string, error) { <-end; return program, nil }
	tt.DropFiles(onWindow, video, older)
	click(t, tt, "Download ffmpeg")
	tt.DropFiles(onWindow, svg)
	end <- true
	until(t, tt, func() bool { return a.phase.Peek() == editing })
	settle(t, a, tt)
	if got := listed(a); !slices.Equal(got, []string{video}) || a.logo.Peek() == nil || a.logo.Peek().name != "logo.svg" {
		t.Errorf("listed %q, image %+v", got, a.logo.Peek())
	}
}

func TestFFmpegThere(t *testing.T) {
	a := newApp()
	t.Cleanup(a.stop)
	a.findFFmpeg = func(context.Context) (string, error) { return "the program", nil }
	a.getFFmpeg = func(context.Context, func(float64)) (string, error) { panic("downloads again") }
	tt := ui.NewTester(a.view, 940, 620)
	until(t, tt, func() bool {
		if a.phase.Peek() != empty {
			t.Fatalf("phase %v", a.phase.Peek())
		}
		return a.ffmpeg != ""
	})
	if !tt.HasText("Drop videos here") {
		t.Errorf("texts %q", tt.Texts())
	}
}
