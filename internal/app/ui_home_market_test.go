package app

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"kogyokubox/internal/config"
)

func newTestMarketApp(t *testing.T, m *nativeMarket) *nativeApp {
	t.Helper()
	tmp := t.TempDir()
	t.Setenv("APPDATA", tmp)
	t.Setenv("LOCALAPPDATA", tmp)
	return &nativeApp{
		rev:      ui.NewSignal(0),
		settings: config.UserSettings{MarketBoosts: map[string]float64{}},
		inventory: &nativeInventory{
			Market: m,
		},
	}
}

func TestSyncMarketFromInventoryAutoAndClearedGuard(t *testing.T) {
	app := newTestMarketApp(t, &nativeMarket{
		Date:         "2026-12-18",
		NowEventID:   20001,
		NextEventID:  20004,
		TodayTags:    []string{"金麦", "金沙南瓜", "矿"},
		TomorrowTags: []string{"新月薯", "糖心包菜", "皮"},
		DefaultMult:  1.35,
		ItemPrices:   map[string]int{"9002901": 24, "9003901": 475},
		ItemPercents: map[string]int{"9002901": 35, "9003901": 35},
	})

	if !app.syncMarketFromInventory(false) {
		t.Fatalf("expected syncMarketFromInventory to succeed")
	}
	if app.settings.MarketSource != "game" || app.settings.MarketDate != "2026-12-18" {
		t.Fatalf("unexpected source/date: %q / %q", app.settings.MarketSource, app.settings.MarketDate)
	}
	if app.settings.MarketBoosts["金麦"] != 1.35 || app.settings.MarketBoosts["金沙南瓜"] != 1.35 || app.settings.MarketBoosts["矿"] != 1.35 {
		t.Fatalf("unexpected MarketBoosts: %#v", app.settings.MarketBoosts)
	}
	if len(app.settings.TomorrowTags) != 3 || app.settings.TomorrowTags[0] != "新月薯" {
		t.Fatalf("unexpected TomorrowTags: %#v", app.settings.TomorrowTags)
	}
	if app.homeState.onlinePrices["9002901"] != 24 || app.homeState.onlinePrices["9003901"] != 475 {
		t.Fatalf("unexpected onlinePrices: %#v", app.homeState.onlinePrices)
	}

	// 用户点击「清空」后，同日后台自动同步不应强行恢复加成或精确售价
	app.settings.MarketBoosts = map[string]float64{}
	app.homeState.onlinePrices = nil
	app.homeState.marketCleared = true
	app.syncMarketFromInventory(false)
	if len(app.settings.MarketBoosts) != 0 {
		t.Fatalf("expected background sync to respect marketCleared, got %#v", app.settings.MarketBoosts)
	}
	if len(app.homeState.onlinePrices) != 0 {
		t.Fatalf("expected background sync to keep onlinePrices empty while cleared, got %#v", app.homeState.onlinePrices)
	}

	// 主动 force 同步（如点击「同步」按钮）应立即恢复加成并生成提示
	app.syncMarketFromInventory(true)
	if app.homeState.marketCleared {
		t.Fatalf("expected force sync to clear marketCleared")
	}
	if app.settings.MarketBoosts["金麦"] != 1.35 {
		t.Fatalf("expected force sync to restore boosts, got %#v", app.settings.MarketBoosts)
	}
	if app.homeState.noticeText == "" {
		t.Fatalf("expected force sync to set noticeText")
	}

	// 再次清空后如果游戏跨日（日期变更），自动同步应解除锁定并应用新一天行情
	app.settings.MarketBoosts = map[string]float64{}
	app.homeState.marketCleared = true
	app.inventory.Market.Date = "2026-12-19"
	app.inventory.Market.TodayTags = []string{"新月薯", "糖心包菜", "皮"}
	app.syncMarketFromInventory(false)
	if app.homeState.marketCleared {
		t.Fatalf("expected new game day to lift marketCleared")
	}
	if app.settings.MarketBoosts["新月薯"] != 1.35 || app.settings.MarketBoosts["金麦"] != 0 {
		t.Fatalf("expected new day boosts, got %#v", app.settings.MarketBoosts)
	}
}

