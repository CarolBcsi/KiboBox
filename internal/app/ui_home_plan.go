package app

import (
	"fmt"
	"math"
	"sort"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func (a *nativeApp) homePlan() {
	c := ui.Current()
	plan := a.recommend()
	ui.Column().Style(s.Width(s.Fill), s.Gap(14)).Children(func() {
		a.planHead(plan)
		a.marketStrip()
		if a.homeState.noticeText != "" {
			ui.Text(a.homeState.noticeText).Style(s.FontSize(12), s.TextColor(a.pal.muted))
		}
		width := c.Size().Get().Width
		contentWidth := width - 80
		planMetricWidth := (contentWidth - 12) / 2
		ui.Row().Style(s.Width(s.Fill), s.Height(100), s.Margin(5, 0, 5, 0), s.Gap(12), s.Align(s.Stretch)).Children(func() {
			a.homeMetric("预计收入", a.fmtCount(plan.TotalCoins)+" 币", fmt.Sprintf("%s 份料理", a.fmtCount(math.Round(plan.TotalDishes))), planMetricWidth)
			a.homeMetric("田·时占用", fmt.Sprintf("%.1f / %.0f 田·时", plan.UsedPlotHours, plan.BudgetPlotHours),
				fmt.Sprintf("%d 块 × %.0f 小时", a.settings.NormalPlots+a.settings.FertilePlots, a.homeState.planHours), planMetricWidth)
		})
		ui.Column().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.Padding(12, 16), s.Background(a.pal.paper), s.BorderWidth(1), s.BorderColor(a.pal.line), s.Radius(14), s.Wrap(true), s.Gap(14), s.Align(s.Center)).Children(func() {
				stockSig := ui.NewSignal(a.homeState.planUseStock)
				seedSig := ui.NewSignal(a.homeState.planShopSeeds)
				auxSig := ui.NewSignal(a.homeState.planAllowAux)
				boostSig := ui.NewSignal(a.homeState.planBoosted)
				ui.Checkbox(stockSig, "用现有库存")
				ui.Checkbox(seedSig, "计入每日买种")
				ui.Checkbox(auxSig, "允许缺辅助料")
				ui.Checkbox(boostSig, "只看行情加成")
				ui.Effect(func() {
					useStock := stockSig.Get()
					shopSeeds := seedSig.Get()
					allowAux := auxSig.Get()
					boosted := boostSig.Get()
					if useStock != a.homeState.planUseStock || shopSeeds != a.homeState.planShopSeeds ||
						allowAux != a.homeState.planAllowAux || boosted != a.homeState.planBoosted {
						persistChanged := useStock != a.homeState.planUseStock ||
							shopSeeds != a.homeState.planShopSeeds ||
							allowAux != a.homeState.planAllowAux
						a.homeState.planUseStock = useStock
						a.homeState.planShopSeeds = shopSeeds
						a.homeState.planAllowAux = allowAux
						a.homeState.planBoosted = boosted
						if persistChanged {
							a.settings.RecUseStock = boolPtr(useStock)
							a.settings.RecIncludeDailyShop = boolPtr(shopSeeds)
							a.settings.RecLimitAux = boolPtr(!allowAux)
							a.saveCookSettings()
						}
						a.invalidate()
					}
				})
				ui.Textf("%d 种料理 · %d 种种子", len(plan.Dishes), len(plan.Plants)).
					Style(s.FontSize(12), s.TextColor(a.pal.muted))
			})
			if width <= 1180 {
				ui.Column().Style(s.Width(s.Fill), s.Gap(12)).Children(func() {
					a.planDishPanel(plan, contentWidth)
					a.planPlantPanel(plan, contentWidth)
				})
			} else {
				ui.Row().Style(s.Width(s.Fill), s.Gap(12), s.Align(s.Stretch)).Children(func() {
					a.planDishPanel(plan, planMetricWidth)
					a.planPlantPanel(plan, planMetricWidth)
				})
			}
		})
		ui.Text("推荐按「单位田·时收益」贪心排产，受地块剩余时间、每日买种上限和库存约束；出现截断时只排得下一部分。").
			Style(s.FontSize(12), s.TextColor(a.pal.muted))
	})
}

