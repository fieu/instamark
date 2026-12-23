package app

import (
	"context"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"instamark/internal/ffmpeg"
	"instamark/internal/video"
	"instamark/internal/watermark"
)

type phase int

const (
	empty   phase = iota // no video
	missing              // no ffmpeg, so nothing can be done
	opening
	editing
	exporting
	saved
)

const (
	textMark = iota // the indexes of the Text and Image segments
	imageMark
)

// logo is an image file chosen as the watermark.
type logo struct {
	name    string
	data    []byte
	mark    *watermark.Watermark
	warning string
}

func newLogo(name string, data []byte) (*logo, error) {
	mark, err := watermark.FromImage(data)
	if err != nil {
		return nil, err
	}
	l := &logo{name: name, data: data, mark: mark}
	if missing := mark.Unsupported(); len(missing) > 0 {
		l.warning = "Not shown: " + strings.Join(missing, ", ")
	}
	return l, nil
}

// The least the sliders go to, in percent.
const (
	minSize    = 5
	minOpacity = 10
)

// app is the state the window shows, in signals: the elements that show them
// change as they do. Only the main thread touches it.
type app struct {
	win *mygo.Window
	ctx *ui.Context

	phase     *ui.Signal[phase]
	problem   *ui.Signal[string]       // what went wrong last, or ""
	activity  *ui.Signal[string]       // what opening or exporting is doing
	progress  *ui.Signal[float64]      // of opening or exporting, negative when unknown
	items     *ui.Signal[[]*item]      // the videos to watermark
	video     *ui.Signal[*video.Video] // the one of them that the preview shows
	at        *ui.Signal[float64]      // the time to show of it, in seconds
	frame     *ui.Signal[*image.RGBA]  // its frame there, once read
	remaining *ui.Signal[string]       // the time an export still takes, or ""
	pending   *ui.Signal[[]string]     // files dropped before ffmpeg was there
	scanning  *ui.Signal[bool]         // whether folders are being read for videos

	kind                  *ui.Signal[int]
	text                  *ui.Signal[string]
	font                  *ui.Signal[string] // the name of one of fonts
	color                 *ui.Signal[s.Color]
	logo                  *ui.Signal[*logo]
	position              *ui.Signal[watermark.Position]
	size                  *ui.Signal[float64]
	opacity               *ui.Signal[float64]
	repeat                *ui.Signal[bool]
	angle, repeatAngle    *ui.Signal[float64] // of a single watermark, and of a repeated one
	limit                 *ui.Signal[string]  // the value of one of limits, or another number of megabytes
	ownLimit              *ui.Signal[bool]    // whether it is typed
	typedLimit            *ui.Signal[string]  // as it is typed, which may be no limit
	speed                 *ui.Signal[string]  // and of speeds
	shadow, outline       *ui.Signal[bool]    // around a text
	looks                 *ui.Signal[[]savedLook]
	lastLook              *ui.Signal[string]             // the name of the one used or saved last
	styleOpen, exportOpen *ui.Signal[bool]               // the folded controls
	asking                *ui.Signal[bool]               // for the watermark an export lacks
	source                ui.Element                     // the control that takes it
	undo                  func()                         // brings back what was taken away last, or nil
	edition               int                            // counts the changes that make another export of the videos
	folder                *ui.Signal[string]             // to save in, or "" for next to the originals
	lastFolder            *ui.Signal[string]             // the one chosen last
	mark                  *ui.Memo[*watermark.Watermark] // nil when there is none yet

	settingsPath string // where the settings are saved, or "" to not
	unsaved      bool   // the settings changed since

	ffmpeg string // its path, once found
	cancel context.CancelFunc
	jobs   sync.WaitGroup

	stopScan context.CancelFunc // of scanning

	inspecting bool            // the details of a video are being read
	seeking    bool            // a frame is being read
	shownAt    float64         // the time of the frame shown
	life       context.Context // until stop
	end        context.CancelFunc

	findFFmpeg func(ctx context.Context) (string, error) // "" when it is still to be downloaded
	getFFmpeg  func(ctx context.Context, progress func(float64)) (string, error)

	// What reaches the user outside the window. Run sets them; by default
	// they do nothing.
	play     func(sound)
	reveal   func(paths []string) error // in the file manager
	copyFile func(path string) error    // to the clipboard
	notify   func(title, body string)
	starting func()                 // an export starts
	showWork func(mygo.ProgressBar) // on the app's icon

	checkUpdate func()      // for a new version of the app
	askToStop   func() bool // the export under way
	quitAsked   bool        // askToStop waits for the answer
}

