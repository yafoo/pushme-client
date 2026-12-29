package constant

import (
	"log"
	"os"
	"os/user"
	"path/filepath"
)

const AppDir string = "push-me"
const AppID string = "PushMe"
const AppName string = "PushMe"
const AppVersion string = "v5.0.0"
const AppDescription string = "PushMe，一个跨平台的消息推送工具，支持多种消息类型和插件扩展。"

// Gitee's public release API locates the current stable tag. Gitee's
// /releases/latest/download/... web shortcut redirects to a source archive,
// so it must not be used as a manifest or binary download URL.
const GiteeLatestReleaseAPIURL string = "https://gitee.com/api/v5/repos/yafu/pushme-client/releases/latest"
const UpdateManifestURL string = "https://github.com/yafoo/pushme-client/releases/latest/download/update.json"
const UpdateReleaseURL string = "https://github.com/yafoo/pushme-client/releases/latest"

const WindowWidth int = 316
const WindowHeight int = 539

const (
	LnkName      string = AppID + ".lnk"
	LinkSuffix   string = "AppData/Roaming/Microsoft/Windows/Start Menu/Programs/Startup/" + LnkName
	StartMenuLnk string = "AppData/Roaming/Microsoft/Windows/Start Menu/Programs/" + LnkName
)

var (
	AppPath     string
	UserDir     string
	RootDir     string
	LogoPath    string
	SettingPath string
	DbPath      string
)

func init() {
	userInfo, err := user.Current()
	if nil != err {
		log.Println(err)
	}
	UserDir = userInfo.HomeDir
	RootDir = filepath.Join(UserDir, AppDir)
	if override := os.Getenv("PUSHME_DATA_DIR"); override != "" {
		RootDir = override
	}
	if _, err := os.Stat(RootDir); os.IsNotExist(err) {
		err = os.MkdirAll(RootDir, 0o755)
		if err != nil {
			log.Println(err)
		}
	}
	LogoPath = filepath.Join(RootDir, "logo.png")
	SettingPath = filepath.Join(RootDir, "setting.json")
	DbPath = filepath.Join(RootDir, "data.db")

	AppPath, err = os.Executable()
	if err != nil {
		log.Println("获取AppPath失败", err)
	}
}
