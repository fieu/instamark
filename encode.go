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
	"slices"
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

// The least and the most that a limit typed instead may be.
const minLimit, maxLimit = 8, 250

// parseLimit reads a limit typed as a whole number of megabytes. ok is false
// for one that is not to be used.
func parseLimit(text string) (limit string, ok bool) {
	mb, err := strconv.Atoi(strings.TrimSpace(text))
	if err != nil || mb < minLimit || mb > maxLimit {
		return "", false
	}
	return strconv.Itoa(mb), true
}

// speeds are x264's presets to choose from, and the video chip.
var speeds = []choice{
	{onChip, "Fast"},
	{"medium", "Balanced"},
	{"slow", "Best quality"},
}

const defaultSpeed = "medium"

func nameOf(choices []choice, value string) string {
	for _, c := range choices {
		if c.value == value {
			return c.name
		}
	}
	return ""
}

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
	speed string // of speeds
	part  trim   // of the video to keep
}

func newEncoding(limit, speed string) encoding {
	mb, _ := strconv.ParseInt(limit, 10, 64)
	return encoding{limit: mb * 1_000_000, speed: speed}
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

// fitIn finds the bitrates that fill limit with length of the video, and the
// largest picture that is sharp at them. ok is false for a length too long.
func (v *video) fitIn(limit int64, length time.Duration) (f fit, ok bool) {
	seconds := length.Seconds()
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

// export writes the video, or the part of it that enc keeps, with mark over it
// at a point into the folder dir, or next to the original for "", and returns
// the new file's path. progress gets 0 to 1, or -1 when the length is unknown.
// Nothing is left behind if it fails or ctx is canceled.
//
// An HDR video stays one, unless it has to fit a limit: such files go to sites
// that want ordinary ones.
func (v *video) export(ctx context.Context, ffmpeg, dir string, mark *image.RGBA, at image.Point, enc encoding, progress func(float64)) (string, error) {
	hdr := v.transfer != "" && enc.limit == 0 && canHEVC(ctx, ffmpeg)
	var picture image.Image = mark
	if hdr {
		picture = toHDR(mark, v.transfer)
	}
	var markPNG bytes.Buffer
	if err := png.Encode(&markPNG, picture); err != nil {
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

	base, toYUV := normalize, "scale=out_range=tv"
	if v.matrix != "" {
		toYUV += ":out_color_matrix=" + v.matrix
	}
	var tags []string
	depth, planes := "", "yuv420"
	switch {
	case hdr:
		depth, planes = "10", "yuv420p10"
		base += ",format=yuv420p10"
		tags = []string{"-color_primaries", "bt2020", "-color_trc", v.transfer, "-colorspace", "bt2020nc", "-color_range", "tv"}
	case v.transfer != "":
		toYUV = "scale=out_range=tv:out_color_matrix=bt709"
		base += "," + toSDR(v.transfer) + "," + toYUV + ",format=yuv420p"
		tags = []string{"-color_primaries", "bt709", "-color_trc", "bt709", "-colorspace", "bt709", "-color_range", "tv"}
	}
	seek, source, stop := enc.part.cut()
	filter := fmt.Sprintf("%s%s[v];[1:v]%s,format=yuva420p%s[m];[v][m]overlay=%d:%d:format=%s", source, base, toYUV, depth, at.X, at.Y, planes)
	// run encodes to output with args, whose progress goes from one fraction of the
	// whole to another. What is shown never goes back, as ffmpeg's does a little
	// at times, and a pass done again would.
	shown, length := 0.0, enc.part.length(v.duration)
	tags = append(tags, stop...)
	run := func(filter string, from, to float64, output string, args ...string) error {
		args = append(append(slices.Clone(seek), "-i", v.path, "-f", "png_pipe", "-i", "pipe:0",
			"-filter_complex", filter+"[out]", "-map", "[out]"), append(args, append(tags, output)...)...)
		_, err := runFFmpeg(ctx, ffmpeg, markPNG.Bytes(), func(at time.Duration) {
			if length > 0 {
				shown = max(shown, from+(to-from)*min(1, max(0, float64(at)/float64(length))))
				progress(shown)
			}
		}, args...)
		return err
	}
	progress(-1)
	usual := []string{"-map", "0:a:0?", "-c:a", "aac", "-b:a", "256k", "-movflags", "+faststart"}
	inSoftware := software(enc.speed, hdr)
	if enc.limit == 0 {
		var chip []string
		if enc.speed == onChip {
			chip = v.hardware(ctx, ffmpeg, hdr)
		}
		// A chip may still refuse a video, such as a very large one.
		if chip == nil || run(filter, 0, 1, tmp.Name(), append(chip, usual...)...) != nil {
			if ctx.Err() != nil {
				return "", ctx.Err()
			}
			if err := run(filter, 0, 1, tmp.Name(), append(inSoftware, usual...)...); err != nil {
				return "", err
			}
		}
		return publish(tmp.Name(), dir, v.path)
	}

	if v.duration == 0 {
		if v.duration, err = runFFmpeg(ctx, ffmpeg, nil, func(time.Duration) {}, "-i", v.path, "-map", "0:V:0", "-c", "copy", "-f", "null", "-"); err != nil {
			return "", err
		}
		length = enc.part.length(v.duration)
	}
	tooLong := fmt.Errorf("“%s” is too long to fit in %d MB. Choose a larger file size.", filepath.Base(v.path), enc.limit/1_000_000)
	f, ok := v.fitIn(enc.limit, length)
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
		err := run(filter, 0, start, tmp.Name(), append(append(inSoftware, usual...), "-fs", strconv.FormatInt(enc.limit*11/10, 10))...)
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
	// The chips hit a size less well, and look worse at a small one.
	// The pass is the video's only: newer ffmpegs look for a log of the sound too.
	pass := func(n int, bits int64) []string {
		return []string{"-c:v", "libx264", "-preset", inSoftware[3], "-pix_fmt", "yuv420p", "-b:v", strconv.FormatInt(bits, 10), "-pass:v", strconv.Itoa(n), "-passlogfile", filepath.Join(logs, "pass")}
	}
	middle := start + (1-start)*0.4
	if err := run(filter, start, middle, "-", append(pass(1, f.video), "-an", "-f", "null")...); err != nil {
		return "", err
	}
	for bits := f.video; bits > 0; {
		if err := run(filter, middle, 1, tmp.Name(), append(pass(2, bits), "-map", "0:a:0?", "-ac", "2", "-c:a", "aac", "-b:a", strconv.FormatInt(f.audio, 10),
			"-movflags", "+faststart")...); err != nil {
			return "", err
		}
		size, ok := fits()
		if ok {
			return publish(tmp.Name(), dir, v.path)
		}
		// x264 misses at times, in short videos above all.
		over := float64(size-enc.limit) * 8 / length.Seconds()
		bits = min(int64(float64(bits)*0.95), bits-int64(over*1.1))
		if bits < leastBitrate/4 {
			break
		}
	}
	return "", tooLong
}

// runFFmpeg runs ffmpeg with input, and returns the time it wrote up to, which
// it reports on the way. Writing no picture at all is an error, though not to
// ffmpeg: a part of a video may lie where only its sound goes on.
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
	frames := ""
	for lines := bufio.NewScanner(stdout); lines.Scan(); {
		if n, ok := strings.CutPrefix(lines.Text(), "frame="); ok {
			frames = n
		}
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
	if frames == "0" {
		return 0, errors.New("Could not export the video: there is no picture in the part to keep.")
	}
	return at, nil
}