func (a *nativeApp) planHead(plan *cookPlan) {
	ui.Row().Style(s.Width(s.Fill), s.Align(s.End), s.Gap(16), s.Wrap(true)).Children(func() {
		ui.Column().Style(s.Grow(1), s.Gap(1)).Children(func() {
			ui.Text("种植与加工推荐").Style(s.FontSize(16), s.FontWeight(s.Bold))
			summary := "按当前田地、库存和计划时长排田。"
			if plan.Truncated {
				summary = "排到计划上限后被截断，下面的结果是已排下的部分。"
			}
			ui.Text(summary).Style(s.FontSize(12), s.TextColor(a.pal.muted))
		})
		ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
			ui.Text("计划时长").Style(s.FontSize(13), s.TextColor(a.pal.muted))
			ui.Box().Style(s.Width(70), s.NoShrink(true)).Children(func() {
				a.numberField("planHours", &a.homeState.planHours, 1, 48, 62, 13, 30, 8, 4)
			})
			ui.Text("小时").Style(s.FontSize(13), s.TextColor(a.pal.muted))
			recalc := motionButton().Style(s.Padding(7, 14), s.Radius(9), s.Background(a.pal.accentFill), s.Cursor(s.CursorPointer)).
				Children(func() {
					ui.Text("重算").Style(s.FontSize(13), s.FontWeight(s.Bold), s.TextColor(s.Hex("#ffffff")))
				})
			recalc.OnClick(func() {
				a.homeState.planCacheKey = ""
				a.homeState.planCache = nil
				a.invalidate()
			})
		})
	})
}

func (a *nativeApp) marketStrip() {
	ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Wrap(true), s.Gap(8), s.Padding(8, 14), s.Margin(2, 0, 12, 0), s.Background(a.pal.paper), s.BorderWidth(1), s.BorderColor(a.pal.line), s.Radius(14)).Children(func() {
		ui.Text("今日特价").Style(s.FontSize(12.5), s.TextColor(a.pal.muted), s.NoWrap(true))
		var tags []string
		for tag, value := range a.settings.MarketBoosts {
			if value > 1 {
				tags = append(tags, fmt.Sprintf("%s ×%s", tag, cookMultText(value)))
			}
		}
		sort.Strings(tags)
		if len(tags) == 0 {
			ui.Text("没有加成").Style(s.FontSize(12.5), s.TextColor(a.pal.muted))
		} else {
			for _, tag := range tags {
				ui.Text(tag).Style(s.FontSize(12.5), s.FontWeight(s.Bold), s.TextColor(a.pal.accent), s.Padding(0, 7), s.Radius(999), s.Background(a.pal.accentSoft))
			}
		}
		ui.Text("明日").Style(s.FontSize(12.5), s.TextColor(a.pal.muted))
		tomorrow := "—"
		if len(a.settings.TomorrowTags) > 0 {
			tomorrow = strings.Join(a.settings.TomorrowTags, " · ")
		}
		ui.Text(tomorrow).Style(s.FontSize(12.5), s.TextColor(a.pal.ink))
		date := "未同步"
		if a.settings.MarketDate != "" {
			switch a.settings.MarketSource {
			case "game":
				date = "游戏同步 " + a.settings.MarketDate
			case "online":
				date = "接口同步 " + a.settings.MarketDate
			default:
				date = "同步 " + a.settings.MarketDate
			}
		}
		ui.Text(date).Style(s.FontSize(12.5), s.TextColor(a.pal.muted))
		ui.Box().Style(s.Grow(1))
		labels := []string{"今日实价", "明日预估", "手动倍率"}
		a.applyMarketLabel()
		a.petSelectMenu(a.homeState.marketLabel, labels, petSelectConfig{
			Width: petSelectButtonWidth(a.homeState.marketLabel, 13, 8, 62, 0),
			PadX:  8,
		}, func(v string) {
			a.homeState.marketLabel = v
			a.applyMarketLabel()
			a.invalidate()
		})
		if a.homeState.marketLabel == "手动倍率" {
			a.numberField("multiplier", &a.homeState.multiplier, 1, 3, 64, 12, 26, 6, 2)
		}
		syncLabel := "同步"
		syncAttrs := []s.Attr{s.Padding(4, 10), s.Radius(8), s.BorderWidth(1), s.BorderColor(a.pal.line), s.Background(a.pal.paper)}
		var sync ui.Element
		if a.homeState.marketSyncing {
			syncLabel = "正在同步…"
			syncAttrs = append(syncAttrs, s.Opacity(0.5), s.Cursor(s.CursorDefault))
			sync = ui.ButtonBase().Style(syncAttrs...)
		} else {
			syncAttrs = append(syncAttrs, s.Hover(s.BorderColor(a.pal.accent)))
			sync = motionButton().Style(syncAttrs...)
		}
		sync.Children(func() {
			ui.Text(syncLabel).Style(s.FontSize(12), s.TextColor(a.pal.ink))
		})
		sync.OnClick(func() {
			if !a.homeState.marketSyncing {
				a.syncMarket()
			}
		})
		clear := motionButton().Style(s.Padding(4, 10), s.Radius(8), s.BorderWidth(1), s.BorderColor(a.pal.line), s.Background(s.Transparent), s.Hover(s.BorderColor(a.pal.accent))).Children(func() {
			ui.Text("清空").Style(s.FontSize(12), s.TextColor(a.pal.muted))
		})
		clear.OnClick(func() {
			a.settings.MarketBoosts = map[string]float64{}
			a.homeState.onlinePrices = nil
			a.homeState.marketCleared = true
			a.homeState.noticeText = "已清空行情加成与精确售价，按基础价计算。"
			a.saveCookSettings()
			a.invalidate()
		})
	})
}