func newApp() *app {
	life, end := context.WithCancel(context.Background())
	return &app{
		life:        life,
		end:         end,
		phase:       ui.NewSignal(empty),
		problem:     ui.NewSignal(""),
		activity:    ui.NewSignal(""),
		progress:    ui.NewSignal(-1.0),
		items:       ui.NewSignalFunc[[]*item](nil, nil),
		video:       ui.NewSignal[*video.Video](nil),
		at:          ui.NewSignal(0.0),
		frame:       ui.NewSignal[*image.RGBA](nil),
		remaining:   ui.NewSignal(""),
		pending:     ui.NewSignalFunc[[]string](nil, nil),
		scanning:    ui.NewSignal(false),
		kind:        ui.NewSignal(textMark),
		text:        ui.NewSignal(""),
		font:        ui.NewSignal(watermark.Fonts[0].Name),
		color:       ui.NewSignal(s.Hex("#ffffff")),
		logo:        ui.NewSignal[*logo](nil),
		position:    ui.NewSignal(watermark.Preset(8)),
		size:        ui.NewSignal(25.0),
		opacity:     ui.NewSignal(70.0),
		repeat:      ui.NewSignal(false),
		angle:       ui.NewSignal(0.0),
		repeatAngle: ui.NewSignal(watermark.DefaultRepeatAngle),
		limit:       ui.NewSignal(""),
		ownLimit:    ui.NewSignal(false),
		typedLimit:  ui.NewSignal(""),
		speed:       ui.NewSignal(video.DefaultSpeed),
		shadow:      ui.NewSignal(true),
		outline:     ui.NewSignal(false),
		looks:       ui.NewSignalFunc[[]savedLook](nil, nil),
		lastLook:    ui.NewSignal(""),
		styleOpen:   ui.NewSignal(false),
		exportOpen:  ui.NewSignal(false),
		asking:      ui.NewSignal(false),
		folder:      ui.NewSignal(""),
		lastFolder:  ui.NewSignal(""),
		cancel:      func() {},
		stopScan:    func() {},
		play:        func(sound) {},
		reveal:      func([]string) error { return nil },
		copyFile:    func(string) error { return nil },
		notify:      func(string, string) {},
		starting:    func() {},
		showWork:    func(mygo.ProgressBar) {},
		checkUpdate: func() {},
		askToStop:   func() bool { return true },
		findFFmpeg: func(ctx context.Context) (string, error) {
			cache, err := mygo.App.Path(mygo.PathCache)
			if err != nil {
				return "", err
			}
			return ffmpeg.Find(ctx, cache), nil
		},
		getFFmpeg: func(ctx context.Context, progress func(float64)) (string, error) {
			cache, err := mygo.App.Path(mygo.PathCache)
			if err != nil {
				return "", err
			}
			return ffmpeg.Download(ctx, cache, progress)
		},
	}
}

func (a *app) placement() watermark.Placement {
	repeat := a.repeat.Get()
	return watermark.Placement{Position: a.position.Get(), Size: a.size.Get(), Opacity: a.opacity.Get(), Repeat: repeat, Angle: a.angleOf(repeat).Get()}
}

// peekPlacement is placement for where nothing follows its changes.
func (a *app) peekPlacement() watermark.Placement { return ui.Untrack(a.placement) }

// angleOf is the angle of a repeated watermark, or of a single one.
func (a *app) angleOf(repeat bool) *ui.Signal[float64] {
	if repeat {
		return a.repeatAngle
	}
	return a.angle
}

