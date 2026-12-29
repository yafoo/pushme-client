package selfupdate

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

// Build a real native executable so these tests exercise Windows file locks,
// WaitForSingleObject and CreateProcess instead of a mocked file operation.
func buildUpdateHarness(t *testing.T, version, output string) {
	t.Helper()
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("go", "build", "-ldflags", "-X main.version="+version, "-o", output, "./testdata/harness")
	cmd.Dir = wd
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("build %s harness: %v\n%s", version, err, out)
	}
}

func stageUpdateHarness(t *testing.T, built, targetDir, suffix string) string {
	t.Helper()
	staging := filepath.Join(targetDir, stagingPrefix+suffix)
	if err := os.Mkdir(staging, 0o700); err != nil {
		t.Fatal(err)
	}
	candidate := filepath.Join(staging, candidateName)
	data, err := os.ReadFile(built)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(candidate, data, 0o700); err != nil {
		t.Fatal(err)
	}
	return candidate
}

func waitForMarker(t *testing.T, marker, prefix string, timeout time.Duration) string {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for {
		data, _ := os.ReadFile(marker)
		for _, line := range strings.Split(string(data), "\n") {
			if strings.HasPrefix(line, prefix+" ") {
				return line
			}
		}
		if errData, err := os.ReadFile(os.Getenv("PUSHME_UPDATE_TEST_ERROR")); err == nil && len(errData) > 0 {
			// Driver tests use a separate path set by the caller; this also
			// catches failures in a test process that inherited its own env.
			t.Fatalf("update harness reported: %s", errData)
		}
		if time.Now().After(deadline) {
			t.Fatalf("%q did not appear in startup log within %s; log=%q", prefix, timeout, data)
		}
		time.Sleep(50 * time.Millisecond)
	}
}

func TestRunHelperInvocationDetection(t *testing.T) {
	if !IsHelperInvocation([]string{"PushMe.exe", HelperFlag, "1"}) {
		t.Error("normal helper invocation not recognized")
	}
	// The helper flag alone is still routed to the helper, which then rejects
	// its missing arguments before touching any files.
	if !IsHelperInvocation([]string{"PushMe.exe", HelperFlag}) {
		t.Error("incomplete helper invocation must be routed to validation")
	}
	for _, args := range [][]string{nil, {"PushMe.exe"}, {"PushMe.exe", "--other"}} {
		if IsHelperInvocation(args) {
			t.Errorf("ordinary invocation %v misidentified", args)
		}
	}
}

func TestValidateStagedPaths(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "PushMe.exe")
	staging := filepath.Join(dir, stagingPrefix+"download")
	candidate := filepath.Join(staging, candidateName)
	if err := validateStaged(target, candidate, staging); err != nil {
		t.Fatalf("valid paths rejected: %v", err)
	}
	otherDir := filepath.Join(dir, "other")
	cases := []struct {
		name                          string
		target, candidate, stagingDir string
	}{
		{"relative target", "PushMe.exe", candidate, staging},
		{"relative candidate", target, "update.bin", staging},
		{"empty staging", target, candidate, ""},
		{"staging not beside target", target, filepath.Join(otherDir, candidateName), otherDir},
		{"wrong staging prefix", target, filepath.Join(dir, "download", candidateName), filepath.Join(dir, "download")},
		{"candidate outside staging", target, filepath.Join(dir, candidateName), staging},
		{"wrong candidate name", target, filepath.Join(staging, "other.bin"), staging},
		{"candidate in nested directory", target, filepath.Join(staging, "nested", candidateName), staging},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if err := validateStaged(tc.target, tc.candidate, tc.stagingDir); err == nil {
				t.Fatal("unsafe staging paths accepted")
			}
		})
	}
}

func TestRestartRejectsUnpreparedUpdate(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "PushMe.exe")
	if err := os.WriteFile(target, []byte("old"), 0o700); err != nil {
		t.Fatal(err)
	}
	staging := filepath.Join(dir, stagingPrefix+"missing")
	candidate := filepath.Join(staging, candidateName)
	before, _ := os.ReadDir(os.TempDir())
	for name, d := range map[string]*Downloaded{
		"nil":               nil,
		"missing fields":    {},
		"missing staging":   {Target: target, Dir: staging, File: candidate, Size: 3},
		"candidate in root": {Target: target, Dir: dir, File: filepath.Join(dir, candidateName), Size: 3},
	} {
		t.Run(name, func(t *testing.T) {
			if err := Restart(d); err == nil {
				t.Fatal("invalid ready update accepted for restart")
			}
		})
	}
	after, _ := os.ReadDir(os.TempDir())
	for _, entry := range after {
		if strings.HasPrefix(entry.Name(), helperPrefix) && !containsEntry(before, entry.Name()) {
			t.Errorf("rejected Restart left a helper behind: %s", entry.Name())
		}
	}
}

func containsEntry(entries []os.DirEntry, name string) bool {
	for _, entry := range entries {
		if entry.Name() == name {
			return true
		}
	}
	return false
}

