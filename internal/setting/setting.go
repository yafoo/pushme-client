package setting

import (
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

type SettingType struct {
	Api    ApiType    `json:"api"`
	Host   HostType   `json:"host"`
	Repost RepostType `json:"repost"`
	Notice NoticeType `json:"notice"`
	Other  OtherType  `json:"other"`
	System SystemType `json:"system"`
}

type ApiType struct {
	Enable    bool   `json:"enable"`
	Ip        string `json:"ip"`
	Port      string `json:"port"`
	VerifyKey bool   `json:"verify_key"`
}

type HostType struct {
	Enable     bool   `json:"enable"`
	Protocol   string `json:"protocol"`
	Tls        string `json:"tls"`
	Ip         string `json:"ip"`
	Port       string `json:"port"`
	OfflineMsg bool   `json:"offline_msg"`
	PushKey    string `json:"push_key"`
	Cert       string `json:"cert"`
}

// EffectiveProtocol keeps configs written before Protocol existed on the
// historical WebSocket transport.
func (h HostType) EffectiveProtocol() string {
	if h.Protocol == "TCP" {
		return "TCP"
	}
	return "WebSocket"
}

func (h HostType) UsesTLS() bool {
	return h.Tls != "" && h.Tls != "无证书"
}

type RepostType struct {
	Enable  bool   `json:"enable"`
	Url     string `json:"url"`
	Method  string `json:"method"`
	Limit   string `json:"limit"`
	Omit    string `json:"omit"`
	PushKey bool   `json:"push_key"`
}

type NoticeType struct {
	Enable   bool   `json:"enable"`
	Duration string `json:"duration"`
	Audio    string `json:"audio"`
	Speak    string `json:"speak"`
}

type OtherType struct {
	HtmlJs bool `json:"html_js"`
}

type SystemType struct {
	Enable bool   `json:"enable"`
	Theme  string `json:"theme"`
}

// Store owns the settings file and the in-memory snapshot. HTTP, MQTT, the
// native UI and the WebView renderer may all read it concurrently.
type Store struct {
	mu    sync.RWMutex
	path  string
	value SettingType
}

func NewStore(path string) (*Store, error) {
	s := &Store{path: path, value: GetSettingDefault()}
	data, err := os.ReadFile(path)
	switch {
	case errors.Is(err, os.ErrNotExist):
		if err := s.write(s.value); err != nil {
			return nil, err
		}
	case err != nil:
		return nil, fmt.Errorf("读取配置文件出错: %w", err)
	default:
		if err := json.Unmarshal(data, &s.value); err != nil {
			return nil, fmt.Errorf("解析配置文件出错: %w", err)
		}
		s.value.System.Theme = NormalizeTheme(s.value.System.Theme)
	}
	return s, nil
}

func (s *Store) Get() SettingType {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.value
}

// Path is the settings file this store owns. UI state kept beside it, such
// as detail-state.json, uses the same directory without sharing this file.
func (s *Store) Path() string {
	return s.path
}

func (s *Store) Save(value SettingType) error {
	value.System.Theme = NormalizeTheme(value.System.Theme)
	if err := validate(value); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.write(value); err != nil {
		return err
	}
	s.value = value
	return nil
}

func (s *Store) write(value SettingType) error {
	data, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return fmt.Errorf("生成配置文件失败: %w", err)
	}
	dir := filepath.Dir(s.path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, "setting-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmpName, s.path)
}

func validate(value SettingType) error {
	if value.Api.Port == "" {
		return errors.New("接口端口不能为空")
	}
	if _, err := net.LookupPort("tcp", value.Api.Port); err != nil {
		return fmt.Errorf("接口端口无效: %w", err)
	}
	if value.Host.Enable {
		if strings.TrimSpace(value.Host.Ip) == "" || strings.TrimSpace(value.Host.Port) == "" || strings.TrimSpace(value.Host.PushKey) == "" {
			return errors.New("自建服务地址、端口和 PushKey 不能为空")
		}
		if strings.Contains(strings.ToLower(value.Host.Ip), "http") {
			return errors.New("自建服务IP或域名不能带http://或https://")
		}
		if _, err := net.LookupPort("tcp", value.Host.Port); err != nil {
			return fmt.Errorf("自建服务端口无效: %w", err)
		}
		if p := value.Host.EffectiveProtocol(); p != "WebSocket" && p != "TCP" {
			return fmt.Errorf("不支持的自建服务协议: %s", p)
		}
		if value.Host.Cert != "" {
			if _, err := ParseCertificate(value.Host.Cert); err != nil {
				return fmt.Errorf("自签名证书无效: %w", err)
			}
		}
	}
	if value.Repost.Enable && strings.TrimSpace(value.Repost.Url) == "" {
		return errors.New("请填写接收消息转发的网址")
	}
	return nil
}

func GetSettingDefault() SettingType {
	return SettingType{
		Api: ApiType{
			Enable:    true,
			Ip:        "",
			Port:      "3010",
			VerifyKey: false,
		},
		Host: HostType{
			Enable:     false,
			Protocol:   "WebSocket",
			Tls:        "无证书",
			Ip:         "",
			Port:       "3100",
			OfflineMsg: false,
			PushKey:    "",
		},
		Repost: RepostType{
			Enable:  false,
			Url:     "",
			Method:  "POST/JSON",
			Limit:   "",
			Omit:    "",
			PushKey: false,
		},
		Notice: NoticeType{
			Enable:   true,
			Duration: "short",
			Audio:    "default",
			Speak:    "",
		},
		Other: OtherType{HtmlJs: false},
		System: SystemType{
			Theme: ThemeSystem,
		},
	}
}

func FormatIP(ipStr string) string {
	if strings.HasPrefix(ipStr, "[") && strings.HasSuffix(ipStr, "]") {
		return ipStr
	}
	ip := net.ParseIP(ipStr)
	if ip == nil {
		return ""
	}
	if ip.To4() != nil {
		return ipStr
	}
	return fmt.Sprintf("[%s]", ipStr)
}
