package main

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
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
	textMark = iota // the indexes of the Text and SVG segments
	svgMark
)

// logo is an SVG file chosen as the watermark.
type logo struct {
	name    string
	mark    *watermark
	warning string
}

// app is the state the window shows, in signals: the elements that show them
// change as they do. Only the main thread touches it.
type app struct {
	win *mygo.Window
	ctx *ui.Context

	phase    *ui.Signal[phase]
	problem  *ui.Signal[string]  // what went wrong last, or ""
	activity *ui.Signal[string]  // what opening is doing
	progress *ui.Signal[float64] // of opening or exporting, negative when unknown
	video    *ui.Signal[*video]
	saved    *ui.Signal[string] // the exported file
	retry    *ui.Signal[string] // a video that did not open

	kind     *ui.Signal[int]
	text     *ui.Signal[string]
	color    *ui.Signal[s.Color]
	logo     *ui.Signal[*logo]
	position *ui.Signal[int]
	size     *ui.Signal[float64]
	opacity  *ui.Signal[float64]
	mark     *ui.Memo[*watermark] // nil when there is none yet

	ffmpeg string // its path, once found
	cancel context.CancelFunc
	jobs   sync.WaitGroup

	findFFmpeg func(ctx context.Context, progress func(float64)) (string, error)
}

func newApp() *app {
	return &app{
		phase:    ui.NewSignal(empty),
		problem:  ui.NewSignal(""),
		activity: ui.NewSignal(""),
		progress: ui.NewSignal(-1.0),
		video:    ui.NewSignal[*video](nil),
		saved:    ui.NewSignal(""),
		retry:    ui.NewSignal(""),
		kind:     ui.NewSignal(textMark),
		text:     ui.NewSignal(""),
		color:    ui.NewSignal(s.Hex("#ffffff")),
		logo:     ui.NewSignal[*logo](nil),
		position: ui.NewSignal(8),
		size:     ui.NewSignal(25.0),
		opacity:  ui.NewSignal(70.0),
		cancel:   func() {},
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
	return placement{a.position.Get(), a.size.Get(), a.opacity.Get()}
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
	a.jobs.Wait()
}

// report sets the progress shown, from any goroutine.
func (a *app) report(ctx context.Context) func(float64) {
	return func(p float64) {
		a.ctx.Post(func() {
			if ctx.Err() == nil {
				a.progress.Set(p)
			}
		})
	}
}

func (a *app) busy() bool {
	p := a.phase.Get()
	return p == opening || p == exporting
}

// drop takes files dropped on the window: an SVG is the watermark, anything
// else the video.
func (a *app) drop(files []string) {
	if a.busy() {
		return
	}
	a.problem.Set("")
	for _, path := range files {
		if strings.EqualFold(filepath.Ext(path), ".svg") {
			a.openLogo(path)
			break
		}
	}
	for _, path := range files {
		if !strings.EqualFold(filepath.Ext(path), ".svg") {
			a.openVideo(path)
			break
		}
	}
}

func (a *app) openVideo(path string) {
	a.problem.Set("")
	a.retry.Set("")
	a.phase.Set(opening)
	a.activity.Set("Opening video…")
	a.progress.Set(-1)
	known := a.ffmpeg
	type opened struct {
		ffmpeg string
		video  *video
	}
	a.start(func(ctx context.Context) (o opened, err error) {
		o.ffmpeg = known
		if known == "" {
			report := a.report(ctx)
			o.ffmpeg, err = a.findFFmpeg(ctx, func(p float64) {
				a.ctx.Post(func() {
					if ctx.Err() == nil {
						a.activity.Set("Downloading ffmpeg, needed only once…")
					}
				})
				report(p)
			})
			if err != nil {
				return o, err
			}
		}
		o.video, err = openVideo(ctx, o.ffmpeg, path)
		return o, err
	}, func(o opened, err error) {
		a.ffmpeg = o.ffmpeg
		if err != nil {
			a.problem.Set(err.Error())
			if o.ffmpeg == "" {
				a.retry.Set(path)
			}
			a.leave()
			return
		}
		a.video.Set(o.video)
		a.phase.Set(editing)
	})
}

// leave goes back to where the user was before opening or exporting.
func (a *app) leave() {
	if a.video.Peek() == nil {
		a.phase.Set(empty)
	} else {
		a.phase.Set(editing)
	}
}

func (a *app) stopWork() {
	a.cancel()
	a.leave()
}

func (a *app) openLogo(path string) {
	name := filepath.Base(path)
	data, err := os.ReadFile(path)
	if err != nil {
		a.problem.Set("Could not open the SVG: " + err.Error())
		return
	}
	mark, err := svgWatermark(data)
	if err != nil {
		a.problem.Set(fmt.Sprintf("“%s” is not an SVG Instamark can read.", name))
		return
	}
	l := &logo{name: name, mark: mark}
	if missing := mark.svg.Unsupported(); len(missing) > 0 {
		l.warning = "Not shown: " + strings.Join(missing, ", ")
	}
	a.problem.Set("")
	a.logo.Set(l)
	a.kind.Set(svgMark)
}

// choose asks for a file with one of the extensions, and opens it.
func (a *app) choose(title, kind string, open func(string), extensions ...string) {
	go func() {
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
			Parent:  a.win,
			Title:   title,
			Filters: []mygo.FileFilter{{Name: kind, Extensions: extensions}},
		})
		a.ctx.Post(func() {
			if err != nil {
				a.problem.Set(err.Error())
			} else if len(paths) > 0 && !a.busy() {
				open(paths[0])
			}
		})
	}()
}

