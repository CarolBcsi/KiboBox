package app

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func TestPetPluginDownloadAndActivation(t *testing.T) {
	t.Setenv("LOCALAPPDATA", t.TempDir())
	fixture := t.TempDir()
	source := filepath.Join(fixture, "main.go")
	exe := filepath.Join(fixture, petPluginEntry)
	if err := os.WriteFile(source, []byte(`package main
import ("encoding/json"; "fmt"; "os")
func main() {
	var request map[string]any
	if json.NewDecoder(os.Stdin).Decode(&request) != nil || request["protocol_version"] != float64(1) || request["command"] != "read_pets" {
		os.Exit(1)
	}
	if os.Getenv("KOGYOKU_PET_PLUGIN_WAITING_TEST") == "1" {
		fmt.Println("{\"protocol_version\":1,\"state\":\"waiting_runtime\",\"error\":\"waiting\"}")
		return
	}
	fmt.Println("{\"protocol_version\":1,\"pets_export\":{\"total_pets\":1,\"pets\":[{\"guid\":\"fixture\",\"pet_id\":1}]},\"inventory\":{\"player_name\":\"fixture\",\"home_lv\":9,\"item_count\":1,\"items\":[{\"id\":1,\"name\":\"wood\",\"count\":5,\"bag_count\":5}],\"farmlands\":{\"normal\":3,\"fertile\":1}}}")
}
`), 0600); err != nil {
		t.Fatal(err)
	}
	if output, err := exec.Command("go", "build", "-o", exe, source).CombinedOutput(); err != nil {
		t.Fatalf("build fixture: %v: %s", err, output)
	}
	entry, err := os.ReadFile(exe)
	if err != nil {
		t.Fatal(err)
	}
	var buffer bytes.Buffer
	bundle := zip.NewWriter(&buffer)
	dll := minimalPEImage()
	for name, payload := range map[string][]byte{
		"manifest.json":                                []byte(`{"id":"kogyoku.pets","version":"0.1.0","protocol_version":1,"entry":"KogyokuPetPlugin.exe"}`),
		petPluginEntry:                                 entry,
		"runtime/AzurLuaHost.dll":                      dll,
		"runtime/xinput1_4.dll":                        dll,
		"runtime/runtime/bootstrap.lua":                []byte("-- fixture\n"),
		"runtime/enabled.ini":                          []byte("[mods]\r\nkogyoku.petbridge=1\r\n"),
		"runtime/loader.ini":                           []byte("[loader]\r\ngraphics_library=\r\n"),
		"runtime/mods/kogyoku.petbridge/mod.ini":       []byte("[mod]\r\nid=kogyoku.petbridge\r\n"),
		"runtime/mods/kogyoku.petbridge/mod.lua":       []byte("return {}\n"),
		"runtime/mods/kogyoku.petbridge/dispatch.lua":  []byte("return {}\n"),
		"runtime/mods/kogyoku.petbridge/collector.lua": []byte("return {}\n"),
		"runtime/mods/kogyoku.petbridge/stages.lua":    []byte("return {}\n"),
	} {
		file, err := bundle.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := file.Write(payload); err != nil {
			t.Fatal(err)
		}
	}
	if err := bundle.Close(); err != nil {
		t.Fatal(err)
	}
	hash := fmt.Sprintf("%x", sha256.Sum256(buffer.Bytes()))
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/release.json":
			json.NewEncoder(w).Encode(petPluginRelease{URL: "https://" + r.Host + "/plugin.zip", SHA256: hash})
		case "/plugin.zip":
			w.Write(buffer.Bytes())
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	digest, err := downloadPetPlugin(server.Client(), server.URL+"/release.json", configRoot())
	if err != nil || digest != hash {
		t.Fatalf("download plugin: digest = %q, err = %v", digest, err)
	}
	app := newNativeApp(buildInfo{}, false)
	tester := ui.NewTester(func() {
		ui.Dynamic(func() {
			_ = app.rev.Get()
			app.settingsPluginsPage()
		})
	}, 800, 400)
	tester.Frame()
	if !tester.HasExactText("安装") || tester.HasExactText("选项开关 pet-plugin-enabled") {
		t.Fatal("missing plugin should offer installation only")
	}
	if !app.savePetPlugin(digest, false) {
		t.Fatal("could not save installation")
	}
	tester.Frame()
	if !tester.HasExactText("未启用") || !tester.HasExactText("选项开关 pet-plugin-enabled") {
		t.Fatal("installed plugin should start disabled")
	}
	if err := tester.Click("选项开关 pet-plugin-enabled"); err != nil {
		t.Fatal(err)
	}
	tester.Frame()
	if !tester.HasExactText("已启用 · 待刷新同步") {
		t.Fatal("enabled plugin should show enabled status")
	}
	saved, err := (SettingsService{}).Load()
	if err != nil || saved.PetPluginPackage != digest || !saved.PetPluginEnabled {
		t.Fatalf("activation did not persist: enabled = %t, err = %v", saved.PetPluginEnabled, err)
	}
	_, installedEntry, err := installedPetPlugin(configRoot(), digest)
	if err != nil {
		t.Fatal(err)
	}
	snapshot, err := readPetPluginSnapshot(installedEntry)
	if err != nil || snapshot.Pets == nil || snapshot.Pets.TotalPets != 1 || len(snapshot.Pets.Pets) != 1 {
		t.Fatalf("read fixture snapshot: %+v, err = %v", snapshot, err)
	}
	if snapshot.Inventory == nil || snapshot.Inventory.HomeLV != 9 || len(snapshot.Inventory.Items) != 1 ||
		snapshot.Inventory.Farmlands == nil || snapshot.Inventory.Farmlands.Fertile != 1 {
		t.Fatalf("inventory not parsed: %+v", snapshot.Inventory)
	}
	t.Setenv("KOGYOKU_PET_PLUGIN_WAITING_TEST", "1")
	if _, err := readPetPluginSnapshot(installedEntry); !errors.Is(err, errPetPluginWaitingRuntime) || !strings.Contains(err.Error(), "waiting") {
		t.Fatalf("expected waiting-runtime status with detail, got %v", err)
	}
	if err := tester.Click("卸载"); err != nil {
		t.Fatal(err)
	}
	tester.Frame()
	if app.settings.PetPluginEnabled || app.settings.PetPluginPackage != "" || !tester.HasExactText("安装") {
		t.Fatal("uninstall did not restore the uninstalled state")
	}
	if _, err := os.Stat(installedEntry); !os.IsNotExist(err) {
		t.Fatalf("uninstall left the plugin executable: %v", err)
	}
}

