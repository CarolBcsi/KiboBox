package app

import (
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func TestForgeCraftItemsIntegrated(t *testing.T) {
	t.Setenv("LOCALAPPDATA", t.TempDir())
	app := newNativeApp(buildInfo{Version: "0.6.2", Display: "0.6.2"}, false)
	app.loadLocalData()
	if app.crafting == nil || app.forging == nil {
		t.Fatalf("crafting/forging not loaded: %v/%v", app.craftingErr, app.forgingErr)
	}
	if got, want := len(app.crafting.Items), 108+22; got != want {
		t.Fatalf("craft items = %d, want %d (108 processed + 22 forge pools)", got, want)
	}
	counts := map[string]int{}
	for _, fc := range app.craftFacilityCounts() {
		counts[fc.Name] = fc.Count
	}
	if counts["锻造铺"] != 22 {
		t.Fatalf("锻造铺 count = %d, want 22", counts["锻造铺"])
	}
	if _, ok := counts["防具铺"]; ok {
		t.Fatalf("游戏内没有防具铺，不应出现该设施筛选：%v", counts)
	}
	if counts["熔炉"] != 4 {
		t.Fatalf("熔炉 count = %d, want 4", counts["熔炉"])
	}

	// 设施筛选：锻造铺按副本池展示 22 个培养目标，不再平铺 132 件装备。
	app.setCraftFacility("锻造铺")
	items := app.filteredCraftItems()
	if len(items) != 22 {
		t.Fatalf("锻造铺 items = %d, want 22", len(items))
	}
	for _, it := range items {
		if len(it.Facilities) == 0 || it.Facilities[0] != "锻造铺" {
			t.Fatalf("unexpected facility for %s: %v", it.Name, it.Facilities)
		}
		if app.forgePoolByCraftID[it.ID] == nil {
			t.Fatalf("%s 不是锻造副本池", it.ID)
		}
	}
	if tabs := app.craftTabCounts(); len(tabs) != 0 {
		t.Fatalf("锻造铺 should not show a tab bar, got %v", tabs)
	}

	// 品阶筛选：5星对应金装，只保留含金装掉落的池。
	app.craft.tier = "5星"
	tierItems := app.filteredCraftItems()
	if len(tierItems) == 0 || len(tierItems) >= len(items) {
		t.Fatalf("5星 filter returned %d pools, want 0 < n < 22", len(tierItems))
	}
	for _, it := range tierItems {
		pool := app.forgePoolByCraftID[it.ID]
		if pool == nil || !forgePoolMatchesTier(pool, "5星") {
			t.Fatalf("5星 filter included pool without gold drops: %s", it.Name)
		}
		if it.ID == forgePoolCraftID(1) {
			t.Fatal("5星 filter should exclude 苍雷之卫 I (only blue drops)")
		}
	}
	app.craft.tier = "全部"

	// 搜索：装备名、副本名、套装名、可选材料都能命中对应副本池。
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
	if items := search("勇者的锐意"); !hasID(items, forgePoolCraftID(4)) || len(items) != 1 {
		t.Fatalf("search 勇者的锐意 found %d pools, want only pool 4", len(items))
	}
	if items := search("苍雷之卫"); len(items) != 4 || !hasID(items, forgePoolCraftID(4)) {
		t.Fatalf("search 苍雷之卫 found %d pools, want 4", len(items))
	}
	if items := search("洪流之怒"); len(items) != 8 {
		t.Fatalf("search 洪流之怒 found %d pools, want 8", len(items))
	}
	if items := search("黄玉"); !hasID(items, forgePoolCraftID(4)) {
		t.Fatalf("search 黄玉 (optional material) did not find pool 4")
	}
	if items := search("藏锋破势"); !hasID(items, forgePoolCraftID(4)) {
		t.Fatalf("search 藏锋破势 (set) did not find pool 4")
	}
	app.craft.query = ""

	// 主配方：苍雷之卫 IV 固定材料云棉布/精鞣皮革/雷元素微粒，耗时 1 分钟。
	poolItem := app.craftByID(forgePoolCraftID(4))
	if poolItem == nil {
		t.Fatal("forge-pool-4 not in craft items")
	}
	if poolItem.Duration != 60 || poolItem.Category != "装备锻造" || poolItem.Name != "苍雷之卫" {
		t.Fatalf("unexpected forge pool craft item: %+v", poolItem)
	}
	if len(poolItem.Materials) != 3 || len(poolItem.MaterialOptions) != 3 {
		t.Fatalf("materials=%d options=%d, want 3/3", len(poolItem.Materials), len(poolItem.MaterialOptions))
	}
	app.stock = map[string]float64{}
	for _, m := range poolItem.Materials {
		app.stock[m.Name] = m.Quantity * 3
	}
	if info := app.craftInfo(poolItem); !info.HasInfo || info.Rounds != 3 {
		t.Fatalf("craftInfo rounds = %+v, want 3", info)
	}
}

func TestForgePoolDetailRendersAndOpensEquipment(t *testing.T) {
	t.Setenv("LOCALAPPDATA", t.TempDir())
	app := newNativeApp(buildInfo{Version: "0.6.2", Display: "0.6.2"}, false)
	app.loadLocalData()
	app.setPage(nativePageCraft)
	app.setCraftFacility("锻造铺")
	app.craft.selected = forgePoolCraftID(4)
	app.craft.detailOpen.Set(true)
	tt := ui.NewTester(app.view, 1260, 900)
	tt.Frame()
	tt.Frame()
	texts := strings.Join(tt.Texts(), "\n")
	for _, want := range []string{"培养目标", "装备制作", "苍雷之卫", "可能掉落", "消耗材料", "金装 16%", "紫装 84%"} {
		if !strings.Contains(texts, want) {
			t.Fatalf("pool detail render missing %q\n%s", want, texts)
		}
	}

	// 点击可能掉落里的装备圆形图标进入装备详情，再返回副本。
	if err := tt.Click("勇者的锐意"); err != nil {
		t.Fatalf("click drop 勇者的锐意: %v", err)
	}
	tt.Frame()
	texts = strings.Join(tt.Texts(), "\n")
	for _, want := range []string{"装备详情", "织造图谱 · 品阶概率", "可能掉落 · 苍雷之卫 · 难度IV", "不派驻", "10.60%"} {
		if !strings.Contains(texts, want) {
			t.Fatalf("equipment detail render missing %q\n%s", want, texts)
		}
	}
	if _, ok := tt.Find("forge-back"); !ok {
		t.Fatal("装备详情应有返回副本按钮")
	}
	if err := tt.Click("forge-back"); err != nil {
		t.Fatalf("click forge-back: %v", err)
	}
	tt.Frame()
	if app.craft.forgeItemID != "" {
		t.Fatalf("返回副本后 forgeItemID = %q, want empty", app.craft.forgeItemID)
	}
	if !tt.HasText("装备制作") || !tt.HasText("可能掉落") {
		t.Fatal("返回后应重新显示副本详情")
	}

	// 难度进度条：苍雷之卫 I 切到 IV。
	app.craft.selected = forgePoolCraftID(1)
	app.craft.forgeItemID = ""
	app.invalidate()
	tt.Frame()
	tt.Frame()
	if err := tt.Click("forge-diff-IV"); err != nil {
		t.Fatalf("click difficulty IV: %v", err)
	}
	tt.Frame()
	if app.craft.selected != forgePoolCraftID(4) {
		t.Fatalf("切换难度后 selected = %q, want %q", app.craft.selected, forgePoolCraftID(4))
	}

	// 列表模式同样能渲染副本行。
	app.craft.mode = 1
	app.craft.selected = ""
	app.craft.detailOpen.Set(false)
	app.invalidate()
	tt.Frame()
	if !tt.HasText("严寒之屏") {
		t.Fatal("锻造铺列表模式应显示副本名称")
	}
}

func TestForgeFacilityEntryAnimatesPanel(t *testing.T) {
	t.Setenv("LOCALAPPDATA", t.TempDir())
	app := newNativeApp(buildInfo{Version: "0.6.2", Display: "0.6.2"}, false)
	app.loadLocalData()
	app.setPage(nativePageCraft)
	tt := ui.NewTester(app.view, 1260, 900)
	tt.Frame()
	tt.Frame()
	if app.panelIn == nil {
		t.Fatal("panel animation was not initialized")
	}
	if got := app.panelIn.Get(); got != 1 {
		t.Fatalf("首次打开时 panelIn = %v, want 1", got)
	}
	if err := tt.Click("锻造铺 22"); err != nil {
		t.Fatalf("click 锻造铺 chip: %v", err)
	}
	if got := app.panelIn.Get(); got >= 1 {
		t.Fatalf("点击锻造铺后未开始面板入场动画，panelIn = %v", got)
	}
	tt.Advance(100 * time.Millisecond)
	tt.Frame()
	if got := app.panelIn.Get(); got <= 0 || got >= 1 {
		t.Fatalf("面板入场动画中途 panelIn = %v, want (0,1)", got)
	}
	tt.Advance(200 * time.Millisecond)
	tt.Frame()
	if got := app.panelIn.Get(); got != 1 {
		t.Fatalf("面板入场动画未落位，panelIn = %v", got)
	}
	if !tt.HasText("培养目标") || !tt.HasText("装备制作") {
		t.Fatal("点击锻造铺后应进入锻造铺工作台")
	}
}

func TestForgePoolCardClickSelectsPool(t *testing.T) {
	t.Setenv("LOCALAPPDATA", t.TempDir())
	app := newNativeApp(buildInfo{Version: "0.6.2", Display: "0.6.2"}, false)
	app.loadLocalData()
	app.setPage(nativePageCraft)
	app.setCraftFacility("锻造铺")
	app.craft.query = "严寒之屏"
	tt := ui.NewTester(app.view, 1260, 900)
	tt.Frame()
	tt.Frame()
	if err := tt.Click("严寒之屏"); err != nil {
		t.Fatalf("click pool card 严寒之屏: %v", err)
	}
	tt.Frame()
	if app.craft.selected != forgePoolCraftID(17) {
		t.Fatalf("click pool card selected = %q, want %q", app.craft.selected, forgePoolCraftID(17))
	}
	if !tt.HasText("装备制作") || !tt.HasText("可能掉落") {
		t.Fatal("点击副本卡片后应打开副本详情")
	}
}
