package selfupdate

import (
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// HelperFlag is consumed by main before the GUI and single-instance lock start.
const HelperFlag = "--pushme-apply-update"

const helperWaitTimeout = 60 * time.Second

// IsHelperInvocation reports whether this process is the temporary helper
// launched by Restart rather than a normal PushMe instance.
func IsHelperInvocation(args []string) bool {
	return len(args) > 1 && args[1] == HelperFlag
}

// Restart copies the running executable to a temporary helper, starts it,
// and returns so the caller can quit PushMe. The helper waits for this
// process to exit, swaps in the downloaded executable, and starts PushMe.
func Restart(d *Downloaded) error {
	if d == nil || d.Target == "" || d.Dir == "" || d.File == "" {
		return errors.New("没有已下载的更新文件")
	}
	target, err := resolveTarget(d.Target)
	if err != nil {
		return err
	}
	if err := validateStaged(target, d.File, d.Dir); err != nil {
		return err
	}
	if info, err := os.Stat(d.File); err != nil || !info.Mode().IsRegular() || info.Size() != d.Size {
		return errors.New("已下载的更新文件不存在或不完整，请重新下载")
	}
	helperDir, err := os.MkdirTemp("", helperPrefix)
	if err != nil {
		return fmt.Errorf("无法创建更新助手临时目录：%w", err)
	}
	cleanupHelper := true
	defer func() {
		if cleanupHelper {
			_ = os.RemoveAll(helperDir)
		}
	}()
	helper := filepath.Join(helperDir, helperExecutableName)
	if err := copyRunningExecutable(target, helper); err != nil {
		return fmt.Errorf("无法准备更新助手：%w", err)
	}
	cmd, err := startApplication(helper, HelperFlag, strconv.Itoa(os.Getpid()), target, d.File, d.Dir)
	if err != nil {
		return fmt.Errorf("无法启动更新助手：%w", err)
	}
	cleanupHelper = false
	// The helper is with the OS now. It will exit by itself after the swap.
	_ = cmd.Process.Release()
	return nil
}

// RunHelper validates its private invocation and applies the prepared update.
// main passes os.Args[1:]. It never opens a window or starts the GUI.
func RunHelper(args []string) error {
	if len(args) != 5 || args[0] != HelperFlag {
		return errors.New("更新助手参数无效")
	}
	pid, err := strconv.Atoi(args[1])
	if err != nil || pid <= 0 {
		return errors.New("更新助手的进程号无效")
	}
	target, candidate, staging := args[2], args[3], args[4]
	if err := validateStaged(target, candidate, staging); err != nil {
		return err
	}
	info, err := os.Stat(candidate)
	if err != nil || !info.Mode().IsRegular() || info.Size() <= 0 {
		return errors.New("已下载的更新文件不存在或无效")
	}
	if err := waitForProcessExit(pid, helperWaitTimeout); err != nil {
		return err
	}
	if err := installUpdate(target, candidate, staging); err != nil {
		return err
	}
	// The new executable is already starting at this point. Cleanup failure
	// is harmless: the next normal startup removes the staging directory.
	if staging != "" {
		_ = os.RemoveAll(staging)
	}
	// On Unix the helper can remove its own temporary copy. Windows can only
	// release the directory once this process exits, so normal startup also
	// cleans helperPrefix under os.TempDir.
	if self, err := os.Executable(); err == nil {
		_ = os.RemoveAll(filepath.Dir(self))
	}
	return nil
}

func validateStaged(target, candidate, staging string) error {
	for label, value := range map[string]string{"程序": target, "下载文件": candidate, "临时目录": staging} {
		if value == "" || !filepath.IsAbs(value) {
			return fmt.Errorf("%s路径无效", label)
		}
	}
	target = filepath.Clean(target)
	candidate = filepath.Clean(candidate)
	staging = filepath.Clean(staging)
	if filepath.Dir(target) != filepath.Dir(staging) || !strings.HasPrefix(filepath.Base(staging), stagingPrefix) {
		return errors.New("更新临时目录不在程序目录中")
	}
	if filepath.Dir(candidate) != staging || filepath.Base(candidate) != candidateName {
		return errors.New("更新文件不在本次下载的临时目录中")
	}
	return nil
}

func waitForProcessExit(pid int, timeout time.Duration) error {
	deadline := time.Now().Add(timeout)
	for processAlive(pid) {
		if time.Now().After(deadline) {
			return errors.New("等待旧版本退出超时，更新已取消；原程序未改动")
		}
		time.Sleep(50 * time.Millisecond)
	}
	return nil
}

func installUpdate(target, candidate, staging string) error {
	backup := filepath.Join(staging, "previous.bin")
	// Everything here is on the same filesystem as target. The old file is
	// kept until the new one has been moved into place and launched.
	if err := renameWithRetry(target, backup); err != nil {
		return fmt.Errorf("无法替换程序，原程序未改动：%w", err)
	}
	if err := renameWithRetry(candidate, target); err != nil {
		if rollbackErr := renameWithRetry(backup, target); rollbackErr != nil {
			return fmt.Errorf("无法替换程序（%v），且无法自动恢复；原程序保存在 %s（%v）", err, backup, rollbackErr)
		}
		return fmt.Errorf("无法替换程序，已恢复原版本：%w", err)
	}
	cmd, err := startApplication(target)
	if err != nil {
		// Start failed: put the downloaded copy back in staging, restore the
		// old executable and try to leave the user with the old version open.
		if moveErr := renameWithRetry(target, candidate); moveErr != nil {
			return fmt.Errorf("新版本启动失败（%v），且无法移回新文件（%v）；原程序保存在 %s", err, moveErr, backup)
		}
		if rollbackErr := renameWithRetry(backup, target); rollbackErr != nil {
			return fmt.Errorf("新版本启动失败（%v），且无法恢复原程序（%v）；原程序保存在 %s", err, rollbackErr, backup)
		}
		if _, restartErr := startApplication(target); restartErr != nil {
			return fmt.Errorf("新版本启动失败（%v），已恢复原程序但重启失败（%v），请手动打开 %s", err, restartErr, target)
		}
		return nil
	}
	_ = cmd.Process.Release()
	log.Printf("更新完成：%s", target)
	return nil
}

func renameWithRetry(from, to string) error {
	var err error
	for attempt := 0; attempt < 12; attempt++ {
		if err = os.Rename(from, to); err == nil {
			return nil
		}
		time.Sleep(time.Duration(attempt+1) * 50 * time.Millisecond)
	}
	return err
}

func copyRunningExecutable(source, dest string) error {
	in, err := os.Open(source)
	if err != nil {
		return err
	}
	defer in.Close()
	info, err := in.Stat()
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() {
		return errors.New("当前程序不是普通可执行文件")
	}
	out, err := os.OpenFile(dest, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o700)
	if err != nil {
		return err
	}
	_, copyErr := io.Copy(out, in)
	if copyErr == nil {
		copyErr = out.Sync()
	}
	if closeErr := out.Close(); copyErr == nil {
		copyErr = closeErr
	}
	if copyErr != nil {
		return copyErr
	}
	return setExecutableMode(dest, info.Mode())
}

func startApplication(path string, args ...string) (*exec.Cmd, error) {
	cmd := exec.Command(path, args...)
	cmd.Dir = filepath.Dir(path)
	configureDetachedCommand(cmd)
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	return cmd, nil
}
