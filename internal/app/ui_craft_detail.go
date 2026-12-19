package app

import (
	"fmt"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func (a *nativeApp) craftDetail(items []*nativeCraftItem, width, maxHeight float32, stacked bool) {
	ui.Shortcut(0, ui.KeyEscape, func() {
		if a.page.Peek() == nativePageCraft && a.craft.detailOpen.Peek() && !a.settingsOpen.Peek() {
			// 在装备详情里按 Esc 先回到所属副本，再按一次才关闭详情面板。
			if a.craft.forgeItemID != "" && a.forgePoolByCraftID[a.craft.selected] != nil {
				a.craft.forgeItemID = ""
				a.playForgeDetailSlide(-1)
			} else {
				a.craft.selected = ""
				a.craft.forgeItemID = ""
				a.craft.detailOpen.Set(false)
			}
			a.invalidate()
		}
	})
	var item *nativeCraftItem
	for _, candidate := range items {
		if candidate.ID == a.craft.selected {
			item = candidate
			break
		}
	}
	pool := a.forgePoolByCraftID[a.craft.selected]
	var forgeItem *nativeForgeItem
	var forgeDrop *nativeForgePoolItem
	if pool != nil && a.craft.forgeItemID != "" {
		forgeItem = a.forgeItemByID[a.craft.forgeItemID]
		forgeDrop = forgePoolItemByID(pool, a.craft.forgeItemID)
		if forgeItem == nil || forgeDrop == nil {
			forgeItem, forgeDrop = nil, nil
		}
	}
	detailKey := "craft-detail:empty"
	detailTitle := "产物详情"
	if item != nil {
		detailKey = "craft-detail:" + item.ID
		if pool != nil {
			if forgeItem != nil {
				detailKey += ":item:" + forgeItem.ID
				detailTitle = "装备详情"
			} else {
				detailTitle = "装备制作"
			}
		} else if a.forgeItemByID[item.ID] != nil {
			detailTitle = "装备详情"
		}
	}
	panelAttrs := []s.Attr{
		s.Width(width),
		s.Background(a.pal.paper),
		s.BorderWidth(1),
		s.BorderColor(a.pal.line),
		s.Radius(16),
		s.Overflow(s.Clip),
		a.panelEnterStyle(),
	}
	if !stacked {
		panelAttrs = append(panelAttrs, s.MaxHeight(maxHeight), s.Position(s.Sticky), s.Top(12))
	}
	ui.Column().Style(panelAttrs...).Label("craft-detail-panel").Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Padding(12, 16), s.Align(s.Center), s.Gap(8), s.BorderColor(a.pal.line), s.BorderWidth(0, 0, 1, 0)).Children(func() {
			ui.Text(detailTitle).Style(s.FontSize(12), s.TextColor(a.pal.muted))
			if pool != nil && forgeItem != nil {
				ui.Box().Style(s.Grow(1))
				a.forgeBackButton("返回 "+pool.Name, func() {
					a.craft.forgeItemID = ""
					a.playForgeDetailSlide(-1)
					a.invalidate()
				})
			} else {
				ui.Box().Style(s.Grow(1))
			}
			a.detailCloseButton(func() {
				a.craft.selected = ""
				a.craft.forgeItemID = ""
				a.craft.detailOpen.Set(false)
				a.invalidate()
			})
		})
		if item == nil {
			ui.Column().Style(s.Justify(s.Center), s.Gap(8), s.Padding(24, 16)).Children(func() {
				ui.Text("选择一个产物").Style(s.FontSize(18), s.FontWeight(s.Bold))
				ui.Text("点左侧卡片或列表行，查看配方、说明和直接上下游。").Style(s.FontSize(12), s.TextColor(a.pal.muted))
			})
			return
		}
		body := func() {
			if pool != nil {
				if forgeItem != nil {
					a.forgeDetailBody(item, forgeItem, pool, items)
					return
				}
				a.forgePoolDetailBody(item, pool, items)
				return
			}
			ui.Column().Style(s.Width(s.Fill), s.NoShrink(true), s.Padding(14, 16, 16, 16), s.Gap(14)).Children(func() {
				a.craftDetailHead(item)
				a.craftDetailStats(item)
				a.craftDetailMaterials(item, items)
				a.craftDetailDesc(item)
				a.craftDetailUses(item, items)
			})
		}
		if stacked {
			body()
		} else {
			ui.ScrollView().TrackScroll(a.scrollState(detailKey)).Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0)).Children(body)
		}
	})
}

