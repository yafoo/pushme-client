package core

import (
	"context"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"testing"
	"time"

	db "PushMe/internal/models"
	dbMsg "PushMe/internal/models/msg"
	"PushMe/internal/setting"

	mochi "github.com/mochi-mqtt/server/v2"
	"github.com/mochi-mqtt/server/v2/hooks/auth"
	"github.com/mochi-mqtt/server/v2/listeners"
)

type recordingNotifier struct{ ch chan db.Msg }

func (n recordingNotifier) Notify(msg db.Msg) { n.ch <- msg }

func newTestCore(t *testing.T) (*Core, *setting.Store) {
	t.Helper()
	if err := db.InitDb(filepath.Join(t.TempDir(), "data.db")); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if sqlDB, err := db.Db.DB(); err == nil {
			_ = sqlDB.Close()
		}
	})
	store, err := setting.NewStore(filepath.Join(t.TempDir(), "setting.json"))
	if err != nil {
		t.Fatal(err)
	}
	cfg := store.Get()
	cfg.Api.Enable = false
	cfg.Host.Enable = false
	if err := store.Save(cfg); err != nil {
		t.Fatal(err)
	}
	c, err := New(store)
	if err != nil {
		t.Fatal(err)
	}
	return c, store
}

func TestProcessRunsPluginThenCommitsAndNotifies(t *testing.T) {
	c, _ := newTestCore(t)
	defer c.Close()
	if err := db.Db.Create(&db.Plugin{Title: "prefix", Content: `function (msg, next) { msg.title = "P:" + msg.title; next(); }`, State: 1}).Error; err != nil {
		t.Fatal(err)
	}
	if err := c.ReloadPlugins(); err != nil {
		t.Fatal(err)
	}
	note := make(chan db.Msg, 1)
	c.SetNotifier(recordingNotifier{note})

	res, err := c.Process(context.Background(), db.Msg{Title: "hello", Content: "body", Type: "text"})
	if err != nil {
		t.Fatal(err)
	}
	if res.Title != "P:hello" {
		t.Fatalf("title = %q", res.Title)
	}
	if got := dbMsg.Get(int(res.ID)); got.Title != "P:hello" {
		t.Fatalf("stored title = %q", got.Title)
	}
	select {
	case n := <-note:
		if n.ID != res.ID {
			t.Fatalf("notification id = %d, want %d", n.ID, res.ID)
		}
	case <-time.After(time.Second):
		t.Fatal("notification not sent")
	}
}

func TestProcessFallsBackToOriginalOnPluginFailure(t *testing.T) {
	c, _ := newTestCore(t)
	defer c.Close()
	if err := db.Db.Create(&db.Plugin{Title: "broken", Content: `function (msg, next) { throw new Error("boom"); }`, State: 1}).Error; err != nil {
		t.Fatal(err)
	}
	if err := c.ReloadPlugins(); err != nil {
		t.Fatal(err)
	}
	res, err := c.Process(context.Background(), db.Msg{Title: "original", Content: "body", Type: "text"})
	if err != nil {
		t.Fatal(err)
	}
	if res.Title != "original" || res.ID == 0 {
		t.Fatalf("message was not preserved: %#v", res)
	}
}

func TestProcessPreservesTitleGrouping(t *testing.T) {
	c, _ := newTestCore(t)
	defer c.Close()
	res, err := c.Process(context.Background(), db.Msg{Title: "[#alice] Grouped", Content: "body", Type: "text"})
	if err != nil {
		t.Fatal(err)
	}
	if res.User != "alice" || res.Title != "Grouped" {
		t.Fatalf("grouping was lost: user=%q title=%q", res.User, res.Title)
	}
	if got := dbMsg.Get(int(res.ID)); got.User != "alice" {
		t.Fatalf("stored user = %q", got.User)
	}
}

