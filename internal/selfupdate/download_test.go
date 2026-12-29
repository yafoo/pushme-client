package selfupdate

import (
	"bytes"
	"context"
	"crypto/sha256"
	"crypto/tls"
	"encoding/hex"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func digestFor(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func updateTestTarget(t *testing.T, content []byte) (target, dir string) {
	t.Helper()
	dir = t.TempDir()
	target = filepath.Join(dir, "PushMe.exe")
	if err := os.WriteFile(target, content, 0o755); err != nil {
		t.Fatal(err)
	}
	return target, dir
}

func updateTestClient() *http.Client {
	// httptest's certificate is only trusted by the server that issued it.
	// These requests stay on loopback; this bypass is limited to test clients.
	return &http.Client{Transport: &http.Transport{TLSClientConfig: &tls.Config{InsecureSkipVerify: true}}} // #nosec G402
}

func assertDownloaded(t *testing.T, d *Downloaded, target string, payload []byte) {
	t.Helper()
	if d == nil {
		t.Fatal("successful download returned nil")
	}
	// os.TempDir can be an 8.3 path on Windows; Download resolves that alias
	// to the real path before creating staging beside it.
	resolved, err := resolveTarget(target)
	if err != nil {
		t.Fatal(err)
	}
	if d.Target != resolved || d.Size != int64(len(payload)) {
		t.Fatalf("downloaded = %+v, want target %q and size %d", d, target, len(payload))
	}
	if filepath.Dir(d.Dir) != filepath.Dir(resolved) || !strings.HasPrefix(filepath.Base(d.Dir), stagingPrefix) {
		t.Fatalf("staging directory %q is not beside target %q", d.Dir, target)
	}
	if want := filepath.Join(d.Dir, candidateName); d.File != want {
		t.Fatalf("candidate = %q, want %q", d.File, want)
	}
	got, err := os.ReadFile(d.File)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, payload) {
		t.Fatal("downloaded executable differs from expected bytes")
	}
	if runtime.GOOS != "windows" {
		info, err := os.Stat(d.File)
		if err != nil {
			t.Fatal(err)
		}
		if info.Mode().Perm()&0o111 == 0 {
			t.Fatalf("candidate is not executable: %v", info.Mode())
		}
	}
}

func TestDownloadFallsBackToSecondMirror(t *testing.T) {
	payload := bytes.Repeat([]byte("PushMe executable payload \x00\x01\xff\n"), 8000)
	flipped := append([]byte(nil), payload...)
	flipped[0] ^= 0xff
	cases := []struct {
		name  string
		first http.HandlerFunc
	}{
		{"wrong digest with the right size", func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write(flipped) }},
		{"short body", func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write(payload[:len(payload)-1]) }},
		{"oversized body", func(w http.ResponseWriter, r *http.Request) {
			_, _ = w.Write(append(append([]byte(nil), payload...), 0))
		}},
		{"declared size differs", func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Length", strconv.Itoa(len(payload)+1))
			_, _ = w.Write(payload)
		}},
		{"server error", func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusServiceUnavailable) }},
		{"compressed response", func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Encoding", "gzip")
			_, _ = w.Write(payload)
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var firstCalls, secondCalls atomic.Int32
			first := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				firstCalls.Add(1)
				tc.first(w, r)
			}))
			t.Cleanup(first.Close)
			second := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				secondCalls.Add(1)
				_, _ = w.Write(payload)
			}))
			t.Cleanup(second.Close)
			target, dir := updateTestTarget(t, []byte("old executable"))
			asset := Asset{
				Size: int64(len(payload)), SHA256: digestFor(payload),
				Mirrors: []string{first.URL + "/PushMe.exe?mirror=gitee", second.URL + "/PushMe.exe?mirror=github"},
			}
			var progress []Progress
			d, err := downloadWithClient(context.Background(), target, asset, updateTestClient(), func(p Progress) {
				progress = append(progress, p)
			})
			if err != nil {
				t.Fatalf("fallback failed: %v", err)
			}
			if firstCalls.Load() != 1 || secondCalls.Load() != 1 {
				t.Fatalf("requests: first=%d second=%d, want 1 and 1", firstCalls.Load(), secondCalls.Load())
			}
			assertDownloaded(t, d, target, payload)
			old, err := os.ReadFile(target)
			if err != nil || string(old) != "old executable" {
				t.Fatalf("download modified the running target: %q, %v", old, err)
			}
			sawFirst, sawSecondSuccess := false, false
			for _, p := range progress {
				if p.Attempt == 0 && p.Source == "127.0.0.1" && p.Total == asset.Size {
					sawFirst = true
				}
				if p.Attempt == 0 && p.Downloaded >= p.Total && p.Total > 0 {
					t.Error("failed first mirror must not report a completed download")
				}
				if p.Attempt == 1 && p.Downloaded == asset.Size && p.Total == asset.Size {
					sawSecondSuccess = true
				}
			}
			if !sawFirst || !sawSecondSuccess {
				t.Fatalf("missing fallback progress: %+v", progress)
			}
			if err := Discard(d); err != nil {
				t.Fatal(err)
			}
			if _, err := os.Stat(d.Dir); !errors.Is(err, os.ErrNotExist) {
				t.Fatalf("staging directory survived Discard: %v", err)
			}
			if entries, _ := os.ReadDir(dir); len(entries) != 1 {
				t.Fatalf("unexpected files after Discard: %v", entries)
			}
		})
	}
}

