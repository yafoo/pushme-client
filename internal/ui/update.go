package ui

import (
	"context"
	"fmt"
	"strings"
	"time"

	"PushMe/constant"
	"PushMe/internal/core"
	"PushMe/internal/selfupdate"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// showUpdateAvailable presents one release consistently from the startup
// check, a manual settings check, or a repeated check while an update is
// already staged. All calls happen on the UI thread.
func (a *App) showUpdateAvailable(res core.VersionResult, host string) {
	if a.updateHost == nil || a.updateDialog == nil {
		return
	}
	if a.updateActive {
		return
	}
	a.updateHost.Set(host)
	if a.updateReadyFile != nil {
		a.updateDialog.Set(false)
		a.updateReadyDialog.Set(true)
		a.presentUpdateHost(host)
		return
	}
	a.updateVersion = res.Version
	a.updateAsset = nil
	if res.Asset != nil {
		asset := *res.Asset
		asset.Mirrors = append([]string(nil), res.Asset.Mirrors...)
		a.updateAsset = &asset
	}
	title, message := updateDialogContent(res)
	a.updateTitle.Set(title)
	a.updateMessage.Set(message)
	a.updateOffer.Set(a.updateAsset != nil)
	a.updateDialog.Set(true)
}

// renderUpdateDialogs registers the shared dialogs with one native window.
// updateHost follows the window where the flow began, so the same alert is
// never open in both the main and settings windows.
func (a *App) renderUpdateDialogs(host string) {
	if a.updateHost == nil || a.updateHost.Get() != host || a.updateDialog == nil {
		return
	}
	buttons := []ui.AlertButton{
		{Label: "取消"},
		{Label: "前往下载", OnClick: func() { a.openUpdateDownload("") }},
	}
	if a.updateOffer != nil && a.updateOffer.Get() {
		buttons[1] = ui.AlertButton{Label: "立即更新", OnClick: func() { a.startUpdateDownload(host) }}
	}
	ui.AlertDialog(a.updateDialog, a.updateTitle, a.updateMessage, buttons...)
	if a.updateProgress != nil {
		ui.AlertDialog(a.updateProgress, "正在下载更新", a.updateProgressMessage,
			ui.AlertButton{Label: "取消下载", Destructive: true, OnClick: a.cancelUpdateDownload},
			ui.AlertButton{Label: "后台下载"},
		)
	}
	if a.updateReadyDialog != nil {
		ui.AlertDialog(a.updateReadyDialog, "更新已准备好", a.updateReadyMessage,
			ui.AlertButton{Label: "稍后"},
			ui.AlertButton{Label: "立即重启", OnClick: func() { a.restartForUpdate(host) }},
		)
	}
	if a.updateResultDialog != nil {
		ui.AlertDialog(a.updateResultDialog, a.updateResultTitle, a.updateResultMessage,
			ui.AlertButton{Label: "关闭"},
			ui.AlertButton{Label: "重试", OnClick: func() { a.retryUpdate(host) }},
		)
	}
}

func (a *App) presentUpdateHost(host string) {
	if host == "settings" {
		if p, ok := a.windows["settings"]; ok {
			w := p.pageWindow()
			w.Show()
			w.Focus()
			return
		}
		// The settings window has closed while the download was in the
		// background. The dialog moved home, so bring the main window up.
		host = "home"
		a.updateHost.Set("home")
	}
	if host == "home" && a.home != nil {
		a.showMain()
	}
}

// moveUpdateDialogsToHome keeps background downloads reachable if the user
// closes settings while their dialog is hidden.
func (a *App) moveUpdateDialogsToHome() {
	if a.updateHost == nil || a.updateHost.Get() != "settings" {
		return
	}
	hasDialogs := a.updateActive || a.updateReadyFile != nil ||
		(a.updateDialog != nil && a.updateDialog.Get()) ||
		(a.updateProgress != nil && a.updateProgress.Get()) ||
		(a.updateReadyDialog != nil && a.updateReadyDialog.Get()) ||
		(a.updateResultDialog != nil && a.updateResultDialog.Get())
	if hasDialogs {
		a.updateHost.Set("home")
	}
}

func (a *App) startUpdateDownload(host string) {
	if a.updateAsset == nil || a.updateActive || a.updateReadyFile != nil || a.updateHost == nil {
		return
	}
	asset := selfupdate.Asset{
		Size:    a.updateAsset.Size,
		SHA256:  a.updateAsset.SHA256,
		Mirrors: append([]string(nil), a.updateAsset.Mirrors...),
	}
	a.updateActive = true
	a.updateRun++
	run := a.updateRun
	ctx, cancel := context.WithCancel(context.Background())
	a.updateCancel = cancel
	a.updateHost.Set(host)
	a.updateProgressMessage.Set("正在准备下载…")
	a.updateProgress.Set(true)
	go a.downloadUpdate(ctx, run, asset)
}

func (a *App) downloadUpdate(ctx context.Context, run uint64, update selfupdate.Asset) {
	asset := selfupdate.Asset{Size: update.Size, SHA256: update.SHA256, Mirrors: append([]string(nil), update.Mirrors...)}
	var last time.Time
	lastAttempt := -1
	report := func(p selfupdate.Progress) {
		now := time.Now()
		final := p.Downloaded >= p.Total && p.Total > 0
		if p.Attempt == lastAttempt && !final && now.Sub(last) < 100*time.Millisecond {
			return
		}
		last, lastAttempt = now, p.Attempt
		text := updateProgressText(p)
		mygo.RunOnMain(func() {
			if a.updateActive && a.updateRun == run {
				a.updateProgressMessage.Set(text)
			}
		})
	}
	d, err := selfupdate.Download(ctx, constant.AppPath, asset, report)
	mygo.RunOnMain(func() { a.finishUpdateDownload(ctx, run, d, err) })
}

func (a *App) finishUpdateDownload(ctx context.Context, run uint64, d *selfupdate.Downloaded, err error) {
	if a.updateRun != run || !a.updateActive {
		if d != nil {
			_ = selfupdate.Discard(d)
		}
		return
	}
	cancel := a.updateCancel
	a.updateActive = false
	a.updateCancel = nil
	if cancel != nil {
		cancel()
	}
	if ctx.Err() != nil {
		a.updateProgress.Set(false)
		if d != nil {
			_ = selfupdate.Discard(d)
		}
		return
	}
	a.updateProgress.Set(false)
	if err == nil && d == nil {
		err = fmt.Errorf("下载完成但未得到更新文件")
	}
	if err != nil {
		a.showUpdateProblem("下载更新失败", err.Error()+"\n\n请检查网络后重试；当前版本不受影响。")
		return
	}
	a.updateReadyFile = d
	a.updateReadyMessage.Set(updateReadyText(a.updateVersion))
	a.updateReadyDialog.Set(true)
	a.presentUpdateHost(a.updateHost.Get())
}

func (a *App) showUpdateProblem(title, message string) {
	a.updateResultTitle.Set(title)
	a.updateResultMessage.Set(message)
	a.updateResultDialog.Set(true)
	a.presentUpdateHost(a.updateHost.Get())
}

// cancelUpdateDownload is used by the progress dialog and by quit. Changing
// run invalidates a completed download that has not yet reached the UI
// thread, so it can never surface after the user canceled it.
func (a *App) cancelUpdateDownload() {
	if a.updateCancel != nil {
		a.updateCancel()
		a.updateCancel = nil
	}
	a.updateRun++
	a.updateActive = false
	if a.updateProgress != nil {
		a.updateProgress.Set(false)
	}
}

func (a *App) retryUpdate(host string) {
	if a.updateReadyFile != nil {
		a.restartForUpdate(host)
		return
	}
	a.startUpdateDownload(host)
}

func (a *App) restartForUpdate(host string) {
	if a.updateReadyFile == nil || a.updateInstalling {
		return
	}
	if err := selfupdate.Restart(a.updateReadyFile); err != nil {
		a.showUpdateProblem("无法开始更新", err.Error()+"\n\n当前版本仍在运行，更新文件尚未替换，可稍后重试。")
		return
	}
	a.updateInstalling = true
	a.updateReadyDialog.Set(false)
	mygo.App.Quit()
}

// updateProgressText is side-effect free so the download state can be tested
// without opening windows. A complete mirror reports 100% only after the
// bytes have also passed size and SHA-256 validation in selfupdate.
func updateProgressText(p selfupdate.Progress) string {
	source := strings.TrimSpace(p.Source)
	if source == "" {
		source = "首选下载源"
	}
	if p.Total <= 0 {
		return "正在准备下载…"
	}
	if p.Downloaded >= p.Total {
		return fmt.Sprintf("已从 %s 下载完成，正在校验 SHA-256…", source)
	}
	if p.Downloaded < 0 {
		p.Downloaded = 0
	}
	percent := p.Downloaded * 100 / p.Total
	if p.Attempt > 0 {
		return fmt.Sprintf("切换至 %s 重试：%d%%（%s / %s）", source, percent, updateByteSize(p.Downloaded), updateByteSize(p.Total))
	}
	return fmt.Sprintf("正在从 %s 下载：%d%%（%s / %s）", source, percent, updateByteSize(p.Downloaded), updateByteSize(p.Total))
}

func updateByteSize(bytes int64) string {
	if bytes < 0 {
		bytes = 0
	}
	switch {
	case bytes < 1024:
		return fmt.Sprintf("%d B", bytes)
	case bytes < 1024*1024:
		return fmt.Sprintf("%.1f KB", float64(bytes)/1024)
	default:
		return fmt.Sprintf("%.1f MB", float64(bytes)/(1024*1024))
	}
}

func updateReadyText(version string) string {
	version = strings.TrimSpace(version)
	if version != "" && !strings.HasPrefix(version, "v") {
		version = "v" + version
	}
	label := "新版本"
	if version != "" {
		label = "版本 " + version + " "
	}
	return fmt.Sprintf("%s已下载完成，并通过 SHA-256 校验。\n\n点击「立即重启」，应用退出后会自动替换程序并重新打开。\n\n选择「稍后」可继续使用当前版本；重启前不会再次下载。", label)
}
