package app

import (
	"strings"
	"testing"
	"time"

	"kogyokubox/assets"

	"github.com/egoist/mygo/ui"
)

func TestAssetsGzipFallback(t *testing.T) {
	for _, name := range []string{
		"data/catalog.json",
		"data/bwiki-flis.json",
		"data/homestead_data.json",
	} {
		if !assets.Exists(name) {
			t.Fatalf("assets.Exists(%q) = false, want true", name)
		}
		raw, err := assets.ReadFile(name)
		if err != nil || len(raw) < 100 || raw[0] != '{' {
			t.Fatalf("assets.ReadFile(%q) failed: len=%d err=%v", name, len(raw), err)
		}
	}
}

func TestThumbCacheAsyncDecode(t *testing.T) {
	cache := newThumbCache(8 * 1024 * 1024)
	ready := make(chan struct{}, 1)
	cache.enableAsync(func() {
		select {
		case ready <- struct{}{}:
		default:
		}
	})

	path := "data/art/500609.webp"
	if bmp := cache.bitmap(path, 64); bmp != nil {
		t.Fatalf("first async bitmap call should return nil placeholder, got %v", bmp)
	}
	select {
	case <-ready:
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for async thumb decode callback")
	}
	if bmp := cache.bitmap(path, 64); bmp == nil {
		t.Fatal("expected cached bitmap after async decode ready")
	}
}

func TestNextStaminaWakeDelay(t *testing.T) {
	if got := nextStaminaWakeDelay(true, staminaViewState{IsFull: true}, true); got != time.Second {
		t.Fatalf("open popover delay = %v, want 1s", got)
	}
	if got := nextStaminaWakeDelay(false, staminaViewState{IsFull: true}, true); got != 30*time.Second {
		t.Fatalf("closed full delay = %v, want 30s", got)
	}
	if got := nextStaminaWakeDelay(false, staminaViewState{NextRecoverIn: 12 * time.Second}, true); got < 12*time.Second || got > 13*time.Second {
		t.Fatalf("closed next-recover 12s delay = %v, want ~12.15s", got)
	}
	if got := nextStaminaWakeDelay(false, staminaViewState{NextRecoverIn: 5 * time.Minute}, true); got != 60*time.Second {
		t.Fatalf("closed long next-recover delay = %v, want 60s cap", got)
	}
}

func TestStaminaMinuteBoundary(t *testing.T) {
	for _, test := range []struct {
		full time.Duration
		want time.Duration
	}{
		{60*time.Second + 500*time.Millisecond, 500 * time.Millisecond},
		{60 * time.Second, time.Minute},
		{120 * time.Second, time.Minute},
	} {
		if got := staminaMinuteBoundary(test.full); got != test.want {
			t.Errorf("staminaMinuteBoundary(%v) = %v, want %v", test.full, got, test.want)
		}
	}
}

func TestGlobalShortcutsAndRefreshTooltip(t *testing.T) {
	app := newNativeApp(buildInfo{Version: "0.5.3", Display: "0.5.3"}, false)
	app.loadLocalData()
	tt := ui.NewTester(app.view, 1260, 900)
	app.setPage(nativePageStorage)
	tt.Frame()

	// Ctrl+K 应触发当前页搜索框重聚焦标记
	tt.Key(ui.Cmd, ui.KeyK)
	tt.Frame()
	if app.searchRefocus != "搜索库存物品" {
		t.Fatalf("Ctrl+K searchRefocus = %q, want 搜索库存物品", app.searchRefocus)
	}

	// Esc 应关闭顶栏周常浮层
	app.weeklyOpen.Set(true)
	tt.Frame()
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if app.weeklyOpen.Peek() {
		t.Fatal("Escape did not close weekly popover")
	}

	// 顶栏刷新按钮 tooltip 包含快捷键与同步摘要
	app.petAutoSyncLastAt = time.Date(2026, 12, 13, 16, 5, 30, 0, time.Local)
	app.petAutoSyncLastMode = "轻量无变化"
	app.settings.PetPluginEnabled = true
	app.settings.PetPluginAutoSync = true
	app.settings.PetPluginSyncInterval = 180
	tip := app.refreshButtonTooltip()
	for _, want := range []string{"Ctrl+R", "16:05:30", "轻量无变化", "每 3 分钟"} {
		if !strings.Contains(tip, want) {
			t.Fatalf("refreshButtonTooltip() = %q, missing %q", tip, want)
		}
	}

	// 自定义快捷键：改为 Ctrl+F 聚焦搜索、F5 刷新数据，应即时生效并同步到 tooltip
	t.Setenv("LOCALAPPDATA", t.TempDir())
	app.setSearchShortcut(ui.KeyShortcut{Mods: ui.Cmd, Key: ui.KeyF})
	app.setRefreshShortcut(ui.KeyShortcut{Key: ui.KeyF5})
	tt.Frame()
	app.searchRefocus = ""
	tt.Key(ui.Cmd, ui.KeyF)
	tt.Frame()
	if app.searchRefocus != "搜索库存物品" {
		t.Fatalf("custom Ctrl+F searchRefocus = %q, want 搜索库存物品", app.searchRefocus)
	}
	if tip2 := app.refreshButtonTooltip(); !strings.Contains(tip2, "F5") {
		t.Fatalf("custom refreshButtonTooltip() = %q, want F5", tip2)
	}

	// 恢复默认后回到 Ctrl+K / Ctrl+R
	app.resetAppShortcuts()
	if got := app.searchShortcut().Accelerator(); got != defaultSearchShortcut().Accelerator() {
		t.Fatalf("reset search shortcut = %q, want default", got)
	}
	if got := app.refreshShortcut().Accelerator(); got != defaultRefreshShortcut().Accelerator() {
		t.Fatalf("reset refresh shortcut = %q, want default", got)
	}
}
