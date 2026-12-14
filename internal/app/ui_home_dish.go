package app

import (
	"fmt"
	"math"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func (a *nativeApp) dishPanel(row *cookFoodRow, width, maxHeight float32, stacked bool) {
	ui.Shortcut(0, ui.KeyEscape, func() {
		if a.page.Peek() == nativePageHome && a.homeState.selected != "" &&
			!a.homeState.productionOpen.Peek() && !a.settingsOpen.Peek() {
			a.homeState.selected = ""
			a.invalidate()
		}
	})
	detailKey := "home-detail:empty"
	if row != nil {
		detailKey = "home-detail:" + row.Food.ID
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
	ui.Column().Style(panelAttrs...).Label("home-detail-panel").Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Padding(12, 16), s.Align(s.Center), s.BorderColor(a.pal.line), s.BorderWidth(0, 0, 1, 0)).Children(func() {
			ui.Text("料理详情").Style(s.FontSize(12), s.TextColor(a.pal.muted))
			ui.Box().Style(s.Grow(1))
			a.detailCloseButton(func() {
				a.homeState.selected = ""
				a.invalidate()
			})
		})
		body := func() {
			ui.Column().Style(s.Width(s.Fill), s.NoShrink(true), s.Padding(14, 16, 18, 16), s.Gap(12)).Children(func() {
				a.dishHero(row)
				a.dishFlags(row)
				a.dishInfoSection(row)
				a.dishCraftSection(row)
				a.dishMaterialSection(row)
				a.dishShortageSection(row)
			})
		}
		if stacked {
			body()
		} else {
			ui.ScrollView().TrackScroll(a.scrollState(detailKey)).Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0)).Children(body)
		}
	})
}

func (a *nativeApp) dishHero(row *cookFoodRow) {
	ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(12), s.Padding(14, 16), s.MinHeight(120), s.Background(a.pal.accentSoft), s.Radius(14)).Children(func() {
		ui.Column().Style(s.Grow(1), s.MinWidth(0)).Children(func() {
			ui.Text("料理 · "+cookTierLabel(row.Food.TierLevel)).Style(s.FontSize(11), s.FontWeight(s.Bold), s.TextColor(a.pal.accent))
			ui.Text(row.Food.Name).Style(s.FontSize(19), s.FontWeight(s.Bold), s.LineHeight(1.3), s.Margin(4, 0, 5, 0))
			meta := fmt.Sprintf("售价 %s 币", a.fmtCount(row.EffectivePrice))
			if row.MarketMult > 1 {
				meta = fmt.Sprintf("售价 %s 币 · 原价 %s 币", a.fmtCount(row.EffectivePrice), a.fmtCount(row.BasePrice))
			}
			ui.Text(meta).Style(s.FontSize(12), s.TextColor(a.pal.muted), s.Margin(0, 0, 8, 0))
			ui.Row().Style(s.Wrap(true), s.Gap(5)).Children(func() {
				if row.MarketMult > 1 {
					tag := "行情"
					if row.MatchedTag != "" {
						tag = row.MatchedTag
					}
					ui.Textf("%s ×%s", tag, cookMultText(row.MarketMult)).Style(s.FontSize(11), s.FontWeight(s.Bold), s.TextColor(a.pal.accent), s.Padding(1, 7), s.Radius(999), s.Background(mixColor(a.pal.paper, a.pal.accentSoft, 0.72)))
				}
				label := "含辅料"
				if row.IsPureFarm {
					label = "纯种植"
				}
				ui.Text(label).Style(s.FontSize(11), s.FontWeight(s.Bold), s.TextColor(a.pal.accent), s.Padding(1, 7), s.Radius(999), s.Background(mixColor(a.pal.paper, a.pal.accentSoft, 0.72)))
			})
		})
		if imgPath := nativeDataImagePath(row.Food.Image); imgPath != "" {
			ui.Box().Style(s.Width(92), s.Height(92), s.NoShrink(true)).Children(func() {
				a.image(imgPath, 92, 92, "")
			})
		} else {
			a.dishPlaceholder(92, 14, 40)
		}
	})
}

func (a *nativeApp) dishThumb(path, name string, size, radius float32) {
	if imgPath := nativeDataImagePath(path); imgPath != "" {
		ui.Box().Style(s.Width(size), s.Height(size), s.Background(a.pal.canvas), s.Radius(radius), s.Overflow(s.Clip)).Children(func() {
			a.image(imgPath, size, size, "")
		})
		return
	}
	a.dishPlaceholder(size, radius, 22)
}

