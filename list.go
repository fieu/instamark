package main

import (
	"fmt"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const rowHeight = 48

// list shows the videos to watermark, how each fares, and where to add more. A
// click on one shows it in the preview. A single video that is well needs no
// list, as the preview shows it.
func (a *app) list() {
	ui.DynamicOn(func() bool {
		items := a.items.Get()
		if len(items) != 1 {
			return false
		}
		st := items[0].state.Get()
		return st != failed && st != unreadable
	}, func(single bool) {
		if single {
			ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Center), s.Shrink(0)).Children(func() {
				a.addMore()
				ui.Button("Remove").Label("Remove the video").Disabled(a.busy).OnClick(a.clear).Style(quiet, s.Height(32), s.FontSize(12), s.Padding(0, 10))
			})
			return
		}
		ui.Column().Style(s.Width(s.Fill), s.Gap(6), s.Shrink(0)).Children(func() {
			ui.Row().Style(s.Justify(s.SpaceBetween), s.Align(s.Center)).Children(func() {
				ui.Text(func() string {
					if n := len(a.items.Get()); n != 1 {
						return fmt.Sprintf("%d videos, all with this watermark", n)
					}
					return "1 video"
				}).Style(small)
				ui.Button("Clear").Tooltip("Remove all videos from the list").Disabled(a.busy).OnClick(a.clear).
					Style(quiet, s.Height(24), s.FontSize(12))
			})
			// Part of a row shows at the bottom when there are more below.
			ui.ScrollView().Label("Videos").Style(s.Width(s.Fill), s.MaxHeight(3.4*rowHeight)).Children(func() {
				ui.For(a.items, func(it *item) *item { return it }, a.row)
			})
			a.addMore()
		})
	})
}

func (a *app) addMore() {
	ui.Button("").Label("Add Videos").Tooltip(withKey("Choose videos", ui.Cmd, ui.KeyO)).Disabled(a.busy).OnClick(a.chooseVideos).
		Style(s.Height(32), s.Grow(1), s.MinWidth(0), s.Shrink(0), s.Background(s.Transparent), s.BorderWidth(1), s.BorderStyle(s.Dashed), s.BorderColor(s.Palette.Border)).
		Children(func() {
			ui.Text(func() string {
				if a.phase.Get() == saved { // add starts another list
					return "+ Start a new list, or drop videos here"
				}
				return "+ Add more videos, or drop them here"
			}).Style(s.TextColor(s.Palette.TextMuted))
		})
}

func (a *app) row(it *item) {
	line := ui.Row()
	ui.Watch(it.state.Get, func(now, _ itemState) {
		if now == working {
			line.ScrollIntoView(ui.ScrollIntoViewOptions{})
		}
	})
	bad := func() bool { st := it.state.Get(); return st == failed || st == unreadable }
	// The scroll bar shows in the room on the right.
	line.Style(ui.Animate(&ui.Transition{Animation: ui.Snappy, Position: true, Opacity: true, Pose: true}), s.Enter(s.Opacity(0), s.Y(8)), s.Exit(s.Opacity(0)),
		s.Width(s.Fill), s.Padding(0, 12, 0, 0), s.Height(rowHeight), s.Shrink(0), s.Gap(4), s.Align(s.Center)).Children(func() {
		ui.Button("").Label(it.name()).Tooltip(func() string {
			if bad() {
				return it.problem.Get()
			}
			return it.path
		}).Checked(func() bool { v := a.video.Get(); return v != nil && v.Path == it.path }).
			Disabled(func() bool { return a.busy() || it.state.Get() == unreadable }).DimDisabled(false).
			OnClick(func() { a.show(it) }).Style(row).Children(func() {
			ui.Box().Style(s.Width(64), s.Height(36), s.Shrink(0), s.Radius(4), s.Overflow(s.Clip), s.Background(s.Palette.SurfacePressed)).Children(func() {
				ui.DynamicOn(it.details.Get, func(d *details) {
					if d != nil {
						ui.Image(ui.NewBitmap(d.thumb)).Style(fill)
					}
				})
			})
			ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(3)).Children(func() {
				ui.Text(it.name()).Style(s.MaxLines(1))
				ui.DynamicOn(func() bool { return it.state.Get() == working }, func(now bool) {
					if now {
						ui.ProgressBar(it.progress).Label("Progress of " + it.name()).Style(s.Width(s.Fill))
						return
					}
					ui.Text(func() string {
						if bad() {
							return it.problem.Get()
						}
						return it.details.Get().String()
					}).Style(s.FontSize(12), s.MaxLines(1), s.TextColor(func() s.Color {
						if bad() {
							return s.Palette.Danger
						}
						return s.Palette.TextMuted
					}))
				})
			})
			ui.Text(func() string { return a.status(it) }).Style(s.FontSize(12), s.Shrink(0), s.TextColor(func() s.Color {
				switch {
				case it.state.Get() == done:
					return s.Palette.Success
				case bad():
					return s.Palette.Danger
				}
				return s.Palette.TextMuted
			}))
		})
		ui.Show(func() bool { return it.state.Get() == done && !a.busy() }, func() {
			ui.Button("Show").Label("Show "+it.name()).Tooltip(revealLabel()).OnClick(func() { a.revealAll(it.out) }).
				Style(s.Height(26), s.FontSize(12), s.Shrink(0))
		})
		ui.Button("✕").Label("Remove "+it.name()).Tooltip("Remove from the list").
			Disabled(a.busy).OnClick(func() { a.remove(it) }).Style(quiet, s.Width(28), s.Padding(0))
	})
}

func (a *app) status(it *item) string {
	switch it.state.Get() {
	case working:
		if p := it.progress.Get(); p >= 0 {
			return fmt.Sprintf("%.0f%%", p*100)
		}
		return "Starting…"
	case done:
		return "Saved"
	case failed:
		return "Failed"
	case unreadable:
		return "" // the line under the name says why
	}
	if a.phase.Get() == exporting {
		return "Waiting"
	}
	return ""
}

// String is a line such as 1:10 · 1920 × 1080.
func (d *details) String() string {
	if d == nil {
		return "Reading…"
	}
	size := fmt.Sprintf("%d × %d", d.size.X, d.size.Y)
	if d.duration == 0 {
		return size
	}
	return clock(d.duration.Seconds()) + " · " + size
}