// minimalPEImage 构造一个能被 debug/pe 识别的空 PE64，用于填充 DLL 条目。
func minimalPEImage() []byte {
	var buffer bytes.Buffer
	dos := make([]byte, 0x40)
	copy(dos, "MZ")
	binary.LittleEndian.PutUint32(dos[0x3c:], 0x40)
	buffer.Write(dos)
	buffer.WriteString("PE\x00\x00")
	coff := make([]byte, 20)
	binary.LittleEndian.PutUint16(coff[0:], 0x8664)
	binary.LittleEndian.PutUint16(coff[16:], 240)
	binary.LittleEndian.PutUint16(coff[18:], 0x2022)
	buffer.Write(coff)
	optional := make([]byte, 240)
	binary.LittleEndian.PutUint16(optional[0:], 0x20b)
	binary.LittleEndian.PutUint32(optional[56:], 0x1000)
	binary.LittleEndian.PutUint32(optional[60:], 0x200)
	binary.LittleEndian.PutUint32(optional[108:], 16)
	buffer.Write(optional)
	return buffer.Bytes()
}

// TestInstallPetPluginZipRequiresRuntime 检查缺少游戏侧运行时的包会被拒绝，
// 避免升级后插件能装但游戏侧永远是等待状态。
func TestInstallPetPluginZipRequiresRuntime(t *testing.T) {
	t.Setenv("LOCALAPPDATA", t.TempDir())
	var buffer bytes.Buffer
	bundle := zip.NewWriter(&buffer)
	for name, payload := range map[string][]byte{
		"manifest.json": []byte(`{"id":"kogyoku.pets","version":"0.1.0","protocol_version":1,"entry":"KogyokuPetPlugin.exe"}`),
		petPluginEntry:  minimalPEImage(),
	} {
		file, err := bundle.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := file.Write(payload); err != nil {
			t.Fatal(err)
		}
	}
	if err := bundle.Close(); err != nil {
		t.Fatal(err)
	}
	dest, err := petPluginPackageDir(configRoot(), strings.Repeat("cd", 32))
	if err != nil {
		t.Fatal(err)
	}
	if err := installPetPluginZip(buffer.Bytes(), dest); err == nil {
		t.Fatal("package without runtime was accepted")
	}
}

// TestInstallPetPluginZipRejectsExtraFiles 检查白名单外的条目会被拒绝。
func TestInstallPetPluginZipRejectsExtraFiles(t *testing.T) {
	t.Setenv("LOCALAPPDATA", t.TempDir())
	var buffer bytes.Buffer
	bundle := zip.NewWriter(&buffer)
	entries := map[string][]byte{
		"manifest.json":                          []byte(`{"id":"kogyoku.pets","version":"0.1.0","protocol_version":1,"entry":"KogyokuPetPlugin.exe"}`),
		petPluginEntry:                           minimalPEImage(),
		"runtime/AzurLuaHost.dll":                minimalPEImage(),
		"runtime/xinput1_4.dll":                  minimalPEImage(),
		"runtime/runtime/bootstrap.lua":          []byte("-- fixture\n"),
		"runtime/mods/kogyoku.petbridge/mod.lua": []byte("return {}\n"),
		"runtime/extra-tool.exe":                 minimalPEImage(),
	}
	for name, payload := range entries {
		file, err := bundle.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := file.Write(payload); err != nil {
			t.Fatal(err)
		}
	}
	if err := bundle.Close(); err != nil {
		t.Fatal(err)
	}
	dest, err := petPluginPackageDir(configRoot(), strings.Repeat("de", 32))
	if err != nil {
		t.Fatal(err)
	}
	if err := installPetPluginZip(buffer.Bytes(), dest); err == nil {
		t.Fatal("package with unexpected entry was accepted")
	}
}

