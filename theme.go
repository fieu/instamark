package main

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// theme is dark whatever the system's, for the video to be the brightest thing
// in the window.
var theme = func() *ui.Theme {
	t := ui.DarkTheme()
	t.Background = s.Hex("#17171a")
	t.Surface, t.SurfaceHover, t.SurfacePressed = s.Hex("#232327"), s.Hex("#2b2b30"), s.Hex("#34343a")
	t.Border, t.BorderStrong = s.Hex("#2f2f35"), s.Hex("#5a5a63")
	t.Text, t.TextMuted = s.Hex("#f3f1ed"), s.Hex("#a09da6")
	t.Accent, t.AccentHover, t.AccentPressed, t.AccentText = s.Hex("#f5a83b"), s.Hex("#ffb850"), s.Hex("#dd922a"), s.Hex("#1c1203")
	t.Focus, t.Selection = s.Hex("#f5a83b"), s.Hex("#f5a83b55")
	t.Inverse, t.InverseText = s.Hex("#34343a"), s.Hex("#f3f1ed") // tooltips and messages
	t.Radius = 8
	return t
}()

const (
	stageColor = "#0c0c0e" // around the video
	corner     = 12        // of the video, in DIPs
)

// primary is the look of the main button.
var primary = s.Of(s.Height(42), s.Radius(10), s.FontWeight(s.Semibold),
	ui.GradientFill(ui.LinearGradient{Angle: 180, From: s.Hex("#ffbd5c"), To: s.Hex("#ee9a27")}),
	s.Hover(ui.GradientFill(ui.LinearGradient{Angle: 180, From: s.Hex("#ffcb7d"), To: s.Hex("#f8a838")})),
	s.Shadow(s.BoxShadow{Y: 1, Color: s.RGBA(255, 255, 255, 0.35), Inset: true}, s.BoxShadow{Y: 4, Blur: 16, Color: s.RGBA(245, 168, 59, 0.18)}),
	s.Pressed(s.Scale(0.985)), ui.Animate(&ui.Transition{Animation: ui.Snappy}))

func heading(size float32) s.Attr {
	return s.Of(s.Font("Montserrat"), s.FontWeight(600), s.FontSize(size))
}
