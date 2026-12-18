package app

import (
	"strings"
	"testing"
)

func TestElementParticleRecipeOptions(t *testing.T) {
	app := &nativeApp{
		stock: map[string]float64{"地元素微粒": 16740, "光元素微粒": 2},
		crafting: &nativeCrafting{Items: []nativeCraftItem{{
			ID: "product-160008", Name: "木元素微粒",
			MaterialOptions: []nativeMaterial{{Name: "地元素微粒", Quantity: 3}, {Name: "光元素微粒", Quantity: 1}},
		}}},
	}
	item := &app.crafting.Items[0]
	info := app.craftInfo(item)
	if !info.HasInfo || info.Rounds != 5580+2 {
		t.Fatalf("expected options rounds sum 5582, got %+v", info)
	}
	if uses := app.craftUses("地元素微粒"); len(uses) != 1 || uses[0].Name != "木元素微粒" {
		t.Fatalf("expected option material to list downstream use, got %v", uses)
	}
	app.buildCraftLookups()
	if app.craftMaterialUses["地元素微粒"] != 1 {
		t.Fatalf("expected craftMaterialUses to count options, got %v", app.craftMaterialUses)
	}
	usage := app.storageUsageOf(nativeInventoryItem{Name: "木元素微粒"}, "", false)
	if !strings.Contains(usage, "加工产出") || strings.Contains(usage, "无配方") {
		t.Fatalf("expected particle usage to be 加工产出, got %q", usage)
	}
}
