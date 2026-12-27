package ui

import (
	"context"
	"log"
	"os"
	"strconv"
	"strings"
	"time"

	"PushMe/constant"
	"PushMe/internal/core"
	"PushMe/internal/platform"
	"PushMe/internal/setting"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

type boolSignal = *ui.Signal[bool]
type stringSignal = *ui.Signal[string]

type settingsPage struct {
	app     *App
	win     *mygo.Window
	frame   *windowFrame
	notice  *ui.Signal[string]
	current *ui.Signal[string]

	sApiEnable, sApiVerify, sHostEnable, sHostOffline boolSignal
	sNoticeEnable, sRepostEnable, sRepostPushKey      boolSignal
	sSystemEnable, sHtmlJS                            boolSignal

	sApiIP, sApiPort, sHostIP, sHostPort, sHostKey stringSignal
	sHostProtocol, sHostCert, sHostTLS             stringSignal
	sRepostMethod, sSpeak, sAudio                  stringSignal
	sRepostURL, sRepostLimit, sRepostOmit          stringSignal
	sTheme                                         stringSignal
	certInfo                                       stringSignal
	updateDialog                                   boolSignal
	updateTitle, updateMessage                     stringSignal
	messageCount                                   *ui.Signal[int]
	clearDialog, uninstallDialog                   boolSignal
}

var settingsCategories = []struct {
	Key, Title string
}{
	{"api", "接口服务"},
	{"host", "自建服务"},
	{"plugin", "消息插件"},
	{"repost", "消息转发"},
	{"notice", "桌面通知"},
	{"other", "其他设置"},
	{"system", "系统设置"},
	{"about", "关于我们"},
}

func newSettingsPage(app *App) *settingsPage {
	p := newSettingsState(app)
	p.frame = newWindowFrame("系统设置", p.app)
	opts := windowDefaults("系统设置")
	opts.Content = ui.View(p.frame.wrap(p.view))
	p.win = newRoundedWindow(opts)
	p.frame.attach(p.win)
	p.load()
	p.checkUpdates(true)
	return p
}

func newSettingsState(app *App) *settingsPage {
	return &settingsPage{
		app:        app,
		notice:     ui.NewSignal(""),
		current:    ui.NewSignal("api"),
		sApiEnable: ui.NewSignal(false), sApiVerify: ui.NewSignal(false),
		sHostEnable: ui.NewSignal(false), sHostOffline: ui.NewSignal(false),
		sNoticeEnable: ui.NewSignal(true), sRepostEnable: ui.NewSignal(false), sRepostPushKey: ui.NewSignal(false),
		sSystemEnable: ui.NewSignal(false), sHtmlJS: ui.NewSignal(false),
		sApiIP: ui.NewSignal(""), sApiPort: ui.NewSignal("3010"),
		sHostIP: ui.NewSignal(""), sHostPort: ui.NewSignal("3100"), sHostKey: ui.NewSignal(""),
		sHostProtocol: ui.NewSignal("WebSocket"), sHostCert: ui.NewSignal(""), sHostTLS: ui.NewSignal("无证书"),
		sRepostMethod: ui.NewSignal("POST/JSON"), sSpeak: ui.NewSignal(""), sAudio: ui.NewSignal("default"),
		sRepostURL: ui.NewSignal(""), sRepostLimit: ui.NewSignal(""), sRepostOmit: ui.NewSignal(""),
		sTheme:       ui.NewSignal(setting.ThemeSystem),
		certInfo:     ui.NewSignal(""),
		updateDialog: ui.NewSignal(false), updateTitle: ui.NewSignal("发现新版本"), updateMessage: ui.NewSignal(""),
		messageCount: ui.NewSignal(0), clearDialog: ui.NewSignal(false), uninstallDialog: ui.NewSignal(false),
	}
}

func (p *settingsPage) pageKey() string          { return "settings" }
func (p *settingsPage) pageWindow() *mygo.Window { return p.win }
func (p *settingsPage) cleanup()                 {}
func (p *settingsPage) onEvent(core.Event)       {}

func (p *settingsPage) load() {
	p.fillForm(p.app.store.Get())
	p.refreshMessageCount()
}

func (p *settingsPage) refreshMessageCount() {
	if p.app.core != nil {
		p.messageCount.Set(p.app.core.CountText())
	}
}

func (p *settingsPage) fillForm(cfg setting.SettingType) {
	p.sApiEnable.Set(cfg.Api.Enable)
	p.sApiIP.Set(cfg.Api.Ip)
	p.sApiPort.Set(cfg.Api.Port)
	p.sApiVerify.Set(cfg.Api.VerifyKey)
	p.sHostEnable.Set(cfg.Host.Enable)
	p.sHostProtocol.Set(cfg.Host.EffectiveProtocol())
	p.sHostTLS.Set(cfg.Host.Tls)
	p.sHostIP.Set(cfg.Host.Ip)
	p.sHostPort.Set(cfg.Host.Port)
	p.sHostKey.Set(cfg.Host.PushKey)
	p.sHostOffline.Set(cfg.Host.OfflineMsg)
	p.sHostCert.Set(cfg.Host.Cert)
	p.sNoticeEnable.Set(cfg.Notice.Enable)
	p.sSpeak.Set(cfg.Notice.Speak)
	p.sAudio.Set(cfg.Notice.Audio)
	p.sRepostEnable.Set(cfg.Repost.Enable)
	p.sRepostURL.Set(cfg.Repost.Url)
	p.sRepostMethod.Set(cfg.Repost.Method)
	p.sRepostLimit.Set(cfg.Repost.Limit)
	p.sRepostOmit.Set(cfg.Repost.Omit)
	p.sRepostPushKey.Set(cfg.Repost.PushKey)
	p.sHtmlJS.Set(cfg.Other.HtmlJs)
	p.sSystemEnable.Set(cfg.System.Enable)
	p.sTheme.Set(setting.NormalizeTheme(cfg.System.Theme))
	if cfg.Host.Cert != "" {
		if info, err := setting.CertificateDetails(cfg.Host.Cert); err == nil {
			p.certInfo.Set(setting.CertificateSummary(info))
		} else {
			p.certInfo.Set("已保存的证书无法解析：" + err.Error())
		}
	} else {
		p.certInfo.Set("")
	}
}

func (p *settingsPage) applyDefaults() {
	p.fillForm(setting.GetSettingDefault())
	p.notice.Set("恢复默认值，保存后生效！")
}

func (p *settingsPage) label(text string) {
	ui.Text(text).Style(s.FontSize(12), s.TextColor(titleInk))
}

func (p *settingsPage) tips(text string) {
	ui.Text(text).Style(s.FontSize(10), s.TextColor(mutedInk), s.LineHeight(1.2))
}

func (p *settingsPage) view() {
	ui.Box().Style(fillStyle, s.Background(pageColor)).Children(func() {
		ui.Row().Style(fillStyle, s.Direction(s.Horizontal), s.Align(s.Stretch)).Children(func() {
			ui.Column().Style(s.Width(90), s.Height(s.Fill), s.Background(pageColor), s.BorderWidth(0, 1, 0, 0), s.BorderColor(borderColor)).Children(func() {
				ui.Dynamic(func() {
					current := p.current.Get()
					for _, cat := range settingsCategories {
						cat := cat
						selected := current == cat.Key
						bg, ink := pageColor, titleInk
						if selected {
							bg, ink = primaryColor, s.Hex("#FFFFFF")
						}
						ui.Box().Style(s.Width(s.Fill), s.Padding(8, 0), s.Background(bg),
							s.Hover(s.Background(primaryColor)), ui.Animate(&ui.Transition{Animation: ui.Animation{Duration: 200 * time.Millisecond, Ease: ui.EaseOut}, Colors: true})).OnClick(func() {
							if cat.Key == "plugin" {
								p.app.openPlugins()
								return
							}
							p.notice.Set("")
							p.current.Set(cat.Key)
						}).Children(func() {
							ui.Text(cat.Title).Style(s.FontSize(12), s.TextAlign(s.Center), s.TextColor(ink),
								s.GroupHover(s.TextColor(s.Hex("#FFFFFF"))), ui.Animate(&ui.Transition{Animation: ui.Animation{Duration: 200 * time.Millisecond, Ease: ui.EaseOut}, Colors: true}))
						})
					}
				})
			})
			ui.ScrollView().Style(s.Grow(1), s.MinHeight(0), s.Width(s.Fill)).Children(func() {
				ui.Dynamic(func() {
					ui.Column().Style(s.Width(s.Fill), s.Padding(8, 8, 60, 8), s.Gap(8)).Children(func() {
						if msg := p.notice.Get(); msg != "" {
							ui.Text(msg).Style(s.FontSize(11), s.TextColor(primaryColor)).Selectable()
						}
						p.category(p.current.Get())
					})
				})
			})
		})
		ui.Row().Style(s.Position(s.Absolute), s.Right(15), s.Bottom(15), s.Direction(s.Horizontal), s.Gap(8)).Children(func() {
			ui.Button("保存").Style(s.Height(32), s.Padding(0, 14), s.Background(primaryColor), s.TextColor(s.Hex("#FFFFFF")), s.Radius(3)).OnClick(p.save)
			ui.Button("默认值").Style(s.Height(32), s.Padding(0, 12), s.Background(cardColor), s.TextColor(titleInk),
				s.BorderWidth(1), s.BorderColor(borderColor), s.Radius(3)).OnClick(p.applyDefaults)
		})
	})
	ui.AlertDialog(p.updateDialog, p.updateTitle, p.updateMessage,
		ui.AlertButton{Label: "取消"},
		ui.AlertButton{Label: "打开下载页", OnClick: func() {
			_ = mygo.Shell.OpenExternal("https://github.com/yafoo/pushme-client/releases")
		}},
	)
	ui.AlertDialog(p.clearDialog, "清空通知消息", "该操作会清空通知消息，不会删除数据消息。\n确定清空？",
		ui.AlertButton{Label: "取消"},
		ui.AlertButton{Label: "清空", Destructive: true, OnClick: func() {
			if p.app.core.ClearText() {
				p.notice.Set("通知消息已清空")
			} else {
				p.notice.Set("清空通知消息失败")
			}
			p.refreshMessageCount()
		}},
	)
	ui.AlertDialog(p.uninstallDialog, "确认卸载", "卸载将删除开机启动快捷方式和开始菜单快捷方式，确定要卸载吗？",
		ui.AlertButton{Label: "取消"},
		ui.AlertButton{Label: "卸载", Destructive: true, OnClick: p.uninstall},
	)
}

func (p *settingsPage) category(key string) {
	switch key {
	case "api":
		p.label("状态")
		ui.Checkbox(p.sApiEnable, "开启 HTTP 接口")
		p.tips("默认：开启")
		p.label("监听 IP")
		ui.TextInput(p.sApiIP).Placeholder("留空支持本机所有 IP").Label("监听 IP").Style(fieldStyle)
		p.tips("默认：为空，支持本机所有 IP")
		p.label("监听端口")
		ui.TextInput(p.sApiPort).Placeholder("3010").Label("监听端口").Style(fieldStyle)
		p.tips("默认：3010")
		p.label("验证 push_key")
		ui.Checkbox(p.sApiVerify, "校验 push_key")
		p.tips("默认：关闭")
	case "host":
		p.label("状态")
		ui.Checkbox(p.sHostEnable, "启用自建服务")
		p.tips("默认：关闭")
		p.label("连接协议")
		ui.Select(p.sHostProtocol, []string{"WebSocket", "TCP"}).Label("连接协议").Style(fieldStyle)
		p.label("TLS/SSL")
		ui.Select(p.sHostTLS, []string{"无证书", "公共证书", "自签名证书"}).Label("TLS/SSL").Style(fieldStyle)
		p.tips("WebSocket：ws/wss；TCP：tcp/ssl。")
		p.label("IP或域名")
		ui.TextInput(p.sHostIP).Placeholder("192.168.1.1 或 example.com").Label("IP或域名").Style(fieldStyle)
		p.tips("不加 http:// 或 https://，IPv6 可写为 [::1]")
		p.label("服务端口")
		ui.TextInput(p.sHostPort).Placeholder("3100").Label("服务端口").Style(fieldStyle)
		p.tips("PushMe Server v2.0.0+ 默认端口：3100")
		p.label("push_key")
		ui.TextInput(p.sHostKey).Placeholder("push_key").Label("push_key").Style(fieldStyle)
		p.tips("PushMe APP 获取的 push_key，并需在 PushMe Server 上配置")
		p.label("离线消息")
		ui.Checkbox(p.sHostOffline, "接收离线消息")
		p.tips("默认：不接收；启用后 clean session=false，QoS 1")
		if p.sHostTLS.Get() == "自签名证书" {
			p.label("证书")
			ui.TextArea(p.sHostCert).Placeholder("-----BEGIN CERTIFICATE-----\n...\n-----END CERTIFICATE-----").
				Label("自签名证书").Style(s.Width(s.Fill), s.Height(132), s.Padding(6, 8), s.Background(cardColor), s.Radius(3), s.FontSize(10))
			ui.Row().Style(s.Width(s.Fill), s.Direction(s.Horizontal), s.Gap(6)).Children(func() {
				ui.Button("获取证书").Style(smallButton).OnClick(p.fetchCertificate)
				ui.Button("验证证书").Style(smallButton).OnClick(p.validateCertificate)
			})
			if info := p.certInfo.Get(); info != "" {
				ui.Text(info).Style(s.FontSize(10), s.TextColor(dateInk)).Selectable()
			}
			p.tips("获取地址：https://服务器地址:端口/certs/cert.crt。填写证书后按证书校验服务器；留空则兼容旧版跳过校验。")
		}
	case "repost":
		p.label("状态")
		ui.Checkbox(p.sRepostEnable, "启用消息转发")
		p.tips("默认：关闭")
		p.label("转发网址")
		ui.TextInput(p.sRepostURL).Placeholder("https://example.com/push").Label("转发网址").Style(fieldStyle)
		p.tips("完整 URL，包含 http 前缀和端口号")
		p.label("请求方式")
		ui.Select(p.sRepostMethod, []string{"POST/JSON", "POST/FORM", "GET"}).Label("请求方式").Style(fieldStyle)
		p.label("关键词限制")
		ui.TextInput(p.sRepostLimit).Placeholder("多个关键词用 | 隔开").Label("关键词限制").Style(fieldStyle)
		p.tips("title 包含关键词才转发，多个以 | 隔开")
		p.label("关键词排除")
		ui.TextInput(p.sRepostOmit).Placeholder("多个关键词用 | 隔开").Label("关键词排除").Style(fieldStyle)
		p.tips("title 不含关键词才转发，多个以 | 隔开")
		p.label("转发 push_key")
		ui.Checkbox(p.sRepostPushKey, "转发时携带 push_key")
	case "notice":
		p.label("状态")
		ui.Checkbox(p.sNoticeEnable, "开启桌面通知")
		p.tips("默认：开启")
		p.label("语音通知")
		ui.SelectNamed(p.sSpeak, []string{"", "title", "content", "title+content"}, func(v string) string {
			switch v {
			case "title":
				return "仅标题"
			case "content":
				return "仅内容"
			case "title+content":
				return "标题和内容"
			default:
				return "关闭"
			}
		}).Label("语音通知").Style(fieldStyle)
		p.tips("默认：关闭")
	case "other":
		p.label("HTML 消息 JS 支持")
		ui.Checkbox(p.sHtmlJS, "允许 HTML 消息执行 JavaScript")
		p.tips("默认：禁用；脚本在沙箱 iframe 中运行，不能调用 Go 接口")
		ui.Divider()
		p.label("消息总数：" + strconv.Itoa(p.messageCount.Get()) + " 条")
		ui.Row().Style(s.Width(s.Fill), s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8)).Children(func() {
			ui.Button("清空通知消息").Style(s.Height(30), s.Padding(0, 12), s.Background(dangerColor), s.TextColor(dangerText), s.Radius(3)).OnClick(func() {
				p.clearDialog.Set(true)
			})
		})
		p.tips("仅清除文本通知，保留数据小屏和便签等数据消息")
	case "system":
		p.label("外观主题")
		ui.SelectNamed(p.sTheme, []string{setting.ThemeSystem, setting.ThemeLight, setting.ThemeDark}, func(v string) string {
			switch setting.NormalizeTheme(v) {
			case setting.ThemeLight:
				return "亮色"
			case setting.ThemeDark:
				return "暗色"
			default:
				return "跟随系统"
			}
		}).Label("外观主题").Style(fieldStyle)
		p.tips("跟随系统会随桌面深浅色自动切换，保存后生效")
		ui.Divider()
		p.label("开机启动")
		ui.Checkbox(p.sSystemEnable, "开机自动启动 PushMe")
		p.tips("由 MyGo 管理当前用户的启动项，可在 Windows 任务管理器的“启动应用”中查看")
		ui.Divider()
		ui.Row().Style(s.Width(s.Fill), s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8)).Children(func() {
			p.label("配置目录：")
			ui.Button("打开").Style(smallButton).OnClick(p.openConfigDir)
		})
		ui.Row().Style(s.Width(s.Fill), s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8)).Children(func() {
			p.label("重启应用：")
			ui.Button("重启").Style(smallButton).OnClick(func() { mygo.App.Relaunch() })
		})
		ui.Row().Style(s.Width(s.Fill), s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8)).Children(func() {
			p.label("卸载应用：")
			ui.Button("卸载").Style(s.Height(28), s.Padding(0, 12), s.Background(dangerColor), s.TextColor(dangerText), s.Radius(3)).OnClick(func() {
				p.uninstallDialog.Set(true)
			})
		})
		p.tips("卸载仅移除开机启动和快捷方式，不删除程序及消息、设置等数据")
	case "about":
		p.label("版本")
		ui.Row().Style(s.Width(s.Fill), s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8)).Children(func() {
			ui.Text(constant.AppVersion).Style(s.FontSize(12), s.TextColor(secondary))
			ui.Button("检查更新").Style(smallButton).OnClick(func() { p.checkUpdates() })
		})
		ui.Divider()
		p.label("官网")
		ui.Text("https://push.i-i.me/").Style(s.FontSize(12), s.TextColor(primaryColor)).OnClick(func() {
			_ = mygo.Shell.OpenExternal("https://push.i-i.me/")
		})
		p.label("仓库")
		ui.Row().Style(s.Width(s.Fill), s.Direction(s.Horizontal), s.Gap(8)).Children(func() {
			ui.Button("GitHub").Style(smallButton).OnClick(func() {
				_ = mygo.Shell.OpenExternal("https://github.com/yafoo/pushme-client")
			})
			ui.Button("Gitee").Style(smallButton).OnClick(func() {
				_ = mygo.Shell.OpenExternal("https://gitee.com/yafu/pushme-client")
			})
		})
	}
}

