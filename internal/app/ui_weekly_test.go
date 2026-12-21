package app

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func TestWeeklyHelpers(t *testing.T) {
	if got := formatIntWithCommas(7941091); got != "7,941,091" {
		t.Fatalf("formatIntWithCommas(7941091) = %q", got)
	}
	if got := formatIntWithCommas(10000000); got != "10,000,000" {
		t.Fatalf("formatIntWithCommas(10000000) = %q", got)
	}
	if got := formatIntWithCommas(512); got != "512" {
		t.Fatalf("formatIntWithCommas(512) = %q", got)
	}

	// 周六 22:30 -> 下一个刷新为下周一 04:00
	sat := time.Date(2026, 12, 12, 22, 30, 0, 0, time.Local)
	nextMon := nextRareKiboRefresh(sat)
	if nextMon.Weekday() != time.Monday || nextMon.Hour() != 4 || nextMon.Day() != 14 {
		t.Fatalf("nextRareKiboRefresh(sat) = %v, want Mon Dec 14 04:00", nextMon)
	}

	// 周一 03:59 -> 当天周一 04:00
	monEarly := time.Date(2026, 12, 14, 3, 59, 0, 0, time.Local)
	sameMon := nextRareKiboRefresh(monEarly)
	if sameMon.Weekday() != time.Monday || sameMon.Day() != 14 || sameMon.Hour() != 4 {
		t.Fatalf("nextRareKiboRefresh(mon 03:59) = %v, want Mon Dec 14 04:00", sameMon)
	}

	// 周一 04:01 -> 周四 04:00
	monAfter := time.Date(2026, 12, 14, 4, 1, 0, 0, time.Local)
	nextThu := nextRareKiboRefresh(monAfter)
	if nextThu.Weekday() != time.Thursday || nextThu.Day() != 17 || nextThu.Hour() != 4 {
		t.Fatalf("nextRareKiboRefresh(mon 04:01) = %v, want Thu Dec 17 04:00", nextThu)
	}

	// 开服以来累计轮数校验（2026-11-26 04:00 起算）
	for _, tc := range []struct {
		t    time.Time
		want int
	}{
		{time.Date(2026, 11, 26, 10, 0, 0, 0, time.Local), 1},
		{time.Date(2026, 11, 30, 3, 59, 0, 0, time.Local), 1},
		{time.Date(2026, 11, 30, 4, 0, 0, 0, time.Local), 2},
		{time.Date(2026, 12, 12, 23, 23, 0, 0, time.Local), 5},
		{time.Date(2026, 12, 14, 4, 0, 0, 0, time.Local), 6},
	} {
		if got := totalRareKiboCycles(tc.t); got != tc.want {
			t.Fatalf("totalRareKiboCycles(%v) = %d, want %d", tc.t, got, tc.want)
		}
	}

	// 官方周期键校验（UTC+8，对齐游戏 MapStore.BuildMythicalPetExploreTipCycleKey）
	for _, tc := range []struct {
		t    time.Time
		want string
	}{
		{time.Date(2026, 12, 20, 23, 0, 0, 0, rareKiboServerLoc), "20261217"},
		{time.Date(2026, 12, 21, 3, 59, 0, 0, rareKiboServerLoc), "20261217"},
		{time.Date(2026, 12, 21, 4, 0, 0, 0, rareKiboServerLoc), "20261221"},
		{time.Date(2026, 12, 21, 19, 48, 0, 0, rareKiboServerLoc), "20261221"},
		{time.Date(2026, 12, 24, 3, 59, 0, 0, rareKiboServerLoc), "20261221"},
		{time.Date(2026, 12, 24, 4, 0, 0, 0, rareKiboServerLoc), "20261224"},
	} {
		if got := currentRareKiboCycleKey(tc.t); got != tc.want {
			t.Fatalf("currentRareKiboCycleKey(%v) = %q, want %q", tc.t, got, tc.want)
		}
	}

	app := newNativeApp(buildInfo{}, false)
	t.Setenv("LOCALAPPDATA", t.TempDir())

	// 1. 新版官方 MapStore 权威数据源：哪怕 obtainCount >= cycles 或上周抓过，只要 cycle != 当前周期就仍是可星结；
	//    一旦 cycle == 当前周期就立即判已星结；跨过下一次周一/周四 04:00 自动离线翻回可星结。
	c9 := 9
	mon21 := time.Date(2026, 12, 21, 19, 48, 0, 0, rareKiboServerLoc)
	thu24 := time.Date(2026, 12, 24, 4, 1, 0, 0, rareKiboServerLoc)
	wkOfficial := &nativeWeekly{
		MythicalReady:          true,
		NebulaObtainCount:      &c9,
		VelvetObtainCount:      &c9,
		NebulaMythicalUnlocked: true,
		NebulaMythicalCycle:    "20261221",
		NebulaMythicalCanShow:  false,
		VelvetMythicalUnlocked: true,
		VelvetMythicalCycle:    "20261217",
		VelvetMythicalCanShow:  true,
		CollectedAt:            mon21.Unix(),
	}
	if rem, ok := app.rareKiboRemain(wkOfficial, "500220", &c9, mon21); !ok || rem != 0 {
		t.Fatalf("official nebula processed this cycle = (%d, %v), want (0, true)", rem, ok)
	}
	if rem, ok := app.rareKiboRemain(wkOfficial, "500313", &c9, mon21); !ok || rem != 1 {
		t.Fatalf("official velvet old cycle (even with obtainCount=9) = (%d, %v), want (1, true)", rem, ok)
	}
	// 离线跨过周四 04:00 后，星云伊欧也应自动翻回可星结
	if rem, ok := app.rareKiboRemain(wkOfficial, "500220", &c9, thu24); !ok || rem != 1 {
		t.Fatalf("official nebula after Thu 04:00 reset = (%d, %v), want (1, true)", rem, ok)
	}

	// 2. 老版插件快照回退：去掉 cur >= cycles 误判与跨轮把上一轮晚抓误算成本轮的缺陷。
	c2, c3, c8 := 2, 3, 8
	dec09 := time.Date(2026, 12, 9, 18, 0, 0, 0, rareKiboServerLoc) // 第 4 轮
	dec12 := time.Date(2026, 12, 12, 23, 23, 0, 0, rareKiboServerLoc) // 第 5 轮
	dec14 := time.Date(2026, 12, 14, 4, 5, 0, 0, rareKiboServerLoc)   // 第 6 轮
	app.inventory = &nativeInventory{
		PlayerName: "测试账号",
		Weekly:     &nativeWeekly{NebulaObtainCount: &c2, CollectedAt: dec09.Unix()},
	}
	app.syncRareKiboBaselines(dec09)
	// 本轮内从 2 增到 3 -> 应识别为已星结
	app.inventory.Weekly.NebulaObtainCount = &c3
	app.syncRareKiboBaselines(dec09.Add(time.Hour))
	if rem, ok := app.rareKiboRemain(app.inventory.Weekly, "500220", &c3, dec09.Add(time.Hour)); !ok || rem != 0 {
		t.Fatalf("legacy same-cycle increment = (%d, %v), want (0, true)", rem, ok)
	}
	// 跨轮进入第 5 轮时即便期间由 3 变 8（如上一轮抓完未同步或孵蛋多拿），也不再误判为本轮已星结
	app.inventory.Weekly = &nativeWeekly{NebulaObtainCount: &c8, CollectedAt: dec12.Unix()}
	app.syncRareKiboBaselines(dec12)
	if rem, ok := app.rareKiboRemain(app.inventory.Weekly, "500220", &c8, dec12); !ok || rem != 1 {
		t.Fatalf("legacy cross-cycle reset with high obtainCount = (%d, %v), want (1, true)", rem, ok)
	}
	// 到第 6 轮（周一 04:00 后）保持可星结
	app.syncRareKiboBaselines(dec14)
	if rem, ok := app.rareKiboRemain(app.inventory.Weekly, "500220", &c8, dec14); !ok || rem != 1 {
		t.Fatalf("legacy cycle 6 reset = (%d, %v), want (1, true)", rem, ok)
	}
}

