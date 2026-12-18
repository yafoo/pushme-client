package core

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"strings"

	db "PushMe/internal/models"
	dbMsg "PushMe/internal/models/msg"
	"PushMe/internal/setting"
)

// Process is the single ingestion path for HTTP, MQTT and messages created in
// the UI. It runs plugins, commits to SQLite, then publishes the committed
// message and triggers notifications/reposts.
func (c *Core) Process(ctx context.Context, incoming db.Msg) (db.Msg, error) {
	original := incoming
	if err := c.plugins.Process(ctx, &incoming); err != nil {
		log.Printf("插件处理失败，使用原始消息继续: %v", err)
		incoming = original
		c.publish(Event{Kind: EventToast, Text: "插件处理失败: " + err.Error()})
	}
	if strings.TrimSpace(incoming.Title) == "" && strings.TrimSpace(incoming.Content) == "" {
		return db.Msg{}, fmt.Errorf("标题和内容不能同时为空")
	}

	res, err := dbMsg.AddChecked(&incoming)
	if err != nil {
		return db.Msg{}, err
	}
	if res.ID == 0 {
		return db.Msg{}, fmt.Errorf("消息保存失败")
	}
	c.publish(Event{Kind: EventMessage, Message: res})
	c.notifyAsync(res)
	c.repostAsync(res)
	return res, nil
}

func (c *Core) repost(ctx context.Context, cfg setting.RepostType, host setting.HostType, msg db.Msg) error {
	if cfg.Url == "" {
		return fmt.Errorf("转发地址为空")
	}
	if cfg.Limit != "" {
		if keywords := splitFilter(cfg.Limit); len(keywords) > 0 && !containsAny(msg.Title, keywords) {
			return nil
		}
	}
	if cfg.Omit != "" {
		if keywords := splitFilter(cfg.Omit); len(keywords) > 0 && containsAny(msg.Title, keywords) {
			return nil
		}
	}
	data := map[string]string{
		"title":   msg.Title,
		"content": msg.Content,
		"date":    msg.Date,
		"type":    msg.Type,
	}
	if cfg.PushKey {
		data["push_key"] = host.PushKey
	}

	var req *http.Request
	var err error
	switch cfg.Method {
	case "GET":
		u, parseErr := url.Parse(cfg.Url)
		if parseErr != nil {
			return parseErr
		}
		q := u.Query()
		for k, v := range data {
			q.Set(k, v)
		}
		u.RawQuery = q.Encode()
		req, err = http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	case "POST/FORM":
		form := url.Values{}
		for k, v := range data {
			form.Set(k, v)
		}
		req, err = http.NewRequestWithContext(ctx, http.MethodPost, cfg.Url, strings.NewReader(form.Encode()))
		if req != nil {
			req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		}
	default:
		var body []byte
		body, err = json.Marshal(data)
		if err == nil {
			req, err = http.NewRequestWithContext(ctx, http.MethodPost, cfg.Url, bytes.NewReader(body))
			if req != nil {
				req.Header.Set("Content-Type", "application/json")
			}
		}
	}
	if err != nil {
		return err
	}
	resp, err := c.client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 64<<10))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	return nil
}

func splitFilter(s string) []string {
	parts := strings.Split(s, "|")
	out := parts[:0]
	for _, p := range parts {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

func containsAny(title string, keywords []string) bool {
	if len(keywords) == 0 {
		return false
	}
	lower := strings.ToLower(title)
	for _, k := range keywords {
		if strings.Contains(lower, strings.ToLower(k)) {
			return true
		}
	}
	return false
}