func TestHTTPHandlerParsesJSONAndRequiresKey(t *testing.T) {
	c, store := newTestCore(t)
	defer c.Close()
	cfg := store.Get()
	cfg.Api.Enable = true
	cfg.Api.VerifyKey = true
	cfg.Host.PushKey = "secret"
	if err := store.Save(cfg); err != nil {
		t.Fatal(err)
	}
	svc := &httpService{core: c}

	post := func(body string) string {
		req := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		svc.handle(rec, req)
		return rec.Body.String()
	}
	if got := post(`{"title":"x","content":"y","push_key":"wrong"}`); got != apiStatus["pushkey"] {
		t.Fatalf("wrong key response = %q", got)
	}
	if got := post(`{"title":"x","content":"y","push_key":"secret"}`); got != "success" {
		t.Fatalf("response = %q", got)
	}
	if got := dbMsg.CountText(); got != 1 {
		t.Fatalf("stored count = %d", got)
	}
	old, err := c.Process(context.Background(), db.Msg{Title: "original", Content: "untouched", Type: "text"})
	if err != nil {
		t.Fatal(err)
	}
	if got := post(fmt.Sprintf(`{"id":%d,"title":"overwritten","content":"changed","type":"text","user":"mallory","face":"X","theme":"i","push_key":"secret"}`, old.ID)); got != "success" {
		t.Fatalf("response with caller supplied id = %q", got)
	}
	if got := dbMsg.Get(int(old.ID)); got.Title != "original" || got.Content != "untouched" || got.User != "" || got.Face != "" || got.Theme != "" {
		t.Fatalf("HTTP caller changed protected fields or overwrote an existing row: %#v", got)
	}
	if got := dbMsg.CountText(); got != 3 {
		t.Fatalf("message with caller supplied id was not added as a new row: count = %d", got)
	}
}

func TestRepostMethodsAndFilters(t *testing.T) {
	c, _ := newTestCore(t)
	defer c.Close()
	var gotMethod, gotTitle string
	var gotQuery url.Values
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotMethod = r.Method
		gotQuery = r.URL.Query()
		switch r.Method {
		case http.MethodPost:
			var data map[string]string
			_ = json.NewDecoder(r.Body).Decode(&data)
			gotTitle = data["title"]
		default:
			gotTitle = r.URL.Query().Get("title")
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()
	msg := db.Msg{Title: "Alert", Content: "body", Type: "text"}
	if err := c.repost(context.Background(), setting.RepostType{Url: srv.URL, Method: "GET"}, setting.HostType{}, msg); err != nil {
		t.Fatal(err)
	}
	if gotMethod != http.MethodGet || gotTitle != "Alert" || gotQuery.Get("content") != "body" {
		t.Fatalf("unexpected GET: %s %q %v", gotMethod, gotTitle, gotQuery)
	}
	if err := c.repost(context.Background(), setting.RepostType{Url: srv.URL, Method: "POST/JSON", Limit: "Alert|Error"}, setting.HostType{}, msg); err != nil {
		t.Fatal(err)
	}
	if gotMethod != http.MethodPost || gotTitle != "Alert" {
		t.Fatalf("unexpected POST: %s %q", gotMethod, gotTitle)
	}
	before := gotMethod
	if err := c.repost(context.Background(), setting.RepostType{Url: srv.URL, Method: "POST/JSON", Limit: "other"}, setting.HostType{}, msg); err != nil {
		t.Fatal(err)
	}
	if gotMethod != before {
		t.Fatal("filtered message was still forwarded")
	}
}

func TestMQTTBrokerURL(t *testing.T) {
	cases := []struct {
		cfg  setting.HostType
		want string
	}{
		{setting.HostType{Ip: "192.168.1.8", Port: "3100", Tls: "无证书"}, "ws://192.168.1.8:3100"},
		{setting.HostType{Ip: "example.com", Port: "443", Tls: "公共证书"}, "wss://example.com:443"},
		{setting.HostType{Ip: "::1", Port: "3100", Tls: "自签名证书"}, "wss://[::1]:3100"},
		{setting.HostType{Protocol: "TCP", Ip: "192.168.1.8", Port: "1883", Tls: "无证书"}, "tcp://192.168.1.8:1883"},
		{setting.HostType{Protocol: "TCP", Ip: "example.com", Port: "8883", Tls: "公共证书"}, "ssl://example.com:8883"},
		{setting.HostType{Protocol: "TCP", Ip: "::1", Port: "8883", Tls: "自签名证书"}, "ssl://[::1]:8883"},
	}
	for _, tc := range cases {
		if got := mqttBrokerURL(tc.cfg); got != tc.want {
			t.Errorf("url = %q, want %q", got, tc.want)
		}
	}
}

func certificatePEM(cert *x509.Certificate) string {
	return string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: cert.Raw}))
}

