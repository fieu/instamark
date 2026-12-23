package main

import (
	"context"
	"fmt"
	"image"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	xdraw "golang.org/x/image/draw"

	"instamark/internal/video"
)

type itemState int

const (
	waiting itemState = iota
	working
	done
	failed     // to export
	unreadable // not a video, so not to export
)

// item is one of the videos to watermark.
type item struct {
	path     string
	state    *ui.Signal[itemState]
	details  *ui.Signal[*details]   // nil until they are read
	progress *ui.Signal[float64]    // of its export, negative when unknown
	problem  *ui.Signal[string]     // why it failed or is unreadable
	trim     *ui.Signal[video.Trim] // the part of it to keep
	out      string                 // the file it was exported to
}

// details are what the list shows of a video.
type details struct {
	thumb    *image.RGBA
	size     image.Point
	duration time.Duration // 0 when unknown
}

const maxThumb = 128 // pixels

func newItem(path string) *item {
	return &item{
		path:     path,
		state:    ui.NewSignal(waiting),
		details:  ui.NewSignal[*details](nil),
		progress: ui.NewSignal(-1.0),
		problem:  ui.NewSignal(""),
		trim:     ui.NewSignal(video.Trim{}),
	}
}

func (it *item) name() string { return filepath.Base(it.path) }

// describe keeps the details of v, the item's video.
func (it *item) describe(v *video.Video) {
	if it.details.Peek() != nil {
		return
	}
	size := v.Frame.Rect.Size()
	k := min(1, maxThumb/float64(max(size.X, size.Y)))
	thumb := image.NewRGBA(image.Rect(0, 0, max(1, int(float64(size.X)*k)), max(1, int(float64(size.Y)*k))))
	xdraw.ApproxBiLinear.Scale(thumb, thumb.Rect, v.Frame, v.Frame.Rect, xdraw.Src, nil)
	it.details.Set(&details{thumb, v.Size, v.Duration})
}

// add adds videos to the list, or starts another list once one is finished,
// and shows the first of them.
func (a *app) add(paths []string) {
	if a.phase.Peek() == saved {
		a.reset()
	}
	a.problem.Set("")
	items := slices.Clone(a.items.Peek())
	var first *item
	for _, path := range paths {
		i := slices.IndexFunc(items, func(it *item) bool { return it.path == path })
		if i < 0 {
			i = len(items)
			items = append(items, newItem(path))
		} else if items[i].state.Peek() == unreadable {
			items[i].state.Set(waiting) // it may have changed
		}
		if first == nil {
			first = items[i]
		}
	}
	a.items.Set(items)
	if first != nil {
		a.show(first)
	}
}

// readable returns the video nearest after it in the list, or else before it,
// that may be shown, or nil.
func (a *app) readable(it *item) *item {
	items := a.items.Peek()
	at := slices.Index(items, it)
	before := slices.Clone(items[:max(0, at)])
	slices.Reverse(before)
	for _, next := range append(slices.Clone(items[at+1:]), before...) {
		if next.state.Peek() != unreadable {
			return next
		}
	}
	return nil
}

// reset forgets the videos.
func (a *app) reset() {
	a.forgetUndo()
	a.endScan()
	a.cancel()
	a.problem.Set("")
	a.retry.Set(false)
	a.items.Set(nil)
	a.video.Set(nil)
	a.phase.Set(empty)
}

// show opens a video for the preview, or the next one if it does not open.
func (a *app) show(it *item) {
	a.retry.Set(false)
	if a.video.Peek() == nil {
		a.phase.Set(opening)
		a.activity.Set("Opening video…")
		a.progress.Set(-1)
	}
	known := a.ffmpeg
	type opened struct {
		ffmpeg string
		video  *video.Video
	}
	a.start(func(ctx context.Context) (o opened, err error) {
		o.ffmpeg = known
		if known == "" {
			o.ffmpeg, err = a.findFFmpeg(ctx, a.onMain(ctx, func(p float64) {
				a.activity.Set("Downloading ffmpeg, needed only once…")
				a.progress.Set(p)
			}))
			if err != nil {
				return o, err
			}
		}
		o.video, err = video.Open(ctx, o.ffmpeg, it.path)
		return o, err
	}, func(o opened, err error) {
		a.ffmpeg = o.ffmpeg
		if o.ffmpeg == "" {
			a.fail(err.Error())
			a.retry.Set(true)
			a.phase.Set(empty)
			return
		}
		if err != nil {
			next := a.readable(it)
			if a.video.Peek() == nil && next == nil {
				a.reset() // there is nothing to show the list beside
				a.fail(err.Error())
				return
			}
			a.refuse(it, err)
			if a.video.Peek() == nil {
				a.show(next)
			}
		} else if slices.Contains(a.items.Peek(), it) {
			it.describe(o.video)
			a.open(o.video)
			if a.phase.Peek() == opening {
				a.phase.Set(editing)
				if ui.Untrack(a.left) == 0 { // brought back after they were saved
					a.phase.Set(saved)
				}
			}
		}
		a.inspect()
	})
}

