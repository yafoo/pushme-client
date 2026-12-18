package ui

import (
	"bytes"
	"encoding/base64"
	"errors"
	"fmt"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo/ui"
	_ "golang.org/x/image/webp"
)

const (
	maxImageBytes  = 10 << 20
	maxImagePixels = 24_000_000
	maxImageCache  = 48
)

var markdownImages = struct {
	sync.Mutex
	items map[string]ui.ImageSource
	order []string
	http  *http.Client
}{
	items: make(map[string]ui.ImageSource),
	http:  &http.Client{Timeout: 10 * time.Second},
}

// loadMarkdownImage gives the native Markdown view an explicit, bounded image
// loader. Markdown never fetches anything unless the app supplies this hook.
func loadMarkdownImage(rawURL string) (ui.ImageSource, error) {
	markdownImages.Lock()
	if img, ok := markdownImages.items[rawURL]; ok {
		markdownImages.Unlock()
		return img, nil
	}
	markdownImages.Unlock()

	data, err := fetchImage(rawURL)
	if err != nil {
		return nil, err
	}
	cfg, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("无法识别图片: %w", err)
	}
	if cfg.Width <= 0 || cfg.Height <= 0 || int64(cfg.Width)*int64(cfg.Height) > maxImagePixels {
		return nil, errors.New("图片尺寸过大")
	}
	img, err := ui.DecodeImage(data)
	if err != nil {
		return nil, err
	}
	markdownImages.Lock()
	if _, exists := markdownImages.items[rawURL]; !exists {
		markdownImages.items[rawURL] = img
		markdownImages.order = append(markdownImages.order, rawURL)
		for len(markdownImages.order) > maxImageCache {
			oldest := markdownImages.order[0]
			markdownImages.order = markdownImages.order[1:]
			delete(markdownImages.items, oldest)
		}
	}
	markdownImages.Unlock()
	return img, nil
}

func fetchImage(rawURL string) ([]byte, error) {
	if strings.HasPrefix(rawURL, "data:image/") {
		i := strings.Index(rawURL, ";base64,")
		if i < 0 {
			return nil, errors.New("不支持的 data 图片格式")
		}
		data, err := base64.StdEncoding.DecodeString(rawURL[i+len(";base64,"):])
		if err != nil {
			return nil, err
		}
		if len(data) > maxImageBytes {
			return nil, errors.New("图片过大")
		}
		return data, nil
	}
	if !strings.HasPrefix(rawURL, "http://") && !strings.HasPrefix(rawURL, "https://") {
		return nil, errors.New("只支持 http、https 和 data 图片")
	}
	req, err := http.NewRequest(http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 PushMeClient")
	req.Header.Set("Referer", rawURL)
	resp, err := markdownImages.http.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("下载图片失败: HTTP %d", resp.StatusCode)
	}
	if ct := resp.Header.Get("Content-Type"); ct != "" && !strings.HasPrefix(strings.ToLower(ct), "image/") && !strings.HasPrefix(strings.ToLower(ct), "application/octet-stream") {
		return nil, errors.New("远程内容不是图片")
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxImageBytes+1))
	if err != nil {
		return nil, err
	}
	if len(data) > maxImageBytes {
		return nil, errors.New("图片超过 10MB 限制")
	}
	return data, nil
}
