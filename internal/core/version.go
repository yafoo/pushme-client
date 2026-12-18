package core

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"

	"PushMe/constant"
)

type VersionResult struct {
	// Update is the release notes supplied by the PushMe update service.
	// It is deliberately a string: the original client displays it in the
	// confirmation dialog and treats an empty string as "up to date".
	Update  string `json:"update"`
	Version string `json:"version"`
}

// CheckVersion keeps the original update endpoint and request shape while
// moving the network call out of the old browser renderer.
func (c *Core) CheckVersion(ctx context.Context) (VersionResult, error) {
	body, err := json.Marshal(map[string]string{"version": constant.AppVersion})
	if err != nil {
		return VersionResult{}, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, constant.UrlVersion, bytes.NewReader(body))
	if err != nil {
		return VersionResult{}, err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.client.Do(req)
	if err != nil {
		return VersionResult{}, err
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
	if err != nil {
		return VersionResult{}, err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return VersionResult{}, fmt.Errorf("更新服务返回 HTTP %d", resp.StatusCode)
	}
	text := strings.TrimSpace(string(data))
	if text == "" {
		return VersionResult{}, nil
	}
	var result VersionResult
	if err := json.Unmarshal([]byte(text), &result); err != nil {
		return VersionResult{}, fmt.Errorf("更新服务返回：%s", text)
	}
	return result, nil
}
