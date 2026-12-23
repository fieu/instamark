package main

import (
	_ "embed"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

//go:embed icons/heart.svg
var heartSVG []byte

var heart = ui.MustParseSVG(heartSVG)

// credit is the line at the bottom left of the window.
func credit() {
	ui.Row().Style(s.Width(s.Fill), s.Gap(4), s.Align(s.Center), s.Shrink(0)).Children(func() {
		ui.Text("Made with").Style(small)
		ui.Icon(heart).Label("love").Style(s.FontSize(12), s.TextColor(s.Hex("#e0314b")), s.Shrink(0))
		ui.Text("by").Style(small)
		ui.Link("Sheldon", "https://sheldon.is").Style(s.FontSize(12))
	})
}
