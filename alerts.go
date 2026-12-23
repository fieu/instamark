package main

import (
	"embed"
	"errors"
	"fmt"
	"log"
	"runtime"
	"sync"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/audio"
)

// sound is a file of sounds, from uisfx.com's Studio set.
type sound string

const (
	successSound sound = "success"
	warningSound sound = "warning" // some of a batch failed
	errorSound   sound = "error"
)

//go:embed sounds/*.wav
var soundFiles embed.FS

var loadSounds = sync.OnceValues(func() (map[sound]*audio.Sound, error) {
	all := map[sound]*audio.Sound{}
	for _, name := range []sound{successSound, warningSound, errorSound} {
		data, err := soundFiles.ReadFile("sounds/" + string(name) + ".wav")
		if err != nil {
			return nil, err
		}
		if all[name], err = audio.DecodeSound(data); err != nil {
			return nil, fmt.Errorf("%s: %w", name, err)
		}
	}
	return all, nil
})

func playSound(name sound) {
	all, err := loadSounds()
	if err != nil {
		log.Print("sounds: ", err)
		return
	}
	all[name].Play()
}

// fail shows what went wrong, and sounds it.
func (a *app) fail(problem string) {
	a.problem.Set(problem)
	a.play(errorSound)
}

// showNotification tells how an export went, unless the window in front shows
// it already. The app plays its own sound with it.
func (a *app) showNotification(title, body string) {
	if a.win.IsFocused() || !mygo.NotificationsSupported() {
		return
	}
	n := mygo.NewNotification(mygo.NotificationOptions{ID: "export", Title: title, Body: body, Silent: true})
	n.OnClick(func() {
		if a.win.IsMinimized() {
			a.win.Restore()
		}
		a.win.Focus()
		n.Close()
	})
	go func() {
		if err := n.Show(); err != nil && !errors.Is(err, mygo.ErrNotificationsDenied) {
			log.Print("notification: ", err)
		}
	}()
}

// askToNotify has macOS ask whether to allow notifications, which it does at
// the first one: asked as an export starts, the user is there to answer, and
// the notification of its end is not held back. The one shown for that goes
// straight to the history, and out of it.
var askToNotify = sync.OnceFunc(func() {
	if runtime.GOOS != "darwin" || !mygo.NotificationsSupported() {
		return
	}
	n := mygo.NewNotification(mygo.NotificationOptions{
		ID: "ask", Title: "Instamark", Body: "You will be told when your videos are done.",
		Silent: true, Level: mygo.NotificationPassive,
	})
	go func() {
		if n.Show() == nil {
			n.Close()
		}
	}()
})