func (a *nativeApp) craftDetailHead(item *nativeCraftItem) {
	ui.Row().Style(s.Width(s.Fill), s.Align(s.Start), s.Gap(12)).Children(func() {
		a.image(nativeDataImagePath(item.Image), 56, 56, nativeInitial(item.Name))
		ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
			ui.Text(item.Name).Style(s.FontSize(20), s.FontWeight(s.Bold), s.LineHeight(1.25))
			ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Gap(4), s.Margin(5, 0, 0, 0)).Children(func() {
				if item.Tier != "" {
					a.craftDetailTag(item.Tier, false)
				}
				if item.Category != "" {
					a.craftDetailTag(item.Category, false)
				}
				for _, facility := range item.Facilities {
					a.craftDetailTag(facility, true)
				}
			})
		})
	})
}

func (a *nativeApp) craftDetailTag(text string, quiet bool) {
	background := a.pal.surface
	border := s.Transparent
	if quiet {
		background = s.Transparent
		border = a.pal.line
	}
	ui.Text(text).Style(s.FontSize(11), s.TextColor(a.pal.muted), s.NoWrap(true), s.Padding(1, 7), s.Radius(999), s.Background(background), s.BorderWidth(1), s.BorderColor(border))
}

func (a *nativeApp) craftDetailStats(item *nativeCraftItem) {
	info := a.craftInfo(item)
	time := a.craftTimeInfo(item)
	own := a.stock[item.Name]
	outputQty := item.OutputQty
	if outputQty <= 0 {
		outputQty = 1
	}
	rounds := "—"
	if info.HasInfo {
		rounds = craftRoundsText(info) + " 轮"
	}
	currentTip := "按当前加工提速折算"
	if time.Reduction > 0 {
		currentTip = fmt.Sprintf("初始 %s，耗时减少 %s%%", fmtDuration(time.Base), a.fmtCount(time.Reduction))
	}
	stats := [][3]string{
		{"拥有", a.fmtCount(own), ""},
		{"售价", priceText(item.SellPrice), "交易站挂牌卖价"},
		{"单轮产出", "×" + a.fmtCount(outputQty), ""},
		{"当前耗时", fmtDuration(time.Current), currentTip},
		{"初始耗时", fmtDuration(time.Base), ""},
		{"最多可做", rounds, ""},
	}
	ui.Column().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
		for start := 0; start < len(stats); start += 3 {
			begin := start
			ui.Row().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
				for i := begin; i < begin+3 && i < len(stats); i++ {
					a.craftDetailStat(stats[i][0], stats[i][1], stats[i][2], i == 3)
				}
			})
		}
	})
}

func (a *nativeApp) craftDetailStat(label, value, tip string, accent bool) {
	ui.Box().Style(s.Grow(1), s.MinWidth(0)).Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.Padding(8, 9), s.Gap(3), s.Background(a.pal.surface), s.Radius(10)).Children(func() {
			ui.Text(label).Style(s.FontSize(10.5), s.TextColor(a.pal.muted), s.NoWrap(true))
			attrs := []s.Attr{s.FontSize(14), s.FontWeight(s.Bold), s.LineHeight(1.35)}
			if accent {
				attrs = append(attrs, s.TextColor(a.pal.accent))
			}
			el := ui.Text(value).Style(attrs...)
			if tip != "" {
				el.Tooltip(tip)
			}
		})
	})
}

func (a *nativeApp) craftDetailSectionHead(title, count string) {
	ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(8)).Children(func() {
		ui.Text(title).Style(s.FontSize(13), s.FontWeight(s.Bold))
		if count != "" {
			ui.Text(count).Style(s.FontSize(11), s.TextColor(a.pal.muted), s.NoWrap(true))
		}
	})
}

func (a *nativeApp) craftDetailSectionBlock(body func()) {
	ui.Column().Style(s.Width(s.Fill), s.BorderColor(a.pal.line), s.Padding(14, 0, 0, 0), s.Gap(8), s.BorderWidth(1, 0, 0, 0)).Children(body)
}

func (a *nativeApp) craftDetailMaterials(item *nativeCraftItem, items []*nativeCraftItem) {
	count := ""
	if len(item.Materials) > 0 {
		count = fmt.Sprintf("%d 种材料", len(item.Materials))
	} else if len(item.MaterialOptions) > 0 {
		count = fmt.Sprintf("任选 1 种 · 共 %d 种", len(item.MaterialOptions))
	}
	a.craftDetailSectionBlock(func() {
		a.craftDetailSectionHead("配方 · 上游", count)
		if len(item.Materials) == 0 && len(item.MaterialOptions) > 0 {
			for i := range item.MaterialOptions {
				a.craftMaterialRow(item.MaterialOptions[i], i == len(item.MaterialOptions)-1, items)
			}
			return
		}
		if len(item.Materials) == 0 {
			ui.Text("无加工配方，直接获取。").Style(s.FontSize(12.5), s.TextColor(a.pal.muted), s.Padding(7, 0))
			return
		}
		for i := range item.Materials {
			a.craftMaterialRow(item.Materials[i], i == len(item.Materials)-1, items)
		}
	})
}

