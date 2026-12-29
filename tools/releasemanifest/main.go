// Command releasemanifest writes the public update.json for a release.
// It hashes each platform's executable and records both download mirrors
// (Gitee first, GitHub second). Uploading and publishing remain explicit
// steps so a release is never offered before all of its files are attached.
package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"unicode/utf8"
)

const (
	maxNotesBytes = 16 << 10
	maxAssetBytes = 512 << 20
	githubRepo    = "yafoo/pushme-client"
	giteeRepo     = "yafu/pushme-client"
)

var versionPattern = regexp.MustCompile(`^v?[0-9]+\.[0-9]+\.[0-9]+(?:-[0-9A-Za-z]+(?:[.-][0-9A-Za-z]+)*)?(?:\+[0-9A-Za-z]+(?:[.-][0-9A-Za-z]+)*)?$`)
var platformPattern = regexp.MustCompile(`^[a-z0-9]+-[a-z0-9]+$`)

type assetFlags []string

func (a *assetFlags) String() string { return strings.Join(*a, ", ") }
func (a *assetFlags) Set(value string) error {
	*a = append(*a, value)
	return nil
}

type asset struct {
	Size    int64    `json:"size"`
	SHA256  string   `json:"sha256"`
	Mirrors []string `json:"mirrors"`
}

type manifest struct {
	Version string           `json:"version"`
	Notes   string           `json:"notes,omitempty"`
	Assets  map[string]asset `json:"assets"`
}

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "生成更新清单失败:", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	return generate(args, os.Stdout)
}

func generate(args []string, stdout io.Writer) error {
	flags := flag.NewFlagSet("releasemanifest", flag.ContinueOnError)
	flags.SetOutput(os.Stderr)
	version := flags.String("version", "", "发布版本，例如 v5.0.0")
	notesFile := flags.String("notes-file", "", "可选的 UTF-8 发布说明文本文件")
	giteeBase := flags.String("gitee-base-url", "", "Gitee 附件地址前缀，默认使用 "+giteeRepo+" 的当前版本下载目录")
	githubBase := flags.String("github-base-url", "", "GitHub 附件地址前缀，默认使用 "+githubRepo+" 的当前版本下载目录")
	output := flags.String("out", "update.json", "输出的清单文件")
	var inputs assetFlags
	flags.Var(&inputs, "asset", "可重复：平台=可执行文件，例如 windows-amd64=release/PushMe-v5.0.0-windows-amd64.exe")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if flags.NArg() != 0 {
		return fmt.Errorf("无法识别的参数：%s", strings.Join(flags.Args(), " "))
	}
	tag := strings.TrimSpace(*version)
	if !versionPattern.MatchString(tag) {
		return fmt.Errorf("-version 应为有效的 v主.次.修订 版本号，实际为 %q", tag)
	}
	if !strings.HasPrefix(tag, "v") {
		tag = "v" + tag
	}
	giteePrefix, err := mirrorPrefix(*giteeBase, fmt.Sprintf("https://gitee.com/%s/releases/download/%s/", giteeRepo, tag), "-gitee-base-url")
	if err != nil {
		return err
	}
	githubPrefix, err := mirrorPrefix(*githubBase, fmt.Sprintf("https://github.com/%s/releases/download/%s/", githubRepo, tag), "-github-base-url")
	if err != nil {
		return err
	}
	notes := ""
	if *notesFile != "" {
		data, err := os.ReadFile(*notesFile)
		if err != nil {
			return fmt.Errorf("读取发布说明失败：%w", err)
		}
		if !utf8.Valid(data) {
			return errors.New("发布说明必须是 UTF-8 文本")
		}
		if len(data) > maxNotesBytes {
			return fmt.Errorf("发布说明过长（%d 字节，上限 %d）", len(data), maxNotesBytes)
		}
		notes = strings.TrimSpace(strings.ReplaceAll(string(data), "\r\n", "\n"))
	}
	if len(inputs) == 0 {
		return errors.New("至少要用 -asset 指定一个实际发布的附件")
	}
	result := manifest{Version: tag, Notes: notes, Assets: make(map[string]asset, len(inputs))}
	names := make([]string, 0, len(inputs))
	for _, input := range inputs {
		key, file, ok := strings.Cut(input, "=")
		key, file = strings.TrimSpace(key), strings.TrimSpace(file)
		if !ok || !platformPattern.MatchString(key) {
			return fmt.Errorf("-asset 应为 GOOS-GOARCH=文件路径，实际为 %q", input)
		}
		if _, exists := result.Assets[key]; exists {
			return fmt.Errorf("平台 %s 重复指定", key)
		}
		if file == "" {
			return fmt.Errorf("平台 %s 缺少附件路径", key)
		}
		entry, err := inspectExecutable(file, giteePrefix, githubPrefix)
		if err != nil {
			return fmt.Errorf("平台 %s 的附件：%w", key, err)
		}
		result.Assets[key] = entry
		names = append(names, key)
	}
	var data bytes.Buffer
	encoder := json.NewEncoder(&data)
	encoder.SetEscapeHTML(false)
	encoder.SetIndent("", "  ")
	if err := encoder.Encode(result); err != nil {
		return err
	}
	if err := os.WriteFile(*output, data.Bytes(), 0o644); err != nil {
		return fmt.Errorf("写入清单失败：%w", err)
	}
	sort.Strings(names)
	_, err = fmt.Fprintf(stdout, "已生成 %s：%s，平台 %s\n", *output, tag, strings.Join(names, "、"))
	return err
}

func mirrorPrefix(raw, fallback, flagName string) (string, error) {
	prefix := strings.TrimSpace(raw)
	if prefix == "" {
		prefix = fallback
	}
	parsed, err := url.Parse(prefix)
	if err != nil || parsed.Scheme != "https" || parsed.Host == "" {
		return "", fmt.Errorf("%s 必须是有效的 https:// 地址，实际为 %q", flagName, prefix)
	}
	if !strings.HasSuffix(prefix, "/") {
		prefix += "/"
	}
	return prefix, nil
}

func inspectExecutable(file, giteePrefix, githubPrefix string) (asset, error) {
	info, err := os.Stat(file)
	if err != nil {
		return asset{}, err
	}
	if !info.Mode().IsRegular() {
		return asset{}, fmt.Errorf("不是普通文件：%s", file)
	}
	if info.Size() <= 0 || info.Size() > maxAssetBytes {
		return asset{}, fmt.Errorf("文件大小 %d 字节；更新器只接受 1 字节到 %d 字节的可执行文件", info.Size(), maxAssetBytes)
	}
	name := filepath.Base(file)
	if name == "." || name == string(filepath.Separator) || name == "" {
		return asset{}, fmt.Errorf("附件文件名无效：%s", file)
	}
	f, err := os.Open(file)
	if err != nil {
		return asset{}, err
	}
	defer f.Close()
	digest := sha256.New()
	size, err := io.Copy(digest, io.LimitReader(f, maxAssetBytes+1))
	if err != nil {
		return asset{}, err
	}
	if size > maxAssetBytes {
		return asset{}, fmt.Errorf("文件在读取时变大，超过 %d 字节上限", maxAssetBytes)
	}
	if size != info.Size() {
		return asset{}, errors.New("文件在计算校验值时发生了变化，请重新构建后再生成清单")
	}
	escaped := url.PathEscape(name)
	return asset{
		Size:    size,
		SHA256:  hex.EncodeToString(digest.Sum(nil)),
		Mirrors: []string{giteePrefix + escaped, githubPrefix + escaped},
	}, nil
}
