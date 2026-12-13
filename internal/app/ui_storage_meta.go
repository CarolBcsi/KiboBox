package app

import (
	"fmt"
)

func (a *nativeApp) storageRowByName(name string) *nativeStorageRow {
	for i := range a.storageRows {
		if a.storageRows[i].Item.Name == name {
			return &a.storageRows[i]
		}
	}
	return nil
}

func (a *nativeApp) foodByName(name string) *nativeFood {
	if a.homestead == nil {
		return nil
	}
	for i := range a.homestead.Foods {
		if a.homestead.Foods[i].Name == name {
			return &a.homestead.Foods[i]
		}
	}
	return nil
}

// storageImageByName 给上下游行找图标：库存详情 → 加工产物图 → 料理图。
func (a *nativeApp) storageImageByName(name string) string {
	if row := a.storageRowByName(name); row != nil {
		if image := a.storageIcon(row); image != "" {
			return image
		}
	}
	if recipe := a.craftByName[name]; recipe != nil {
		if path := nativeDataImagePath(recipe.Image); path != "" {
			return path
		}
	}
	if food := a.foodByName(name); food != nil {
		if path := nativeDataImagePath(food.Image); path != "" {
			return path
		}
	}
	return ""
}

func (a *nativeApp) storageIcon(row *nativeStorageRow) string {
	if a.inventory != nil {
		if detail, ok := a.inventory.ItemDetails[fmt.Sprint(row.Item.ID)]; ok {
			if path := nativeItemIconPath(detail.Icon); path != "" {
				return path
			}
		}
	}
	if recipe := a.craftByName[row.Item.Name]; recipe != nil {
		if path := nativeDataImagePath(recipe.Image); path != "" {
			return path
		}
	}
	if food := a.foodByName(row.Item.Name); food != nil {
		if path := nativeDataImagePath(food.Image); path != "" {
			return path
		}
	}
	return ""
}

// jumpToCraftItem 从仓库详情跳到加工页的同名产物，先把会把它藏起来的筛选清掉。
func (a *nativeApp) jumpToCraftItem(id string) {
	item := a.craftByID(id)
	if item == nil {
		return
	}
	visible := false
	for _, candidate := range a.filteredCraftItems() {
		if candidate.ID == id {
			visible = true
			break
		}
	}
	if !visible {
		a.craft.query = ""
		a.craft.facility = "all"
		a.craft.tab = "all"
		a.craft.tier = "全部"
	}
	changed := a.craft.selected != id
	a.craft.selected = id
	a.craft.revealID = id
	a.craft.detailOpen.Set(true)
	if changed {
		a.playPanelEnter()
	}
	a.setPage(nativePageCraft)
	a.invalidate()
}

func (a *nativeApp) craftByID(id string) *nativeCraftItem {
	if a.crafting == nil {
		return nil
	}
	for i := range a.crafting.Items {
		if a.crafting.Items[i].ID == id {
			return &a.crafting.Items[i]
		}
	}
	return nil
}

// storageEllipsis 按可用宽度裁到最后一个完整字符，补省略号。
func storageEllipsis(text string, maxWidth, fontSize float32) string {
	if maxWidth <= 0 {
		return text
	}
	runes := []rune(text)
	used := float32(0)
	cut := len(runes)
	for i, r := range runes {
		width := fontSize
		if r < 128 {
			width = fontSize * 0.58
		}
		if used+width > maxWidth {
			cut = i
			break
		}
		used += width
	}
	if cut >= len(runes) {
		return text
	}
	if cut > 0 {
		cut--
	}
	return string(runes[:cut]) + "…"
}

func seedSuffix(fromSeed bool) string {
	if fromSeed {
		return " · 种子仓"
	}
	return ""
}

func rarityText(rarity int) string {
	if rarity <= 0 {
		return "—"
	}
	return fmt.Sprintf("%d 星", rarity)
}

func fallback(value, other string) string {
	if value == "" {
		return other
	}
	return value
}

// storageCardUsage 生成仓库卡片右下角的精简用途短文案，避免长句在窄卡片里被截断成「...」。
// 完整说明仍保留在列表视图、详情面板与卡片悬停 Tooltip 中。
func (a *nativeApp) storageCardUsage(row *nativeStorageRow) string {
	if row == nil {
		return "—"
	}
	if recipe := a.craftByName[row.Item.Name]; recipe != nil {
		facility := "加工"
		if len(recipe.Facilities) > 0 && recipe.Facilities[0] != "" {
			facility = recipe.Facilities[0]
		}
		if count := a.craftMaterialUses[row.Item.Name]; count > 0 {
			return fmt.Sprintf("%s · %d 配方", facility, count)
		}
		return facility + "产出"
	}
	if count := a.craftMaterialUses[row.Item.Name]; count > 0 {
		return fmt.Sprintf("用于 %d 配方", count)
	}
	if row.FromSeed {
		return "家园播种"
	}
	switch row.Group {
	case "初级农产品":
		return "初级农产品"
	case "料理半成品":
		return "料理半成品"
	case "奇波产物":
		return "奇波产物"
	case "矿产":
		return "矿产原料"
	case "冶炼半成品":
		return "冶炼半成品"
	case "木材与皮革":
		return "木材与皮革"
	case "收藏品":
		return "收藏品道具"
	case "养成材料":
		return "养成材料"
	case "药剂":
		return "药剂消耗品"
	case "任务道具":
		return "任务道具"
	}
	return fallback(row.Usage, "—")
}
