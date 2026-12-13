package app

import (
	"encoding/json"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

func writePetRuntime(t *testing.T, path string, endpoint petRuntimeEndpoint) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(endpoint)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, raw, 0600); err != nil {
		t.Fatal(err)
	}
}

// installFakePetPlugin 在临时数据目录里放一份完整的插件包，供界面与状态用例使用。
func installFakePetPlugin(t *testing.T) string {
	t.Helper()
	digest := strings.Repeat("ab", 32)
	dir, err := petPluginPackageDir(configRoot(), digest)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	manifest := `{"id":"kogyoku.pets","version":"0.1.0","protocol_version":1,"entry":"KogyokuPetPlugin.exe"}`
	if err := os.WriteFile(filepath.Join(dir, "manifest.json"), []byte(manifest), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, petPluginEntry), []byte("MZ"), 0700); err != nil {
		t.Fatal(err)
	}
	return digest
}

func TestPetRuntimeEndpointValidation(t *testing.T) {
	t.Setenv("LOCALAPPDATA", t.TempDir())
	path, err := petRuntimeConfigPath()
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := readPetRuntimeEndpoint(path); ok {
		t.Fatal("missing runtime.json should not be valid")
	}
	writePetRuntime(t, path, petRuntimeEndpoint{Port: 70000, Token: "ab"})
	if _, ok := readPetRuntimeEndpoint(path); ok {
		t.Fatal("out-of-range port should be rejected")
	}
	writePetRuntime(t, path, petRuntimeEndpoint{Port: 5000, Token: "abcd"})
	if _, ok := readPetRuntimeEndpoint(path); ok {
		t.Fatal("short token should be rejected")
	}
	writePetRuntime(t, path, petRuntimeEndpoint{Port: 5000, Token: strings.Repeat("0f", 32)})
	endpoint, ok := readPetRuntimeEndpoint(path)
	if !ok || endpoint.Port != 5000 {
		t.Fatalf("valid endpoint rejected: %+v", endpoint)
	}
}

// TestClearStalePetRuntime 只删没人监听的配置：正在运行的桥必须留着。
func TestClearStalePetRuntime(t *testing.T) {
	t.Setenv("LOCALAPPDATA", t.TempDir())
	path, err := petRuntimeConfigPath()
	if err != nil {
		t.Fatal(err)
	}
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	writePetRuntime(t, path, petRuntimeEndpoint{
		Port:  listener.Addr().(*net.TCPAddr).Port,
		Token: strings.Repeat("0f", 32),
	})
	clearStalePetRuntime()
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("live bridge config was removed: %v", err)
	}
	listener.Close()
	clearStalePetRuntime()
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("stale config was kept: %v", err)
	}
}

// TestSettingsPluginsPageShowsLastRead 覆盖插件页的记账式状态文案：
// 采集过就显示时间，没采集过显示等待运行时。
func TestSettingsPluginsPageShowsLastRead(t *testing.T) {
	t.Setenv("LOCALAPPDATA", t.TempDir())
	app := newNativeApp(buildInfo{}, false)
	digest := installFakePetPlugin(t)
	app.settings.PetPluginPackage = digest
	build := digest
	if len(build) > 8 {
		build = build[:8]
	}
	app.settings.PetPluginEnabled = true
	app.settings.PetPluginLastRead = "12-09 01:20"
	tester := ui.NewTester(func() {
		ui.Dynamic(func() {
			_ = app.rev.Get()
			app.settingsPluginsPage()
		})
	}, 800, 400)
	tester.Frame()
	if !tester.HasExactText("已启用 · 上次同步 12-09 01:20") {
		t.Fatal("missing last-read status")
	}
	if !tester.HasExactText("版本 0.1.0 (" + build + ") · 已提供运行时底座与内置模组") {
		t.Fatal("missing version subtitle")
	}
	app.settings.PetPluginLastRead = ""
	app.invalidate()
	tester.Frame()
	if !tester.HasExactText("已启用 · 待刷新同步") {
		t.Fatal("missing waiting-runtime status")
	}
}

func TestLocalPortListening(t *testing.T) {
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := listener.Addr().(*net.TCPAddr).Port
	if !localPortListening(port) {
		t.Fatal("listening port reported closed")
	}
	listener.Close()
	if localPortListening(port) {
		t.Fatal("closed port reported open")
	}
	if localPortListening(0) {
		t.Fatal("port 0 should not be probed")
	}
}
