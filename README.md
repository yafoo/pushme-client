# PushMeClient

PushMeClient 是一个桌面消息通知客户端，接收 PushMe 手机端、HTTP 推送和自建 PushMe 服务转发的消息。

项目已经从 **Wails v3 + Vue 3** 整体重构为 **MyGo 原生界面 + 独立 Go 核心**。界面、动画、图表、托盘、通知和自启动均由 Go 原生实现，不再依赖 Wails、Node.js 或 Bun；只有需要网页能力的 ECharts、超出内置渲染范围的 SVG 和 HTML 才按需创建 WebView2，窗口关闭时立即销毁对应子进程。

## 原生界面预览

| 首页 | 数据小屏 | 消息详情 | 设置与证书 |
|---|---|---|---|
| ![首页](screenshot/mygo-home.png) | ![数据小屏](screenshot/mygo-dashboard.png) | ![消息详情](screenshot/mygo-message.png) | ![设置](screenshot/mygo-settings.png) |

![插件页](screenshot/mygo-plugins.png)

旧版 Canvas 图表算法已原生移植，柱状图、折线图和饼图均保持正方形自适应宽度：

![柱状图](screenshot/mygo-chart-bar.png) ![折线图](screenshot/mygo-chart-line.png) ![饼图](screenshot/mygo-chart-pie.png)

以上截图由 MyGo `ui.Tester` 直接渲染原生控件生成，不是浏览器页面。

## 主要功能

### 原生桌面界面

- 恢复旧版 316×539 窄窗口、白色轻阴影卡片、头像分组、主题色左边框和底部状态栏。
- 首页、用户分组、消息详情和数据小屏支持整页滚动；卡片纵向间距按旧版 margin 折叠规则保留 8px。
- 支持原生文本、Markdown、便签和自有 `chart` 图表；Markdown 图片与 HTTP 头像异步加载，支持 PNG、JPEG、GIF、WebP、SVG，失败时保留首字母头像。
- 自有图表移植旧版绘制算法，包括正方形自适应、Y 轴步长与刻度、柱/折线/饼图、数值标签、标签旋转和配色。
- 悬浮按钮以底部按钮为固定锚点，不参与布局位移动画：进入页面显示底部按钮，悬停后刷新和设置按钮以 300ms 从下向上淡入，收起时向上淡出，工具组以 500ms 淡入/淡出。
- 数据小屏随窗口宽度调整列数（约每 150 DIP 一列），窗口缩放时重新排布。
- 多窗口：消息详情可同时打开多个；用户分组、数据小屏、设置、插件管理、便签编辑分别使用独立原生窗口。关闭富内容窗口会销毁对应 WebView2。
- 设置页采用 90px 左侧分类菜单和独立内容区，保存与默认值按钮固定在右下角；插件页提供上移、下移、启用开关和独立编辑窗口。

### 消息与集成

- 纯 Go HTTP 接口兼容旧版：支持 GET 查询参数、POST 表单、JSON 和 multipart。
- Go MQTT 客户端支持 WebSocket `ws/wss`、TCP `tcp/ssl`、系统 CA、自签名证书固定、QoS 1、离线消息和自动重连。
- 消息流程为：接收 → 标题与分组解析 → 启用插件按顺序处理 → 合并 / SQLite 事务提交 → 已提交事件 → 原生界面、系统通知和消息转发。插件失败时保留原始消息；QoS 1 消息在入库成功后 ACK。
- goja 纯 Go JavaScript 运行时，插件为同步 `function (msg, next)`；消息转发与插件能力继续可用。
- 系统通知使用 MyGo 官方 `Notification` API；正文保留完整长度并清理常见 Markdown/HTML 标记，点击通知可定位消息。
- 支持 Windows 内置语音合成播报：仅标题、仅内容或两者；支持自定义 HTTP 接口和转发设置。
- 系统设置支持打开配置目录、重启应用和卸载（移除开机启动与快捷方式，保留程序和数据）。

### 托盘、自启动与平台

- Windows 原生标题栏和托盘；关闭到托盘后核心继续接收消息；单实例锁与二次启动唤起已有窗口。
- 开机启动使用 MyGo 官方 `SetOpenAtLogin`，应用标识为 `com.yafoo.pushme`，不依赖第三方自启动工具。启动时按已保存的设置同步启动项，并清理旧 Wails 的 `pushme` 注册表值、启动快捷方式和早期 MyGo 构建的 `com.yafoo.pushmeclient` 启动项，不删除无关启动项。
- 便携式单文件运行，不需要安装包或代码签名；Windows 图标和版本资源由 MyGo CLI 注入。
- Linux amd64/arm64、macOS amd64/arm64 纯 Go 交叉编译通过；Windows 为完整运行验证目标。

## 技术栈