func TestDownloadAllMirrorsFailRemovesStaging(t *testing.T) {
	payload := bytes.Repeat([]byte("valid update bytes"), 100)
	first := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write(bytes.Repeat([]byte("X"), len(payload)))
	}))
	t.Cleanup(first.Close)
	second := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.NotFound(w, r)
	}))
	t.Cleanup(second.Close)
	target, dir := updateTestTarget(t, []byte("keep the current executable"))
	asset := Asset{Size: int64(len(payload)), SHA256: digestFor(payload), Mirrors: []string{first.URL + "/a", second.URL + "/b"}}
	d, err := downloadWithClient(context.Background(), target, asset, updateTestClient(), nil)
	if err == nil || d != nil {
		t.Fatalf("result = %+v, %v; want failure", d, err)
	}
	for _, want := range []string{"SHA-256", "HTTP 404", "所有下载源均失败"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error %q does not mention %q", err, want)
		}
	}
	entries, readErr := os.ReadDir(dir)
	if readErr != nil {
		t.Fatal(readErr)
	}
	if len(entries) != 1 || entries[0].Name() != filepath.Base(target) {
		t.Fatalf("failed download left files behind: %v", entries)
	}
	got, _ := os.ReadFile(target)
	if string(got) != "keep the current executable" {
		t.Fatalf("target changed: %q", got)
	}
}

func TestDownloadSkipsUnsafeMirrors(t *testing.T) {
	payload := []byte("verified release executable")
	var calls atomic.Int32
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		if r.URL.Path != "/PushMe.exe" {
			http.Error(w, "unexpected path", http.StatusBadRequest)
			return
		}
		_, _ = w.Write(payload)
	}))
	t.Cleanup(server.Close)
	target, _ := updateTestTarget(t, []byte("old"))
	asset := Asset{
		Size: int64(len(payload)), SHA256: digestFor(payload),
		Mirrors: []string{"http://gitee.com/file", "file:///etc/passwd", "https://user:pass@gitee.com/file", server.URL + "/PushMe.exe"},
	}
	d, err := downloadWithClient(context.Background(), target, asset, updateTestClient(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if calls.Load() != 1 {
		t.Fatalf("calls = %d", calls.Load())
	}
	assertDownloaded(t, d, target, payload)
	t.Cleanup(func() { _ = Discard(d) })
}

func TestDownloadRejectsInvalidInputBeforeNetwork(t *testing.T) {
	payload := []byte("some bytes")
	valid := Asset{Size: int64(len(payload)), SHA256: digestFor(payload), Mirrors: []string{"https://gitee.com/yafu/pushme-client/release"}}
	cases := []struct {
		name   string
		change func(*Asset)
	}{
		{"zero size", func(a *Asset) { a.Size = 0 }},
		{"too large", func(a *Asset) { a.Size = maxUpdateBytes + 1 }},
		{"empty hash", func(a *Asset) { a.SHA256 = "" }},
		{"short hash", func(a *Asset) { a.SHA256 = "abcd" }},
		{"non-hex hash", func(a *Asset) { a.SHA256 = strings.Repeat("z", 64) }},
		{"no mirrors", func(a *Asset) { a.Mirrors = nil }},
		{"only http", func(a *Asset) { a.Mirrors = []string{"http://gitee.com/release"} }},
		{"only file", func(a *Asset) { a.Mirrors = []string{"file:///tmp/PushMe"} }},
		{"credentials in URL", func(a *Asset) { a.Mirrors = []string{"https://user:pass@gitee.com/release"} }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			target, dir := updateTestTarget(t, []byte("old"))
			asset := valid
			tc.change(&asset)
			d, err := downloadWithClient(context.Background(), target, asset, updateTestClient(), nil)
			if err == nil || d != nil {
				t.Fatalf("result = %+v, %v; want rejected asset", d, err)
			}
			if entries, _ := os.ReadDir(dir); len(entries) != 1 {
				t.Fatalf("invalid asset created files: %v", entries)
			}
		})
	}
	t.Run("target directory", func(t *testing.T) {
		_, dir := updateTestTarget(t, []byte("old"))
		directory := filepath.Join(dir, "not-a-file")
		if err := os.Mkdir(directory, 0o755); err != nil {
			t.Fatal(err)
		}
		d, err := downloadWithClient(context.Background(), directory, valid, updateTestClient(), nil)
		if err == nil || d != nil {
			t.Fatalf("directory accepted as executable: %+v, %v", d, err)
		}
	})
}

