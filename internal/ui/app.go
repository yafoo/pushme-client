package ui

import (
	"context"
	"log"
	"regexp"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"PushMe/constant"
	"PushMe/internal/core"
	db "PushMe/internal/models"
	"PushMe/internal/platform"
	"PushMe/internal/selfupdate"
	"PushMe/internal/setting"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

const pageSize = 10

type childPage interface {
	pageKey() string
	pageWindow() *mygo.Window
	onEvent(core.Event)
	cleanup()
}

type App struct {
	core  *core.Core
	store *setting.Store

	home   *homeWindow
	tray   *mygo.Tray
	status *ui.Signal[core.Status]
	// themeMode is the persisted appearance preference. Window frames watch it
	// so a change repaints every open page, including detail windows.
	themeMode stringSignal

	notifications chan db.Msg
	speech        chan string
	quitting      atomic.Bool
	windows       map[string]childPage
	detailStates  *detailStateStore

	updateDialog               boolSignal
	updateTitle, updateMessage stringSignal
	updateHost                 stringSignal
	updateOffer                boolSignal
	updateAsset                *core.UpdateAsset
	updateVersion              string

	updateActive          bool
	updateCancel          context.CancelFunc
	updateRun             uint64
	updateInstalling      bool
	updateProgress        boolSignal
	updateProgressMessage stringSignal
	updateReadyDialog     boolSignal
	updateReadyMessage    stringSignal
	updateReadyFile       *selfupdate.Downloaded
	updateResultDialog    boolSignal
	updateResultTitle     stringSignal
	updateResultMessage   stringSignal
}

func New(c *core.Core, store *setting.Store) *App {
	theme := setting.ThemeSystem
	if store != nil {
		theme = setting.NormalizeTheme(store.Get().System.Theme)
	}
	a := &App{
		core:                  c,
		store:                 store,
		status:                ui.NewSignal(core.Status{}),
		themeMode:             ui.NewSignal(theme),
		notifications:         make(chan db.Msg, 64),
		speech:                make(chan string, 1),
		windows:               make(map[string]childPage),
		updateDialog:          ui.NewSignal(false),
		updateTitle:           ui.NewSignal("发现新版本"),
		updateMessage:         ui.NewSignal(""),
		updateHost:            ui.NewSignal("home"),
		updateOffer:           ui.NewSignal(false),
		updateProgress:        ui.NewSignal(false),
		updateProgressMessage: ui.NewSignal(""),
		updateReadyDialog:     ui.NewSignal(false),
		updateReadyMessage:    ui.NewSignal(""),
		updateResultDialog:    ui.NewSignal(false),
		updateResultTitle:     ui.NewSignal(""),
		updateResultMessage:   ui.NewSignal(""),
	}
	if store != nil {
		a.detailStates = newDetailStateStore(detailStatePath(store.Path()))
	}
	mygo.SetFrontend(rendererFS())
	mygo.BindAs("Rich", NewRichService(c))
	// Keep the core's HTTP/MQTT notification path wired to the native UI.
	// This has to happen before c.Start: messages can arrive immediately.
	c.SetNotifier(a)
	return a
}

func (a *App) Install() {
	mygo.App.SetName("PushMe")
	if err := migrateLegacyWindowStates(); err != nil {
		log.Printf("迁移窗口位置状态失败: %v", err)
	}
	// Native UI has no menu by default on Windows; clear it explicitly so no
	// platform adds a traditional menu bar above the card UI.
	mygo.App.SetMenu(nil)
	mygo.App.OnNotificationClick(a.onNotificationClick)
	mygo.App.OnSecondInstance(func([]string, string) {
		mygo.RunOnMain(func() {
			a.showMain()
			if a.home != nil {
				a.home.loadList(true)
			}
		})
	})
	mygo.App.OnWindowAllClosed(func() {})
	mygo.App.WhenReady(a.ready)
	mygo.App.OnBeforeQuit(func(*mygo.QuitEvent) {
		a.quitting.Store(true)
		a.cancelUpdateDownload()
		if a.updateReadyFile != nil && !a.updateInstalling {
			_ = selfupdate.Discard(a.updateReadyFile)
			a.updateReadyFile = nil
		}
		a.persistDetailStates()
		a.cleanupPages()
		a.core.Close()
	})
	mygo.App.OnQuitCanceled(func() {
		a.quitting.Store(false)
		if a.updateInstalling {
			a.updateInstalling = false
			if a.updateReadyFile != nil {
				a.updateReadyDialog.Set(true)
			}
		}
	})
	mygo.App.OnWillQuit(func(*mygo.QuitEvent) {
		if a.tray != nil {
			a.tray.Destroy()
		}
	})
}

func (a *App) ready() {
	a.status.Set(a.core.Status())
	a.syncThemeFromStore()
	// Remove the old Wails Run value and Startup/*.lnk entries. MyGo owns the
	// current per-user registration, so synchronize it with the saved setting
	// in both directions: repair a missing entry and remove a stale one.
	if err := platform.RemoveLegacyAutostart(); err != nil {
		log.Printf("移除旧版开机启动项失败: %v", err)
	}
	if err := mygo.App.SetOpenAtLogin(a.store.Get().System.Enable); err != nil {
		log.Printf("同步开机启动设置失败: %v", err)
	}
	a.home = newHomeWindow(a)
	a.initTray()
	a.startLoops()
	a.restoreDetailWindows()
	a.checkUpdatesAutomatically()
}

// checkUpdatesAutomatically is silent when the version is current or the
// network is unavailable. A newer stable release shows its notes and download.
func (a *App) checkUpdatesAutomatically() {
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
		defer cancel()
		res, err := a.core.CheckVersion(ctx)
		if err != nil || res.Version == "" {
			return
		}
		mygo.RunOnMain(func() {
			a.showUpdateAvailable(res, "home")
		})
	}()
}

