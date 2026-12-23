package video

import (
	"bytes"
	"context"
	"math"
	"runtime"
	"strconv"
	"sync"

	"instamark/internal/ffmpeg"
)

// Two of the speeds of an encoding. The others are more of the presets of x264.
const (
	OnChip       = "hardware" // uses the computer's video chip
	DefaultSpeed = "medium"   // a preset
)

// software is how the processor encodes at a speed.
func software(speed string, hdr bool) []string {
	if speed == OnChip {
		speed = "superfast" // where there is no chip to use
	}
	if !hdr {
		return []string{"-c:v", "libx264", "-preset", speed, "-crf", "18", "-pix_fmt", "yuv420p"}
	}
	// x265 takes longer at a preset than x264.
	preset := map[string]string{"superfast": "ultrafast", "veryfast": "superfast", "medium": "veryfast", "slow": "medium"}[speed]
	return []string{"-c:v", "libx265", "-preset", preset, "-crf", "20", "-x265-params", "log-level=error", "-pix_fmt", "yuv420p10le", "-tag:v", "hvc1"}
}

// chips are the encoders of the video chips a system may have, to try in this
// order, and the quality to ask of each.
var chips = map[string][][]string{
	"darwin": {{"videotoolbox", "-q:v", "65"}, {"videotoolbox"}}, // Intel Macs take only a bitrate
	"windows": {
		{"nvenc", "-preset", "p4", "-rc", "vbr", "-cq", "20", "-b:v", "0"},
		{"qsv", "-global_quality", "20"},
		{"amf", "-rc", "cqp", "-qp_i", "20", "-qp_p", "22"},
	},
}

// chipFound keeps which of chips works with an ffmpeg, or -1.
var chipFound sync.Map

// hardware is how the computer's video chip encodes v, or nil without one that
// works, which only trying tells.
func (v *Video) hardware(ctx context.Context, program string, hdr bool) []string {
	args := func(chip []string) []string {
		codec, format := []string{"-c:v", "h264_" + chip[0]}, []string{"-pix_fmt", "nv12"}
		if hdr {
			codec, format = []string{"-c:v", "hevc_" + chip[0]}, []string{"-profile:v", "main10", "-pix_fmt", "p010le", "-tag:v", "hvc1"}
		}
		if len(chip) == 1 {
			bits := 0.15 * float64(v.Size.X*v.Size.Y) * math.Min(v.FPS, 60)
			codec = append(codec, "-b:v", strconv.Itoa(int(bits)))
		}
		return append(append(codec, chip[1:]...), format...)
	}
	type key struct {
		program string
		hdr     bool
	}
	candidates := chips[runtime.GOOS]
	found, ok := chipFound.Load(key{program, hdr})
	if !ok {
		found = -1
		for i, chip := range candidates {
			trial := append([]string{"-v", "error", "-f", "lavfi", "-i", "color=s=640x360:r=30:d=0.2"}, args(chip)...)
			if ffmpeg.Command(ctx, program, append(trial, "-f", "null", "-")...).Run() == nil {
				found = i
				break
			}
			if ctx.Err() != nil {
				return nil
			}
		}
		chipFound.Store(key{program, hdr}, found)
	}
	if found.(int) < 0 {
		return nil
	}
	return args(candidates[found.(int)])
}

// canHEVC tells whether an ffmpeg can write HDR.
func canHEVC(ctx context.Context, program string) bool {
	out, err := ffmpeg.Command(ctx, program, "-hide_banner", "-encoders").Output()
	return err == nil && bytes.Contains(out, []byte(" libx265 "))
}