func (a *nativeApp) dishPlaceholder(size, radius, iconSize float32) {
	ui.Row().Style(
		s.Width(size), s.Height(size), s.NoShrink(true),
		s.Align(s.Center), s.Justify(s.Center),
		s.Background(a.pal.canvas), s.BorderWidth(1), s.BorderColor(a.pal.line), s.Radius(radius),
	).Tooltip("资料站暂无图标").Children(func() {
		ui.Icon(iconDishEmpty).Style(s.Width(iconSize), s.Height(iconSize), s.TextColor(mixColor(a.pal.muted, a.pal.line, 0.55)))
	})
}

func (a *nativeApp) dishFlags(row *cookFoodRow) {
	ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Gap(6)).Children(func() {
		a.dishFlag("每块\u00a0", fmt.Sprintf("%.1f", row.CoinsPerPlotHour), "\u00a0币/田·时")
		if row.ValueMultiplier > 0 {
			a.dishFlag("加工增值\u00a0", fmt.Sprintf("%.2f×", row.ValueMultiplier), "")
		}
		if row.InventoryCraftable > 0 {
			a.dishFlag("库存可做\u00a0", a.fmtCount(row.InventoryCraftable), "\u00a0份")
		} else {
			a.dishFlag("库存不足一份", "", "")
		}
	})
}

func (a *nativeApp) dishFlag(label, value, suffix string) {
	ui.Row().Style(s.Align(s.Center), s.Padding(2, 9), s.Radius(7), s.Background(a.pal.canvas)).Children(func() {
		ui.Text(label).Style(s.FontSize(11.5), s.TextColor(a.pal.muted))
		if value != "" {
			ui.Text(value).Style(s.FontSize(11.5), s.FontWeight(s.Bold), s.TextColor(a.pal.ink))
		}
		if suffix != "" {
			ui.Text(suffix).Style(s.FontSize(11.5), s.TextColor(a.pal.muted))
		}
	})
}

func (a *nativeApp) dishInfoSection(row *cookFoodRow) {
	plan := a.recipePlan(row.Food.ID, 1, false)
	ui.Column().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
		ui.Text("烹制参数").Style(s.FontSize(13), s.FontWeight(s.Bold), s.TextColor(a.pal.accent))
		info := [][2]string{
			{"售价", a.fmtCount(row.EffectivePrice) + " 币"},
		}
		if row.MarketMult > 1 {
			info = append(info, [2]string{"原价", a.fmtCount(row.BasePrice) + " 币"})
		}
		info = append(info,
			[2]string{"单份耗田", cookPlotHoursText(row.TotalPlotHours)},
			[2]string{"烹饪耗时", cookDurationText(row.CookSec)},
		)
		materials := "无配方数据"
		if plan != nil {
			materials = fmt.Sprintf("%d 种", len(plan.Rows))
		}
		info = append(info, [2]string{"配方材料", materials})
		var crops []string
		for _, crop := range row.Crops {
			crops = append(crops, crop.Name)
		}
		for i := 0; i < len(info); i += 2 {
			begin := i
			ui.Row().Style(s.Width(s.Fill), s.Gap(14)).Children(func() {
				for j := begin; j < begin+2 && j < len(info); j++ {
					a.dishInfoCell(info[j][0], info[j][1])
				}
			})
		}
		a.dishInfoWide("主料", fallback(strings.Join(crops, " · "), "—"))
	})
}

func (a *nativeApp) dishInfoCell(label, value string) {
	ui.Box().Style(s.Grow(1), s.MinWidth(0)).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8), s.Padding(7, 0), s.BorderColor(a.pal.line), s.BorderWidth(0, 0, 1, 0)).Children(func() {
			ui.Text(label).Style(s.Width(72), s.FontSize(12), s.TextColor(a.pal.muted), s.NoWrap(true))
			ui.Text(value).Style(s.Grow(1), s.FontSize(13))
		})
	})
}

func (a *nativeApp) dishInfoWide(label, value string) {
	ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8), s.Padding(7, 0), s.BorderColor(a.pal.line), s.BorderWidth(0, 0, 1, 0)).Children(func() {
		ui.Text(label).Style(s.Width(72), s.FontSize(12), s.TextColor(a.pal.muted), s.NoWrap(true))
		ui.Text(value).Style(s.Grow(1), s.FontSize(13))
	})
}

