//go:build !windows

package collector

import (
	"os/exec"
	"syscall"
)

func configureBrowser(cmd *exec.Cmd) {
	// Put the browser in its own process group so a cancelled run can take
	// down every renderer it spawned, not just the parent.
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
}

// hideWindow is a no-op off Windows: there is no window to hide.
func hideWindow(cmd *exec.Cmd) {}

// killBrowserTree terminates the browser process group.
func killBrowserTreePosix(cmd *exec.Cmd) {
	if cmd == nil || cmd.Process == nil {
		return
	}
	_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
}
