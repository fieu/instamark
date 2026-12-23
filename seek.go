package main

import (
	"bytes"
	"context"
	"fmt"
	"image"
	"strconv"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"instamark/internal/ffmpeg"
)

// frameAt reads the video's frame at a time, the size of v.frame.
func (v *video) frameAt(ctx context.Context, program string, seconds float64) (*image.RGBA, error) {
	size := v.frame.Rect.Size()
	filter := fmt.Sprintf("%s,scale=%d:%d", normalize, size.X, size.Y)
	if v.transfer != "" {
		filter += "," + toSDR(v.transfer)
	}
	var out, log bytes.Buffer
	// The last frame starts a little before the end, more so where the sound
	// outlasts the picture.
	for _, back := range []float64{0, 0.2, 1} {
		out.Reset()
		log.Reset()
		cmd := ffmpeg.Command(ctx, program, "-hide_banner", "-nostdin", "-loglevel", "error",
			"-ss", strconv.FormatFloat(max(0, seconds-back), 'f', 3, 64), "-i", v.path,
			"-map", "0:V:0", "-frames:v", "1", "-vf", filter,
			"-f", "rawvideo", "-pix_fmt", "rgba", "-")
		cmd.Stdout, cmd.Stderr = &out, &log
		err := cmd.Run()
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		if out.Len() == 4*size.X*size.Y {
			return &image.RGBA{Pix: out.Bytes(), Stride: 4 * size.X, Rect: image.Rectangle{Max: size}}, nil
		}
		if err != nil {
			return nil, fmt.Errorf("Could not show this moment: %s", ffmpeg.LastLine(log.String(), err))
		}
	}
	return nil, fmt.Errorf("Could not show this moment.")
}

// open shows v in the preview, at the frame it was opened with.
func (a *app) open(v *video) {
	a.shownAt = v.at
	a.at.Set(v.at)
	a.frame.Set(v.frame)
	a.video.Set(v)
}

// seek shows the frame at a.at. It reads one frame at a time, and then the one
// at the time chosen by then, so that the preview follows a drag.
func (a *app) seek() {
	v, at := a.video.Peek(), a.at.Peek()
	if a.seeking || v == nil || at == a.shownAt {
		return
	}
	a.seeking = true
	ffmpeg := a.ffmpeg
	a.jobs.Go(func() {
		frame, err := v.frameAt(a.life, ffmpeg, at)
		a.ctx.Post(func() {
			a.seeking = false
			if a.life.Err() != nil {
				return
			}
			if a.video.Peek() == v {
				a.shownAt = at
				if err != nil {
					a.fail(err.Error())
				} else {
					a.frame.Set(frame)
				}
			}
			a.seek()
		})
	})
}

// timeline seeks through the video shown, and trims it.
func (a *app) timeline() {
	ui.DynamicOn(a.video.Get, func(v *video) {
		if v == nil || v.duration == 0 {
			return
		}
		ui.Column().Style(s.Width(s.Fill), s.Gap(4), s.Shrink(0)).Disabled(a.busy).Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.Gap(10), s.Align(s.Center)).Children(func() {
				ui.Text(func() string { return clock(a.at.Get()) }).Style(small)
				ui.Column().Style(s.Grow(1), s.MinWidth(0)).Children(func() {
					ui.Slider(a.at, 0, v.duration.Seconds()).Label("Time").Style(s.Width(s.Fill)).OnKey(func(e ui.KeyEvent) bool {
						by := map[ui.Key]float64{ui.KeyLeft: -1, ui.KeyDown: -1, ui.KeyRight: 1, ui.KeyUp: 1}[e.Key] * seekStep(v.duration)
						if by == 0 || e.Mods&^ui.Shift != 0 {
							return false
						}
						if e.Mods == ui.Shift {
							by *= 10
						}
						a.at.Set(max(0, min(a.at.Peek()+by, v.duration.Seconds())))
						return true
					})
					a.keptBar(v.duration)
				})
				ui.Text(clock(v.duration.Seconds())).Style(small)
			})
			a.trimControls(v.duration)
		})
	})
}

// seekStep is how far an arrow key moves along the timeline, in seconds. A
// slider's own step grows with the length, too far to trim a long video.
func seekStep(duration time.Duration) float64 { return min(1, duration.Seconds()/20) }

// clock writes seconds as 1:05 or 1:02:05.
func clock(seconds float64) string {
	d := time.Duration(seconds) * time.Second
	h, m, sec := int(d.Hours()), int(d.Minutes())%60, int(d.Seconds())%60
	if h > 0 {
		return fmt.Sprintf("%d:%02d:%02d", h, m, sec)
	}
	return fmt.Sprintf("%d:%02d", m, sec)
}
