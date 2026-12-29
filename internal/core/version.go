package core

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"runtime"
	"strconv"
	"strings"
	"time"

	"PushMe/constant"
)

const updateManifestLimit = 64 << 10
const updateReleaseMetadataLimit = 1 << 20
const maxUpdateBytes = 512 << 20
const giteeUpdateLookupTimeout = 6 * time.Second

// VersionResult is a newer release that this client can offer to the user.
// Version stays empty when the installed version is already current.
type VersionResult struct {
	Update  string       `json:"update"`
	Version string       `json:"version"`
	Asset   *UpdateAsset `json:"-"`
}

// UpdateAsset describes the executable for this platform. Mirrors are tried
// in the listed order (the release tool puts Gitee before GitHub). The digest
// and size identify the expected bytes; they are checksums, not a signature.
type UpdateAsset struct {
	Size    int64    `json:"size"`
	SHA256  string   `json:"sha256"`
	Mirrors []string `json:"mirrors"`
}

// updateManifest is the small static file published with every stable release
// as update.json. Assets map a GOOS-GOARCH name to a downloadable executable
// (relative mirror URLs are resolved against the manifest's final URL).
type updateManifest struct {
	Version string                 `json:"version"`
	Notes   string                 `json:"notes"`
	Assets  map[string]UpdateAsset `json:"assets"`
}

type giteeRelease struct {
	TagName string `json:"tag_name"`
	Assets  []struct {
		Name               string `json:"name"`
		BrowserDownloadURL string `json:"browser_download_url"`
	} `json:"assets"`
}

// CheckVersion reads the latest published update manifest, preferring Gitee
// and falling back to GitHub, then selects this platform's executable.
// Installing it is handled separately by the self-update helper after the
// user confirms a restart.
func (c *Core) CheckVersion(ctx context.Context) (VersionResult, error) {
	var failures []error
	// Gitee has no static "latest manifest" download shortcut. Its release API
	// gives us the current stable attachment URL; bound both that lookup and
	// the manifest fetch so a slow Gitee still leaves time for GitHub.
	giteeCtx, cancel := context.WithTimeout(ctx, giteeUpdateLookupTimeout)
	manifestURL, err := c.latestGiteeManifestURL(giteeCtx)
	if err == nil {
		var result VersionResult
		result, err = c.checkVersionManifest(giteeCtx, manifestURL)
		if err == nil {
			cancel()
			return result, nil
		}
	}
	cancel()
	failures = append(failures, fmt.Errorf("Gitee：%w", err))

	if ctx.Err() == nil {
		result, err := c.checkVersionManifest(ctx, constant.UpdateManifestURL)
		if err == nil {
			return result, nil
		}
		failures = append(failures, fmt.Errorf("GitHub：%w", err))
	}
	return VersionResult{}, fmt.Errorf("检查更新失败：%w", errors.Join(failures...))
}

// latestGiteeManifestURL asks Gitee for its current stable release and finds
// the update.json attachment. The download URL is versioned even though the
// starting point is "latest", so a changed latest release cannot mix file sets.
func (c *Core) latestGiteeManifestURL(ctx context.Context) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, constant.GiteeLatestReleaseAPIURL, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("Accept", "application/json")
	resp, err := c.client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", fmt.Errorf("发行版服务返回 HTTP %d", resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, updateReleaseMetadataLimit+1))
	if err != nil {
		return "", err
	}
	if len(data) > updateReleaseMetadataLimit {
		return "", fmt.Errorf("发行版信息超过 %d 字节", updateReleaseMetadataLimit)
	}
	var release giteeRelease
	if err := json.Unmarshal(data, &release); err != nil {
		return "", fmt.Errorf("发行版信息格式无效：%v", err)
	}
	if _, valid := parseReleaseVersion(release.TagName); !valid {
		return "", fmt.Errorf("最新发行版标签无效：%q", release.TagName)
	}
	for _, asset := range release.Assets {
		if asset.Name != "update.json" {
			continue
		}
		target, err := url.Parse(strings.TrimSpace(asset.BrowserDownloadURL))
		if err != nil || target.Scheme != "https" || !strings.EqualFold(target.Hostname(), "gitee.com") || target.User != nil {
			return "", fmt.Errorf("Gitee 更新清单地址无效")
		}
		return target.String(), nil
	}
	return "", fmt.Errorf("Gitee 最新发行版未附带 update.json")
}

// checkVersionManifest reads one update source. A malformed or unavailable
// source is an error so CheckVersion can try the other mirror.
func (c *Core) checkVersionManifest(ctx context.Context, manifestURL string) (VersionResult, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, manifestURL, nil)
	if err != nil {
		return VersionResult{}, err
	}
	req.Header.Set("Accept", "application/json")
	resp, err := c.client.Do(req)
	if err != nil {
		return VersionResult{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return VersionResult{}, fmt.Errorf("更新服务返回 HTTP %d", resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, updateManifestLimit+1))
	if err != nil {
		return VersionResult{}, err
	}
	if len(data) > updateManifestLimit {
		return VersionResult{}, fmt.Errorf("更新清单超过 %d 字节", updateManifestLimit)
	}
	text := strings.TrimSpace(string(data))
	if text == "" {
		return VersionResult{}, fmt.Errorf("更新清单为空")
	}
	var manifest updateManifest
	if err := json.Unmarshal([]byte(text), &manifest); err != nil {
		return VersionResult{}, fmt.Errorf("更新清单格式无效：%v", err)
	}
	version, valid := parseReleaseVersion(manifest.Version)
	if !valid {
		return VersionResult{}, fmt.Errorf("更新清单版本号无效：%q", manifest.Version)
	}
	order, ok := compareReleaseVersions(manifest.Version, constant.AppVersion)
	if !ok {
		return VersionResult{}, fmt.Errorf("无法比较版本：%q 与 %q", manifest.Version, constant.AppVersion)
	}
	if order <= 0 {
		return VersionResult{}, nil
	}
	return VersionResult{
		Update:  strings.TrimSpace(manifest.Notes),
		Version: "v" + version.String(),
		Asset:   updateAsset(manifest.Assets, runtime.GOOS, runtime.GOARCH, manifestURL),
	}, nil
}