func TestSyncMarketRespectsManualMultiplierMode(t *testing.T) {
	app := newTestMarketApp(t, &nativeMarket{
		Date:         "2026-12-18",
		TodayTags:    []string{"金麦", "金沙南瓜", "矿"},
		TomorrowTags: []string{"新月薯", "糖心包菜", "皮"},
		DefaultMult:  1.35,
		ItemPrices:   map[string]int{"9002901": 24},
	})
	app.homeState.marketMode = 2
	app.homeState.marketLabel = "手动倍率"
	app.settings.MarketBoosts = map[string]float64{"金麦": 1.5}
	app.homeState.onlinePrices = map[string]int{"9002901": 18}

	app.syncMarketFromInventory(false)
	if app.settings.MarketBoosts["金麦"] != 1.5 || len(app.settings.MarketBoosts) != 1 {
		t.Fatalf("expected manual multiplier boosts preserved, got %#v", app.settings.MarketBoosts)
	}
	if len(app.settings.TodayMarketTags) != 3 || len(app.settings.TomorrowTags) != 3 {
		t.Fatalf("expected metadata tags still updated in manual mode")
	}
	if app.homeState.onlinePrices["9002901"] != 24 {
		t.Fatalf("expected onlinePrices refreshed in manual mode for switching back, got %#v", app.homeState.onlinePrices)
	}
}

func TestCurrentGameMarketDateCrossesAt4AM(t *testing.T) {
	loc := time.FixedZone("CST", 8*3600)
	before4 := time.Date(2026, 12, 19, 3, 59, 0, 0, loc)
	at4 := time.Date(2026, 12, 19, 4, 0, 0, 0, loc)
	if got := currentGameMarketDate(before4); got != "2026-12-18" {
		t.Fatalf("before 04:00 expected 2026-12-18, got %s", got)
	}
	if got := currentGameMarketDate(at4); got != "2026-12-19" {
		t.Fatalf("at 04:00 expected 2026-12-19, got %s", got)
	}
}

func TestSyncMarketButtonUsesCachedTodayGameMarketOffline(t *testing.T) {
	today := currentGameMarketDate(time.Now())
	app := newTestMarketApp(t, &nativeMarket{
		Date:         today,
		TodayTags:    []string{"金麦", "金沙南瓜", "矿"},
		TomorrowTags: []string{"新月薯", "糖心包菜", "皮"},
		DefaultMult:  1.35,
		ItemPrices:   map[string]int{"9002901": 24},
	})
	app.homeState.marketCleared = true
	app.syncMarket()
	if app.homeState.marketSyncing {
		t.Fatalf("expected cached today game market to apply synchronously without network wait")
	}
	if app.settings.MarketSource != "game" || app.settings.MarketBoosts["金麦"] != 1.35 {
		t.Fatalf("expected cached game market applied, got source=%q boosts=%#v", app.settings.MarketSource, app.settings.MarketBoosts)
	}
}

func TestSyncMarketFromInventorySkipsStaleCacheDate(t *testing.T) {
	app := newTestMarketApp(t, &nativeMarket{
		Date:         "2026-12-18",
		TodayTags:    []string{"金麦"},
		TomorrowTags: []string{"新月薯"},
		DefaultMult:  1.35,
		ItemPrices:   map[string]int{"9002901": 24},
	})
	app.settings.MarketDate = "2026-12-19"
	app.settings.MarketSource = "online"
	app.settings.TodayMarketTags = []string{"新月薯"}
	app.settings.MarketBoosts = map[string]float64{}
	app.homeState.marketCleared = true

	if app.syncMarketFromInventory(false) {
		t.Fatalf("expected stale cache date 2026-12-18 to be skipped against 2026-12-19")
	}
	if app.syncMarketFromInventory(true) {
		t.Fatalf("expected stale cache date 2026-12-18 also blocked when force=true")
	}
	if app.settings.MarketDate != "2026-12-19" || app.settings.MarketSource != "online" {
		t.Fatalf("expected newer settings preserved, got date=%q source=%q", app.settings.MarketDate, app.settings.MarketSource)
	}
	if !app.homeState.marketCleared {
		t.Fatalf("expected stale cache not to reset marketCleared")
	}
}
