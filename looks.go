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
)

// look is a watermark and where it goes, as files keep it. The image is kept
// whole, as its file may move; its keys are from when it could only be an SVG.
type look struct {
	UseImage  bool    `json:"useSVG"`
	Text      string  `json:"text"`
	Font      string  `json:"font"`
	Color     string  `json:"color"`
	Shadow    bool    `json:"shadow"`
	ImageName string  `json:"svgName,omitempty"`
	Image     []byte  `json:"svg,omitempty"`
	X         float64 `json:"x"`
	Y         float64 `json:"y"`
	Inset     bool    `json:"inset"`
	Size      float64 `json:"size"`
	Opacity   float64 `json:"opacity"`
	Repeat    bool    `json:"repeat"`
}

// savedLook is a look under the name the user gave it.
type savedLook struct {
	Name string `json:"name"`
	look
}

const maxLookName = 40 // characters

// look is the one the controls show.
func (a *app) look() look {
	c, p := a.color.Get(), a.position.Get()
	l := look{
		UseImage: a.kind.Get() == imageMark, Text: a.text.Get(), Font: a.font.Get(), Color: fmt.Sprintf("#%02x%02x%02x%02x", c.R, c.G, c.B, c.A), Shadow: a.shadow.Get(),
		X: p.x, Y: p.y, Inset: p.inset, Size: a.size.Get(), Opacity: a.opacity.Get(), Repeat: a.repeat.Get(),
	}
	if g := a.logo.Get(); g != nil {
		l.ImageName, l.Image = g.name, g.data
	}
	return l
}

// setLook makes the controls show l. What it has wrong stays as it is.
func (a *app) setLook(l look) {
	a.text.Set(l.Text)
	a.font.Set(fontNamed(l.Font).name)
	if c, err := s.ParseHex(l.Color); err == nil {
		a.color.Set(c)
	}
	a.shadow.Set(l.Shadow)
	a.position.Set(position{min(1, max(0, l.X)), min(1, max(0, l.Y)), l.Inset})
	a.size.Set(min(100, max(minSize, l.Size)))
	a.opacity.Set(min(100, max(minOpacity, l.Opacity)))
	a.repeat.Set(l.Repeat)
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
		l.Text, l.Font, l.Color, l.Shadow = "", "", "", false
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
		l.Text, l.Font, l.Color, l.Shadow = now.Text, now.Font, now.Color, now.Shadow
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
	looks := slices.Clone(a.looks.Peek())
	if i := slices.IndexFunc(looks, func(l savedLook) bool { return l.Name == name }); i >= 0 {
		looks[i] = l
	} else {
		looks = append(looks, l)
	}
	a.lastLook.Set(name)
	a.keepLooks(looks)
}

// deleteLook forgets a saved look. The controls go on showing it.
func (a *app) deleteLook(name string) {
	a.keepLooks(slices.DeleteFunc(slices.Clone(a.looks.Peek()), func(l savedLook) bool { return l.Name == name }))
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

// savedLooks is the row to choose a saved look from, and to save or delete one.
func (a *app) savedLooks() {
	// The name of the look shown, or "" when it is not saved. Of two that are
	// the same, it is the one used last.
	shown := ui.NewMemo(func() string {
		now, name := a.look().essential(), ""
		for _, l := range a.looks.Get() {
			if reflect.DeepEqual(l.look, now) && (name == "" || l.Name == a.lastLook.Get()) {
				name = l.Name
			}
		}
		return name
	})
	chosen := ui.NewSignal(shown.Peek())
	ui.Watch(shown.Get, func(name, _ string) { chosen.Set(name) })
	ui.Watch(chosen.Get, func(name, _ string) {
		if name != shown.Peek() {
			a.useLook(name)
			chosen.Set(shown.Peek())
		}
	})
	naming, name := ui.NewSignal(false), ui.NewSignal("")
	save := func() {
		if strings.TrimSpace(name.Peek()) != "" {
			a.saveLook(name.Peek())
			naming.Set(false)
		}
	}
	has := func() bool { return len(a.looks.Get()) > 0 }
	ui.DynamicOn(naming.Get, func(now bool) {
		ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
			if now {
				ui.TextInput(name).Placeholder("Name, such as YouTube").MaxLength(maxLookName).OnSubmit(save).
					Label("Name of the watermark").AutoFocus().OnKey(func(e ui.KeyEvent) bool {
					if e.Key != ui.KeyEscape {
						return false
					}
					naming.Set(false)
					return true
				}).Style(s.Grow(1), s.MinWidth(0))
				ui.PrimaryButton(func() string {
					if slices.ContainsFunc(a.looks.Get(), func(l savedLook) bool { return l.Name == strings.TrimSpace(name.Get()) }) {
						return "Replace"
					}
					return "Save"
				}).Label("Save the watermark").Disabled(func() bool { return strings.TrimSpace(name.Get()) == "" }).OnClick(save).Style(s.Shrink(0))
				ui.Button("✕").Label("Do not save").OnClick(func() { naming.Set(false) }).Style(quiet, s.Width(28), s.Padding(0))
				return
			}
			ui.Show(has, func() {
				ui.SelectNamed(chosen, func() []string {
					var names []string
					if shown.Get() == "" {
						names = append(names, "")
					}
					for _, l := range a.looks.Get() {
						names = append(names, l.Name)
					}
					return names
				}, func(name string) string {
					if name == "" {
						return "Saved watermarks"
					}
					return name
				}).Label("Saved watermarks").Style(s.Grow(1), s.MinWidth(0))
			})
			ui.DynamicOn(shown.Get, func(saved string) {
				if saved != "" {
					ui.Button("Delete").Label("Delete “" + saved + "”").Tooltip("Delete this saved watermark").
						OnClick(func() { a.deleteLook(saved) }).Style(s.Shrink(0))
					return
				}
				ui.Button(func() string {
					if has() {
						return "Save…"
					}
					return "Save This Watermark…"
				}).Label("Save this watermark").Tooltip("Keep the watermark, its place and its size under a name, to use again.").
					Disabled(func() bool { return a.mark.Get() == nil }).
					OnClick(func() {
						name.Set(a.lastLook.Peek())
						naming.Set(true)
					}).Style(s.Grow(func() float32 {
					if has() {
						return 0
					}
					return 1
				}), s.Shrink(0))
			})
		})
	})
}