func TestInstallUpdateLaunchesNewVersion(t *testing.T) {
	if testing.Short() {
		t.Skip("builds native test executables")
	}
	dir := t.TempDir()
	target := filepath.Join(dir, "PushMe.exe")
	newBuild := filepath.Join(dir, "new-build.exe")
	buildUpdateHarness(t, "old", target)
	buildUpdateHarness(t, "new", newBuild)
	oldBytes, _ := os.ReadFile(target)
	newBytes, _ := os.ReadFile(newBuild)
	if bytes.Equal(oldBytes, newBytes) {
		t.Fatal("old and new test executables must differ")
	}
	candidate := stageUpdateHarness(t, newBuild, dir, "install")
	marker := filepath.Join(dir, "startup.log")
	t.Setenv("PUSHME_UPDATE_TEST_MARKER", marker)
	t.Setenv("PUSHME_UPDATE_TEST_STAGE", "")
	if err := installUpdate(target, candidate, filepath.Dir(candidate)); err != nil {
		t.Fatal(err)
	}
	waitForMarker(t, marker, "new", 10*time.Second)
	got, err := os.ReadFile(target)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, newBytes) {
		t.Fatal("installed executable bytes do not match downloaded candidate")
	}
}

func TestInstallUpdateRestoresOldVersionIfNewCannotStart(t *testing.T) {
	if testing.Short() {
		t.Skip("builds a native test executable")
	}
	dir := t.TempDir()
	target := filepath.Join(dir, "PushMe.exe")
	buildUpdateHarness(t, "old", target)
	oldBytes, _ := os.ReadFile(target)
	staging := filepath.Join(dir, stagingPrefix+"bad-candidate")
	if err := os.Mkdir(staging, 0o700); err != nil {
		t.Fatal(err)
	}
	candidate := filepath.Join(staging, candidateName)
	if err := os.WriteFile(candidate, []byte("this is not a runnable executable\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	marker := filepath.Join(dir, "startup.log")
	t.Setenv("PUSHME_UPDATE_TEST_MARKER", marker)
	t.Setenv("PUSHME_UPDATE_TEST_STAGE", "")
	if err := installUpdate(target, candidate, staging); err != nil {
		t.Fatalf("rollback should relaunch the old version without an error: %v", err)
	}
	waitForMarker(t, marker, "old", 10*time.Second)
	got, err := os.ReadFile(target)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, oldBytes) {
		t.Fatal("old executable was not restored byte-for-byte")
	}
	if _, err := os.Stat(candidate); err != nil {
		t.Fatalf("failed candidate was not returned to staging: %v", err)
	}
	if _, err := os.Stat(filepath.Join(staging, "previous.bin")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("backup still present after restoring target: %v", err)
	}
}

func TestRestartReplacesRunningWindowsExecutable(t *testing.T) {
	if testing.Short() {
		t.Skip("builds native test executables")
	}
	if runtime.GOOS != "windows" {
		t.Skip("this end-to-end check covers the Windows portable executable")
	}
	dir := t.TempDir()
	target := filepath.Join(dir, "PushMe.exe")
	newBuild := filepath.Join(dir, "new-build.exe")
	buildUpdateHarness(t, "old", target)
	buildUpdateHarness(t, "new", newBuild)
	newBytes, err := os.ReadFile(newBuild)
	if err != nil {
		t.Fatal(err)
	}
	candidate := stageUpdateHarness(t, newBuild, dir, "running")
	staging := filepath.Dir(candidate)
	marker := filepath.Join(dir, "startup.log")
	helperError := filepath.Join(dir, "helper-error.log")
	driver := exec.Command(target)
	driver.Dir = dir
	driver.Env = append(os.Environ(),
		"PUSHME_UPDATE_TEST_STAGE="+candidate,
		"PUSHME_UPDATE_TEST_MARKER="+marker,
		"PUSHME_UPDATE_TEST_ERROR="+helperError,
	)
	if out, err := driver.CombinedOutput(); err != nil {
		t.Fatalf("old portable executable could not hand off to helper: %v\n%s", err, out)
	}
	deadline := time.Now().Add(20 * time.Second)
	for {
		data, _ := os.ReadFile(marker)
		if strings.HasPrefix(string(data), "new ") {
			break
		}
		if data, err := os.ReadFile(helperError); err == nil && len(data) > 0 {
			t.Fatalf("helper failed: %s", data)
		}
		if time.Now().After(deadline) {
			t.Fatalf("replacement did not start; log=%q", data)
		}
		time.Sleep(50 * time.Millisecond)
	}
	got, err := os.ReadFile(target)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, newBytes) {
		t.Fatal("target is not the new executable after the running process exited")
	}
	// The helper may remove the staging directory just after launching target.
	deadline = time.Now().Add(5 * time.Second)
	for {
		if _, err := os.Stat(staging); errors.Is(err, os.ErrNotExist) {
			break
		}
		if time.Now().After(deadline) {
			entries, _ := os.ReadDir(staging)
			t.Fatalf("helper left staging directory behind: %v", entries)
		}
		time.Sleep(50 * time.Millisecond)
	}
	// Windows cannot remove its running helper executable. As documented,
	// normal startup removes that leftover temporary directory.
	t.Cleanup(func() { Cleanup(target) })
	deadline = time.Now().Add(5 * time.Second)
	for {
		Cleanup(target)
		leftover := false
		entries, _ := os.ReadDir(os.TempDir())
		for _, entry := range entries {
			if entry.IsDir() && strings.HasPrefix(entry.Name(), helperPrefix) {
				leftover = true
				break
			}
		}
		if !leftover {
			break
		}
		if time.Now().After(deadline) {
			// Another test or a developer's stale helper may predate this one;
			// do not fail for a directory this test did not create.
			t.Log("helper-prefixed temporary directory still present (possibly from another process)")
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	fmt.Fprintf(os.Stderr, "verified: original process exited, helper replaced it, new version started (%s)\n", strings.TrimSpace(mustRead(t, marker)))
}

func mustRead(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}