// start runs work on a goroutine, canceling what ran before. done runs on the
// main thread with its result, unless the work was canceled.
func (a *app) start[T any](work func(ctx context.Context) (T, error), done func(T, error)) {
	a.cancel()
	ctx, cancel := context.WithCancel(context.Background())
	a.cancel = cancel
	a.jobs.Go(func() {
		result, err := work(ctx)
		a.ctx.Post(func() {
			if ctx.Err() == nil {
				cancel()
				done(result, err)
			}
		})
	})
}

// stop cancels the work under way and waits for it to clean up.
func (a *app) stop() {
	a.cancel()
	a.end()
	a.jobs.Wait()
}

// onMain returns a function that runs fn on the main thread, from any goroutine,
// until ctx is canceled.
func (a *app) onMain(ctx context.Context, fn func(float64)) func(float64) {
	return func(p float64) {
		a.ctx.Post(func() {
			if ctx.Err() == nil {
				fn(p)
			}
		})
	}
}

// work is the progress to show on the app's icon: of exporting, or of the
// download of ffmpeg. Opening a video is over too soon to show.
func (a *app) work() mygo.ProgressBar {
	p, percent := a.phase.Get(), math.Round(100*a.progress.Get())
	switch {
	case p == exporting && percent < 0:
		return mygo.ProgressBar{State: mygo.ProgressIndeterminate}
	case p == exporting, p == opening && percent >= 0:
		return mygo.ProgressBar{State: mygo.ProgressNormal, Value: percent / 100}
	}
	return mygo.ProgressBar{}
}

func (a *app) busy() bool {
	p, scanning := a.phase.Get(), a.scanning.Get()
	return p == opening || p == exporting || scanning
}

func isImage(path string) bool { return ofType(path, watermark.ImageTypes) && !isFolder(path) }

// drop takes files dropped on the window: an image is the watermark, a folder
// has videos in it, anything else is a video.
func (a *app) drop(files []string) {
	if a.ffmpeg == "" {
		kept := a.pending.Peek()
		if slices.ContainsFunc(files, isImage) { // it replaces the one before, as ever
			kept = slices.DeleteFunc(slices.Clone(kept), isImage)
		}
		a.pending.Set(slices.Concat(kept, files))
		return
	}
	if a.busy() {
		return
	}
	a.problem.Set("")
	var logos, videos []string
	for _, path := range files {
		if isImage(path) {
			logos = append(logos, path)
		} else {
			videos = append(videos, path)
		}
	}
	openLogo := func() {
		if len(logos) > 0 {
			a.openLogo(logos[0])
		}
	}
	if slices.ContainsFunc(videos, isFolder) {
		a.addFrom(videos, openLogo)
		return
	}
	if len(videos) > 0 {
		a.add(videos)
	}
	openLogo()
}

func (a *app) openLogo(path string) {
	name := filepath.Base(path)
	data, err := os.ReadFile(path)
	if err != nil {
		a.fail("Could not open the image: " + err.Error())
		return
	}
	l, err := newLogo(name, data)
	if errors.Is(err, watermark.ErrTooLarge) {
		a.fail(fmt.Sprintf("“%s” is too large. Choose a smaller image.", name))
		return
	}
	if err != nil {
		a.fail(fmt.Sprintf("“%s” is not an image Instamark can read.", name))
		return
	}
	a.logo.Set(l)
	a.kind.Set(imageMark)
}

// choose asks for files with one of the extensions, and opens them.
func (a *app) choose(title, kind string, multiple bool, open func([]string), extensions ...string) {
	go func() {
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
			Parent:   a.win,
			Title:    title,
			Multiple: multiple,
			Filters:  []mygo.FileFilter{{Name: kind, Extensions: extensions}},
		})
		a.ctx.Post(func() {
			if err != nil {
				a.fail(err.Error())
			} else if len(paths) > 0 && !a.busy() {
				a.problem.Set("")
				open(paths)
			}
		})
	}()
}

func (a *app) chooseVideos() {
	a.choose("Choose videos", "Videos", true, a.drop, videoTypes...)
}

func (a *app) chooseLogo() {
	a.choose("Choose an image", "Images", false, func(paths []string) { a.openLogo(paths[0]) }, watermark.ImageTypes...)
}

// markRect is where the watermark is in the video shown, empty when there is
// none, or no single one.
func (a *app) markRect() image.Rectangle {
	if v := a.video.Peek(); v != nil && a.mark.Peek() != nil && !a.repeat.Peek() {
		return a.rectIn(v.Size)
	}
	return image.Rectangle{}
}

