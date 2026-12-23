package main

import (
	"fmt"
	"math"
	"path/filepath"
	"strconv"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"instamark/internal/watermark"
)

// controls are the watermark and where it goes, in sight, and what seldom
// changes, folded.
func (a *app) controls() {
	ui.Column().Style(s.Gap(10)).Children(func() {
		a.lookHeader()
		ui.Segmented(a.kind, "Text", "Image").FillEqually().Label("Watermark type")
		ui.DynamicOn(a.kind.Get, func(kind int) {
			if kind == textMark {
				a.textControls()
			} else {
				a.imageControls()
			}
		})
		ui.Text(func() string {
			if a.kind.Get() == textMark {
				return "Type your watermark first."
			}
			return "Choose an image first."
		}).Style(s.FontSize(12), s.TextColor(s.Palette.Accent)).
			Hidden(func() bool { return !a.asking.Get() || a.mark.Get() != nil })
		fold("Style", s.Of(s.FontSize(13)), a.styleOpen, a.styleSummary, func() {
			ui.DynamicOn(a.kind.Get, func(kind int) {
				if kind == textMark {
					ui.Column().Style(s.Gap(10)).Children(func() {
						a.fontPicker()
						ui.Checkbox(a.shadow, "Shadow, to stand out on any video")
						ui.Checkbox(a.outline, "Outline, for a crisp edge")
					})
				}
			})
			ui.Checkbox(a.repeat, "Repeat across the video")
		})
	})
	rule()
	ui.Column().Style(s.Gap(10)).Children(func() {
		ui.Text("Placement").Style(heading(13))
		ui.Text(func() string {
			if a.repeat.Get() {
				return "It repeats across the whole video."
			}
			return "Pick a place, or drag it on the video."
		}).Style(small, s.Margin(-6, 0, 0))
		ui.Show(func() bool { return !a.repeat.Get() }, a.positionPicker)
		slider("Size", a.size, percent(minSize))
		slider("Opacity", a.opacity, percent(minOpacity))
		ui.DynamicOn(a.repeat.Get, func(repeat bool) { slider("Angle", a.angleOf(repeat), degrees) })
	})
	rule()
	fold("Export", heading(13), a.exportOpen, a.exportSummary, func() {
		a.limitMenu("Smaller files are for sharing, on Discord or WhatsApp for example. The picture shrinks as far as it must to stay sharp.")
		menu("Speed", a.speed, speeds, "Fast uses the video chip, where there is one. Its files are larger. For a limited file size the processor does the work, as it hits the size better. Best quality takes the longest.")
		a.saveTo()
	})
}

func (a *app) textControls() {
	ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
		field := ui.TextInput(a.text).Placeholder("Your watermark").Label("Watermark text").Style(s.Grow(1), s.MinWidth(0)).Ref(&a.source)
		if a.text.Peek() == "" {
			field.AutoFocus()
		}
		ui.ColorWell(a.color).Label("Text color")
	})
}

func (a *app) imageControls() {
	ui.Column().Style(s.Gap(6)).Children(func() {
		ui.Button(func() string {
			if l := a.logo.Get(); l != nil {
				return l.name
			}
			return "Choose Image…"
		}).OnClick(a.chooseLogo).Ref(&a.source)
		ui.Text(func() string {
			if l := a.logo.Get(); l != nil {
				return l.warning
			}
			return "SVG, PNG, JPG or BMP. You can also drop one on the window."
		}).Style(small).Hidden(func() bool { l := a.logo.Get(); return l != nil && l.warning == "" })
	})
}

func (a *app) styleSummary() string {
	var parts []string
	if a.kind.Get() == textMark {
		around := "no shadow"
		switch shadow, outline := a.shadow.Get(), a.outline.Get(); {
		case shadow && outline:
			around = "shadow and outline"
		case shadow:
			around = "shadow"
		case outline:
			around = "outline"
		}
		parts = append(parts, a.font.Get()+" font", around)
	}
	if a.repeat.Get() {
		parts = append(parts, "repeated")
	} else {
		parts = append(parts, "shown once")
	}
	line := strings.Join(parts, " · ")
	return strings.ToUpper(line[:1]) + line[1:]
}

func (a *app) exportSummary() string {
	where := "Next to the original"
	if dir := a.folder.Get(); dir != "" {
		where = "In “" + filepath.Base(dir) + "”"
	}
	return a.limitName() + " · " + nameOf(speeds, a.speed.Get()) + "\n" + where
}

