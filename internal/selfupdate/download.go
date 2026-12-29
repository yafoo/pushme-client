// Package selfupdate downloads a portable PushMe executable and applies it
// after the running process exits. It deliberately has no signature layer:
// the manifest's SHA-256 protects against truncated, corrupt or mismatched
// downloads; the manifest itself is trusted like the rest of the download.
package selfupdate

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const (
	maxUpdateBytes = 512 << 20
	idleTimeout    = 30 * time.Second
	stagingPrefix  = ".pushme-update-"
	helperPrefix   = "pushme-update-helper-"
	candidateName  = "update.bin"
)

// Asset is the verified download description selected from the release
// manifest. Mirrors are attempted in order.
type Asset struct {
	Size    int64
	SHA256  string
	Mirrors []string
}

// Progress reports bytes received for one mirror. Attempt is zero for the
// first preference and increases when a fallback starts.
type Progress struct {
	Source     string
	Attempt    int
	Downloaded int64
	Total      int64
}

// Downloaded is a verified executable waiting in its staging directory.
type Downloaded struct {
	Target string
	Dir    string
	File   string
	Size   int64
}

// Download fetches the first mirror that yields the complete expected file.
// Every candidate is written to a fresh directory beside the target, so the
// final rename stays on the same filesystem. Failures, including a wrong
// size or digest, fall through to the next mirror.
func Download(ctx context.Context, executable string, asset Asset, report func(Progress)) (*Downloaded, error) {
	return downloadWithClient(ctx, executable, asset, downloadClient(), report)
}

func downloadWithClient(ctx context.Context, executable string, asset Asset, client *http.Client, report func(Progress)) (*Downloaded, error) {
	target, err := resolveTarget(executable)
	if err != nil {
		return nil, err
	}
	if err := validateAsset(asset); err != nil {
		return nil, err
	}
	// Only HTTPS mirrors without credentials are ever passed to the transport.
	mirrors := make([]string, 0, len(asset.Mirrors))
	for _, raw := range asset.Mirrors {
		if mirrorURL(raw) != nil {
			mirrors = append(mirrors, raw)
		}
	}
	asset.Mirrors = mirrors
	info, err := os.Stat(target)
	if err != nil {
		return nil, fmt.Errorf("无法读取当前程序：%w", err)
	}
	if !info.Mode().IsRegular() {
		return nil, errors.New("当前程序不是普通可执行文件，无法自我更新")
	}
	staging, err := os.MkdirTemp(filepath.Dir(target), stagingPrefix)
	if err != nil {
		return nil, fmt.Errorf("无法在程序目录创建更新临时文件（请检查写入权限）：%w", err)
	}
	if err := os.Chmod(staging, 0o700); err != nil && !errors.Is(err, os.ErrNotExist) {
		// Windows does not map directory modes to ACLs; it is harmless there.
		if err := os.RemoveAll(staging); err != nil {
			return nil, err
		}
		return nil, fmt.Errorf("无法设置更新临时目录权限：%w", err)
	}
	failures := make([]string, 0, len(asset.Mirrors))
	for attempt, mirror := range asset.Mirrors {
		if err := ctx.Err(); err != nil {
			_ = os.RemoveAll(staging)
			return nil, err
		}
		label := mirrorName(mirror)
		pushProgress(report, Progress{Source: label, Attempt: attempt, Total: asset.Size})
		part := filepath.Join(staging, fmt.Sprintf("download-%d.part", attempt))
		if err := fetchFile(ctx, client, mirror, part, asset, info.Mode(), attempt, label, report); err != nil {
			_ = os.Remove(part)
			if parentErr := ctx.Err(); parentErr != nil {
				_ = os.RemoveAll(staging)
				return nil, parentErr
			}
			failures = append(failures, fmt.Sprintf("%s：%v", label, err))
			continue
		}
		final := filepath.Join(staging, candidateName)
		if err := os.Rename(part, final); err != nil {
			_ = os.Remove(part)
			_ = os.RemoveAll(staging)
			return nil, fmt.Errorf("保存已下载文件失败：%w", err)
		}
		return &Downloaded{Target: target, Dir: staging, File: final, Size: asset.Size}, nil
	}
	_ = os.RemoveAll(staging)
	return nil, fmt.Errorf("所有下载源均失败（%s）", strings.Join(failures, "；"))
}

