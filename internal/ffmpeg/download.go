package ffmpeg

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"slices"
)

// Version is the one that Download gets.
const Version = "9.1"

// build is a zip archive with a static ffmpeg to download.
type build struct {
	url, sha256 string
	from        string // the site, as people know it
	megabytes   int    // of the archive
}

var (
	windowsBuild = build{"https://github.com/GyanD/codexffmpeg/releases/download/9.1/ffmpeg-9.1-essentials_build.zip", "b9bbbb3acece000cbeec994f856649354e52c773807841e78908374b24d658fd", "github.com/GyanD/codexffmpeg", 119}

	builds = map[string]build{
		"darwin/arm64":  {"https://ffmpeg.martin-riedl.de/download/macos/arm64/1795207104_9.1/ffmpeg.zip", "1f66e9a690a7f1c9e60b012379f8869c11818d1797f45b21dbb2f2564ba61ae1", "ffmpeg.martin-riedl.de", 29},
		"darwin/amd64":  {"https://ffmpeg.martin-riedl.de/download/macos/amd64/1795212433_9.1/ffmpeg.zip", "35b3d82cccc2c1d644d49d15f5e57eb913a08ef68f798042c90eecec62c51f1e", "ffmpeg.martin-riedl.de", 34},
		"windows/amd64": windowsBuild,
		"windows/arm64": windowsBuild, // Windows on ARM runs x64 programs
	}
)

// cachedAt is where Download puts the ffmpeg of a version in cacheDir.
func cachedAt(cacheDir, version string) string {
	name := "ffmpeg-" + version
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	return filepath.Join(cacheDir, name)
}

// Find returns the ffmpeg that Download put in cacheDir, or "" if there is none
// that works. One installed on the computer is never used, as other versions
// may take the arguments differently.
func Find(ctx context.Context, cacheDir string) string {
	cached := cachedAt(cacheDir, Version)
	out, err := Command(ctx, cached, "-hide_banner", "-encoders").Output()
	if err != nil || !bytes.Contains(out, []byte(" libx264 ")) {
		return ""
	}
	return cached
}

// Source tells what Download gets for this system: from which site, and how
// many megabytes.
func Source() (from string, megabytes int) {
	b := builds[runtime.GOOS+"/"+runtime.GOARCH]
	return b.from, b.megabytes
}

// Download puts ffmpeg in cacheDir and returns its path, reporting progress
// from 0 to 1. One that is there by now, as after canceling late, is used as it is.
func Download(ctx context.Context, cacheDir string, progress func(float64)) (string, error) {
	if path := Find(ctx, cacheDir); path != "" {
		return path, nil
	}
	b, ok := builds[runtime.GOOS+"/"+runtime.GOARCH]
	if !ok {
		return "", errors.New("Instamark has no ffmpeg for this system.")
	}
	if err := b.download(ctx, cachedAt(cacheDir, Version), progress); err != nil {
		return "", fmt.Errorf("Could not download ffmpeg: %w", err)
	}
	path := Find(ctx, cacheDir)
	if err := ctx.Err(); err != nil {
		return "", err
	}
	if path == "" {
		return "", errors.New("ffmpeg was downloaded but does not run. Something on this computer, such as an antivirus program, may be blocking it.")
	}
	os.Remove(cachedAt(cacheDir, "6.1.1")) // which earlier versions downloaded
	return path, nil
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

	files, err := zip.NewReader(archive, counter.done)
	if err != nil {
		return err
	}
	i := slices.IndexFunc(files.File, func(f *zip.File) bool {
		name := path.Base(f.Name)
		return name == "ffmpeg" || name == "ffmpeg.exe"
	})
	if i < 0 {
		return errors.New("there is no ffmpeg in the file")
	}
	packed, err := files.File[i].Open()
	if err != nil {
		return err
	}
	defer packed.Close()
	program, err := os.CreateTemp(filepath.Dir(dst), "ffmpeg-*")
	if err != nil {
		return err
	}
	defer os.Remove(program.Name())
	_, err = io.Copy(program, packed)
	if err = errors.Join(err, program.Close()); err != nil {
		return err
	}
	if err := os.Chmod(program.Name(), 0o755); err != nil {
		return err
	}
	if err := ctx.Err(); err != nil { // canceled while it was unpacked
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