// onMark tells whether the point at of the video shown is on the watermark, or
// within slack of it.
func (a *app) onMark(at image.Point, slack float64) bool {
	if a.markRect().Empty() {
		return false
	}
	mark := a.mark.Peek()
	return a.peekPlacement().Holds(a.video.Peek().Size, mark.W, mark.H, at, slack)
}

// rectIn is where the watermark goes in a video of the size frame.
func (a *app) rectIn(frame image.Point) image.Rectangle {
	mark := a.mark.Peek()
	return a.peekPlacement().Place(frame, mark.W, mark.H)
}

var (
	fill   = s.Of(s.Width(s.Fill), s.Height(s.Fill))
	center = s.Of(s.Align(s.Center), s.Justify(s.Center))
	muted  = s.TextColor(s.Palette.TextMuted)
	small  = s.Of(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
	danger = s.Of(s.FontSize(13), s.TextColor(s.Palette.Danger))
	stage  = s.Of(s.Grow(1), s.Height(s.Fill), s.MinWidth(0), s.Gap(18), s.Padding(0, 28, 16), s.Background(s.Hex(stageColor)))
	panel  = s.Of(s.Width(280), s.Shrink(0), s.Height(s.Fill), s.Background(s.Palette.Background))
	quiet  = s.Of(s.Height(30), s.Shrink(0), s.BorderWidth(0), s.Background(s.Transparent))
	row    = s.Of(quiet, s.Height(44), s.Grow(1), s.Shrink(1), s.MinWidth(0), s.Padding(0, 6), s.Gap(10), s.Justify(s.Start), s.Checked(s.Background(s.Palette.SurfacePressed)))
)

var positions = [9]string{
	"Top left", "Top", "Top right",
	"Left", "Center", "Right",
	"Bottom left", "Bottom", "Bottom right",
}

// view makes the window's interface. It runs once, as the window opens.
func (a *app) view() {
	a.ctx = ui.Current()
	a.ctx.SetTheme(theme)
	a.mark = ui.NewMemo(func() *watermark.Watermark {
		if a.kind.Get() == textMark {
			return watermark.FromText(a.text.Get(), watermark.FontNamed(a.font.Get()), a.color.Get(), a.shadow.Get(), a.outline.Get())
		}
		if l := a.logo.Get(); l != nil {
			return l.mark
		}
		return nil
	})
	// A change after an export is the start of another one.
	type look struct {
		mark *watermark.Watermark
		watermark.Placement
		limit, speed, folder string
	}
	ui.Watch(func() look { return look{a.mark.Get(), a.placement(), a.limit.Get(), a.speed.Get(), a.folder.Get()} }, func(look, look) { a.changed() })

	a.watchSettings()
	a.shortcuts()
	ui.Watch(func() bool { return a.mark.Get() == nil }, func(bool, bool) { a.asking.Set(false) })
	ui.Watch(a.at.Get, func(float64, float64) { a.seek() })
	ui.Watch(a.work, func(now, _ mygo.ProgressBar) { a.showWork(now) })

	a.lookForFFmpeg()

	over := ui.NewSignal(false)
	ui.Box().Style(fill, s.Background(s.Hex(stageColor))).OnFileDrop(a.drop).OnFileDragOver(over.Set).Children(func() {
		// The editor stays as it is while the phase or the video changes.
		ui.DynamicOn(func() phase {
			switch p := a.phase.Get(); p {
			case empty, missing, opening:
				return p
			}
			return editing
		}, func(p phase) {
			switch p {
			case empty:
				a.emptyView(over)
			case missing:
				a.missingView()
			case opening:
				a.openingView()
			default:
				a.editor()
			}
		})
	})
}

const (
	fadeTime = 450 * time.Millisecond // of one view into the next
	patience = 250 * time.Millisecond // before the window says that it opens a video
)

// fading is how a view with an Enter comes in, after delay. Leaving, it stays
// under the next one until that is in, so that what both show does not blink.
func fading(delay time.Duration) s.Attr {
	return s.Of(ui.Animate(&ui.Transition{
		Opacity:      true,
		Animation:    ui.Animation{Duration: fadeTime, Ease: ui.EaseInOut, Delay: delay},
		ExitDelay:    fadeTime,
		ExitDuration: patience,
	}), s.Exit(s.Opacity(0)))
}

func (a *app) emptyView(over *ui.Signal[bool]) {
	ui.Column().Style(fill, fading(0), s.Padding(0, 28, 16), s.Gap(14), s.Background(s.Hex(stageColor))).Children(func() {
		titleBar(false, func() {})
		ui.Column().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0), center, s.Gap(16), s.Padding(24), s.Radius(18), s.BorderWidth(1), s.Background(s.Hex("#141417")),
			ui.Animate(&ui.Transition{Animation: ui.Snappy}), s.Dynamic(func() s.Attr {
				if over.Get() {
					return s.Of(s.BorderColor(s.Palette.Accent), s.Scale(1.008))
				}
				return s.BorderColor(s.Palette.Border)
			})).Children(func() {
			ui.Text("Drop videos here").Style(heading(34))
			ui.Text("Add a text or image watermark and save copies. Your originals stay as they are.").Style(muted, s.TextAlign(s.Center))
			ui.PrimaryButton("Choose Videos…").Tooltip(withKey("Choose videos", ui.Cmd, ui.KeyO)).OnClick(a.chooseVideos).Style(primary, s.Padding(0, 24))
			a.nextMark()
			a.problemText()
		})
		a.credit()
	})
}