// applyMarketLabel 在模式切换时重建行情加成，和旧版一样不沿用另一天的标签。
func (a *nativeApp) applyMarketLabel() {
	label := a.homeState.marketLabel
	want := 0
	switch label {
	case "明日预估":
		want = 1
	case "手动倍率":
		want = 2
	}
	if want == a.homeState.marketMode && label != "" {
		if want != 2 || a.homeState.multiplier == a.homeState.multiApplied {
			return
		}
	}
	a.homeState.marketMode = want
	a.homeState.marketCleared = false
	boosts := map[string]float64{}
	switch want {
	case 0:
		// main 切回今日实价时用同步接口/游戏返回的 marketMult，只有明日预估固定 1.35。
		mult := a.homeState.marketMult
		if mult <= 0 {
			mult = 1.35
		}
		if a.homeState.onlinePrices == nil && a.settings.MarketSource == "game" && a.inventory != nil && a.inventory.Market != nil {
			a.homeState.onlinePrices = cloneIntMap(a.inventory.Market.ItemPrices)
		}
		for _, tag := range a.settings.TodayMarketTags {
			boosts[tag] = mult
		}
	case 1:
		for _, tag := range a.settings.TomorrowTags {
			boosts[tag] = 1.35
		}
	default:
		mult := math.Max(1, math.Min(3, a.homeState.multiplier))
		if mult > 1 {
			tagSet := map[string]bool{}
			for _, tag := range a.settings.TodayMarketTags {
				tagSet[tag] = true
			}
			for _, row := range a.cookFoodRows() {
				for _, tag := range row.Food.MarketTags {
					tagSet[tag] = true
				}
			}
			for _, seed := range a.analyzeCook().Seeds {
				for _, tag := range seed.MarketTags {
					tagSet[tag] = true
				}
			}
			for tag := range a.settings.MarketBoosts {
				tagSet[tag] = true
			}
			for tag := range tagSet {
				boosts[tag] = mult
			}
		}
		a.homeState.multiApplied = a.homeState.multiplier
	}
	a.settings.MarketBoosts = boosts
	a.saveCookSettings()
}