func TestDownloadCancelRemovesPartialFile(t *testing.T) {
	payload := bytes.Repeat([]byte("chunk"), 8192)
	started := make(chan struct{})
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Length", strconv.Itoa(len(payload)))
		_, _ = w.Write(payload[:1024])
		w.(http.Flusher).Flush()
		close(started)
		<-r.Context().Done()
	}))
	t.Cleanup(server.Close)
	target, dir := updateTestTarget(t, []byte("old"))
	asset := Asset{Size: int64(len(payload)), SHA256: digestFor(payload), Mirrors: []string{server.URL + "/slow"}}
	ctx, cancel := context.WithCancel(context.Background())
	result := make(chan error, 1)
	go func() {
		_, err := downloadWithClient(ctx, target, asset, updateTestClient(), nil)
		result <- err
	}()
	select {
	case <-started:
	case <-time.After(5 * time.Second):
		t.Fatal("download did not start")
	}
	cancel()
	select {
	case err := <-result:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("error = %v, want context.Canceled", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("download did not stop after cancellation")
	}
	entries, _ := os.ReadDir(dir)
	if len(entries) != 1 || entries[0].Name() != filepath.Base(target) {
		t.Fatalf("cancelled download left files behind: %v", entries)
	}
}

func TestMirrorURLAndDisplayName(t *testing.T) {
	for _, raw := range []string{
		"https://gitee.com/yafu/pushme-client/releases/download/v5.0.0/PushMe-windows-amd64.exe",
		"https://github.com/yafoo/pushme-client/releases/download/v5.0.0/PushMe-windows-amd64.exe?raw=1",
	} {
		if mirrorURL(raw) == nil {
			t.Errorf("rejected valid mirror %q", raw)
		}
	}
	for _, raw := range []string{
		"", "gitee.com/yafu/pushme-client", "http://gitee.com/file", "file:///tmp/PushMe",
		"https://user:pass@gitee.com/file", "https://gitee.com/file#fragment", "https:///missing-host",
	} {
		if mirrorURL(raw) != nil {
			t.Errorf("accepted unsafe mirror %q", raw)
		}
	}
	for raw, want := range map[string]string{
		"https://gitee.com/yafu/pushme-client/releases":   "Gitee",
		"https://release.gitee.com/file":                  "Gitee",
		"https://github.com/yafoo/pushme-client/releases": "GitHub",
		"https://objects.github.com/file":                 "GitHub",
		"https://mirror.example.com/file":                 "mirror.example.com",
	} {
		if got := mirrorName(raw); got != want {
			t.Errorf("mirrorName(%q) = %q, want %q", raw, got, want)
		}
	}
	client := downloadClient()
	req, _ := http.NewRequest(http.MethodGet, "https://gitee.com/next", nil)
	if err := client.CheckRedirect(req, nil); err != nil {
		t.Errorf("HTTPS redirect rejected: %v", err)
	}
	for _, target := range []string{"http://gitee.com/next", "https://user:pass@gitee.com/next", "file:///etc/passwd"} {
		req, _ := http.NewRequest(http.MethodGet, target, nil)
		if err := client.CheckRedirect(req, nil); err == nil {
			t.Errorf("unsafe redirect accepted: %s", target)
		}
	}
}

func TestCleanupRemovesOnlyOwnedTemporaryDirectories(t *testing.T) {
	target, dir := updateTestTarget(t, []byte("old"))
	stale := filepath.Join(dir, stagingPrefix+"left-by-download")
	helper, err := os.MkdirTemp("", helperPrefix)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(helper) })
	unrelated := filepath.Join(dir, "user-folder")
	notDirectory := filepath.Join(dir, stagingPrefix+"notes.txt")
	for _, path := range []string{stale, unrelated} {
		if err := os.Mkdir(path, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(notDirectory, []byte("keep"), 0o600); err != nil {
		t.Fatal(err)
	}
	Cleanup(target)
	for _, removed := range []string{stale, helper} {
		if _, err := os.Stat(removed); !errors.Is(err, os.ErrNotExist) {
			t.Errorf("stale directory still exists: %s (%v)", removed, err)
		}
	}
	for _, kept := range []string{target, unrelated, notDirectory} {
		if _, err := os.Stat(kept); err != nil {
			t.Errorf("cleanup removed unrelated path %s: %v", kept, err)
		}
	}
	Cleanup(target)
}
