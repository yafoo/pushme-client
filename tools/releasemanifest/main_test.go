package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func shaOf(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func TestGenerateManifestWithBothMirrors(t *testing.T) {
	dir := t.TempDir()
	winPath := filepath.Join(dir, "PushMe 5.0.0 windows amd64.exe")
	macPath := filepath.Join(dir, "PushMe-5.0.0-macos-arm64")
	winData := []byte("windows portable executable")
	macData := []byte("mac executable")
	for path, data := range map[string][]byte{winPath: winData, macPath: macData} {
		if err := os.WriteFile(path, data, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	notes := filepath.Join(dir, "notes.txt")
	if err := os.WriteFile(notes, []byte("  修复若干问题\r\n新增数据详情。 \r\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(dir, "update.json")
	var log bytes.Buffer
	err := generate([]string{
		"-version", "5.0.0", "-notes-file", notes, "-out", out,
		"-asset", "darwin-arm64=" + macPath,
		"-asset", "windows-amd64=" + winPath,
	}, &log)
	if err != nil {
		t.Fatal(err)
	}
	var got manifest
	data, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(data, &got); err != nil {
		t.Fatalf("invalid generated JSON: %v\n%s", err, data)
	}
	if got.Version != "v5.0.0" || got.Notes != "修复若干问题\n新增数据详情。" {
		t.Errorf("release = %#v", got)
	}
	giteeBase := "https://gitee.com/yafu/pushme-client/releases/download/v5.0.0/"
	githubBase := "https://github.com/yafoo/pushme-client/releases/download/v5.0.0/"
	want := map[string]asset{
		"windows-amd64": {
			Size: int64(len(winData)), SHA256: shaOf(winData),
			Mirrors: []string{giteeBase + "PushMe%205.0.0%20windows%20amd64.exe", githubBase + "PushMe%205.0.0%20windows%20amd64.exe"},
		},
		"darwin-arm64": {
			Size: int64(len(macData)), SHA256: shaOf(macData),
			Mirrors: []string{giteeBase + "PushMe-5.0.0-macos-arm64", githubBase + "PushMe-5.0.0-macos-arm64"},
		},
	}
	if !reflect.DeepEqual(got.Assets, want) {
		t.Errorf("assets = %#v\nwant = %#v", got.Assets, want)
	}
	if !strings.Contains(log.String(), "已生成") || !strings.Contains(log.String(), "v5.0.0") {
		t.Errorf("missing generation summary: %q", log.String())
	}
	// These are literal public key names, not just fields of this package.
	for _, field := range []string{`"size"`, `"sha256"`, `"mirrors"`} {
		if !strings.Contains(string(data), field) {
			t.Errorf("manifest JSON missing %s:\n%s", field, data)
		}
	}
}

func TestGenerateManifestCustomMirrorsAndOptionalNotes(t *testing.T) {
	dir := t.TempDir()
	payload := []byte("x")
	exe := filepath.Join(dir, "PushMe.zip")
	if err := os.WriteFile(exe, payload, 0o644); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(dir, "update.json")
	err := generate([]string{
		"-version", "v5.0.0",
		"-gitee-base-url", "https://mirror.example/releases/v5.0.0",
		"-github-base-url", "https://downloads.example/releases/v5.0.0/",
		"-out", out, "-asset", "windows-amd64=" + exe,
	}, &bytes.Buffer{})
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	var got manifest
	if err := json.Unmarshal(data, &got); err != nil {
		t.Fatal(err)
	}
	wantMirrors := []string{"https://mirror.example/releases/v5.0.0/PushMe.zip", "https://downloads.example/releases/v5.0.0/PushMe.zip"}
	if !reflect.DeepEqual(got.Assets["windows-amd64"].Mirrors, wantMirrors) {
		t.Errorf("mirrors = %#v, want %#v", got.Assets["windows-amd64"].Mirrors, wantMirrors)
	}
	if got.Assets["windows-amd64"].SHA256 != shaOf(payload) {
		t.Errorf("sha256 = %q", got.Assets["windows-amd64"].SHA256)
	}
	if strings.Contains(string(data), `"notes"`) {
		t.Errorf("empty notes should be omitted: %s", data)
	}
}

func TestGenerateManifestRejectsIncompleteInput(t *testing.T) {
	dir := t.TempDir()
	exe := filepath.Join(dir, "PushMe.exe")
	if err := os.WriteFile(exe, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	empty := filepath.Join(dir, "empty.exe")
	if err := os.WriteFile(empty, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	tooLarge := filepath.Join(dir, "large.exe")
	large, err := os.Create(tooLarge)
	if err != nil {
		t.Fatal(err)
	}
	if err := large.Truncate(maxAssetBytes + 1); err != nil {
		_ = large.Close()
		t.Fatal(err)
	}
	if err := large.Close(); err != nil {
		t.Fatal(err)
	}
	badNotes := filepath.Join(dir, "bad-notes.txt")
	if err := os.WriteFile(badNotes, []byte{0xff, 0xfe}, 0o644); err != nil {
		t.Fatal(err)
	}
	longNotes := filepath.Join(dir, "long-notes.txt")
	if err := os.WriteFile(longNotes, bytes.Repeat([]byte("a"), maxNotesBytes+1), 0o644); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(dir, "x.json")
	base := []string{"-version", "v5.0.0", "-out", out, "-asset", "windows-amd64=" + exe}
	for _, tc := range []struct {
		name string
		args []string
	}{
		{"no version", []string{"-out", out, "-asset", "windows-amd64=" + exe}},
		{"bad version", []string{"-version", "5.0", "-out", out, "-asset", "windows-amd64=" + exe}},
		{"no assets", []string{"-version", "v5.0.0", "-out", out}},
		{"bad platform", []string{"-version", "v5.0.0", "-out", out, "-asset", "windows=" + exe}},
		{"duplicate platform", []string{"-version", "v5.0.0", "-out", out, "-asset", "windows-amd64=" + exe, "-asset", "windows-amd64=" + exe}},
		{"missing asset", []string{"-version", "v5.0.0", "-out", out, "-asset", "windows-amd64=" + filepath.Join(dir, "missing.exe")}},
		{"directory asset", []string{"-version", "v5.0.0", "-out", out, "-asset", "windows-amd64=" + dir}},
		{"empty asset", []string{"-version", "v5.0.0", "-out", out, "-asset", "windows-amd64=" + empty}},
		{"oversized asset", []string{"-version", "v5.0.0", "-out", out, "-asset", "windows-amd64=" + tooLarge}},
		{"insecure gitee base", append([]string{"-gitee-base-url", "http://example.com/"}, base...)},
		{"insecure github base", append([]string{"-github-base-url", "http://example.com/"}, base...)},
		{"bad notes UTF-8", append([]string{"-notes-file", badNotes}, base...)},
		{"oversized notes", append([]string{"-notes-file", longNotes}, base...)},
		{"missing notes", append([]string{"-notes-file", filepath.Join(dir, "no-notes.txt")}, base...)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if err := generate(tc.args, &bytes.Buffer{}); err == nil {
				t.Fatal("expected an error")
			}
			if _, err := os.Stat(out); !os.IsNotExist(err) {
				t.Fatalf("invalid input wrote a manifest: %v", err)
			}
		})
	}
}