func (a *nativeApp) syncMarket() {
	if a.homeState.marketSyncing {
		return
	}
	a.homeState.marketCleared = false

	applyOnlineResult := func(result onlineMarketResult, err error) {
		a.homeState.marketSyncing = false
		if err != nil {
			a.homeState.noticeText = "行情同步失败：" + err.Error()
			a.invalidate()
			return
		}
		a.applyMarketData("online", result.Date, result.TodayTags, result.TomorrowTags, result.DefaultMult, result.ItemPrices, true, true)
		a.invalidate()
	}

	// 1. 若游戏同步桥已就绪，优先直接向插件拉取最新实时行情（失败或旧版插件不含行情时自动回落在线接口）。
	if a.win != nil && a.petBridgeSyncEnabled() && a.petBridgeAvailable() &&
		!a.refreshBusy && !a.petPluginRefreshing && !a.petAutoSyncBusy && !a.petPluginBusy {
		if _, entry, err := installedPetPlugin(configRoot(), a.settings.PetPluginPackage); err == nil {
			a.homeState.marketSyncing = true
			a.homeState.noticeText = "正在从游戏同步今日集市行情…"
			a.invalidate()
			go func() {
				snapshot, snapErr := readPetPluginSnapshotWithScope(entry, "full")
				if snapErr == nil && snapshot != nil {
					if !snapshot.Unchanged && snapshot.Inventory != nil && hasValidInventoryMarket(snapshot.Inventory.Market) {
						if a.win == nil {
							return
						}
						a.win.Update(func() {
							a.homeState.marketSyncing = false
							a.homeState.marketCleared = false
							a.applyPetPluginSnapshot(snapshot)
							a.syncMarketFromInventory(true)
							a.invalidate()
						})
						return
					}
					if snapshot.Unchanged {
						if a.win == nil {
							return
						}
						applied := false
						done := make(chan struct{})
						a.win.Update(func() {
							if a.inventory != nil && hasValidInventoryMarket(a.inventory.Market) {
								a.homeState.marketSyncing = false
								a.homeState.marketCleared = false
								a.syncMarketFromInventory(true)
								a.invalidate()
								applied = true
							}
							close(done)
						})
						<-done
						if applied {
							return
						}
					}
				}
				// 插件不可用、采集失败或旧版插件未返回行情字段，自动回落到星原档案室接口。
				result, err := syncOnlineMarket()
				if a.win == nil {
					return
				}
				a.win.Update(func() {
					applyOnlineResult(result, err)
				})
			}()
			return
		}
	}

	// 2. 游戏未连线时，若本地快照里已有今天的游戏行情，直接恢复，无需联网等待。
	if a.inventoryErr == nil && a.inventory != nil && hasValidInventoryMarket(a.inventory.Market) {
		mDate := strings.TrimSpace(a.inventory.Market.Date)
		if mDate == "" || mDate == currentGameMarketDate(time.Now()) {
			a.syncMarketFromInventory(true)
			a.invalidate()
			return
		}
	}

	// 3. 兜底：走星原档案室在线接口。
	a.homeState.marketSyncing = true
	a.homeState.noticeText = "正在从星原档案室同步今日实时行情…"
	a.invalidate()
	if a.win == nil {
		result, err := syncOnlineMarket()
		applyOnlineResult(result, err)
		return
	}
	go func() {
		result, err := syncOnlineMarket()
		if a.win == nil {
			return
		}
		a.win.Update(func() {
			applyOnlineResult(result, err)
		})
	}()
}