// updateDialogContent keeps the startup and manual checks consistent. A
// missing platform asset is normal (for example on an unsupported system):
// the button then opens the release page instead of guessing a download.
func updateDialogContent(res core.VersionResult) (title, message string) {
	title = "发现新版本"
	if version := strings.TrimSpace(res.Version); version != "" {
		if !strings.HasPrefix(version, "v") {
			version = "v" + version
		}
		title += " " + version
	}
	action := "点击「立即更新」下载当前系统的版本。下载完成后会校验文件，再由你确认重启安装。"
	if res.Asset == nil {
		action = "当前平台暂无直接下载，点击「前往下载」在发布页选择适合的版本。"
	}
	if notes := strings.TrimSpace(res.Update); notes != "" {
		message = notes + "\n\n" + action
	} else {
		message = action
	}
	return title, message
}

func (a *App) openUpdateDownload(target string) {
	if target == "" {
		target = constant.UpdateReleaseURL
	}
	if err := mygo.Shell.OpenExternal(target); err != nil {
		log.Printf("打开版本下载链接失败: %v", err)
	}
}

func (a *App) initTray() {
	tray, err := mygo.NewTray(mygo.TrayOptions{Icon: logoPNG, ToolTip: "PushMe"})
	if err != nil {
		log.Printf("创建托盘失败: %v", err)
		return
	}
	a.tray = tray
	menu := mygo.NewMenu([]*mygo.MenuItem{
		{Label: "打开 PushMe", Click: func(*mygo.MenuItem, *mygo.Window) { a.showMain() }},
		mygo.Separator(),
		{Label: "退出", Click: func(*mygo.MenuItem, *mygo.Window) { mygo.App.Quit() }},
	})
	if runtime.GOOS == "linux" {
		tray.SetMenu(menu)
		tray.OnClick(a.toggleMain)
		return
	}
	tray.OnClick(a.toggleMain)
	tray.OnRightClick(func() {
		tray.SetMenu(menu)
		defer tray.SetMenu(nil)
		tray.PopUpMenu()
	})
}

func (a *App) startLoops() {
	events, _ := a.core.Subscribe(128)
	go func() {
		for ev := range events {
			ev := ev
			mygo.RunOnMain(func() { a.handleEvent(ev) })
		}
	}()
	go func() {
		for msg := range a.notifications {
			a.deliverNotification(msg)
		}
	}()
	go a.speakLoop()
}

func (a *App) handleEvent(ev core.Event) {
	if ev.Kind == core.EventSettings {
		a.syncThemeFromStore()
	}
	switch ev.Kind {
	case core.EventMessage, core.EventPlugins:
		if a.home != nil {
			a.home.refreshCurrent()
		}
	}
	pages := make([]childPage, 0, len(a.windows))
	for _, p := range a.windows {
		pages = append(pages, p)
	}
	for _, p := range pages {
		p.onEvent(ev)
	}
	switch ev.Kind {
	case core.EventSettings, core.EventStatus:
		a.status.Set(a.core.Status())
	case core.EventToast:
		if a.home != nil && a.home.ctx != nil {
			a.home.ctx.Toast(ev.Text)
		}
	}
}

// themePreference is nil-safe for lightweight page tests that construct an
// App without New. Such pages use the system appearance, like a fresh install.
func (a *App) themePreference() string {
	if a == nil || a.themeMode == nil {
		return setting.ThemeSystem
	}
	return setting.NormalizeTheme(a.themeMode.Peek())
}

func (a *App) setThemeMode(mode string) {
	if a == nil || a.themeMode == nil {
		return
	}
	normalized := setting.NormalizeTheme(mode)
	a.themeMode.Set(normalized)
	a.updateOpenRendererThemes(normalized)
}

