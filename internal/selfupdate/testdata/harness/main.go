// Command harness is a tiny stand-in for a PushMe portable executable in
// self-update tests. It can act as the old running app, the downloaded app, or
// the temporary update helper. Test-only behavior is enabled by environment
// variables so the replacement can be followed by its recorded startup.
package main

import (
	"fmt"
	"os"
	"path/filepath"

	"PushMe/internal/selfupdate"
)

// version is changed with -ldflags "-X main.version=old|new".
var version = "old"

func main() {
	if selfupdate.IsHelperInvocation(os.Args) {
		if err := selfupdate.RunHelper(os.Args[1:]); err != nil {
			fail(err)
		}
		return
	}
	if staged := os.Getenv("PUSHME_UPDATE_TEST_STAGE"); staged != "" {
		// Driver mode: run as the old portable executable and ask the real
		// updater to restart us from this staged candidate. Unset the trigger
		// before Restart so neither helper nor the replacement repeats it.
		_ = os.Unsetenv("PUSHME_UPDATE_TEST_STAGE")
		candidate, err := filepath.EvalSymlinks(staged)
		if err != nil {
			fail(err)
		}
		self, err := os.Executable()
		if err != nil {
			fail(err)
		}
		if self, err = filepath.EvalSymlinks(self); err != nil {
			fail(err)
		}
		info, err := os.Stat(candidate)
		if err != nil {
			fail(err)
		}
		err = selfupdate.Restart(&selfupdate.Downloaded{
			Target: self, Dir: filepath.Dir(candidate), File: candidate, Size: info.Size(),
		})
		if err != nil {
			fail(err)
		}
		return
	}
	if marker := os.Getenv("PUSHME_UPDATE_TEST_MARKER"); marker != "" {
		f, err := os.OpenFile(marker, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		_, _ = fmt.Fprintf(f, "%s pid=%d\n", version, os.Getpid())
		_ = f.Close()
	}
}

func fail(err error) {
	fail := os.Getenv("PUSHME_UPDATE_TEST_ERROR")
	if fail != "" {
		_ = os.WriteFile(fail, []byte(err.Error()), 0o600)
	}
	fmt.Fprintln(os.Stderr, err)
	os.Exit(1)
}