func (a *nativeApp) dishCraftSection(row *cookFoodRow) {
	ui.Column().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
		ui.Text("制作份数").Style(s.FontSize(13), s.FontWeight(s.Bold), s.TextColor(a.pal.accent))
		ui.Row().Style(s.Width(s.Fill), s.Padding(10, 12), s.Gap(14), s.Background(a.pal.paper), s.BorderWidth(1), s.BorderColor(a.pal.line), s.Radius(14), s.Align(s.Center), s.Wrap(true)).Children(func() {
			ui.Row().Style(s.Align(s.Center), s.Gap(6)).Children(func() {
				ui.Text("份数").Style(s.FontSize(13), s.TextColor(a.pal.muted), s.NoWrap(true))
				ui.Box().Style(s.Width(60), s.NoShrink(true)).Children(func() {
					a.numberField("crafts", &a.homeState.crafts, 1, 999, 52, 13, 30, 8, 4)
				})
			})
			deductSig := ui.NewSignal(a.homeState.deduct)
			ui.Checkbox(deductSig, "抵扣库存")
			ui.Effect(func() {
				if v := deductSig.Get(); v != a.homeState.deduct {
					a.homeState.deduct = v
					a.invalidate()
				}
			})
			ui.Textf("合计 %s · %s 币", cookPlotHoursText(row.TotalPlotHours*a.homeState.crafts),
				a.fmtCount(row.EffectivePrice*a.homeState.crafts)).Style(s.Grow(1), s.FontSize(12), s.TextColor(a.pal.muted), s.TextAlign(s.End), s.NoWrap(true))
		})
	})
}

func (a *nativeApp) dishMaterialSection(row *cookFoodRow) {
	plan := a.recipePlan(row.Food.ID, a.homeState.crafts, a.homeState.deduct)
	ui.Column().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
		ui.Text("配方材料").Style(s.FontSize(13), s.FontWeight(s.Bold), s.TextColor(a.pal.accent))
		if plan == nil {
			ui.Text("这个料理没有配方数据。").Style(s.FontSize(12), s.TextColor(a.pal.muted))
			return
		}
		ui.Column().Style(s.Width(s.Fill), s.BorderWidth(1), s.BorderColor(a.pal.line), s.Radius(14), s.Overflow(s.Clip)).Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.Height(38), s.Align(s.Center), s.Background(a.pal.paper), s.BorderColor(a.pal.line), s.BorderWidth(0, 0, 1, 0)).Children(func() {
				a.dishHeadCell("材料", 46, false)
				a.dishHeadCell("需要", 18, true)
				a.dishHeadCell("库存", 18, true)
				a.dishHeadCell("还缺", 18, true)
			})
			for i, item := range plan.Rows {
				need := item.Qty
				stock := 0.0
				missing := 0.0
				if a.homeState.deduct {
					for _, req := range row.Food.Recipes[0].Required {
						if req.Name == item.Name {
							stock = a.cookStock[req.ID]
							break
						}
					}
					missing = math.Max(0, need-stock)
				}
				tip, onJump := a.dishMaterialJump(item.Name)
				a.dishTableRow(i == len(plan.Rows)-1, tip, onJump, func() {
					a.dishCell(item.Name, 46, false)
					a.dishCell(cookFmtQty(need), 18, true)
					stockText := "—"
					if a.homeState.deduct {
						stockText = cookFmtQty(stock)
					}
					a.dishCell(stockText, 18, true)
					missingText := "—"
					if a.homeState.deduct && missing > 0 {
						missingText = cookFmtQty(missing)
					}
					ui.Box().Style(s.Grow(18), s.Padding(11, 14)).Children(func() {
						attrs := []s.Attr{s.FontSize(13), s.TextAlign(s.End), s.NoWrap(true)}
						if a.homeState.deduct && missing > 0 {
							attrs = append(attrs, s.TextColor(a.pal.accent), s.FontWeight(s.Bold))
						}
						ui.Text(missingText).Style(attrs...)
					})
				})
			}
		})
	})
}

func (a *nativeApp) dishHeadCell(text string, percent float32, right bool) {
	boxAttrs := []s.Attr{s.Grow(percent), s.Padding(10, 14)}
	if right {
		boxAttrs = append(boxAttrs, s.Align(s.End))
	}
	ui.Box().Style(boxAttrs...).Children(func() {
		textAttrs := []s.Attr{s.FontSize(12), s.FontWeight(s.Bold), s.TextColor(a.pal.muted), s.NoWrap(true), s.Ellipsis(text)}
		if right {
			textAttrs = append(textAttrs, s.TextAlign(s.End))
		}
		ui.Text(text).Style(textAttrs...)
	})
}

func (a *nativeApp) dishCell(text string, percent float32, right bool) {
	boxAttrs := []s.Attr{s.Grow(percent), s.Padding(11, 14)}
	if right {
		boxAttrs = append(boxAttrs, s.Align(s.End))
	}
	ui.Box().Style(boxAttrs...).Children(func() {
		textAttrs := []s.Attr{s.FontSize(13), s.NoWrap(true), s.Ellipsis(text)}
		if right {
			textAttrs = append(textAttrs, s.TextAlign(s.End))
		}
		ui.Text(text).Style(textAttrs...)
	})
}

