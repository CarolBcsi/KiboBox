package app

import (
	"math"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// detailPanelAt renders the craft page with the first product's detail open
// at height, in a fresh app: the detail card grows with its content up to
// detailPanelMaxHeight and scrolls only beyond it.
func detailPanelAt(t *testing.T, height float32) (*nativeApp, *ui.Tester, string) {
	t.Helper()
	app := newNativeApp(buildInfo{Version: "0.4.0", Display: "0.4.0"}, false)
	app.loadLocalData()
	app.setPage(nativePageCraft)
	app.craft.detailOpen.Set(true)
	items := app.filteredCraftItems()
	if len(items) == 0 {
		t.Fatal("no craft items")
	}
	picked := items[0]
	for _, item := range items {
		// 锻造装备详情额外带随机产出池和品阶概率表，天然会超过 804 高度上限；
		// 这个测试验证的是普通加工产物的自适应高度与滚动。
		if app.forgePoolByCraftID[item.ID] != nil {
			continue
		}
		if len(app.craftUses(item.Name)) == 0 && len(item.Materials) >= 2 {
			picked = item
			break
		}
	}
	app.craft.selected = picked.ID
	tt := ui.NewTester(app.view, 1260, height)
	tt.Frame()
	tt.Frame()
	return app, tt, picked.ID
}

func TestCraftDetailCardEntersWithMotion(t *testing.T) {
	app, tt, selectedID := detailPanelAt(t, 900)
	var target string
	for _, item := range app.filteredCraftItems() {
		if item.ID != selectedID && item.Name != "" {
			target = item.Name
			break
		}
	}
	if target == "" {
		t.Skip("no second craft item")
	}
	if err := tt.Click(target); err != nil {
		t.Fatalf("click craft item: %v", err)
	}
	tt.Frame()
	if got := app.panelIn.Get(); got >= 1 {
		t.Fatalf("craft detail entrance did not start, value=%v", got)
	}
	tt.Advance(100 * time.Millisecond)
	if got := app.panelIn.Get(); got <= 0 || got >= 1 {
		t.Fatalf("craft detail entrance is not in flight, value=%v", got)
	}
	tt.Advance(200 * time.Millisecond)
	if got := app.panelIn.Get(); got != 1 {
		t.Fatalf("craft detail entrance did not settle, value=%v", got)
	}
}

func TestCraftDetailGrowsAndScrolls(t *testing.T) {
	app, tt, id := detailPanelAt(t, 600)
	panel, ok := tt.Find("craft-detail-panel")
	if !ok {
		t.Fatal("short viewport: no detail panel")
	}
	want := float32(600) - (topBarHeight + contentInsetGap + 36)
	if math.Abs(float64(panel.H-want)) > 0.6 {
		t.Fatalf("short viewport: detail is %.1f high, want the %.1f cap", panel.H, want)
	}
	if maxY := app.scrollState("craft-detail:" + id).MaxY(); maxY <= 0 {
		t.Fatalf("short viewport: detail does not scroll, maxY %.1f", maxY)
	}

	app, tt, id = detailPanelAt(t, 900)
	panel, ok = tt.Find("craft-detail-panel")
	if !ok {
		t.Fatal("tall viewport: no detail panel")
	}
	if panel.H >= 804 || panel.H <= 320 {
		t.Fatalf("tall viewport: detail is %.1f high, want its content height below the 804 cap", panel.H)
	}
	if maxY := app.scrollState("craft-detail:" + id).MaxY(); maxY != 0 {
		t.Fatalf("tall viewport: detail scrolls %.1f with room for it all", maxY)
	}
}

// The state pill's text must keep its own width: in a column it would
// otherwise stretch and paint its background across the whole card bottom.
func TestCraftCardStatePillKeepsTextWidth(t *testing.T) {
	t.Setenv("LOCALAPPDATA", t.TempDir())
	app := newNativeApp(buildInfo{Version: "0.4.0", Display: "0.4.0"}, false)
	app.loadLocalData()
	if app.crafting != nil {
		var mats []nativeInventoryItem
		seen := map[string]bool{}
		for _, item := range app.crafting.Items {
			for _, m := range item.Materials {
				if !seen[m.Name] {
					seen[m.Name] = true
					mats = append(mats, nativeInventoryItem{Name: m.Name, Count: m.Quantity + 1000})
				}
			}
		}
		if len(mats) > 0 {
			app.inventory = &nativeInventory{Items: mats}
			app.buildCookIndexes()
			app.buildCraftLookups()
			app.buildStorageRows()
			app.buildStorageGroups()
		}
	}
	app.setPage(nativePageCraft)
	tt := ui.NewTester(app.view, 1260, 900)
	tt.Frame()
	r, ok := tt.Find("可做")
	if !ok {
		t.Fatal("no 可做 state pill")
	}
	if r.W > 80 {
		t.Fatalf("state pill spans %.1f wide, want only its text width", r.W)
	}
}
