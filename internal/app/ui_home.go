package app

import (
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// 资料站暂无图标的料理（如蜂蜜松饼、金麦奶早餐）：画 main 同款盘子占位。
var iconDishEmpty = ui.MustParseSVG([]byte(`<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round"><circle cx="12" cy="12" r="7.6"/><circle cx="12" cy="12" r="2.9"/></svg>`))

func cookMultText(mult float64) string {
	return cookTrimFloat(mult, 2)
}

func boolPtr(v bool) *bool {
	return &v
}

func (a *nativeApp) homePage() {
	detailMaxHeight := a.detailPanelMaxHeight()
	tabSig := ui.NewSignal(a.homeState.tab)
	ui.ScrollView().TrackScroll(a.scrollState("page:home")).Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.Padding(0, 40, 48, 40), s.Gap(16)).Children(func() {
			a.homeHeader()
			ui.Dynamic(func() {
				_ = tabSig.Get()
				a.homeTabs(tabSig)
			})
			if a.homestead == nil {
				a.notice("烹饪数据没有载入。" + a.errorSuffix(a.homesteadErr))
				return
			}
			a.syncHomePlots()
			if !a.homeState.booted {
				a.homeState.booted = true
				if a.homeState.selected == "" {
					if rows := a.filteredCookingFoods(); len(rows) > 0 {
						a.homeState.selected = rows[0].Food.ID
						a.homeState.crafts = 10
					}
				}
			}
			a.innerSwap(tabSig, false, 0, func(tab int) {
				a.homeState.tab = tab
				switch tab {
				case 1:
					a.homePlantedCrops()
				case 2:
					a.homeSeeds()
				case 3:
					a.homeTrees()
				case 4:
					a.homePlan()
				default:
					a.homeIncome(detailMaxHeight)
				}
			})
		})
	})
}

func (a *nativeApp) homeHeader() {
	ui.Row().Style(s.Width(s.Fill), s.Align(s.End), s.Gap(24), s.Padding(8, 0, 0, 0)).Children(func() {
		ui.Column().Style(s.Grow(1), s.Gap(1)).Children(func() {
			sub := "本地数据 · 加载中…"
			if a.homestead != nil {
				sub = fmt.Sprintf("本地数据 · %d 料理 / %d 种子",
					a.homestead.Counts.Foods, a.homestead.Counts.Seeds)
			}
			ui.Text(sub).Style(s.FontSize(12), s.TextColor(a.pal.muted))
		})
		ui.Text("田地与科技只影响收益和作物；行情与特价在「推荐」页；库存统一在顶部「仓库」页看。").
			Style(s.Width(520), s.FontSize(12), s.TextColor(a.pal.muted), s.TextAlign(s.End), s.LineHeight(1.6))
	})
}

func (a *nativeApp) homeTabs(tabSig *ui.Signal[int]) {
	a.homeSegmentedPick(&a.homeState.tab, []string{"收益", "作物", "种子", "果树", "推荐"}, func(index, old int) {
		if index > old {
			a.innerDirection = -1
		} else if index < old {
			a.innerDirection = 1
		}
		if index != 0 {
			a.homeState.selected = ""
		}
		a.homeState.tab = index
		a.scrollState("page:home").ScrollTo(0, 0)
		tabSig.Set(index)
	})
}

func (a *nativeApp) syncHomePlots() {
	normal := a.homeState.normal
	fertile := a.homeState.fertile
	if normal < 0 {
		normal = 0
	}
	if normal > 200 {
		normal = 200
	}
	if fertile < 0 {
		fertile = 0
	}
	if fertile > 200 {
		fertile = 200
	}
	if normal != a.homeState.normal || fertile != a.homeState.fertile {
		a.homeState.normal, a.homeState.fertile = normal, fertile
	}
	planHours := math.Round(a.homeState.planHours)
	if planHours < 1 {
		planHours = 1
	}
	if planHours > 48 {
		planHours = 48
	}
	if planHours != a.homeState.planHours {
		a.homeState.planHours = planHours
	}
	changed := false
	if int(normal) != a.settings.NormalPlots || int(fertile) != a.settings.FertilePlots {
		a.plotsFromSave = false
		a.settings.NormalPlots = int(normal)
		a.settings.FertilePlots = int(fertile)
		a.settings.PlotsSet = true
		changed = true
	}
	savedHours := a.settings.PlanHours
	if savedHours < 1 || savedHours > 48 {
		savedHours = 8
	}
	if int(planHours) != savedHours {
		a.settings.PlanHours = int(planHours)
		changed = true
	}
	if changed {
		a.saveCookSettings()
	}
}