func (a *app) chooseVideo() {
	a.choose("Choose a video", "Videos", a.openVideo, "mp4", "mov", "m4v", "mkv", "webm", "avi", "mpg", "mpeg", "ts", "mts", "wmv", "flv", "3gp")
}

func (a *app) chooseLogo() { a.choose("Choose an SVG", "SVG images", a.openLogo, "svg") }

func (a *app) export() {
	v, mark, p := a.video.Peek(), a.mark.Peek(), placement{a.position.Peek(), a.size.Peek(), a.opacity.Peek()}
	if v == nil || mark == nil {
		return
	}
	r := p.place(v.size, mark.w, mark.h)
	img := mark.draw(r.Size(), p.opacity)
	ffmpeg := a.ffmpeg
	a.problem.Set("")
	a.progress.Set(-1)
	a.phase.Set(exporting)
	a.start(func(ctx context.Context) (string, error) {
		return v.export(ctx, ffmpeg, img, r.Min, a.report(ctx))
	}, func(path string, err error) {
		if err != nil {
			a.problem.Set(err.Error())
			a.phase.Set(editing)
			return
		}
		a.saved.Set(path)
		a.phase.Set(saved)
	})
}

func (a *app) reset() {
	a.problem.Set("")
	a.video.Set(nil)
	a.phase.Set(empty)
}

var (
	fill    = s.Of(s.Width(s.Fill), s.Height(s.Fill))
	center  = s.Of(s.Align(s.Center), s.Justify(s.Center))
	heading = s.Of(s.FontSize(22), s.FontWeight(s.Bold))
	muted   = s.TextColor(s.Palette.TextMuted)
	small   = s.Of(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
	danger  = s.Of(s.FontSize(13), s.TextColor(s.Palette.Danger))
	zone    = s.Of(fill, center, s.Gap(14), s.Padding(24), s.Radius(14), s.BorderWidth(2), s.BorderStyle(s.Dashed), s.BorderColor(s.Palette.Border))
	stage   = s.Of(s.Grow(1), s.Height(s.Fill), s.MinWidth(0), center, s.Padding(20), s.Background(s.Palette.Surface))
	panel   = s.Of(s.Width(280), s.Shrink(0), s.Height(s.Fill), s.Padding(20), s.Gap(18))
	cell    = s.Of(s.Grow(1), s.Height(30), s.Padding(0), center)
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
			return textWatermark(a.text.Get(), a.color.Get())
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
	}
	ui.Watch(func() look { return look{a.mark.Get(), a.placement()} }, func(look, look) {
		if a.phase.Peek() == saved {
			a.phase.Set(editing)
		}
	})

	over := ui.NewSignal(false)
	ui.Box().Style(fill, s.Background(func() s.Color {
		if over.Get() && !a.busy() {
			return s.Palette.SurfaceHover
		}
		return s.Palette.Background
	})).OnFileDrop(a.drop).OnFileDragOver(over.Set).Children(func() {
		ui.Dynamic(func() {
			switch p := a.phase.Get(); {
			case p == opening:
				a.openingView()
			case a.video.Get() == nil:
				a.emptyView()
			default:
				a.editor()
			}
		})
	})
}

