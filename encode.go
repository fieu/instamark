package main

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// choice is one of the options of a menu: the value saved, and its name.
type choice struct{ value, name string }

// limits are the file sizes to choose from, in megabytes of a million bytes,
// the smaller of the two that sites may mean.
var limits = []choice{
	{"", "Original quality"},
	{"10", "Under 10 MB"},
	{"20", "Under 20 MB"},
	{"50", "Under 50 MB"},
}

// speeds are x264's presets to choose from.
var speeds = []choice{
	{"superfast", "Fastest, looks roughest"},
	{"veryfast", "Fast"},
	{"medium", "Balanced"},
	{"slow", "Slowest, looks best"},
}

const defaultSpeed = "medium"

// valid returns value if it is one of choices, else the fallback.
func valid(choices []choice, value, fallback string) string {
	for _, c := range choices {
		if c.value == value {
			return value
		}
	}
	return fallback
}

// encoding is how to write a video.
type encoding struct {
	limit int64  // the most bytes the file may have, or 0
	speed string // an x264 preset
}

func newEncoding(limit, speed string) encoding {
	mb, _ := strconv.ParseInt(limit, 10, 64)
	return encoding{mb * 1_000_000, speed}
}

// fit is what a video is reduced to for a limit.
type fit struct {
	video, audio int64 // bits per second
	size         image.Point
	fps          float64
}

const (
	leastBitrate = 110_000 // of a video still worth watching
	goodBits     = 0.045   // per pixel, for a sharp picture
	ampleBits    = 0.1     // per pixel, where the usual quality may fit
	leastSide    = 240     // pixels
)

// fitIn finds the bitrates that fill limit, and the largest picture that is
// sharp at them. ok is false for a video too long.
func (v *video) fitIn(limit int64) (f fit, ok bool) {
	seconds := v.duration.Seconds()
	// The container describes each frame, and each piece of sound.
	overhead := 3000 + seconds*(v.fps*10+47*8)
	total := (float64(limit)*0.985 - overhead) * 8 / seconds
	if total < leastBitrate {
		return fit{}, false
	}
	audio := min(128_000, max(32_000, total*0.12))
	f = fit{video: int64(total - audio), audio: int64(audio), size: v.size, fps: v.fps}
	w, h := float64(v.size.X), float64(v.size.Y)
	sharp := func() float64 { return float64(f.video) / (w * h * f.fps * goodBits) }
	if sharp() < 1 {
		f.fps = min(f.fps, 30)
	}
	k := min(1, max(math.Sqrt(sharp()), leastSide/min(w, h)))
	if k < 1 {
		even := func(v float64) int { return max(2, int(math.Round(v*k/2))*2) }
		f.size = image.Pt(even(w), even(h))
	}
	return f, true
}

