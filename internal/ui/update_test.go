package ui

import (
	"strings"
	"testing"

	"PushMe/internal/core"
	"PushMe/internal/selfupdate"
)

func TestUpdateDialogOffersInAppUpdate(t *testing.T) {
	title, message := updateDialogContent(core.VersionResult{
		Version: "5.0.0", Update: "修复若干问题\n新增数据详情。", Asset: &core.UpdateAsset{Size: 10},
	})
	if title != "发现新版本 v5.0.0" {
		t.Errorf("title = %q", title)
	}
	if !strings.HasPrefix(message, "修复若干问题\n新增数据详情。\n\n") {
		t.Errorf("notes missing or changed: %q", message)
	}
	for _, want := range []string{"立即更新", "校验文件", "确认重启安装"} {
		if !strings.Contains(message, want) {
			t.Errorf("message = %q, want %q", message, want)
		}
	}
	if strings.Contains(message, "前往下载") {
		t.Errorf("a platform with an asset should not open a browser: %q", message)
	}
}

func TestUpdateDialogWithoutReleaseNotes(t *testing.T) {
	_, message := updateDialogContent(core.VersionResult{Version: "v5.0.0", Update: " \n", Asset: &core.UpdateAsset{Size: 10}})
	if strings.HasPrefix(message, "\n") || !strings.Contains(message, "立即更新") {
		t.Errorf("message = %q", message)
	}
}

func TestUpdateDialogFallsBackToReleasePage(t *testing.T) {
	title, message := updateDialogContent(core.VersionResult{Version: "v5.0.0", Update: "支持更多平台。"})
	if title != "发现新版本 v5.0.0" {
		t.Errorf("title = %q", title)
	}
	if strings.HasPrefix(message, "\n") || !strings.Contains(message, "支持更多平台。") ||
		!strings.Contains(message, "当前平台暂无直接下载") || !strings.Contains(message, "前往下载") {
		t.Errorf("message = %q", message)
	}
	if strings.Contains(message, "立即更新") {
		t.Errorf("an unsupported platform must not offer an in-app download: %q", message)
	}
}

func TestUpdateProgressText(t *testing.T) {
	for _, tc := range []struct {
		name string
		in   selfupdate.Progress
		want string
	}{
		{"preparing", selfupdate.Progress{}, "正在准备下载…"},
		{"gitee first", selfupdate.Progress{Source: "Gitee", Downloaded: 512 * 1024, Total: 2 * 1024 * 1024}, "正在从 Gitee 下载：25%（512.0 KB / 2.0 MB）"},
		{"small file", selfupdate.Progress{Source: "Gitee", Downloaded: 42, Total: 100}, "正在从 Gitee 下载：42%（42 B / 100 B）"},
		{"github after fallback", selfupdate.Progress{Source: "GitHub", Attempt: 1, Downloaded: 100, Total: 1000}, "切换至 GitHub 重试：10%（100 B / 1000 B）"},
		{"complete", selfupdate.Progress{Source: "GitHub", Attempt: 1, Downloaded: 1000, Total: 1000}, "已从 GitHub 下载完成，正在校验 SHA-256…"},
		{"missing source", selfupdate.Progress{Downloaded: 1, Total: 2}, "正在从 首选下载源 下载：50%（1 B / 2 B）"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := updateProgressText(tc.in); got != tc.want {
				t.Fatalf("got %q, want %q", got, tc.want)
			}
		})
	}
}

func TestUpdateReadyTextExplainsReplacement(t *testing.T) {
	text := updateReadyText("5.0.0")
	for _, want := range []string{"版本 v5.0.0", "SHA-256", "立即重启", "自动替换", "继续使用当前版本"} {
		if !strings.Contains(text, want) {
			t.Errorf("ready message missing %q: %q", want, text)
		}
	}
	if got := updateReadyText("v5.0.0"); got != text {
		t.Fatalf("v prefix changes wording: %q versus %q", got, text)
	}
	if got := updateReadyText(""); !strings.HasPrefix(got, "新版本已下载完成") {
		t.Fatalf("missing version should still read naturally: %q", got)
	}
}
