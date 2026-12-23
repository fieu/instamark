package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"instamark/internal/watermark"
)

// look is a watermark and where it goes, as files keep it. The image is kept
// whole, as its file may move; its keys are from when it could only be an SVG.
type look struct {
	UseImage    bool    `json:"useSVG"`
	Text        string  `json:"text"`
	Font        string  `json:"font"`
	Color       string  `json:"color"`
	Shadow      bool    `json:"shadow"`
	ImageName   string  `json:"svgName,omitempty"`
	Image       []byte  `json:"svg,omitempty"`
	X           float64 `json:"x"`
	Y           float64 `json:"y"`
	Inset       bool    `json:"inset"`
	Size        float64 `json:"size"`
	Opacity     float64 `json:"opacity"`
	Repeat      bool    `json:"repeat"`
	Outline     bool    `json:"outline"`
	Angle       float64 `json:"angle"` // of a single watermark
	RepeatAngle float64 `json:"repeatAngle"`
}

// savedLook is a look under the name the user gave it.
type savedLook struct {
	Name string `json:"name"`
	look
}

// UnmarshalJSON gives a look from before the angle could be chosen the one that
// repeated watermarks had.
func (l *savedLook) UnmarshalJSON(data []byte) error {
	type plain savedLook
	read := plain{look: look{RepeatAngle: watermark.DefaultRepeatAngle}}
	if err := json.Unmarshal(data, &read); err != nil {
		return err
	}
	*l = savedLook(read)
	return nil
}

const maxLookName = 40 // characters

// look is the one the controls show.
func (a *app) look() look {
	c, p := a.color.Get(), a.position.Get()
	l := look{
		UseImage: a.kind.Get() == imageMark, Text: a.text.Get(), Font: a.font.Get(), Color: fmt.Sprintf("#%02x%02x%02x%02x", c.R, c.G, c.B, c.A), Shadow: a.shadow.Get(),
		X: p.X, Y: p.Y, Inset: p.Inset, Size: a.size.Get(), Opacity: a.opacity.Get(), Repeat: a.repeat.Get(),
		Outline: a.outline.Get(), Angle: a.angle.Get(), RepeatAngle: a.repeatAngle.Get(),
	}
	if g := a.logo.Get(); g != nil {
		l.ImageName, l.Image = g.name, g.data
	}
	return l
}

// setLook makes the controls show l. What it has wrong stays as it is.
func (a *app) setLook(l look) {
	a.text.Set(l.Text)
	a.font.Set(watermark.FontNamed(l.Font).Name)
	if c, err := s.ParseHex(l.Color); err == nil {
		a.color.Set(c)
	}
	a.shadow.Set(l.Shadow)
	a.outline.Set(l.Outline)
	a.position.Set(watermark.Position{X: min(1, max(0, l.X)), Y: min(1, max(0, l.Y)), Inset: l.Inset})
	a.size.Set(min(100, max(minSize, l.Size)))
	a.opacity.Set(min(100, max(minOpacity, l.Opacity)))
	a.repeat.Set(l.Repeat)
	a.angle.Set(min(watermark.MaxAngle, max(-watermark.MaxAngle, l.Angle)))
	a.repeatAngle.Set(min(watermark.MaxAngle, max(-watermark.MaxAngle, l.RepeatAngle)))
	if g := a.logo.Peek(); len(l.Image) > 0 && (g == nil || g.name != l.ImageName || !slices.Equal(g.data, l.Image)) {
		if g, err := newLogo(l.ImageName, l.Image); err == nil {
			a.logo.Set(g)
		}
	}
	if l.UseImage {
		a.kind.Set(imageMark)
	} else {
		a.kind.Set(textMark)
	}
}

// essential is l without the text of an image, or the image of a text.
func (l look) essential() look {
	if l.UseImage {
		l.Text, l.Font, l.Color, l.Shadow, l.Outline = "", "", "", false, false
	} else {
		l.ImageName, l.Image = "", nil
	}
	return l
}

