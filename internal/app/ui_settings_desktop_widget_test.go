package app

import (
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func TestSettingsDesktopWidgetDefaults(t *testing.T) {
	t.Setenv("LOCALAPPDATA", t.TempDir())
	a := &nativeApp{}
	if a.desktopWidgetOpacity() != 86 || !a.desktopWidgetShowDroplet() || !a.desktopWidgetShowWeekly() || a.desktopWidgetShowCurrencies() {
		t.Fatal("缺省应为 86% 不透明度，显示水滴和周常，不显示资产")
	}
	a.settings.DesktopWidgetWeeklyItems = []string{"星云伊欧", "yuni"}
	a.settings.DesktopWidgetCurrencyItems = []string{}
	if !slices.Equal(a.desktopWidgetWeeklyItems(), []string{"nebula", "velvet", "weekly_boss"}) ||
		!slices.Equal(a.desktopWidgetCurrencyItems(), []string{"rainbow_crystal", "star_rainbow", "yuni"}) {
		t.Fatal("无有效选项时未回退到默认三项")
	}
}

func TestSettingsDesktopWidgetControls(t *testing.T) {
	t.Setenv("LOCALAPPDATA", t.TempDir())
	a := newNativeApp(buildInfo{}, false)
	a.settings.DataSyncNoticeShown = true
	x, y := 200, 50
	a.settings.DesktopWidgetX, a.settings.DesktopWidgetY = &x, &y
	a.openSettings()
	tt := ui.NewTester(a.view, 1260, 900)
	defer tt.Close()
	settle := func() {
		tt.Advance(450 * time.Millisecond)
		tt.Frame()
	}
	click := func(label string) {
		t.Helper()
		if err := tt.Click(label); err != nil {
			t.Fatalf("点击 %q：%v", label, err)
		}
		settle()
	}
	find := func(label string) ui.Rect {
		t.Helper()
		r, ok := tt.Find(label)
		if !ok || r.W <= 0 || r.H <= 0 || r.X < 0 || r.X+r.W > 1260 || r.Y < 0 || r.Y+r.H > 900 {
			t.Fatalf("控件 %q 未显示或超出窗口：%+v", label, r)
		}
		return r
	}
	tt.Frame()
	settle()
	click("设置分类 桌面小组件")
	find("必选")
	find("86%")
	click("切换桌面小组件")
	click("切换关闭到系统托盘")
	click("置顶悬浮")
	click("切换锁定位置")
	click("重置到默认位置")
	click("切换临期水滴倒计时")
	click("切换周常速览")
	click("切换持有资产")
	click("切换家园币")
	click("切换轮换深渊")
	tt.ClickAt(find("切换危机讨伐钥石").Center())
	if !slices.Equal(a.settings.DesktopWidgetWeeklyItems, []string{"nebula", "velvet", "weekly_boss", "abyss"}) {
		t.Fatalf("第 5 项不应改变已选周常：%v", a.settings.DesktopWidgetWeeklyItems)
	}
	click("切换星云伊欧")
	click("切换危机讨伐钥石")
	slider := find("调整卡片不透明度")
	start := ui.Point{X: slider.X + 2, Y: slider.Center().Y}
	end := ui.Point{X: slider.X + slider.W - 2, Y: start.Y}
	tt.PressButton(start, 0, 1)
	if a.desktopWidgetOpacity() != 65 {
		t.Fatalf("拖动起点未实时预览：%d", a.desktopWidgetOpacity())
	}
	tt.MoveTo(end)
	find("100%")
	tt.ReleaseButton(end, 0)
	saved, err := (SettingsService{}).Load()
	if err != nil {
		t.Fatal(err)
	}
	b := &nativeApp{settings: saved}
	if !saved.DesktopWidgetEnabled || !saved.CloseToTrayOnClose || !saved.DesktopWidgetLocked || !saved.DesktopWidgetPinTop || saved.DesktopWidgetX != nil || saved.DesktopWidgetY != nil || b.desktopWidgetOpacity() != 100 {
		t.Fatal("基础设置未正确保存")
	}
	if b.desktopWidgetShowDroplet() || b.desktopWidgetShowWeekly() || !b.desktopWidgetShowCurrencies() ||
		!slices.Equal(b.desktopWidgetWeeklyItems(), []string{"velvet", "weekly_boss", "abyss", "crisis_key"}) ||
		!slices.Equal(b.desktopWidgetCurrencyItems(), []string{"rainbow_crystal", "star_rainbow", "yuni", "home_coin"}) {
		t.Fatal("展示模块或选项未正确保存")
	}
}

func TestSettingsDesktopWidgetSearch(t *testing.T) {
	t.Setenv("LOCALAPPDATA", t.TempDir())
	a := newNativeApp(buildInfo{}, false)
	a.settings.DataSyncNoticeShown = true
	a.openSettings()
	tt := ui.NewTester(a.view, 1000, 680)
	defer tt.Close()
	tt.Frame()
	a.applyCurrentTheme(true)
	a.settingsQuery = "货币"
	a.invalidate()
	tt.Advance(450 * time.Millisecond)
	tt.Frame()
	if err := tt.Click("定位 持有资产"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(450 * time.Millisecond)
	tt.Frame()
	if a.settingsTab != settingsPageDesktopWidget || a.settingsSpotlight != "持有资产" {
		t.Fatal("搜索结果未定位到桌面小组件中的持有资产")
	}
	if _, ok := tt.Find("切换周常速览"); ok {
		t.Fatal("定位持有资产时不应展示无关设置")
	}
	for _, label := range []string{"切换持有资产", "切换秘虹晶", "切换星虹", "切换尤尼", "切换家园币"} {
		r, ok := tt.Find(label)
		if !ok || r.X < 0 || r.Y < 0 || r.X+r.W > 1000 || r.Y+r.H > 680 {
			t.Fatalf("最小窗口下控件 %q 未完整显示：%+v", label, r)
		}
	}
}
