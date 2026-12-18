//go:build windows

package platform

import (
	"errors"
	"fmt"
	"testing"
	"time"

	"golang.org/x/sys/windows/registry"
)

func TestRemoveLegacyRunEntriesReplacesOnlyOldPushMe(t *testing.T) {
	base := fmt.Sprintf(`Software\PushMeClientTests-%d`, time.Now().UnixNano())
	runPath := base + `\Run`
	approvedPath := base + `\Approved`
	run, _, err := registry.CreateKey(registry.CURRENT_USER, runPath, registry.ALL_ACCESS)
	if err != nil {
		t.Fatal(err)
	}
	approved, _, err := registry.CreateKey(registry.CURRENT_USER, approvedPath, registry.ALL_ACCESS)
	if err != nil {
		run.Close()
		t.Fatal(err)
	}
	defer func() {
		run.Close()
		approved.Close()
		_ = registry.DeleteKey(registry.CURRENT_USER, runPath)
		_ = registry.DeleteKey(registry.CURRENT_USER, approvedPath)
		_ = registry.DeleteKey(registry.CURRENT_USER, base)
	}()

	removed := map[string]string{
		"pushme":                 `C:\Users\Someone\Desktop\PushMe.exe`,
		"legacy-quoted":          `"C:\Program Files\PushMe\PushMe.exe" --old`,
		"legacy-client":          `C:\Old\push-me-client.exe`,
		"com.yafoo.pushmeclient": `"D:\Apps\PushMe.exe" --mygo-opened-at-login`,
	}
	kept := map[string]string{
		"com.yafoo.pushme": `"D:\Apps\PushMe.exe" --mygo-opened-at-login`,
		"unrelated":        `C:\Tools\other.exe`,
		"pushme-other":     `C:\Tools\other.exe`,
	}
	for name, command := range removed {
		if err := run.SetStringValue(name, command); err != nil {
			t.Fatal(err)
		}
		if err := approved.SetBinaryValue(name, []byte{2, 0, 0, 0}); err != nil {
			t.Fatal(err)
		}
	}
	for name, command := range kept {
		if err := run.SetStringValue(name, command); err != nil {
			t.Fatal(err)
		}
		if err := approved.SetBinaryValue(name, []byte{2, 0, 0, 0}); err != nil {
			t.Fatal(err)
		}
	}

	if err := removeLegacyRunEntries(runPath, approvedPath); err != nil {
		t.Fatal(err)
	}
	for name := range removed {
		if _, _, err := run.GetStringValue(name); !errors.Is(err, registry.ErrNotExist) {
			t.Fatalf("legacy Run value %q was not removed: %v", name, err)
		}
		if _, _, err := approved.GetValue(name, nil); !errors.Is(err, registry.ErrNotExist) {
			t.Fatalf("legacy approval state %q was not removed: %v", name, err)
		}
	}
	for name, want := range kept {
		got, _, err := run.GetStringValue(name)
		if err != nil || got != want {
			t.Fatalf("Run value %q changed: got %q, %v; want %q", name, got, err, want)
		}
		if _, _, err := approved.GetValue(name, nil); err != nil {
			t.Fatalf("approval state %q was removed: %v", name, err)
		}
	}
}

func TestLegacyAutostartCommandDetection(t *testing.T) {
	for command, want := range map[string]bool{
		`C:\Users\alice\Desktop\PushMe.exe`:                 true,
		`"C:\Program Files\PushMe\PushMe.exe" --old-option`: true,
		`C:\Legacy\push-me-client.exe`:                      true,
		`"D:\Apps\PushMe.exe" --mygo-opened-at-login`:       false,
		`C:\Tools\not-pushme.exe`:                           false,
		`C:\Tools\helper.exe "C:\Desktop\PushMe.exe"`:       false,
		`C:\Tools\PushMe.exe.backup`:                        false,
		``:                                                  false,
	} {
		if got := isLegacyPushMeAutostart(command); got != want {
			t.Errorf("isLegacyPushMeAutostart(%q) = %v, want %v", command, got, want)
		}
	}
}

func TestPreviousMyGoAutostartRequiresBothOldNameAndOwnedCommand(t *testing.T) {
	for _, test := range []struct {
		name, command string
		want          bool
	}{
		{"com.yafoo.pushmeclient", `"D:\Apps\PushMe.exe" --mygo-opened-at-login`, true},
		{"COM.YAFOO.PUSHMEclient", `"D:\Apps\PushMe.exe" --mygo-opened-at-login`, true},
		{"com.yafoo.pushme", `"D:\Apps\PushMe.exe" --mygo-opened-at-login`, false},
		{"com.yafoo.pushmeclient", `C:\Tools\other.exe --mygo-opened-at-login`, false},
		{"com.yafoo.pushmeclient", `"D:\Apps\PushMe.exe"`, false},
	} {
		if got := isPreviousMyGoAutostart(test.name, test.command); got != test.want {
			t.Errorf("isPreviousMyGoAutostart(%q, %q) = %v, want %v", test.name, test.command, got, test.want)
		}
	}
}
