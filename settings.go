package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// settings are the user's choices as the settings file keeps them, for the
// next run. The image is kept whole, as its file may move;
// its keys are from when it could only be an SVG.
type settings struct {
	UseImage   bool    `json:"useSVG"`
	Text       string  `json:"text"`
	Font       string  `json:"font"`
	Color      string  `json:"color"`
	ImageName  string  `json:"svgName,omitempty"`
	Image      []byte  `json:"svg,omitempty"`
	X          float64 `json:"x"`
	Y          float64 `json:"y"`
	Inset      bool    `json:"inset"`
	Size       float64 `json:"size"`
	Opacity    float64 `json:"opacity"`
	Repeat     bool    `json:"repeat"`
	Limit      string  `json:"limitMB"`
	Speed      string  `json:"speed"`
	Folder     string  `json:"folder"`
	LastFolder string  `json:"lastFolder"`
}

const saveDelay = 300 * time.Millisecond // so that a drag is saved once, not at every move

func (a *app) settings() settings {
	c, p := a.color.Peek(), a.position.Peek()
	st := settings{
		UseImage: a.kind.Peek() == imageMark, Text: a.text.Peek(), Font: a.font.Peek(), Color: fmt.Sprintf("#%02x%02x%02x%02x", c.R, c.G, c.B, c.A),
		X: p.x, Y: p.y, Inset: p.inset, Size: a.size.Peek(), Opacity: a.opacity.Peek(), Repeat: a.repeat.Peek(),
		Limit: a.limit.Peek(), Speed: a.speed.Peek(),
		Folder: a.folder.Peek(), LastFolder: a.lastFolder.Peek(),
	}
	if l := a.logo.Peek(); l != nil {
		st.ImageName, st.Image = l.name, l.data
	}
	return st
}

// loadSettings restores the choices kept in the file at path, where later ones
// are saved. What the file lacks or has wrong stays as it is by default.
func (a *app) loadSettings(path string) error {
	a.settingsPath = path
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	st := a.settings()
	if err := json.Unmarshal(data, &st); err != nil {
		return err
	}
	a.text.Set(st.Text)
	a.font.Set(fontNamed(st.Font).name)
	if c, err := s.ParseHex(st.Color); err == nil {
		a.color.Set(c)
	}
	a.position.Set(position{min(1, max(0, st.X)), min(1, max(0, st.Y)), st.Inset})
	a.size.Set(min(100, max(minSize, st.Size)))
	a.opacity.Set(min(100, max(minOpacity, st.Opacity)))
	a.repeat.Set(st.Repeat)
	a.limit.Set(valid(limits, st.Limit, ""))
	a.speed.Set(valid(speeds, st.Speed, defaultSpeed))
	a.folder.Set(st.Folder)
	a.lastFolder.Set(st.LastFolder)
	if len(st.Image) > 0 {
		if l, err := newLogo(st.ImageName, st.Image); err == nil {
			a.logo.Set(l)
		}
	}
	if st.UseImage {
		a.kind.Set(imageMark)
	}
	return nil
}

// watchSettings saves the settings soon after they change.
func (a *app) watchSettings() {
	type choices struct {
		kind  int
		text  string
		font  string
		color s.Color
		logo  *logo
		placement
		limit, speed, folder, lastFolder string
	}
	first := true
	ui.Watch(func() choices {
		return choices{a.kind.Get(), a.text.Get(), a.font.Get(), a.color.Get(), a.logo.Get(), a.placement(), a.limit.Get(), a.speed.Get(), a.folder.Get(), a.lastFolder.Get()}
	}, func(choices, choices) {
		if first {
			first = false
			return
		}
		if a.unsaved || a.settingsPath == "" {
			return
		}
		a.unsaved = true
		a.ctx.After(saveDelay, func() {
			if err := a.saveSettings(); err != nil {
				a.fail("Could not save your settings: " + err.Error())
			}
		})
	})
}

// saveSettings writes the settings if they changed since they were saved. It
// replaces the file whole, so that a crash cannot leave half of one.
func (a *app) saveSettings() error {
	if !a.unsaved {
		return nil
	}
	a.unsaved = false
	data, err := json.MarshalIndent(a.settings(), "", "  ")
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(a.settingsPath), "settings-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	_, err = tmp.Write(data)
	if err = errors.Join(err, tmp.Close()); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), a.settingsPath)
}
