package main

import (
	"context"
	"errors"
	"fmt"
	"image"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

type phase int

const (
	empty phase = iota // no video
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
	mark    *watermark
	warning string
}

func newLogo(name string, data []byte) (*logo, error) {
	mark, err := pictureWatermark(data)
	if errors.Is(err, image.ErrFormat) {
		mark, err = svgWatermark(data)
	}
	if err != nil {
		return nil, err
	}
	l := &logo{name: name, data: data, mark: mark}
	if mark.svg == nil {
		return l, nil
	}
	if missing := mark.svg.Unsupported(); len(missing) > 0 {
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
	problem   *ui.Signal[string]      // what went wrong last, or ""
	activity  *ui.Signal[string]      // what opening or exporting is doing
	progress  *ui.Signal[float64]     // of opening or exporting, negative when unknown
	items     *ui.Signal[[]*item]     // the videos to watermark
	video     *ui.Signal[*video]      // the one of them that the preview shows
	at        *ui.Signal[float64]     // the time to show of it, in seconds
	frame     *ui.Signal[*image.RGBA] // its frame there, once read
	remaining *ui.Signal[string]      // the time an export still takes, or ""
	retry     *ui.Signal[bool]        // whether ffmpeg is still to be found

	kind       *ui.Signal[int]
	text       *ui.Signal[string]
	font       *ui.Signal[string] // the name of one of fonts
	color      *ui.Signal[s.Color]
	logo       *ui.Signal[*logo]
	position   *ui.Signal[position]
	size       *ui.Signal[float64]
	opacity    *ui.Signal[float64]
	repeat     *ui.Signal[bool]
	limit      *ui.Signal[string] // the value of one of limits
	speed      *ui.Signal[string] // and of speeds
	shadow     *ui.Signal[bool]   // under a text
	looks      *ui.Signal[[]savedLook]
	lastLook   *ui.Signal[string]   // the name of the one used or saved last
	folder     *ui.Signal[string]   // to save in, or "" for next to the originals
	lastFolder *ui.Signal[string]   // the one chosen last
	mark       *ui.Memo[*watermark] // nil when there is none yet

	settingsPath string // where the settings are saved, or "" to not
	unsaved      bool   // the settings changed since

	ffmpeg string // its path, once found
	cancel context.CancelFunc
	jobs   sync.WaitGroup

	inspecting bool            // the details of a video are being read
	seeking    bool            // a frame is being read
	shownAt    float64         // the time of the frame shown
	life       context.Context // until stop
	end        context.CancelFunc

	findFFmpeg func(ctx context.Context, progress func(float64)) (string, error)

	// What reaches the user outside the window. main sets them; by default
	// they do nothing.
	play     func(sound)
	reveal   func(paths []string) error // in the file manager
	notify   func(title, body string)
	starting func()                 // an export starts
	showWork func(mygo.ProgressBar) // on the app's icon
}

func newApp() *app {
	life, end := context.WithCancel(context.Background())
	return &app{
		life:       life,
		end:        end,
		phase:      ui.NewSignal(empty),
		problem:    ui.NewSignal(""),
		activity:   ui.NewSignal(""),
		progress:   ui.NewSignal(-1.0),
		items:      ui.NewSignalFunc[[]*item](nil, nil),
		video:      ui.NewSignal[*video](nil),
		at:         ui.NewSignal(0.0),
		frame:      ui.NewSignal[*image.RGBA](nil),
		remaining:  ui.NewSignal(""),
		retry:      ui.NewSignal(false),
		kind:       ui.NewSignal(textMark),
		text:       ui.NewSignal(""),
		font:       ui.NewSignal(fonts[0].name),
		color:      ui.NewSignal(s.Hex("#ffffff")),
		logo:       ui.NewSignal[*logo](nil),
		position:   ui.NewSignal(preset(8)),
		size:       ui.NewSignal(25.0),
		opacity:    ui.NewSignal(70.0),
		repeat:     ui.NewSignal(false),
		limit:      ui.NewSignal(""),
		speed:      ui.NewSignal(defaultSpeed),
		shadow:     ui.NewSignal(true),
		looks:      ui.NewSignalFunc[[]savedLook](nil, nil),
		lastLook:   ui.NewSignal(""),
		folder:     ui.NewSignal(""),
		lastFolder: ui.NewSignal(""),
		cancel:     func() {},
		play:       func(sound) {},
		reveal:     func([]string) error { return nil },
		notify:     func(string, string) {},
		starting:   func() {},
		showWork:   func(mygo.ProgressBar) {},
		findFFmpeg: func(ctx context.Context, progress func(float64)) (string, error) {
			cache, err := mygo.App.Path(mygo.PathCache)
			if err != nil {
				return "", err
			}
			return findFFmpeg(ctx, installedFFmpeg(), cache, progress)
		},
	}
}

func (a *app) placement() placement {
	return placement{a.position.Get(), a.size.Get(), a.opacity.Get(), a.repeat.Get()}
}

// peekPlacement is placement for where nothing follows its changes.
func (a *app) peekPlacement() placement {
	return placement{a.position.Peek(), a.size.Peek(), a.opacity.Peek(), a.repeat.Peek()}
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
	p := a.phase.Get()
	return p == opening || p == exporting
}

// drop takes files dropped on the window: an image is the watermark, anything
// else a video.
func (a *app) drop(files []string) {
	if a.busy() {
		return
	}
	a.problem.Set("")
	var logos, videos []string
	for _, path := range files {
		if slices.Contains(logoTypes, strings.TrimPrefix(strings.ToLower(filepath.Ext(path)), ".")) {
			logos = append(logos, path)
		} else {
			videos = append(videos, path)
		}
	}
	if len(videos) > 0 {
		a.add(videos)
	}
	if len(logos) > 0 {
		a.openLogo(logos[0])
	}
}

func (a *app) openLogo(path string) {
	name := filepath.Base(path)
	data, err := os.ReadFile(path)
	if err != nil {
		a.fail("Could not open the image: " + err.Error())
		return
	}
	l, err := newLogo(name, data)
	if errors.Is(err, errPictureTooLarge) {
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
	a.choose("Choose videos", "Videos", true, a.add, "mp4", "mov", "m4v", "mkv", "webm", "avi", "mpg", "mpeg", "ts", "mts", "wmv", "flv", "3gp")
}

func (a *app) chooseLogo() {
	a.choose("Choose an image", "Images", false, func(paths []string) { a.openLogo(paths[0]) }, logoTypes...)
}

// markRect is where the watermark is in the video shown, empty when there is
// none, or no single one.
func (a *app) markRect() image.Rectangle {
	if v := a.video.Peek(); v != nil && a.mark.Peek() != nil && !a.repeat.Peek() {
		return a.rectIn(v.size)
	}
	return image.Rectangle{}
}

// rectIn is where the watermark goes in a video of the size frame.
func (a *app) rectIn(frame image.Point) image.Rectangle {
	mark := a.mark.Peek()
	return a.peekPlacement().place(frame, mark.w, mark.h)
}

var (
	fill    = s.Of(s.Width(s.Fill), s.Height(s.Fill))
	center  = s.Of(s.Align(s.Center), s.Justify(s.Center))
	heading = s.Of(s.FontSize(22), s.FontWeight(s.Bold))
	muted   = s.TextColor(s.Palette.TextMuted)
	small   = s.Of(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
	danger  = s.Of(s.FontSize(13), s.TextColor(s.Palette.Danger))
	zone    = s.Of(fill, center, s.Gap(14), s.Padding(24), s.Radius(14), s.BorderWidth(2), s.BorderStyle(s.Dashed), s.BorderColor(s.Palette.Border))
	stage   = s.Of(s.Grow(1), s.Height(s.Fill), s.MinWidth(0), s.Gap(16), s.Padding(20), s.Background(s.Palette.Surface))
	panel   = s.Of(s.Width(280), s.Shrink(0), s.Height(s.Fill))
	cell    = s.Of(s.Grow(1), s.Height(30), s.Padding(0), center)
	quiet   = s.Of(s.Height(30), s.Shrink(0), s.BorderWidth(0), s.Background(s.Transparent))
	row     = s.Of(quiet, s.Height(44), s.Grow(1), s.Shrink(1), s.MinWidth(0), s.Padding(0, 6), s.Gap(10), s.Justify(s.Start), s.Checked(s.Background(s.Palette.SurfacePressed)))
	chosen  = s.Checked(s.Background(s.Palette.Accent), s.TextColor(s.Palette.AccentText))
)

var positions = [9]string{
	"Top left", "Top", "Top right",
	"Left", "Center", "Right",
	"Bottom left", "Bottom", "Bottom right",
}

// view makes the window's interface. It runs once, as the window opens.
func (a *app) view() {
	a.ctx = ui.Current()
	a.mark = ui.NewMemo(func() *watermark {
		if a.kind.Get() == textMark {
			return textWatermark(a.text.Get(), fontNamed(a.font.Get()), a.color.Get(), a.shadow.Get())
		}
		if l := a.logo.Get(); l != nil {
			return l.mark
		}
		return nil
	})
	// A change after an export is the start of another one.
	type look struct {
		mark *watermark
		placement
		limit, speed, folder string
	}
	ui.Watch(func() look { return look{a.mark.Get(), a.placement(), a.limit.Get(), a.speed.Get(), a.folder.Get()} }, func(look, look) { a.changed() })

	a.watchSettings()
	ui.Watch(a.at.Get, func(float64, float64) { a.seek() })
	ui.Watch(a.work, func(now, _ mygo.ProgressBar) { a.showWork(now) })

	over := ui.NewSignal(false)
	ui.Box().Style(fill, s.Background(func() s.Color {
		if over.Get() && !a.busy() {
			return s.Palette.SurfaceHover
		}
		return s.Palette.Background
	})).OnFileDrop(a.drop).OnFileDragOver(over.Set).Children(func() {
		// The editor stays as it is while the phase or the video changes.
		ui.DynamicOn(func() phase {
			switch p := a.phase.Get(); p {
			case empty, opening:
				return p
			}
			return editing
		}, func(p phase) {
			switch p {
			case empty:
				a.emptyView()
			case opening:
				a.openingView()
			default:
				a.editor()
			}
		})
	})
}

func (a *app) emptyView() {
	ui.Column().Style(fill, s.Padding(24, 20, 16), s.Gap(14)).Children(func() {
		ui.Column().Style(zone, s.Height(s.Auto), s.Grow(1), s.MinHeight(0)).Children(func() {
			ui.Text("Drop videos here").Style(heading)
			ui.Text("Add a text or image watermark and save copies. Your originals stay as they are.").Style(muted, s.TextAlign(s.Center))
			ui.PrimaryButton("Choose Videos…").OnClick(a.chooseVideos)
			ui.Text(func() string {
				if l := a.logo.Get(); l != nil {
					return "Watermark: " + l.name
				}
				return ""
			}).Style(small).Hidden(func() bool { return a.logo.Get() == nil })
			a.problemText()
			ui.Button("Try Again").OnClick(func() { a.show(a.items.Peek()[0]) }).
				Hidden(func() bool { return !a.retry.Get() })
		})
		credit()
	})
}

func (a *app) openingView() {
	ui.Column().Style(fill, center, s.Gap(16)).Children(func() {
		ui.Text(a.activity)
		ui.ProgressBar(a.progress).Label("Opening").Style(s.Width(280))
		ui.Button("Cancel").OnClick(a.stopWork)
	})
}

func (a *app) problemText() {
	ui.Text(a.problem).Style(danger).Hidden(func() bool { return a.problem.Get() == "" })
}

func (a *app) editor() {
	preview := ui.NewMemo(func() ui.ImageSource {
		v := a.video.Get()
		if v == nil {
			return nil
		}
		return ui.NewBitmap(a.mark.Get().preview(a.frame.Get(), v.size, a.placement()))
	})
	ui.Row().Style(fill).Children(func() {
		ui.Column().Style(stage).Children(func() {
			a.draggable(ui.Image(preview).Label("Preview").Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0)))
			a.timeline()
			a.list()
			credit()
		})
		ui.Column().Style(panel).Children(func() {
			// In a low window the controls scroll, and the buttons stay in view.
			ui.ScrollView().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0)).Children(func() {
				ui.Column().Style(s.Padding(20), s.Gap(18)).Disabled(a.busy).Children(a.controls)
			})
			ui.Column().Style(s.Padding(12, 20, 20), s.Gap(12)).Children(func() {
				a.problemText()
				ui.Dynamic(a.footer)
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
		size := v.size
		scale := min(float64(box.W)/float64(size.X), float64(box.H)/float64(size.Y))
		if scale <= 0 {
			return
		}
		at := image.Pt(
			int((float64(e.X)-float64(box.W)/2)/scale)+size.X/2,
			int((float64(e.Y)-float64(box.H)/2)/scale)+size.Y/2,
		)
		mark := a.markRect()
		over.Set(!mark.Empty() && !a.busy() && at.In(mark.Inset(-int(slack/scale))))
		switch e.Kind {
		case ui.PointerPress:
			if e.Button == 0 && over.Peek() {
				held = at.Sub(mark.Min)
				dragging.Set(true)
			}
		case ui.PointerMove:
			if dragging.Peek() {
				a.position.Set(dragged(at.Sub(held), mark.Size(), size))
			}
		case ui.PointerRelease, ui.PointerCancel:
			dragging.Set(false)
		}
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

func (a *app) controls() {
	a.savedLooks()
	ui.Segmented(a.kind, "Text", "Image").FillEqually().Label("Watermark type")
	ui.Dynamic(func() {
		if a.kind.Get() == textMark {
			ui.Column().Style(s.Gap(8)).Children(func() {
				ui.TextInput(a.text).Placeholder("Your watermark").Label("Watermark text").AutoFocus()
				ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
					a.fontPicker()
					ui.ColorWell(a.color).Label("Text color")
				})
				ui.Checkbox(a.shadow, "Shadow, to stand out on any video")
			})
			return
		}
		ui.Column().Style(s.Gap(6)).Children(func() {
			ui.Button(func() string {
				if l := a.logo.Get(); l != nil {
					return l.name
				}
				return "Choose Image…"
			}).OnClick(a.chooseLogo)
			ui.Text(func() string {
				if l := a.logo.Get(); l != nil {
					return l.warning
				}
				return "SVG, PNG, JPG or BMP. You can also drop one on the window."
			}).Style(small).Hidden(func() bool { l := a.logo.Get(); return l != nil && l.warning == "" })
		})
	})
	ui.Checkbox(a.repeat, "Repeat across the video")
	ui.Column().Style(s.Gap(6)).Disabled(a.repeat).Children(func() {
		ui.Text("Position (or drag it on the video)").Style(small)
		for row := range 3 {
			ui.Row().Style(s.Gap(6)).Children(func() {
				for col := range 3 {
					i := row*3 + col
					ui.Button("").Label(positions[i]).Tooltip(positions[i]).
						Checked(func() bool { return a.position.Get() == preset(i) }).
						OnClick(func() { a.position.Set(preset(i)) }).
						Style(cell, chosen).
						Children(func() { ui.Text("•") })
				}
			})
		}
	})
	slider("Size", a.size, minSize)
	slider("Opacity", a.opacity, minOpacity)
	ui.Column().Style(s.Gap(8)).Children(func() {
		menu("File size", a.limit, limits, "Smaller files are for sharing, on Discord or WhatsApp for example. The picture shrinks as far as it must to stay sharp.")
		menu("Speed", a.speed, speeds, "Taking more time over a video makes it look better at the same file size. The video chip is quickest, but its files are larger. Without one, and for a limited file size, the processor does the work.")
		a.saveTo()
	})
}

// fontPicker is a ui.Select whose options show in their own fonts.
func (a *app) fontPicker() {
	face := func(f font) s.Attr {
		if f.file == "" {
			return s.Of()
		}
		return s.Of(s.Font(f.name), s.FontWeight(f.weight))
	}
	sel := ui.SelectBase(a.font)
	sel.Trigger.Label("Font").Style(s.Grow(1), s.MinWidth(0), s.Height(30), s.Padding(0, 10), s.Gap(8),
		s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Radius(6),
		s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Background(s.Palette.Surface)).Children(func() {
		ui.DynamicOn(a.font.Get, func(name string) {
			ui.Text(name).Style(s.SingleLine(true), s.MinWidth(0), face(fontNamed(name)))
		})
		ui.Box().Style(s.Width(10), s.Height(10), s.Shrink(0)).Draw(func(p *ui.Painter, r ui.Rect) { // ui.Select's arrow
			var arrow ui.Path
			arrow.MoveTo(r.X+r.W*0.1, r.Y+r.H*0.3).LineTo(r.X+r.W*0.5, r.Y+r.H*0.7).LineTo(r.X+r.W*0.9, r.Y+r.H*0.3)
			p.StrokePath(&arrow, 1.5, s.Palette.TextMuted)
		})
	})
	sel.Popup(func(panel ui.Element) {
		panel.Style(s.Padding(4), s.Radius(8), s.MinWidth(200), s.Overflow(s.Scroll),
			s.Background(s.Palette.Background), s.BorderWidth(1), s.BorderColor(s.Palette.Border),
			s.Shadow(s.BoxShadow{Y: 6, Blur: 20, Color: s.RGBA(0, 0, 0, 0.16)}))
		for _, f := range fonts {
			sel.Item(f.name).Label(f.name).Style(s.Direction(s.Horizontal), s.Align(s.Center), s.Padding(0, 10), s.Height(30), s.Shrink(0), s.Radius(5),
				s.Checked(s.Background(s.Palette.SurfacePressed)),
				s.Focused(s.Background(s.Palette.Accent), s.TextColor(s.Palette.AccentText))).Children(func() {
				ui.Text(f.name).Style(s.FontSize(16), face(f))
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

func slider(name string, value *ui.Signal[float64], lo float64) {
	ui.Column().Style(s.Gap(6)).Children(func() {
		ui.Row().Style(s.Justify(s.SpaceBetween)).Children(func() {
			ui.Text(name).Style(small)
			ui.Textf("%.0f%%", value).Style(small)
		})
		ui.Slider(value, lo, 100).Label(name)
	})
}

func (a *app) footer() {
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
	case saved:
		ui.Column().Style(s.Gap(10)).Children(func() {
			out, bad := a.exported(), a.left()
			title, detail := fmt.Sprintf("%d videos saved", len(out)), a.where()
			switch {
			case bad > 0:
				title = fmt.Sprintf("%d of %d videos saved", len(out), len(out)+bad)
			case len(out) == 1:
				title, detail = "Video saved", filepath.Base(out[0])
			}
			ui.Text(title).Style(s.FontWeight(s.Bold))
			ui.Text(detail).Style(small)
			ui.PrimaryButton(revealLabel()).OnClick(func() { a.revealAll(a.exported()...) })
			if bad > 0 {
				ui.Button("Try Failed Again").OnClick(a.export)
			}
			ui.Button("New Videos").OnClick(a.reset)
		})
	default:
		ui.Column().Style(s.Gap(10)).Children(func() {
			ui.PrimaryButton(func() string {
				if n := a.left(); n > 1 {
					return fmt.Sprintf("Add Watermark to %d Videos", n)
				}
				return "Add Watermark"
			}).Disabled(func() bool { return a.mark.Get() == nil || a.left() == 0 }).OnClick(a.export)
		})
	}
}
