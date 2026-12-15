package app

import (
	"testing"
	"time"

	"kogyokubox/internal/config"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

func widgetFixture() (*nativeApp, time.Time) {
	now := time.Date(2026, 12, 14, 16, 20, 0, 0, time.Local)
	a := newNativeApp(buildInfo{}, false)
	nebula, velvet := 2, 1
	a.inventory = &nativeInventory{
		Stamina: &nativeStamina{Current: 236, Max: 300, CollectedAt: now.Unix(), DropletExpireAt: now.Add(3*time.Hour + 25*time.Minute).Unix()},
		Items:   []nativeInventoryItem{{ID: 100010, Count: 2}, {ID: 100012, Count: 1}, {ID: 100000, Count: 9}},
		Weekly: &nativeWeekly{NebulaObtainCount: &nebula, VelvetObtainCount: &velvet, WeeklyBossRemain: 1,
			HomeSellValid: true, HomeSellIncome: 6351320, CrisisKey: 8, AbyssStar: 18, AbyssEndAt: now.Add(7 * 24 * time.Hour).Unix()},
		Currencies: &nativeCurrencies{RainbowCrystal: 14035, StarRainbow: 540, Yuni: 586092, HomeCoin: 10873702},
	}
	a.settings.RareKiboBaselines = map[string]config.RareKiboBaseline{
		rareKiboBaselineKey("", "500220"): {CycleID: totalRareKiboCycles(now), BaselineObtain: 1},
	}
	return a, now
}

func widgetModelAt(a *nativeApp, now time.Time) desktopWidgetModel {
	st, _ := a.currentStaminaState(now)
	return a.desktopWidgetModelAt(now, st)
}

func TestDesktopWidgetProjection(t *testing.T) {
	a, now := widgetFixture()
	m := widgetModelAt(a, now)
	if m.current != 236 || m.fullAt != "今天 22:44 回满" || m.countdown != "还需 6 小时 24 分" || m.droplets != 3 || m.expiry != "3小时25分钟后过期" {
		t.Fatalf("体力或临期水滴错误：%+v", m)
	}
	if len(m.currencies) != 0 || len(m.weekly) != 3 || !m.weekly[0].done || m.weekly[1].done || m.weekly[2].value != "剩 1/3" {
		t.Fatalf("默认模块错误：%+v", m)
	}
	if next := widgetModelAt(a, now.Add(6*time.Minute)); next.current != 237 || next.fullAt != m.fullAt || next.countdown == m.countdown {
		t.Fatalf("自然恢复后：%+v", next)
	}
	atExpiry := widgetModelAt(a, time.Unix(a.inventory.Stamina.DropletExpireAt, 0))
	if atExpiry.droplets != 0 || atExpiry.height() != m.height()-widgetGap-widgetDropletH {
		t.Fatalf("过期水滴不应占位：%+v", atExpiry)
	}
	a.settings.DesktopWidgetWeeklyItems = []string{"home_sell", "abyss", "crisis_key", "weekly_boss"}
	a.settings.DesktopWidgetShowCurrencies = boolPtr(true)
	a.settings.DesktopWidgetCurrencyItems = config.DesktopWidgetCurrencyOptions()
	all := widgetModelAt(a, now)
	if len(all.weekly) != 4 || all.weekly[0].value != "635.1万/1000万" || all.weekly[1].value != "18/21 · 剩7天" || all.weekly[2].value != "8/10" || len(all.currencies) != 4 || all.currencies[3].value != "10,873,702" {
		t.Fatalf("自定义周常、资产错误：%+v", all)
	}
	a.inventory.Weekly.HomeSellValid = false
	a.inventory.Weekly.WeeklyBossRemain = 0
	a.inventory.Weekly.AbyssStar = 21
	a.inventory.Weekly.CrisisKey = 0
	done := widgetModelAt(a, now)
	if len(done.weekly) != 3 || !done.weekly[0].done || !done.weekly[1].done || !done.weekly[2].done || all.height()-done.height() != widgetWeeklyH+widgetGridGap {
		t.Fatalf("无效出售数据应隐藏，另外三项应完成：%+v", done)
	}
}

func TestDesktopWidgetLayout(t *testing.T) {
	a, now := widgetFixture()
	empty := widgetModelAt(&nativeApp{}, now)
	a.desktopWidget = &desktopWidgetWindow{model: ui.NewSignalFunc(empty, sameDesktopWidget)}
	tt := ui.NewTester(a.desktopWidgetView, desktopWidgetW, float32(empty.height()))
	defer tt.Close()
	tt.Frame()
	if !tt.HasText("暂无同步快照，点击打开小玉") {
		t.Fatal("无快照应提示打开主窗口")
	}
	find := func(label string) ui.Rect {
		t.Helper()
		r, ok := tt.Find(label)
		if !ok || r.W <= 0 || r.H <= 0 {
			t.Fatalf("找不到 %s：%+v", label, r)
		}
		return r
	}
	for mask := range 16 {
		a.settings.DesktopWidgetShowDroplet = boolPtr(mask&1 != 0)
		a.settings.DesktopWidgetShowWeekly = boolPtr(mask&2 != 0)
		a.settings.DesktopWidgetShowCurrencies = boolPtr(mask&4 != 0)
		a.settings.DesktopWidgetWeeklyItems = nil
		a.settings.DesktopWidgetCurrencyItems = config.DesktopWidgetCurrencyOptions()
		a.dark = mask&8 != 0
		if a.dark {
			a.settings.DesktopWidgetWeeklyItems = []string{"nebula", "velvet", "weekly_boss", "abyss"}
		}
		m := widgetModelAt(a, now)
		a.desktopWidget.model.Set(m)
		tt.Resize(desktopWidgetW, float32(m.height()))
		tt.Frame()
		card := find("桌面小组件卡片")
		last := find("体力进度")
		if m.droplets > 0 {
			last = find(m.expiry)
		}
		for i, item := range m.weekly {
			r := find("周常-" + item.key)
			if i == 0 || len(m.weekly) == 4 && i == 2 {
				if r.Y < last.Y+last.H {
					t.Fatalf("周常行重叠：%v %v", last, r)
				}
			} else if r.X < last.X+last.W || r.Y != last.Y {
				t.Fatalf("周常列重叠或错行：%v %v", last, r)
			}
			last = r
		}
		for i, item := range m.currencies {
			r := find("资产-" + item.key)
			if i == 0 && r.Y < last.Y+last.H || i > 0 && (r.X < last.X+last.W || r.Y != last.Y) {
				t.Fatalf("资产行重叠或错行：%v %v", last, r)
			}
			last = r
		}
		bottom := float32(m.height()) - (last.Y + last.H)
		if bottom < widgetMargin+widgetPadding-1 || bottom > widgetMargin+widgetPadding+10 || card.W != desktopWidgetW-2*widgetMargin || card.H != float32(m.height()-2*widgetMargin) {
			t.Fatalf("组合 %d 裁剪或留白：卡片 %+v，末项 %+v，底部留白 %v", mask, card, last, bottom)
		}
	}
}

func TestDesktopWidgetControls(t *testing.T) {
	t.Setenv("LOCALAPPDATA", t.TempDir())
	a, now := widgetFixture()
	a.inventory.Stamina.Current = 300
	a.settings.DesktopWidgetEnabled = true
	m := widgetModelAt(a, now)
	a.desktopWidget = &desktopWidgetWindow{model: ui.NewSignalFunc(m, sameDesktopWidget)}
	tt := ui.NewTester(a.desktopWidgetView, desktopWidgetW, float32(m.height()))
	defer tt.Close()
	tt.Frame()
	header, _ := tt.Find("原初之流")
	if !tt.HasText("已回满") || !tt.DragRegionAt(header.Center()) {
		t.Fatal("满体力提示或拖动区域异常")
	}
	before := cloneRGBA(tt.Image())
	if err := tt.Hover("切换显示层级"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if sameImage(before, tt.Image()) {
		t.Fatal("悬停时没有显示按钮")
	}
	for _, label := range []string{"切换显示层级", "打开主界面", "关闭小组件"} {
		if _, ok := tt.Find(label); !ok {
			t.Fatalf("未找到小组件按钮 %q", label)
		}
	}
	if err := tt.Click("切换显示层级"); err != nil || !a.settings.DesktopWidgetPinTop {
		t.Fatalf("显示层级按钮未生效：%v", err)
	}
	if !tt.DragRegionAt(header.Center()) {
		t.Fatal("移除锁定后小组件不可拖动")
	}
	if err := tt.Click("关闭小组件"); err != nil || a.settings.DesktopWidgetEnabled {
		t.Fatalf("关闭小组件按钮未生效：%v", err)
	}
}

func TestDesktopWidgetPosition(t *testing.T) {
	displays := []mygo.Display{
		{WorkArea: mygo.Rectangle{X: -1440, Width: 1440, Height: 840}},
		{Primary: true, WorkArea: mygo.Rectangle{Y: 40, Width: 1920, Height: 1040}},
	}
	if x, y := desktopWidgetPosition(displays, nil, nil, 240); x != 1920-desktopWidgetW-18 || y != 58 {
		t.Fatalf("默认位置不是主屏右上角：%d,%d", x, y)
	}
	x, y := -1200, 700
	if ax, ay := desktopWidgetPosition(displays, &x, &y, 240); ax != x || ay != 600 {
		t.Fatalf("副屏底边夹紧错误：%d,%d", ax, ay)
	}
	if ax, ay := desktopWidgetPosition(displays[1:], &x, &y, 240); ax != 0 || ay != y {
		t.Fatalf("副屏拔掉后未回主屏：%d,%d", ax, ay)
	}
}