// refuse marks a file that does not open.
func (a *app) refuse(it *item, err error) {
	if it.state.Peek() != unreadable {
		it.problem.Set(err.Error())
		it.state.Set(unreadable)
		a.play(errorSound)
	}
}

// inspect reads the details of the videos in the list, one after the other.
func (a *app) inspect() {
	if a.inspecting || a.ffmpeg == "" || a.life.Err() != nil {
		return
	}
	items := a.items.Peek()
	i := slices.IndexFunc(items, func(it *item) bool {
		return it.details.Peek() == nil && it.state.Peek() == waiting
	})
	if i < 0 {
		return
	}
	it, ffmpeg := items[i], a.ffmpeg
	a.inspecting = true
	a.jobs.Go(func() {
		v, err := video.Open(a.life, ffmpeg, it.path)
		a.ctx.Post(func() {
			a.inspecting = false
			if a.life.Err() != nil {
				return
			}
			if err == nil {
				it.describe(v)
			} else if slices.Contains(a.items.Peek(), it) && it.state.Peek() == waiting {
				a.refuse(it, err)
			}
			a.inspect()
		})
	})
}

// run is an export of the videos in the list.
type run struct {
	queue   []*item
	lengths []float64 // how much each counts, of total
	total   float64
	past    float64 // of the videos before the one at work
	started time.Time
}

// newRun counts each video by the length to keep of it, and one whose length is
// not known as the average.
func newRun(queue []*item) *run {
	r := &run{queue: queue, started: time.Now()}
	known := 0
	for _, it := range queue {
		length := 0.0
		if d := it.details.Peek(); d != nil && d.duration > 0 {
			length = it.trim.Peek().Length(d.duration).Seconds()
			known++
		}
		r.lengths = append(r.lengths, length)
		r.total += length
	}
	average := 1.0
	if known > 0 {
		average = r.total / float64(known)
	}
	for i, length := range r.lengths {
		if length == 0 {
			r.lengths[i] = average
			r.total += average
		}
	}
	return r
}

// export watermarks the videos not done yet, one after the other: ffmpeg
// already uses the whole processor for each.
func (a *app) export() {
	if a.video.Peek() == nil || a.scanning.Peek() {
		return
	}
	if a.mark.Peek() == nil {
		a.asking.Set(true)
		a.source.Focus()
		return
	}
	if ui.Untrack(a.limitMissing) {
		a.exportOpen.Set(true)
		a.fail(limitProblem)
		return
	}
	if dir := a.folder.Peek(); dir != "" {
		if info, err := os.Stat(dir); err != nil || !info.IsDir() {
			a.exportOpen.Set(true)
			a.fail(fmt.Sprintf("The folder “%s” cannot be found. Choose another one in “Save to”.", filepath.Base(dir)))
			return
		}
	}
	var queue []*item
	for _, it := range a.items.Peek() {
		if s := it.state.Peek(); s == waiting || s == failed {
			it.state.Set(waiting)
			queue = append(queue, it)
		}
	}
	if len(queue) == 0 {
		return
	}
	a.problem.Set("")
	a.remaining.Set("")
	a.phase.Set(exporting)
	a.starting()
	a.exportNext(newRun(queue), 0)
}