func (a *nativeApp) saveCookSettings() {
	_ = (SettingsService{}).Save(a.settings)
	a.invalidateCook()
}

func cookTierValue(label string) int {
	label = strings.TrimSpace(label)
	if label == "" || label == "全部" {
		return 0
	}
	for _, r := range label {
		if r >= '1' && r <= '5' {
			return int(r - '0')
		}
	}
	return 0
}

func (a *nativeApp) filteredCookingFoods() []*cookFoodRow {
	rows := a.cookFoodRows()
	out := make([]*cookFoodRow, 0, len(rows))
	tier := cookTierValue(a.homeState.tier)
	query := strings.ToLower(strings.TrimSpace(a.homeState.query))
	for _, row := range rows {
		if row.CoinsPerPlotHour <= 0 {
			continue
		}
		if tier > 0 && row.Food.TierLevel != tier {
			continue
		}
		switch a.homeState.foodFilter {
		case 1:
			if !row.IsPureFarm {
				continue
			}
		case 2:
			if row.IsPureFarm {
				continue
			}
		case 3:
			if row.InventoryCraftable <= 0 {
				continue
			}
		}
		if query != "" {
			var hay []string
			hay = append(hay, row.Food.Name)
			for _, crop := range row.Crops {
				hay = append(hay, crop.Name)
			}
			for _, aux := range row.Aux {
				hay = append(hay, aux.Name)
			}
			hay = append(hay, row.Food.MarketTags...)
			if !strings.Contains(strings.ToLower(strings.Join(hay, " ")), query) {
				continue
			}
		}
		out = append(out, row)
	}
	key := a.homeState.sortKey
	desc := a.homeState.sortDesc
	value := func(row *cookFoodRow) float64 {
		switch key {
		case "effectivePrice":
			return row.EffectivePrice
		case "totalPlotHours":
			return row.TotalPlotHours
		case "cookSec":
			return row.CookSec
		case "inventoryCraftable":
			return row.InventoryCraftable
		case "valueMultiplier":
			return row.ValueMultiplier
		default:
			return row.CoinsPerPlotHour
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		if desc {
			return value(out[i]) > value(out[j])
		}
		return value(out[i]) < value(out[j])
	})
	return out
}

func (a *nativeApp) homeIncome(detailMaxHeight float32) {
	c := ui.Current()
	rows := a.filteredCookingFoods()
	var selected *cookFoodRow
	for _, row := range rows {
		if row.Food.ID == a.homeState.selected {
			selected = row
			break
		}
	}
	if a.homeState.selected != "" && selected == nil {
		a.homeState.selected = ""
	}
	width := c.Size().Get().Width
	detailWidth := width * 0.34
	if detailWidth < 320 {
		detailWidth = 320
	}
	if detailWidth > 420 {
		detailWidth = 420
	}
	stacked := width <= 900
	leftWidth := width - 80 - detailWidth - 14
	if selected == nil || stacked {
		leftWidth = width - 80
	}
	ui.Column().Style(s.Width(s.Fill), s.Gap(14)).Children(func() {
		a.homeParams()
		a.homeMetrics(rows, width-80, width)
		a.homeIncomeToolbar(detailWidth)
		if stacked {
			ui.Column().Style(s.Width(s.Fill), s.Gap(14)).Children(func() {
				a.foodTable(rows, leftWidth)
				if selected != nil {
					a.dishPanel(selected, leftWidth, detailMaxHeight, true)
				}
			})
		} else {
			ui.Row().Style(s.Width(s.Fill), s.Gap(14), s.Align(s.Start)).Children(func() {
				ui.Box().Style(s.Grow(1), s.MinWidth(0)).Children(func() {
					a.foodTable(rows, leftWidth)
				})
				if selected != nil {
					a.dishPanel(selected, detailWidth, detailMaxHeight, false)
				}
			})
		}
		ui.Text("售价按当前行情计算；全田估算取榜首料理满负荷，未扣种子成本，也未计加工瓶颈。").
			Style(s.FontSize(12), s.TextColor(a.pal.muted))
	})
}

