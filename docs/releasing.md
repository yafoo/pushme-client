# 发布与更新

PushMe 的更新服务就是两个发布页：**Gitee 优先，GitHub 备用**。不需要额外的更新服务器、自建后台或签名密钥。客户端先用 Gitee 的公开 API 定位当前正式版里的 `update.json`，再读取清单；用户确认下载后校验文件大小和 SHA-256，再替换正在运行的便携程序。

## 发布时要准备什么

每个正式版本在两个仓库各上传同一组文件：

- 各平台实际构建出来的**原始可执行文件**（不是 zip，也不是安装包）；
- 同一份 `update.json`。

仓库地址：

- Gitee：<https://gitee.com/yafu/pushme-client/releases>
- GitHub：<https://github.com/yafoo/pushme-client/releases>

清单很小，下面是 Windows 附件的示例。`size` 和 `sha256` 应使用工具生成的真实值，不要照抄：

```json
{
  "version": "v5.0.0",
  "notes": "支持多个平台；改进数据消息详情。",
  "assets": {
    "windows-amd64": {
      "size": 12345678,
      "sha256": "由 tools/releasemanifest 计算出的 64 位十六进制值",
      "mirrors": [
        "https://gitee.com/yafu/pushme-client/releases/download/v5.0.0/PushMe-v5.0.0-windows-amd64.exe",
        "https://github.com/yafoo/pushme-client/releases/download/v5.0.0/PushMe-v5.0.0-windows-amd64.exe"
      ]
    }
  }
}
```

- `version`：三段式版本号，可带 `v` 前缀。只有比当前程序版本高才提示；正式版高于同号的预发布版。
- `notes`：可选的纯文本更新说明，可以省略。界面按纯文本显示，不渲染 Markdown。
- `assets` 的键是小写的 `GOOS-GOARCH`，例如 `windows-amd64`、`windows-arm64`、`darwin-arm64`、`linux-amd64`。只写真正构建并验证过的平台；没有产物的平台不要编条目。其他平台没有条目时仍会显示更新说明，并打开项目发布页。
- 每个平台的值包含文件字节数 `size`、小写 SHA-256 `sha256`、以及按优先级排列的 `mirrors`。客户端只接受 HTTPS；Gitee 地址必须在前，GitHub 地址在后。
- 文件上限为 512 MiB。清单中的地址是**直链**，上传到 Gitee 时也应是发行版附件；只把源码或 tag 同步到 Gitee 不算发布附件。

## 发布 v5.0.0 的步骤

以下命令在仓库根目录的 PowerShell 中执行。`AppVersion` 和 `mygo.json` 已同步为 `v5.0.0` / `5.0.0`，版本测试会检查一致性。

1. **先构建并验证要发布的每个平台。** Windows 可在本机构建：

   ```powershell
   go run github.com/egoist/mygo/cmd/mygo@v1.0.0-beta.13 build -platform windows/amd64 -skip-installer
   ```

   输出是 `dist\windows-amd64\PushMe.exe`，先确认它已是 v5.0.0。构建前若程序正在运行，要先退出程序释放文件锁。其他平台的产物从各自的实际构建流程取得；没有验证过的平台不要放进 v5 清单。