func (p *settingsPage) openConfigDir() {
	if err := os.MkdirAll(constant.RootDir, 0o755); err != nil {
		p.notice.Set("无法创建配置目录：" + err.Error())
		return
	}
	if err := mygo.Shell.OpenPath(constant.RootDir); err != nil {
		p.notice.Set("打开配置目录失败：" + err.Error())
	}
}

func (p *settingsPage) uninstall() {
	if err := mygo.App.SetOpenAtLogin(false); err != nil {
		p.notice.Set("卸载失败，无法移除开机启动：" + err.Error())
		return
	}
	if err := platform.RemoveLegacyShortcuts(); err != nil {
		p.notice.Set("卸载失败，无法移除旧快捷方式：" + err.Error())
		return
	}
	if err := platform.RemoveLegacyAutostart(); err != nil {
		p.notice.Set("卸载失败，无法移除旧版开机启动项：" + err.Error())
		return
	}
	cfg := p.app.core.Settings()
	cfg.System.Enable = false
	if err := p.app.core.SaveSettings(cfg); err != nil {
		p.notice.Set("快捷方式已移除，但保存设置失败：" + err.Error())
		return
	}
	p.sSystemEnable.Set(false)
	p.notice.Set("卸载成功！已移除开机启动和快捷方式，程序和数据保留。")
}