func (a *nativeApp) craftMaterialRow(material nativeMaterial, last bool, items []*nativeCraftItem) {
	have := a.stock[material.Name]
	need := material.Quantity
	short := have < need
	sub := "库存足够"
	if short {
		sub = "缺 " + a.fmtCount(need-have)
	}
	countColor := a.pal.muted
	if short {
		countColor = a.pal.accent
	}
	recipe := a.craftByName[material.Name]
	storageRow := a.storageRowByName(material.Name)
	clickable := recipe != nil || storageRow != nil
	cursor := s.CursorDefault
	if clickable {
		cursor = s.CursorPointer
	}
	borderWidth := float32(1)
	if last {
		borderWidth = float32(0)
	}
	rowAttrs := []s.Attr{
		s.Width(s.Fill), s.Padding(7, 4), s.Radius(9), s.Background(s.Transparent),
		s.BorderColor(a.pal.line), s.Align(s.Center), s.Gap(9), s.BorderWidth(0, 0, borderWidth, 0), s.Cursor(cursor),
	}
	if clickable {
		rowAttrs = append(rowAttrs, s.Hover(s.Background(mixColor(a.pal.accentSoft, a.pal.paper, 0.58))), ui.Animate(buttonPressMotion), s.Pressed(s.Scale(0.992)))
	}
	row := ui.ButtonBase().Style(rowAttrs...).Children(func() {
		a.image(a.storageImageByName(material.Name), 28, 28, nativeInitial(material.Name))
		ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
			ui.Text(material.Name).Style(s.FontSize(12.5), s.FontWeight(s.Bold))
			ui.Text(sub).Style(s.FontSize(10.5), s.TextColor(map[bool]s.Color{true: a.pal.accent, false: a.pal.muted}[short]))
		})
		ui.Row().Style(s.Align(s.Baseline), s.Gap(2)).Children(func() {
			haveColor := a.pal.ink
			if short {
				haveColor = a.pal.accent
			}
			ui.Text(a.fmtCount(have)).Style(s.FontSize(11.5), s.FontWeight(s.Bold), s.TextColor(haveColor))
			ui.Text(" / "+a.fmtCount(need)).Style(s.FontSize(11.5), s.TextColor(countColor))
		})
	})
	switch {
	case recipe != nil:
		row.Tooltip("查看 " + recipe.Name)
		row.OnClick(func() {
			a.jumpCraftTarget(recipe.ID, items)
		})
	case storageRow != nil:
		row.Tooltip("在仓库页查看 " + material.Name)
		row.OnClick(func() {
			a.openStorageItemByName(material.Name)
		})
	}
}

// openStorageItemByName 从加工详情跳到仓库中的同名物品；被搜索或分组藏住时先清筛选。
func (a *nativeApp) openStorageItemByName(name string) {
	if a.storageRowByName(name) == nil {
		return
	}
	visible := false
	for _, row := range a.filteredStorageRows() {
		if row.Item.Name == name {
			visible = true
			break
		}
	}
	if !visible {
		a.storage.query = ""
		a.storage.group = "all"
	}
	a.storage.selected = name
	a.storage.revealName = name
	a.storage.detailOpen.Set(true)
	a.setPage(nativePageStorage)
}

// jumpCraftTarget 在目标仍可见时只切换选中；被筛掉才清筛选后跳转。
func (a *nativeApp) jumpCraftTarget(id string, items []*nativeCraftItem) {
	for _, item := range items {
		if item.ID == id {
			if a.craft.selected != id {
				a.craft.selected = id
				a.playPanelEnter()
			}
			a.craft.forgeItemID = ""
			a.craft.revealID = id
			a.invalidate()
			return
		}
	}
	a.jumpToCraftItem(id)
}

func (a *nativeApp) craftDetailDesc(item *nativeCraftItem) {
	var detail nativeItemDetail
	if a.inventory != nil {
		detail = a.inventory.ItemDetails[item.OutputID]
	}
	a.craftDetailSectionBlock(func() {
		a.craftDetailSectionHead("说明", "")
		if detail.Desc != "" {
			ui.Text(detail.Desc).Style(s.FontSize(12.5), s.LineHeight(1.65))
		}
		if detail.SpecialDesc != "" {
			ui.Text(detail.SpecialDesc).Style(s.FontSize(12), s.TextColor(a.pal.muted), s.LineHeight(1.65), s.Padding(0, 0, 0, 9), s.BorderColor(a.pal.line), s.BorderWidth(0, 0, 0, 2))
		}
		if detail.Desc == "" && detail.SpecialDesc == "" {
			ui.Text("暂无说明。").Style(s.FontSize(12.5), s.TextColor(a.pal.muted), s.Padding(7, 0))
		}
	})
}