func (a *nativeApp) homeParams() {
	ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(14), s.Padding(12, 16), s.Background(a.pal.paper), s.BorderWidth(1), s.BorderColor(a.pal.line), s.Radius(14), s.Wrap(true)).Children(func() {
		ui.Row().Style(s.Align(s.Center), s.Gap(6)).Children(func() {
			ui.Text("常规田").Style(s.FontSize(13), s.TextColor(a.pal.muted), s.NoWrap(true))
			a.numberField("normal", &a.homeState.normal, 0, 200, 52, 13, 30, 8, 4)
		})
		ui.Row().Style(s.Align(s.Center), s.Gap(6)).Children(func() {
			ui.Text("良田").Style(s.FontSize(13), s.TextColor(a.pal.muted), s.NoWrap(true))
			a.numberField("fertile", &a.homeState.fertile, 0, 200, 52, 13, 30, 8, 4)
		})
		b := motionButton().Style(s.Padding(7, 14), s.Radius(9), s.BorderWidth(1), s.BorderColor(a.pal.line), s.Background(a.pal.paper), s.Hover(s.BorderColor(a.pal.accent))).Children(func() {
			ui.Text("奇波与科技").Style(s.FontSize(13), s.TextColor(a.pal.ink))
		})
		a.homeState.productionAnchor = b
		b.OnClick(func() {
			a.openProduction()
		})
		ui.Text(a.productionSummary()).Style(s.FontSize(12), s.TextColor(a.pal.muted), s.Grow(1), s.TextAlign(s.End), s.NoWrap(true), s.Ellipsis(a.productionSummary()))
	})
}

func (a *nativeApp) numberField(key string, value *float64, lo, hi float64, width, fontSize, height, padX, padY float32) {
	if a.numText == nil {
		a.numText = map[string]string{}
		a.numLast = map[string]float64{}
	}
	text, seen := a.numText[key]
	last := a.numLast[key]
	if !seen || math.Abs(last-*value) > 1e-9 {
		text = strconv.FormatFloat(*value, 'f', -1, 64)
		a.numText[key] = text
		a.numLast[key] = *value
	}
	textSig := ui.NewSignal(text)
	input := ui.TextInput(textSig).Style(s.Width(width), s.MinWidth(width), s.NoShrink(true), s.Height(height), s.Padding(padY, padX), s.FontSize(fontSize), s.TextColor(a.pal.ink), s.Background(a.pal.canvas), s.BorderWidth(1), s.BorderColor(a.pal.line), s.Radius(7))
	input.OnChange(func() {
		current := textSig.Get()
		if raw := strings.TrimSpace(current); raw != "" {
			if v, err := strconv.ParseFloat(raw, 64); err == nil {
				if v < lo {
					v = lo
				}
				if v > hi {
					v = hi
				}
				*value = v
				a.numLast[key] = v
				a.numText[key] = current
				a.invalidate()
			}
		}
	})
	if !input.Focused() {
		a.numText[key] = strconv.FormatFloat(*value, 'f', -1, 64)
		a.numLast[key] = *value
	}
}

