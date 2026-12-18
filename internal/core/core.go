package core

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"
	"sync"
	"time"

	db "PushMe/internal/models"
	dbMsg "PushMe/internal/models/msg"
	dbPlugin "PushMe/internal/models/plugin"
	"PushMe/internal/plugin"
	"PushMe/internal/setting"
)

type Notifier interface {
	Notify(msg db.Msg)
}

type Status struct {
	API           bool `json:"api"`
	HostEnabled   bool `json:"hostEnabled"`
	HostConnected bool `json:"hostConnected"`
}

type Core struct {
	settings *setting.Store
	events   *EventBus

	notifierMu sync.RWMutex
	notifier   Notifier

	ctx    context.Context
	cancel context.CancelFunc
	wg     sync.WaitGroup

	closeOnce sync.Once
	started   bool

	servicesMu sync.Mutex
	api        *httpService
	apiCfg     setting.ApiType
	hasAPI     bool
	mqtt       *mqttService
	hostCfg    setting.HostType
	hasHost    bool

	plugins *plugin.Pipeline
	client  *http.Client
}

func New(settings *setting.Store) (*Core, error) {
	c := &Core{
		settings: settings,
		events:   NewEventBus(),
		client:   &http.Client{Timeout: 10 * time.Second},
	}
	defs := enabledPlugins()
	p, err := plugin.New(defs, 100*time.Millisecond)
	if err != nil {
		return nil, err
	}
	c.plugins = p
	return c, nil
}

func enabledPlugins() []plugin.Definition {
	list := dbPlugin.ListWithState(1)
	defs := make([]plugin.Definition, 0, len(list))
	for _, p := range list {
		defs = append(defs, plugin.Definition{ID: p.ID, Title: p.Title, Content: p.Content})
	}
	return defs
}

func (c *Core) SetNotifier(n Notifier) {
	c.notifierMu.Lock()
	c.notifier = n
	c.notifierMu.Unlock()
}

func (c *Core) Subscribe(buffer int) (<-chan Event, func()) {
	return c.events.Subscribe(buffer)
}

func (c *Core) publish(ev Event) {
	c.events.Publish(ev)
}

func (c *Core) Settings() setting.SettingType {
	return c.settings.Get()
}

func (c *Core) SaveSettings(next setting.SettingType) error {
	if err := c.settings.Save(next); err != nil {
		return err
	}
	c.reconcile()
	c.publish(Event{Kind: EventSettings})
	return nil
}

func (c *Core) Status() Status {
	s := c.settings.Get()
	st := Status{API: c.apiRunning(), HostEnabled: s.Host.Enable}
	c.servicesMu.Lock()
	if c.mqtt != nil {
		st.HostConnected = c.mqtt.Connected()
	}
	c.servicesMu.Unlock()
	return st
}

func (c *Core) Start(parent context.Context) {
	c.servicesMu.Lock()
	if c.started {
		c.servicesMu.Unlock()
		return
	}
	c.ctx, c.cancel = context.WithCancel(parent)
	c.started = true
	c.servicesMu.Unlock()
	c.reconcile()
}

func (c *Core) Close() {
	c.closeOnce.Do(func() {
		if c.cancel != nil {
			c.cancel()
		}
		c.servicesMu.Lock()
		api, mqtt := c.api, c.mqtt
		c.api, c.mqtt = nil, nil
		c.hasAPI, c.hasHost = false, false
		c.servicesMu.Unlock()
		if api != nil {
			api.stop()
		}
		if mqtt != nil {
			mqtt.stop()
		}
		c.wg.Wait()
		c.plugins.Close()
	})
}

func (c *Core) reconcile() {
	s := c.settings.Get()
	c.servicesMu.Lock()
	defer c.servicesMu.Unlock()
	if c.ctx == nil {
		return
	}

	apiChanged := !c.hasAPI || c.apiCfg != s.Api
	if apiChanged {
		if c.api != nil {
			old := c.api
			c.api = nil
			c.servicesMu.Unlock()
			old.stop()
			c.servicesMu.Lock()
		}
		c.apiCfg = s.Api
		c.hasAPI = true
		if s.Api.Enable {
			svc, err := newHTTPService(c, s.Api)
			if err != nil {
				log.Printf("启动 HTTP 接口失败: %v", err)
				c.publish(Event{Kind: EventToast, Text: "HTTP 接口启动失败: " + err.Error()})
			} else {
				c.api = svc
			}
		}
		c.publish(Event{Kind: EventStatus})
	}

	hostChanged := !c.hasHost || c.hostCfg != s.Host
	if hostChanged {
		if c.mqtt != nil {
			old := c.mqtt
			c.mqtt = nil
			c.servicesMu.Unlock()
			old.stop()
			c.servicesMu.Lock()
		}
		c.hostCfg = s.Host
		c.hasHost = true
		if s.Host.Enable {
			svc, err := newMQTTService(c, s.Host)
			if err != nil {
				log.Printf("启动 MQTT 客户端失败: %v", err)
				c.publish(Event{Kind: EventToast, Text: "自建服务启动失败: " + err.Error()})
			} else {
				c.mqtt = svc
				svc.start()
			}
		}
		c.publish(Event{Kind: EventStatus})
	}
}