func TestFetchCertificateMatchesAndroidEndpoint(t *testing.T) {
	var srv *httptest.Server
	srv = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/certs/cert.crt" {
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write([]byte(certificatePEM(srv.Certificate())))
	}))
	defer srv.Close()
	host, port, _ := net.SplitHostPort(srv.Listener.Addr().String())
	c, _ := newTestCore(t)
	defer c.Close()
	res, err := c.FetchCertificate(context.Background(), host, port)
	if err != nil {
		t.Fatal(err)
	}
	if res.PEM == "" || res.Info.NotAfter == "" || res.URL != "https://"+srv.Listener.Addr().String()+"/certs/cert.crt" {
		t.Fatalf("unexpected certificate result: %+v", res)
	}
	if _, err := setting.CertificateDetails(res.PEM); err != nil {
		t.Fatalf("fetched PEM does not parse: %v", err)
	}
}

func TestFetchCertificateDoesNotUseLegacyDownload(t *testing.T) {
	var srv *httptest.Server
	srv = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/certs/download" {
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write([]byte(certificatePEM(srv.Certificate())))
	}))
	defer srv.Close()
	host, port, _ := net.SplitHostPort(srv.Listener.Addr().String())
	c, _ := newTestCore(t)
	defer c.Close()
	if _, err := c.FetchCertificate(context.Background(), host, port); err == nil {
		t.Fatal("legacy browser-download endpoint must not be used for MQTT certificate pinning")
	}
}

func TestMQTTTLSConfigPinsSuppliedCertificate(t *testing.T) {
	srv := httptest.NewTLSServer(http.NotFoundHandler())
	defer srv.Close()
	pemText := certificatePEM(srv.Certificate())
	cfg, err := mqttTLSConfig(setting.HostType{Tls: "自签名证书", Cert: pemText})
	if err != nil {
		t.Fatal(err)
	}
	if cfg.RootCAs == nil || cfg.InsecureSkipVerify {
		t.Fatalf("certificate was not pinned: %+v", cfg)
	}
	legacy, err := mqttTLSConfig(setting.HostType{Tls: "自签名证书"})
	if err != nil || !legacy.InsecureSkipVerify {
		t.Fatalf("legacy config should remain compatible: %+v %v", legacy, err)
	}
	if _, err := mqttTLSConfig(setting.HostType{Tls: "自签名证书", Cert: "not a certificate"}); err == nil {
		t.Fatal("invalid certificate must fail")
	}
}

func TestCloseDoesNotHangWhenBrokerIsUnreachable(t *testing.T) {
	c, store := newTestCore(t)
	cfg := store.Get()
	cfg.Host = setting.HostType{Enable: true, Ip: "127.0.0.1", Port: "1", PushKey: "test", Tls: "无证书"}
	if err := store.Save(cfg); err != nil {
		t.Fatal(err)
	}
	c.Start(context.Background())
	time.Sleep(300 * time.Millisecond)
	done := make(chan struct{})
	go func() {
		c.Close()
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(4 * time.Second):
		t.Fatal("Close blocked while MQTT broker was unreachable")
	}
}

