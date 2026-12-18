//go:build windows

package platform

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"PushMe/constant"

	"golang.org/x/sys/windows/registry"
)

const (
	legacyRunKey            = `Software\Microsoft\Windows\CurrentVersion\Run`
	legacyApprovedRunKey    = `Software\Microsoft\Windows\CurrentVersion\Explorer\StartupApproved\Run`
	mygoLoginArgument       = "--mygo-opened-at-login"
	previousMyGoApplication = "com.yafoo.pushmeclient"
)

// RemoveLegacyShortcuts removes the shortcuts created by the Wails version.
// It intentionally leaves the executable, settings and message database alone.
func RemoveLegacyShortcuts() error {
	return removeLegacyFiles(legacyShortcutPaths())
}

func removeLegacyFiles(paths []string) error {
	var errs []error
	for _, name := range paths {
		if err := os.Remove(name); err != nil && !errors.Is(err, os.ErrNotExist) {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

// RemoveLegacyAutostart removes obsolete registrations left by Wails and by
// MyGo builds that used the previous application identifier. MyGo owns the
// current registration through SetOpenAtLogin, which uses the identifier from
// mygo.json and the --mygo-opened-at-login argument. The old Wails client used
// the "pushme" value and a Startup-folder shortcut.
func RemoveLegacyAutostart() error {
	return errors.Join(
		removeLegacyFiles(legacyStartupShortcutPaths()),
		removeLegacyRunEntries(legacyRunKey, legacyApprovedRunKey),
	)
}

// removeLegacyRunEntries removes only obsolete PushMe registrations: entries
// that target a PushMe binary and were not written by the current MyGo build,
// plus entries written under the previous MyGo identifier. Unrelated values,
// including ones whose names happen to collide with an old build, are left
// untouched.
func removeLegacyRunEntries(runKeyPath, approvedKeyPath string) error {
	run, err := registry.OpenKey(registry.CURRENT_USER, runKeyPath, registry.QUERY_VALUE|registry.SET_VALUE)
	if errors.Is(err, registry.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("打开旧版开机启动项失败: %w", err)
	}
	defer run.Close()
	names, err := run.ReadValueNames(-1)
	if err != nil {
		return fmt.Errorf("读取旧版开机启动项失败: %w", err)
	}
	var errs []error
	var removed []string
	for _, name := range names {
		command, _, readErr := run.GetStringValue(name)
		if readErr != nil || (!isLegacyPushMeAutostart(command) && !isPreviousMyGoAutostart(name, command)) {
			continue
		}
		if deleteErr := run.DeleteValue(name); deleteErr != nil && !errors.Is(deleteErr, registry.ErrNotExist) {
			errs = append(errs, fmt.Errorf("删除旧版开机启动项 %q 失败: %w", name, deleteErr))
			continue
		}
		removed = append(removed, name)
	}
	if len(removed) == 0 {
		return errors.Join(errs...)
	}
	// Task Manager records an enabled/disabled state under the same value
	// name. Remove that stale state along with the Run entry.
	approved, err := registry.OpenKey(registry.CURRENT_USER, approvedKeyPath, registry.SET_VALUE)
	if err == nil {
		defer approved.Close()
		for _, name := range removed {
			if deleteErr := approved.DeleteValue(name); deleteErr != nil && !errors.Is(deleteErr, registry.ErrNotExist) {
				errs = append(errs, fmt.Errorf("清理旧版启动项状态 %q 失败: %w", name, deleteErr))
			}
		}
	} else if !errors.Is(err, registry.ErrNotExist) {
		errs = append(errs, fmt.Errorf("打开旧版启动项状态失败: %w", err))
	}
	return errors.Join(errs...)
}

func isLegacyPushMeAutostart(command string) bool {
	if strings.Contains(strings.ToLower(command), mygoLoginArgument) {
		return false
	}
	return isPushMeExecutable(command)
}

func isPreviousMyGoAutostart(name, command string) bool {
	return strings.EqualFold(name, previousMyGoApplication) &&
		strings.Contains(strings.ToLower(command), mygoLoginArgument) &&
		isPushMeExecutable(command)
}

func isPushMeExecutable(command string) bool {
	exe := commandExecutable(command)
	if exe == "" {
		return false
	}
	switch strings.ToLower(filepath.Base(exe)) {
	case "pushme.exe", "push-me-client.exe", "pushmeclient.exe":
		return true
	default:
		return false
	}
}

// commandExecutable extracts argv[0] using the same quoting rules as a
// Windows command line. Legacy Wails entries quote paths with spaces; older
// third-party entries are commonly an unquoted path without spaces.
func commandExecutable(command string) string {
	command = strings.TrimSpace(command)
	if command == "" {
		return ""
	}
	if command[0] == '"' {
		if end := strings.IndexByte(command[1:], '"'); end >= 0 {
			return command[1 : end+1]
		}
		return strings.Trim(command, `"`)
	}
	if end := strings.IndexAny(command, " \t"); end >= 0 {
		return command[:end]
	}
	return command
}

func legacyStartupShortcutPaths() []string {
	startup := filepath.Join(constant.UserDir, "AppData", "Roaming", "Microsoft", "Windows", "Start Menu", "Programs", "Startup")
	return []string{
		filepath.Join(startup, constant.LnkName),
		filepath.Join(startup, "push-me-client.lnk"),
	}
}

func legacyShortcutPaths() []string {
	startup := legacyStartupShortcutPaths()
	programs := filepath.Join(constant.UserDir, "AppData", "Roaming", "Microsoft", "Windows", "Start Menu", "Programs")
	return append(startup, filepath.Join(programs, constant.LnkName))
}