func (a *nativeApp) planDishPanel(plan *cookPlan, width float32) {
	ui.Column().Style(s.Width(width), s.Padding(14, 16), s.Gap(10), s.Background(a.pal.paper), s.BorderWidth(1), s.BorderColor(a.pal.line), s.Radius(14), s.Overflow(s.Clip)).Children(func() {
		ui.Text("排产料理").Style(s.FontSize(14), s.FontWeight(s.Bold))
		ui.Row().Style(s.Width(s.Fill), s.Height(38), s.Align(s.Center), s.Background(a.pal.paper), s.BorderColor(a.pal.line), s.BorderWidth(0, 0, 1, 0)).Children(func() {
			a.planHeadCell("料理", 52, false)
			a.planHeadCell("份数", 16, true)
			a.planHeadCell("收入", 16, true)
			a.planHeadCell("来源", 16, true)
		})
		ui.Column().Style(s.Width(s.Fill)).Children(func() {
			if len(plan.Dishes) == 0 {
				reason := "当前条件下排不出料理，试试放宽库存或买种限制。"
				if a.homeState.planBoosted {
					reason = "「只看行情加成」开着，但当前没有命中加成标签的料理：同步行情或取消这个勾选。"
				}
				ui.Text(reason).Style(s.FontSize(12), s.TextColor(a.pal.muted))
				return
			}
			lastDish := len(plan.Dishes)
			if lastDish > 12 {
				lastDish = 12
			}
			for i, item := range plan.Dishes {
				if i >= 12 {
					break
				}
				origin := "纯库存"
				if item.StockOnly > 0 && item.FarmCrafts > 0 {
					origin = "库存+种植"
				} else if item.FarmCrafts > 0 {
					origin = "新种植"
				}
				ui.Row().Style(s.Width(s.Fill), s.Height(40), s.Align(s.Center), s.BorderColor(a.pal.line), s.BorderWidth(0, 0, borderBottom(i == lastDish-1), 0), s.Hover(s.Background(mixColor(a.pal.accentSoft, a.pal.paper, 0.55)))).Children(func() {
					name := item.Food.Food.Name
					dealTip := ""
					if item.Food.MatchedTag != "" && item.Food.MarketMult > 1 {
						dealTip = fmt.Sprintf("%s ×%s", item.Food.MatchedTag, cookMultText(item.Food.MarketMult))
					}
					a.planDishNameCell(name, dealTip, 52)
					a.planCell(fmt.Sprintf("≈ %s", a.fmtCount(math.Round(item.Qty))), 16, true)
					a.planCell(a.fmtCount(item.Revenue), 16, true)
					a.planCellMuted(origin, 16, true)
				})
			}
		})
	})
}

func (a *nativeApp) planPlantPanel(plan *cookPlan, width float32) {
	ui.Column().Style(s.Width(width), s.Padding(14, 16), s.Gap(10), s.Background(a.pal.paper), s.BorderWidth(1), s.BorderColor(a.pal.line), s.Radius(14), s.Overflow(s.Clip)).Children(func() {
		ui.Text("需要种的种子").Style(s.FontSize(14), s.FontWeight(s.Bold))
		ui.Row().Style(s.Width(s.Fill), s.Height(38), s.Align(s.Center), s.Background(a.pal.paper), s.BorderColor(a.pal.line), s.BorderWidth(0, 0, 1, 0)).Children(func() {
			a.planHeadCell("种子", 44, false)
			a.planHeadCell("播种", 14, true)
			a.planHeadCell("预计收获", 14, true)
			a.planHeadCell("买种", 18, true)
			a.planHeadCell("建议块数", 14, true)
		})
		ui.Column().Style(s.Width(s.Fill)).Children(func() {
			if len(plan.Plants) == 0 {
				ui.Text("这一轮不需要新种植。").Style(s.FontSize(12), s.TextColor(a.pal.muted))
				return
			}
			lastPlant := len(plan.Plants)
			if lastPlant > 12 {
				lastPlant = 12
			}
			for i, item := range plan.Plants {
				if i >= 12 {
					break
				}
				buy := "库存"
				if item.FromShop > 0 {
					buy = fmt.Sprintf("%.0f 包 / %s 币", item.ShopPacks, a.fmtCount(item.ShopCost))
				}
				ui.Row().Style(s.Width(s.Fill), s.Height(40), s.Align(s.Center), s.BorderColor(a.pal.line), s.BorderWidth(0, 0, borderBottom(i == lastPlant-1), 0), s.Hover(s.Background(mixColor(a.pal.accentSoft, a.pal.paper, 0.55)))).Children(func() {
					a.planCell(item.Seed.Seed.Name, 44, false)
					a.planCell(a.fmtCount(item.SeedsUsed), 14, true)
					a.planCell(a.fmtCount(item.EstHarvest), 14, true)
					a.planCell(buy, 18, true)
					a.planCell(fmt.Sprintf("%.1f", item.SuggestedPlots), 14, true)
				})
			}
		})
	})
}

