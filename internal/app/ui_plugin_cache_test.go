package app

import (
	"fmt"
	"net"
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

func TestPetAutoSyncDueAndScope(t *testing.T) {
	t.Setenv("LOCALAPPDATA", t.TempDir())

	app := newNativeApp(buildInfo{}, false)
	app.settings.PetPluginEnabled = true
	app.settings.PetPluginAutoSync = true
	app.settings.PetPluginSyncInterval = 180
	app.pets = &nativePetExport{}
	app.inventory = &nativeInventory{}

	now := time.Date(2026, 12, 16, 14, 50, 0, 0, time.Local)
	if !app.petAutoSyncDue(now) {
		t.Fatalf("首次未同步时应允许触发自动同步")
	}

	app.petAutoSyncLastAt = now.Add(-10 * time.Second)
	if app.petAutoSyncDue(now) {
		t.Fatalf("刚完成同步 10 秒内不应再被自动同步撞车")
	}

	app.petAutoSyncLastAt = now.Add(-179 * time.Second)
	if !app.petAutoSyncDue(now) {
		t.Fatalf("接近周期末（含 2s 容差）应允许触发自动同步")
	}

	// 5 分钟档位：第 10 分钟即使因为同步耗时只过了 9m50s，也应按全量同步
	app.settings.PetPluginSyncInterval = 300
	app.petAutoSyncLastFull = now.Add(-5 * time.Minute)
	if got := app.nextPetAutoSyncScope(now); got != "pets" {
		t.Fatalf("5 分钟时应走轻量同步, got %q", got)
	}
	app.petAutoSyncLastFull = now.Add(-9*time.Minute - 50*time.Second)
	if got := app.nextPetAutoSyncScope(now); got != "full" {
		t.Fatalf("接近 10 分钟时应触发全量同步, got %q", got)
	}

	// 10 分钟档位：每次自动同步都应走 full，不因耗时抖动掉成 pets
	app.settings.PetPluginSyncInterval = 600
	app.petAutoSyncLastFull = now.Add(-9*time.Minute - 40*time.Second)
	if got := app.nextPetAutoSyncScope(now); got != "full" {
		t.Fatalf("10 分钟同步间隔应始终走 full, got %q", got)
	}

	// Unchanged 分支行为：连线/启动全量校验应刷新 lastFull；轻量无变化不应刷新 lastFull
	oldFull := now.Add(-8 * time.Minute)
	app.petAutoSyncLastFull = oldFull
	app.markPetPluginUnchanged("轻量无变化", false)
	if !app.petAutoSyncLastFull.Equal(oldFull) {
		t.Fatalf("轻量无变化不应刷新 petAutoSyncLastFull")
	}
	if app.petAutoSyncLastAt.IsZero() {
		t.Fatalf("轻量无变化应更新 petAutoSyncLastAt")
	}

	app.markPetPluginUnchanged("连线同步", true)
	if !app.petAutoSyncLastFull.After(oldFull) {
		t.Fatalf("连线同步无变化时也应刷新 petAutoSyncLastFull")
	}
	if app.petAutoSyncLastMode != "连线同步" {
		t.Fatalf("petAutoSyncLastMode = %q, want 连线同步", app.petAutoSyncLastMode)
	}
}

func TestPetSyncSkippedWhenPetBridgeModDisabled(t *testing.T) {
	t.Setenv("LOCALAPPDATA", t.TempDir())

	digest := strings.Repeat("b", 64)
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
	if err := os.WriteFile(filepath.Join(pkgDir, "runtime", "enabled.ini"), []byte("[mods]\nkogyoku.petbridge=1\n"), 0600); err != nil {
		t.Fatal(err)
	}

	app := newNativeApp(buildInfo{}, false)
	app.settings.PetPluginPackage = digest
	app.settings.PetPluginEnabled = true
	app.settings.PetPluginAutoSync = true
	app.petBridgeReady = true
	app.petSyncedGamePID = 12345

	// 关闭采集模组（总开关保持开启）
	app.setPetPluginModEnabled(digest, "kogyoku.petbridge", false)
	if app.petBridgeSyncEnabled() {
		t.Fatalf("关闭 kogyoku.petbridge 后 petBridgeSyncEnabled 应为 false")
	}
	if app.petSyncedGamePID != 0 {
		t.Fatalf("关闭 kogyoku.petbridge 后应重置 petSyncedGamePID，got %d", app.petSyncedGamePID)
	}

	app.triggerPetAutoSync()
	if app.petAutoSyncBusy {
		t.Fatalf("采集模组关闭时不应触发自动同步")
	}
	app.refreshData()
	if app.petPluginRefreshing {
		t.Fatalf("采集模组关闭时手动刷新不应触发插件采集请求")
	}
}

func TestPetBridgeAvailableRecoversAndDisableResetsGamePID(t *testing.T) {
	t.Setenv("LOCALAPPDATA", t.TempDir())

	app := newNativeApp(buildInfo{}, false)
	app.settings.PetPluginPackage = strings.Repeat("c", 64)
	app.settings.PetPluginEnabled = true
	app.petSyncedGamePID = 27680

	if app.petBridgeAvailable() {
		t.Fatalf("无 runtime.json 时 petBridgeAvailable 应为 false")
	}

	// 启动一个本地临时监听器模拟同步桥端口已就绪，但初始 awaitPetBridgeReady 曾超时
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	port := ln.Addr().(*net.TCPAddr).Port
	cfgPath, err := petRuntimeConfigPath()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(cfgPath), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(cfgPath, []byte(fmt.Sprintf(`{"port":%d,"token":"%s"}`, port, strings.Repeat("d", 64))), 0600); err != nil {
		t.Fatal(err)
	}

	if !app.petBridgeAvailable() {
		t.Fatalf("本地端口已监听时 petBridgeAvailable 应自愈返回 true")
	}
	if !app.petBridgeExternal {
		t.Fatalf("自愈后应标记 petBridgeExternal=true")
	}

	// 关闭插件总开关应清零 petSyncedGamePID，保证重新开启时能再次触发首次连线同步
	app.savePetPlugin(app.settings.PetPluginPackage, false)
	if app.petSyncedGamePID != 0 {
		t.Fatalf("关闭插件总开关后应清零 petSyncedGamePID, got %d", app.petSyncedGamePID)
	}
}