func (a *nativeApp) productionSummary() string {
	var bits []string
	if a.settings.FarmSpeedPct > 0 {
		bits = append(bits, fmt.Sprintf("作物成熟提速 %.0f%%", a.settings.FarmSpeedPct))
	}
	if a.settings.PlantPioneerPct > 0 {
		bits = append(bits, fmt.Sprintf("种植先锋 %.0f%%", a.settings.PlantPioneerPct))
	}
	if a.settings.WaterPioneerPct > 0 {
		bits = append(bits, fmt.Sprintf("浇水先锋 %.0f%%", a.settings.WaterPioneerPct))
	}
	if a.settings.WaterSpeedPct > 0 {
		bits = append(bits, fmt.Sprintf("浇水提速 %.0f%%", a.settings.WaterSpeedPct))
	}
	if a.settings.SeedSavePct > 0 {
		bits = append(bits, fmt.Sprintf("省种 %.0f%%", a.settings.SeedSavePct))
	}
	if a.settings.CraftSpeedPct > 0 {
		bits = append(bits, fmt.Sprintf("加工提速 %.0f%%", a.settings.CraftSpeedPct))
	}
	if a.settings.TechTool1 {
		bits = append(bits, "农具Ⅰ")
	}
	if a.settings.TechTool2 {
		bits = append(bits, "农具Ⅱ")
	}
	if a.settings.TechCookTool1 {
		bits = append(bits, "加工工具Ⅰ")
	}
	if a.settings.TechCookTool2 {
		bits = append(bits, "加工工具Ⅱ")
	}
	if a.settings.TechCookMaster {
		bits = append(bits, "料理达人")
	}
	if a.settings.TechSoilLevel > 0 {
		level := "Ⅰ"
		if a.settings.TechSoilLevel == 2 {
			level = "Ⅱ"
		}
		bits = append(bits, "土壤 "+level)
	}
	if len(bits) == 0 {
		return "奇波与科技：未加成"
	}
	return "奇波与科技：" + strings.Join(bits, " · ")
}

func (a *nativeApp) homeMetrics(rows []*cookFoodRow, contentWidth, windowWidth float32) {
	bestRate := 0.0
	bestName := ""
	for _, row := range rows {
		if row.CoinsPerPlotHour > bestRate {
			bestRate = row.CoinsPerPlotHour
			bestName = row.Food.Name
		}
	}
	total := a.settings.NormalPlots + a.settings.FertilePlots
	boosted := map[string]float64{}
	for tag, value := range a.settings.MarketBoosts {
		if value > 1 {
			boosted[tag] = value
		}
	}
	hint := "没有行情加成"
	if len(boosted) > 0 {
		var tags []string
		for tag, value := range boosted {
			tags = append(tags, fmt.Sprintf("%s ×%s", tag, cookMultText(value)))
		}
		sort.Strings(tags)
		hint = strings.Join(tags, " · ")
	}
	mode := "今日实价"
	switch a.homeState.marketMode {
	case 1:
		mode = "明日预估"
	case 2:
		mode = "手动倍率"
	}
	source := ""
	if a.plotsFromSave {
		source = " · 读自存档"
	}
	bestRateText := "—"
	allRateText := "—"
	if bestRate > 0 {
		bestRateText = fmt.Sprintf("%.1f 币/田·时", bestRate)
		allRateText = fmt.Sprintf("%s 币/时", a.fmtCount(math.Round(bestRate*float64(total))))
	}
	plotNote := fmt.Sprintf("按 %d 块田（常规 %d + 良田 %d）%s", total, a.settings.NormalPlots, a.settings.FertilePlots, source)
	renderPlanHoursCard := func(w float32) {
		ui.Box().Style(s.Width(w), s.NoShrink(true), s.Height(s.Fill)).Children(func() {
			ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Padding(14, 16), s.Gap(6), s.Background(a.pal.paper), s.BorderWidth(1), s.BorderColor(a.pal.line), s.Radius(14)).Children(func() {
				ui.Text("计划时长").Style(s.FontSize(12), s.TextColor(a.pal.muted), s.NoWrap(true))
				ui.Row().Style(s.Align(s.Center), s.Gap(6)).Children(func() {
					ui.Box().Style(s.Width(70), s.NoShrink(true)).Children(func() {
						a.numberField("metricHours", &a.homeState.planHours, 1, 48, 62, 16, 26, 6, 2)
					})
					ui.Text("小时").Style(s.FontSize(12), s.TextColor(a.pal.muted))
				})
				ui.Text("用于推荐排田").Style(s.FontSize(12), s.TextColor(a.pal.muted), s.NoWrap(true))
			})
		})
	}
	if windowWidth <= 1180 {
		halfWidth := (contentWidth - 12) / 2
		if halfWidth < 160 {
			halfWidth = 160
		}
		ui.Column().Style(s.Width(s.Fill), s.Margin(1, 0, 8, 0), s.Gap(12)).Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.Height(99), s.Gap(12), s.Align(s.Stretch)).Children(func() {
				a.homeMetric("榜首单田收益", bestRateText, bestName, halfWidth)
				a.homeMetric("全田满负荷估算", allRateText, plotNote, halfWidth)
			})
			ui.Row().Style(s.Width(s.Fill), s.Height(99), s.Gap(12), s.Align(s.Stretch)).Children(func() {
				a.homeMetric("行情模式", mode, hint, halfWidth)
				renderPlanHoursCard(halfWidth)
			})
		})
		return
	}
	metricWidth := (contentWidth - 36) / 4
	if metricWidth < 160 {
		metricWidth = 160
	}
	ui.Row().Style(s.Width(s.Fill), s.Height(99), s.Margin(1, 0, 8, 0), s.Gap(12), s.Align(s.Stretch)).Children(func() {
		a.homeMetric("榜首单田收益", bestRateText, bestName, metricWidth)
		a.homeMetric("全田满负荷估算", allRateText, plotNote, metricWidth)
		a.homeMetric("行情模式", mode, hint, metricWidth)
		renderPlanHoursCard(metricWidth)
	})
}

