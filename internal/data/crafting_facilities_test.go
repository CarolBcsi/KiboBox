package data

import (
	"slices"
	"testing"
)

// TestCraftingFacilitiesMatchGameBuildings 锁定加工配方的设施归属复核结果：
// 玻璃镜片没有常驻制作建筑；盐是磨坊配方（呱呱小铺只是购买来源）；
// 任务道具与元素石炉配方保持核实后的归属。
func TestCraftingFacilitiesMatchGameBuildings(t *testing.T) {
	c, err := loadNativeCrafting()
	if err != nil {
		t.Fatalf("load crafting: %v", err)
	}
	byName := make(map[string]nativeCraftItem, len(c.Items))
	for _, it := range c.Items {
		byName[it.Name] = it
	}
	wantFacilities := map[string][]string{
		"玻璃镜片":      nil,
		"盐":         {"磨坊"},
		"「孢子快跑解毒瓶」": {"炼金台"},
		"黏黏球弹":      {"工作台", "工作室"},
		"夏露露村祭祀武器":  {"工作台", "工作室"},
		"夏露露村仪式篝火":  {"工作台", "工作室"},
		"世界树圣楔":     {"工作台", "工作室"},
	}
	for name, want := range wantFacilities {
		it, ok := byName[name]
		if !ok {
			t.Fatalf("crafting item %q not found", name)
		}
		if !slices.Equal(it.Facilities, want) {
			t.Errorf("%s facilities = %v, want %v", name, it.Facilities, want)
		}
	}
	if it := byName["玻璃镜片"]; it.Tab != "任务道具" || it.Category != "任务道具" {
		t.Errorf("玻璃镜片 tab/category = %q/%q, want 任务道具/任务道具", it.Tab, it.Category)
	}

	furnace := map[string]bool{}
	stoveCount := 0
	knownFacilities := map[string]bool{
		"元素石炉": true, "工作台": true, "工作室": true, "熔炉": true, "熔炼铺": true,
		"制革台": true, "制革铺": true, "纺织铺": true, "纺车": true, "磨坊": true,
		"共鸣石台": true, "炼金台": true,
	}
	for _, it := range c.Items {
		if it.Name == "玻璃镜片" {
			if len(it.Facilities) != 0 {
				t.Errorf("玻璃镜片 should not belong to any facility, got %v", it.Facilities)
			}
		} else if len(it.Facilities) == 0 {
			t.Errorf("%s has no facility", it.Name)
		}
		for _, f := range it.Facilities {
			if !knownFacilities[f] {
				t.Errorf("%s has unexpected facility %q", it.Name, f)
			}
			if f == "熔炉" {
				furnace[it.Name] = true
			}
			if f == "元素石炉" {
				stoveCount++
			}
		}
	}
	for _, name := range []string{"木炭", "风铜锭", "青铜锭", "尘石砖"} {
		if !furnace[name] {
			t.Errorf("熔炉 should craft %s", name)
		}
	}
	if len(furnace) != 4 {
		t.Errorf("熔炉 recipes = %v, want exactly 4", furnace)
	}
	if stoveCount != 16 {
		t.Errorf("元素石炉 recipe count = %d, want 16", stoveCount)
	}
}
