package app

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestForgeCraftItemsIntegrated(t *testing.T) {
	t.Setenv("LOCALAPPDATA", t.TempDir())
	app := newNativeApp(buildInfo{Version: "0.6.2", Display: "0.6.2"}, false)
	app.loadLocalData()
	if app.crafting == nil || app.forging == nil {
		t.Fatalf("crafting/forging not loaded: %v/%v", app.craftingErr, app.forgingErr)
	}
	if got, want := len(app.crafting.Items), 108+132; got != want {
		t.Fatalf("craft items = %d, want %d (108 processed + 132 forge)", got, want)
	}
	counts := map[string]int{}
	for _, fc := range app.craftFacilityCounts() {
		counts[fc.Name] = fc.Count
	}
	if counts["锻造铺"] != 24 {
		t.Fatalf("锻造铺 count = %d, want 24", counts["锻造铺"])
	}
	if counts["防具铺"] != 108 {
		t.Fatalf("防具铺 count = %d, want 108 (%v)", counts["防具铺"], counts)
	}
	if counts["熔炉"] != 4 {
		t.Fatalf("熔炉 count = %d, want 4", counts["熔炉"])
	}

	// 设施筛选：锻造铺 24 件武器，防具铺 108 件防具/饰品，且按部位出现子页签。
	app.setCraftFacility("锻造铺")
	if items := app.filteredCraftItems(); len(items) != 24 {
		t.Fatalf("锻造铺 items = %d, want 24", len(items))
	} else {
		for _, it := range items {
			if len(it.Facilities) == 0 || it.Facilities[0] != "锻造铺" {
				t.Fatalf("unexpected facility for %s: %v", it.Name, it.Facilities)
			}
		}
	}
	if tabs := app.craftTabCounts(); len(tabs) != 0 {
		t.Fatalf("锻造铺 should not show a tab bar, got %v", tabs)
	}
	app.setCraftFacility("防具铺")
	tabs := app.craftTabCounts()
	tabCounts := map[string]int{}
	for _, tab := range tabs {
		tabCounts[tab.Name] = tab.Count
	}
	for name, want := range map[string]int{"上衣": 17, "裤子": 17, "耳环": 37, "戒指": 37} {
		if tabCounts[name] != want {
			t.Fatalf("防具铺 tab %s = %d, want %d (%v)", name, tabCounts[name], want, tabCounts)
		}
	}
	app.setCraftTab("上衣")
	if items := app.filteredCraftItems(); len(items) != 17 {
		t.Fatalf("防具铺/上衣 items = %d, want 17", len(items))
	}

	// 搜索：装备名、材料名、系列名与套装名都能命中锻造条目。
	app.setCraftFacility("all")
	app.setCraftTab("all")
	search := func(query string) []*nativeCraftItem {
		app.craft.query = query
		return app.filteredCraftItems()
	}
	hasID := func(items []*nativeCraftItem, id string) bool {
		for _, it := range items {
			if it.ID == id {
				return true
			}
		}
		return false
	}
	if items := search("勇者的锐意"); !hasID(items, "forge-1461711") {
		t.Fatalf("search 勇者的锐意 did not find forge item")
	}
	if items := search("苍雷之卫"); !hasID(items, "forge-1461711") || len(items) < 16 {
		t.Fatalf("search 苍雷之卫 found %d items", len(items))
	}
	if items := search("黄玉"); !hasID(items, "forge-1461711") {
		t.Fatalf("search 黄玉 (optional material) did not find forge item")
	}
	if items := search("藏锋破势"); !hasID(items, "forge-1461711") {
		t.Fatalf("search 藏锋破势 (set) did not find forge item")
	}
	app.craft.query = ""

	// 主配方：苍雷之卫·难度4，固定材料云棉布/精鞣皮革/雷元素微粒，耗时 1 分钟。
	var forgeItem *nativeCraftItem
	for i := range app.crafting.Items {
		if app.crafting.Items[i].ID == "forge-1461711" {
			forgeItem = &app.crafting.Items[i]
			break
		}
	}
	if forgeItem == nil {
		t.Fatal("forge-1461711 not in craft items")
	}
	if forgeItem.Duration != 60 || forgeItem.Category != "上衣" || forgeItem.Tab != "上衣" {
		t.Fatalf("unexpected forge craft item: %+v", forgeItem)
	}
	if len(forgeItem.Materials) != 3 || len(forgeItem.MaterialOptions) != 3 {
		t.Fatalf("materials=%d options=%d, want 3/3", len(forgeItem.Materials), len(forgeItem.MaterialOptions))
	}
	app.stock = map[string]float64{}
	for _, m := range forgeItem.Materials {
		app.stock[m.Name] = m.Quantity * 3
	}
	if info := app.craftInfo(forgeItem); !info.HasInfo || info.Rounds != 3 {
		t.Fatalf("craftInfo rounds = %+v, want 3", info)
	}

	// 详情渲染：装备详情包含随机池与织造图谱品阶概率表。
	app.setPage(nativePageCraft)
	app.craft.facility = "防具铺"
	app.craft.tab = "all"
	app.craft.query = "勇者的锐意"
	app.craft.selected = "forge-1461711"
	app.craft.detailOpen.Set(true)
	tt := ui.NewTester(app.view, 1260, 900)
	tt.Frame()
	tt.Frame()
	texts := strings.Join(tt.Texts(), "\n")
	for _, want := range []string{"装备详情", "织造图谱 · 品阶概率", "随机产出池", "不派驻", "10.60%"} {
		if !strings.Contains(texts, want) {
			t.Fatalf("render missing %q", want)
		}
	}
}