func (a *nativeApp) homeMetric(label, value, sub string, width float32) {
	ui.Box().Style(s.Width(width), s.NoShrink(true), s.Height(s.Fill)).Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Padding(14, 16), s.Gap(6), s.Background(a.pal.paper), s.BorderWidth(1), s.BorderColor(a.pal.line), s.Radius(14)).Children(func() {
			ui.Text(label).Style(s.FontSize(12), s.TextColor(a.pal.muted), s.NoWrap(true))
			ui.Text(value).Style(s.FontSize(21), s.FontWeight(s.Bold), s.NoWrap(true), s.Ellipsis(value))
			ui.Text(fallback(sub, " ")).Style(s.FontSize(12), s.TextColor(a.pal.muted), s.NoWrap(true), s.Ellipsis(sub), s.MaxWidth(280))
		})
	})
}

func (a *nativeApp) homeIncomeToolbar(rightWidth float32) {
	ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(12)).Children(func() {
		ui.Row().Style(s.Gap(6)).Children(func() {
			for i, label := range []string{"全部料理", "纯种植", "含辅助料", "库存可做"} {
				index := i
				a.cookChip(label, a.homeState.foodFilter == index, func() {
					a.homeState.foodFilter = index
					a.invalidate()
				})
			}
		})
		ui.Box().Style(s.Grow(1))
		ui.Row().Style(s.Width(rightWidth), s.Align(s.Center), s.Gap(8)).Children(func() {
			ui.Text("品阶").Style(s.FontSize(13), s.TextColor(a.pal.muted), s.NoWrap(true))
			a.incomeTierSelect()
			querySig := ui.NewSignal(a.homeState.query)
			a.searchField("搜索料理名、原料或行情标签", querySig, s.Grow(1), s.MinWidth(0), s.Height(38))
			ui.Effect(func() {
				if v := querySig.Get(); v != a.homeState.query {
					a.homeState.query = v
					a.invalidateSearch("搜索料理名、原料或行情标签")
				}
			})

		})
	})
}

// incomeTierSelect 是收益页的品阶下拉：沿用我的奇波工具条的下拉尺寸与菜单。
func (a *nativeApp) incomeTierSelect() {
	options := []string{"全部", "普通 · 1星", "优质 · 2星", "卓越 · 3星", "完美 · 4星", "臻品 · 5星"}
	a.petSelectMenu(a.homeState.tier, options, petSelectConfig{
		Width:  petSelectButtonWidth(a.homeState.tier, 13, 11, 62, 0),
		Height: 38,
		Active: a.homeState.tier != "" && a.homeState.tier != "全部",
	}, func(v string) {
		a.homeState.tier = v
		a.invalidate()
	})
}

