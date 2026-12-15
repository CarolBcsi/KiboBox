package config

import (
	"bytes"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"testing"
)

func TestDesktopWidgetLegacySettings(t *testing.T) {
	t.Setenv("LOCALAPPDATA", t.TempDir())
	service := SettingsService{}
	if err := service.Save(UserSettings{Theme: "dark"}); err != nil {
		t.Fatal(err)
	}
	path, err := settingsPath()
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(raw, []byte("desktopWidget")) {
		t.Fatal("未设置的小组件字段不应写入配置")
	}
	cfg, err := service.Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Theme != "dark" || cfg.DesktopWidgetEnabled || cfg.DesktopWidgetLocked || cfg.DesktopWidgetPinTop || cfg.DesktopWidgetX != nil || cfg.DesktopWidgetY != nil || cfg.CloseToTrayOnClose {
		t.Fatal("旧配置应保留主题，且未启用小组件或指定位置")
	}
	for value, want := range map[int]int{0: 86, -1: 65, 1: 65, 65: 65, 67: 67, 100: 100, 101: 100} {
		if got := DesktopWidgetOpacity(value); got != want {
			t.Errorf("不透明度 %d 得到 %d，期望 %d", value, got, want)
		}
	}
	if got := DesktopWidgetItems(cfg.DesktopWidgetWeeklyItems, DesktopWidgetWeeklyOptions()); !slices.Equal(got, []string{"nebula", "velvet", "weekly_boss"}) {
		t.Errorf("默认周常：%v", got)
	}
	if got := DesktopWidgetItems(cfg.DesktopWidgetCurrencyItems, DesktopWidgetCurrencyOptions()); !slices.Equal(got, []string{"rainbow_crystal", "star_rainbow", "yuni"}) {
		t.Errorf("默认资产：%v", got)
	}
}

func TestDesktopWidgetSettingsRoundTrip(t *testing.T) {
	t.Setenv("LOCALAPPDATA", t.TempDir())
	service := SettingsService{}
	cfg, err := service.Load()
	if err != nil {
		t.Fatal(err)
	}
	x, y, on, off := -900, 0, true, false
	cfg.DesktopWidgetEnabled, cfg.DesktopWidgetLocked, cfg.DesktopWidgetPinTop = true, true, true
	cfg.CloseToTrayOnClose = true
	cfg.DesktopWidgetX, cfg.DesktopWidgetY = &x, &y
	cfg.DesktopWidgetShowDroplet, cfg.DesktopWidgetShowWeekly, cfg.DesktopWidgetShowCurrencies = &off, &off, &on
	cfg.DesktopWidgetOpacity = 77
	cfg.DesktopWidgetWeeklyItems = []string{"abyss", "velvet", "home_sell", "crisis_key"}
	cfg.DesktopWidgetCurrencyItems = []string{"home_coin", "yuni"}
	if err := service.Save(cfg); err != nil {
		t.Fatal(err)
	}
	got, err := service.Load()
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, cfg) {
		t.Fatal("小组件设置重读后与保存值不同")
	}
}

func TestDesktopWidgetInvalidSettings(t *testing.T) {
	t.Setenv("LOCALAPPDATA", t.TempDir())
	path, err := settingsPath()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(`{
		"desktopWidgetOpacity":101,
		"desktopWidgetWeeklyItems":["abyss","abyss","home_coin","velvet","unknown","home_sell","crisis_key","weekly_boss"],
		"desktopWidgetCurrencyItems":["nebula", "unknown"]
	}`), 0600); err != nil {
		t.Fatal(err)
	}
	cfg, err := (SettingsService{}).Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.DesktopWidgetOpacity != 100 || !slices.Equal(cfg.DesktopWidgetWeeklyItems, []string{"abyss", "velvet", "home_sell", "crisis_key"}) || !slices.Equal(cfg.DesktopWidgetCurrencyItems, []string{"rainbow_crystal", "star_rainbow", "yuni"}) {
		t.Fatalf("配置未正确清理：%d，%v，%v", cfg.DesktopWidgetOpacity, cfg.DesktopWidgetWeeklyItems, cfg.DesktopWidgetCurrencyItems)
	}
}
