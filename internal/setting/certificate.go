package setting

import (
	"crypto/x509"
	"encoding/pem"
	"errors"
	"fmt"
	"strings"
	"time"
)

type CertificateInfo struct {
	Subject     string   `json:"subject"`
	Issuer      string   `json:"issuer"`
	NotBefore   string   `json:"notBefore"`
	NotAfter    string   `json:"notAfter"`
	DNSNames    []string `json:"dnsNames"`
	IPAddresses []string `json:"ipAddresses"`
}

// ParseCertificate decodes the first X.509 certificate in a PEM bundle.
func ParseCertificate(text string) (*x509.Certificate, error) {
	block, _ := pem.Decode([]byte(strings.TrimSpace(text)))
	if block == nil || block.Type != "CERTIFICATE" {
		return nil, errors.New("不是 PEM 格式的 CERTIFICATE")
	}
	cert, err := x509.ParseCertificate(block.Bytes)
	if err != nil {
		return nil, err
	}
	return cert, nil
}

func CertificateDetails(text string) (CertificateInfo, error) {
	cert, err := ParseCertificate(text)
	if err != nil {
		return CertificateInfo{}, err
	}
	info := CertificateInfo{
		Subject:   cert.Subject.String(),
		Issuer:    cert.Issuer.String(),
		NotBefore: cert.NotBefore.Local().Format("2006-01-02 15:04:05"),
		NotAfter:  cert.NotAfter.Local().Format("2006-01-02 15:04:05"),
		DNSNames:  append([]string(nil), cert.DNSNames...),
	}
	for _, ip := range cert.IPAddresses {
		info.IPAddresses = append(info.IPAddresses, ip.String())
	}
	return info, nil
}

func CertificateSummary(info CertificateInfo) string {
	domains := append(append([]string(nil), info.DNSNames...), info.IPAddresses...)
	domainText := strings.Join(domains, ", ")
	if domainText == "" {
		domainText = "（证书未列出 DNS/IP SAN）"
	}
	return fmt.Sprintf("生效：%s\n到期：%s\n主体：%s\n颁发者：%s\n域名/IP：%s",
		info.NotBefore, info.NotAfter, info.Subject, info.Issuer, domainText)
}

// CertPool returns a trust pool containing every certificate in the PEM text.
func CertPool(text string) (*x509.CertPool, error) {
	pool := x509.NewCertPool()
	if !pool.AppendCertsFromPEM([]byte(text)) {
		return nil, errors.New("PEM 中没有可用证书")
	}
	return pool, nil
}

func CertificateExpired(cert *x509.Certificate, now time.Time) bool {
	return now.Before(cert.NotBefore) || now.After(cert.NotAfter)
}
