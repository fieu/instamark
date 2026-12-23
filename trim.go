package main

import (
	"fmt"
	"slices"
	"strconv"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// trim is the part of a video to keep, all of it for the zero value. The start
// is before the end.
type trim struct{ start, end time.Duration } // an end of 0 is the video's

// length is how long the part of a video of a duration is, or 0 when unknown.
func (t trim) length(duration time.Duration) time.Duration {
	if t.end > 0 {
		duration = t.end
	}
	return max(0, duration-t.start)
}

// startingAt moves the start in a video of a duration, keeping at least least.
// The end goes back to the video's if it is not after the new start.
func (t trim) startingAt(at, duration, least time.Duration) trim {
	t.start = max(0, min(at, duration-least))
	if t.end < t.start+least {
		t.end = 0
	}
	return t
}

// endingAt moves the end likewise.
func (t trim) endingAt(at, duration, least time.Duration) trim {
	t.end = max(at, least)
	if t.start > t.end-least {
		t.start = 0
	}
	if t.end >= duration {
		t.end = 0
	}
	return t
}

// cut is how ffmpeg keeps the part: what goes before its input, the start of its
// filter, and what goes before its output.
//
// The picture shown at the start may be of an earlier frame, long before in a
// screen recording that stood still, and ffmpeg may land on a later one where a
// file has no index, as .mts files. So it reads from a while before the start,
// which is at 0 then, and streamselect repeats the last frame there: it puts one
// out whenever either input has one, and nullsrc's only one is at 0.
func (t trim) cut() (input []string, filter string, output []string) {
	seconds := func(d time.Duration) string { return strconv.FormatFloat(d.Seconds(), 'f', 3, 64) }
	filter = "[0:V:0]"
	if t.start > 0 {
		early := min(t.start, 5*time.Second)
		input = []string{"-noaccurate_seek", "-itsoffset", "-" + seconds(early), "-ss", seconds(t.start - early)}
		filter = "nullsrc=s=16x16:r=1/1000000[start];[start][0:V:0]streamselect=inputs=2:map=1,trim=start=0,"
		output = []string{"-af", "atrim=start=0"}
	}
	if t.end > 0 {
		// The length goes with the output, as chapters past the end stay
		// otherwise. The last frame may be meant to last beyond it.
		length := seconds(t.end - t.start)
		output = append(output, "-t", length, "-bsf:v", "setts=pts=PTS:dts=DTS:duration='min(DURATION,"+length+"/TB-PTS)'")
	}
	return input, filter, output
}

// shownItem is the video in the list that the preview shows, or nil.
func (a *app) shownItem() *item {
	items, v := a.items.Get(), a.video.Get()
	i := slices.IndexFunc(items, func(it *item) bool { return v != nil && it.path == v.path })
	if i < 0 {
		return nil
	}
	return items[i]
}

// shownTrim is the part to keep of the video shown.
func (a *app) shownTrim() trim {
	if it := a.shownItem(); it != nil {
		return it.trim.Get()
	}
	return trim{}
}

func (a *app) trimStart() { a.retrim(trim.startingAt) }
func (a *app) trimEnd()   { a.retrim(trim.endingAt) }

// retrim moves an end of the part to keep to the time shown.
func (a *app) retrim(move func(t trim, at, duration, least time.Duration) trim) {
	v := a.video.Peek()
	if v == nil || v.duration == 0 {
		return
	}
	at := time.Duration(a.at.Peek() * float64(time.Second)).Round(time.Millisecond) // as frameAt has it
	least := max(100*time.Millisecond, time.Duration(2/v.fps*float64(time.Second))) // so that it has a frame
	a.setTrim(move(ui.Untrack(a.shownTrim), at, v.duration, least))
}

// setTrim changes the part to keep of the video shown, which is then to be
// exported again.
func (a *app) setTrim(t trim) {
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
		if t == (trim{}) {
			return
		}
		const inset = 10 // of a slider's ends, half its knob
		scale := (r.W - 2*inset) / float32(duration.Seconds())
		p.Fill(ui.Rect{X: r.X + inset + float32(t.start.Seconds())*scale, Y: r.Y, W: float32(t.length(duration).Seconds()) * scale, H: r.H}, s.Palette.Accent, r.H/2)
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
			if t == (trim{}) {
				return "Whole video"
			}
			return tenths(t.start) + " to " + tenths(t.start+t.length(duration))
		}).Style(small, s.Grow(1), s.MinWidth(0), s.MaxLines(1))
		ui.Button("Reset").Tooltip("Keep the whole video").Disabled(func() bool { return a.shownTrim() == trim{} }).
			OnClick(func() { a.setTrim(trim{}) }).Style(quiet, look)
	})
}

// tenths writes a time as 1:05.3.
func tenths(d time.Duration) string {
	return fmt.Sprintf("%s.%d", clock(d.Seconds()), d%time.Second/(time.Second/10))
}
