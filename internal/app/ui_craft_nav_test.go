package app

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestCraftMaterialOpensStorage(t *testing.T) {
	t.Setenv("LOCALAPPDATA", t.TempDir())
	app := newNativeApp(buildInfo{Version: "0.4.0", Display: "0.4.0"}, false)
	app.loadLocalData()
	app.inventory = &nativeInventory{
		Items: []nativeInventoryItem{{ID: 1, Name: "兽灵之角", Count: 10}},
	}
	app.buildCraftLookups()
	app.buildStorageRows()
	app.buildStorageGroups()
	app.setPage(nativePageCraft)
	app.craft.query = "灵"
	app.craft.selected = "product-800027"
	app.craft.detailOpen.Set(true)
	tt := ui.NewTester(app.view, 1260, 900)
	tt.Frame()
	if err := tt.Click("兽灵之角"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if app.page.Get() != nativePageStorage || app.storage.selected != "兽灵之角" {
		t.Fatalf("点击无配方材料没有跳到仓库详情: page=%v selected=%q", app.page.Get(), app.storage.selected)
	}
	if app.storage.query != "" || app.storage.group != "all" {
		t.Fatalf("跳转后仓库筛选未清空: query=%q group=%q", app.storage.query, app.storage.group)
	}
}

func TestCraftDownstreamJumpAcrossFacility(t *testing.T) {
	t.Setenv("LOCALAPPDATA", t.TempDir())
	app := newNativeApp(buildInfo{Version: "0.4.0", Display: "0.4.0"}, false)
	app.loadLocalData()
	app.setPage(nativePageCraft)
	app.craft.facility = "熔炼铺"
	// 选一个熔炼铺产物及其不在熔炼铺内的下游配方，验证跨设施跳转会自动清空设施筛选。
	var sourceItem *nativeCraftItem
	var targetRecipe *nativeCraftItem
	for _, it := range app.filteredCraftItems() {
		for _, u := range app.craftUses(it.Name) {
			if !craftHasFacility(u.Facilities, "熔炼铺") {
				sourceItem = it
				targetRecipe = u
				break
			}
		}
		if sourceItem != nil {
			break
		}
	}
	if sourceItem == nil || targetRecipe == nil {
		t.Skip("no craft item with downstream recipe under 熔炼铺")
	}
	app.craft.selected = sourceItem.ID
	app.craft.detailOpen.Set(true)
	tt := ui.NewTester(app.view, 1260, 900)
	tt.Frame()

	if err := tt.Click(targetRecipe.Name); err != nil {
		t.Fatalf("click downstream %q: %v", targetRecipe.Name, err)
	}
	tt.Frame()
	if app.craft.selected != targetRecipe.ID {
		t.Fatalf("downstream jump did not update selected: got %q, want %q", app.craft.selected, targetRecipe.ID)
	}
	if app.craft.facility != "all" {
		t.Fatalf("expected facility filter cleared to all, got %q", app.craft.facility)
	}
}
