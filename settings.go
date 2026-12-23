package main

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"instamark/internal/video"
	"instamark/internal/watermark"
)

// settings are the user's choices as the settings file keeps them, for the
// next run.
type settings struct {
	look
	Limit      string  `json:"limitMB"`
	Unfinished *string `json:"unfinishedLimit,omitempty"` // what is typed for a limit, when it is none
	Speed      string  `json:"speed"`
	Folder     string  `json:"folder"`
	LastFolder string  `json:"lastFolder"`
	LastLook   string  `json:"lastLook,omitempty"`
	StyleOpen  bool    `json:"styleOpen"`
	ExportOpen bool    `json:"exportOpen"`
}

const saveDelay = 300 * time.Millisecond // so that a drag is saved once, not at every move

func (a *app) settings() settings {
	var unfinished *string
	if ui.Untrack(a.limitMissing) {
		typed := a.typedLimit.Peek()
		unfinished = &typed
	}
	return settings{
		look:  ui.Untrack(a.look),
		Limit: a.limit.Peek(), Unfinished: unfinished, Speed: a.speed.Peek(),
		Folder: a.folder.Peek(), LastFolder: a.lastFolder.Peek(),
		LastLook: a.lastLook.Peek(), StyleOpen: a.styleOpen.Peek(), ExportOpen: a.exportOpen.Peek(),
	}
}

// loadSettings restores the choices kept in the file at path, where later ones
// are saved. What the file lacks or has wrong stays as it is by default.
func (a *app) loadSettings(path string) error {
	a.settingsPath = path
	looksErr := a.loadLooks()
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return looksErr
	}
	if err != nil {
		return err
	}
	st := a.settings()
	if err := json.Unmarshal(data, &st); err != nil {
		return err
	}
	a.setLook(st.look)
	limit, custom := valid(limits, st.Limit, ""), false
	if limit != st.Limit {
		limit, custom = parseLimit(st.Limit)
	}
	a.limit.Set(limit)
	a.ownLimit.Set(custom)
	a.typedLimit.Set(limit)
	if st.Unfinished != nil {
		a.ownLimit.Set(true)
		a.typedLimit.Set(*st.Unfinished)
	}
	if st.Speed == "superfast" || st.Speed == "veryfast" { // there were more once
		st.Speed = video.OnChip
	}
	a.speed.Set(valid(speeds, st.Speed, video.DefaultSpeed))
	a.folder.Set(st.Folder)
	a.lastFolder.Set(st.LastFolder)
	a.lastLook.Set(st.LastLook)
	a.styleOpen.Set(st.StyleOpen)
	a.exportOpen.Set(st.ExportOpen)
	return looksErr
}

// watchSettings saves the settings soon after they change.
func (a *app) watchSettings() {
	type choices struct {
		kind               int
		text               string
		font               string
		color              s.Color
		shadow, outline    bool
		angle, repeatAngle float64
		logo               *logo
		watermark.Placement
		limit, typedLimit, speed, folder, lastFolder, lastLook string
		ownLimit, styleOpen, exportOpen                        bool
	}
	first := true
	ui.Watch(func() choices {
		return choices{a.kind.Get(), a.text.Get(), a.font.Get(), a.color.Get(), a.shadow.Get(), a.outline.Get(), a.angle.Get(), a.repeatAngle.Get(), a.logo.Get(), a.placement(), a.limit.Get(), a.typedLimit.Get(), a.speed.Get(), a.folder.Get(), a.lastFolder.Get(), a.lastLook.Get(), a.ownLimit.Get(), a.styleOpen.Get(), a.exportOpen.Get()}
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

// saveSettings writes the settings if they changed since they were saved.
func (a *app) saveSettings() error {
	if !a.unsaved {
		return nil
	}
	a.unsaved = false
	data, err := json.MarshalIndent(a.settings(), "", "  ")
	if err != nil {
		return err
	}
	return replaceFile(a.settingsPath, data)
}

// replaceFile writes a file whole, so that a crash cannot leave half of one.
func replaceFile(path string, data []byte) error {
	tmp, err := os.CreateTemp(filepath.Dir(path), "settings-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	_, err = tmp.Write(data)
	if err = errors.Join(err, tmp.Close()); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}