// TestInstallPetPluginZipAcceptsBackslashEntries 兼容用反斜杠分隔条目的打包器，
// 旧版 Compress-Archive 生成的包就是这样，不归一化会被白名单判成无效文件。
func TestInstallPetPluginZipAcceptsBackslashEntries(t *testing.T) {
	t.Setenv("LOCALAPPDATA", t.TempDir())
	var buffer bytes.Buffer
	bundle := zip.NewWriter(&buffer)
	entries := map[string][]byte{
		"manifest.json":                          []byte(`{"id":"kogyoku.pets","version":"0.1.0","protocol_version":1,"entry":"KogyokuPetPlugin.exe"}`),
		petPluginEntry:                           minimalPEImage(),
		`runtime\AzurLuaHost.dll`:                minimalPEImage(),
		`runtime\xinput1_4.dll`:                  minimalPEImage(),
		`runtime\runtime\bootstrap.lua`:          []byte("-- fixture\n"),
		`runtime\mods\kogyoku.petbridge\mod.lua`: []byte("return {}\n"),
	}
	for name, payload := range entries {
		file, err := bundle.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := file.Write(payload); err != nil {
			t.Fatal(err)
		}
	}
	if err := bundle.Close(); err != nil {
		t.Fatal(err)
	}
	dest, err := petPluginPackageDir(configRoot(), strings.Repeat("ef", 32))
	if err != nil {
		t.Fatal(err)
	}
	if err := installPetPluginZip(buffer.Bytes(), dest); err != nil {
		t.Fatalf("backslash package rejected: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dest, "runtime", "AzurLuaHost.dll")); err != nil {
		t.Fatalf("runtime not extracted: %v", err)
	}
}

func TestInstallPetPluginLocalZip(t *testing.T) {
	t.Setenv("LOCALAPPDATA", t.TempDir())
	var buffer bytes.Buffer
	bundle := zip.NewWriter(&buffer)
	for name, payload := range map[string][]byte{
		"manifest.json":                          []byte(`{"id":"kogyoku.pets","version":"0.1.0","protocol_version":1,"entry":"KogyokuPetPlugin.exe"}`),
		petPluginEntry:                           minimalPEImage(),
		"runtime/AzurLuaHost.dll":                minimalPEImage(),
		"runtime/xinput1_4.dll":                  minimalPEImage(),
		"runtime/runtime/bootstrap.lua":          []byte("-- fixture\n"),
		"runtime/mods/kogyoku.petbridge/mod.lua": []byte("return {}\n"),
	} {
		file, err := bundle.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := file.Write(payload); err != nil {
			t.Fatal(err)
		}
	}
	if err := bundle.Close(); err != nil {
		t.Fatal(err)
	}
	zipPath := filepath.Join(t.TempDir(), "plugin.zip")
	if err := os.WriteFile(zipPath, buffer.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}

	digest, err := installPetPluginLocalZip(zipPath, configRoot())
	if err != nil {
		t.Fatalf("installPetPluginLocalZip failed: %v", err)
	}
	wantSum := fmt.Sprintf("%x", sha256.Sum256(buffer.Bytes()))
	if digest != wantSum {
		t.Fatalf("digest=%q, want %q", digest, wantSum)
	}
	if _, _, err := installedPetPlugin(configRoot(), digest); err != nil {
		t.Fatalf("installedPetPlugin failed: %v", err)
	}

	badZip := filepath.Join(t.TempDir(), "bad.zip")
	_ = os.WriteFile(badZip, []byte("not-a-zip"), 0600)
	if _, err := installPetPluginLocalZip(badZip, configRoot()); err == nil {
		t.Fatal("expected error for invalid zip")
	}
}

func buildTestPetPluginZip(t *testing.T, extra map[string][]byte) []byte {
	t.Helper()
	entries := map[string][]byte{
		"manifest.json":                          []byte(`{"id":"kogyoku.pets","version":"0.2.0","protocol_version":1,"entry":"KogyokuPetPlugin.exe"}`),
		petPluginEntry:                           minimalPEImage(),
		"runtime/AzurLuaHost.dll":                minimalPEImage(),
		"runtime/xinput1_4.dll":                  minimalPEImage(),
		"runtime/runtime/bootstrap.lua":          []byte("-- fixture\n"),
		"runtime/mods/kogyoku.petbridge/mod.lua": []byte("return {}\n"),
	}
	for k, v := range extra {
		entries[k] = v
	}
	var buffer bytes.Buffer
	bundle := zip.NewWriter(&buffer)
	for name, payload := range entries {
		file, err := bundle.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := file.Write(payload); err != nil {
			t.Fatal(err)
		}
	}
	if err := bundle.Close(); err != nil {
		t.Fatal(err)
	}
	return buffer.Bytes()
}

// TestInstallPetPluginZipAllowsDynamicMods 检查任意合规 <mod_id> 下的脚本/配置/文档可正常安装。
func TestInstallPetPluginZipAllowsDynamicMods(t *testing.T) {
	t.Setenv("LOCALAPPDATA", t.TempDir())
	raw := buildTestPetPluginZip(t, map[string][]byte{
		"runtime/mods/kibo.custom_1/mod.ini":        []byte("[mod]\nname=Custom Mod\n"),
		"runtime/mods/kibo.custom_1/main.lua":       []byte("return {}\n"),
		"runtime/mods/kibo.custom_1/sub/helper.lua": []byte("return {}\n"),
		"runtime/mods/kibo.custom_1/config.ui.json": []byte(`{"fields":[]}`),
		"runtime/mods/kibo.custom_1/README.md":      []byte("# Custom\n"),
		"runtime/mods/kibo.custom_1/notes.txt":      []byte("notes\n"),
	})
	dest, err := petPluginPackageDir(configRoot(), strings.Repeat("aa", 32))
	if err != nil {
		t.Fatal(err)
	}
	if err := installPetPluginZip(raw, dest); err != nil {
		t.Fatalf("dynamic mod package rejected: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dest, "runtime", "mods", "kibo.custom_1", "sub", "helper.lua")); err != nil {
		t.Fatalf("nested mod lua missing: %v", err)
	}
}

// TestInstallPetPluginZipRejectsUnsafeModFiles 检查模组目录下的危险扩展名、根目录文件与路径穿越会被拒绝。
func TestInstallPetPluginZipRejectsUnsafeModFiles(t *testing.T) {
	t.Setenv("LOCALAPPDATA", t.TempDir())
	cases := []struct {
		name string
		data []byte
	}{
		{"runtime/mods/kibo.bad/evil.dll", minimalPEImage()},
		{"runtime/mods/kibo.bad/evil.exe", minimalPEImage()},
		{"runtime/mods/kibo.bad/evil.ps1", []byte("Write-Host 1\n")},
		{"runtime/mods/root.lua", []byte("return {}\n")},
		{"runtime/mods/../evil.lua", []byte("return {}\n")},
		{"runtime/mods/kibo.bad/../evil.lua", []byte("return {}\n")},
		{"runtime/mods/bad mod/main.lua", []byte("return {}\n")},
	}
	for i, tc := range cases {
		raw := buildTestPetPluginZip(t, map[string][]byte{tc.name: tc.data})
		dest, err := petPluginPackageDir(configRoot(), strings.Repeat(fmt.Sprintf("%02x", i+1), 32))
		if err != nil {
			t.Fatal(err)
		}
		if err := installPetPluginZip(raw, dest); err == nil {
			t.Fatalf("unsafe entry %q was accepted", tc.name)
		}
	}
}

// TestInstallPetPluginZipPreservesEnabledINIOnUpgrade 检查覆盖升级时保留用户已有开关，并补齐新增模组默认条目。
func TestInstallPetPluginZipPreservesEnabledINIOnUpgrade(t *testing.T) {
	t.Setenv("LOCALAPPDATA", t.TempDir())
	digest := strings.Repeat("bb", 32)
	dest, err := petPluginPackageDir(configRoot(), digest)
	if err != nil {
		t.Fatal(err)
	}

	v1 := buildTestPetPluginZip(t, map[string][]byte{
		"runtime/enabled.ini":            []byte("[mods]\r\nkogyoku.petbridge=1\r\nkibo.hudrange=1\r\n"),
		"runtime/mods/kibo.hudrange/mod.ini": []byte("[mod]\nname=HUD Range\n"),
		"runtime/mods/kibo.hudrange/main.lua": []byte("return {}\n"),
	})
	if err := installPetPluginZip(v1, dest); err != nil {
		t.Fatalf("install v1 failed: %v", err)
	}

	// 首次安装后，所有内置模组应默认处于未启用状态。
	iniPath := filepath.Join(dest, "runtime", "enabled.ini")
	initialStates := readEnabledMods(iniPath)
	if initialStates["kogyoku.petbridge"] || initialStates["kibo.hudrange"] {
		t.Fatalf("expected all mods disabled on fresh install, got %v", initialStates)
	}

	// 模拟用户启用 kogyoku.petbridge 并保持关闭 kibo.hudrange
	if err := os.WriteFile(iniPath, []byte("[mods]\r\nkogyoku.petbridge=1\r\nkibo.hudrange=0\r\n"), 0600); err != nil {
		t.Fatal(err)
	}

	// 升级到 v2：包内默认 enabled.ini 仍写 kibo.hudrange=1，且新增 kibo.newmod=1
	v2 := buildTestPetPluginZip(t, map[string][]byte{
		"runtime/enabled.ini":                []byte("[mods]\r\nkogyoku.petbridge=1\r\nkibo.hudrange=1\r\nkibo.newmod=1\r\n"),
		"runtime/mods/kibo.hudrange/mod.ini": []byte("[mod]\nname=HUD Range\n"),
		"runtime/mods/kibo.hudrange/main.lua": []byte("return {}\n"),
		"runtime/mods/kibo.newmod/mod.ini":   []byte("[mod]\nname=New Mod\n"),
		"runtime/mods/kibo.newmod/main.lua":  []byte("return {}\n"),
	})
	if err := installPetPluginZip(v2, dest); err != nil {
		t.Fatalf("upgrade v2 failed: %v", err)
	}

	states := readEnabledMods(iniPath)
	if !states["kogyoku.petbridge"] {
		t.Fatalf("expected kogyoku.petbridge=true, got %v", states)
	}
	if states["kibo.hudrange"] {
		t.Fatalf("user disabled kibo.hudrange was overwritten to true: %v", states)
	}
	if !states["kibo.newmod"] {
		t.Fatalf("new mod kibo.newmod default entry was not added: %v", states)
	}

	mods := readPetPluginMods(digest)
	foundNew := false
	for _, mod := range mods {
		if mod.ID == "kibo.newmod" {
			foundNew = true
			if !mod.Enabled {
				t.Fatalf("expected kibo.newmod to be enabled")
			}
		}
	}
	if !foundNew {
		t.Fatalf("new mod kibo.newmod not found in readPetPluginMods: %+v", mods)
	}
}

// TestInstallPetPluginLocalAutoExternalMod 检查通过本地安装自动识别单个外部模组 zip，
// 写入 .user-installed 标记，且后续升级插件运行时时不会被误删。
func TestInstallPetPluginLocalAutoExternalMod(t *testing.T) {
	t.Setenv("LOCALAPPDATA", t.TempDir())

	// 未装底座时直接导入单模组应报错
	var modBuf bytes.Buffer
	modZip := zip.NewWriter(&modBuf)
	for name, data := range map[string][]byte{
		"mod.ini":        []byte("[mod]\nid=kibo.eggprobe\nname=奇波蛋探测\nversion=0.1.40\nenabled=true\n"),
		"main.lua":       []byte("return {}\n"),
		"config.ui.json": []byte(`{"fields":[]}`),
	} {
		f, err := modZip.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := f.Write(data); err != nil {
			t.Fatal(err)
		}
	}
	if err := modZip.Close(); err != nil {
		t.Fatal(err)
	}
	modZipPath := filepath.Join(t.TempDir(), "kibo.eggprobe-0.1.40.zip")
	if err := os.WriteFile(modZipPath, modBuf.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}
	if _, _, err := installPetPluginLocalAuto(modZipPath, configRoot(), ""); err == nil {
		t.Fatal("expected error when importing mod without runtime")
	}

	// 安装运行时底座
	rtRaw := buildTestPetPluginZip(t, nil)
	rtPath := filepath.Join(t.TempDir(), "runtime.zip")
	if err := os.WriteFile(rtPath, rtRaw, 0600); err != nil {
		t.Fatal(err)
	}
	isMod, digest, err := installPetPluginLocalAuto(rtPath, configRoot(), "")
	if err != nil || isMod || digest == "" {
		t.Fatalf("runtime install failed: isMod=%v digest=%q err=%v", isMod, digest, err)
	}

	// 导入外部单模组
	isMod, modID, err := installPetPluginLocalAuto(modZipPath, configRoot(), digest)
	if err != nil || !isMod || modID != "kibo.eggprobe" {
		t.Fatalf("external mod install failed: isMod=%v modID=%q err=%v", isMod, modID, err)
	}

	mods := readPetPluginMods(digest)
	foundExt := false
	for _, m := range mods {
		if m.ID == "kibo.eggprobe" {
			foundExt = true
			if !m.External {
				t.Fatalf("expected kibo.eggprobe to be marked External")
			}
		}
	}
	if !foundExt {
		t.Fatalf("kibo.eggprobe not found in readPetPluginMods: %+v", mods)
	}

	// 升级运行时包后，外部模组应保留不被 prune 清理
	rtV2 := buildTestPetPluginZip(t, map[string][]byte{
		"runtime/mods/kibo.new/mod.ini":  []byte("[mod]\nname=New\n"),
		"runtime/mods/kibo.new/main.lua": []byte("return {}\n"),
	})
	dest, err := petPluginPackageDir(configRoot(), digest)
	if err != nil {
		t.Fatal(err)
	}
	if gotDigest, readErr := os.ReadFile(filepath.Join(dest, ".digest")); readErr != nil || strings.TrimSpace(string(gotDigest)) != digest {
		t.Fatalf(".digest mismatch after InstallPetPluginLocalAuto: got=%q err=%v want=%q", gotDigest, readErr, digest)
	}
	if err := installPetPluginZip(rtV2, dest); err != nil {
		t.Fatalf("upgrade runtime failed: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dest, "runtime", "mods", "kibo.eggprobe", "main.lua")); err != nil {
		t.Fatalf("external mod was pruned during runtime upgrade: %v", err)
	}
}

func TestInstallPetPluginModZipPreservesOptions(t *testing.T) {
	t.Setenv("LOCALAPPDATA", t.TempDir())
	rtRaw := buildTestPetPluginZip(t, nil)
	rtPath := filepath.Join(t.TempDir(), "runtime.zip")
	if err := os.WriteFile(rtPath, rtRaw, 0600); err != nil {
		t.Fatal(err)
	}
	_, digest, err := installPetPluginLocalAuto(rtPath, configRoot(), "")
	if err != nil {
		t.Fatal(err)
	}
	dest, err := petPluginPackageDir(configRoot(), digest)
	if err != nil {
		t.Fatal(err)
	}

	buildModZip := func(modIni string) string {
		var buf bytes.Buffer
		zw := zip.NewWriter(&buf)
		for name, data := range map[string][]byte{
			"mod.ini":  []byte(modIni),
			"main.lua": []byte("return {}\n"),
		} {
			f, err := zw.Create(name)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := f.Write(data); err != nil {
				t.Fatal(err)
			}
		}
		if err := zw.Close(); err != nil {
			t.Fatal(err)
		}
		p := filepath.Join(t.TempDir(), "mod.zip")
		if err := os.WriteFile(p, buf.Bytes(), 0600); err != nil {
			t.Fatal(err)
		}
		return p
	}

	v1Path := buildModZip("[mod]\r\nid=kibo.demo\r\nversion=0.1.0\r\n[options]\r\nhotkey=F9\r\nrange=120\r\n")
	if _, _, err := installPetPluginLocalAuto(v1Path, configRoot(), digest); err != nil {
		t.Fatal(err)
	}
	modIniPath := filepath.Join(dest, "runtime", "mods", "kibo.demo", "mod.ini")
	if err := os.WriteFile(modIniPath, []byte("[mod]\r\nid=kibo.demo\r\nversion=0.1.0\r\n[options]\r\nhotkey=F10\r\nrange=300\r\n"), 0600); err != nil {
		t.Fatal(err)
	}

	v2Path := buildModZip("[mod]\r\nid=kibo.demo\r\nversion=0.2.0\r\n[options]\r\nhotkey=F9\r\nrange=120\r\nnew_flag=1\r\n")
	if _, _, err := installPetPluginLocalAuto(v2Path, configRoot(), digest); err != nil {
		t.Fatal(err)
	}
	gotRaw, err := os.ReadFile(modIniPath)
	if err != nil {
		t.Fatal(err)
	}
	got := string(gotRaw)
	for _, want := range []string{"version=0.2.0", "hotkey=F10", "range=300", "new_flag=1"} {
		if !strings.Contains(got, want) {
			t.Fatalf("merged mod.ini missing %q:\n%s", want, got)
		}
	}
}

func TestInstallPetPluginModZipAllowsImagesAndLicense(t *testing.T) {
	t.Setenv("LOCALAPPDATA", t.TempDir())
	rtRaw := buildTestPetPluginZip(t, nil)
	rtPath := filepath.Join(t.TempDir(), "runtime.zip")
	if err := os.WriteFile(rtPath, rtRaw, 0600); err != nil {
		t.Fatal(err)
	}
	_, digest, err := installPetPluginLocalAuto(rtPath, configRoot(), "")
	if err != nil {
		t.Fatal(err)
	}
	dest, err := petPluginPackageDir(configRoot(), digest)
	if err != nil {
		t.Fatal(err)
	}

	buildModZip := func(files map[string][]byte) string {
		var buf bytes.Buffer
		zw := zip.NewWriter(&buf)
		for name, data := range files {
			f, err := zw.Create(name)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := f.Write(data); err != nil {
				t.Fatal(err)
			}
		}
		if err := zw.Close(); err != nil {
			t.Fatal(err)
		}
		p := filepath.Join(t.TempDir(), "mod.zip")
		if err := os.WriteFile(p, buf.Bytes(), 0600); err != nil {
			t.Fatal(err)
		}
		return p
	}

	okZip := buildModZip(map[string][]byte{
		"kibo.eggmaster/mod.ini":                []byte("[mod]\nid=kibo.eggmaster\nentry=main.lua\n"),
		"kibo.eggmaster/main.lua":               []byte("return {}\n"),
		"kibo.eggmaster/config.ui.json":         []byte(`{"schema":1}`),
		"kibo.eggmaster/LICENSE":                []byte("MIT License\n"),
		"kibo.eggmaster/images/egg-example.png": []byte("\x89PNG\r\n\x1a\n"),
	})
	isMod, modID, err := installPetPluginLocalAuto(okZip, configRoot(), digest)
	if err != nil || !isMod || modID != "kibo.eggmaster" {
		t.Fatalf("expected mod with LICENSE and png to install, got isMod=%v modID=%q err=%v", isMod, modID, err)
	}
	for _, rel := range []string{"LICENSE", filepath.Join("images", "egg-example.png")} {
		if _, err := os.Stat(filepath.Join(dest, "runtime", "mods", "kibo.eggmaster", rel)); err != nil {
			t.Fatalf("expected %s to exist after install: %v", rel, err)
		}
	}

	badZip := buildModZip(map[string][]byte{
		"kibo.bad/mod.ini":  []byte("[mod]\nid=kibo.bad\nentry=main.lua\n"),
		"kibo.bad/main.lua": []byte("return {}\n"),
		"kibo.bad/evil.exe": []byte("MZ"),
	})
	if _, _, err := installPetPluginLocalAuto(badZip, configRoot(), digest); err == nil {
		t.Fatalf("expected error when mod zip contains .exe")
	}
}

func TestUpdateEnabledModEntryPreservesComments(t *testing.T) {
	iniPath := filepath.Join(t.TempDir(), "enabled.ini")
	orig := "; header comment\r\n[mods]\r\nkogyoku.petbridge=1\r\n; keep me\r\nkibo.eggprobe=1\r\n"
	if err := os.WriteFile(iniPath, []byte(orig), 0600); err != nil {
		t.Fatal(err)
	}
	zero := "0"
	if err := updateEnabledModEntry(iniPath, "kibo.eggprobe", &zero); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(iniPath)
	if err != nil {
		t.Fatal(err)
	}
	wantZero := "; header comment\r\n[mods]\r\nkogyoku.petbridge=1\r\n; keep me\r\nkibo.eggprobe=0\r\n"
	if string(got) != wantZero {
		t.Fatalf("after zero: got %q, want %q", string(got), wantZero)
	}
	if err := updateEnabledModEntry(iniPath, "kibo.eggprobe", nil); err != nil {
		t.Fatal(err)
	}
	got, err = os.ReadFile(iniPath)
	if err != nil {
		t.Fatal(err)
	}
	wantRemoved := "; header comment\r\n[mods]\r\nkogyoku.petbridge=1\r\n; keep me\r\n"
	if string(got) != wantRemoved {
		t.Fatalf("after remove: got %q, want %q", string(got), wantRemoved)
	}
}

func TestResolvePetGameExecutableAndProxyJP(t *testing.T) {
	jpDir := t.TempDir()
	jpExe := filepath.Join(jpDir, petGameExecutableJP)
	if err := os.WriteFile(jpExe, []byte("jp"), 0600); err != nil {
		t.Fatal(err)
	}
	if got := resolvePetGameExecutable(jpDir); got != jpExe {
		t.Fatalf("resolvePetGameExecutable(jpDir) = %q, want %q", got, jpExe)
	}
	if got := petGameProxyNameForDir(jpDir); got != petGameProxyJPName {
		t.Fatalf("petGameProxyNameForDir(jpDir) = %q, want %q", got, petGameProxyJPName)
	}

	digest := strings.Repeat("a", 64)
	runtimeDir, err := petPluginRuntimeDir(digest)
	if err != nil {
		t.Fatal(err)
	}
	ini := "\xff\xfe"
	for _, r := range fmt.Sprintf("[Loader]\r\nLibrary=%s\r\n", filepath.Join(runtimeDir, petGameHostName)) {
		ini += string([]byte{byte(r), byte(r >> 8)})
	}
	if err := os.WriteFile(filepath.Join(jpDir, petGameBootstrapName), []byte(ini), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(jpDir, petGameProxyJPName), []byte("proxy"), 0600); err != nil {
		t.Fatal(err)
	}
	if state := petGameSideState(jpDir, digest); state != petGameSideOurs {
		t.Fatalf("petGameSideState(jpDir) = %q, want %q", state, petGameSideOurs)
	}
}

func TestCheckPetPluginUpdate(t *testing.T) {
	remoteJSON := `{"version":"0.1.2","url":"https://example.com/plugin.zip","sha256":"bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"}`
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(remoteJSON))
	}))
	defer srv.Close()

	// 1. 正常升版："" / 0.1.1 / 历史 0.1.1.1 -> 0.1.2
	for _, localVer := range []string{"", "0.1.1", "0.1.1.1"} {
		hasUpdate, latest, err := checkPetPluginUpdate(srv.Client(), srv.URL+"/release.json", localVer)
		if err != nil {
			t.Fatalf("checkPetPluginUpdate(%q) failed: %v", localVer, err)
		}
		if !hasUpdate || latest.Version != "0.1.2" {
			t.Fatalf("checkPetPluginUpdate(%q): got hasUpdate=%v latest=%+v, want update to 0.1.2", localVer, hasUpdate, latest)
		}
	}

	// 2. 同版本号（即使 sha256 不同）或本地版本更高，不应提示更新
	for _, localVer := range []string{"0.1.2", "0.1.3", "0.2.0"} {
		hasUpdate, _, err := checkPetPluginUpdate(srv.Client(), srv.URL+"/release.json", localVer)
		if err != nil {
			t.Fatalf("checkPetPluginUpdate(%q) failed: %v", localVer, err)
		}
		if hasUpdate {
			t.Fatalf("checkPetPluginUpdate(%q): expected no update against remote 0.1.2", localVer)
		}
	}

	// 3. 远端未携带 version 字段或版本号格式不合法时，不误报更新
	for _, body := range []string{
		`{"url":"https://example.com/plugin.zip","sha256":"bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"}`,
		`{"version":"0.1.2.0","url":"https://example.com/plugin.zip","sha256":"bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"}`,
		`{"version":"invalid","url":"https://example.com/plugin.zip","sha256":"bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"}`,
	} {
		remoteJSON = body
		hasUpdate, _, err := checkPetPluginUpdate(srv.Client(), srv.URL+"/release.json", "0.1.1")
		if err != nil {
			t.Fatalf("checkPetPluginUpdate(%s) failed: %v", body, err)
		}
		if hasUpdate {
			t.Fatalf("expected no update for remote payload %s", body)
		}
	}
}

