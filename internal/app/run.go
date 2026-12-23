// Package app is the window of Instamark: its state, views, settings, saved
// watermarks and updates.
package app

import (
	"log"
	"path/filepath"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"instamark/internal/watermark"
)

// Run opens the window, and returns once the app quits.
func Run() error {
	a := newApp()
	if err := watermark.LoadFonts(); err != nil {
		log.Print("fonts: ", err) // their text shows in the system's font
	}
	a.play, a.notify, a.starting = playSound, a.showNotification, askToNotify
	a.reveal = revealFiles
	a.copyFile = func(path string) error { return mygo.Clipboard.WriteFiles(path) }
	a.showWork = func(p mygo.ProgressBar) {
		if a.win != nil {
			a.win.SetProgressBar(p)
		}
	}
	a.useUpdates()
	mygo.App.OnDidBecomeActive(func() { mygo.ClearNotifications() }) // seen in the window
	mygo.App.WhenReady(func() {
		// Without its settings the app still works, from the defaults.
		if dir, err := mygo.App.Path(mygo.PathUserData); err != nil {
			log.Print("settings: ", err)
		} else if err := a.loadSettings(filepath.Join(dir, "settings.json")); err != nil {
			log.Print("settings: ", err)
		}
		a.win = mygo.NewWindow(mygo.WindowOptions{
			Title:           "Instamark",
			Width:           940,
			Height:          780,
			MinWidth:        720,
			MinHeight:       600,
			StateKey:        "main",
			Content:         ui.View(a.view),
			TitleBarStyle:   mygo.TitleBarHidden,
			TitleBarHeight:  44,
			BackgroundColor: stageColor,
		})
		a.guardExport()
	})
	err := mygo.App.Run()
	a.stop()                                 // an export under way leaves no partial file
	if err := a.saveSettings(); err != nil { // changed right before quitting
		log.Print("settings: ", err)
	}
	return err
}