// nextMark shows the watermark that the next videos get.
func (a *app) nextMark() {
	look := ui.NewMemo(func() *ui.Bitmap {
		m := a.mark.Get()
		if m == nil {
			return nil
		}
		frame := image.NewRGBA(image.Rect(0, 0, 400, 112))
		draw.Draw(frame, frame.Rect, image.NewUniform(color.RGBA{0x3a, 0x38, 0x40, 0xff}), image.Point{}, draw.Src)
		return ui.NewBitmap(m.Preview(frame, frame.Rect.Size(), watermark.Placement{Position: watermark.Preset(4), Size: 80, Opacity: a.opacity.Get()}))
	})
	ui.Column().Style(s.Align(s.Center), s.Gap(8), s.Margin(18, 0, 0)).Hidden(func() bool { return look.Get() == nil }).Children(func() {
		ui.Image(func() ui.ImageSource {
			if b := look.Get(); b != nil {
				return b
			}
			return nil
		}).Label("Your watermark").Style(s.Width(200), s.Height(56), s.Radius(8))
		ui.Text(func() string {
			if name := a.lookName(); name != "" {
				return "Your watermark: " + name
			}
			return "Your watermark"
		}).Style(small)
	})
}

func (a *app) openingView() {
	ui.Column().DragWindow().Style(fill, fading(patience), s.Enter(s.Opacity(0)), s.Padding(0, 28, 16), s.Background(s.Hex(stageColor))).Children(func() {
		titleBar(false, func() {})
		ui.Column().Style(s.Width(s.Fill), s.Grow(1), center, s.Gap(16)).Children(func() {
			ui.Text(a.activity)
			ui.ProgressBar(a.progress).Label(a.activity).Style(s.Width(280))
			a.pendingText()
			ui.Button("Cancel").OnClick(a.stopWork)
		})
	})
}

func (a *app) problemText(more ...s.Attr) {
	ui.Text(a.problem).Style(danger, s.Of(more...)).Hidden(func() bool { return a.problem.Get() == "" })
}