func (a *nativeApp) cookChip(label string, selected bool, action func()) {
	background := a.pal.paper
	border := a.pal.line
	color := a.pal.muted
	chipAttrs := []s.Attr{s.Padding(5, 11), s.Radius(999), s.BorderWidth(1), s.Position(s.Relative)}
	if selected {
		background = s.RGBA(0, 0, 0, 0)
		border = s.RGBA(0, 0, 0, 0)
		color = a.pal.accent
	} else {
		chipAttrs = append(chipAttrs, s.Hover(s.Background(a.pal.hover), s.BorderColor(mixColor(a.pal.muted, a.pal.line, 0.45))))
	}
	chipAttrs = append(chipAttrs, s.Background(background), s.BorderColor(border))
	b := motionButton().Key("cook-grade-" + label).Style(chipAttrs...).Children(func() {
		if selected {
			a.selectionPill("cook-grade", 999, a.pal.accentSoft, selectionPillMotion, s.BorderWidth(1), s.BorderColor(a.pal.accent)).Key("pill")
		}
		labelAttrs := []s.Attr{s.Position(s.Relative), s.ZIndex(1), s.FontSize(12.5), s.TextColor(color), s.NoWrap(true)}
		if selected {
			labelAttrs = append(labelAttrs, s.FontWeight(s.Bold))
		}
		ui.Text(label).Key("label").Style(labelAttrs...)
	})
	b.OnClick(func() {
		action()
	})
}

func borderBottom(last bool) float32 {
	if last {
		return 0
	}
	return 1
}

// foodTable 是收益榜：七列，表头可点排序。
func (a *nativeApp) foodTable(rows []*cookFoodRow, width float32) {
	nameWidth := width * 0.36
	if nameWidth < 230 {
		nameWidth = 230
	}
	priceWidth := width * 0.09
	plotWidth := width * 0.10
	rateWidth := width * 0.10
	cookWidth := width * 0.11
	stockWidth := width * 0.12
	liftWidth := width - nameWidth - priceWidth - plotWidth - rateWidth - cookWidth - stockWidth
	if liftWidth < 60 {
		liftWidth = 60
	}
	ui.Column().Style(s.Width(s.Fill), s.Background(a.pal.paper), s.BorderWidth(1), s.BorderColor(a.pal.line), s.Radius(14), s.Overflow(s.Clip)).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Height(38), s.Position(s.Sticky), s.Top(0), s.ZIndex(1), s.Align(s.Center), s.Background(a.pal.paper), s.BorderColor(a.pal.line), s.BorderWidth(0, 0, 1, 0)).Children(func() {
			a.sortHeader("料理", nameWidth, false, "")
			a.sortHeader("售价", priceWidth, true, "effectivePrice")
			a.sortHeader("田·时 / 份", plotWidth, true, "totalPlotHours")
			a.sortHeader("币 / 田·时", rateWidth, true, "coinsPerPlotHour")
			a.sortHeader("烹饪耗时", cookWidth, true, "cookSec")
			a.sortHeader("库存可做", stockWidth, true, "inventoryCraftable")
			a.sortHeader("加工增值", liftWidth, true, "valueMultiplier")
		})
		if len(rows) == 0 {
			ui.Text("没有匹配的料理，换个关键词或筛选条件。").Style(s.FontSize(12.5), s.TextColor(a.pal.muted), s.Width(s.Fill), s.TextAlign(s.Center), s.Padding(12, 14))
			return
		}
		ui.Column().Style(s.Width(s.Fill)).Children(func() {
			for i, row := range rows {
				a.foodRow(row, nameWidth, priceWidth, plotWidth, rateWidth, cookWidth, stockWidth, liftWidth, i == len(rows)-1)
			}
		})
	})
}

