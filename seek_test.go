package main

import (
	"image"
	"image/color"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

var red, blue = color.RGBA{255, 0, 0, 255}, color.RGBA{0, 0, 255, 255}

// redThenBlue is a video red for two seconds, then blue for two.
func redThenBlue(t *testing.T, ffmpeg, name string, more ...string) string {
	args := []string{"-f", "lavfi", "-i", "color=red:s=640x360:d=2[a];color=blue:s=640x360:d=2[b];[a][b]concat"}
	return clip(t, ffmpeg, name, append(append(args, more...), "-pix_fmt", "yuv420p")...)
}

func TestFrameAt(t *testing.T) {
	ffmpeg := testFFmpeg(t)
	flat := redThenBlue(t, ffmpeg, "flat.mp4")
	for name, path := range map[string]string{
		"plain":       flat,
		"upright":     clip(t, ffmpeg, "a.mp4", "-display_rotation", "90", "-i", flat, "-c", "copy"),
		"longer song": redThenBlue(t, ffmpeg, "b.mp4", "-f", "lavfi", "-i", "sine=d=4.7"),
	} {
		v, err := openVideo(t.Context(), ffmpeg, path)
		if err != nil {
			t.Fatal(name, err)
		}
		for at, want := range map[float64]color.Color{0: red, v.at: v.frame.At(9, 9), 1.9: red, 2.1: blue, v.duration.Seconds(): blue} {
			frame, err := v.frameAt(t.Context(), ffmpeg, at)
			if err != nil {
				t.Errorf("%s at %v: %v", name, at, err)
			} else if frame.Rect != v.frame.Rect || !near(frame.At(9, 9), want, 12) {
				t.Errorf("%s at %v: %v %v, want %v", name, at, frame.Rect, frame.At(9, 9), want)
			}
		}
	}
}

func TestSeek(t *testing.T) {
	ffmpeg := testFFmpeg(t)
	path := redThenBlue(t, ffmpeg, "a.mp4")
	a, tt, dir := batch(t, map[string]string{"b.mp4": "320x180"}, "b.mp4")
	click(t, tt, "Remove the video")
	tt.DropFiles(ui.Point{X: 400, Y: 300}, path)
	settle(t, a, tt)
	wait := func(want color.Color) {
		t.Helper()
		for range 5000 {
			if !a.seeking && a.shownAt == a.at.Peek() {
				break
			}
			time.Sleep(time.Millisecond)
			tt.Frame()
		}
		if got := a.frame.Peek().At(9, 9); !near(got, want, 12) || a.shownAt != a.at.Peek() {
			t.Errorf("shows %v of %v, %v, want %v", a.shownAt, a.at.Peek(), got, want)
		}
	}
	if !tt.HasExactText("0:01") || !tt.HasExactText("0:04") {
		t.Errorf("texts %q", tt.Texts())
	}
	// Drag through it, faster than frames come.
	box, ok := tt.Find("Time")
	if !ok {
		t.Fatal("no timeline")
	}
	y := box.Center().Y
	tt.Drag(ui.Point{X: box.X + box.W/4, Y: y}, ui.Point{X: box.X + box.W*0.9, Y: y})
	if at := a.at.Peek(); at < 3 || at > 4 {
		t.Errorf("dragged to %v", at)
	}
	wait(blue)
	tt.Drag(ui.Point{X: box.X + box.W*0.9, Y: y}, ui.Point{X: box.X + 2, Y: y})
	wait(red)

	// A look is not changed by it, nor is what was exported.
	click(t, tt, "Add Watermark")
	settle(t, a, tt)
	tt.Drag(ui.Point{X: box.X + 2, Y: y}, ui.Point{X: box.X + box.W*0.9, Y: y})
	wait(blue)
	if a.phase.Peek() != saved {
		t.Error("seeking forgets the export")
	}

	// Another video while a frame is read shows its own frame.
	a.at.Set(0.5)
	tt.Frame()
	tt.DropFiles(ui.Point{X: 400, Y: 300}, filepath.Join(dir, "b.mp4"))
	settle(t, a, tt)
	for range 100 {
		time.Sleep(3 * time.Millisecond)
		tt.Frame()
	}
	if v := a.video.Peek(); a.frame.Peek().Rect.Size() != image.Pt(320, 180) || a.at.Peek() != v.at || a.seeking {
		t.Errorf("shows %v at %v after another video", a.frame.Peek().Rect, a.at.Peek())
	}
	if u := tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

func TestClock(t *testing.T) {
	for seconds, want := range map[float64]string{0: "0:00", 65.9: "1:05", 3725: "1:02:05"} {
		if got := clock(seconds); got != want {
			t.Errorf("%v is %s, want %s", seconds, got, want)
		}
	}
}
