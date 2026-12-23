// Package video opens videos and exports them with a picture over them.
package video

import (
	"bytes"
	"context"
	"fmt"
	"image"
	"image/draw"
	"image/png"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	xdraw "golang.org/x/image/draw"

	"instamark/internal/ffmpeg"
)

// Video is an opened video.
type Video struct {
	Path     string
	Size     image.Point   // as exported
	Duration time.Duration // 0 when unknown
	FPS      float64
	matrix   string      // the color matrix it is tagged with, or ""
	transfer string      // hlg or pq in an HDR video, or ""
	At       float64     // the time of Frame, in seconds
	Frame    *image.RGBA // an early frame, no larger than maxPreview
}

const maxPreview = 1200

// normalize makes frames what players show, for the preview and the export
// alike: square pixels, limited range, and the even dimensions H.264 needs, at
// the cost of a row or column of odd ones. ffmpeg has already turned them
// upright.
const normalize = "scale=round(iw*sar):ih:out_range=tv,setsar=1,crop=trunc(iw/2)*2:trunc(ih/2)*2:0:0"

var (
	durationLine = regexp.MustCompile(`Duration: (\d+):(\d+):(\d+)\.(\d+)`)
	fpsTag       = regexp.MustCompile(`Video: .*?([\d.]+) fps`)
	matrixTag    = regexp.MustCompile(`Video: .*?\((?:[a-z]+, )?(bt709|bt2020nc)[,/)]`)
	transferTag  = regexp.MustCompile(`Video: .*?/(arib-std-b67|smpte2084)[,)]`)
)

// Open reads a frame of the video, a second in, past a fade from black, or the
// first of a shorter one.
func Open(ctx context.Context, program, path string) (*Video, error) {
	if _, err := os.Stat(path); err != nil {
		return nil, fmt.Errorf("“%s” cannot be found.", filepath.Base(path))
	}
	var out, log bytes.Buffer
	var at float64
	for _, at = range []float64{1, 0} {
		out.Reset()
		log.Reset()
		cmd := ffmpeg.Command(ctx, program, "-hide_banner", "-nostdin", "-ss", fmt.Sprint(at), "-i", path,
			"-map", "0:V:0", "-frames:v", "1", "-vf", normalize, "-f", "image2pipe", "-c:v", "png", "-")
		cmd.Stdout, cmd.Stderr = &out, &log
		if err := cmd.Run(); err == nil && out.Len() > 0 {
			break
		}
		if err := ctx.Err(); err != nil {
			return nil, err
		}
	}
	img, err := png.Decode(&out)
	if err != nil {
		return nil, fmt.Errorf("“%s” is not a video Instamark can read.", filepath.Base(path))
	}
	v := &Video{Path: path, Size: img.Bounds().Size(), FPS: 30, At: at}
	if m := fpsTag.FindStringSubmatch(log.String()); m != nil {
		if fps, err := strconv.ParseFloat(m[1], 64); err == nil && fps > 0 {
			v.FPS = fps
		}
	}
	if m := durationLine.FindStringSubmatch(log.String()); m != nil {
		v.Duration, _ = time.ParseDuration(fmt.Sprintf("%sh%sm%s.%ss", m[1], m[2], m[3], m[4]))
	}
	if m := matrixTag.FindStringSubmatch(log.String()); m != nil {
		v.matrix = strings.TrimSuffix(m[1], "nc")
	}
	k := min(1, maxPreview/float64(max(v.Size.X, v.Size.Y)))
	v.Frame = image.NewRGBA(image.Rect(0, 0, max(1, int(float64(v.Size.X)*k)), max(1, int(float64(v.Size.Y)*k))))
	if m := transferTag.FindStringSubmatch(log.String()); m != nil {
		v.transfer, v.matrix = m[1], "bt2020"
		if v.Frame, err = v.FrameAt(ctx, program, at); err != nil {
			return nil, err
		}
		return v, nil
	}
	xdraw.ApproxBiLinear.Scale(v.Frame, v.Frame.Bounds(), img, img.Bounds(), draw.Src, nil)
	return v, nil
}

// FrameAt reads the video's frame at a time, the size of v.Frame.
func (v *Video) FrameAt(ctx context.Context, program string, seconds float64) (*image.RGBA, error) {
	size := v.Frame.Rect.Size()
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
			"-ss", strconv.FormatFloat(max(0, seconds-back), 'f', 3, 64), "-i", v.Path,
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
