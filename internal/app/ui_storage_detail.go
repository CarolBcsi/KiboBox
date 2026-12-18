package app

import (
	"fmt"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func (a *nativeApp) storageDetail(rows []nativeStorageRow, width, maxHeight float32, stacked bool) {
	ui.Shortcut(0, ui.KeyEscape, func() {
		if a.page.Peek() == nativePageStorage && a.storage.detailOpen.Peek() && !a.settingsOpen.Peek() {
			a.storage.selected = ""
			a.storage.detailOpen.Set(false)
			a.invalidate()
		}
	})
	var row *nativeStorageRow
	for i := range rows {
		if rows[i].Item.Name == a.storage.selected {
			row = &rows[i]
			break
		}
	}
	detailKey := "storage-detail:empty"
	if row != nil {
		detailKey = "storage-detail:" + row.Item.Name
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
	ui.Column().Style(panelAttrs...).Label("storage-detail-panel").Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Padding(12, 16), s.Align(s.Center), s.BorderColor(a.pal.line), s.BorderWidth(0, 0, 1, 0)).Children(func() {
			ui.Text("物品详情").Style(s.FontSize(12), s.TextColor(a.pal.muted))
			ui.Box().Style(s.Grow(1))
			a.detailCloseButton(func() {
				a.storage.selected = ""
				a.storage.detailOpen.Set(false)
				a.invalidate()
			})
		})
		if row == nil {
			ui.Column().Style(s.Justify(s.Center), s.Gap(8), s.Padding(24, 16)).Children(func() {
				ui.Text("选择一个物品").Style(s.FontSize(18), s.FontWeight(s.Bold))
				ui.Text("点左侧卡片或列表行，查看库存、说明和直接上下游。").Style(s.FontSize(12), s.TextColor(a.pal.muted))
			})
			return
		}
		body := func() {
			ui.Column().Style(s.Width(s.Fill), s.NoShrink(true), s.Padding(14, 16, 16, 16), s.Gap(14)).Children(func() {
				a.storageDetailHead(row)
				a.storageDetailStats(row)
				a.storageDetailDesc(row)
				a.storageDetailUsage(row)
				a.storageDetailUpstream(row, rows)
				a.storageDetailDownstream(row, rows)
			})
		}
		if stacked {
			body()
		} else {
			ui.ScrollView().TrackScroll(a.scrollState(detailKey)).Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0)).Children(body)
		}
	})
}

func (a *nativeApp) storageDetailHead(row *nativeStorageRow) {
	ui.Row().Style(s.Width(s.Fill), s.Align(s.Start), s.Gap(12)).Children(func() {
		a.image(a.storageIcon(row), 56, 56, nativeInitial(row.Item.Name))
		ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
			if a.storage.detailNameSig == nil {
				a.storage.detailNameSig = ui.NewSignal(row.Item.Name)
			} else if a.storage.detailNameSig.Peek() != row.Item.Name {
				a.storage.detailNameSig.Set(row.Item.Name)
			}
			ui.TextInputBase(a.storage.detailNameSig).ReadOnly(true).Label("storage-detail-name").Style(
				s.Width(s.Fill), s.Padding(0), s.Background(s.Transparent), s.BorderWidth(0),
				s.FontSize(20), s.FontWeight(s.Bold), s.TextColor(a.pal.ink),
			)
			ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Gap(4), s.Margin(5, 0, 0, 0)).Children(func() {
				a.storageDetailTag(fallback(row.Group, "其他"), false)
				if row.Item.Rarity > 0 {
					a.storageDetailTag(fmt.Sprintf("%d 星", row.Item.Rarity), false)
				}
				if row.FromSeed {
					a.storageDetailTag("种子仓", true)
				}
			})
		})
	})
}

func (a *nativeApp) storageDetailTag(text string, quiet bool) {
	background := a.pal.surface
	border := s.Transparent
	if quiet {
		background = s.Transparent
		border = a.pal.line
	}
	ui.Text(text).Style(s.FontSize(11), s.TextColor(a.pal.muted), s.NoWrap(true), s.Padding(1, 7), s.Radius(999), s.Background(background), s.BorderWidth(1), s.BorderColor(border))
}

func (a *nativeApp) storageDetailStats(row *nativeStorageRow) {
	have := a.stock[row.Item.Name]
	if have <= 0 {
		have = row.Count
	}
	ui.Row().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
		a.storageDetailStat("拥有", a.fmtCount(have))
		a.storageDetailStat("用途分组", fallback(row.Group, "—"))
		a.storageDetailStat("稀有度", rarityText(row.Item.Rarity))
	})
}