// syncThemeFromStore picks up settings saved by this UI as well as changes
// published by other core paths. A nil store is valid in unit tests.
func (a *App) syncThemeFromStore() {
	if a == nil || a.store == nil {
		return
	}
	a.setThemeMode(a.store.Get().System.Theme)
}

func (a *App) showMain() {
	if a.home == nil {
		return
	}
	a.home.win.Show()
	a.home.win.Focus()
}

func (a *App) toggleMain() {
	if a.home == nil {
		return
	}
	if a.home.win.IsVisible() {
		a.home.win.Hide()
		return
	}
	a.showMain()
}

func (a *App) existingPage(key string) childPage {
	if p, ok := a.windows[key]; ok {
		w := p.pageWindow()
		w.Show()
		w.Focus()
		return p
	}
	return nil
}

func (a *App) attachPage(p childPage) {
	key := p.pageKey()
	a.windows[key] = p
	p.pageWindow().OnClose(func(*mygo.CloseEvent) {
		a.handlePageClosed(key, p)
	})
}

func (a *App) handlePageClosed(key string, p childPage) {
	if current, ok := a.windows[key]; !ok || current != p {
		return
	}
	if detail, ok := p.(*messagePage); ok {
		detail.onClosed()
	}
	delete(a.windows, key)
	p.cleanup()
	if key == "settings" {
		a.moveUpdateDialogsToHome()
	}
}

func (a *App) cleanupPages() {
	if a.home != nil {
		a.home.cleanup()
	}
	for _, p := range a.windows {
		p.cleanup()
	}
}

// persistDetailStates snapshots every open data detail while its native
// window still exists. MyGo writes the matching geometry separately using
// the StateKey assigned when the window was created.
func (a *App) persistDetailStates() {
	if a.detailStates == nil {
		return
	}
	for _, p := range a.windows {
		if detail, ok := p.(*messagePage); ok {
			detail.saveDetailState(true, false)
		}
	}
	if err := a.detailStates.flush(); err != nil {
		log.Printf("保存数据详情状态失败: %v", err)
	}
}

// restoreDetailWindows reopens only data details that were open when the
// app last exited. A record whose message is gone, or is no longer a data
// message, is stale and is removed from the state file.
func (a *App) restoreDetailWindows() {
	if a.detailStates == nil {
		return
	}
	for _, id := range a.detailStates.openIDs() {
		m := a.core.GetMessage(id)
		if m.ID == 0 || !isDataMessageType(m.Type) {
			a.detailStates.remove(id, true)
			continue
		}
		key := "message:" + strconv.FormatUint(uint64(id), 10)
		if _, ok := a.windows[key]; ok {
			continue
		}
		a.attachPage(newMessagePage(a, id))
	}
}

const (
	defaultWindowWidth        = 300
	defaultWindowHeight       = 600
	defaultWindowCornerRadius = 8
)

// windowDefaults is the single chrome configuration for every PushMe window.
// Sizes describe the visible page. The Windows frame hook removes MyGo's
// transparent resize padding, so the requested outer size is also the page
// size; asking MyGo to add content padding here would enlarge the window.
//
// Rounded corners come from our own client-region outline, not MyGo's
// CornerRadius option: on Windows that option asks DWM to round the window,
// which also brings back a system border and shadow. DWM's shadow is disabled
// for the same reason; the visual radius is still defaultWindowCornerRadius.
func windowDefaults(title string) mygo.WindowOptions {
	return mygo.WindowOptions{
		Title:           title,
		Width:           defaultWindowWidth,
		Height:          defaultWindowHeight,
		UseContentSize:  false,
		Frameless:       true,
		DisableShadow:   true,
		MinWidth:        280,
		MinHeight:       320,
		AutoHideMenuBar: true,
		BackgroundColor: "light-dark(#f5f5f5, #17191d)",
	}
}

func (a *App) openMessage(id uint) {
	m := a.core.GetMessage(id)
	if m.ID == 0 {
		return
	}
	if m.Type == "url" {
		if err := mygo.Shell.OpenExternal(m.Content); err != nil {
			log.Printf("打开链接失败: %v", err)
		}
		return
	}
	key := "message:" + strconv.FormatUint(uint64(id), 10)
	if a.existingPage(key) != nil {
		return
	}
	a.attachPage(newMessagePage(a, id))
}

func (a *App) openUser(user, face string) {
	key := "user:" + user
	if a.existingPage(key) != nil {
		return
	}
	a.attachPage(newUserPage(a, user, face))
}

func (a *App) openSettings() {
	if a.existingPage("settings") != nil {
		return
	}
	a.attachPage(newSettingsPage(a))
}

func (a *App) openPlugins() {
	if a.existingPage("plugins") != nil {
		return
	}
	a.attachPage(newPluginsPage(a))
}

