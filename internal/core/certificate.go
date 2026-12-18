package core

import (
	"context"
	"crypto/tls"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"time"

	"PushMe/internal/setting"
)

type CertificateResult struct {
	URL  string                  `json:"url"`
	PEM  string                  `json:"pem"`
	Info setting.CertificateInfo `json:"info"`
}

// FetchCertificate mirrors the Android client: the PushMe server publishes
// its self-signed certificate at /certs/cert.crt. Fetching is the only place
// where verification is skipped; the returned PEM is then pinned for MQTT.
func (c *Core) FetchCertificate(ctx context.Context, host, port string) (CertificateResult, error) {
	host = strings.TrimSuffix(strings.TrimPrefix(strings.TrimSpace(host), "["), "]")
	port = strings.TrimSpace(port)
	if host == "" || port == "" {
		return CertificateResult{}, fmt.Errorf("服务器地址和端口不能为空")
	}
	ctx, cancel := context.WithTimeout(ctx, 6*time.Second)
	defer cancel()
	url := "https://" + net.JoinHostPort(host, port) + "/certs/cert.crt"
	client := &http.Client{
		Timeout: 6 * time.Second,
		Transport: &http.Transport{
			DisableKeepAlives: true,
			TLSClientConfig:   &tls.Config{MinVersion: tls.VersionTLS12, InsecureSkipVerify: true}, //nolint:gosec
		},
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return CertificateResult{}, err
	}
	resp, err := client.Do(req)
	if err != nil {
		return CertificateResult{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return CertificateResult{}, fmt.Errorf("服务器返回 HTTP %d", resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
	if err != nil {
		return CertificateResult{}, err
	}
	pemText := strings.TrimSpace(string(data)) + "\n"
	info, err := setting.CertificateDetails(pemText)
	if err != nil {
		return CertificateResult{}, fmt.Errorf("服务器返回的不是有效证书: %w", err)
	}
	return CertificateResult{URL: url, PEM: pemText, Info: info}, nil
}
