package main

import (
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"image"
	"image/draw"
	"image/png"
	"io"
	"io/fs"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"time"

	xdraw "golang.org/x/image/draw"
)

// build is a gzipped static ffmpeg to download where none is installed.
type build struct{ url, sha256 string }

const releaseURL = "https://github.com/eugeneware/ffmpeg-static/releases/download/b6.1.1/"

var (
	windowsBuild = build{releaseURL + "ffmpeg-win32-x64.gz", "8883a3dffbd0a16cf4ef95206ea05283f78908dbfb118f73c83f4951dcc06d77"}

	builds = map[string]build{
		"darwin/arm64":  {releaseURL + "ffmpeg-darwin-arm64.gz", "8923876afa8db5585022d7860ec7e589af192f441c56793971276d450ed3bbfa"},
		"darwin/amd64":  {releaseURL + "ffmpeg-darwin-x64.gz", "929b375c1182d956c51f7ac25e0b2b0411fb01f6f407aa15c9758efeb4242106"},
		"windows/amd64": windowsBuild,
		"windows/arm64": windowsBuild, // Windows on ARM runs x64 programs
	}
)

func command(ctx context.Context, name string, args ...string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, name, args...)
	hideConsole(cmd)
	return cmd
}

// installedFFmpeg lists where an installed ffmpeg may be. Apps opened from
// Finder do not get the shell's PATH, so Homebrew's directories are named.
func installedFFmpeg() []string {
	var paths []string
	if p, err := exec.LookPath("ffmpeg"); err == nil {
		paths = append(paths, p)
	}
	if runtime.GOOS != "windows" {
		paths = append(paths, "/opt/homebrew/bin/ffmpeg", "/usr/local/bin/ffmpeg")
	}
	return paths
}

// findFFmpeg returns the first installed ffmpeg that can export, else the one
// in cacheDir, which it downloads if needed, reporting progress from 0 to 1.
func findFFmpeg(ctx context.Context, installed []string, cacheDir string, progress func(float64)) (string, error) {
	name := "ffmpeg-6.1.1"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	cached := filepath.Join(cacheDir, name)
	for _, path := range append(installed, cached) {
		out, err := command(ctx, path, "-hide_banner", "-encoders").Output()
		if err == nil && bytes.Contains(out, []byte(" libx264 ")) {
			return path, nil
		}
	}
	if err := ctx.Err(); err != nil {
		return "", err
	}
	b, ok := builds[runtime.GOOS+"/"+runtime.GOARCH]
	if !ok {
		return "", errors.New("Instamark needs ffmpeg. Install it, then try again.")
	}
	if err := b.download(ctx, cached, progress); err != nil {
		return "", fmt.Errorf("Could not download ffmpeg: %w", err)
	}
	return cached, nil
}

// download puts the program at dst, only once its archive has the hash
// expected and it is whole.
func (b build) download(ctx context.Context, dst string, progress func(float64)) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, b.url, nil)
	if err != nil {
		return err
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("the server answered %s", res.Status)
	}

	archive, err := os.CreateTemp(filepath.Dir(dst), "download-*")
	if err != nil {
		return err
	}
	defer os.Remove(archive.Name())
	defer archive.Close()
	hash := sha256.New()
	counter := &progressWriter{total: res.ContentLength, report: progress}
	if _, err := io.Copy(io.MultiWriter(archive, hash, counter), res.Body); err != nil {
		return err
	}
	if hex.EncodeToString(hash.Sum(nil)) != b.sha256 {
		return errors.New("the file is not the one expected")
	}

	if _, err := archive.Seek(0, io.SeekStart); err != nil {
		return err
	}
	unzip, err := gzip.NewReader(archive)
	if err != nil {
		return err
	}
	program, err := os.CreateTemp(filepath.Dir(dst), "ffmpeg-*")
	if err != nil {
		return err
	}
	defer os.Remove(program.Name())
	_, err = io.Copy(program, unzip)
	if err = errors.Join(err, program.Close()); err != nil {
		return err
	}
	if err := os.Chmod(program.Name(), 0o755); err != nil {
		return err
	}
	return os.Rename(program.Name(), dst)
}