func TestPetPluginAutoSyncSettings(t *testing.T) {
	t.Setenv("LOCALAPPDATA", t.TempDir())

	app := newNativeApp(buildInfo{Version: "0.5.3", Display: "0.5.3"}, false)
	if got := app.petPluginSyncIntervalSec(); got != 180 {
		t.Fatalf("default petPluginSyncIntervalSec() = %d, want 180", got)
	}

	app.settings.PetPluginSyncInterval = 30 // 低于新下限或非法值应回落到 180
	if got := app.petPluginSyncIntervalSec(); got != 180 {
		t.Fatalf("invalid interval fallback = %d, want 180", got)
	}

	app.savePetAutoSync(true)
	if !app.settings.PetPluginAutoSync || app.settings.PetPluginSyncInterval != 180 {
		t.Fatalf("savePetAutoSync(true) = (%v, %d), want (true, 180)", app.settings.PetPluginAutoSync, app.settings.PetPluginSyncInterval)
	}

	app.savePetSyncInterval(600)
	saved, err := (SettingsService{}).Load()
	if err != nil {
		t.Fatalf("SettingsService.Load failed: %v", err)
	}
	if !saved.PetPluginAutoSync || saved.PetPluginSyncInterval != 600 {
		t.Fatalf("persisted auto sync = (%v, %d), want (true, 600)", saved.PetPluginAutoSync, saved.PetPluginSyncInterval)
	}
	if got := app.petPluginSyncIntervalSec(); got != 600 {
		t.Fatalf("petPluginSyncIntervalSec() = %d, want 600", got)
	}
}