func (a *nativeApp) storageDetailStat(label, value string) {
	ui.Box().Style(s.Grow(1), s.MinWidth(0)).Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.Padding(8, 9), s.Gap(3), s.Background(a.pal.surface), s.Radius(10)).Children(func() {
			ui.Text(label).Style(s.FontSize(10.5), s.TextColor(a.pal.muted), s.NoWrap(true))
			ui.Text(value).Style(s.FontSize(14), s.FontWeight(s.Bold), s.LineHeight(1.35))
		})
	})
}

func (a *nativeApp) storageSection(title, count string) {
	ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(8)).Children(func() {
		ui.Text(title).Style(s.FontSize(13), s.FontWeight(s.Bold))
		if count != "" {
			ui.Text(count).Style(s.FontSize(11), s.TextColor(a.pal.muted), s.NoWrap(true))
		}
	})
}

func (a *nativeApp) storageSectionBlock(body func()) {
	ui.Column().Style(s.Width(s.Fill), s.BorderColor(a.pal.line), s.Padding(14, 0, 0, 0), s.Gap(8), s.BorderWidth(1, 0, 0, 0)).Children(body)
}

func (a *nativeApp) storageDetailDesc(row *nativeStorageRow) {
	var detail nativeItemDetail
	craft := a.craftByName[row.Item.Name]
	if a.inventory != nil {
		detail = a.inventory.ItemDetails[fmt.Sprint(row.Item.ID)]
		if detail.Desc == "" && detail.SpecialDesc == "" && craft != nil {
			if fallbackDetail, ok := a.inventory.ItemDetails[craft.OutputID]; ok {
				detail = fallbackDetail
			}
		}
	}
	food := a.foodByName(row.Item.Name)
	descText := detail.Desc
	if descText == "" && food != nil && food.Effect != "" {
		descText = food.Effect
	}
	a.storageSectionBlock(func() {
		a.storageSection("说明", "")
		if descText != "" {
			ui.Text(descText).Style(s.FontSize(12.5), s.LineHeight(1.65))
		}
		if detail.SpecialDesc != "" {
			ui.Text(detail.SpecialDesc).Style(s.FontSize(12), s.TextColor(a.pal.muted), s.LineHeight(1.65), s.Padding(0, 0, 0, 9), s.BorderColor(a.pal.line), s.BorderWidth(0, 0, 0, 2))
		}
		if food != nil && len(food.Sources) > 0 {
			ui.Text("来源："+strings.Join(food.Sources, " · ")).Style(s.FontSize(12), s.TextColor(a.pal.muted), s.LineHeight(1.65), s.Padding(0, 0, 0, 9), s.BorderColor(a.pal.line), s.BorderWidth(0, 0, 0, 2))
		}
		if descText == "" && detail.SpecialDesc == "" && (food == nil || len(food.Sources) == 0) {
			ui.Text("暂无说明。").Style(s.FontSize(12.5), s.TextColor(a.pal.muted), s.Padding(7, 0))
		}
	})
}

func (a *nativeApp) storageDetailUsage(row *nativeStorageRow) {
	a.storageSectionBlock(func() {
		a.storageSection("用途", "")
		ui.Text(fallback(row.Usage, "—")).Style(s.FontSize(12.5), s.LineHeight(1.6))
		if row.FromSeed {
			ui.Text("这是种子仓里的种子，可在家园田里播种。").Style(s.FontSize(12.5), s.TextColor(a.pal.muted))
		}
	})
}

func (a *nativeApp) storageDetailUpstream(row *nativeStorageRow, rows []nativeStorageRow) {
	materials := []nativeMaterial{}
	optionMode := false
	craft := a.craftByName[row.Item.Name]
	food := a.foodByName(row.Item.Name)
	if craft != nil {
		materials = craft.Materials
		if len(materials) == 0 && len(craft.MaterialOptions) > 0 {
			// 任选其一配方（元素微粒转化），与加工页详情保持一致。
			materials = craft.MaterialOptions
			optionMode = true
		}
	} else if food != nil && len(food.Recipes) > 0 {
		for _, requirement := range food.Recipes[0].Required {
			materials = append(materials, nativeMaterial{Name: requirement.Name, Quantity: requirement.Quantity})
		}
	}
	count := ""
	if optionMode {
		count = fmt.Sprintf("任选 1 种 · 共 %d 种", len(materials))
	} else if len(materials) > 0 {
		count = fmt.Sprintf("%d 种材料", len(materials))
	}
	a.storageSectionBlock(func() {
		a.storageSection("配方 · 上游", count)
		if len(materials) == 0 {
			message := "基础材料，没有可追溯的加工配方。"
			switch {
			case row.FromSeed:
				message = "种子 · 播种获取。"
			case len(a.cookingUses(row.Item.Name)) > 0:
				message = "基础食材，没有加工配方，可直接用于烹饪。"
			}
			ui.Text(message).Style(s.FontSize(12.5), s.TextColor(a.pal.muted), s.Padding(7, 0))
			return
		}
		for i, material := range materials {
			a.storageMaterialRow(material, i == len(materials)-1, rows)
		}
	})
}

