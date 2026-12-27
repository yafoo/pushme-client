package setting

import (
	"os"
	"path/filepath"
	"testing"
)

func TestStoreCreatesAndReloadsSettings(t *testing.T) {
	path := filepath.Join(t.TempDir(), "nested", "setting.json")
	store, err := NewStore(path)
	if err != nil {
		t.Fatal(err)
	}
	if got := store.Get(); !got.Api.Enable || got.Api.Port != "3010" {
		t.Fatalf("unexpected defaults: %#v", got.Api)
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatal(err)
	}
	cfg := store.Get()
	cfg.Api.Port = "39123"
	cfg.Host.Enable = true
	cfg.Host.Ip = "127.0.0.1"
	cfg.Host.Port = "3100"
	cfg.Host.PushKey = "test-key"
	if err := store.Save(cfg); err != nil {
		t.Fatal(err)
	}
	reloaded, err := NewStore(path)
	if err != nil {
		t.Fatal(err)
	}
	if got := reloaded.Get(); got.Api.Port != "39123" || got.Host.PushKey != "test-key" {
		t.Fatalf("settings did not persist: %#v", got)
	}
}

func TestStoreRejectsInvalidPortAndIncompleteHost(t *testing.T) {
	store, err := NewStore(filepath.Join(t.TempDir(), "setting.json"))
	if err != nil {
		t.Fatal(err)
	}
	bad := store.Get()
	bad.Api.Port = "not-a-port"
	if err := store.Save(bad); err == nil {
		t.Fatal("expected invalid port error")
	}
	bad = store.Get()
	bad.Host.Enable = true
	if err := store.Save(bad); err == nil {
		t.Fatal("expected incomplete host error")
	}
	if store.Get().Host.Enable {
		t.Fatal("invalid settings changed the live snapshot")
	}
	bad = store.Get()
	bad.Host = HostType{Enable: true, Ip: "https://push.example.com", Port: "3100", PushKey: "key", Tls: "无证书"}
	if err := store.Save(bad); err == nil {
		t.Fatal("expected host URL with scheme to be rejected")
	}
	bad = store.Get()
	bad.Repost.Enable = true
	bad.Repost.Url = "  "
	if err := store.Save(bad); err == nil {
		t.Fatal("expected enabled repost with an empty URL to be rejected")
	}
	if store.Get().Host.Enable || store.Get().Repost.Enable {
		t.Fatal("rejected settings changed the live snapshot")
	}
}

func TestStorePersistsAndNormalizesTheme(t *testing.T) {
	path := filepath.Join(t.TempDir(), "setting.json")
	store, err := NewStore(path)
	if err != nil {
		t.Fatal(err)
	}
	if got := store.Get().System.Theme; got != ThemeSystem {
		t.Fatalf("default theme = %q, want %q", got, ThemeSystem)
	}
	cfg := store.Get()
	cfg.System.Theme = ThemeDark
	if err := store.Save(cfg); err != nil {
		t.Fatal(err)
	}
	reloaded, err := NewStore(path)
	if err != nil {
		t.Fatal(err)
	}
	if got := reloaded.Get().System.Theme; got != ThemeDark {
		t.Fatalf("reloaded theme = %q, want %q", got, ThemeDark)
	}

	// Settings written before the appearance option existed follow the OS.
	legacy := filepath.Join(t.TempDir(), "legacy.json")
	if err := os.WriteFile(legacy, []byte(`{"api":{"port":"3010"},"system":{"enable":true}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	old, err := NewStore(legacy)
	if err != nil {
		t.Fatal(err)
	}
	if got := old.Get().System.Theme; got != ThemeSystem || !old.Get().System.Enable {
		t.Fatalf("legacy system settings = %#v", old.Get().System)
	}
	cfg = old.Get()
	cfg.System.Theme = "unknown"
	if err := old.Save(cfg); err != nil {
		t.Fatal(err)
	}
	if got := old.Get().System.Theme; got != ThemeSystem {
		t.Fatalf("unknown theme normalized to %q, want %q", got, ThemeSystem)
	}
}
