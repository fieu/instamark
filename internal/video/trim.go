package video

import (
	"strconv"
	"time"
)

// Trim is the part of a video to keep, all of it for the zero value. The start
// is before the end.
type Trim struct{ Start, End time.Duration } // an End of 0 is the video's

// Length is how long the part of a video of a duration is, or 0 when unknown.
func (t Trim) Length(duration time.Duration) time.Duration {
	if t.End > 0 {
		duration = t.End
	}
	return max(0, duration-t.Start)
}

// StartingAt moves the start in a video of a duration, keeping at least least.
// The end goes back to the video's if it is not after the new start.
func (t Trim) StartingAt(at, duration, least time.Duration) Trim {
	t.Start = max(0, min(at, duration-least))
	if t.End < t.Start+least {
		t.End = 0
	}
	return t
}

// EndingAt moves the end likewise.
func (t Trim) EndingAt(at, duration, least time.Duration) Trim {
	t.End = max(at, least)
	if t.Start > t.End-least {
		t.Start = 0
	}
	if t.End >= duration {
		t.End = 0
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
func (t Trim) cut() (input []string, filter string, output []string) {
	seconds := func(d time.Duration) string { return strconv.FormatFloat(d.Seconds(), 'f', 3, 64) }
	filter = "[0:V:0]"
	if t.Start > 0 {
		early := min(t.Start, 5*time.Second)
		input = []string{"-noaccurate_seek", "-itsoffset", "-" + seconds(early), "-ss", seconds(t.Start - early)}
		filter = "nullsrc=s=16x16:r=1/1000000[start];[start][0:V:0]streamselect=inputs=2:map=1,trim=start=0,"
		output = []string{"-af", "atrim=start=0"}
	}
	if t.End > 0 {
		// The length goes with the output, as chapters past the end stay
		// otherwise. The last frame may be meant to last beyond it.
		length := seconds(t.End - t.Start)
		output = append(output, "-t", length, "-bsf:v", "setts=pts=PTS:dts=DTS:duration='min(DURATION,"+length+"/TB-PTS)'")
	}
	return input, filter, output
}
