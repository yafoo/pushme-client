package core

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"fmt"
	"log"
	"net"
	"strings"
	"sync/atomic"
	"time"

	db "PushMe/internal/models"
	"PushMe/internal/setting"

	mqtt "github.com/eclipse/paho.mqtt.golang"
)

type mqttService struct {
	core      *Core
	cfg       setting.HostType
	client    mqtt.Client
	connected atomic.Bool
	stopped   atomic.Bool
	ctx       context.Context
	cancel    context.CancelFunc
}

func mqttBrokerURL(cfg setting.HostType) string {
	scheme := "ws"
	if cfg.EffectiveProtocol() == "TCP" {
		scheme = "tcp"
		if cfg.UsesTLS() {
			scheme = "ssl"
		}
	} else if cfg.UsesTLS() {
		scheme = "wss"
	}
	host := strings.TrimSuffix(strings.TrimPrefix(strings.TrimSpace(cfg.Ip), "["), "]")
	return fmt.Sprintf("%s://%s", scheme, net.JoinHostPort(host, strings.TrimSpace(cfg.Port)))
}

func mqttTLSConfig(cfg setting.HostType) (*tls.Config, error) {
	if !cfg.UsesTLS() {
		return nil, nil
	}
	conf := &tls.Config{MinVersion: tls.VersionTLS12}
	if cfg.Tls == "自签名证书" {
		if strings.TrimSpace(cfg.Cert) != "" {
			pool, err := setting.CertPool(cfg.Cert)
			if err != nil {
				return nil, fmt.Errorf("解析自签名证书失败: %w", err)
			}
			// Pin the supplied certificate as the trust anchor. Hostname and
			// expiry are still checked by crypto/tls.
			conf.RootCAs = pool
		} else {
			// Backward compatibility for configs saved by the Wails version,
			// which exposed "自签名证书" before a certificate field existed.
			conf.InsecureSkipVerify = true //nolint:gosec
		}
	}
	return conf, nil
}

func newMQTTService(core *Core, cfg setting.HostType) (*mqttService, error) {
	if strings.TrimSpace(cfg.Ip) == "" || strings.TrimSpace(cfg.Port) == "" || strings.TrimSpace(cfg.PushKey) == "" {
		return nil, fmt.Errorf("自建服务地址、端口和 PushKey 不能为空")
	}
	s := &mqttService{core: core, cfg: cfg}
	opts := mqtt.NewClientOptions()
	opts.AddBroker(mqttBrokerURL(cfg))
	opts.SetProtocolVersion(4) // MQTT 3.1.1, matching mqtt.js used by v4.
	opts.SetClientID("pc_" + cfg.PushKey)
	opts.SetKeepAlive(120 * time.Second)
	opts.SetCleanSession(!cfg.OfflineMsg)
	opts.SetAutoReconnect(true)
	opts.SetMaxReconnectInterval(30 * time.Second)
	opts.SetAutoAckDisabled(true)
	opts.SetOrderMatters(true)
	opts.SetConnectTimeout(5 * time.Second)
	tlsConfig, err := mqttTLSConfig(cfg)
	if err != nil {
		return nil, err
	}
	if tlsConfig != nil {
		opts.SetTLSConfig(tlsConfig)
	}
	opts.SetOnConnectHandler(func(cl mqtt.Client) {
		s.connected.Store(true)
		core.publish(Event{Kind: EventStatus})
		qos := byte(0)
		if cfg.OfflineMsg {
			qos = 1
		}
		tok := cl.Subscribe(cfg.PushKey, qos, s.onMessage)
		go func() {
			if !tok.WaitTimeout(15 * time.Second) {
				log.Printf("MQTT 订阅超时: %s", cfg.PushKey)
				return
			}
			if err := tok.Error(); err != nil {
				log.Printf("MQTT 订阅失败: %v", err)
			}
		}()
	})
	opts.SetConnectionLostHandler(func(_ mqtt.Client, err error) {
		s.connected.Store(false)
		core.publish(Event{Kind: EventStatus})
		log.Printf("MQTT 连接断开: %v", err)
	})
	opts.SetReconnectingHandler(func(mqtt.Client, *mqtt.ClientOptions) {
		s.connected.Store(false)
		core.publish(Event{Kind: EventStatus})
	})
	s.client = mqtt.NewClient(opts)
	return s, nil
}

func (s *mqttService) start() {
	s.ctx, s.cancel = context.WithCancel(s.core.ctx)
	s.core.wg.Add(1)
	go func() {
		defer s.core.wg.Done()
		// Retry the initial connection here so shutdown never depends on
		// Paho's internal connect-retry loop. AutoReconnect takes over after
		// the first successful connection.
		backoff := 2 * time.Second
		for {
			tok := s.client.Connect()
			if tok.WaitTimeout(8 * time.Second) {
				if err := tok.Error(); err == nil {
					return
				} else {
					log.Printf("MQTT 连接失败: %v", err)
				}
			} else {
				log.Printf("MQTT 初始连接超时")
			}
			s.core.publish(Event{Kind: EventStatus})
			select {
			case <-s.ctx.Done():
				return
			case <-time.After(backoff):
			}
			if backoff < 30*time.Second {
				backoff *= 2
				if backoff > 30*time.Second {
					backoff = 30 * time.Second
				}
			}
		}
	}()
}

func (s *mqttService) onMessage(_ mqtt.Client, m mqtt.Message) {
	// Only accept the configured topic even if a broker delivers something
	// else through a shared client.
	if m.Topic() != s.cfg.PushKey {
		return
	}
	var incoming db.Msg
	if err := json.Unmarshal(m.Payload(), &incoming); err != nil {
		log.Printf("MQTT 消息解析失败: %v", err)
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if _, err := s.core.Process(ctx, incoming); err != nil {
		// Do not ACK a QoS 1 message that could not be committed. It is
		// redelivered when the session reconnects.
		log.Printf("MQTT 消息入库失败: %v", err)
		return
	}
	m.Ack()
}

func (s *mqttService) Connected() bool {
	return s.connected.Load()
}

func (s *mqttService) stop() {
	if s.stopped.Swap(true) {
		return
	}
	s.connected.Store(false)
	if s.cancel != nil {
		s.cancel()
	}
	if s.client != nil && s.client.IsConnected() {
		s.client.Disconnect(250)
	}
}