// exportNext exports the videos of r from the i-th on. One that fails does not
// stop the others.
func (a *app) exportNext(r *run, i int) {
	if i == len(r.queue) {
		a.finish(r)
		return
	}
	it, count := r.queue[i], len(r.queue)
	a.activity.Set("Adding watermark")
	if count > 1 {
		a.activity.Set(fmt.Sprintf("Video %d of %d", i+1, count))
	}
	progress := func(p float64) {
		it.progress.Set(p)
		if count > 1 || p >= 0 {
			p = min(1, (r.past+max(0, p)*r.lengths[i])/r.total)
			a.remaining.Set(remaining(time.Since(r.started), p))
		}
		a.progress.Set(p)
	}
	progress(-1)
	next := func() {
		r.past += r.lengths[i]
		a.exportNext(r, i+1)
	}
	if it.state.Peek() == unreadable { // found out since the start
		next()
		return
	}
	it.state.Set(working)

	ffmpeg, dir, shown := a.ffmpeg, a.folder.Peek(), a.video.Peek()
	a.start(func(ctx context.Context) (*video.Video, error) {
		if shown.Path == it.path {
			return shown, nil
		}
		return video.Open(ctx, ffmpeg, it.path)
	}, func(v *video.Video, err error) {
		if err != nil {
			it.problem.Set(err.Error())
			if it.details.Peek() != nil { // it did open before
				it.state.Set(failed)
			} else {
				it.state.Set(unreadable)
			}
			next()
			return
		}
		it.describe(v)
		enc := newEncoding(a.limit.Peek(), a.speed.Peek())
		enc.Part = it.trim.Peek()
		img, at := a.mark.Peek().Over(v.Size, 1, a.peekPlacement())
		a.start(func(ctx context.Context) (string, error) {
			return v.Export(ctx, ffmpeg, dir, img, at, enc, a.onMain(ctx, progress))
		}, func(path string, err error) {
			if err != nil {
				it.problem.Set(err.Error())
				it.state.Set(failed)
			} else {
				it.out = path
				it.state.Set(done)
			}
			next()
		})
	})
}

// remaining says how long a run still takes, having come to p in elapsed, or
// nothing when it is too early to tell.
func remaining(elapsed time.Duration, p float64) string {
	if elapsed < 3*time.Second || p < 0.03 {
		return ""
	}
	left := time.Duration(float64(elapsed) * (1 - p) / p)
	switch minutes := int(math.Round(left.Minutes())); {
	case left < 50*time.Second:
		return "less than a minute left"
	case minutes < 90:
		return fmt.Sprintf("about %d min left", max(1, minutes))
	default:
		return fmt.Sprintf("about %d hours left", int(math.Round(left.Hours())))
	}
}

// exported lists the files made of the videos in the list.
func (a *app) exported() (paths []string) {
	for _, it := range a.items.Peek() {
		if it.state.Peek() == done {
			paths = append(paths, it.out)
		}
	}
	return paths
}

// where says where the exported videos are.
func (a *app) where() string {
	if dir := a.folder.Peek(); dir != "" {
		return fmt.Sprintf("In the folder “%s”", filepath.Base(dir))
	}
	return "Next to the originals"
}

// finish reports how the exports went.
func (a *app) finish(r *run) {
	out := a.exported()
	var bad []*item
	for _, it := range r.queue {
		if it.state.Peek() != done {
			bad = append(bad, it)
		}
	}
	if len(bad) == 0 {
		a.phase.Set(saved)
		a.play(successSound)
		if len(out) == 1 {
			a.notify("Video saved", filepath.Base(out[0]))
		} else {
			a.notify(fmt.Sprintf("%d videos saved", len(out)), a.where())
		}
		return
	}

	problem := fmt.Sprintf("%d videos were not saved. The list says why.", len(bad))
	if len(bad) == 1 {
		problem = bad[0].problem.Peek()
		if len(out) > 0 && !strings.Contains(problem, bad[0].name()) {
			problem = fmt.Sprintf("“%s” was not saved. %s", bad[0].name(), problem)
		}
	}
	a.problem.Set(problem)
	if len(out) > 0 {
		a.phase.Set(saved)
		a.play(warningSound)
		a.notify(fmt.Sprintf("%d of %d videos saved", len(out), len(out)+len(bad)), problem)
		return
	}
	a.phase.Set(editing)
	a.play(errorSound)
	a.notify("Nothing was saved", problem)
}

// stopWork cancels opening or exporting. The videos already exported stay
// done, so that exporting again goes on with the others.
func (a *app) stopWork() {
	a.cancel()
	if a.video.Peek() == nil {
		a.reset()
		return
	}
	for _, it := range a.items.Peek() {
		if it.state.Peek() == working {
			it.state.Set(waiting)
		}
	}
	a.phase.Set(editing)
}

// changed notes that the videos done are not as they would be made now.
func (a *app) changed() {
	a.edition++
	a.requeue(a.items.Peek()...)
}

// requeue makes videos ready to export again.
func (a *app) requeue(items ...*item) {
	for _, it := range items {
		if it.state.Peek() != unreadable {
			it.state.Set(waiting)
		}
	}
	if a.phase.Peek() == saved {
		a.problem.Set("")
		a.phase.Set(editing)
	}
}

// left is how many videos an export would take.
func (a *app) left() int {
	n := 0
	for _, it := range a.items.Get() {
		if s := it.state.Get(); s == waiting || s == failed {
			n++
		}
	}
	return n
}