func (a *nativeApp) planHeadCell(text string, percent float32, right bool) {
	boxAttrs := []s.Attr{s.Grow(percent), s.Padding(10, 14)}
	if right {
		boxAttrs = append(boxAttrs, s.Align(s.End))
	}
	ui.Box().Style(boxAttrs...).Children(func() {
		attrs := []s.Attr{s.FontSize(12), s.TextColor(a.pal.muted), s.NoWrap(true), s.Ellipsis(text)}
		if right {
			attrs = append(attrs, s.TextAlign(s.End))
		}
		ui.Text(text).Style(attrs...)
	})
}

func (a *nativeApp) planDishNameCell(name, dealTip string, percent float32) {
	ui.Box().Style(s.Grow(percent), s.Padding(11, 14)).Children(func() {
		ui.Row().Style(s.Align(s.Center), s.Gap(6)).Children(func() {
			ui.Text(name).Style(s.FontSize(13), s.NoWrap(true), s.Ellipsis(name))
			if dealTip != "" {
				ui.Text("特价").Style(s.FontSize(11), s.FontWeight(s.Bold), s.TextColor(a.pal.accent), s.Padding(0, 6), s.Radius(999), s.Background(a.pal.accentSoft)).Tooltip(dealTip)
			}
		})
	})
}

func (a *nativeApp) planCell(text string, percent float32, right bool) {
	boxAttrs := []s.Attr{s.Grow(percent), s.Padding(11, 14)}
	if right {
		boxAttrs = append(boxAttrs, s.Align(s.End))
	}
	ui.Box().Style(boxAttrs...).Children(func() {
		attrs := []s.Attr{s.FontSize(13), s.NoWrap(true), s.Ellipsis(text)}
		if right {
			attrs = append(attrs, s.TextAlign(s.End))
		}
		ui.Text(text).Style(attrs...)
	})
}

func (a *nativeApp) planCellMuted(text string, percent float32, right bool) {
	boxAttrs := []s.Attr{s.Grow(percent), s.Padding(11, 14)}
	if right {
		boxAttrs = append(boxAttrs, s.Align(s.End))
	}
	ui.Box().Style(boxAttrs...).Children(func() {
		attrs := []s.Attr{s.FontSize(12), s.TextColor(a.pal.muted), s.NoWrap(true), s.Ellipsis(text)}
		if right {
			attrs = append(attrs, s.TextAlign(s.End))
		}
		ui.Text(text).Style(attrs...)
	})
}

// —— 奇波与科技弹窗 ——

func (a *nativeApp) openProduction() {
	a.homeState.prodFarm = a.settings.FarmSpeedPct
	a.homeState.prodCraft = a.settings.CraftSpeedPct
	a.homeState.prodPlant = a.settings.PlantPioneerPct
	a.homeState.prodWater = a.settings.WaterPioneerPct
	a.homeState.prodWaterSpeed = a.settings.WaterSpeedPct
	a.homeState.prodSeedSave = a.settings.SeedSavePct
	a.homeState.prodSoil = a.settings.TechSoilLevel
	switch a.homeState.prodSoil {
	case 2:
		a.homeState.prodSoilLabel = "Ⅱ +0.2 亩产"
	case 1:
		a.homeState.prodSoilLabel = "Ⅰ +0.1 亩产"
	default:
		a.homeState.prodSoilLabel = "未解锁"
	}
	a.homeState.prodTool1 = a.settings.TechTool1
	a.homeState.prodTool2 = a.settings.TechTool2
	a.homeState.prodCookMaster = a.settings.TechCookMaster
	a.homeState.prodCook1 = a.settings.TechCookTool1
	a.homeState.prodCook2 = a.settings.TechCookTool2
	a.homeState.prodLoaded = true
	if a.win != nil {
		w, _ := a.win.ContentSize()
		dw := float32(620)
		if maxW := float32(w) * 0.92; maxW > 0 && maxW < dw {
			dw = maxW
		}
		if dw < 420 {
			dw = 420
		}
		a.prepareDialogGrow(&a.homeState.productionGrow, a.homeState.productionAnchor, dw, 420)
	}
	a.homeState.productionOpen.Set(true)
}

