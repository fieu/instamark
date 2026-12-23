package main

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"time"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"instamark/internal/ffmpeg"
)

// anotherFolder is the option of saveTo that asks for a folder. The others are
// folders, and "" for next to the original.
const anotherFolder = "another"

// saveTo is the menu of where to save.
func (a *app) saveTo() {
	value := ui.NewSignal(a.folder.Peek())
	ui.Watch(a.folder.Get, func(dir, _ string) { value.Set(dir) })
	ui.Watch(value.Get, func(v, _ string) {
		if v == anotherFolder {
			value.Set(a.folder.Peek())
			a.chooseFolder()
		} else {
			a.folder.Set(v)
		}
	})
	ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
		ui.Text("Save to").Style(small, s.Width(54), s.Shrink(0))
		ui.SelectNamed(value, func() []string {
			if last := a.lastFolder.Get(); last != "" {
				return []string{"", last, anotherFolder}
			}
			return []string{"", anotherFolder}
		}, func(v string) string {
			switch v {
			case "":
				return "Next to the original"
			case anotherFolder:
				return "Choose folder…"
			}
			return filepath.Base(v)
		}).Label("Save to").Tooltip(func() string {
			if dir := a.folder.Get(); dir != "" {
				return dir
			}
			return "Each copy goes to the folder its original is in."
		}).Style(s.Grow(1), s.MinWidth(0))
	})
}

func (a *app) chooseFolder() {
	last := a.lastFolder.Peek()
	go func() {
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
			Parent:            a.win,
			Title:             "Choose where to save",
			ButtonLabel:       "Save Here",
			DefaultPath:       last,
			Directory:         true,
			CreateDirectories: true,
		})
		a.ctx.Post(func() {
			if err != nil {
				a.fail(err.Error())
			} else if len(paths) > 0 && !a.busy() {
				a.setFolder(paths[0])
			}
		})
	}()
}

func (a *app) setFolder(dir string) {
	a.lastFolder.Set(dir)
	a.folder.Set(dir)
	a.problem.Set("")
}

var errGone = errors.New("The saved video has been moved or deleted.")

// revealAll shows files in the file manager.
func (a *app) revealAll(paths ...string) {
	var there []string
	for _, path := range paths {
		if _, err := os.Stat(path); err == nil {
			there = append(there, path)
		}
	}
	err := errGone
	if len(there) > 0 {
		err = a.reveal(there)
	}
	if err != nil {
		a.fail(err.Error())
	}
}

// copyButton puts the file at path on the clipboard, to paste in a folder or a
// message, and says so for a moment.
func (a *app) copyButton(path string) {
	copied := ui.NewSignal(false)
	ui.Button(func() string {
		if copied.Get() {
			return "Copied ✓"
		}
		return "Copy to Clipboard"
	}).Tooltip("Copy the video file, to paste it in a folder or a message").Style(s.Height(34)).OnClick(func() {
		_, err := os.Stat(path)
		if err != nil {
			err = errGone
		} else if err = a.copyFile(path); err != nil {
			err = fmt.Errorf("Could not copy the video: %w", err)
		}
		if err != nil {
			a.fail(err.Error())
			return
		}
		a.problem.Set("")
		copied.Set(true)
		a.ctx.After(2*time.Second, func() { copied.Set(false) })
	})
}

// selectInFinder is JavaScript for macOS that selects the files given: both
// "open -R" and mygo.Shell.RevealItem select only one.
const selectInFinder = `ObjC.import("AppKit")
function run(paths) {
	$.NSWorkspace.sharedWorkspace.activateFileViewerSelectingURLs($(paths.map(p => $.NSURL.fileURLWithPath(p))))
}`

// revealFiles selects files in Finder, or one in each of their folders in
// Explorer.
func revealFiles(paths []string) error {
	if runtime.GOOS == "darwin" && len(paths) > 1 {
		args := append([]string{"-l", "JavaScript", "-e", selectInFinder}, paths...)
		if out, err := exec.Command("/usr/bin/osascript", args...).CombinedOutput(); err != nil {
			return fmt.Errorf("Could not show the files: %s", ffmpeg.LastLine(string(out), err))
		}
		return nil
	}
	seen := map[string]bool{}
	for _, path := range paths {
		if dir := filepath.Dir(path); !seen[dir] {
			seen[dir] = true
			if err := mygo.Shell.RevealItem(path); err != nil {
				return err
			}
		}
	}
	return nil
}

func revealLabel() string {
	if runtime.GOOS == "darwin" {
		return "Show in Finder"
	}
	return "Show in Folder"
}