func (a *app) editor() {
	ui.Row().Style(fill, fading(0), s.Enter(s.Opacity(0)), s.Exit()).Children(func() {
		ui.Column().Style(stage).Children(func() {
			titleBar(false, func() {
				ui.Text(func() string {
					if v := a.video.Get(); v != nil {
						return filepath.Base(v.Path)
					}
					return ""
				}).Style(small, s.MaxLines(1), s.MinWidth(0))
			})
			a.screen()
			a.timeline()
			a.list()
			a.credit()
		})
		ui.Box().Style(s.Width(1), s.Height(s.Fill), s.Shrink(0), s.Background(s.Palette.Border))
		ui.Column().Style(panel).Children(func() {
			titleBar(true, func() {})
			ui.DynamicOn(func() bool { return a.phase.Get() == saved }, func(finished bool) {
				if finished {
					a.finishedView()
					return
				}
				// In a low window the controls scroll, and the buttons stay in view.
				ui.ScrollView().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0)).Children(func() {
					ui.Column().Style(s.Padding(0, 20, 16), s.Gap(16)).Disabled(a.busy).Children(a.controls)
				})
				ui.Column().Style(s.Padding(12, 20, 20), s.Gap(12)).Children(func() {
					a.problemText()
					ui.Dynamic(a.footer)
				})
			})
		})
	})
}

// draggable lets the pointer move the watermark in the preview el shows.
func (a *app) draggable(el ui.Element) {
	const slack = 8 // DIPs around a small watermark that take hold of it too
	over, dragging := ui.NewSignal(false), ui.NewSignal(false)
	var held image.Point // from the watermark's corner to the pointer
	el.OnPointer(func(e ui.PointerEvent) {
		// The frame is centered in the element, as large as fits.
		v, box := a.video.Peek(), el.Bounds()
		if v == nil {
			return
		}
		size := v.Size
		scale := min(float64(box.W)/float64(size.X), float64(box.H)/float64(size.Y))
		if scale <= 0 {
			return
		}
		at := image.Pt(
			int((float64(e.X)-float64(box.W)/2)/scale)+size.X/2,
			int((float64(e.Y)-float64(box.H)/2)/scale)+size.Y/2,
		)
		mark := a.markRect()
		over.Set(!a.busy() && a.onMark(at, slack/scale))
		switch e.Kind {
		case ui.PointerPress:
			if e.Button == 0 && over.Peek() {
				held = at.Sub(mark.Min)
				dragging.Set(true)
			}
		case ui.PointerMove:
			if dragging.Peek() {
				a.position.Set(watermark.Dragged(at.Sub(held), mark.Size(), size))
			}
		case ui.PointerRelease, ui.PointerCancel:
			dragging.Set(false)
		}
	}).Focusable().OnKey(func(e ui.KeyEvent) bool {
		by := map[ui.Key]image.Point{ui.KeyLeft: {X: -1}, ui.KeyRight: {X: 1}, ui.KeyUp: {Y: -1}, ui.KeyDown: {Y: 1}}[e.Key]
		mark := a.markRect()
		if by == (image.Point{}) || e.Mods&^ui.Shift != 0 || mark.Empty() || ui.Untrack(a.busy) {
			return false
		}
		size := a.video.Peek().Size
		step := max(2, max(size.X, size.Y)/400*2) // even, as a watermark's corner is
		if e.Mods == ui.Shift {
			step *= 10
		}
		a.position.Set(watermark.Dragged(mark.Min.Add(by.Mul(step)), mark.Size(), size))
		return true
	}).Style(s.Cursor(func() s.CursorShape {
		switch {
		case dragging.Get():
			return s.CursorGrabbing
		case over.Get():
			return s.CursorGrab
		}
		return s.CursorDefault
	}))
}

// fontPicker is a ui.Select whose options show in their own fonts.
func (a *app) fontPicker() {
	face := func(f watermark.Font) s.Attr {
		if f.System() {
			return s.Of()
		}
		return s.Of(s.Font(f.Name), s.FontWeight(f.Weight))
	}
	sel := ui.SelectBase(a.font)
	sel.Trigger.Label("Font").Style(s.Width(s.Fill), s.Height(30), s.Padding(0, 10), s.Gap(8),
		s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Radius(theme.Radius),
		s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Background(s.Palette.Surface)).Children(func() {
		ui.DynamicOn(a.font.Get, func(name string) {
			ui.Text(name).Style(s.SingleLine(true), s.MinWidth(0), face(watermark.FontNamed(name)))
		})
		ui.Box().Style(s.Width(10), s.Height(10), s.Shrink(0)).Draw(drawArrow)
	})
	sel.Popup(func(panel ui.Element) {
		panel.Style(s.Padding(4), s.Radius(8), s.MinWidth(200), s.Overflow(s.Scroll),
			s.Background(s.Palette.Background), s.BorderWidth(1), s.BorderColor(s.Palette.Border),
			s.Shadow(s.BoxShadow{Y: 6, Blur: 20, Color: s.RGBA(0, 0, 0, 0.16)}))
		for _, f := range watermark.Fonts {
			sel.Item(f.Name).Label(f.Name).Style(s.Direction(s.Horizontal), s.Align(s.Center), s.Padding(0, 10), s.Height(30), s.Shrink(0), s.Radius(5),
				s.Checked(s.Background(s.Palette.SurfacePressed)),
				s.Focused(s.Background(s.Palette.Accent), s.TextColor(s.Palette.AccentText))).Children(func() {
				ui.Text(f.Name).Style(s.FontSize(16), face(f))
			})
		}
	})
}