func validateAsset(asset Asset) error {
	if asset.Size <= 0 || asset.Size > maxUpdateBytes {
		return fmt.Errorf("更新文件大小无效：%d 字节", asset.Size)
	}
	digest := strings.ToLower(strings.TrimSpace(asset.SHA256))
	if len(digest) != sha256.Size*2 {
		return errors.New("更新文件的 SHA-256 值无效")
	}
	if _, err := hex.DecodeString(digest); err != nil {
		return errors.New("更新文件的 SHA-256 值无效")
	}
	valid := 0
	for _, raw := range asset.Mirrors {
		if mirrorURL(raw) != nil {
			valid++
		}
	}
	if valid == 0 {
		return errors.New("更新文件没有可用的 HTTPS 下载地址")
	}
	return nil
}

func downloadClient() *http.Client {
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.ResponseHeaderTimeout = 20 * time.Second
	return &http.Client{
		Transport: transport,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= 10 {
				return errors.New("下载重定向次数过多")
			}
			if mirrorURL(req.URL.String()) == nil {
				return errors.New("下载重定向到了非 HTTPS 地址")
			}
			return nil
		},
	}
}

// mirrorURL rejects credentials, fragments and every scheme other than HTTPS.
func mirrorURL(raw string) *url.URL {
	ref, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || ref.Scheme != "https" || ref.Hostname() == "" || ref.User != nil || ref.Fragment != "" {
		return nil
	}
	return ref
}

func mirrorName(raw string) string {
	ref, err := url.Parse(raw)
	if err != nil {
		return "下载源"
	}
	host := strings.ToLower(ref.Hostname())
	switch {
	case host == "gitee.com" || strings.HasSuffix(host, ".gitee.com"):
		return "Gitee"
	case host == "github.com" || strings.HasSuffix(host, ".github.com"):
		return "GitHub"
	case host != "":
		return host
	default:
		return "下载源"
	}
}

func pushProgress(report func(Progress), p Progress) {
	if report != nil {
		report(p)
	}
}