// fold is a part of the controls that opens on a click. Closed, it says what is
// chosen in it.
func fold(name string, title s.Attr, open *ui.Signal[bool], summary func() string, content func()) {
	ui.Column().Style(s.Width(s.Fill)).Children(func() {
		co := ui.CollapsibleBase(open)
		co.Trigger.Label(name).Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Center), s.Cursor(s.CursorPointer), s.Radius(6), s.Hover(s.Opacity(0.8))).Children(func() {
			ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(3)).Children(func() {
				ui.Text(name).Style(title)
				ui.Text(summary).Style(small).Hidden(open)
			})
			ui.Box().Style(s.Width(10), s.Height(10), s.Shrink(0), ui.Animate(&ui.Transition{Animation: ui.Snappy}), s.Rotate(func() float32 {
				if open.Get() {
					return 180
				}
				return 0
			})).Draw(drawArrow)
		})
		co.Panel(func(panel ui.Element) {
			panel.Style(s.Width(s.Fill), s.Gap(10), s.Padding(10, 0, 0))
			content()
		})
	})
}

// drawArrow draws the arrow of a drop-down.
func drawArrow(p *ui.Painter, r ui.Rect) {
	var arrow ui.Path
	arrow.MoveTo(r.X+r.W*0.1, r.Y+r.H*0.3).LineTo(r.X+r.W*0.5, r.Y+r.H*0.7).LineTo(r.X+r.W*0.9, r.Y+r.H*0.3)
	p.StrokePath(&arrow, 1.5, s.Palette.TextMuted)
}

// span is what a slider goes over.
type span struct {
	lo, hi     float64
	step       float64 // or 0 for none
	sign, unit string
}

func percent(lo float64) span { return span{lo, 100, 0, "%", "percent"} }

var degrees = span{-watermark.MaxAngle, watermark.MaxAngle, 1, "°", "degrees"} // in steps, so that a drag finds 0 again

func slider(name string, value *ui.Signal[float64], over span) {
	ui.Row().Style(s.Gap(8), s.Align(s.Center), s.Height(26)).Children(func() {
		ui.Text(name).Style(small, s.Width(54), s.Shrink(0))
		var bar ui.Element
		if over.step > 0 {
			bar = ui.StepSlider(value, over.lo, over.hi, over.step)
		} else {
			bar = ui.Slider(value, over.lo, over.hi)
		}
		bar.Label(name).Style(s.Grow(1), s.MinWidth(0))
		number(name, value, over)
	})
}

// number shows a value, which a click makes a field to type another in.
func number(name string, value *ui.Signal[float64], over span) {
	typing, typed := ui.NewSignal(false), ui.NewSignal("")
	keep := func() {
		if !typing.Peek() {
			return
		}
		if n, ok := parseNumber(typed.Peek(), over.sign); ok {
			value.Set(min(over.hi, max(over.lo, n)))
		}
		typing.Set(false)
	}
	ui.DynamicOn(typing.Get, func(now bool) {
		box := s.Of(s.Width(46), s.Height(26), s.Shrink(0), s.Padding(0, 4), s.FontSize(12))
		if now {
			ui.TextInput(typed).MaxLength(6).OnSubmit(keep).Label(name + " in " + over.unit).AutoFocus().OnFocusLeave(keep).
				OnKey(func(e ui.KeyEvent) bool {
					if e.Key == ui.KeyEscape {
						typing.Set(false)
						return true
					}
					return false
				}).Style(box)
			return
		}
		ui.Button("").Label("Type the "+strings.ToLower(name)).Tooltip("Click to type a number").OnClick(func() {
			typed.Set(fmt.Sprintf("%.0f", value.Peek()))
			typing.Set(true)
		}).Style(quiet, box, s.Justify(s.End), s.Hover(s.Background(s.Palette.SurfaceHover))).Children(func() {
			ui.Text(func() string { return fmt.Sprintf("%d%s", int(math.Round(value.Get())), over.sign) }).Style(small)
		})
	})
}

// parseNumber reads a number typed as 25, 12,5 or with a sign after it, as 25%.
func parseNumber(text, sign string) (float64, bool) {
	text = strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(text), sign))
	n, err := strconv.ParseFloat(strings.Replace(text, ",", ".", 1), 64)
	return n, err == nil && !math.IsNaN(n)
}