func (p *settingsPage) fetchCertificate() {
	host := strings.TrimSpace(p.sHostIP.Peek())
	port := strings.TrimSpace(p.sHostPort.Peek())
	if host == "" || port == "" {
		p.notice.Set("请先填写服务器地址和端口")
		return
	}
	p.notice.Set("正在获取服务器证书…")
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
		defer cancel()
		res, err := p.app.core.FetchCertificate(ctx, host, port)
		mygo.RunOnMain(func() {
			if err != nil {
				p.notice.Set("获取证书失败：" + err.Error())
				return
			}
			p.sHostCert.Set(res.PEM)
			p.certInfo.Set(setting.CertificateSummary(res.Info))
			p.notice.Set("已获取并验证证书：" + res.URL)
		})
	}()
}

func (p *settingsPage) validateCertificate() {
	cert := strings.TrimSpace(p.sHostCert.Peek())
	if cert == "" {
		p.certInfo.Set("")
		p.notice.Set("证书内容为空")
		return
	}
	info, err := setting.CertificateDetails(cert)
	if err != nil {
		p.certInfo.Set("")
		p.notice.Set("证书无效：" + err.Error())
		return
	}
	p.certInfo.Set(setting.CertificateSummary(info))
	p.notice.Set("证书格式有效")
}