func (a *App) openPluginEditor(id int) {
	key := "plugin-edit:" + strconv.Itoa(id)
	if a.existingPage(key) != nil {
		return
	}
	a.attachPage(newPluginEditorPage(a, id))
}

func (a *App) openDashboard() {
	if a.existingPage("dashboard") != nil {
		return
	}
	a.attachPage(newDashboardPage(a))
}

func (a *App) openNoteEditor(id uint) {
	key := "note:" + strconv.FormatUint(uint64(id), 10)
	if a.existingPage(key) != nil {
		return
	}
	if id != 0 {
		m := a.core.GetMessage(id)
		if m.ID == 0 {
			return
		}
	}
	a.attachPage(newNoteEditorPage(a, id))
}

func (a *App) Notify(msg db.Msg) {
	select {
	case a.notifications <- msg:
	default:
		log.Printf("通知队列已满，跳过消息 %d", msg.ID)
	}
}

var (
	scriptStyle   = regexp.MustCompile(`(?is)<(style|script)[^>]*>.*?</(style|script)>`)
	htmlTags      = regexp.MustCompile(`(?s)<[^>]+>`)
	htmlEntities  = regexp.MustCompile(`&[^;<\s]+;`)
	markdownBold  = regexp.MustCompile(`\*\*([^*\n]+)\*\*`)
	markdownMarks = regexp.MustCompile(`[#*]+\s`)
	spaces        = regexp.MustCompile(`\s+`)
)

func notificationBody(content, typ string) string {
	if typ == "html" {
		content = scriptStyle.ReplaceAllString(content, "")
	}
	content = spaces.ReplaceAllString(content, " ")
	content = markdownBold.ReplaceAllString(content, "$1")
	content = markdownMarks.ReplaceAllString(content, "")
	content = htmlTags.ReplaceAllString(content, "")
	content = htmlEntities.ReplaceAllString(content, "")
	return strings.TrimSpace(spaces.ReplaceAllString(content, " "))
}

func themeIcon(theme string) string {
	switch theme {
	case "i":
		return "⬜️"
	case "s":
		return "✅"
	case "f":
		return "❌"
	case "w":
		return "⚠️"
	default:
		return ""
	}
}

func (a *App) showNotification(msg db.Msg) {
	title := themeIcon(msg.Theme)
	if msg.User != "" {
		title += "[" + msg.User + "]"
	}
	title += msg.Title
	n := mygo.NewNotification(mygo.NotificationOptions{
		ID:    "msg:" + strconv.FormatUint(uint64(msg.ID), 10),
		Title: title,
		Body:  notificationBody(msg.Content, msg.Type),
	})
	if err := n.Show(); err != nil {
		log.Printf("发送系统通知失败: %v", err)
	} else {
		log.Printf("系统通知已提交: id=%s title=%q", n.ID(), title)
	}
}

func (a *App) deliverNotification(msg db.Msg) {
	notice := a.store.Get().Notice
	if notice.Enable {
		a.showNotification(msg)
	}
	if notice.Speak != "" {
		if text := speechText(msg, notice.Speak); text != "" {
			select {
			case a.speech <- text:
			default:
				select {
				case <-a.speech:
				default:
				}
				select {
				case a.speech <- text:
				default:
				}
			}
		}
	}
}

func (a *App) speakLoop() {
	for text := range a.speech {
		for {
			select {
			case newer := <-a.speech:
				text = newer
				continue
			default:
			}
			break
		}
		if err := platform.Speak(context.Background(), text); err != nil {
			log.Printf("语音播报失败: %v", err)
		}
	}
}

func speechText(msg db.Msg, mode string) string {
	var parts []string
	if strings.Contains(mode, "title") {
		title := msg.Title
		if msg.User != "" {
			title = "[" + msg.User + "] " + title
		}
		parts = append(parts, title)
	}
	if strings.Contains(mode, "content") {
		parts = append(parts, notificationBody(msg.Content, msg.Type))
	}
	text := strings.TrimSpace(strings.Join(parts, "，"))
	return text
}

func (a *App) onNotificationClick(id string) {
	if !strings.HasPrefix(id, "msg:") {
		return
	}
	n, err := strconv.ParseUint(strings.TrimPrefix(id, "msg:"), 10, 64)
	if err != nil {
		return
	}
	mygo.RunOnMain(func() {
		a.showMain()
		a.openMessage(uint(n))
	})
}

func sortedMessages(messages []db.Msg) []db.Msg {
	out := slices.Clone(messages)
	slices.SortFunc(out, func(a, b db.Msg) int {
		if a.ID > b.ID {
			return -1
		}
		if a.ID < b.ID {
			return 1
		}
		return 0
	})
	return out
}
