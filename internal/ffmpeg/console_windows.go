package ffmpeg

import (
	"os/exec"
	"syscall"
)

// hideConsole keeps ffmpeg from opening a console window.
func hideConsole(cmd *exec.Cmd) { cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true} }
