package main

import (
	"io/fs"
	"strings"
	"syscall"
)

// hidden goes by the name, as elsewhere, and by the file's attribute, which the
// recycle bin of a drive has too.
func hidden(e fs.DirEntry) bool {
	if strings.HasPrefix(e.Name(), ".") {
		return true
	}
	info, err := e.Info()
	if err != nil {
		return false
	}
	data, ok := info.Sys().(*syscall.Win32FileAttributeData)
	return ok && data.FileAttributes&syscall.FILE_ATTRIBUTE_HIDDEN != 0
}