2. **整理原始可执行文件并生成清单。** 用不提交到仓库的临时目录 `dist\release`。给不同平台的可执行文件起容易区分的名字，上传时保持文件名不变；请不要把清单中的二进制压缩成 zip 来上传。

   ```powershell
   New-Item -ItemType Directory -Force dist\release
   Copy-Item dist\windows-amd64\PushMe.exe dist\release\PushMe-v5.0.0-windows-amd64.exe
   Set-Content -Encoding utf8 dist\release-notes.txt "支持多个平台；改进数据消息详情。"
   go run ./tools/releasemanifest -version v5.0.0 -notes-file dist\release-notes.txt -out dist\release\update.json `
     -asset windows-amd64=dist\release\PushMe-v5.0.0-windows-amd64.exe
   ```

   有其他平台的产物时，继续追加 `-asset linux-amd64=dist\release\PushMe-v5.0.0-linux-amd64` 等参数；附件文件名必须与上传后的文件名一致。工具会读取真实文件、计算 `size`/`sha256`，并填入 Gitee 优先、GitHub 备用的两个地址。它不签名。

3. **把同一组文件上传到两个发行版。** 以下是 GitHub 的草稿命令，`gh` 需已登录并有仓库权限；先提交并推送版本代码，使 v5.0.0 tag 指向这套代码。Gitee 在仓库的「发行版」页面新建同一 tag 的 v5.0.0 发行版，上传相同的原始可执行文件和 `update.json`。Gitee 当前最新发行版仍是旧的 v4.1.0，需要你在 v5.0.0 发布时首次附上这份新清单。

   ```powershell
   gh release create v5.0.0 --draft --title "PushMe v5.0.0" --notes-file dist\release-notes.txt
   gh release upload v5.0.0 dist\release\update.json dist\release\PushMe-v5.0.0-windows-amd64.exe
   ```

   两个站点都必须使用 tag `v5.0.0`，都为正式版（不是 prerelease），并保留同样的文件名和同样的 `update.json`。平台上若支持草稿，先上传并核对再公开；不支持草稿时，先上传二进制，最后再上传 `update.json`，避免客户端提前看到未上传成功的附件。**不要先发布一个缺少可执行文件或清单的正式版。**

4. **核对在线地址。** Gitee 的 `update.json` 是带版本号的附件；不要用它的 `/releases/latest/download/...` 简写（该路径会跳到源码归档）。Gitee 正式版成为最新版后，用公开 API 找到附件并核对清单；GitHub 仍可直接读 latest 清单。两份内容里的 `version` 应为 `v5.0.0`，两个镜像地址都应是可下载的原始可执行文件：

   ```powershell
   $release = Invoke-RestMethod https://gitee.com/api/v5/repos/yafu/pushme-client/releases/latest
   $release.tag_name # 应为 v5.0.0
   $giteeManifest = ($release.assets | Where-Object name -eq 'update.json').browser_download_url
   (Invoke-WebRequest -UseBasicParsing $giteeManifest).Content
   (Invoke-WebRequest -UseBasicParsing https://github.com/yafoo/pushme-client/releases/latest/download/update.json).Content
   ```

   然后在可丢弃的测试副本上实际走一遍：检查更新 → 从 Gitee 下载 → 校验成功 → 点击重启 → 新版本打开。若要验证回退，可临时断开 Gitee 或让首个地址不可用，确认进度显示正在尝试 GitHub 且最终文件哈希一致。不要把现有旧版本发布直接当作 v5 升级测试；旧版客户端看的不是这份清单。

## 客户端如何处理更新

1. **检查。** 客户端先请求 Gitee 的公开 API（无需 token），从当前正式版的附件中找到 `update.json`，再读取这个带版本号的地址。查找或读取失败（网络错误、非 2xx、发行版信息或清单无效、没有清单附件等）再请求 GitHub。Gitee 查找和读取共限时 6 秒，避免慢线路挡住备用源。某一源返回了有效且不比当前新的正式版清单时，不提示更新。网络不可达或两个源都失败时，后台检查静默跳过；用户手动检查会看到失败提示。
2. **下载。** 用户确认后先下载清单中排在前面的 Gitee 地址；网络失败、HTTP 错误、连接中断或超时、大小不符、内容压缩、SHA-256 不匹配，都会丢弃本次 Gitee 临时文件并尝试 GitHub。只有完整下载且大小和 SHA-256 都正确的那一份会显示为 100% 并保留。
3. **替换。** 下载期间旧版本照常运行，用户可关闭主窗口或取消下载。下载完成后界面提示新版本已下载；点「重启并更新」后，旧进程退出，同目录的更新助手把校验过的文件换入程序路径并启动新版本。若新版本无法启动，会把旧文件放回并尝试重新打开。临时下载位于程序同目录，更新助手位于系统临时目录，普通启动时会清理遗留项。

因此要替换原文件，程序目录必须可写；放到受保护目录或其他只读位置时，下载或替换会失败并保留旧版本。便携程序如果改过文件名仍可更新，替换的是当前运行的 exe，不会改名。升级检测和安装不修改消息、设置或窗口状态。

## 边界与注意

- **没有代码签名。** SHA-256 用于发现下载损坏、截断或取错文件，不是发布者身份验证。能改发布清单的人也能换哈希；HTTPS 同样不能替代签名。请保护两个发布站点和仓库账号。Windows SmartScreen 或 macOS Gatekeeper 的首次运行提示仍可能存在。
- **两个源都需要维护。** Gitee 附件实际上传后才算国内线路可用；清单或附件缺失、名字写错、更新不及时，客户端就会按设计回退 GitHub。若 GitHub 也不可达，则无法检查或下载。不要把“已生成清单”当成“已上线”；本次代码改动也不会上传附件或发布正式版。
- **Gitee 要用 API 定位附件。** Gitee 的 `/releases/latest/download/...` 会重定向到源码归档，不能当作更新直链。客户端要求最新正式版的 `update.json` 是名为 `update.json` 的附件，且其 Gitee 下载地址为 HTTPS；满足后使用该正式版的带版本号附件地址并固定整套文件。Gitee 当前最新正式版还是只有 `PushMe.exe` 的 v4.1.0，因此现在只能走 GitHub；v5.0.0 发布时务必给 Gitee 附上清单。
- 旧版 v4.x 及更早客户端检查的是旧的 `push.i-i.me` 接口，不读取这份清单，也不使用新的自更新器。这次没有修改旧服务器；旧客户端仍需手动通知升级，或另行由旧服务端引导到 v5.0.0。v5 不再依赖旧接口。
- 每次发新版都重新提升 `AppVersion` 和 `mygo.json` 的版本并重复以上流程，使用新的 tag。不要往已发布的旧 tag 覆盖附件。要撤回提示，可发布一个修正后的清单，使最新正式版的版本号不高于用户当前版本或修正附件地址；不要依赖自动降级，客户端不会自动降级。
- macOS/Linux 也使用同一套校验与替换逻辑，但发布前必须在对应系统上实测。仓库目前以 Windows 为完整验证平台；没有实际验证的产物不写入清单。
