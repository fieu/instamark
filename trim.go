package main

import (
	"fmt"
	"slices"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"instamark/internal/video"
)

// shownItem is the video in the list that the preview shows, or nil.
func (a *app) shownItem() *item {
	items, v := a.items.Get(), a.video.Get()
	i := slices.IndexFunc(items, func(it *item) bool { return v != nil && it.path == v.Path })
	if i < 0 {
		return nil
	}
	return items[i]
}

// shownTrim is the part to keep of the video shown.
func (a *app) shownTrim() video.Trim {
	if it := a.shownItem(); it != nil {
		return it.trim.Get()
	}
	return video.Trim{}
}

func (a *app) trimStart() { a.retrim(video.Trim.StartingAt) }
func (a *app) trimEnd()   { a.retrim(video.Trim.EndingAt) }

// retrim moves an end of the part to keep to the time shown.
func (a *app) retrim(move func(t video.Trim, at, duration, least time.Duration) video.Trim) {
	v := a.video.Peek()
	if v == nil || v.Duration == 0 {
		return
	}
	at := time.Duration(a.at.Peek() * float64(time.Second)).Round(time.Millisecond) // as FrameAt has it
	least := max(100*time.Millisecond, time.Duration(2/v.FPS*float64(time.Second))) // so that it has a frame
	a.setTrim(move(ui.Untrack(a.shownTrim), at, v.Duration, least))
}

// setTrim changes the part to keep of the video shown, which is then to be
// exported again.
func (a *app) setTrim(t video.Trim) {
	it := ui.Untrack(a.shownItem)
	if it == nil || ui.Untrack(a.busy) || it.trim.Peek() == t {
		return
	}
	it.trim.Set(t)
	a.requeue(it)
}

// keptBar marks the part to keep under the timeline of a video of a duration.
func (a *app) keptBar(duration time.Duration) {
	bar := ui.Box().Style(s.Width(s.Fill), s.Height(3))
	bar.Draw(func(p *ui.Painter, r ui.Rect) {
		t := ui.Untrack(a.shownTrim)
		if t == (video.Trim{}) {
			return
		}
		const inset = 10 // of a slider's ends, half its knob
		scale := (r.W - 2*inset) / float32(duration.Seconds())
		p.Fill(ui.Rect{X: r.X + inset + float32(t.Start.Seconds())*scale, Y: r.Y, W: float32(t.Length(duration).Seconds()) * scale, H: r.H}, s.Palette.Accent, r.H/2)
	})
	ui.Effect(func() {
		a.shownTrim()
		bar.Repaint()
	})
}

// trimControls set the part to keep of a video of a duration.
func (a *app) trimControls(duration time.Duration) {
	look := s.Of(s.Height(26), s.FontSize(12), s.Padding(0, 10), s.Shrink(0))
	ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Center)).Children(func() {
		ui.Button("Set Start").Tooltip(withKey("Start the video at the time shown", 0, ui.KeyI)).OnClick(a.trimStart).Style(look)
		ui.Button("Set End").Tooltip(withKey("End the video at the time shown", 0, ui.KeyO)).OnClick(a.trimEnd).Style(look)
		ui.Text(func() string {
			t := a.shownTrim()
			if t == (video.Trim{}) {
				return "Whole video"
			}
			return tenths(t.Start) + " to " + tenths(t.Start+t.Length(duration))
		}).Style(small, s.Grow(1), s.MinWidth(0), s.MaxLines(1))
		ui.Button("Reset").Tooltip("Keep the whole video").Disabled(func() bool { return a.shownTrim() == video.Trim{} }).
			OnClick(func() { a.setTrim(video.Trim{}) }).Style(quiet, look)
	})
}

// tenths writes a time as 1:05.3.
func tenths(d time.Duration) string {
	return fmt.Sprintf("%s.%d", clock(d.Seconds()), d%time.Second/(time.Second/10))
}
