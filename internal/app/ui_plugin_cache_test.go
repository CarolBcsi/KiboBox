package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// TestPetPluginCacheRoundTrip 覆盖快照缓存的写入与读回：小玉重启后靠它续上插件数据。
func TestPetPluginCacheRoundTrip(t *testing.T) {
	t.Setenv("LOCALAPPDATA", t.TempDir())

	raw := []byte(`{"total_pets":1,"pets":[{"guid":"p1","name":"测试"}]}`)
	pets, err := parseNativePetsRaw(raw)
	if err != nil {
		t.Fatal(err)
	}
	savedAt := time.Date(2026, 12, 9, 4, 30, 0, 0, time.Local)
	if err := writePetPluginCache(&petPluginSnapshot{Pets: pets, PetsRaw: raw}, savedAt); err != nil {
		t.Fatal(err)
	}

	got, at, ok := readPetPluginCache()
	if !ok {
		t.Fatal("缓存应当可读回")
	}
	if got.Pets == nil || got.Pets.TotalPets != 1 {
		t.Fatalf("快照内容不一致：%+v", got.Pets)
	}
	if !at.Equal(savedAt) {
		t.Fatalf("时间不一致：%v", at)
	}
}

func TestPetPluginCacheMissing(t *testing.T) {
	t.Setenv("LOCALAPPDATA", t.TempDir())
	if _, _, ok := readPetPluginCache(); ok {
		t.Fatal("没有缓存时不应返回数据")
	}
}

// TestLocalDataPrefersPluginCache 覆盖启动路径：插件启用时先用上次采集，而不是退回更旧的 JSON。
func TestLocalDataPrefersPluginCache(t *testing.T) {
	t.Setenv("LOCALAPPDATA", t.TempDir())

	raw := []byte(`{"total_pets":2,"pets":[{"guid":"a"},{"guid":"b"}]}`)
	pets, err := parseNativePetsRaw(raw)
	if err != nil {
		t.Fatal(err)
	}
	if err := writePetPluginCache(&petPluginSnapshot{Pets: pets, PetsRaw: raw}, time.Now()); err != nil {
		t.Fatal(err)
	}

	settings, err := (SettingsService{}).Load()
	if err != nil {
		t.Fatal(err)
	}
	settings.PetPluginEnabled = true
	if err := (SettingsService{}).Save(settings); err != nil {
		t.Fatal(err)
	}

	app := newNativeApp(buildInfo{}, false)
	app.loadLocalData()

	if !app.petPluginSnapshot {
		t.Fatal("启用插件且有缓存时应当标记为插件数据")
	}
	if app.pets == nil || len(app.pets.Pets) != 2 {
		t.Fatalf("应当使用缓存快照：%+v", app.pets)
	}
	if app.petPluginCachedAt == "" {
		t.Fatal("应当显示缓存时间")
	}
}

func TestDisabledOrUninstalledPluginKeepsSnapshot(t *testing.T) {
	t.Setenv("LOCALAPPDATA", t.TempDir())

	raw := []byte(`{"total_pets":1,"pets":[{"guid":"p1","name":"测试奇波"}]}`)
	pets, err := parseNativePetsRaw(raw)
	if err != nil {
		t.Fatal(err)
	}
	invRaw := []byte(`{"player_name":"夏川真凉","player_lv":57,"heroes":[{"id":"101010","level":80}]}`)
	inv, err := parseNativeInventoryRaw(invRaw)
	if err != nil {
		t.Fatal(err)
	}
	if err := writePetPluginCache(&petPluginSnapshot{Pets: pets, PetsRaw: raw, Inventory: inv, InventoryRaw: invRaw}, time.Now()); err != nil {
		t.Fatal(err)
	}

	app := newNativeApp(buildInfo{}, false)
	app.loadLocalData()
	if !app.petPluginSnapshot || app.pets == nil || len(app.pets.Pets) != 1 {
		t.Fatalf("停用/未安装插件时也应保留上次采集的快照：%+v", app.pets)
	}
	if app.inventory == nil || app.inventory.PlayerName != "夏川真凉" {
		t.Fatalf("停用/未安装插件时也应保留角色与背包快照：%+v", app.inventory)
	}

	// 模拟卸载插件：不应清空内存里已有的数据
	app.settings.PetPluginPackage = "abc"
	app.settings.PetPluginEnabled = true
	app.savePetPlugin("", false)
	if !app.petPluginSnapshot || app.pets == nil || len(app.pets.Pets) != 1 {
		t.Fatalf("卸载插件后不应急着清空当前快照：%+v", app.pets)
	}

	tt := ui.NewTester(func() {
		app.petSourceLine()
	}, 900, 60)
	tt.Frame()
	wantClosedText := "数据来源：数据同步插件（已关闭） · 同步时间：" + app.petPluginCachedAt
	if !tt.HasExactText(wantClosedText) {
		t.Fatalf("petSourceLine closed text mismatch, want %q", wantClosedText)
	}

	// 插件启用但采集模组关闭时，也应提示已关闭
	digest := strings.Repeat("a", 64)
	pkgDir, err := petPluginPackageDir(configRoot(), digest)
	if err != nil {
		t.Fatal(err)
	}
	modDir := filepath.Join(pkgDir, "runtime", "mods", "kogyoku.petbridge")
	if err := os.MkdirAll(modDir, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(modDir, "mod.ini"), []byte("[mod]\nid=kogyoku.petbridge\nname=奇波/家园数据采集\nenabled=true\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(pkgDir, "runtime", "enabled.ini"), []byte("[mods]\nkogyoku.petbridge=0\n"), 0600); err != nil {
		t.Fatal(err)
	}
	app.settings.PetPluginPackage = digest
	app.settings.PetPluginEnabled = true
	app.pluginModsReady = false
	app.invalidate()
	tt.Frame()
	if !tt.HasExactText(wantClosedText) {
		t.Fatalf("petSourceLine mod-disabled text mismatch, want %q", wantClosedText)
	}

	// 采集模组恢复开启后，应去掉已关闭提示
	app.setPetPluginModEnabled(digest, "kogyoku.petbridge", true)
	tt.Frame()
	wantOpenText := "数据来源：数据同步插件 · 同步时间：" + app.petPluginCachedAt
	if !tt.HasExactText(wantOpenText) {
		t.Fatalf("petSourceLine open text mismatch, want %q", wantOpenText)
	}

	topTester := ui.NewTester(func() {
		app.topBar()
	}, 1200, 60)
	topTester.Frame()
	if !topTester.HasExactText("夏川真凉") {
		t.Fatalf("topBar should render player account name without prefix")
	}
	if topTester.HasText("采集账户") {
		t.Fatalf("topBar should not render 采集账户 prefix")
	}
}