func (a *nativeApp) craftDetailUses(item *nativeCraftItem, items []*nativeCraftItem) {
	uses := a.craftUses(item.Name)
	cookUses := a.cookingUses(item.Name)
	count := ""
	if len(uses)+len(cookUses) > 0 {
		count = fmt.Sprintf("%d 条配方", len(uses)+len(cookUses))
	}
	a.craftDetailSectionBlock(func() {
		a.craftDetailSectionHead("用于 · 下游", count)
		if len(uses)+len(cookUses) == 0 {
			ui.Text("暂未被加工或烹饪配方使用。").Style(s.FontSize(12.5), s.TextColor(a.pal.muted), s.Padding(7, 0))
			return
		}
		for i, use := range uses {
			recipe := use
			last := i == len(uses)-1 && len(cookUses) == 0
			borderWidth := float32(1)
			if last {
				borderWidth = float32(0)
			}
			quantity := 0.0
			for _, material := range recipe.Materials {
				if material.Name == item.Name {
					quantity = material.Quantity
					break
				}
			}
			if quantity == 0 {
				for _, material := range recipe.MaterialOptions {
					if material.Name == item.Name {
						quantity = material.Quantity
						break
					}
				}
			}
			info := a.craftInfo(recipe)
			row := ui.ButtonBase().Style(s.Width(s.Fill), s.Padding(7, 4), s.Radius(9), s.Background(s.Transparent), s.BorderColor(a.pal.line), s.Align(s.Center), s.Gap(9), s.BorderWidth(0, 0, borderWidth, 0), s.Cursor(s.CursorPointer), s.Hover(s.Background(mixColor(a.pal.accentSoft, a.pal.paper, 0.58))), ui.Animate(buttonPressMotion), s.Pressed(s.Scale(0.992))).Tooltip("查看 " + recipe.Name).Children(func() {
				a.image(nativeDataImagePath(recipe.Image), 28, 28, nativeInitial(recipe.Name))
				ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
					ui.Text(recipe.Name).Style(s.FontSize(12.5), s.FontWeight(s.Bold))
					ui.Text(fallback(nativeJoin(recipe.Facilities, " · "), "加工")).Style(s.FontSize(10.5), s.TextColor(a.pal.muted))
				})
				ui.Text("×"+a.fmtCount(quantity)).Style(s.FontSize(11.5), s.TextColor(a.pal.muted), s.NoWrap(true))
				stateColor := a.pal.muted
				if info.HasInfo && info.Rounds <= 0 {
					stateColor = a.pal.accent
				}
				ui.Text(craftStateText(info)).Style(s.FontSize(11), s.TextColor(stateColor), s.Width(34), s.TextAlign(s.End))
			})
			row.OnClick(func() {
				a.jumpCraftTarget(recipe.ID, items)
			})
		}
		for i, use := range cookUses {
			cook := use
			borderWidth := float32(1)
			if i == len(cookUses)-1 {
				borderWidth = float32(0)
			}
			cookSub := nativeJoin([]string{"烹饪", cook.Food.Category}, " · ")
			row := ui.ButtonBase().Style(s.Width(s.Fill), s.Padding(7, 4), s.Radius(9), s.Background(s.Transparent), s.BorderColor(a.pal.line), s.Align(s.Center), s.Gap(9), s.BorderWidth(0, 0, borderWidth, 0), s.Cursor(s.CursorPointer), s.Hover(s.Background(mixColor(a.pal.accentSoft, a.pal.paper, 0.58))), ui.Animate(buttonPressMotion), s.Pressed(s.Scale(0.992))).Tooltip("在烹饪页查看 " + cook.Food.Name).Children(func() {
				a.image(nativeDataImagePath(cook.Food.Image), 28, 28, nativeInitial(cook.Food.Name))
				ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
					ui.Text(cook.Food.Name).Style(s.FontSize(12.5), s.FontWeight(s.Bold))
					ui.Text(cookSub).Style(s.FontSize(10.5), s.TextColor(a.pal.muted))
				})
				ui.Text("×"+a.fmtCount(cook.Quantity)).Style(s.FontSize(11.5), s.TextColor(a.pal.muted), s.NoWrap(true))
				ui.Text("料理").Style(s.FontSize(11), s.TextColor(a.pal.muted), s.NoWrap(true), s.Padding(2, 7), s.Radius(999), s.Background(a.pal.surface))
			})
			row.OnClick(func() {
				a.openDishByID(cook.Food.ID)
			})
		}
	})
}

type craftTime struct {
	Base      float64
	Current   float64
	Reduction float64
	Speed     float64
}
