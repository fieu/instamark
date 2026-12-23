//go:build !windows

package main

import (
	"io/fs"
	"strings"
)

func hidden(e fs.DirEntry) bool { return strings.HasPrefix(e.Name(), ".") }