func TestWritePetPluginCachePreservesInventoryOnPetsOnlySync(t *testing.T) {
	t.Setenv("LOCALAPPDATA", t.TempDir())

	fullSnap := &petPluginSnapshot{
		PetsRaw:      json.RawMessage(`{"total_pets":1,"pets":[]}`),
		InventoryRaw: json.RawMessage(`{"items":[{"id":101,"count":5}]}`),
	}
	now := time.Now().UTC().Truncate(time.Second)
	if err := writePetPluginCache(fullSnap, now); err != nil {
		t.Fatalf("writePetPluginCache(full) failed: %v", err)
	}

	petsOnly := &petPluginSnapshot{
		PetsRaw: json.RawMessage(`{"total_pets":2,"pets":[]}`),
	}
	if err := writePetPluginCache(petsOnly, now.Add(time.Minute)); err != nil {
		t.Fatalf("writePetPluginCache(petsOnly) failed: %v", err)
	}

	cached, _, ok := readPetPluginCache()
	if !ok || cached == nil {
		t.Fatal("readPetPluginCache() returned not ok")
	}
	if string(cached.PetsRaw) != `{"total_pets":2,"pets":[]}` {
		t.Fatalf("PetsRaw = %s, want updated pets", cached.PetsRaw)
	}
	if string(cached.InventoryRaw) != `{"items":[{"id":101,"count":5}]}` {
		t.Fatalf("InventoryRaw = %s, want preserved inventory", cached.InventoryRaw)
	}
}

