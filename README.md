# PushMeClient

<div align="center">

💬 Windows 桌面消息通知客户端 | 实时接收手机推送消息

[![GitHub release](https://img.shields.io/github/v/release/yafoo/pushme-client)](https://github.com/yafoo/pushme-client/releases)
[![Go Version](https://img.shields.io/badge/Go-1.27.3+-blue)](https://golang.org/)
[![License](https://img.shields.io/badge/license-MIT-green)](LICENSE)
[![Platform](https://img.shields.io/badge/platform-Windows%2010%2B-lightgrey)](https://www.microsoft.com/windows)

</div>

---

## 📖 项目简介

PushMeClient 是一款专为 Windows (Win10+) 设计的桌面消息通知客户端，能够实时接收并展示来自 [PushMe](https://push.i-i.me/) APP 转发的各类消息。让您在工作期间无需频繁查看手机，即可在电脑上快速浏览短信、应用通知等重要信息。

项目已从 **Wails v3 + Vue 3** 重构为 **MyGo 纯 Go 原生桌面应用**。界面、动画、图表、托盘和通知均直接由 Go 原生实现，不再加载网页作为应用界面，不再依赖 Node.js 或 Wails。原生页面不创建 WebView2 进程，常驻内存占用低，启动、窗口切换和日常交互更快；只有需要网页能力的 ECharts、SVG 和 HTML 富内容才按需创建 WebView2，关闭后立即释放。

### ✨ 核心特性

- 📨 **多消息类型支持**：文本、Markdown、数据消息、小屏展示、图表、SVG、HTML、便签
- 📊 **原生图表渲染**：柱状图、折线图、饼图由 MyGo 原生绘制；ECharts 富内容按需渲染
- 🔌 **灵活的接口协议**：支持 HTTP GET、POST/FORM、POST/JSON 和 multipart；支持 MQTT 的 WebSocket、TCP 及 TLS
- 🧩 **插件系统**：基于 goja 的纯 Go JavaScript 插件，可自定义消息处理逻辑
- 🏠 **自建服务支持**：可连接自建的 PushMeServer 服务，支持断线重连和离线消息补发
- 🚀 **系统集成**：开机自启动、Windows 原生通知、消息转发、语音播报、关闭到托盘
- ⚙️ **可视化配置**：友好的图形化设置界面，支持多窗口查看消息、便签、图表和插件
- 💻 **轻量高效**：基于 MyGo 纯 Go 原生框架，内存占用低，界面清晰流畅

### 🔄 适用场景

除了接收 PushMe APP 的消息转发，还可以对接其他应用的消息推送，例如：
- [SmsForwarder](https://github.com/pppscn/SmsForwarder) - 短信转发器
- 自定义应用通知推送
- 服务器监控告警消息

---

## 📦 快速开始

### 下载安装

前往 [Releases](https://github.com/yafoo/pushme-client/releases) 页面下载最新版本，解压后即可直接运行，无需安装。

### 基础配置

1. **启动客户端**：双击运行 `PushMe.exe`
2. **获取局域网 IP**：软件默认监听 `3010` 端口
3. **配置 PushMe APP**：
   - 打开 PushMe 安卓客户端
   - 进入消息转发设置
   - 填写转发 URL：`http://您的局域网IP:3010`

### 公网访问（可选）

如果您的电脑拥有公网 IP，可以进行以下配置实现远程接收：
1. 在路由器中配置端口映射（将外部端口映射到电脑的 3010 端口）
2. 在 PushMe APP 中配置公网 IP 地址
3. 确保防火墙允许 3010 端口的入站连接

> ⚠️ **注意**：PushMeClient 目前不能直接接收 PushMe 官网接口的消息推送，必须通过 PushMe APP 转发或自建 PushMeServer 服务。如需独立使用，请参考 [PushMeServer](https://github.com/yafoo/pushme-server)。

---

## 🎯 特色功能

### 📈 图表消息

支持动态图表消息展示：
- 柱状图、折线图、饼图，随窗口宽度自适应
- 自有图表由 MyGo 原生绘制，清晰、轻量
- ECharts 等网页富内容按需加载，关闭窗口后销毁对应 WebView2 进程

### 🧩 插件系统

通过插件扩展更多功能：
- 自定义消息处理逻辑
- 集成第三方服务
- 灵活的消息过滤和转换

---

## 🛠️ 技术架构

### 技术栈

| 层级 | 技术选型 |
|------|----------|
| 开发语言 | Go 1.27.3+ |
| 桌面框架 | MyGo v1.0.0-beta.13（纯 Go 原生界面） |
| 消息核心 | 独立纯 Go 核心：HTTP、MQTT、插件、通知、转发 |
| MQTT | eclipse/paho.mqtt.golang |
| 插件运行时 | goja（纯 Go JavaScript 运行时） |
| 数据库 | SQLite + GORM（纯 Go 驱动） |
| 图表 | MyGo 原生绘制；ECharts 按需渲染 |
| 系统集成 | MyGo 托盘、原生通知、开机启动；Windows 内置语音合成 |
| 富内容 | 本地网页渲染器；SVG/HTML 位于沙箱 iframe |

### 版本演进

- **v1.0**：纯 Go + FyneUI 方案（master 分支）
  - ❌ 字体显示模糊
  - ❌ 内存占用较高
  - ❌ 开发体验不佳

- **v2.0**：Go + WebView 方案（webview 分支）
  - ✅ 界面清晰流畅
  - ✅ 内存占用优化
  - ✅ 开发效率提升
  - ✅ 参考了 [http-win-notice](https://github.com/shanghaobo/http-win-notice) 的优秀实现

- **v4.0**：Wails v3 + Vue 3（wails 分支）
  - ✅ 更现代化的桌面应用框架
  - ✅ 更好的前后端通信机制
  - ✅ 更完善的生态系统
  - ✅ 更简洁的项目结构

- **MyGo 原生重构（当前）**：从 Wails v3 + Vue 3 迁移到 MyGo 纯 Go 原生界面
  - ✅ 不再需要 Node.js、Wails 或前端构建流程
  - ✅ 原生页面不创建 WebView2，内存占用更低
  - ✅ 启动、窗口切换和常用交互更快
  - ✅ 保留 ECharts、SVG、HTML 的按需渲染能力

---

## 📸 界面预览

<table>
  <tr>
    <td><img src="./screenshot/mygo-home.png" width="200"/></td>
    <td><img src="./screenshot/mygo-message.png" width="200"/></td>
    <td><img src="./screenshot/mygo-dashboard.png" width="200"/></td>
  </tr>
  <tr>
    <td><img src="./screenshot/mygo-settings.png" width="200"/></td>
    <td><img src="./screenshot/mygo-plugins.png" width="200"/></td>
    <td><img src="./screenshot/mygo-chart-line.png" width="200"/></td>
  </tr>
</table>

---

## 🗂️ 项目结构

```
PushMeClient/
├── constant/              # 应用元数据与数据目录
├── internal/
│   ├── core/              # 消息核心：HTTP、MQTT、插件、入库、通知、转发
│   ├── models/            # 数据模型 (msg, plugin, db)
│   ├── platform/          # Windows 启动项、卸载、语音等平台实现
│   ├── plugin/            # goja 插件管线
│   ├── setting/           # 配置存储与证书解析
│   └── ui/                # MyGo 原生界面、窗口、托盘、通知
│       ├── assets/        # 图标与界面资源
│       └── renderer/      # ECharts/SVG/HTML 本地网页渲染器
├── screenshot/            # 界面预览截图
├── main.go                # 程序入口
├── mygo.json              # MyGo 应用配置
├── go.mod
└── README.md
```

---

## 🔧 开发指南

### 环境要求

- **操作系统**：Windows 10 及以上
- **Go 版本**：>= 1.27.3
- 不再需要 Node.js、npm、Wails 或前端构建工具

### 本地开发

```bash
# 克隆仓库
git clone https://github.com/yafoo/pushme-client.git
cd pushme-client

# 下载依赖并运行
go mod download
go run .

# 运行测试
go test ./...
```

### 编译构建

推荐使用 MyGo CLI 生成带图标和版本信息的 Windows 可执行文件：

```bash
go run github.com/egoist/mygo/cmd/mygo@v1.0.0-beta.13 build -platform windows/amd64 -skip-installer
# 输出 dist/windows-amd64/PushMe.exe
```

也可以直接使用 `go build` 进行本地调试。Windows 是完整验证平台，Linux 和 macOS 支持纯 Go 交叉编译。

---

## 🤝 贡献指南

欢迎提交 Issue 和 Pull Request！

- 🐛 发现 Bug？请提交 [Issue](https://github.com/yafoo/pushme-client/issues)
- 💡 有新想法？欢迎讨论
- 🔧 改进代码？请提交 PR

---

## 📝 特别说明

> ⚠️ **开发者说明**
> 本项目是作者学习 Go 语言的实践作品，代码质量仍有提升空间。如果您发现任何问题或有改进建议，非常欢迎提出宝贵意见！🙏

---

## 📄 开源协议

本项目采用 MIT 协议开源，详见 [LICENSE](LICENSE) 文件。

---

## 🌟 支持项目

如果这个项目对您有帮助，欢迎给个 Star ⭐ 鼓励一下！

**仓库地址：**
- GitHub：https://github.com/yafoo/pushme-client
- Gitee：https://gitee.com/yafu/pushme-client
