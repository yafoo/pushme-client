package core

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"log"
	"net"
	"net/http"
	"strings"
	"time"

	db "PushMe/internal/models"
	"PushMe/internal/setting"
)

var apiStatus = map[string]string{
	"empty":   "title和content不能同时为空",
	"disable": "接口服务已关闭",
	"pushkey": "push_key 错误",
	"success": "success",
	"error":   "消息处理失败",
}

type httpService struct {
	core   *Core
	server *http.Server
	ln     net.Listener
}

func newHTTPService(core *Core, cfg setting.ApiType) (*httpService, error) {
	addr := setting.FormatIP(cfg.Ip) + ":" + cfg.Port
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return nil, err
	}
	svc := &httpService{core: core, ln: ln}
	svc.server = &http.Server{
		Handler:           http.HandlerFunc(svc.handle),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       35 * time.Second,
		WriteTimeout:      35 * time.Second,
		IdleTimeout:       60 * time.Second,
		MaxHeaderBytes:    1 << 20,
	}
	core.wg.Add(1)
	go func() {
		defer core.wg.Done()
		log.Printf("HTTP 接口监听 %s", ln.Addr())
		if err := svc.server.Serve(ln); err != nil && err != http.ErrServerClosed {
			log.Printf("HTTP 接口异常退出: %v", err)
		}
	}()
	return svc, nil
}

func (s *httpService) stop() {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := s.server.Shutdown(ctx); err != nil {
		_ = s.server.Close()
	}
}

func (s *httpService) handle(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 32<<20)
	defer r.Body.Close()
	cfg := s.core.Settings()
	if !cfg.Api.Enable {
		_, _ = w.Write([]byte(apiStatus["disable"]))
		return
	}

	var msg db.Msg
	var pushKey string
	contentType := r.Header.Get("Content-Type")
	isJSON := r.Method == http.MethodPost && strings.Contains(contentType, "application/json")

	switch {
	case isJSON:
		// Accept only the documented message fields. Decoding straight into
		// db.Msg would let a caller supply an existing primary key and make
		// GORM overwrite that row; it would also allow injecting fields that
		// the HTTP API never accepted (user/face/theme/state and so on).
		var params struct {
			Title   string `json:"title"`
			Content string `json:"content"`
			Date    string `json:"date"`
			Type    string `json:"type"`
			PushKey string `json:"push_key"`
		}
		if err := json.NewDecoder(r.Body).Decode(&params); err != nil {
			log.Printf("JSON decode error: %v", err)
		}
		msg.Title, msg.Content, msg.Date, msg.Type = params.Title, params.Content, params.Date, params.Type
		pushKey = params.PushKey
	case r.Method == http.MethodPost && strings.Contains(contentType, "multipart/form-data"):
		if err := r.ParseMultipartForm(32 << 20); err != nil {
			log.Printf("parse multipart form error: %v", err)
		}
		if r.MultipartForm != nil {
			defer r.MultipartForm.RemoveAll()
		}
		msg.Title, msg.Content, msg.Date, msg.Type = r.PostForm.Get("title"), r.PostForm.Get("content"), r.PostForm.Get("date"), r.PostForm.Get("type")
		pushKey = r.PostForm.Get("push_key")
	case r.Method == http.MethodPost:
		if err := r.ParseForm(); err != nil {
			log.Printf("parse form error: %v", err)
		}
		msg.Title, msg.Content, msg.Date, msg.Type = r.PostForm.Get("title"), r.PostForm.Get("content"), r.PostForm.Get("date"), r.PostForm.Get("type")
		pushKey = r.PostForm.Get("push_key")
	}

	q := r.URL.Query()
	if msg.Title == "" {
		msg.Title = q.Get("title")
	}
	if msg.Content == "" {
		msg.Content = q.Get("content")
	}
	if msg.Date == "" {
		msg.Date = q.Get("date")
	}
	if msg.Type == "" {
		msg.Type = q.Get("type")
	}
	if pushKey == "" {
		pushKey = q.Get("push_key")
	}

	switch {
	case cfg.Api.VerifyKey && (pushKey == "" || subtle.ConstantTimeCompare([]byte(pushKey), []byte(cfg.Host.PushKey)) != 1):
		_, _ = w.Write([]byte(apiStatus["pushkey"]))
		return
	case msg.Title == "" && msg.Content == "":
		_, _ = w.Write([]byte(apiStatus["empty"]))
		return
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if _, err := s.core.Process(ctx, msg); err != nil {
		log.Printf("处理 HTTP 消息失败: %v", err)
		_, _ = w.Write([]byte(apiStatus["error"]))
		return
	}
	_, _ = w.Write([]byte(apiStatus["success"]))
}