func TestMQTTWebSocketReceivesAndCommitsMessage(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := ln.Addr().String()
	_ = ln.Close()

	broker := mochi.New(&mochi.Options{InlineClient: true})
	if err := broker.AddHook(new(auth.AllowHook), nil); err != nil {
		t.Fatal(err)
	}
	if err := broker.AddListener(listeners.NewWebsocket(listeners.Config{ID: "ws-test", Address: addr})); err != nil {
		t.Fatal(err)
	}
	go func() { _ = broker.Serve() }()
	t.Cleanup(func() { _ = broker.Close() })

	c, store := newTestCore(t)
	host, port, _ := net.SplitHostPort(addr)
	cfg := store.Get()
	cfg.Host = setting.HostType{Enable: true, Ip: host, Port: port, PushKey: "pushme-test", Tls: "无证书"}
	if err := store.Save(cfg); err != nil {
		t.Fatal(err)
	}
	c.Start(context.Background())
	defer c.Close()

	deadline := time.Now().Add(5 * time.Second)
	for !c.Status().HostConnected {
		if time.Now().After(deadline) {
			t.Fatalf("MQTT client did not connect: %+v", c.Status())
		}
		time.Sleep(25 * time.Millisecond)
	}
	// The subscription is issued from OnConnect; allow its SUBACK to arrive.
	time.Sleep(150 * time.Millisecond)
	payload := []byte(`{"title":"MQTT smoke","content":"over websocket","type":"text"}`)
	if err := broker.Publish("pushme-test", payload, false, 1); err != nil {
		t.Fatal(err)
	}
	deadline = time.Now().Add(5 * time.Second)
	for {
		if got := dbMsg.CountText(); got == 1 {
			break
		} else if time.Now().After(deadline) {
			t.Fatalf("MQTT message was not committed, count=%d", got)
		}
		time.Sleep(25 * time.Millisecond)
	}
	msgs := dbMsg.MsgList(1, 10)
	if len(msgs) != 1 || msgs[0].Title != "MQTT smoke" || msgs[0].Content != "over websocket" {
		t.Fatalf("unexpected committed message: %#v", msgs)
	}

	// A message for another topic must not reach the ingestion pipeline.
	if err := broker.Publish("other-topic", []byte(fmt.Sprintf(`{"title":"ignored","content":"x","type":"text"}`)), false, 1); err != nil {
		t.Fatal(err)
	}
	time.Sleep(200 * time.Millisecond)
	if got := dbMsg.CountText(); got != 1 {
		t.Fatalf("wrong-topic message was committed: count=%d", got)
	}
}

func TestMQTTTCPReceivesAndCommitsMessage(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := ln.Addr().String()
	_ = ln.Close()
	broker := mochi.New(&mochi.Options{InlineClient: true})
	if err := broker.AddHook(new(auth.AllowHook), nil); err != nil {
		t.Fatal(err)
	}
	if err := broker.AddListener(listeners.NewTCP(listeners.Config{ID: "tcp-test", Address: addr})); err != nil {
		t.Fatal(err)
	}
	go func() { _ = broker.Serve() }()
	t.Cleanup(func() { _ = broker.Close() })

	c, store := newTestCore(t)
	host, port, _ := net.SplitHostPort(addr)
	cfg := store.Get()
	cfg.Host = setting.HostType{Enable: true, Protocol: "TCP", Ip: host, Port: port, PushKey: "pushme-tcp", Tls: "无证书"}
	if err := store.Save(cfg); err != nil {
		t.Fatal(err)
	}
	c.Start(context.Background())
	defer c.Close()
	deadline := time.Now().Add(5 * time.Second)
	for !c.Status().HostConnected {
		if time.Now().After(deadline) {
			t.Fatalf("TCP MQTT client did not connect: %+v", c.Status())
		}
		time.Sleep(25 * time.Millisecond)
	}
	time.Sleep(150 * time.Millisecond)
	if err := broker.Publish("pushme-tcp", []byte(`{"title":"TCP smoke","content":"plain tcp","type":"text"}`), false, 1); err != nil {
		t.Fatal(err)
	}
	deadline = time.Now().Add(5 * time.Second)
	for dbMsg.CountText() != 1 {
		if time.Now().After(deadline) {
			t.Fatal("TCP MQTT message was not committed")
		}
		time.Sleep(25 * time.Millisecond)
	}
	if got := dbMsg.MsgList(1, 1)[0].Title; got != "TCP smoke" {
		t.Fatalf("stored title = %q", got)
	}
}