func (a *nativeApp) dishShortageSection(row *cookFoodRow) {
	plan := a.recipePlan(row.Food.ID, a.homeState.crafts, a.homeState.deduct)
	ui.Column().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
		ui.Text("缺料的底层来源").Style(s.FontSize(13), s.FontWeight(s.Bold), s.TextColor(a.pal.accent))
		if plan == nil {
			return
		}
		if len(plan.Shortage) == 0 {
			ui.Text("库存够做，没有缺料。").Style(s.FontSize(12), s.TextColor(a.pal.muted), s.Padding(6, 0))
			return
		}
		ui.Column().Style(s.Width(s.Fill), s.BorderWidth(1), s.BorderColor(a.pal.line), s.Radius(14), s.Overflow(s.Clip)).Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.Height(38), s.Align(s.Center), s.Background(a.pal.paper), s.BorderColor(a.pal.line), s.BorderWidth(0, 0, 1, 0)).Children(func() {
				a.dishHeadCell("材料", 56, false)
				a.dishHeadCell("类型", 22, false)
				a.dishHeadCell("还缺", 22, true)
			})
			for i, item := range plan.Shortage {
				kind := "材料"
				switch item.Kind {
				case "crop":
					kind = "作物"
				case "semi":
					kind = "半成品"
				}
				tip, onJump := a.dishMaterialJump(item.Name)
				a.dishTableRow(i == len(plan.Shortage)-1, tip, onJump, func() {
					a.dishCell(item.Name, 56, false)
					a.dishCell(kind, 22, false)
					a.dishCell(cookFmtQty(item.Qty), 22, true)
				})
			}
		})
	})
}

func (a *nativeApp) dishTableRow(last bool, tip string, onClick func(), body func()) {
	baseAttrs := []s.Attr{
		s.Width(s.Fill), s.Height(40), s.Padding(0), s.Align(s.Center),
		s.Background(s.Transparent), s.BorderColor(a.pal.line), s.BorderWidth(0, 0, borderBottom(last), 0),
	}
	if onClick == nil {
		ui.Row().Style(baseAttrs...).Children(body)
		return
	}
	baseAttrs = append(baseAttrs,
		s.Cursor(s.CursorPointer),
		s.Hover(s.Background(mixColor(a.pal.accentSoft, a.pal.paper, 0.58))),
		ui.Animate(buttonPressMotion),
		s.Pressed(s.Scale(0.992)),
	)
	btn := ui.ButtonBase().Style(baseAttrs...).Children(body)
	if tip != "" {
		btn.Tooltip(tip)
	}
	btn.OnClick(onClick)
}

// dishMaterialJump 为料理详情的配方材料与缺料来源查找可跳转的目标：
// 优先跳加工产物，其次跳仓库库存，再其次跳烹饪「种子」筛选对应作物，最后回退到其他料理。
func (a *nativeApp) dishMaterialJump(name string) (string, func()) {
	if name == "" {
		return "", nil
	}
	if recipe := a.craftByName[name]; recipe != nil {
		id := recipe.ID
		return "在加工页查看 " + recipe.Name, func() {
			a.jumpToCraftItem(id)
		}
	}
	if a.storageRowByName(name) != nil {
		target := name
		return "在仓库页查看 " + target, func() {
			a.openStorageItemByName(target)
		}
	}
	if a.hasCropSeed(name) {
		target := name
		return "在种子页查看 " + target, func() {
			a.openCropByName(target)
		}
	}
	if food := a.foodByName(name); food != nil {
		id := food.ID
		return "查看 " + food.Name, func() {
			a.openDishByID(id)
		}
	}
	return "", nil
}

func (a *nativeApp) hasCropSeed(name string) bool {
	if a.homestead == nil || name == "" {
		return false
	}
	for _, seed := range a.analyzeCook().Seeds {
		if seed.Metrics.CropName == name || seed.Seed.Name == name {
			return true
		}
	}
	return false
}

func (a *nativeApp) openCropByName(name string) {
	a.innerDirection = -1
	a.homeState.tab = 2
	a.homeState.selected = ""
	a.homeState.cropFilter = 0
	a.homeState.cropQuery = name
	a.scrollState("page:home").ScrollTo(0, 0)
	a.invalidate()
}

func (a *nativeApp) openDishByID(id string) {
	a.homeState.tab = 0
	a.homeState.foodFilter = 0
	a.homeState.tier = "全部"
	a.homeState.query = ""
	a.homeState.selected = id
	a.homeState.revealDishID = id
	a.homeState.crafts = 10
	a.homeState.deduct = true
	a.setPage(nativePageHome)
}

// —— 作物与种子 ——
