package app

import (
	"fmt"
	"path/filepath"
	"slices"
	"time"

	"github.com/egoist/mygo/ui"
)

const undoToast = "undo" // the message there is one of at a time

// offerUndo says what was just taken away, and lets restore bring it back, from
// the message for a while, and from the keyboard until something else goes.
func (a *app) offerUndo(message string, restore func()) {
	a.undo = restore
	a.ctx.AddToast(ui.Toast{ID: undoToast, Title: message, Timeout: 8 * time.Second, Action: "Undo", OnAction: a.undoLast})
}

func (a *app) undoLast() {
	if a.undo == nil || a.busy() {
		return
	}
	restore := a.undo
	a.forgetUndo()
	restore()
}

func (a *app) forgetUndo() {
	a.undo = nil
	a.ctx.CloseToast(undoToast)
}

// clear takes all videos off the list, and remove one of them.
func (a *app) clear() {
	restore := a.videosNow()
	message := "Video removed"
	if n := len(a.items.Peek()); n > 1 {
		message = fmt.Sprintf("%d videos removed", n)
	}
	a.reset()
	a.offerUndo(message, restore)
}

func (a *app) remove(it *item) {
	items := a.items.Peek()
	i := slices.Index(items, it)
	if i < 0 {
		return
	}
	restore := a.videosNow()
	if next := a.readable(it); next == nil {
		a.reset()
	} else {
		a.items.Set(slices.Delete(slices.Clone(items), i, i+1))
		if v := a.video.Peek(); v == nil || v.Path == it.path {
			a.show(next)
		}
	}
	a.offerUndo(fmt.Sprintf("“%s” removed", filepath.Base(it.path)), restore)
}

// videosNow returns a function that brings back the videos in the list now.
// Those added since stay, after them.
func (a *app) videosNow() func() {
	before, edition := a.items.Peek(), a.edition
	var shown *item
	if v := a.video.Peek(); v != nil {
		if i := slices.IndexFunc(before, func(it *item) bool { return it.path == v.Path }); i >= 0 {
			shown = before[i]
		}
	}
	return func() {
		items, now := slices.Clone(before), a.items.Peek()
		for _, it := range before {
			if !slices.Contains(now, it) && it.state.Peek() == done && a.edition != edition {
				it.state.Set(waiting) // it was done with another watermark
			}
		}
		for _, it := range now {
			if !slices.ContainsFunc(before, func(b *item) bool { return b.path == it.path }) {
				items = append(items, it)
			}
		}
		a.items.Set(items)
		if a.video.Peek() == nil && shown != nil {
			a.show(shown)
		}
	}
}

// shortcuts are the keys that work anywhere in the window. A text field with
// the focus undoes its own changes instead.
func (a *app) shortcuts() {
	ui.Shortcut(ui.Cmd, ui.KeyO, func() {
		if !a.busy() && a.phase.Peek() != missing {
			a.chooseVideos()
		}
	})
	ui.Shortcut(ui.Cmd, ui.KeyEnter, func() {
		if a.phase.Peek() == editing {
			a.export()
		}
	})
	ui.Shortcut(ui.Cmd, ui.KeyZ, a.undoLast)
	ui.Shortcut(0, ui.KeyI, a.trimStart)
	ui.Shortcut(0, ui.KeyO, a.trimEnd)
}

// withKey is a tooltip that tells a shortcut too.
func withKey(tip string, mods ui.Modifiers, key ui.Key) string {
	return tip + "  " + ui.ShortcutText(mods, key)
}
