package app

import (
	"bytes"
	"image"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"instamark/internal/mediatest"
	"instamark/internal/video"
	"instamark/internal/watermark"
)

func TestMain(m *testing.M) {
	if err := watermark.LoadFonts(); err != nil {
		panic(err)
	}
	os.Exit(m.Run())
}

const testSVG = `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 100 50"><rect width="100" height="50" fill="red"/></svg>`

// settle runs frames until the work under way has shown its result.
func settle(t *testing.T, a *app, tt *ui.Tester) {
	t.Helper()
	for deadline := time.Now().Add(30 * time.Second); a.phase.Peek() == opening || a.phase.Peek() == exporting || a.scanning.Peek() || a.inspecting; {
		if time.Now().After(deadline) {
			t.Fatal("still busy")
		}
		runtime.Gosched()
		time.Sleep(time.Millisecond)
		tt.Frame()
	}
	tt.Frame()
}

// testApp is an app that has found ffmpeg, there or not.
func testApp(ffmpeg string) *app {
	a := newApp()
	a.ffmpeg = ffmpeg
	return a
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
	ffmpeg := mediatest.FFmpeg(t)
	path := mediatest.Clip(t, ffmpeg, "clip.mp4", "-f", "lavfi", "-i", "testsrc2=s=640x360:d=2", "-pix_fmt", "yuv420p")
	svg := filepath.Join(t.TempDir(), "Logo.SVG")
	os.WriteFile(svg, []byte(testSVG), 0o600)

	a := testApp(ffmpeg)
	a.styleOpen.Set(true)
	tt := ui.NewTester(a.view, 940, 620)
	middle := ui.Point{X: 400, Y: 300}
	if !tt.HasText("Drop videos here") {
		t.Fatalf("texts %q", tt.Texts())
	}
	if !tt.DropFiles(middle, path) {
		t.Fatal("the window takes no files")
	}
	settle(t, a, tt)
	click(t, tt, "Bottom right") // takes the focus from the text
	click(t, tt, "Add Watermark")
	tt.Frame()
	if a.phase.Peek() != editing || !tt.HasText("Type your watermark first.") {
		t.Errorf("texts %q without a watermark", tt.Texts())
	}
	tt.Type("© Ada") // in the field that asks for it
	tt.Frame()
	if a.text.Peek() != "© Ada" || tt.HasText("Type your watermark first.") {
		t.Errorf("typed %q, texts %q", a.text.Peek(), tt.Texts())
	}
	if disabled(t, tt, "Add Watermark") {
		t.Error("cannot export with a text")
	}
	plain := a.mark.Peek().W / a.mark.Peek().H
	click(t, tt, "Font")
	click(t, tt, "Bebas Neue")
	if now := a.mark.Peek().W / a.mark.Peek().H; a.font.Peek() != "Bebas Neue" || now == plain {
		t.Errorf("font %q, proportions %v, were %v", a.font.Peek(), now, plain)
	}
	click(t, tt, "Top left")
	if a.position.Peek() != watermark.Preset(0) {
		t.Errorf("position %v", a.position.Peek())
	}
	// Drag it by its middle, half the video's width right and a third down.
	box, _ := tt.Find("Preview")
	scale := min(box.W/640, box.H/360)
	at := func(x, y int) ui.Point {
		c := box.Center()
		return ui.Point{X: c.X + (float32(x)-320)*scale, Y: c.Y + (float32(y)-180)*scale}
	}
	before := a.markRect()
	grip := before.Min.Add(before.Size().Div(2))
	tt.Drag(at(500, 300), at(100, 100)) // not on the watermark
	if a.markRect() != before {
		t.Error("dragging the video moves the watermark")
	}
	tt.Drag(at(grip.X, grip.Y), at(grip.X+320, grip.Y+120))
	if d := a.markRect().Min.Sub(before.Min).Sub(image.Pt(320, 120)); max(d.X, -d.X, d.Y, -d.Y) > 4 {
		t.Errorf("dragged from %v to %v", before, a.markRect())
	}
	if tt.Cursor() != s.CursorGrab {
		t.Errorf("cursor %v over the watermark", tt.Cursor())
	}
	click(t, tt, "Repeat across the video")
	tt.Frame()
	if _, there := tt.AccessByRole(ui.RoleButton, "Top left"); !a.repeat.Peek() || there {
		t.Error("repeating leaves a position to choose")
	}
	was := a.position.Peek()
	tt.Drag(at(320, 180), at(100, 100))
	click(t, tt, "Repeat across the video")
	tt.Frame()
	if _, there := tt.AccessByRole(ui.RoleButton, "Top left"); a.repeat.Peek() || !there || a.position.Peek() != was {
		t.Errorf("position %v after repeating, was %v", a.position.Peek(), was)
	}
	click(t, tt, "Add Watermark")
	settle(t, a, tt)
	if !tt.HasText("clip-instamark.mp4") {
		t.Fatalf("texts %q", tt.Texts())
	}

	// Another look is another export.
	tt.DropFiles(middle, svg)
	if a.kind.Peek() != imageMark || !tt.HasText("Logo.SVG") {
		t.Errorf("texts %q after dropping an SVG", tt.Texts())
	}
	click(t, tt, "Add Watermark")
	settle(t, a, tt)
	if !tt.HasText("clip-instamark-2.mp4") {
		t.Errorf("texts %q", tt.Texts())
	}

	tt.DropFiles(middle, filepath.Join(t.TempDir(), "gone.mp4"))
	settle(t, a, tt)
	if !tt.HasText("gone.mp4") || a.video.Peek() != nil {
		t.Errorf("texts %q after a bad video", tt.Texts())
	}
	if !tt.HasText("Drop videos here") {
		t.Errorf("texts %q after a reset", tt.Texts())
	}
	if u := tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
	a.stop()
}