func (a *nativeApp) productionDialog() {
	winSize := ui.Current().Size()
	dialogWidth := func() float32 {
		dw := float32(620)
		if w := winSize.Get().Width * 0.92; w > 0 && w < dw {
			dw = w
		}
		if dw < 420 {
			dw = 420
		}
		return dw
	}
	a.anchoredDialog(a.homeState.productionOpen, &a.homeState.productionGrow, 18, dialogWidth, nil, func(panel ui.Element) {
		panel.Style(s.Padding(0)).Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.Padding(14, 18), s.Align(s.Center), s.BorderColor(a.pal.line), s.BorderWidth(0, 0, 1, 0)).Children(func() {
				ui.Text("奇波与科技").Style(s.FontSize(16), s.FontWeight(s.Bold))
				ui.Box().Style(s.Grow(1))
				a.modalCloseButton(func() {
					a.homeState.productionOpen.Set(false)
				})
			})
			ui.Column().Style(s.Width(s.Fill), s.Padding(16, 18, 20, 18), s.Gap(14)).Children(func() {
				cardStyle := []s.Attr{s.Width(s.Fill), s.Padding(14, 16), s.Background(a.pal.paper), s.BorderWidth(1), s.BorderColor(a.pal.line), s.Radius(14), s.Gap(12)}
				ui.Column().Style(cardStyle...).Children(func() {
					ui.Row().Style(s.Width(s.Fill), s.Gap(16), s.Align(s.Center)).Children(func() {
						a.productionField("作物成熟提速 %", "prodFarm", &a.homeState.prodFarm, 0, 100)
						a.productionField("加工提速 %", "prodCraft", &a.homeState.prodCraft, 0, 100)
					})
					ui.Row().Style(s.Width(s.Fill), s.Gap(16), s.Align(s.Center)).Children(func() {
						a.productionField("种植先锋 %", "prodPlant", &a.homeState.prodPlant, 0, 60)
						a.productionField("浇水先锋 %", "prodWater", &a.homeState.prodWater, 0, 60)
					})
					ui.Row().Style(s.Width(s.Fill), s.Gap(16), s.Align(s.Center)).Children(func() {
						a.productionField("浇水提速 %", "prodWaterSpeed", &a.homeState.prodWaterSpeed, 0, 100)
						a.productionField("省种 %", "prodSeedSave", &a.homeState.prodSeedSave, 0, 80)
					})
					ui.Row().Style(s.Width(s.Fill), s.Gap(16), s.Align(s.Center)).Children(func() {
						ui.Row().Style(s.Grow(1), s.MinWidth(0), s.Align(s.Center), s.Gap(8)).Children(func() {
							ui.Text("土壤科技").Style(s.Width(104), s.NoShrink(true), s.FontSize(13), s.TextColor(a.pal.muted), s.NoWrap(true))
							soilLabels := []string{"未解锁", "Ⅰ +0.1 亩产", "Ⅱ +0.2 亩产"}
							a.petSelectMenu(a.homeState.prodSoilLabel, soilLabels, petSelectConfig{
								Width:    petSelectButtonWidth(a.homeState.prodSoilLabel, 13, 8, 62, 0),
								FontSize: 13,
								PadX:     8,
							}, func(v string) {
								a.homeState.prodSoilLabel = v
								switch v {
								case "Ⅱ +0.2 亩产":
									a.homeState.prodSoil = 2
								case "Ⅰ +0.1 亩产":
									a.homeState.prodSoil = 1
								default:
									a.homeState.prodSoil = 0
								}
								a.invalidate()
							})
						})
						ui.Box().Style(s.Grow(1), s.MinWidth(0))
					})
				})
				ui.Column().Style(cardStyle...).Children(func() {
					ui.Row().Style(s.Width(s.Fill), s.Gap(16), s.Align(s.Center)).Children(func() {
						a.productionCheck(&a.homeState.prodTool1, "农具改良 Ⅰ")
						a.productionCheck(&a.homeState.prodTool2, "农具改良 Ⅱ")
					})
					ui.Row().Style(s.Width(s.Fill), s.Gap(16), s.Align(s.Center)).Children(func() {
						a.productionCheck(&a.homeState.prodCookMaster, "料理达人 +10% 产出")
						a.productionCheck(&a.homeState.prodCook1, "加工工具 Ⅰ")
					})
					ui.Row().Style(s.Width(s.Fill), s.Gap(16), s.Align(s.Center)).Children(func() {
						a.productionCheck(&a.homeState.prodCook2, "加工工具 Ⅱ")
						ui.Box().Style(s.Grow(1), s.MinWidth(0))
					})
				})
				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Margin(4, 0, 0, 0)).Children(func() {
					ui.Text("这些加成同样作用于作物与推荐。").Style(s.FontSize(12), s.TextColor(a.pal.muted), s.Grow(1))
					done := motionButton().Style(s.Padding(7, 14), s.Radius(9), s.Background(a.pal.accentFill), s.Hover(s.Background(primaryButtonHover))).Children(func() {
						ui.Text("完成").Style(s.FontSize(13), s.FontWeight(s.Bold), s.TextColor(s.Hex("#ffffff")))
					})
					done.OnClick(func() {
						a.applyProduction()
					})
				})
			})
		})
	})
}

