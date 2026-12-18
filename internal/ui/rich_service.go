package ui

import (
	"errors"
	"log"

	"PushMe/internal/core"

	"github.com/egoist/mygo"
)

type RichPayload struct {
	ID uint `json:"id"`
}

var richUpdated = mygo.NewEvent[RichPayload]("rich:updated")

func isRichType(t string) bool {
	return t == "echarts" || t == "svg" || t == "html"
}

type RichContent struct {
	ID      uint   `json:"id"`
	Type    string `json:"type"`
	Content string `json:"content"`
	AllowJS bool   `json:"allowJS"`
}

// RichService is the only Go API visible to the local renderer page. HTML
// runs in a sandboxed iframe; SVG reaches this renderer only when the native
// SVG renderer cannot draw the document in full.
type RichService struct {
	core *core.Core
}

func NewRichService(c *core.Core) *RichService {
	return &RichService{core: c}
}

func (r *RichService) GetContent(id uint) (RichContent, error) {
	if id == 0 {
		return RichContent{}, errors.New("消息 ID 不能为空")
	}
	msg := r.core.GetMessage(id)
	if msg.ID == 0 {
		return RichContent{}, errors.New("消息不存在")
	}
	switch msg.Type {
	case "echarts", "svg", "html":
	default:
		return RichContent{}, errors.New("此消息不需要网页渲染")
	}
	log.Printf("网页渲染器读取消息 #%d (%s)", msg.ID, msg.Type)
	return RichContent{
		ID:      msg.ID,
		Type:    msg.Type,
		Content: msg.Content,
		AllowJS: msg.Type == "html" && r.core.Settings().Other.HtmlJs,
	}, nil
}