func (a *nativeApp) storageMaterialRow(material nativeMaterial, last bool, rows []nativeStorageRow) {
	have := a.stock[material.Name]
	short := have < material.Quantity
	countColor := a.pal.muted
	haveColor := a.pal.ink
	if short {
		countColor = a.pal.accent
		haveColor = a.pal.accent
	}
	inStorage := a.storageRowByName(material.Name) != nil
	craftTarget := a.craftByName[material.Name]
	foodTarget := a.foodByName(material.Name)
	clickable := inStorage || craftTarget != nil || foodTarget != nil
	attrs := []s.Attr{s.Width(s.Fill), s.Padding(7, 4), s.Radius(9), s.Background(s.Transparent), s.BorderColor(a.pal.line), s.Align(s.Center), s.Gap(9), s.BorderWidth(0, 0, borderBottom(last), 0)}
	if clickable {
		attrs = append(attrs, s.Cursor(s.CursorPointer), s.Hover(s.Background(mixColor(a.pal.accentSoft, a.pal.paper, 0.58))), ui.Animate(buttonPressMotion), s.Pressed(s.Scale(0.992)))
	} else {
		attrs = append(attrs, s.Cursor(s.CursorDefault))
	}
	container := ui.ButtonBase().Style(attrs...).Children(func() {
		a.image(a.storageImageByName(material.Name), 28, 28, nativeInitial(material.Name))
		ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
			ui.Text(material.Name).Style(s.FontSize(12.5), s.FontWeight(s.Bold))
			sub := "库存足够"
			if short {
				sub = "缺 " + a.fmtCount(material.Quantity-have)
			}
			ui.Text(sub).Style(s.FontSize(10.5), s.TextColor(map[bool]s.Color{true: a.pal.accent, false: a.pal.muted}[short]))
		})
		ui.Row().Style(s.Align(s.Baseline), s.Gap(2)).Children(func() {
			ui.Text(a.fmtCount(have)).Style(s.FontSize(11.5), s.FontWeight(s.Bold), s.TextColor(haveColor))
			ui.Text(" / "+a.fmtCount(material.Quantity)).Style(s.FontSize(11.5), s.TextColor(countColor))
		})
	})
	if !clickable {
		return
	}
	container.Tooltip("查看 " + material.Name)
	container.OnClick(func() {
		a.goToStorageOrTarget(material.Name, rows)
	})
}

// goToStorageOrTarget 对标 main 的 goToStorageItem：目标在仓库里就留在仓库页选中并滚动，
// 否则依次回退到加工页或烹饪页。
func (a *nativeApp) goToStorageOrTarget(name string, rows []nativeStorageRow) {
	if a.storageRowByName(name) != nil {
		visible := false
		for _, candidate := range rows {
			if candidate.Item.Name == name {
				visible = true
				break
			}
		}
		if !visible {
			a.storage.group = "all"
			a.storage.query = ""
		}
		changed := a.storage.selected != name || !a.storage.detailOpen.Get()
		a.storage.selected = name
		a.storage.revealName = name
		a.storage.detailOpen.Set(true)
		if changed {
			a.playPanelEnter()
		}
		a.invalidate()
		return
	}
	if craftTarget := a.craftByName[name]; craftTarget != nil {
		a.jumpToCraftItem(craftTarget.ID)
		return
	}
	if foodTarget := a.foodByName(name); foodTarget != nil {
		a.openDishByID(foodTarget.ID)
	}
}

type storageCookUse struct {
	Food     nativeFood
	Quantity float64
}