func (a *nativeApp) productionField(label, key string, value *float64, lo, hi float64) {
	ui.Row().Style(s.Grow(1), s.MinWidth(0), s.Align(s.Center), s.Gap(8)).Children(func() {
		ui.Text(label).Style(s.Width(104), s.NoShrink(true), s.FontSize(13), s.TextColor(a.pal.muted), s.NoWrap(true))
		ui.Box().Style(s.Width(70), s.NoShrink(true)).Children(func() {
			a.numberField("prod-"+key, value, lo, hi, 62, 13, 30, 8, 4)
		})
	})
}

func (a *nativeApp) productionCheck(value *bool, label string) {
	ui.Box().Style(s.Grow(1), s.MinWidth(0)).Children(func() {
		sig := ui.NewSignal(*value)
		ui.Checkbox(sig, label)
		ui.Effect(func() {
			if v := sig.Get(); v != *value {
				*value = v
			}
		})
	})
}

func (a *nativeApp) applyProduction() {
	a.settings.FarmSpeedPct = a.homeState.prodFarm
	a.settings.CraftSpeedPct = a.homeState.prodCraft
	a.settings.PlantPioneerPct = a.homeState.prodPlant
	a.settings.WaterPioneerPct = a.homeState.prodWater
	a.settings.WaterSpeedPct = a.homeState.prodWaterSpeed
	a.settings.SeedSavePct = a.homeState.prodSeedSave
	a.settings.TechSoilLevel = a.homeState.prodSoil
	a.settings.TechTool1 = a.homeState.prodTool1
	a.settings.TechTool2 = a.homeState.prodTool2
	a.settings.TechCookMaster = a.homeState.prodCookMaster
	a.settings.TechCookTool1 = a.homeState.prodCook1
	a.settings.TechCookTool2 = a.homeState.prodCook2
	a.homeState.productionOpen.Set(false)
	a.saveCookSettings()
}
