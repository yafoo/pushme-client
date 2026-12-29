package constant

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
)

// The application binary, window title and release manifest all use the same
// three-part version. Only the build scripts choose whether to prefix a "v".
func TestVersionMatchesMyGoManifest(t *testing.T) {
	if !strings.HasPrefix(AppVersion, "v") {
		t.Fatalf("AppVersion = %q, want a v-prefixed release version", AppVersion)
	}
	data, err := os.ReadFile("../mygo.json")
	if err != nil {
		t.Fatal(err)
	}
	var manifest struct {
		Version string `json:"version"`
	}
	if err := json.Unmarshal(data, &manifest); err != nil {
		t.Fatal(err)
	}
	if manifest.Version != strings.TrimPrefix(AppVersion, "v") {
		t.Errorf("AppVersion = %q, mygo.json version = %q; bump both together", AppVersion, manifest.Version)
	}
}

func TestUpdateURLsUseHTTPS(t *testing.T) {
	for _, target := range []string{GiteeLatestReleaseAPIURL, UpdateManifestURL, UpdateReleaseURL} {
		if !strings.HasPrefix(target, "https://") {
			t.Errorf("update URL must use HTTPS: %q", target)
		}
	}
	if GiteeLatestReleaseAPIURL != "https://gitee.com/api/v5/repos/yafu/pushme-client/releases/latest" {
		t.Errorf("Gitee release API URL = %q; documentation and release assets must match", GiteeLatestReleaseAPIURL)
	}
	if UpdateManifestURL != "https://github.com/yafoo/pushme-client/releases/latest/download/update.json" {
		t.Errorf("manifest URL = %q; documentation and release assets must match", UpdateManifestURL)
	}
}