| 层级 | 实现 |
|---|---|
| 桌面框架 | MyGo `v1.0.0-beta.13`，原生控件、布局、动画和自绘图表 |
| 消息核心 | 纯 Go，负责 HTTP、MQTT、插件、SQLite、通知、语音和转发 |
| MQTT | `eclipse/paho.mqtt.golang`，含证书校验与离线重连 |
| 插件 | goja 纯 Go JavaScript 运行时 |
| 数据库 | GORM + 纯 Go SQLite，沿用原有 `msgs`、`plugins` 表 |
| 富内容 | 本地网页渲染器 + 随应用打包的 ECharts；SVG/HTML 位于沙箱 iframe |
| 构建 | Go 1.27.3+，无需 Wails、Node.js 或 Bun |

## 构建与运行

```powershell
go mod download
go test ./...
go run .
```

唯一的 Windows 正式产物由 MyGo CLI 生成：

```powershell
go run github.com/egoist/mygo/cmd/mygo@v1.0.0-beta.13 build -platform windows/amd64 -skip-installer
# 输出 dist/windows-amd64/PushMe.exe
```

调试时可直接运行 `go build -o dist/dev/PushMe-debug.exe .`。项目不再使用旧 Wails 的 `bin` 输出目录、Taskfile 或手工重复构建脚本；`dist` 是忽略的构建产物目录。

纯 Go 跨平台构建示例：

```powershell
$env:GOOS = "linux"
$env:GOARCH = "amd64"
$env:CGO_ENABLED = "0"
go build -trimpath -tags "mygo_nodownload,mygo_noinspector" `
  -ldflags "-s -w -X github.com/egoist/mygo.production=1" `
  -o dist/linux-amd64/PushMe .
```

其他目标同理，分别使用 `GOOS/GOARCH` 为 `linux/arm64`、`darwin/amd64`、`darwin/arm64`，输出到 `dist/<平台>-<架构>/PushMe`。

运行需要 Windows 10/11 x64。原生页面不依赖 WebView2；打开 ECharts、SVG 或 HTML 消息时需要系统安装 WebView2 Runtime（Windows 11 默认包含）。Linux 运行需要 GTK 4 / WebKitGTK（只有打开富内容时才需要 WebKit），macOS 使用 AppKit；这两个平台目前完成交叉编译，尚未在对应桌面运行验证。

## 目录

```text
main.go
mygo.json                  MyGo 应用元数据、标识符与构建配置
constant/                  应用元数据与数据目录
internal/core/             独立核心：接收、插件、入库、通知、转发、生命周期
internal/plugin/           goja 插件管线
internal/setting/          线程安全的设置存储与证书解析
internal/models/           原有数据模型与消息查询
internal/platform/         Windows 启动项迁移、卸载与语音等平台实现
internal/ui/               MyGo 原生界面、窗口、托盘与通知
internal/ui/renderer/      仅用于 ECharts/SVG/HTML 的本地网页渲染器
internal/ui/assets/        应用与托盘图标、界面 SVG
screenshot/                MyGo 原生渲染截图
```

数据默认保存在 `%USERPROFILE%\push-me`，沿用旧版 `setting.json` 和 `data.db`。开发或测试时可设置 `PUSHME_DATA_DIR` 指向隔离目录。

## 验证记录

- `go test ./...` 与 `go vet ./...` 通过。
- 使用 MyGo `ui.Tester` 验证窗口布局、悬浮按钮动画、响应式数据小屏、设置页与原生图表，并生成 README 截图。
- 使用进程内 MQTT Broker 验证 WebSocket、TCP、WSS、TCP+TLS（固定自签名证书）、QoS 1 入库和错误主题隔离。
- 使用官方 `pushme-server 3.0.0`（Node.js + Aedes）实测在线接收，以及断线期间 QoS 1 消息在客户端重启后的离线补发。
- 实测 HTTP 接收后消息入库、列表更新和 MyGo 原生系统通知；实测开机启动注册、旧 Wails 启动项清理和应用标识迁移。
- MyGo CLI Windows 打包构建（含图标、版本信息）已验证；Linux amd64/arm64、macOS amd64/arm64 纯 Go 交叉编译通过。

## 已知限制与后续计划

- 自定义提示音尚未实现，目前使用 Windows 默认通知提示音。
- 正在播报的语音不能被新通知立即打断（新语音会替换尚未开始播报的队列项）。
- goja 插件不提供浏览器 Worker、`fetch`、定时器和 `importScripts`；依赖这些能力的旧插件需要改写为同步 `function (msg, next)`。
- 官方服务 TLS 模式、重连抖动和长时间运行稳定性仍待进一步验证。
- 自动更新尚未实现；安装包和代码签名仅在将来面向公众分发时按需增加。
- Android 构建受本机缺少 NDK 和 JDK 17 阻塞，iOS 需要 Mac/Xcode；当前 UI 以 Windows 旧版为准，尚未实现移动端底部导航栏。
- 已使用 `ui.Tester` 完成原生界面视觉检查，真实桌面环境的无障碍走查仍待补充。
