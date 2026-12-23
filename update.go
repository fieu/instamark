package main

import (
	"log"
	"runtime"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/plugins/updater"
)

// useUpdates has the app check for a new version in the background, and when
// the user asks, also from the menu of macOS.
func (a *app) useUpdates() {
	mygo.Use(updater.New(updater.Options{Language: "en"})) // as the rest of the app
	a.checkUpdate = updater.CheckForUpdates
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

// guardExport asks before closing the window, quitting or restarting into an
// update cuts off an export.
func (a *app) guardExport() {
	a.askToStop = a.showStopQuestion
	a.win.OnClose(func(e *mygo.CloseEvent) {
		if !e.Quitting && !a.mayQuit() { // OnBeforeQuit has asked otherwise
			e.PreventDefault()
		}
	})
	mygo.App.OnBeforeQuit(func(e *mygo.QuitEvent) {
		// The end of the session does not wait for an answer.
		if !e.SessionEnding && !a.mayQuit() {
			e.PreventDefault()
		}
	})
}

// mayQuit asks whether to stop the export under way, if there is one, and stops
// it.
func (a *app) mayQuit() bool {
	if a.phase.Peek() != exporting {
		return true
	}
	if a.quitAsked {
		return false // the answer is still to come
	}
	a.quitAsked = true
	defer func() { a.quitAsked = false }()
	if !a.askToStop() {
		return false
	}
	a.stopWork()
	return true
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