func TestWritePetPluginCacheMergesPartialStatus(t *testing.T) {
	t.Setenv("LOCALAPPDATA", t.TempDir())

	fullSnap := &petPluginSnapshot{
		PetsRaw:      json.RawMessage(`{"total_pets":1,"pets":[]}`),
		InventoryRaw: json.RawMessage(`{"items":[{"id":101,"count":5}],"stamina":{"current":100,"max":300,"droplet_expire_at":1799000000},"weekly":{"home_sell_income":9932111,"home_sell_limit":10000000},"currencies":{"home_coin":1000,"yuni":2000}}`),
	}
	now := time.Now().UTC().Truncate(time.Second)
	if err := writePetPluginCache(fullSnap, now); err != nil {
		t.Fatalf("writePetPluginCache(full) failed: %v", err)
	}

	statusOnly := &petPluginSnapshot{
		PartialInventory: true,
		InventoryRaw:     json.RawMessage(`{"partial_status":true,"stamina":{"current":120,"max":300,"droplet_expire_at":0},"weekly":{"home_sell_income":10000000,"home_sell_limit":10000000},"currencies":{"home_coin":1500,"yuni":2500}}`),
	}
	if err := writePetPluginCache(statusOnly, now.Add(time.Minute)); err != nil {
		t.Fatalf("writePetPluginCache(statusOnly) failed: %v", err)
	}

	cached, _, ok := readPetPluginCache()
	if !ok || cached == nil || cached.Inventory == nil || cached.Inventory.Weekly == nil || cached.Inventory.Stamina == nil || cached.Inventory.Currencies == nil {
		t.Fatalf("readPetPluginCache() invalid: ok=%v cached=%#v", ok, cached)
	}
	if string(cached.PetsRaw) != `{"total_pets":1,"pets":[]}` {
		t.Fatalf("PetsRaw lost: %s", cached.PetsRaw)
	}
	if len(cached.Inventory.Items) != 1 || cached.Inventory.Items[0].ID != 101 {
		t.Fatalf("Items lost after partial merge: %#v", cached.Inventory.Items)
	}
	if cached.Inventory.Weekly.HomeSellIncome != 10000000 {
		t.Fatalf("HomeSellIncome = %d, want 10000000", cached.Inventory.Weekly.HomeSellIncome)
	}
	if cached.Inventory.Stamina.Current != 120 || cached.Inventory.Stamina.DropletExpireAt != 1799000000 {
		t.Fatalf("Stamina = %#v, want current=120 & preserved droplet_expire_at", cached.Inventory.Stamina)
	}
	if cached.Inventory.Currencies.HomeCoin != 1500 || cached.Inventory.Currencies.Yuni != 2500 {
		t.Fatalf("Currencies = %#v, want home_coin=1500 yuni=2500", cached.Inventory.Currencies)
	}

	// 验证内存态合并与磁盘缓存使用同一份逻辑，且不会共享指针导致串改
	nebula := 2
	memBase := &nativeInventory{
		Stamina:    &nativeStamina{Current: 100, Max: 300, DropletExpireAt: 1799000000},
		Currencies: &nativeCurrencies{HomeCoin: 1000},
	}
	memPatch := &nativeInventory{
		Stamina:    &nativeStamina{Current: 120, Max: 300, DropletExpireAt: 0},
		Weekly:     &nativeWeekly{HomeSellIncome: 10000000, NebulaObtainCount: &nebula},
		Currencies: &nativeCurrencies{HomeCoin: 1500},
	}
	mergePartialInventory(memBase, memPatch)
	nebula = 99
	if memBase.Stamina.Current != 120 || memBase.Stamina.DropletExpireAt != 1799000000 {
		t.Fatalf("memBase.Stamina = %#v, want current=120 & preserved droplet_expire_at", memBase.Stamina)
	}
	if memBase.Weekly == nil || memBase.Weekly.NebulaObtainCount == nil || *memBase.Weekly.NebulaObtainCount != 2 {
		t.Fatalf("memBase.Weekly = %#v, want isolated NebulaObtainCount=2", memBase.Weekly)
	}
	if memBase.Currencies == nil || memBase.Currencies.HomeCoin != 1500 {
		t.Fatalf("memBase.Currencies = %#v, want HomeCoin=1500", memBase.Currencies)
	}
}

