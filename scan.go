package main

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

// videoTypes are the extensions of the files taken as videos from a dialog or
// a folder.
var videoTypes = []string{"mp4", "mov", "m4v", "mkv", "webm", "avi", "mpg", "mpeg", "ts", "mts", "wmv", "flv", "3gp"}

// ofType tells whether a file has one of the extensions.
func ofType(path string, extensions []string) bool {
	return slices.Contains(extensions, strings.TrimPrefix(strings.ToLower(filepath.Ext(path)), "."))
}

func isFolder(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}

// ownExport matches the names that publish gives.
var ownExport = regexp.MustCompile(`-instamark(-\d+)?\.mp4$`)

// videosIn lists the videos in a folder and those inside it, in name order. It
// leaves out hidden files, earlier exports, and what links lead to. The error
// joins those of the folders it could not read, or is ctx's.
func videosIn(ctx context.Context, dir string) (videos []string, err error) {
	entries, readErr := os.ReadDir(dir)
	if readErr != nil {
		err = fmt.Errorf("Could not read the folder “%s”: %w", filepath.Base(dir), reason(readErr))
	}
	for _, e := range entries {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		path := filepath.Join(dir, e.Name())
		if hidden(e) {
			continue
		}
		if e.IsDir() {
			inside, insideErr := videosIn(ctx, path)
			videos, err = append(videos, inside...), errors.Join(err, insideErr)
		} else if e.Type().IsRegular() && ofType(path, videoTypes) && !ownExport.MatchString(e.Name()) {
			videos = append(videos, path)
		}
	}
	return videos, err
}

// reason is err without the path, which the message around it names.
func reason(err error) error {
	if p, ok := errors.AsType[*fs.PathError](err); ok {
		return p.Err
	}
	return err
}

// addFrom adds videos and those in folders to the list, and then calls done.
// Folders may take a while to read, so it does that on a goroutine.
func (a *app) addFrom(paths []string, done func()) {
	ctx, cancel := context.WithCancel(a.life)
	a.stopScan = cancel
	a.scanning.Set(true)
	a.activity.Set("Looking for videos…")
	a.progress.Set(-1)
	if a.phase.Peek() == empty {
		a.phase.Set(opening)
	}
	a.jobs.Go(func() {
		var videos, problems []string
		for _, path := range paths {
			if !isFolder(path) {
				videos = append(videos, path)
				continue
			}
			inside, err := videosIn(ctx, path)
			videos = append(videos, inside...)
			if err != nil {
				problems = append(problems, strings.Split(err.Error(), "\n")...)
			} else if len(inside) == 0 {
				problems = append(problems, fmt.Sprintf("There are no videos to add in “%s”.", filepath.Base(path)))
			}
		}
		a.ctx.Post(func() {
			if ctx.Err() != nil {
				return
			}
			a.endScan()
			if a.phase.Peek() == opening {
				a.phase.Set(empty)
			}
			if len(videos) > 0 {
				a.add(videos)
			}
			if n := len(problems); n > 1 {
				a.fail(fmt.Sprintf("%s There was a problem with %d more.", problems[0], n-1))
			} else if n == 1 {
				a.fail(problems[0])
			}
			done()
		})
	})
}

// endScan stops looking for videos in folders.
func (a *app) endScan() {
	a.stopScan()
	a.scanning.Set(false)
}
