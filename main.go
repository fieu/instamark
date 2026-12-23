// Instamark adds a text or SVG watermark to a video.
package main

import (
	"log"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

func main() {
	a := newApp()
	mygo.App.WhenReady(func() {
		a.win = mygo.NewWindow(mygo.WindowOptions{
			Title:     "Instamark",
			Width:     940,
			Height:    620,
			MinWidth:  720,
			MinHeight: 560,
			StateKey:  "main",
			Content:   ui.View(a.view),
		})
	})
	err := mygo.App.Run()
	a.stop() // an export under way leaves no partial file
	if err != nil {
		log.Fatal(err)
	}
}