func TestMQTTTCPWithTLSUsesPinnedCertificate(t *testing.T) {
	certServer := httptest.NewTLSServer(http.NotFoundHandler())
	tlsCfg := certServer.TLS.Clone()
	pemText := certificatePEM(certServer.Certificate())
	certServer.Close()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := ln.Addr().String()
	_ = ln.Close()
	broker := mochi.New(&mochi.Options{InlineClient: true})
	if err := broker.AddHook(new(auth.AllowHook), nil); err != nil {
		t.Fatal(err)
	}
	if err := broker.AddListener(listeners.NewTCP(listeners.Config{ID: "tcp-tls-test", Address: addr, TLSConfig: tlsCfg})); err != nil {
		t.Fatal(err)
	}
	go func() { _ = broker.Serve() }()
	t.Cleanup(func() { _ = broker.Close() })

	c, store := newTestCore(t)
	host, port, _ := net.SplitHostPort(addr)
	cfg := store.Get()
	cfg.Host = setting.HostType{Enable: true, Protocol: "TCP", Ip: host, Port: port, PushKey: "pushme-tcp-tls", Tls: "自签名证书", Cert: pemText}
	if err := store.Save(cfg); err != nil {
		t.Fatal(err)
	}
	c.Start(context.Background())
	defer c.Close()
	deadline := time.Now().Add(6 * time.Second)
	for !c.Status().HostConnected {
		if time.Now().After(deadline) {
			t.Fatalf("TCP TLS client did not connect: %+v", c.Status())
		}
		time.Sleep(25 * time.Millisecond)
	}
	time.Sleep(150 * time.Millisecond)
	if err := broker.Publish("pushme-tcp-tls", []byte(`{"title":"TCP TLS smoke","content":"pinned","type":"text"}`), false, 1); err != nil {
		t.Fatal(err)
	}
	deadline = time.Now().Add(5 * time.Second)
	for dbMsg.CountText() != 1 {
		if time.Now().After(deadline) {
			t.Fatal("TCP TLS MQTT message was not committed")
		}
		time.Sleep(25 * time.Millisecond)
	}
}