type progressWriter struct {
	done, total int64
	percent     int64
	report      func(float64)
}

func (w *progressWriter) Write(p []byte) (int, error) {
	w.done += int64(len(p))
	if w.total > 0 {
		if percent := w.done * 100 / w.total; percent != w.percent {
			w.percent = percent
			w.report(float64(percent) / 100)
		}
	}
	return len(p), nil
}

// video is an opened video.
type video struct {
	path     string
	size     image.Point   // as exported
	duration time.Duration // 0 when unknown
	fps      float64
	matrix   string      // the color matrix it is tagged with, or ""
	transfer string      // hlg or pq in an HDR video, or ""
	at       float64     // the time of frame, in seconds
	frame    *image.RGBA // an early frame, no larger than maxPreview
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

// openVideo reads a frame of the video, a second in, past a fade from black,
// or the first of a shorter one.
func openVideo(ctx context.Context, ffmpeg, path string) (*video, error) {
	if _, err := os.Stat(path); err != nil {
		return nil, fmt.Errorf("“%s” cannot be found.", filepath.Base(path))
	}
	var out, log bytes.Buffer
	var at float64
	for _, at = range []float64{1, 0} {
		out.Reset()
		log.Reset()
		cmd := command(ctx, ffmpeg, "-hide_banner", "-nostdin", "-ss", fmt.Sprint(at), "-i", path,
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
	v := &video{path: path, size: img.Bounds().Size(), fps: 30, at: at}
	if m := fpsTag.FindStringSubmatch(log.String()); m != nil {
		if fps, err := strconv.ParseFloat(m[1], 64); err == nil && fps > 0 {
			v.fps = fps
		}
	}
	if m := durationLine.FindStringSubmatch(log.String()); m != nil {
		v.duration, _ = time.ParseDuration(fmt.Sprintf("%sh%sm%s.%ss", m[1], m[2], m[3], m[4]))
	}
	if m := matrixTag.FindStringSubmatch(log.String()); m != nil {
		v.matrix = strings.TrimSuffix(m[1], "nc")
	}
	k := min(1, maxPreview/float64(max(v.size.X, v.size.Y)))
	v.frame = image.NewRGBA(image.Rect(0, 0, max(1, int(float64(v.size.X)*k)), max(1, int(float64(v.size.Y)*k))))
	if m := transferTag.FindStringSubmatch(log.String()); m != nil {
		v.transfer, v.matrix = m[1], "bt2020"
		if v.frame, err = v.frameAt(ctx, ffmpeg, at); err != nil {
			return nil, err
		}
		return v, nil
	}
	xdraw.ApproxBiLinear.Scale(v.frame, v.frame.Bounds(), img, img.Bounds(), draw.Src, nil)
	return v, nil
}

func lastLine(log string, err error) string {
	lines := strings.Split(strings.TrimSpace(log), "\n")
	if last := lines[len(lines)-1]; last != "" {
		return last
	}
	return err.Error()
}

// publish renames tmp to the first free name in dir after original. It claims
// the name by creating the file, so it never replaces one that exists.
func publish(tmp, dir, original string) (string, error) {
	if err := os.Chmod(tmp, 0o644); err != nil { // CreateTemp's are private
		return "", err
	}
	name := filepath.Base(original)
	base := filepath.Join(dir, strings.TrimSuffix(name, filepath.Ext(name))+"-instamark")
	for i := 1; ; i++ {
		path := base + ".mp4"
		if i > 1 {
			path = fmt.Sprintf("%s-%d.mp4", base, i)
		}
		f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL, 0o644)
		if errors.Is(err, fs.ErrExist) {
			continue
		}
		if err != nil {
			return "", err
		}
		f.Close()
		if err := os.Rename(tmp, path); err != nil {
			os.Remove(path)
			return "", err
		}
		return path, nil
	}
}