// menu is a row with a name and a drop-down of choices.
func menu(name string, value *ui.Signal[string], choices []choice, tip string) {
	var values []string
	names := map[string]string{}
	for _, c := range choices {
		values = append(values, c.value)
		names[c.value] = c.name
	}
	ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
		ui.Text(name).Style(small, s.Width(54), s.Shrink(0))
		ui.SelectNamed(value, values, func(v string) string { return names[v] }).Label(name).Tooltip(tip).Style(s.Grow(1), s.MinWidth(0))
	})
}

func (a *app) footer() {
	if a.scanning.Get() {
		ui.Column().Style(s.Gap(10)).Children(func() {
			ui.Text(a.activity).Style(small)
			ui.ProgressBar(a.progress).Label("Looking for videos")
			ui.Button("Cancel").OnClick(a.endScan)
		})
		return
	}
	switch a.phase.Get() {
	case exporting:
		ui.Column().Style(s.Gap(10)).Children(func() {
			ui.Text(func() string {
				if left := a.remaining.Get(); left != "" {
					return a.activity.Get() + " · " + left
				}
				return a.activity.Get() + "…"
			}).Style(small)
			ui.ProgressBar(a.progress).Label("Adding watermark")
			ui.Button("Cancel").OnClick(a.stopWork)
		})
	default:
		ui.PrimaryButton(func() string {
			if n := a.left(); n > 1 {
				return fmt.Sprintf("Add Watermark to %d Videos", n)
			}
			return "Add Watermark"
		}).Tooltip(withKey("Save copies with the watermark", ui.Cmd, ui.KeyEnter)).
			Disabled(func() bool { return a.left() == 0 }).OnClick(a.export).Style(primary)
	}
}

// finishedView takes the place of the controls once the videos are saved.
func (a *app) finishedView() {
	ui.Column().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0), s.Justify(s.Center), s.Gap(10), s.Padding(20)).Children(func() {
		out, bad := a.exported(), ui.Untrack(a.left)
		title, detail := fmt.Sprintf("%d videos saved", len(out)), ui.Untrack(a.where)
		switch {
		case bad > 0:
			title = fmt.Sprintf("%d of %d videos saved", len(out), len(out)+bad)
		case len(out) == 1:
			title, detail = "Video saved", filepath.Base(out[0])
		}
		ui.Column().Style(s.Align(s.Center), s.Gap(8), s.Margin(0, 0, 14)).Children(func() {
			if bad == 0 {
				tick()
			}
			ui.Text(title).Style(heading(18), s.TextAlign(s.Center))
			ui.Text(detail).Style(small, s.TextAlign(s.Center))
			ui.Text(a.problem).Style(danger, s.TextAlign(s.Center)).Hidden(func() bool { return a.problem.Get() == "" })
		})
		ui.PrimaryButton(revealLabel()).OnClick(func() { a.revealAll(a.exported()...) }).Style(primary)
		if len(out) == 1 {
			a.copyButton(out[0])
		}
		if bad > 0 {
			ui.Button("Try Failed Again").OnClick(a.export).Style(s.Height(34))
		}
		ui.Button("New Videos").OnClick(a.reset).Style(s.Height(34))
		ui.Link("Change watermark", "").OnClick(a.changed).Style(s.FontSize(12), s.AlignSelf(s.Center), s.Margin(6, 0, 0))
	})
}