func (c *Core) apiRunning() bool {
	c.servicesMu.Lock()
	defer c.servicesMu.Unlock()
	return c.api != nil
}

func (c *Core) GetMessage(id uint) db.Msg {
	return dbMsg.Get(int(id))
}

func (c *Core) MessagesGrouped(page, size int) []db.Msg {
	if page < 1 {
		page = 1
	}
	if size < 1 || size > 100 {
		size = 20
	}
	return dbMsg.MsgListGrouped(page, size)
}

func (c *Core) CountGrouped() int {
	return dbMsg.CountGrouped()
}

// CountText and ClearText operate only on notification messages. Data
// messages, charts and notes share the table and must remain untouched.
func (c *Core) CountText() int {
	return dbMsg.CountText()
}

func (c *Core) ClearText() bool {
	if !dbMsg.ClearText() {
		return false
	}
	c.publish(Event{Kind: EventMessage})
	return true
}

func (c *Core) MessagesByUser(user string, page, size int) []db.Msg {
	return dbMsg.MsgListByUser(user, page, size)
}

func (c *Core) DataList() []db.Msg {
	return dbMsg.DataList()
}

func (c *Core) CountByUser(user string) int {
	return dbMsg.CountByUser(user)
}

func (c *Core) Users() []map[string]interface{} {
	return dbMsg.UserList()
}

func (c *Core) DeleteMessage(id uint) bool {
	msg := dbMsg.Get(int(id))
	ok := dbMsg.Del(int(id))
	if ok {
		c.publish(Event{Kind: EventMessage, Message: msg})
	}
	return ok
}

func (c *Core) DeleteByUser(user string) bool {
	ok := dbMsg.DelByUser(user)
	if ok {
		c.publish(Event{Kind: EventMessage})
	}
	return ok
}

func (c *Core) UpdateMessage(msg db.Msg) error {
	if err := db.Db.Save(&msg).Error; err != nil {
		return err
	}
	c.publish(Event{Kind: EventMessage, Message: msg})
	c.repostAsync(msg)
	return nil
}

// AddNote is the direct local-note path. Unlike Process (used by HTTP and
// MQTT), it does not run user plugins or raise a notification; the original
// note editor called dbMsg.Add directly. Reposting is retained.
func (c *Core) AddNote(title, content, date string) (db.Msg, error) {
	msg := db.Msg{Title: title, Content: content, Date: date, Type: "note"}
	res, err := dbMsg.AddChecked(&msg)
	if err != nil {
		return db.Msg{}, err
	}
	c.publish(Event{Kind: EventMessage, Message: res})
	c.repostAsync(res)
	return res, nil
}

func (c *Core) ReloadPlugins() error {
	if err := c.plugins.Reload(enabledPlugins()); err != nil {
		return err
	}
	c.publish(Event{Kind: EventPlugins})
	return nil
}

func (c *Core) Plugins() []db.Plugin {
	return dbPlugin.List()
}

func (c *Core) GetPlugin(id int) db.Plugin {
	return dbPlugin.Get(id)
}

func (c *Core) SavePlugin(p db.Plugin) (int, error) {
	id := dbPlugin.Add(&p)
	if id == 0 {
		return 0, errors.New("保存插件失败")
	}
	if err := c.ReloadPlugins(); err != nil {
		return id, fmt.Errorf("插件已保存，但未启用: %w", err)
	}
	return id, nil
}

func (c *Core) DeletePlugin(id int) error {
	if !dbPlugin.Del(id) {
		return errors.New("删除插件失败")
	}
	return c.ReloadPlugins()
}

func (c *Core) SwapPlugins(first, second db.Plugin) error {
	if !dbPlugin.SwapSort(&first, &second) {
		return fmt.Errorf("调整插件顺序失败")
	}
	return c.ReloadPlugins()
}

func (c *Core) notifyAsync(msg db.Msg) {
	if !msg.IsTextMsg() {
		return
	}
	notice := c.settings.Get().Notice
	if !notice.Enable && notice.Speak == "" {
		return
	}
	c.notifierMu.RLock()
	n := c.notifier
	c.notifierMu.RUnlock()
	if n == nil {
		return
	}
	go n.Notify(msg)
}

func (c *Core) repostAsync(msg db.Msg) {
	s := c.settings.Get()
	if !s.Repost.Enable || s.Repost.Url == "" {
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		if err := c.repost(ctx, s.Repost, s.Host, msg); err != nil {
			log.Printf("消息转发失败: %v", err)
		}
	}()
}