func TestCredit(t *testing.T) {
	a, tt, _ := batch(t, map[string]string{"a.mp4": "320x180"}, "a.mp4")
	for _, height := range []float32{720, 600} { // with a video, then without
		tt.Resize(720, height)
		tt.Frame()
		link, ok := tt.AccessByRole(ui.RoleLink, "Sheldon")
		if !ok || !tt.HasText("Made with") {
			t.Fatalf("texts %q", tt.Texts())
		}
		if b := link.Bounds; b.X > 200 || b.Y < height-50 || b.Y+b.H > height {
			t.Errorf("the link is at %v in a window %v high", b, height)
		}
		a.reset()
	}
}

// The window's own buttons are over the top of the view, on the side the system
// has them.
func TestTitleBar(t *testing.T) {
	_, tt, _ := batch(t, map[string]string{"a.mp4": "320x180"}, "a.mp4")
	for name, bar := range map[string]ui.TitleBar{
		"macOS":   {Height: 44, Left: 78, Bottom: 30},
		"Windows": {Height: 44, Right: 138, Bottom: 44},
	} {
		tt.SetTitleBar(bar)
		tt.Frame()
		tt.Frame()
		heading, ok := tt.Find("Watermark")
		if !ok {
			t.Fatalf("%s: texts %q", name, tt.Texts())
		}
		if bar.Right > 0 && heading.Y < bar.Height {
			t.Errorf("%s: the controls start at %v, under the window's buttons", name, heading.Y)
		}
		if video, _ := tt.Find("Preview"); video.Y < bar.Bottom {
			t.Errorf("%s: the video starts at %v", name, video.Y)
		}
		if logo, ok := tt.Find("Instamark"); !ok || logo.X < bar.Left || logo.Y+logo.H > bar.Height {
			t.Errorf("%s: the app's name is at %v", name, logo)
		}
	}
}

// A video fades into the editor, and one that opens quickly shows nothing on
// the way.
func TestFadeIntoEditor(t *testing.T) {
	a, tt, dir := batch(t, map[string]string{"a.mp4": "320x180"}, "a.mp4")
	panel := func() uint8 { return tt.Image().RGBAAt(930, 300).R } // beside its controls
	tt.Advance(time.Second)
	editor := panel()
	a.reset()
	tt.Advance(time.Second)
	stage := tt.Image()

	a.add([]string{filepath.Join(dir, "a.mp4")})
	tt.Frame()
	tt.Advance(patience / 2)
	if !bytes.Equal(tt.Image().Pix, stage.Pix) {
		t.Error("the window changes before the video had time to open")
	}
	a.jobs.Wait()
	tt.Frame()
	first := panel()
	tt.Advance(fadeTime / 2)
	middle := panel()
	tt.Advance(time.Second)
	if last := panel(); last != editor || first >= middle || middle >= last {
		t.Errorf("the panel goes %d, %d, %d, want up to %d", first, middle, last, editor)
	}
}

