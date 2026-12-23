package ffmpeg

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"instamark/internal/mediatest"
)

// TestMain lets the test program stand in for an ffmpeg that runs.
func TestMain(m *testing.M) {
	if os.Getenv("INSTAMARK_FAKE_FFMPEG") != "" {
		fmt.Println(" V....D libx264 ")
		return
	}
	os.Exit(m.Run())
}

// zipped makes an archive as the builds come in, with a program and more.
func zipped(t *testing.T, name, program string) []byte {
	t.Helper()
	var archive bytes.Buffer
	w := zip.NewWriter(&archive)
	for _, f := range [][2]string{{"doc/ffmpeg.html", "a page"}, {"bin/ffprobe.exe", "another program"}, {name, program}} {
		out, err := w.Create(f[0])
		if err != nil {
			t.Fatal(err)
		}
		out.Write([]byte(f[1]))
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return archive.Bytes()
}

func TestDownload(t *testing.T) {
	archive := zipped(t, "ffmpeg-9.1/bin/ffmpeg.exe", "a program")
	sum := sha256.Sum256(archive)
	status := http.StatusOK
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(status)
		w.Write(archive)
	}))
	defer server.Close()

	dir := t.TempDir()
	dst := filepath.Join(dir, "ffmpeg")
	bad := build{url: server.URL, sha256: strings.Repeat("0", 64)}
	good := build{url: server.URL, sha256: hex.EncodeToString(sum[:])}
	if err := bad.download(t.Context(), dst, func(float64) {}); err == nil {
		t.Error("a file with another hash is accepted")
	}
	status = http.StatusNotFound
	if err := good.download(t.Context(), dst, func(float64) {}); err == nil {
		t.Error("an error page is accepted")
	}
	status = http.StatusOK
	ctx, cancel := context.WithCancel(t.Context())
	if err := good.download(ctx, dst, func(p float64) {
		if p == 1 {
			cancel() // the archive is here, and still to be unpacked
		}
	}); err == nil {
		t.Error("goes on after it was canceled")
	}
	if n := mediatest.Files(t, dir); len(n) != 0 {
		t.Errorf("files left: %v", n)
	}
	if err := good.download(t.Context(), dst, func(float64) {}); err != nil {
		t.Fatal(err)
	}
	if data, _ := os.ReadFile(dst); string(data) != "a program" {
		t.Errorf("downloaded %q", data)
	}

	archive = zipped(t, "README", "no program")
	sum = sha256.Sum256(archive)
	if err := (build{url: server.URL, sha256: hex.EncodeToString(sum[:])}).download(t.Context(), dst, func(float64) {}); err == nil {
		t.Error("an archive without ffmpeg is accepted")
	}
}

// TestNewerFFmpeg has the build that an earlier version of the app downloaded.
func TestNewerFFmpeg(t *testing.T) {
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	newer, err := os.ReadFile(self)
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("INSTAMARK_FAKE_FFMPEG", "1")
	archive := zipped(t, "ffmpeg", string(newer))
	online, asked := false, 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		asked++
		if !online {
			w.WriteHeader(http.StatusNotFound)
		}
		w.Write(archive)
	}))
	defer server.Close()
	platform := runtime.GOOS + "/" + runtime.GOARCH
	real, had := builds[platform]
	t.Cleanup(func() {
		if delete(builds, platform); had {
			builds[platform] = real
		}
	})
	sum := sha256.Sum256(archive)
	builds[platform] = build{url: server.URL, sha256: hex.EncodeToString(sum[:])}

	dir := t.TempDir()
	exe := ""
	if runtime.GOOS == "windows" {
		exe = ".exe"
	}
	old := filepath.Join(dir, "ffmpeg-6.1.1"+exe)
	os.WriteFile(old, []byte("an old program"), 0o700)
	if path := Find(t.Context(), dir); path != "" || asked != 0 {
		t.Errorf("found %q with only the old build, and asked the server %d times", path, asked)
	}
	if _, err := Download(t.Context(), dir, func(float64) {}); err == nil {
		t.Error("an error page is accepted")
	}
	if _, err := os.Stat(old); err != nil {
		t.Error("a failed download removes the old build")
	}
	online = true
	path, err := Download(t.Context(), dir, func(float64) {})
	if err != nil {
		t.Fatal(err)
	}
	if data, _ := os.ReadFile(path); !bytes.Equal(data, newer) {
		t.Errorf("downloaded %d bytes, want %d", len(data), len(newer))
	}
	was, wasAsked := path, asked
	if path, err := Download(t.Context(), dir, func(float64) {}); path != was || err != nil || asked != wasAsked {
		t.Errorf("got %q, %v when it was there, and asked the server %d times more", path, err, asked-wasAsked)
	}
	if got, want := mediatest.Files(t, dir), []string{"ffmpeg-9.1" + exe}; !slices.Equal(got, want) {
		t.Errorf("files %v, want %v", got, want)
	}

	archive = zipped(t, "ffmpeg", "not a program")
	sum = sha256.Sum256(archive)
	builds[platform] = build{url: server.URL, sha256: hex.EncodeToString(sum[:])}
	if path, err := Download(t.Context(), t.TempDir(), func(float64) {}); path != "" || err == nil || !strings.Contains(err.Error(), "does not run") {
		t.Errorf("got %q, %v for an ffmpeg that does not run", path, err)
	}
}
