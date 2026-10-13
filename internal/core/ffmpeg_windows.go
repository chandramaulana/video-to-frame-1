package core

import (
	"os/exec"
	"syscall"
)

// hideWindow mencegah jendela console ffmpeg muncul saat app berjalan sebagai GUI.
func hideWindow(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000} // CREATE_NO_WINDOW
}
