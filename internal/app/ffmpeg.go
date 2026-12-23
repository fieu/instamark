package app

import (
	"context"
	"fmt"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"instamark/internal/ffmpeg"
)

// lookForFFmpeg asks to download ffmpeg if it is not there yet. The window
// shows as usual meanwhile, as it mostly is.
func (a *app) lookForFFmpeg() {
	if a.ffmpeg == "" {
		a.start(a.findFFmpeg, a.haveFFmpeg)
	}
}

// downloadFFmpeg runs only when the user asks for it.
func (a *app) downloadFFmpeg() {
	a.problem.Set("")
	a.activity.Set("Downloading ffmpeg, needed only once…")
	a.progress.Set(-1)
	a.phase.Set(opening)
	a.ctx.Announce(a.activity.Peek())
	a.start(func(ctx context.Context) (string, error) {
		return a.getFFmpeg(ctx, a.onMain(ctx, a.progress.Set))
	}, a.haveFFmpeg)
}

// haveFFmpeg goes on with the files dropped so far, or without ffmpeg shows
// the view that asks for it.
func (a *app) haveFFmpeg(path string, err error) {
	if err != nil {
		a.fail(err.Error())
		a.ctx.Announce(err.Error())
	}
	if err != nil || path == "" {
		a.phase.Set(missing)
		return
	}
	a.ffmpeg = path
	a.phase.Set(empty)
	if files := a.pending.Peek(); len(files) > 0 {
		a.pending.Set(nil)
		a.drop(files)
	}
}

// missingView asks to download ffmpeg. Nothing else can be done without it.
func (a *app) missingView() {
	from, megabytes := ffmpeg.Source()
	why := "Instamark opens and saves videos with ffmpeg, a free program that does not come with it. It uses a version of its own, even if you have installed ffmpeg yourself."
	what := fmt.Sprintf("This downloads ffmpeg 9.1 from %s, about %d\u00a0MB.", from, megabytes)
	ui.Column().Style(fill, s.Padding(0, 28, 16), s.Gap(14), s.Background(s.Hex(stageColor))).Children(func() {
		titleBar(false, func() {})
		ui.Column().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0), center, s.Gap(16)).Children(func() {
			ui.Text("Instamark needs ffmpeg").Style(heading(34), s.TextAlign(s.Center)).Role(ui.RoleHeading)
			ui.Text(why).Style(muted, s.TextAlign(s.Center), s.MaxWidth(480))
			ui.Text(what).Style(s.TextAlign(s.Center), s.MaxWidth(480))
			ui.PrimaryButton("Download ffmpeg").Description(why+" "+what).AutoFocus().OnClick(a.downloadFFmpeg).Style(primary, s.Padding(0, 24))
			a.pendingText()
			ui.Text(a.problem).Style(danger, s.TextAlign(s.Center), s.MaxWidth(480)).Hidden(func() bool { return a.problem.Get() == "" })
		})
		a.credit()
	})
}

// pendingText tells that files dropped too early are not lost.
func (a *app) pendingText() {
	ui.Text("The files you dropped open once ffmpeg is there.").Style(small).Hidden(func() bool { return len(a.pending.Get()) == 0 })
}
