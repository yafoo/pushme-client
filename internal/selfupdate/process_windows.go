//go:build windows

package selfupdate

import (
	"errors"
	"os"
	"os/exec"
	"syscall"
)

// Windows executable lookup requires the .exe extension for the copied
// helper, even when the complete path is supplied.
const helperExecutableName = "PushMe-update.exe"

func setExecutableMode(path string, mode os.FileMode) error {
	// Windows executability comes from the PE header, not file permissions.
	return nil
}

func configureDetachedCommand(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
}

// processAlive opens the old process with SYNCHRONIZE and waits for zero
// milliseconds. WaitForSingleObject handles both a running process and one
// that has already exited; an inaccessible PID is treated as no longer ours.
func processAlive(pid int) bool {
	if pid <= 0 {
		return false
	}
	handle, err := syscall.OpenProcess(0x00100000, false, uint32(pid))
	if err != nil {
		if errors.Is(err, syscall.ERROR_ACCESS_DENIED) {
			return true
		}
		return false
	}
	defer syscall.CloseHandle(handle)
	event, err := syscall.WaitForSingleObject(handle, 0)
	return err == nil && event == syscall.WAIT_TIMEOUT
}