func TestTopPlayerNameBadgeAndWeeklyPopover(t *testing.T) {
	t.Setenv("LOCALAPPDATA", t.TempDir())
	app := newNativeApp(buildInfo{}, false)
	now := time.Date(2026, 12, 12, 23, 23, 0, 0, time.Local)
	nebulaCnt, velvetCnt := 5, 4
	app.loadLocalData()
	app.inventory = &nativeInventory{
		PlayerName: "夏川真凉",
		PlayerLV:   58,
		HomeLV:     75,
		Stamina: &nativeStamina{
			Current:         95,
			Max:             300,
			RecoverElapsed:  120,
			RecoverInterval: 360,
			CollectedAt:     now.Unix(),
		},
		Weekly: &nativeWeekly{
			HomeSellIncome:    6351320,
			HomeSellLimit:     10000000,
			HomeSellValid:     true,
			WeeklyBossRemain:  1,
			WeeklyBossMax:     3,
			ResonanceCrystal:  1,
			CrisisKey:         2,
			CrisisBrightKey:   0,
			AbyssStartAt:       now.Add(-5 * 24 * time.Hour).Unix(),
			AbyssEndAt:         now.Add(9*24*time.Hour + 5*time.Hour).Unix(),
			AbyssStar:          9,
			AbyssStarMax:       21,
			NebulaObtainCount: &nebulaCnt,
			VelvetObtainCount: &velvetCnt,
			CollectedAt:       now.Unix(),
		},
		Currencies: &nativeCurrencies{
			HomeCoin:       10873702,
			Yuni:           586092,
			RainbowCrystal: 14035,
			StarRainbow:    540,
			CollectedAt:    now.Unix(),
		},
		Items: []nativeInventoryItem{
			{ID: 501001, Count: 14},
			{ID: 501002, Count: 40},
		},
	}

	tt := ui.NewTester(app.view, 1280, 720)
	tt.Frame()

	playerRect, ok := tt.Find("player-name-badge")
	if !ok {
		t.Fatal("player-name-badge not found")
	}
	staminaRect, ok := tt.Find("原初之流")
	if !ok {
		t.Fatal("stamina badge not found")
	}
	groupLeft := playerRect.X
	if staminaRect.X < groupLeft {
		groupLeft = staminaRect.X
	}
	groupRight := staminaRect.X + staminaRect.W
	if playerRect.X+playerRect.W > groupRight {
		groupRight = playerRect.X + playerRect.W
	}

	tt.Click("player-name-badge")
	tt.Frame()
	if _, ok := tt.Find("weekly-popover"); !ok {
		t.Fatal("weekly-popover did not open after clicking player-name-badge")
	}
	for _, want := range []string{
		"周常进度",
		"星识 Lv.58 · 家园 Lv.75",
		"6,351,320 / 10,000,000",
		"3,648,680",
		"周一 00:00 刷新",
		"周本剩余领奖次数",
		"周常前用掉",
		"1/3",
		"幻域兽每周星结",
		"未星结",
		"危机讨伐 · 晶钥石",
		"2/10",
		"异辉晶钥石",
		"0/5",
		"轮换深渊周期",
		"9/21 星",
		"稀有奇波刷新",
		"星云伊欧",
		"绒心布里尼",
	} {
		if !tt.HasText(want) {
			t.Fatalf("weekly popover missing text %q", want)
		}
	}

	tt.Advance(900 * time.Millisecond)
	tt.Frame()
	popRect, ok := tt.Find("weekly-popover")
	if !ok {
		t.Fatal("weekly-popover missing after animation")
	}
	diff := (popRect.X + popRect.W/2) - (groupLeft+groupRight)/2
	if diff < 0 {
		diff = -diff
	}
	if diff > 1.5 {
		t.Fatalf("weekly popover center = %.2f, want %.2f", popRect.X+popRect.W/2, (groupLeft+groupRight)/2)
	}

	// 点击空白处收起
	tt.ClickAt(ui.Point{X: 20, Y: 20})
	tt.Frame()
	if app.weeklyOpen.Peek() {
		t.Fatal("clicking outside should close weekly popover")
	}

	// 再次打开并切换到“持有资产”标签，应展示货币与忆痕数量，切回“周常进度”后点击“星云伊欧”跳转图鉴。
	tt.Click("player-name-badge")
	tt.Frame()
	tt.Advance(900 * time.Millisecond)
	tt.Frame()
	tt.Click("weekly-tab-assets")
	tt.Frame()
	for _, want := range []string{
		"星石与忆痕",
		"限定角色约 105 抽",
		"秘虹晶（约 87 抽）",
		"14,035",
		"星虹",
		"540",
		"璀璨忆痕",
		"限定角色",
		"14",
		"析光忆痕",
		"限定武器",
		"40",
		"纯粹忆痕",
		"常驻",
		"货币储备",
		"尤尼",
		"586,092",
		"家园币（闪亮的硬币）",
		"10,873,702",
	} {
		if !tt.HasText(want) {
			t.Fatalf("assets tab missing text %q", want)
		}
	}
	tt.Advance(500 * time.Millisecond)
	tt.Frame()
	if r, ok := tt.Find("weekly-tab-weekly"); !ok || r.W == 0 {
		t.Fatalf("weekly-tab-weekly find ok=%v rect=%+v", ok, r)
	}
	tt.Click("weekly-tab-weekly")
	tt.Frame()
	tt.Advance(100 * time.Millisecond)
	tt.Frame()
	if got := app.weeklyTab.Peek(); got != "weekly" {
		t.Fatalf("weeklyTab after switch back = %q, want weekly", got)
	}
	if r, ok := tt.Find("rare-kibo-500220"); !ok || r.W == 0 || r.H == 0 {
		t.Fatalf("rare-kibo-500220 find ok=%v rect=%+v", ok, r)
	}
	tt.Click("rare-kibo-500220")
	tt.Frame()
	if app.weeklyOpen.Peek() {
		t.Fatal("clicking rare kibo should close weekly popover")
	}
	if app.page.Peek() != nativePageCatalog {
		t.Fatalf("page = %v, want nativePageCatalog", app.page.Peek())
	}
	if app.catalogState.selected != "500220" || !app.catalogState.detailOpen.Peek() {
		t.Fatalf("expected catalog detail 500220 to open, got selected=%q open=%v", app.catalogState.selected, app.catalogState.detailOpen.Peek())
	}
}
