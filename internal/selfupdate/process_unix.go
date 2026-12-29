//go:build !windows

package selfupdate

import (
	"errors"
	"os"
	"os/exec"
	"syscall"
)

const helperExecutableName = "PushMe-update"

func setExecutableMode(path string, mode os.FileMode) error {
	perm := mode.Perm()
	if perm&0o111 == 0 {
		perm |= 0o100
	}
	return os.Chmod(path, perm)
}

func configureDetachedCommand(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
}

func processAlive(pid int) bool {
	if pid <= 0 {
		return false
	}
	err := syscall.Kill(pid, 0)
	return err == nil || errors.Is(err, syscall.EPERM)
}