func TestPopoverLayoutPreservesReadyBoundsOnRebuild(t *testing.T) {
	app := newNativeApp(buildInfo{Version: "0.5.3", Display: "0.5.3"}, false)
	layout := app.popoverLayout("toolbar:pet-release")
	layout.px, layout.py, layout.shiftX, layout.shiftY, layout.scale, layout.ready = 240, 120, -10, -20, 0.5, true

	// 整页重建后 anchor 尚未布局（Bounds 为 0），不应把已就绪坐标重置到 (8, 8)。
	app.prepareAnchoredPopover(layout, ui.Element{}, 180, 200)
	if layout.px != 240 || layout.py != 120 || layout.scale != 0.5 {
		t.Fatalf("layout overwritten to (%v, %v, %v), want (240, 120, 0.5)", layout.px, layout.py, layout.scale)
	}
}

func TestCloudSyncSettingsPersistenceAndUI(t *testing.T) {
	t.Setenv("LOCALAPPDATA", t.TempDir())

	want := UserSettings{
		CloudSyncEnabled:    true,
		CloudSyncPassphrase: "K7M9-P4X2",
		CloudSyncEndpoint:   "",
	}
	if err := (SettingsService{}).Save(want); err != nil {
		t.Fatalf("SettingsService.Save failed: %v", err)
	}
	got, err := (SettingsService{}).Load()
	if err != nil {
		t.Fatalf("SettingsService.Load failed: %v", err)
	}
	if !got.CloudSyncEnabled || got.CloudSyncPassphrase != want.CloudSyncPassphrase || got.CloudSyncEndpoint != "" {
		t.Fatalf("loaded cloud sync settings mismatch: got=%+v want=%+v", got, want)
	}

	hasCloudTab := false
	hasPluginTab := false
	for _, tab := range settingsTabs {
		if tab.key == settingsPageCloudSync {
			hasCloudTab = true
		}
		if tab.key == settingsPagePlugins && tab.label == "插件" {
			hasPluginTab = true
		}
	}
	if hasCloudTab || !hasPluginTab {
		t.Fatalf("settingsTabs mismatch (cloud=%v plugin=%v): %+v", hasCloudTab, hasPluginTab, settingsTabs)
	}
	for _, item := range settingsSearchItems {
		if item.page == settingsPageCloudSync {
			t.Fatalf("settingsSearchItems should hide cloud sync entry: %+v", item)
		}
	}

	app := newNativeApp(buildInfo{Version: "0.5.5", Display: "0.5.5"}, false)
	app.settings = got
	app.inventory = &nativeInventory{PlayerUID: "14682748123"}
	tt := ui.NewTester(func() {
		ui.Dynamic(func() {
			_ = app.rev.Get()
			ui.Column().Children(func() {
				app.settingsCloudSyncPage()
			})
		})
	}, 960, 860)
	tt.Frame()

	for _, wantLabel := range []string{"该功能正处于开发阶段，暂不可用", "开启云同步", "UID: ***********", "显示 UID", "随机生成", "复制配对信息", "立即同步", "高级设置"} {
		if _, ok := tt.Find(wantLabel); !ok {
			t.Fatalf("settingsCloudSyncPage did not render %q", wantLabel)
		}
	}
	if _, ok := tt.Find("UID: 14682748123"); ok {
		t.Fatal("UID should be masked by default")
	}

	// 点击眼睛按钮后显示明文 UID，再次点击恢复脱敏
	if err := tt.Click("显示 UID"); err != nil {
		t.Fatalf("click 显示 UID failed: %v", err)
	}
	tt.Advance(200 * time.Millisecond)
	tt.Frame()
	if _, ok := tt.Find("UID: 14682748123"); !ok {
		t.Fatal("clicking 显示 UID did not reveal plaintext UID")
	}
	if err := tt.Click("隐藏 UID"); err != nil {
		t.Fatalf("click 隐藏 UID failed: %v", err)
	}
	tt.Advance(200 * time.Millisecond)
	tt.Frame()
	if _, ok := tt.Find("UID: ***********"); !ok {
		t.Fatal("clicking 隐藏 UID did not mask UID again")
	}
	if _, ok := tt.Find("自定义同步服务器"); ok {
		t.Fatal("advanced server setting should be collapsed by default")
	}

	// 展开高级设置后应显示自定义服务器与恢复默认按钮
	if err := tt.Click("高级设置"); err != nil {
		t.Fatalf("click 高级设置 failed: %v", err)
	}
	tt.Advance(200 * time.Millisecond)
	tt.Frame()
	if !app.cloudSyncAdvancedOpen {
		el, _ := tt.Find("高级设置")
		t.Fatalf("cloudSyncAdvancedOpen still false after click; el=%+v", el)
	}
	if _, ok := tt.Find("自定义同步服务器"); !ok {
		t.Fatal("expanding 高级设置 did not show 自定义同步服务器")
	}
	if _, ok := tt.Find("恢复默认"); !ok {
		t.Fatal("expanding 高级设置 did not show 恢复默认 button")
	}

	// 点击随机生成应更新并持久化新口令
	if err := tt.Click("随机生成"); err != nil {
		t.Fatalf("click 随机生成 failed: %v", err)
	}
	tt.Advance(200 * time.Millisecond)
	tt.Frame()
	if len(app.settings.CloudSyncPassphrase) != 9 || app.settings.CloudSyncPassphrase[4] != '-' {
		t.Fatalf("unexpected generated passphrase: %q", app.settings.CloudSyncPassphrase)
	}
}