func (a *nativeApp) sortHeader(label string, width float32, right bool, key string) {
	text := label
	if key != "" && a.homeState.sortKey == key {
		if a.homeState.sortDesc {
			text = strings.TrimSuffix(strings.TrimSuffix(label, " ↑"), " ↓") + " ↓"
		} else {
			text = strings.TrimSuffix(strings.TrimSuffix(label, " ↑"), " ↓") + " ↑"
		}
	}
	align := s.Start
	if right {
		align = s.End
	}
	if key == "" {
		ui.Row().Style(s.Width(width), s.Padding(10, 14), s.Align(s.Center), s.Justify(align)).Children(func() {
			ui.Text(text).Style(s.FontSize(12), s.FontWeight(s.Bold), s.TextColor(a.pal.muted), s.NoWrap(true))
		})
		return
	}
	b := ui.ButtonBase().Style(s.Width(width), s.Padding(10, 14), s.Align(s.Center), s.Justify(align), s.Cursor(s.CursorPointer)).Children(func() {
		ui.Text(text).Style(s.FontSize(12), s.FontWeight(s.Bold), s.TextColor(a.pal.muted), s.NoWrap(true), s.Hover(s.TextColor(a.pal.accent)))
	})
	b.OnClick(func() {
		if a.homeState.sortKey == key {
			a.homeState.sortDesc = !a.homeState.sortDesc
		} else {
			a.homeState.sortKey = key
			a.homeState.sortDesc = true
		}
		a.invalidate()
	})
}