func (p *settingsPage) save() {
	old := p.app.core.Settings()
	cfg := old
	cfg.Api.Enable, cfg.Api.Ip, cfg.Api.Port, cfg.Api.VerifyKey = p.sApiEnable.Peek(), p.sApiIP.Peek(), p.sApiPort.Peek(), p.sApiVerify.Peek()
	cfg.Host = setting.HostType{
		Enable:     p.sHostEnable.Peek(),
		Protocol:   p.sHostProtocol.Peek(),
		Tls:        p.sHostTLS.Peek(),
		Ip:         strings.TrimSpace(p.sHostIP.Peek()),
		Port:       strings.TrimSpace(p.sHostPort.Peek()),
		OfflineMsg: p.sHostOffline.Peek(),
		PushKey:    strings.TrimSpace(p.sHostKey.Peek()),
		Cert:       p.sHostCert.Peek(),
	}
	cfg.Notice.Enable, cfg.Notice.Speak = p.sNoticeEnable.Peek(), p.sSpeak.Peek()
	cfg.Repost = setting.RepostType{
		Enable:  p.sRepostEnable.Peek(),
		Url:     p.sRepostURL.Peek(),
		Method:  p.sRepostMethod.Peek(),
		Limit:   p.sRepostLimit.Peek(),
		Omit:    p.sRepostOmit.Peek(),
		PushKey: p.sRepostPushKey.Peek(),
	}
	cfg.Other.HtmlJs = p.sHtmlJS.Peek()
	cfg.System.Enable = p.sSystemEnable.Peek()
	cfg.System.Theme = setting.NormalizeTheme(p.sTheme.Peek())
	if err := p.app.core.SaveSettings(cfg); err != nil {
		p.notice.Set("保存失败: " + err.Error())
		return
	}
	p.app.setThemeMode(cfg.System.Theme)
	if old.System.Enable != cfg.System.Enable {
		if err := mygo.App.SetOpenAtLogin(cfg.System.Enable); err != nil {
			log.Printf("更新开机启动失败: %v", err)
			p.notice.Set("设置已保存，但开机启动设置失败: " + err.Error())
			return
		}
	}
	if cfg.Host.Enable && cfg.Host.Tls == "自签名证书" && strings.TrimSpace(cfg.Host.Cert) == "" {
		p.notice.Set("设置已保存；未填写自签名证书，将沿用旧版跳过校验模式")
		return
	}
	p.notice.Set("设置已保存")
}

func (p *settingsPage) checkUpdates(silent ...bool) {
	automatic := len(silent) > 0 && silent[0]
	if !automatic {
		p.notice.Set("正在检查更新…")
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
		defer cancel()
		res, err := p.app.core.CheckVersion(ctx)
		mygo.RunOnMain(func() {
			switch {
			case err != nil:
				if !automatic {
					p.notice.Set("检查更新失败: " + err.Error())
				} else {
					log.Printf("自动检查更新失败: %v", err)
				}
			case res.Update != "":
				title := "发现新版本"
				if res.Version != "" {
					title += res.Version
				}
				p.updateTitle.Set(title)
				p.updateMessage.Set(res.Update + "\n点击确定，打开下载链接")
				p.notice.Set(title)
				p.updateDialog.Set(true)
			default:
				if !automatic {
					p.notice.Set("当前已是最新版本")
				}
			}
		})
	}()
}
