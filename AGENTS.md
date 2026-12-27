# 项目约定

## Windows 本地测试包

- 用户在本机直接运行可执行文件测试，不需要 zip 或其他压缩包。
- 生成测试包前，先检查 `dist\windows-amd64\PushMe.exe` 是否正在运行；如果正在运行，先退出或结束该进程，等待文件锁释放。
- 在仓库根目录运行以下命令，直接构建到 `dist\windows-amd64\PushMe.exe`：

  ```powershell
  go run github.com/egoist/mygo/cmd/mygo@v1.0.0-beta.13 build -platform windows/amd64 -skip-installer
  ```

- 不要生成 zip，也不要为了绕过占用而改输出到其他目录。

## 窗口尺寸（Windows，重要）

- PushMe 的无边框窗口会安装 `InstallWindowCornerRadiusDrag` 帧钩子，让可见页面直接铺满外框；尺寸均按 DIP 计。钩子安装后设置可见尺寸只能用 `SetSize` / `SetBounds`，**不要用 `SetContentSize`**：MyGo 的 `SetContentSize` 会再次加上无边框窗口的透明缩放边距。在 100% 缩放下，`SetContentSize(200, 200)` 实际得到 **216×208**，而 `SetSize(200, 200)` 才是真正的 200×200。此规则同时适用于首次打开、拖动边缘和“重置状态”。
- 钩子安装前的 `ContentSize()` 也不是最终可见尺寸（100% 下请求 200×200 时会读到 184×192）。不要据此计算默认尺寸、宽高比或方形约束；数据详情是正方形，比例直接为 1，最终尺寸以钩子生效后的外框/客户区为准。
- 修改窗口尺寸逻辑后必须检查真实 Win32 窗口的 `GetWindowRect`、`GetClientRect` 和 DWM 边界，不能只测 `WindowOptions` 字段。`geometryReset` 之类的测试接缝会绕过真实分支，不能证明“重置状态”恢复后的实际尺寸正确。
- 数据消息详情的最小尺寸是 `compactDetailMinSize`（32 DIP，按 DPI 换算），但带 `WS_THICKFRAME` 的原生窗口在 Windows 上即使通过 `WM_GETMINMAXINFO` 声明 32×32，仍会被系统钳制到至少 **136×39**。因此紧凑详情安装钩子时要去掉 `WS_CAPTION` 和 `WS_THICKFRAME`、改用 `WS_POPUP`（保留最大化/最小化/系统菜单样式），由 `window_corner_drag_windows.go` 捕获边角拖动并直接 `SetWindowPos`：四边可独立调整，左上/右上/右下保持正方形，左下仍调圆角。普通圆角窗口和普通消息不要套用这个 popup 样式。验证最小尺寸必须在真实 Win32 窗口上拖到低于 136×39，并同时验证仍可最大化、还原。