// useLook shows a saved look. An image leaves the text for later as it is, and
// a text the image.
func (a *app) useLook(name string) {
	looks := a.looks.Peek()
	i := slices.IndexFunc(looks, func(l savedLook) bool { return l.Name == name })
	if i < 0 {
		return
	}
	l, now := looks[i].look, ui.Untrack(a.look)
	if l.UseImage {
		l.Text, l.Font, l.Color, l.Shadow, l.Outline = now.Text, now.Font, now.Color, now.Shadow, now.Outline
	} else {
		l.ImageName, l.Image = now.ImageName, now.Image
	}
	a.lastLook.Set(name)
	a.setLook(l)
}

// saveLook keeps what the controls show under a name, in place of a look that
// has it already.
func (a *app) saveLook(name string) {
	if name = strings.TrimSpace(name); name == "" {
		return
	}
	l := savedLook{name, ui.Untrack(a.look).essential()}
	before := a.looks.Peek()
	looks := slices.Clone(before)
	i := slices.IndexFunc(looks, func(l savedLook) bool { return l.Name == name })
	if i >= 0 {
		looks[i] = l
	} else {
		looks = append(looks, l)
	}
	a.lastLook.Set(name)
	a.keepLooks(looks)
	if i >= 0 {
		a.offerUndo("“"+name+"” updated", func() { a.keepLooks(before) })
	}
}

// deleteLook forgets a saved look. The controls go on showing it.
func (a *app) deleteLook(name string) {
	before := a.looks.Peek()
	a.lastLook.Set("")
	a.keepLooks(slices.DeleteFunc(slices.Clone(before), func(l savedLook) bool { return l.Name == name }))
	a.offerUndo("“"+name+"” deleted", func() {
		a.lastLook.Set(name)
		a.keepLooks(before)
	})
}

func (a *app) renameLook(old, name string) {
	if name = strings.TrimSpace(name); name == "" || a.hasLook(name) {
		return
	}
	looks := slices.Clone(a.looks.Peek())
	for i := range looks {
		if looks[i].Name == old {
			looks[i].Name = name
		}
	}
	a.lastLook.Set(name)
	a.keepLooks(looks)
}

func (a *app) hasLook(name string) bool {
	return slices.ContainsFunc(a.looks.Get(), func(l savedLook) bool { return l.Name == name })
}

// shownLook is the saved look the controls show, or "", and whether it was
// changed since. Of two that are the same, it is the one used last.
func (a *app) shownLook() (name string, edited bool) {
	now, last := a.look().essential(), a.lastLook.Get()
	for _, l := range a.looks.Get() {
		if reflect.DeepEqual(l.look, now) && (name == "" || l.Name == last) {
			name = l.Name
		}
	}
	if name == "" && last != "" && a.hasLook(last) {
		return last, true
	}
	return name, false
}

// lookName is how the window calls the look the controls show, or "".
func (a *app) lookName() string {
	name, edited := a.shownLook()
	if edited {
		name += ", edited"
	}
	return name
}

// looksPath is a file of its own, as the settings are written at every change.
func (a *app) looksPath() string {
	return filepath.Join(filepath.Dir(a.settingsPath), "watermarks.json")
}

func (a *app) keepLooks(looks []savedLook) {
	a.looks.Set(looks)
	if a.settingsPath == "" {
		return
	}
	data, err := json.MarshalIndent(looks, "", "  ")
	if err == nil {
		err = replaceFile(a.looksPath(), data)
	}
	if err != nil {
		a.fail("Could not save your watermarks: " + err.Error())
	}
}

func (a *app) loadLooks() error {
	data, err := os.ReadFile(a.looksPath())
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	var looks []savedLook
	if err := json.Unmarshal(data, &looks); err != nil {
		return err
	}
	a.looks.Set(looks)
	return nil
}

// What the field in place of the header names.
type naming int

const (
	nothing naming = iota
	newLook
	renamed
)