// The name of the video is in the middle of the stage, and a long one is cut
// off between the app's name and the panel.
func TestTitle(t *testing.T) {
	long := strings.Repeat("holiday_", 20) + ".mp4"
	for _, name := range []string{"a.mp4", long} {
		_, tt, _ := batch(t, map[string]string{name: "320x180"}, name)
		for _, left := range []float32{0, 78} {
			tt.SetTitleBar(ui.TitleBar{Height: 44, Left: left})
			tt.Resize(720, 600)
			tt.Frame()
			logo, _ := tt.Find("Instamark")
			title, _ := tt.Find(name)
			stage, _ := tt.Find("Preview")
			if name == long && (title.X < logo.X+logo.W || title.X+title.W > stage.X+stage.W || title.W < 100) {
				t.Errorf("left %v: the video's name is at %v, the app's at %v, the stage at %v", left, title, logo, stage)
			}
			if off := title.X + title.W/2 - stage.X - stage.W/2; name != long && max(off, -off) > 1 {
				t.Errorf("left %v: the video's name is %v off the middle", left, off)
			}
			clicks := tt.TitleBarDoubleClicks()
			tt.PressButton(ui.Point{X: logo.X + 5, Y: logo.Y + 5}, 0, 2)
			if tt.TitleBarDoubleClicks() == clicks {
				t.Error("a double click on the app's name does not reach the window")
			}
		}
	}
}

func TestTurnAndOutline(t *testing.T) {
	a, tt, dir := batch(t, map[string]string{"a.mp4": "640x360"}, "a.mp4")
	tt.Resize(940, 1000) // so that no control has to be scrolled to, whatever the fonts
	tt.Frame()
	typeAngle := func(typed string) {
		t.Helper()
		click(t, tt, "Type the angle")
		tt.Frame()
		for range 6 {
			tt.Key(0, ui.KeyEnd)
			tt.Key(0, ui.KeyBackspace)
		}
		tt.Type(typed)
		tt.Key(0, ui.KeyEnter)
		tt.Frame()
	}
	for typed, want := range map[string]float64{"45": 45, "-12,5°": -12.5, "300": 90, "-300": -90, "x": 7} {
		a.angle.Set(7)
		tt.Frame()
		typeAngle(typed)
		if got := a.angle.Peek(); got != want {
			t.Errorf("typed %q: %v degrees, want %v", typed, got, want)
		}
	}
	// A repeated one has an angle of its own.
	a.angle.Set(45)
	click(t, tt, "Repeat across the video")
	tt.Frame()
	if !tt.HasExactText("20°") {
		t.Errorf("texts %q for a repeated watermark", tt.Texts())
	}
	typeAngle("10")
	click(t, tt, "Repeat across the video")
	tt.Frame()
	if a.angle.Peek() != 45 || a.repeatAngle.Peek() != 10 || !tt.HasExactText("45°") {
		t.Errorf("%v degrees, repeated %v", a.angle.Peek(), a.repeatAngle.Peek())
	}

	plain := a.mark.Peek()
	click(t, tt, "Outline, for a crisp edge")
	tt.Frame()
	if !a.outline.Peek() || a.mark.Peek().H <= plain.H {
		t.Error("no outline")
	}

	// It is held where it is seen, not by the empty corners around it.
	a.size.Set(60)
	click(t, tt, "Center")
	tt.Frame()
	box, _ := tt.Find("Preview")
	scale := min(box.W/640, box.H/360)
	at := func(p image.Point) ui.Point {
		c := box.Center()
		return ui.Point{X: c.X + float32(p.X-320)*scale, Y: c.Y + float32(p.Y-180)*scale}
	}
	before := a.markRect()
	corner := before.Min.Add(image.Pt(6, 6))
	tt.Drag(at(corner), at(corner.Add(image.Pt(60, 0))))
	if a.markRect() != before {
		t.Error("an empty corner takes hold of the watermark")
	}
	middle := before.Min.Add(before.Size().Div(2))
	tt.Drag(at(middle), at(middle.Add(image.Pt(60, 0))))
	if d := a.markRect().Min.X - before.Min.X; d < 56 || d > 64 {
		t.Errorf("dragged by 60 it moves by %d", d)
	}

	// The export is as the preview shows it.
	click(t, tt, "Add Watermark")
	settle(t, a, tt)
	original, err := video.Open(t.Context(), a.ffmpeg, filepath.Join(dir, "a.mp4"))
	if err != nil {
		t.Fatal(err)
	}
	exported, err := video.Open(t.Context(), a.ffmpeg, filepath.Join(dir, "a-instamark.mp4"))
	if err != nil {
		t.Fatal(err)
	}
	preview, marked, off := a.mark.Peek().Preview(original.Frame, original.Size, a.peekPlacement()), 0, 0
	for y := range original.Size.Y {
		for x := range original.Size.X {
			if !mediatest.Near(preview.At(x, y), original.Frame.At(x, y), 40) {
				marked++
				if !mediatest.Near(exported.Frame.At(x, y), preview.At(x, y), 60) {
					off++
				}
			}
		}
	}
	if marked < 2000 || off > marked/20 {
		t.Errorf("%d of the watermark's %d pixels are not as in the preview", off, marked)
	}
	if u := tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}