func (a *nativeApp) foodRow(row *cookFoodRow, nameWidth, priceWidth, plotWidth, rateWidth, cookWidth, stockWidth, liftWidth float32, last bool) {
	selected := a.homeState.selected == row.Food.ID
	background := a.pal.paper
	if selected {
		background = mixColor(a.pal.accentSoft, a.pal.paper, 0.7)
	}
	b := ui.ButtonBase().Style(s.Width(s.Fill), s.Padding(0), s.Background(background), s.BorderColor(a.pal.line), s.Align(s.Stretch), s.Justify(s.Start), s.BorderWidth(0, 0, borderBottom(last), 0), s.Hover(s.Background(mixColor(a.pal.accentSoft, a.pal.paper, 0.55)))).Children(func() {
		ui.Box().Style(s.Width(nameWidth), s.Padding(11, 14), s.Overflow(s.Clip)).Children(func() {
			ui.Row().Style(s.Gap(10), s.Align(s.Center)).Children(func() {
				a.dishThumb(row.Food.Image, row.Food.Name, 38, 10)
				ui.Column().Style(s.MinWidth(0), s.Gap(3)).Children(func() {
					nameColor := a.pal.ink
					if selected {
						nameColor = a.pal.accent
					}
					ui.Text(row.Food.Name).Style(s.FontSize(13), s.FontWeight(s.Bold), s.TextColor(nameColor), s.Ellipsis(row.Food.Name))
					ui.Row().Style(s.Gap(6)).Children(func() {
						ui.Text(cookTierLabel(row.Food.TierLevel)).Style(s.FontSize(11), s.TextColor(a.pal.muted), s.Padding(1, 7), s.Radius(999), s.Background(a.pal.canvas))
						if row.MarketMult > 1 {
							tag := "行情"
							if row.MatchedTag != "" {
								tag = row.MatchedTag
							}
							ui.Textf("%s 行情 ×%s", tag, cookMultText(row.MarketMult)).Style(s.FontSize(11), s.TextColor(a.pal.warn), s.Padding(1, 7), s.Radius(999), s.Background(a.pal.warnSoft))
						}
					})
				})
			})
		})
		ui.Box().Style(s.Width(priceWidth), s.Padding(11, 14), s.Align(s.End)).Children(func() {
			ui.Column().Style(s.Width(s.Fill), s.Gap(2)).Children(func() {
				ui.Text(a.fmtCount(row.EffectivePrice)).Style(s.FontSize(13), s.FontWeight(s.Bold), s.TextAlign(s.End))
				if row.MarketMult > 1 {
					ui.Text("原 "+a.fmtCount(row.Food.SellPrice)).Style(s.FontSize(11), s.TextColor(a.pal.muted), s.TextAlign(s.End), s.NoWrap(true))
				}
			})
		})
		ui.Box().Style(s.Width(plotWidth), s.Padding(11, 14), s.Align(s.End)).Children(func() {
			ui.Text(cookPlotHoursText(row.TotalPlotHours)).Style(s.FontSize(13), s.TextAlign(s.End), s.NoWrap(true))
		})
		ui.Box().Style(s.Width(rateWidth), s.Padding(11, 14), s.Align(s.End)).Children(func() {
			attrs := []s.Attr{s.FontSize(13), s.FontWeight(s.Bold), s.TextAlign(s.End), s.NoWrap(true)}
			if row.CoinsPerPlotHour > 0 {
				attrs = append(attrs, s.TextColor(a.pal.accent))
			}
			ui.Textf("%.1f", row.CoinsPerPlotHour).Style(attrs...)
		})
		ui.Box().Style(s.Width(cookWidth), s.Padding(11, 14), s.Align(s.End)).Children(func() {
			ui.Text(cookDurationText(row.CookSec)).Style(s.FontSize(13), s.TextAlign(s.End), s.NoWrap(true))
		})
		ui.Box().Style(s.Width(stockWidth), s.Padding(11, 14), s.Align(s.End)).Children(func() {
			ui.Column().Style(s.Width(s.Fill), s.Gap(2)).Children(func() {
				if row.InventoryCraftable > 0 {
					ui.Textf("%s 份", a.fmtCount(row.InventoryCraftable)).Style(s.FontSize(13), s.TextAlign(s.End))
					ui.Text(a.fmtCount(row.InventoryValue)+" 币").Style(s.FontSize(11), s.TextColor(a.pal.muted), s.TextAlign(s.End))
				} else {
					ui.Text("—").Style(s.FontSize(13), s.TextColor(a.pal.muted), s.TextAlign(s.End))
				}
			})
		})
		ui.Box().Style(s.Width(liftWidth), s.Padding(11, 14), s.Align(s.End)).Children(func() {
			value := "—"
			if row.ValueMultiplier > 0 {
				value = fmt.Sprintf("%.2f×", row.ValueMultiplier)
			}
			ui.Text(value).Style(s.FontSize(13), s.TextAlign(s.End), s.NoWrap(true))
		})
	})
	b.OnClick(func() {
		changed := a.homeState.selected != row.Food.ID
		a.homeState.selected = row.Food.ID
		a.homeState.crafts = 10
		a.homeState.deduct = true
		if changed {
			a.playPanelEnter()
		}
		a.invalidate()
	})
	if a.homeState.revealDishID == row.Food.ID {
		a.homeState.revealDishID = ""
		b.ScrollIntoView(ui.ScrollIntoViewOptions{Align: s.Center, Animation: &ui.Smooth})
	}
}

func cookPlotHoursText(hours float64) string {
	if math.IsNaN(hours) || math.IsInf(hours, 0) || hours <= 0 {
		return "—"
	}
	if hours < 1 {
		return fmt.Sprintf("%s 田·分", cookTrimFloat(hours*60, 1))
	}
	return fmt.Sprintf("%s 田·时", cookTrimFloat(hours, 2))
}

func cookDurationText(seconds float64) string {
	if math.IsNaN(seconds) || math.IsInf(seconds, 0) || seconds <= 0 {
		return "—"
	}
	if seconds < 60 {
		return fmt.Sprintf("%.0f秒", seconds)
	}
	minutes := seconds / 60
	if minutes < 60 {
		return fmt.Sprintf("%s分", cookTrimFloat(minutes, 1))
	}
	return fmt.Sprintf("%s时", cookTrimFloat(minutes/60, 2))
}

func cookTrimFloat(value float64, digits int) string {
	formatted := fmt.Sprintf("%.*f", digits, value)
	formatted = strings.TrimRight(formatted, "0")
	formatted = strings.TrimRight(formatted, ".")
	if formatted == "" || formatted == "-" {
		return "0"
	}
	return formatted
}

// dishPanel 是收益页右侧的料理详情，和加工页详情同一套版式习惯。