// lookHeader is the heading over the watermark: the menu of the saved looks
// once there are any, and what there is to do with the one shown.
func (a *app) lookHeader() {
	doing, name := ui.NewSignal(nothing), ui.NewSignal("")
	ask := func(what naming, suggested string) {
		name.Set(suggested)
		doing.Set(what)
	}
	ui.DynamicOn(doing.Get, func(what naming) {
		ui.Row().Style(s.Gap(8), s.Align(s.Center), s.Height(30)).Children(func() {
			if what != nothing {
				a.nameField(what, name, func() { doing.Set(nothing) })
				return
			}
			ui.DynamicOn(func() bool { return len(a.looks.Get()) > 0 }, func(some bool) {
				if !some {
					ui.Text("Watermark").Style(heading(13), s.Grow(1))
					return
				}
				ui.Button("").Label("Saved watermarks").Tooltip("Your saved watermarks").Style(quiet, s.Padding(0, 6), s.Margin(0, 0, 0, -6), s.MinWidth(0), s.Shrink(1), s.Gap(7), s.Hover(s.Background(s.Palette.SurfaceHover))).Children(func() {
					ui.Text(func() string {
						if name := a.lookName(); name != "" {
							return name
						}
						return "Watermark"
					}).Style(heading(13), s.MaxLines(1), s.MinWidth(0))
					ui.Box().Style(s.Width(10), s.Height(10), s.Shrink(0)).Draw(drawArrow)
				}).PopoverMenuButton(func(m *ui.Menu) {
					shown, edited := a.shownLook()
					for _, l := range a.looks.Get() {
						m.Item(l.Name).Checked(l.Name == shown && !edited).OnClick(func() { a.useLook(l.Name) })
					}
					m.Separator()
					m.Item("Save as New…").Disabled(a.mark.Get() == nil).OnClick(func() { ask(newLook, "") })
					if shown != "" {
						m.Item("Rename…").OnClick(func() { ask(renamed, shown) })
						m.Item("Delete “" + shown + "”").Danger().OnClick(func() { a.deleteLook(shown) })
					}
				})
				ui.Box().Style(s.Grow(1))
			})
			// A link to keep what is not kept yet.
			ui.DynamicOn(func() string {
				switch shown, edited := a.shownLook(); {
				case a.mark.Get() == nil:
					return ""
				case edited:
					return "Update"
				case shown == "":
					return "Save"
				}
				return ""
			}, func(what string) {
				switch what {
				case "Save":
					ui.Link("Save", "").Label("Save this watermark").Tooltip("Keep the watermark, its place and its size under a name, to use again.").
						OnClick(func() { ask(newLook, "") }).Style(s.FontSize(12), s.Shrink(0))
				case "Update":
					ui.Link("Update", "").Label("Update the saved watermark").Tooltip("Keep these changes. Choosing it in the menu again undoes them.").
						OnClick(func() { a.saveLook(a.lastLook.Peek()) }).Style(s.FontSize(12), s.Shrink(0))
				}
			})
		})
	})
}

// nameField asks for the name of a look, to save or rename it.
func (a *app) nameField(what naming, name *ui.Signal[string], end func()) {
	old := name.Peek()
	taken := func() bool { return a.hasLook(strings.TrimSpace(name.Get())) }
	unfit := func() bool {
		return strings.TrimSpace(name.Get()) == "" || what == renamed && taken()
	}
	keep := func() {
		if ui.Untrack(unfit) {
			return
		}
		if what == renamed {
			a.renameLook(old, name.Peek())
		} else {
			a.saveLook(name.Peek())
		}
		end()
	}
	ui.TextInput(name).Placeholder("Name, such as YouTube").MaxLength(maxLookName).OnSubmit(keep).
		Label("Name of the watermark").AutoFocus().OnKey(func(e ui.KeyEvent) bool {
		if e.Key != ui.KeyEscape {
			return false
		}
		end()
		return true
	}).Style(s.Grow(1), s.MinWidth(0))
	ui.PrimaryButton(func() string {
		switch {
		case what == renamed:
			return "Rename"
		case taken():
			return "Replace"
		}
		return "Save"
	}).Label("Keep the name").Disabled(unfit).OnClick(keep).Style(s.Shrink(0))
	ui.Button("✕").Label("Do not save").OnClick(end).Style(quiet, s.Width(28), s.Padding(0))
}