// export writes the video with mark over it at a point into the folder dir, or
// next to the original for "", and returns the new file's path. progress gets 0 to 1, or -1 when the length
// is unknown. Nothing is left behind if it fails or ctx is canceled.
func (v *video) export(ctx context.Context, ffmpeg, dir string, mark image.Image, at image.Point, enc encoding, progress func(float64)) (string, error) {
	var markPNG bytes.Buffer
	if err := png.Encode(&markPNG, mark); err != nil {
		return "", err
	}
	if dir == "" {
		dir = filepath.Dir(v.path)
	}
	tmp, err := os.CreateTemp(dir, ".instamark-*.mp4")
	if err != nil {
		return "", fmt.Errorf("Could not save in “%s”: %w", filepath.Base(dir), err)
	}
	tmp.Close()
	defer os.Remove(tmp.Name())

	toYUV := "scale=out_range=tv"
	if v.matrix != "" {
		toYUV += ":out_color_matrix=" + v.matrix
	}
	filter := fmt.Sprintf("[0:V:0]%s[v];[1:v]%s,format=yuva420p[m];[v][m]overlay=%d:%d", normalize, toYUV, at.X, at.Y)
	// run encodes with args, whose progress goes from one fraction of the
	// whole to another. What is shown never goes back, as ffmpeg's does a little
	// at times, and a pass done again would.
	shown := 0.0
	run := func(filter string, from, to float64, args ...string) error {
		args = append([]string{"-i", v.path, "-f", "png_pipe", "-i", "pipe:0",
			"-filter_complex", filter + "[out]", "-map", "[out]",
			"-c:v", "libx264", "-preset", enc.speed, "-pix_fmt", "yuv420p"}, args...)
		_, err := runFFmpeg(ctx, ffmpeg, markPNG.Bytes(), func(at time.Duration) {
			if v.duration > 0 {
				shown = max(shown, from+(to-from)*min(1, max(0, float64(at)/float64(v.duration))))
				progress(shown)
			}
		}, args...)
		return err
	}
	progress(-1)
	usual := []string{"-map", "0:a:0?", "-crf", "18", "-c:a", "aac", "-b:a", "256k", "-movflags", "+faststart"}
	if enc.limit == 0 {
		if err := run(filter, 0, 1, append(usual, tmp.Name())...); err != nil {
			return "", err
		}
		return publish(tmp.Name(), dir, v.path)
	}

	if v.duration == 0 {
		if v.duration, err = runFFmpeg(ctx, ffmpeg, nil, func(time.Duration) {}, "-i", v.path, "-map", "0:V:0", "-c", "copy", "-f", "null", "-"); err != nil {
			return "", err
		}
	}
	tooLong := fmt.Errorf("“%s” is too long to fit in %d MB. Choose a larger file size.", filepath.Base(v.path), enc.limit/1_000_000)
	f, ok := v.fitIn(enc.limit)
	if !ok {
		return "", tooLong
	}
	fits := func() (int64, bool) {
		info, err := os.Stat(tmp.Name())
		if err != nil {
			return 0, false
		}
		return info.Size(), info.Size() <= enc.limit
	}
	start := 0.0
	if float64(f.video) > ampleBits*float64(v.size.X*v.size.Y)*v.fps {
		// A short video may fit as it is, smaller than one made to fill the
		// limit. ffmpeg stops soon after the limit if not, which some versions
		// call an error.
		start = 0.4
		err := run(filter, 0, start, append(usual, "-fs", strconv.FormatInt(enc.limit*11/10, 10), tmp.Name())...)
		size, ok := fits()
		if err != nil && (ctx.Err() != nil || size <= enc.limit) {
			return "", err
		}
		if ok {
			return publish(tmp.Name(), dir, v.path)
		}
	}

	// Two passes: the first finds where the video needs its bits.
	if f.fps < v.fps {
		filter += fmt.Sprintf(",fps=%g", f.fps)
	}
	if f.size != v.size {
		filter += fmt.Sprintf(",scale=%d:%d:flags=lanczos", f.size.X, f.size.Y)
	}
	logs, err := os.MkdirTemp("", "instamark-")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(logs)
	pass := func(n int, bits int64) []string {
		return []string{"-b:v", strconv.FormatInt(bits, 10), "-pass", strconv.Itoa(n), "-passlogfile", filepath.Join(logs, "pass")}
	}
	middle := start + (1-start)*0.4
	if err := run(filter, start, middle, append(pass(1, f.video), "-an", "-f", "null", "-")...); err != nil {
		return "", err
	}
	for bits := f.video; bits > 0; {
		if err := run(filter, middle, 1, append(pass(2, bits), "-map", "0:a:0?", "-ac", "2", "-c:a", "aac", "-b:a", strconv.FormatInt(f.audio, 10),
			"-movflags", "+faststart", tmp.Name())...); err != nil {
			return "", err
		}
		size, ok := fits()
		if ok {
			return publish(tmp.Name(), dir, v.path)
		}
		// x264 misses at times, in short videos above all.
		over := float64(size-enc.limit) * 8 / v.duration.Seconds()
		bits = min(int64(float64(bits)*0.95), bits-int64(over*1.1))
		if bits < leastBitrate/4 {
			break
		}
	}
	return "", tooLong
}

// runFFmpeg runs ffmpeg with input, and returns the time it wrote up to, which
// it reports on the way.
func runFFmpeg(ctx context.Context, ffmpeg string, input []byte, progress func(time.Duration), args ...string) (time.Duration, error) {
	cmd := command(ctx, ffmpeg, append([]string{"-hide_banner", "-y", "-loglevel", "error", "-nostats", "-progress", "pipe:1"}, args...)...)
	var log bytes.Buffer
	cmd.Stdin, cmd.Stderr = bytes.NewReader(input), &log
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return 0, err
	}
	if err := cmd.Start(); err != nil {
		return 0, err
	}
	var at time.Duration
	for lines := bufio.NewScanner(stdout); lines.Scan(); {
		us, ok := strings.CutPrefix(lines.Text(), "out_time_us=")
		if n, err := strconv.ParseInt(us, 10, 64); ok && err == nil {
			at = time.Duration(n) * time.Microsecond
			progress(at)
		}
	}
	if err := cmd.Wait(); err != nil {
		if ctx.Err() != nil {
			return 0, ctx.Err()
		}
		return 0, errors.New("Could not export the video: " + lastLine(log.String(), err))
	}
	return at, nil
}