func (a *nativeApp) cookingUses(name string) []storageCookUse {
	if a.homestead == nil {
		return nil
	}
	out := []storageCookUse{}
	seen := map[string]bool{}
	for _, food := range a.homestead.Foods {
		if food.ID == "" || seen[food.ID] {
			continue
		}
		for _, recipe := range food.Recipes {
			for _, requirement := range recipe.Required {
				if requirement.Name != name {
					continue
				}
				seen[food.ID] = true
				out = append(out, storageCookUse{Food: food, Quantity: requirement.Quantity})
				break
			}
			if seen[food.ID] {
				break
			}
		}
	}
	return out
}

func (a *nativeApp) storageDetailDownstream(row *nativeStorageRow, rows []nativeStorageRow) {
	uses := a.craftUses(row.Item.Name)
	cookUses := a.cookingUses(row.Item.Name)
	count := ""
	if len(uses)+len(cookUses) > 0 {
		count = fmt.Sprintf("%d 条配方", len(uses)+len(cookUses))
	}
	a.storageSectionBlock(func() {
		a.storageSection("用于 · 下游", count)
		if len(uses)+len(cookUses) == 0 {
			ui.Text("没有直接下游，可能是成品或收藏品。").Style(s.FontSize(12.5), s.TextColor(a.pal.muted), s.Padding(7, 0))
			return
		}
		for i, use := range uses {
			quantity := 0.0
			for _, material := range use.Materials {
				if material.Name == row.Item.Name {
					quantity = material.Quantity
					break
				}
			}
			if quantity == 0 {
				for _, material := range use.MaterialOptions {
					if material.Name == row.Item.Name {
						quantity = material.Quantity
						break
					}
				}
			}
			craftUse := use
			last := i == len(uses)-1 && len(cookUses) == 0
			b := ui.ButtonBase().Style(s.Width(s.Fill), s.Padding(7, 4), s.Radius(9), s.Background(s.Transparent), s.BorderColor(a.pal.line), s.Align(s.Center), s.Gap(9), s.BorderWidth(0, 0, borderBottom(last), 0), s.Cursor(s.CursorPointer), s.Hover(s.Background(mixColor(a.pal.accentSoft, a.pal.paper, 0.58))), ui.Animate(buttonPressMotion), s.Pressed(s.Scale(0.992))).Tooltip("查看 " + craftUse.Name).Children(func() {
				a.image(nativeDataImagePath(craftUse.Image), 28, 28, nativeInitial(craftUse.Name))
				ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
					ui.Text(craftUse.Name).Style(s.FontSize(12.5), s.FontWeight(s.Bold))
					ui.Text(fallback(nativeJoin(craftUse.Facilities, " · "), "加工")).Style(s.FontSize(10.5), s.TextColor(a.pal.muted))
				})
				ui.Text("×"+a.fmtCount(quantity)).Style(s.FontSize(11.5), s.TextColor(a.pal.muted), s.NoWrap(true))
				ui.Text("加工").Style(s.FontSize(11), s.TextColor(a.pal.muted), s.Width(34), s.TextAlign(s.End))
			})
			b.OnClick(func() {
				a.goToStorageOrTarget(craftUse.Name, rows)
			})
		}
		for i, use := range cookUses {
			cook := use
			last := i == len(cookUses)-1
			cookSub := nativeJoin([]string{"烹饪", cook.Food.Category}, " · ")
			c := ui.ButtonBase().Style(s.Width(s.Fill), s.Padding(7, 4), s.Radius(9), s.Background(s.Transparent), s.BorderColor(a.pal.line), s.Align(s.Center), s.Gap(9), s.BorderWidth(0, 0, borderBottom(last), 0), s.Cursor(s.CursorPointer), s.Hover(s.Background(mixColor(a.pal.accentSoft, a.pal.paper, 0.58))), ui.Animate(buttonPressMotion), s.Pressed(s.Scale(0.992))).Tooltip("在烹饪页查看 " + cook.Food.Name).Children(func() {
				a.image(nativeDataImagePath(cook.Food.Image), 28, 28, nativeInitial(cook.Food.Name))
				ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
					ui.Text(cook.Food.Name).Style(s.FontSize(12.5), s.FontWeight(s.Bold))
					ui.Text(cookSub).Style(s.FontSize(10.5), s.TextColor(a.pal.muted))
				})
				ui.Text("×"+a.fmtCount(cook.Quantity)).Style(s.FontSize(11.5), s.TextColor(a.pal.muted), s.NoWrap(true))
				ui.Text("料理").Style(s.FontSize(11), s.TextColor(a.pal.muted), s.NoWrap(true), s.Padding(2, 7), s.Radius(999), s.Background(a.pal.surface))
			})
			c.OnClick(func() {
				a.openDishByID(cook.Food.ID)
			})
		}
	})
}