func TestMQTTWSSAcceptsExplicitSelfSignedMode(t *testing.T) {
	// Borrow a throwaway self-signed certificate from httptest; the broker
	// presents it and the core's "自签名证书" setting must accept it over wss.
	certServer := httptest.NewTLSServer(http.NotFoundHandler())
	tlsCfg := certServer.TLS.Clone()
	pemText := certificatePEM(certServer.Certificate())
	certServer.Close()

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := ln.Addr().String()
	_ = ln.Close()
	broker := mochi.New(&mochi.Options{InlineClient: true})
	if err := broker.AddHook(new(auth.AllowHook), nil); err != nil {
		t.Fatal(err)
	}
	if err := broker.AddListener(listeners.NewWebsocket(listeners.Config{ID: "wss-test", Address: addr, TLSConfig: tlsCfg})); err != nil {
		t.Fatal(err)
	}
	go func() { _ = broker.Serve() }()
	t.Cleanup(func() { _ = broker.Close() })

	c, store := newTestCore(t)
	host, port, _ := net.SplitHostPort(addr)
	cfg := store.Get()
	cfg.Host = setting.HostType{Enable: true, Ip: host, Port: port, PushKey: "pushme-tls", Tls: "自签名证书", OfflineMsg: true, Cert: pemText}
	if err := store.Save(cfg); err != nil {
		t.Fatal(err)
	}
	c.Start(context.Background())
	defer c.Close()
	deadline := time.Now().Add(6 * time.Second)
	for !c.Status().HostConnected {
		if time.Now().After(deadline) {
			t.Fatalf("wss client did not connect: %+v", c.Status())
		}
		time.Sleep(25 * time.Millisecond)
	}
	time.Sleep(150 * time.Millisecond)
	if err := broker.Publish("pushme-tls", []byte(`{"title":"TLS smoke","content":"secure","type":"text"}`), false, 1); err != nil {
		t.Fatal(err)
	}
	deadline = time.Now().Add(5 * time.Second)
	for dbMsg.CountText() != 1 {
		if time.Now().After(deadline) {
			t.Fatal("wss message was not committed")
		}
		time.Sleep(25 * time.Millisecond)
	}
	if got := dbMsg.MsgList(1, 1)[0].Title; got != "TLS smoke" {
		t.Fatalf("stored title = %q", got)
	}
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestCheckVersionParsesUpdateResponse(t *testing.T) {
	c, _ := newTestCore(t)
	defer c.Close()
	var gotBody, response string
	c.client.Transport = roundTripFunc(func(r *http.Request) (*http.Response, error) {
		data, _ := io.ReadAll(r.Body)
		gotBody = string(data)
		return &http.Response{
			StatusCode: http.StatusOK,
			Body:       io.NopCloser(strings.NewReader(response)),
			Header:     make(http.Header),
		}, nil
	})
	response = `{"update":"- 修复消息同步\n- 改进通知","version":"v4.2.0"}`
	res, err := c.CheckVersion(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if res.Update != "- 修复消息同步\n- 改进通知" || res.Version != "v4.2.0" {
		t.Fatalf("version result = %#v", res)
	}
	if !strings.Contains(gotBody, `"version"`) {
		t.Fatalf("request body = %q", gotBody)
	}
	response = `{"update":"","version":"v4.1.0"}`
	res, err = c.CheckVersion(context.Background())
	if err != nil || res.Update != "" {
		t.Fatalf("up-to-date response = %#v, %v", res, err)
	}
	response = "service unavailable"
	if _, err := c.CheckVersion(context.Background()); err == nil || !strings.Contains(err.Error(), response) {
		t.Fatalf("plain text response error = %v", err)
	}
}

func TestLocalNotesBypassPluginsAndClearKeepsData(t *testing.T) {
	c, _ := newTestCore(t)
	defer c.Close()
	if err := db.Db.Create(&db.Plugin{Title: "reject", Content: `function (msg, next) { msg.title = "plugin"; throw new Error("no"); }`, State: 1}).Error; err != nil {
		t.Fatal(err)
	}
	if err := c.ReloadPlugins(); err != nil {
		t.Fatal(err)
	}
	note := make(chan db.Msg, 1)
	c.SetNotifier(recordingNotifier{note})
	saved, err := c.AddNote("本地便签", "保留内容", "2026-12-19 00:00:00")
	if err != nil {
		t.Fatal(err)
	}
	if saved.Title != "本地便签" || saved.Type != "note" {
		t.Fatalf("local note went through a plugin: %#v", saved)
	}
	select {
	case msg := <-note:
		t.Fatalf("local note unexpectedly raised a notification: %#v", msg)
	default:
	}
	if _, err := c.Process(context.Background(), db.Msg{Title: "notification", Content: "remove me", Type: "text"}); err != nil {
		t.Fatal(err)
	}
	if c.CountText() != 1 {
		t.Fatalf("text count before clear = %d", c.CountText())
	}
	if !c.ClearText() || c.CountText() != 0 {
		t.Fatalf("notification messages were not cleared: count = %d", c.CountText())
	}
	if got := c.GetMessage(saved.ID); got.Title != "本地便签" || got.Content != "保留内容" {
		t.Fatalf("clearing notifications deleted a data message: %#v", got)
	}
}