// updateAsset only accepts complete, safe download instructions. An
// unsupported platform or an unsafe/malformed entry just has no direct
// download; the UI then opens the release page instead. Mirror order is
// preserved so the generated Gitee-first preference reaches the downloader.
func updateAsset(assets map[string]UpdateAsset, goos, goarch, manifestURL string) *UpdateAsset {
	entry, ok := assets[goos+"-"+goarch]
	if !ok || entry.Size <= 0 || entry.Size > maxUpdateBytes || len(entry.Mirrors) == 0 {
		return nil
	}
	digest := strings.ToLower(strings.TrimSpace(entry.SHA256))
	if len(digest) != 64 {
		return nil
	}
	if _, err := hex.DecodeString(digest); err != nil {
		return nil
	}
	mirrors := make([]string, 0, len(entry.Mirrors))
	for _, raw := range entry.Mirrors {
		if target := updateMirrorURL(raw, manifestURL); target != "" {
			mirrors = append(mirrors, target)
		}
	}
	if len(mirrors) == 0 {
		return nil
	}
	return &UpdateAsset{Size: entry.Size, SHA256: digest, Mirrors: mirrors}
}

// updateMirrorURL only accepts HTTPS downloads. Relative URLs are resolved
// against the manifest URL, not a possibly rewritten CDN redirect URL.
func updateMirrorURL(raw, manifestURL string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	ref, err := url.Parse(raw)
	if err != nil || (ref.Scheme == "" && ref.Host != "") || (ref.Scheme != "" && ref.Scheme != "https") {
		return ""
	}
	if ref.Scheme == "" {
		base, err := url.Parse(manifestURL)
		if err != nil {
			return ""
		}
		ref = base.ResolveReference(ref)
	}
	if ref.Scheme != "https" || ref.Host == "" {
		return ""
	}
	return ref.String()
}

type releaseVersion struct {
	core [3]uint64
	pre  []string
}

func (v releaseVersion) String() string {
	text := fmt.Sprintf("%d.%d.%d", v.core[0], v.core[1], v.core[2])
	if len(v.pre) > 0 {
		text += "-" + strings.Join(v.pre, ".")
	}
	return text
}

// parseReleaseVersion accepts semantic versions with an optional leading v.
// Build metadata is ignored when comparing precedence.
func parseReleaseVersion(input string) (releaseVersion, bool) {
	var result releaseVersion
	text := strings.TrimSpace(input)
	text = strings.TrimPrefix(text, "v")
	if text == "" {
		return result, false
	}
	if i := strings.IndexByte(text, '+'); i >= 0 {
		if !validVersionIdentifiers(text[i+1:]) {
			return result, false
		}
		text = text[:i]
	}
	if i := strings.IndexByte(text, '-'); i >= 0 {
		result.pre = strings.Split(text[i+1:], ".")
		text = text[:i]
		if !validVersionIdentifiers(strings.Join(result.pre, ".")) {
			return result, false
		}
	}
	parts := strings.Split(text, ".")
	if len(parts) != 3 {
		return result, false
	}
	for i, part := range parts {
		if part == "" || strings.IndexFunc(part, func(r rune) bool { return r < '0' || r > '9' }) >= 0 {
			return result, false
		}
		n, err := strconv.ParseUint(part, 10, 64)
		if err != nil {
			return result, false
		}
		result.core[i] = n
	}
	return result, true
}

func validVersionIdentifiers(text string) bool {
	if text == "" {
		return false
	}
	for _, part := range strings.Split(text, ".") {
		if part == "" {
			return false
		}
		for _, r := range part {
			if !((r >= '0' && r <= '9') || (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || r == '-') {
				return false
			}
		}
	}
	return true
}

func compareReleaseVersions(left, right string) (int, bool) {
	a, ok := parseReleaseVersion(left)
	if !ok {
		return 0, false
	}
	b, ok := parseReleaseVersion(right)
	if !ok {
		return 0, false
	}
	for i := range a.core {
		if a.core[i] < b.core[i] {
			return -1, true
		}
		if a.core[i] > b.core[i] {
			return 1, true
		}
	}
	if len(a.pre) == 0 || len(b.pre) == 0 {
		switch {
		case len(a.pre) == len(b.pre):
			return 0, true
		case len(a.pre) == 0:
			return 1, true
		default:
			return -1, true
		}
	}
	for i := 0; i < len(a.pre) && i < len(b.pre); i++ {
		x, y := a.pre[i], b.pre[i]
		if x == y {
			continue
		}
		nx, errX := strconv.ParseUint(x, 10, 64)
		ny, errY := strconv.ParseUint(y, 10, 64)
		switch {
		case errX == nil && errY == nil:
			if nx < ny {
				return -1, true
			}
			return 1, true
		case errX == nil:
			return -1, true
		case errY == nil:
			return 1, true
		case x < y:
			return -1, true
		default:
			return 1, true
		}
	}
	switch {
	case len(a.pre) < len(b.pre):
		return -1, true
	case len(a.pre) > len(b.pre):
		return 1, true
	default:
		return 0, true
	}
}