func (a *app) emptyView() {
	ui.Column().Style(fill, s.Padding(24)).Children(func() {
		ui.Column().Style(zone).Children(func() {
			ui.Text("Drop a video here").Style(heading)
			ui.Text("Add a text or SVG watermark and save a copy. Your original stays as it is.").Style(muted, s.TextAlign(s.Center))
			ui.PrimaryButton("Choose Video…").OnClick(a.chooseVideo)
			ui.Text(func() string {
				if l := a.logo.Get(); l != nil {
					return "Watermark: " + l.name
				}
				return ""
			}).Style(small).Hidden(func() bool { return a.logo.Get() == nil })
			a.problemText()
			ui.Button("Try Again").OnClick(func() { a.openVideo(a.retry.Peek()) }).
				Hidden(func() bool { return a.retry.Get() == "" })
		})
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
	v := a.video.Peek()
	preview := ui.NewMemo(func() ui.ImageSource {
		return ui.NewBitmap(a.mark.Get().preview(v.frame, v.size, a.placement()))
	})
	ui.Row().Style(fill).Children(func() {
		ui.Box().Style(stage).Children(func() {
			ui.Image(preview).Label("Preview").Style(fill)
		})
		ui.Column().Style(panel).Children(func() {
			ui.Column().Style(s.Gap(18)).Disabled(a.busy).Children(a.controls)
			ui.Spacer()
			a.problemText()
			ui.Dynamic(a.footer)
		})
	})
}

func (a *app) controls() {
	ui.Segmented(a.kind, "Text", "SVG").FillEqually().Label("Watermark type")
	ui.Dynamic(func() {
		if a.kind.Get() == textMark {
			ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
				ui.TextInput(a.text).Placeholder("Your watermark").Label("Watermark text").AutoFocus().Style(s.Grow(1), s.MinWidth(0))
				ui.ColorWell(a.color).Label("Text color")
			})
			return
		}
		ui.Column().Style(s.Gap(6)).Children(func() {
			ui.Button(func() string {
				if l := a.logo.Get(); l != nil {
					return l.name
				}
				return "Choose SVG…"
			}).OnClick(a.chooseLogo)
			ui.Text(func() string {
				if l := a.logo.Get(); l != nil {
					return l.warning
				}
				return "Or drop one on the window"
			}).Style(small).Hidden(func() bool { l := a.logo.Get(); return l != nil && l.warning == "" })
		})
	})
	ui.Column().Style(s.Gap(6)).Children(func() {
		ui.Text("Position").Style(small)
		for row := range 3 {
			ui.Row().Style(s.Gap(6)).Children(func() {
				for col := range 3 {
					i := row*3 + col
					ui.Button("").Label(positions[i]).Tooltip(positions[i]).
						Checked(func() bool { return a.position.Get() == i }).
						OnClick(func() { a.position.Set(i) }).
						Style(cell, chosen).
						Children(func() { ui.Text("•") })
				}
			})
		}
	})
	slider("Size", a.size, 5)
	slider("Opacity", a.opacity, 10)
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
				if p := a.progress.Get(); p >= 0 {
					return fmt.Sprintf("Adding watermark… %.0f%%", p*100)
				}
				return "Adding watermark…"
			}).Style(small)
			ui.ProgressBar(a.progress).Label("Adding watermark")
			ui.Button("Cancel").OnClick(a.stopWork)
		})
	case saved:
		ui.Column().Style(s.Gap(10)).Children(func() {
			ui.Text("Saved next to the original").Style(s.FontWeight(s.Bold))
			ui.Text(filepath.Base(a.saved.Peek())).Style(small)
			ui.PrimaryButton(revealLabel()).OnClick(func() {
				if err := mygo.Shell.RevealItem(a.saved.Peek()); err != nil {
					a.problem.Set(err.Error())
				}
			})
			ui.Button("New Video").OnClick(a.reset)
		})
	default:
		ui.Column().Style(s.Gap(10)).Children(func() {
			ui.PrimaryButton("Add Watermark").Disabled(func() bool { return a.mark.Get() == nil }).OnClick(a.export)
			ui.Button("Change Video").OnClick(a.reset)
		})
	}
}

func revealLabel() string {
	if runtime.GOOS == "darwin" {
		return "Show in Finder"
	}
	return "Show in Folder"
}
