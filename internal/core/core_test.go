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
	"reflect"
	"runtime"
	"strings"
	"testing"
	"time"

	"PushMe/constant"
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

func versionHTTPResponse(t *testing.T, status int, body string, finalURL string) *http.Response {
	t.Helper()
	req, err := http.NewRequest(http.MethodGet, finalURL, nil)
	if err != nil {
		t.Fatal(err)
	}
	return &http.Response{
		StatusCode: status,
		Body:       io.NopCloser(strings.NewReader(body)),
		Header:     make(http.Header),
		Request:    req,
	}
}

func giteeReleaseJSON(t *testing.T, tag string, manifestURL string) string {
	t.Helper()
	assets := []map[string]string{{"name": "PushMe.exe", "browser_download_url": "https://gitee.com/yafu/pushme-client/releases/download/" + tag + "/PushMe.exe"}}
	if manifestURL != "" {
		assets = append(assets, map[string]string{"name": "update.json", "browser_download_url": manifestURL})
	}
	body, err := json.Marshal(map[string]any{"tag_name": tag, "assets": assets})
	if err != nil {
		t.Fatal(err)
	}
	return string(body)
}

func TestCheckVersionReadsManifestAndSelectsPlatformAsset(t *testing.T) {
	c, _ := newTestCore(t)
	defer c.Close()
	const manifestURL = "https://gitee.com/yafu/pushme-client/releases/download/v99.0.0/update.json"
	platform := runtime.GOOS + "-" + runtime.GOARCH
	payload, err := json.Marshal(updateManifest{
		Version: "v99.0.0",
		Notes:   "  - 修复消息同步\n- 改进通知  ",
		Assets: map[string]UpdateAsset{
			platform: {
				Size:   123456,
				SHA256: strings.Repeat("A1", 32),
				Mirrors: []string{
					"https://gitee.com/yafu/pushme-client/releases/download/v99.0.0/PushMe.exe",
					"PushMe%20portable.exe",
				},
			},
			"not-this-platform": {Size: 1, SHA256: strings.Repeat("00", 32), Mirrors: []string{"https://example.invalid/other"}},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	var requests []string
	c.client.Transport = roundTripFunc(func(r *http.Request) (*http.Response, error) {
		requests = append(requests, r.URL.String())
		if r.URL.String() == constant.GiteeLatestReleaseAPIURL {
			if r.Method != http.MethodGet || r.Header.Get("Accept") != "application/json" {
				t.Errorf("Gitee release request = %s Accept=%q", r.Method, r.Header.Get("Accept"))
			}
			return versionHTTPResponse(t, http.StatusOK, giteeReleaseJSON(t, "v99.0.0", manifestURL), constant.GiteeLatestReleaseAPIURL), nil
		}
		if r.URL.String() == manifestURL {
			return versionHTTPResponse(t, http.StatusOK, string(payload), manifestURL), nil
		}
		t.Errorf("unexpected request %s", r.URL)
		return versionHTTPResponse(t, http.StatusNotFound, "", r.URL.String()), nil
	})
	res, err := c.CheckVersion(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if res.Update != "- 修复消息同步\n- 改进通知" || res.Version != "v99.0.0" || res.Asset == nil {
		t.Fatalf("version result = %#v", res)
	}
	if res.Asset.Size != 123456 || res.Asset.SHA256 != strings.Repeat("a1", 32) {
		t.Fatalf("asset metadata = %#v", res.Asset)
	}
	wantMirrors := []string{
		"https://gitee.com/yafu/pushme-client/releases/download/v99.0.0/PushMe.exe",
		"https://gitee.com/yafu/pushme-client/releases/download/v99.0.0/PushMe%20portable.exe",
	}
	if !reflect.DeepEqual(res.Asset.Mirrors, wantMirrors) {
		t.Fatalf("mirrors = %#v, want Gitee first then its resolved URL %#v", res.Asset.Mirrors, wantMirrors)
	}
	if want := []string{constant.GiteeLatestReleaseAPIURL, manifestURL}; !reflect.DeepEqual(requests, want) {
		t.Fatalf("requests = %#v, want Gitee release lookup then versioned manifest %#v", requests, want)
	}
}

func TestCheckVersionFallsBackToGitHubManifest(t *testing.T) {
	manifestURL := "https://gitee.com/yafu/pushme-client/releases/download/v99.0.0/update.json"
	payload := `{"version":"v99.0.0","assets":{"` + runtime.GOOS + `-` + runtime.GOARCH + `":{"size":12,"sha256":"` + strings.Repeat("ab", 32) + `","mirrors":["PushMe.exe"]}}}`
	for _, tc := range []struct {
		name     string
		manifest int
		want     []string
	}{
		{"release listing unavailable", http.StatusNotFound, []string{constant.GiteeLatestReleaseAPIURL, constant.UpdateManifestURL}},
		{"Gitee manifest unavailable", http.StatusOK, []string{constant.GiteeLatestReleaseAPIURL, manifestURL, constant.UpdateManifestURL}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c, _ := newTestCore(t)
			defer c.Close()
			var calls []string
			c.client.Transport = roundTripFunc(func(r *http.Request) (*http.Response, error) {
				calls = append(calls, r.URL.String())
				switch r.URL.String() {
				case constant.GiteeLatestReleaseAPIURL:
					if tc.manifest != http.StatusOK {
						return versionHTTPResponse(t, tc.manifest, "", r.URL.String()), nil
					}
					return versionHTTPResponse(t, http.StatusOK, giteeReleaseJSON(t, "v99.0.0", manifestURL), r.URL.String()), nil
				case manifestURL:
					return versionHTTPResponse(t, tc.manifest, "", r.URL.String()), nil
				case constant.UpdateManifestURL:
					return versionHTTPResponse(t, http.StatusOK, payload, r.URL.String()), nil
				}
				t.Errorf("unexpected request %s", r.URL)
				return versionHTTPResponse(t, http.StatusNotFound, "", r.URL.String()), nil
			})
			res, err := c.CheckVersion(context.Background())
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(calls, tc.want) {
				t.Fatalf("requests = %#v, want Gitee then GitHub %#v", calls, tc.want)
			}
			githubMirror := strings.TrimSuffix(constant.UpdateManifestURL, "/update.json") + "/PushMe.exe"
			if res.Version != "v99.0.0" || res.Asset == nil || !reflect.DeepEqual(res.Asset.Mirrors, []string{githubMirror}) {
				t.Fatalf("GitHub fallback result = %#v, asset = %#v", res, res.Asset)
			}
		})
	}
}

func TestCheckVersionReportsBothManifestFailures(t *testing.T) {
	c, _ := newTestCore(t)
	defer c.Close()
	var calls []string
	c.client.Transport = roundTripFunc(func(r *http.Request) (*http.Response, error) {
		calls = append(calls, r.URL.String())
		return versionHTTPResponse(t, http.StatusServiceUnavailable, "", r.URL.String()), nil
	})
	if _, err := c.CheckVersion(context.Background()); err == nil || !strings.Contains(err.Error(), "Gitee") || !strings.Contains(err.Error(), "GitHub") || !strings.Contains(err.Error(), "503") {
		t.Fatalf("error = %v, want both sources reported", err)
	}
	if len(calls) != 2 {
		t.Fatalf("manifest requests = %#v, want both sources tried", calls)
	}
}

func TestCheckVersionIgnoresCurrentOrOlderRelease(t *testing.T) {
	c, _ := newTestCore(t)
	defer c.Close()
	for _, version := range []string{constant.AppVersion, "v1.0.0"} {
		payload, err := json.Marshal(updateManifest{Version: version, Notes: "不应提示"})
		if err != nil {
			t.Fatal(err)
		}
		manifestURL := "https://gitee.com/yafu/pushme-client/releases/download/" + version + "/update.json"
		var calls []string
		c.client.Transport = roundTripFunc(func(r *http.Request) (*http.Response, error) {
			calls = append(calls, r.URL.String())
			if r.URL.String() == constant.GiteeLatestReleaseAPIURL {
				return versionHTTPResponse(t, http.StatusOK, giteeReleaseJSON(t, version, manifestURL), r.URL.String()), nil
			}
			return versionHTTPResponse(t, http.StatusOK, string(payload), r.URL.String()), nil
		})
		res, err := c.CheckVersion(context.Background())
		if err != nil || res.Version != "" || res.Update != "" || res.Asset != nil {
			t.Fatalf("version %s: result = %#v, %v", version, res, err)
		}
		if len(calls) != 2 {
			t.Fatalf("version %s: Gitee requests = %#v, GitHub should not be needed", version, calls)
		}
	}
}

func TestCheckVersionOffersReleaseEvenWithoutNotesOrPlatformAsset(t *testing.T) {
	c, _ := newTestCore(t)
	defer c.Close()
	manifestURL := "https://gitee.com/yafu/pushme-client/releases/download/v99.0.0/update.json"
	c.client.Transport = roundTripFunc(func(r *http.Request) (*http.Response, error) {
		if r.URL.String() == constant.GiteeLatestReleaseAPIURL {
			return versionHTTPResponse(t, http.StatusOK, giteeReleaseJSON(t, "v99.0.0", manifestURL), r.URL.String()), nil
		}
		return versionHTTPResponse(t, http.StatusOK, `{"version":"v99.0.0","assets":{"plan9-mips":{"size":12,"sha256":"`+strings.Repeat("ab", 32)+`","mirrors":["https://example.invalid/plan9"]}}}`, r.URL.String()), nil
	})
	res, err := c.CheckVersion(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if res.Version != "v99.0.0" || res.Update != "" || res.Asset != nil {
		t.Fatalf("release without platform asset = %#v", res)
	}
}

func TestCheckVersionRejectsBrokenManifest(t *testing.T) {
	c, _ := newTestCore(t)
	defer c.Close()
	for _, tc := range []struct {
		status int
		body   string
	}{
		{http.StatusNotFound, ""},
		{http.StatusOK, "service unavailable"},
		{http.StatusOK, `{"version":"not-a-version"}`},
		{http.StatusOK, `{"version":""}`},
		{http.StatusOK, `{"version":"v99.0.0"` + strings.Repeat(" ", updateManifestLimit+1)},
	} {
		tc := tc
		manifestURL := "https://gitee.com/yafu/pushme-client/releases/download/v99.0.0/update.json"
		calls := 0
		c.client.Transport = roundTripFunc(func(r *http.Request) (*http.Response, error) {
			calls++
			if r.URL.String() == constant.GiteeLatestReleaseAPIURL {
				return versionHTTPResponse(t, http.StatusOK, giteeReleaseJSON(t, "v99.0.0", manifestURL), r.URL.String()), nil
			}
			return versionHTTPResponse(t, tc.status, tc.body, r.URL.String()), nil
		})
		res, err := c.CheckVersion(context.Background())
		if err == nil || res.Version != "" {
			t.Fatalf("HTTP %d, %d bytes: result = %#v, err = %v", tc.status, len(tc.body), res, err)
		}
		if calls != 3 {
			t.Fatalf("HTTP %d: %d requests, want Gitee listing, Gitee manifest, then GitHub manifest", tc.status, calls)
		}
		if !strings.Contains(err.Error(), "Gitee") || !strings.Contains(err.Error(), "GitHub") {
			t.Fatalf("both sources should be reported: %v", err)
		}
		if tc.status == http.StatusNotFound && !strings.Contains(err.Error(), "404") {
			t.Fatalf("status error = %v", err)
		}
	}
}

func TestGiteeLatestReleaseMustHaveSafeManifestURL(t *testing.T) {
	for _, tc := range []struct {
		name string
		body string
		want string
	}{
		{"invalid metadata", `{`, "格式无效"},
		{"missing manifest asset", giteeReleaseJSON(t, "v99.0.0", ""), "未附带 update.json"},
		{"HTTP manifest asset", giteeReleaseJSON(t, "v99.0.0", "http://gitee.com/yafu/pushme-client/releases/download/v99.0.0/update.json"), "地址无效"},
		{"other host", giteeReleaseJSON(t, "v99.0.0", "https://gitee.com.example/update.json"), "地址无效"},
		{"userinfo", giteeReleaseJSON(t, "v99.0.0", "https://user@gitee.com/update.json"), "地址无效"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c, _ := newTestCore(t)
			defer c.Close()
			c.client.Transport = roundTripFunc(func(r *http.Request) (*http.Response, error) {
				return versionHTTPResponse(t, http.StatusOK, tc.body, r.URL.String()), nil
			})
			if got, err := c.latestGiteeManifestURL(context.Background()); err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("manifest URL = %q, error = %v; want error containing %q", got, err, tc.want)
			}
		})
	}
}

func TestUpdateAssetValidationPreservesMirrorOrder(t *testing.T) {
	const manifestURL = "https://github.com/yafoo/pushme-client/releases/download/v5.0.0/update.json"
	digest := strings.Repeat("ab", 32)
	gitee := "https://gitee.com/yafu/pushme-client/releases/download/v5.0.0/PushMe.exe"
	github := "https://github.com/yafoo/pushme-client/releases/download/v5.0.0/PushMe.exe"
	for _, tc := range []struct {
		name  string
		entry UpdateAsset
		want  []string
	}{
		{"gitee first and github fallback", UpdateAsset{Size: 100, SHA256: digest, Mirrors: []string{gitee, github}}, []string{gitee, github}},
		{"relative mirror against manifest", UpdateAsset{Size: 100, SHA256: strings.ToUpper(digest), Mirrors: []string{"PushMe.exe"}}, []string{"https://github.com/yafoo/pushme-client/releases/download/v5.0.0/PushMe.exe"}},
		{"drop unsafe entries but keep order", UpdateAsset{Size: 100, SHA256: digest, Mirrors: []string{"", "http://example.com/PushMe.exe", github, "//evil.example/PushMe.exe", "file:///tmp/PushMe.exe", "https://[invalid", gitee}}, []string{github, gitee}},
		{"no usable mirror", UpdateAsset{Size: 100, SHA256: digest, Mirrors: []string{"", "http://example.com/PushMe.exe"}}, nil},
		{"empty digest", UpdateAsset{Size: 100, Mirrors: []string{gitee}}, nil},
		{"short digest", UpdateAsset{Size: 100, SHA256: digest[:62], Mirrors: []string{gitee}}, nil},
		{"non-hex digest", UpdateAsset{Size: 100, SHA256: strings.Repeat("zz", 32), Mirrors: []string{gitee}}, nil},
		{"zero size", UpdateAsset{Size: 0, SHA256: digest, Mirrors: []string{gitee}}, nil},
		{"too large", UpdateAsset{Size: maxUpdateBytes + 1, SHA256: digest, Mirrors: []string{gitee}}, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			assets := map[string]UpdateAsset{"windows-amd64": tc.entry}
			got := updateAsset(assets, "windows", "amd64", manifestURL)
			if tc.want == nil {
				if got != nil {
					t.Fatalf("asset = %#v, want rejected", got)
				}
				return
			}
			if got == nil || !reflect.DeepEqual(got.Mirrors, tc.want) {
				t.Fatalf("asset = %#v, want ordered mirrors %#v", got, tc.want)
			}
			if got.SHA256 != strings.ToLower(tc.entry.SHA256) || got.Size != tc.entry.Size {
				t.Fatalf("asset metadata = %#v", got)
			}
		})
	}
}

func TestCompareReleaseVersions(t *testing.T) {
	for _, tc := range []struct {
		left, right string
		want        int
		valid       bool
	}{
		{"v5.0.0", "5.0.0", 0, true},
		{"5.0.0", "4.99.99", 1, true},
		{"5.0.0", "5.0.1", -1, true},
		{"5.10.0", "5.9.99", 1, true},
		{"5.0.0-beta.1", "5.0.0", -1, true},
		{"5.0.0-beta.1", "5.0.0-alpha.9", 1, true},
		{"5.0.0-beta.2", "5.0.0-beta.10", -1, true},
		{"5.0.0+build.1", "5.0.0+build.2", 0, true},
		{"", "5.0.0", 0, false},
		{"5.0", "5.0.0", 0, false},
		{"5.0.0-", "5.0.0", 0, false},
		{"v5.0.x", "5.0.0", 0, false},
	} {
		got, valid := compareReleaseVersions(tc.left, tc.right)
		if got != tc.want || valid != tc.valid {
			t.Errorf("compare(%q, %q) = %d, %v; want %d, %v", tc.left, tc.right, got, valid, tc.want, tc.valid)
		}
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
