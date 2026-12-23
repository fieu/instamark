// Package ffmpeg finds, downloads and runs ffmpeg.
package ffmpeg

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"os/exec"
	"strconv"
	"strings"
	"time"
)

// Run runs ffmpeg with input, and returns the time it wrote up to, which it
// reports on the way. Writing no picture at all is an error, though not to
// ffmpeg: a part of a video may lie where only its sound goes on.
func Run(ctx context.Context, program string, input []byte, progress func(time.Duration), args ...string) (time.Duration, error) {
	cmd := Command(ctx, program, append([]string{"-hide_banner", "-y", "-loglevel", "error", "-nostats", "-progress", "pipe:1"}, args...)...)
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
		return 0, errors.New("Could not export the video: " + LastLine(log.String(), err))
	}
	if frames == "0" {
		return 0, errors.New("Could not export the video: there is no picture in the part to keep.")
	}
	return at, nil
}

// Command is exec.CommandContext without a console window on Windows.
func Command(ctx context.Context, name string, args ...string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, name, args...)
	hideConsole(cmd)
	return cmd
}

// LastLine is the last line a failed program logged, or else its error.
func LastLine(log string, err error) string {
	lines := strings.Split(strings.TrimSpace(log), "\n")
	if last := lines[len(lines)-1]; last != "" {
		return last
	}
	return err.Error()
}