func TestCloudSyncEdgeGuards(t *testing.T) {
	app := newNativeApp(buildInfo{Version: "0.5.5", Display: "0.5.5"}, false)
	app.settings = UserSettings{
		CloudSyncEnabled:    true,
		CloudSyncPassphrase: "K7M9-P4X2",
		CloudSyncEndpoint:   "",
	}

	// 上传进行中收到防抖触发的自动同步，应记为 pending 待当前请求结束后补发（空 Endpoint 允许回落官方节点）。
	app.cloudSyncBusy = true
	app.runCloudSync(false)
	if !app.cloudSyncPending {
		t.Fatal("expected cloudSyncPending=true when auto sync arrives while busy")
	}

	// 停止定时器（如关闭开关/退出）时应一并清掉 pending，避免尾随补发。
	app.stopCloudSyncTimer()
	if app.cloudSyncPending {
		t.Fatal("expected stopCloudSyncTimer to clear cloudSyncPending")
	}

	// 关闭开关后踩中已入队的自动同步回调，不应再置 pending 或触发推送。
	app.settings.CloudSyncEnabled = false
	app.cloudSyncBusy = true
	app.runCloudSync(false)
	if app.cloudSyncPending {
		t.Fatal("expected cloudSyncPending=false when cloud sync is disabled")
	}

	// 口令不足 6 位时，自动同步不应置 pending 或触发后台推送。
	app.settings.CloudSyncEnabled = true
	app.settings.CloudSyncPassphrase = "12345"
	app.cloudSyncBusy = true
	app.runCloudSync(false)
	if app.cloudSyncPending {
		t.Fatal("expected cloudSyncPending=false when passphrase is shorter than 6 runes")
	}
}