func fetchFile(parent context.Context, client *http.Client, rawURL, dest string, asset Asset, mode os.FileMode, attempt int, label string, report func(Progress)) (retErr error) {
	ref := mirrorURL(rawURL)
	if ref == nil {
		return errors.New("下载地址不是有效的 HTTPS 地址")
	}
	ctx, cancel := context.WithCancel(parent)
	defer cancel()
	idle := time.AfterFunc(idleTimeout, cancel)
	defer idle.Stop()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, ref.String(), nil)
	if err != nil {
		return err
	}
	req.Header.Set("Accept-Encoding", "identity")
	req.Header.Set("User-Agent", "PushMe-SelfUpdate")
	resp, err := client.Do(req)
	if err != nil {
		if parent.Err() != nil {
			return parent.Err()
		}
		if ctx.Err() != nil {
			return errors.New("连接或等待下载超时")
		}
		var netErr net.Error
		if errors.As(err, &netErr) && netErr.Timeout() {
			return errors.New("连接下载服务器超时")
		}
		// Do not expose potentially long transport errors or URL details in the UI.
		return errors.New("无法连接下载服务器")
	}
	defer resp.Body.Close()
	idle.Reset(idleTimeout)
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("服务器返回 HTTP %d", resp.StatusCode)
	}
	if enc := strings.TrimSpace(resp.Header.Get("Content-Encoding")); enc != "" && !strings.EqualFold(enc, "identity") {
		return errors.New("服务器返回了不支持的压缩内容")
	}
	if resp.ContentLength >= 0 && resp.ContentLength != asset.Size {
		return fmt.Errorf("文件大小不符（服务器声明 %d 字节，应为 %d 字节）", resp.ContentLength, asset.Size)
	}
	f, err := os.OpenFile(dest, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return fmt.Errorf("无法创建临时文件：%w", err)
	}
	ok := false
	defer func() {
		if !ok {
			_ = f.Close()
		}
	}()
	digest := sha256.New()
	buf := make([]byte, 64<<10)
	var written int64
	lastReported := int64(-1)
	for {
		n, readErr := resp.Body.Read(buf)
		if n > 0 {
			idle.Reset(idleTimeout)
			written += int64(n)
			if written > asset.Size {
				return fmt.Errorf("文件过大（超过预期的 %d 字节）", asset.Size)
			}
			if w, err := f.Write(buf[:n]); err != nil {
				return fmt.Errorf("写入临时文件失败：%w", err)
			} else if w != n {
				return io.ErrShortWrite
			}
			_, _ = digest.Write(buf[:n])
			// A completed mirror reports 100% below; holding back the final
			// byte during transfer keeps 100% reserved for "downloaded".
			if written < asset.Size && written != lastReported {
				pushProgress(report, Progress{Source: label, Attempt: attempt, Downloaded: written, Total: asset.Size})
				lastReported = written
			}
		}
		if readErr == io.EOF {
			break
		}
		if readErr != nil {
			if parent.Err() != nil {
				return parent.Err()
			}
			if ctx.Err() != nil {
				return errors.New("下载超时，连接长时间没有收到数据")
			}
			return errors.New("下载中断")
		}
	}
	if parent.Err() != nil {
		return parent.Err()
	}
	if written != asset.Size {
		return fmt.Errorf("文件不完整（收到 %d 字节，应为 %d 字节）", written, asset.Size)
	}
	expected, _ := hex.DecodeString(strings.ToLower(strings.TrimSpace(asset.SHA256)))
	if subtle.ConstantTimeCompare(digest.Sum(nil), expected) != 1 {
		return errors.New("SHA-256 校验失败，文件内容不符")
	}
	if err := f.Sync(); err != nil {
		return fmt.Errorf("保存临时文件失败：%w", err)
	}
	if err := f.Close(); err != nil {
		return fmt.Errorf("保存临时文件失败：%w", err)
	}
	ok = true
	if err := setExecutableMode(dest, mode); err != nil {
		return fmt.Errorf("设置可执行权限失败：%w", err)
	}
	pushProgress(report, Progress{Source: label, Attempt: attempt, Downloaded: written, Total: asset.Size})
	return nil
}

func resolveTarget(executable string) (string, error) {
	if strings.TrimSpace(executable) == "" {
		return "", errors.New("无法确定当前程序路径")
	}
	abs, err := filepath.Abs(executable)
	if err != nil {
		return "", fmt.Errorf("无法确定当前程序路径：%w", err)
	}
	if real, err := filepath.EvalSymlinks(abs); err == nil {
		abs = real
	}
	return abs, nil
}

// Discard removes a downloaded update that will not be installed.
func Discard(d *Downloaded) error {
	if d == nil || d.Dir == "" {
		return nil
	}
	return os.RemoveAll(d.Dir)
}

// Cleanup removes staging directories left by exited or failed downloads.
// Call it once at normal application startup, after acquiring the single
// instance lock and before starting another download.
func Cleanup(executable string) {
	if target, err := resolveTarget(executable); err == nil {
		removePrefixedDirs(filepath.Dir(target), stagingPrefix)
	}
	removePrefixedDirs(os.TempDir(), helperPrefix)
}

func removePrefixedDirs(parent, prefix string) {
	entries, err := os.ReadDir(parent)
	if err != nil {
		return
	}
	for _, entry := range entries {
		if entry.IsDir() && strings.HasPrefix(entry.Name(), prefix) {
			_ = os.RemoveAll(filepath.Join(parent, entry.Name()))
		}
	}
}
