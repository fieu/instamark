package main

import (
	"log"
	"runtime"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/plugins/updater"
)

// useUpdates has the app check for a new version in the background, and when
// the user asks.
func (a *app) useUpdates() {
	mygo.Use(updater.New(updater.Options{Language: "en"})) // as the rest of the app
	a.checkUpdate = updater.CheckForUpdates
	a.askToStop = a.showStopQuestion
	asking := false
	mygo.App.OnBeforeQuit(func(e *mygo.QuitEvent) {
		// Without the window the export has nowhere to go on, and the end of the
		// session does not wait for an answer.
		if e.SessionEnding || a.win == nil || a.win.IsDestroyed() {
			return
		}
		if asking { // already, and the answer is still to come
			e.PreventDefault()
			return
		}
		asking = true
		if !a.mayQuit() {
			e.PreventDefault()
		}
		asking = false
	})
	if runtime.GOOS == "darwin" {
		mygo.App.SetMenu(menuBar())
	}
}

// menuBar is MyGo's own for macOS, with "Check for Updates…" after About.
func menuBar() *mygo.Menu {
	return mygo.NewMenu([]*mygo.MenuItem{
		{Label: "Instamark", Submenu: []*mygo.MenuItem{
			{Role: mygo.RoleAbout},
			updater.MenuItem(),
			mygo.Separator(),
			{Role: mygo.RoleServices},
			mygo.Separator(),
			{Role: mygo.RoleHide},
			{Role: mygo.RoleHideOthers},
			{Role: mygo.RoleUnhide},
			mygo.Separator(),
			{Role: mygo.RoleQuit},
		}},
		{Role: mygo.RoleFileMenu},
		{Role: mygo.RoleEditMenu},
		{Role: mygo.RoleViewMenu},
		{Role: mygo.RoleWindowMenu},
	})
}

// mayQuit asks before quitting, or restarting into an update, cuts off an
// export.
func (a *app) mayQuit() bool {
	return a.phase.Peek() != exporting || a.askToStop()
}

// showStopQuestion asks whether to stop the export under way. The export goes
// on meanwhile.
func (a *app) showStopQuestion() bool {
	res, err := mygo.Dialog.Message(mygo.MessageOptions{
		Parent:       a.win,
		Type:         mygo.MessageWarning,
		Title:        "Instamark",
		Message:      "Stop the export?",
		Detail:       "Your videos are still being saved. Those already done are kept.",
		Buttons:      []string{"Keep Exporting", "Stop Export"},
		CancelButton: 0,
	})
	if err != nil {
		log.Print("stop question: ", err)
		return false
	}
	return res.Button == 1
}
