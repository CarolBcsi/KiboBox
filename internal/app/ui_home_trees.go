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

func (a *nativeApp) homeSeedsCatalog() {
	seeds := a.analyzeCook().Seeds
	rows := make([]*cookSeedRow, 0, len(seeds))
	query := strings.ToLower(strings.TrimSpace(a.homeState.cropQuery))
	for _, seed := range seeds {
		if a.homeState.cropFilter == 1 {
			onlyFertile := false
			for _, field := range seed.Seed.Fields {
				if field == "良田" {
					onlyFertile = true
				}
				if field == "旱田" {
					onlyFertile = false
					break
				}
			}
			if !onlyFertile {
				continue
			}
		}
		if query != "" {
			hay := strings.ToLower(seed.Seed.Name + " " + seed.Metrics.CropName)
			if !strings.Contains(hay, query) {
				continue
			}
		}
		rows = append(rows, seed)
	}
	sort.SliceStable(rows, func(i, j int) bool {
		return rows[i].Metrics.PlotHoursPerUnit < rows[j].Metrics.PlotHoursPerUnit
	})
	ui.Column().Style(s.Width(s.Fill), s.Gap(14)).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(12)).Children(func() {
			ui.Row().Style(s.Gap(6)).Children(func() {
				for i, label := range []string{"全部种子", "只能种良田"} {
					index := i
					a.cookChip(label, a.homeState.cropFilter == index, func() {
						a.homeState.cropFilter = index
						a.invalidate()
					})
				}
			})
			ui.Box().Style(s.Grow(1))
			cropQuerySig := ui.NewSignal(a.homeState.cropQuery)
			a.searchField("搜索作物或种子", cropQuerySig, s.Width(280), s.Height(36))
			ui.Effect(func() {
				if v := cropQuerySig.Get(); v != a.homeState.cropQuery {
					a.homeState.cropQuery = v
					a.invalidateSearch("搜索作物或种子")
				}
			})

		})
		ui.Column().Style(s.Width(s.Fill), s.Background(a.pal.paper), s.BorderWidth(1), s.BorderColor(a.pal.line), s.Radius(14), s.Overflow(s.Clip)).Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.Height(38), s.Align(s.Center), s.Background(a.pal.paper), s.BorderColor(a.pal.line), s.BorderWidth(0, 0, 1, 0)).Children(func() {
				a.cropHeaderCell("种子", 30, false)
				a.cropHeaderCell("田地", 16, false)
				a.cropHeaderCell("生长时间", 16, true)
				a.cropHeaderCell("有效亩产", 16, true)
				a.cropHeaderCell("田·时 / 份", 22, true)
			})
			ui.Column().Style(s.Width(s.Fill)).Children(func() {
				for i, seed := range rows {
					ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.BorderColor(a.pal.line), s.BorderWidth(0, 0, borderBottom(i == len(rows)-1), 0), s.Hover(s.Background(mixColor(a.pal.accentSoft, a.pal.paper, 0.55)))).Children(func() {
						ui.Box().Style(s.Grow(30), s.Padding(11, 14)).Children(func() {
							ui.Column().Style(s.Width(s.Fill), s.Gap(2)).Children(func() {
								ui.Text(seed.Seed.Name).Style(s.FontSize(13), s.FontWeight(s.Bold), s.Ellipsis(seed.Seed.Name))
								ui.Text(seed.Metrics.CropName).Style(s.FontSize(12), s.TextColor(a.pal.muted), s.Ellipsis(seed.Metrics.CropName))
							})
						})
						ui.Box().Style(s.Grow(16), s.Padding(11, 14)).Children(func() {
							ui.Text(strings.Join(seed.Seed.Fields, " / ")).Style(s.FontSize(13), s.NoWrap(true), s.Ellipsis(strings.Join(seed.Seed.Fields, " / ")))
						})
						ui.Box().Style(s.Grow(16), s.Padding(11, 14), s.Align(s.End)).Children(func() {
							text := "—"
							if seed.Metrics.EffGrowMin > 0 {
								text = fmt.Sprintf("%.0f 分", seed.Metrics.EffGrowMin)
							}
							ui.Text(text).Style(s.FontSize(13), s.TextAlign(s.End), s.NoWrap(true))
						})
						ui.Box().Style(s.Grow(16), s.Padding(11, 14), s.Align(s.End)).Children(func() {
							text := "—"
							if seed.Metrics.EffYield > 0 {
								text = cookFmtQty(math.Round(seed.Metrics.EffYield*100) / 100)
							}
							ui.Text(text).Style(s.FontSize(13), s.TextAlign(s.End), s.NoWrap(true))
						})
						ui.Box().Style(s.Grow(24), s.Padding(11, 14), s.Align(s.End)).Children(func() {
							ui.Text(cookPlotHoursText(seed.Metrics.PlotHoursPerUnit)).Style(s.FontSize(13), s.TextAlign(s.End), s.NoWrap(true))
						})
					})
				}
			})
		})
		ui.Text("有效亩产已按当前良田比例、土壤科技折算；生长时间为提速后的估算。").
			Style(s.FontSize(12), s.TextColor(a.pal.muted))
	})
}

func (a *nativeApp) cropHeaderCell(label string, weight float32, right bool) {
	boxAttrs := []s.Attr{s.Grow(weight), s.Padding(10, 14)}
	if right {
		boxAttrs = append(boxAttrs, s.Align(s.End))
	}
	ui.Box().Style(boxAttrs...).Children(func() {
		textAttrs := []s.Attr{s.FontSize(12), s.FontWeight(s.Bold), s.TextColor(a.pal.muted), s.NoWrap(true)}
		if right {
			textAttrs = append(textAttrs, s.TextAlign(s.End))
		}
		ui.Text(label).Style(textAttrs...)
	})
}

// —— 作物 / 果树 ——

type plantedListConfig struct {
	itemLabel  string
	unit       string
	emptyName  string
	emptyHint  string
	emptyInput string
}

func (a *nativeApp) homePlantedCrops() {
	var crops []nativeFruitTree
	if a.inventory != nil {
		crops = a.inventory.Crops
	}
	now := time.Now().Unix()
	grouped := groupPlantedCrops(crops, now)
	readyPlots := 0
	for _, entry := range crops {
		if fruitTreeReady(entry, now) {
			readyPlots++
		}
	}
	stock := a.inventoryStockMap()
	ui.Column().Style(s.Width(s.Fill), s.Gap(14)).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.End), s.Gap(16), s.Wrap(true)).Children(func() {
			ui.Column().Style(s.Grow(1), s.Gap(1)).Children(func() {
				title := fmt.Sprintf("已种植 %d 块作物", len(crops))
				ui.Text(title).Style(s.FontSize(16), s.FontWeight(s.Bold))
				summary := "插件还没有同步到作物数据。"
				if len(crops) > 0 {
					summary = fmt.Sprintf("%d 块可收获；按作物与星级合并，按星级从高到低排序。", readyPlots)
				}
				ui.Text(summary).Style(s.FontSize(12), s.TextColor(a.pal.muted))
			})
			ui.Text("在小玉设置 → 插件里刷新后与游戏同步").
				Style(s.FontSize(12), s.TextColor(a.pal.muted))
		})
		ui.Column().Style(s.Width(s.Fill), s.Background(a.pal.paper), s.BorderWidth(1), s.BorderColor(a.pal.line), s.Radius(14), s.Overflow(s.Clip)).Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.Height(38), s.Align(s.Center), s.Background(a.pal.paper), s.BorderColor(a.pal.line), s.BorderWidth(0, 0, 1, 0)).Children(func() {
				a.cropHeaderCell("作物", 20, false)
				a.cropHeaderCell("星级", 8, false)
				a.cropHeaderCell("数量", 10, true)
				a.cropHeaderCell("剩余成熟时间", 22, true)
				a.cropHeaderCell("收获数量", 40, true)
			})
			ui.Column().Style(s.Width(s.Fill)).Children(func() {
				if len(grouped) == 0 {
					a.plantedCropGroupRow(plantedCropGroup{}, now, true, stock)
					return
				}
				for i, group := range grouped {
					a.plantedCropGroupRow(group, now, i == len(grouped)-1, stock)
				}
			})
		})
		ui.Text("数据来自同步插件；没同步到数据时按一星显示，成熟时间与收获数量显示 --。").
			Style(s.FontSize(12), s.TextColor(a.pal.muted))
	})
}

type plantedCropGroup struct {
	Name         string
	SeedID       int64
	Star         int
	PlotCount    int
	ReadyCount   int
	MinFinish    int64
	MaxFinish    int64
	HarvestCount int
	Harvest      []nativeFruitItem
}

func groupPlantedCrops(crops []nativeFruitTree, now int64) []plantedCropGroup {
	if len(crops) == 0 {
		return nil
	}
	type groupKey struct {
		name string
		star int
	}
	byKey := map[groupKey]int{}
	harvestMaps := map[int]map[int64]int{}
	out := make([]plantedCropGroup, 0)
	for _, entry := range crops {
		name := plantedEntryName(entry, "未读到作物")
		star := entry.Star
		if star <= 0 {
			star = 1
		}
		k := groupKey{name: name, star: star}
		idx, ok := byKey[k]
		if !ok {
			idx = len(out)
			byKey[k] = idx
			harvestMaps[idx] = map[int64]int{}
			out = append(out, plantedCropGroup{
				Name:   name,
				SeedID: entry.SeedID,
				Star:   star,
			})
		}
		g := &out[idx]
		g.PlotCount++
		if fruitTreeReady(entry, now) {
			g.ReadyCount++
		} else if entry.StateFinishTime > 0 {
			if g.MinFinish == 0 || entry.StateFinishTime < g.MinFinish {
				g.MinFinish = entry.StateFinishTime
			}
			if entry.StateFinishTime > g.MaxFinish {
				g.MaxFinish = entry.StateFinishTime
			}
		}
		filteredHarvest, filteredCount := filterHarvestItems(entry.Harvest, entry.HarvestCount)
		g.HarvestCount += filteredCount
		for _, h := range filteredHarvest {
			if harvestMaps[idx][h.ID] == 0 {
				g.Harvest = append(g.Harvest, nativeFruitItem{ID: h.ID, Name: h.Name})
			}
			harvestMaps[idx][h.ID] += h.Count
		}
	}
	for idx := range out {
		for j := range out[idx].Harvest {
			out[idx].Harvest[j].Count = harvestMaps[idx][out[idx].Harvest[j].ID]
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		a, b := out[i], out[j]
		if a.Star != b.Star {
			return a.Star > b.Star
		}
		aReady, bReady := a.ReadyCount > 0, b.ReadyCount > 0
		if aReady != bReady {
			return aReady
		}
		if (a.MinFinish <= 0) != (b.MinFinish <= 0) {
			return b.MinFinish <= 0
		}
		if a.MinFinish != b.MinFinish {
			return a.MinFinish < b.MinFinish
		}
		return a.Name < b.Name
	})
	return out
}

func (a *nativeApp) plantedCropGroupRow(g plantedCropGroup, now int64, last bool, stock map[int64]float64) {
	name := strings.TrimSpace(g.Name)
	if name == "" {
		name = "未读到作物"
	}
	star := g.Star
	if star <= 0 {
		star = 1
	}
	countText := "--"
	if g.PlotCount > 0 {
		countText = fmt.Sprintf("%d 块", g.PlotCount)
	}
	timeText := "--"
	switch {
	case g.PlotCount == 0:
		timeText = "--"
	case g.ReadyCount == g.PlotCount:
		timeText = "可收获"
	case g.ReadyCount > 0 && g.MaxFinish > 0:
		timeText = fmt.Sprintf("可收获 %d / 最晚 %s", g.ReadyCount, fruitTreeDurationText(g.MaxFinish-now))
	case g.MinFinish > 0 && g.MaxFinish > g.MinFinish:
		timeText = fmt.Sprintf("%s ~ %s", fruitTreeDurationText(g.MinFinish-now), fruitTreeDurationText(g.MaxFinish-now))
	case g.MinFinish > 0:
		timeText = fruitTreeDurationText(g.MinFinish - now)
	}
	sub, harvestText := a.formatPlantedHarvest(g.Harvest, g.HarvestCount, stock)
	ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.BorderColor(a.pal.line), s.BorderWidth(0, 0, borderBottom(last), 0), s.Hover(s.Background(mixColor(a.pal.accentSoft, a.pal.paper, 0.55)))).Children(func() {
		ui.Box().Style(s.Grow(20), s.Padding(11, 10)).Children(func() {
			ui.Column().Style(s.Width(s.Fill), s.Gap(2)).Children(func() {
				ui.Text(name).Style(s.FontSize(13), s.FontWeight(s.Bold), s.Ellipsis(name))
				if sub != "" {
					ui.Text(sub).Style(s.FontSize(12), s.TextColor(a.pal.muted), s.Ellipsis(sub))
				}
			})
		})
		ui.Box().Style(s.Grow(8), s.Padding(11, 6)).Children(func() {
			ui.Text(fmt.Sprintf("%d 星", star)).Style(s.FontSize(13), s.NoWrap(true))
		})
		ui.Box().Style(s.Grow(10), s.Padding(11, 6), s.Align(s.End)).Children(func() {
			ui.Text(countText).Style(s.FontSize(13), s.TextAlign(s.End), s.NoWrap(true))
		})
		ui.Box().Style(s.Grow(22), s.Padding(11, 6), s.Align(s.End)).Children(func() {
			ui.Text(timeText).Style(s.FontSize(13), s.TextAlign(s.End), s.NoWrap(true))
		})
		ui.Box().Style(s.Grow(40), s.Padding(11, 6), s.Align(s.End)).Children(func() {
			ui.Text(harvestText).Style(s.FontSize(11), s.TextAlign(s.End), s.NoWrap(true), s.Ellipsis(harvestText))
		})
	})
}

func (a *nativeApp) inventoryStockMap() map[int64]float64 {
	stock := map[int64]float64{}
	if a.inventory != nil {
		for _, item := range a.inventory.Items {
			stock[item.ID] = item.Count
		}
	}
	return stock
}

func plantedEntryName(entry nativeFruitTree, emptyName string) string {
	name := strings.TrimSpace(entry.Name)
	if name == "" {
		if entry.SeedID > 0 {
			return fmt.Sprintf("种子 %d", entry.SeedID)
		}
		return emptyName
	}
	return name
}

func filterHarvestItems(items []nativeFruitItem, rawCount int) ([]nativeFruitItem, int) {
	if len(items) == 0 {
		return nil, rawCount
	}
	out := make([]nativeFruitItem, 0, len(items))
	total := 0
	for _, item := range items {
		// 过滤游戏掉落表里混入的经验/货币等非实物道具（如 id=1003 且无道具名）。
		if item.ID > 0 && item.ID < 10000 && strings.TrimSpace(item.Name) == "" {
			continue
		}
		out = append(out, item)
		total += item.Count
	}
	return out, total
}

func (a *nativeApp) formatPlantedHarvest(items []nativeFruitItem, harvestCount int, stock map[int64]float64) (sub string, harvestText string) {
	detail := make([]string, 0, len(items))
	for _, item := range items {
		label := strings.TrimSpace(item.Name)
		if label == "" {
			label = fmt.Sprintf("道具 %d", item.ID)
		}
		detail = append(detail, fmt.Sprintf("%s ×%d（%s）", label, item.Count, a.fmtCount(stock[item.ID])))
	}
	harvestText = "--"
	if len(detail) > 0 {
		harvestText = strings.Join(detail, "、")
	} else if harvestCount > 0 {
		harvestText = fmt.Sprintf("共 %d 个", harvestCount)
	}
	if harvestCount > 0 {
		sub = fmt.Sprintf("共 %d 个", harvestCount)
	}
	return sub, harvestText
}

func (a *nativeApp) homeTrees() {
	var trees []nativeFruitTree
	if a.inventory != nil {
		trees = a.inventory.Trees
	}
	a.homePlantedList(trees, plantedListConfig{
		itemLabel:  "果树",
		unit:       "棵",
		emptyName:  "未读到果树",
		emptyHint:  "插件还没有同步到果树数据。",
		emptyInput: "未读到果树",
	})
}

func (a *nativeApp) homePlantedList(items []nativeFruitTree, cfg plantedListConfig) {
	rows := make([]nativeFruitTree, len(items))
	copy(rows, items)
	sortFruitTrees(rows)
	now := time.Now().Unix()
	stock := a.inventoryStockMap()
	ready := 0
	for _, entry := range rows {
		if fruitTreeReady(entry, now) {
			ready++
		}
	}
	ui.Column().Style(s.Width(s.Fill), s.Gap(14)).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.End), s.Gap(16), s.Wrap(true)).Children(func() {
			ui.Column().Style(s.Grow(1), s.Gap(1)).Children(func() {
				title := fmt.Sprintf("已种植 0 %s%s", cfg.unit, cfg.itemLabel)
				if len(rows) > 0 {
					title = fmt.Sprintf("已种植 %d %s%s", len(rows), cfg.unit, cfg.itemLabel)
				}
				ui.Text(title).Style(s.FontSize(16), s.FontWeight(s.Bold))
				summary := cfg.emptyHint
				if len(rows) > 0 {
					summary = fmt.Sprintf("%d %s可收获；按星级从高到低排序，同星级按成熟时间。", ready, cfg.unit)
				}
				ui.Text(summary).Style(s.FontSize(12), s.TextColor(a.pal.muted))
			})
			ui.Text("在小玉设置 → 插件里刷新后与游戏同步").
				Style(s.FontSize(12), s.TextColor(a.pal.muted))
		})
		ui.Column().Style(s.Width(s.Fill), s.Background(a.pal.paper), s.BorderWidth(1), s.BorderColor(a.pal.line), s.Radius(14), s.Overflow(s.Clip)).Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.Height(38), s.Align(s.Center), s.Background(a.pal.paper), s.BorderColor(a.pal.line), s.BorderWidth(0, 0, 1, 0)).Children(func() {
				a.cropHeaderCell(cfg.itemLabel, 20, false)
				a.cropHeaderCell("星级", 5, false)
				a.cropHeaderCell("剩余成熟时间", 15, true)
				a.cropHeaderCell("收获数量", 60, true)
			})
			ui.Column().Style(s.Width(s.Fill)).Children(func() {
				if len(rows) == 0 {
					a.fruitTreeRow(nativeFruitTree{}, now, true, stock, cfg.emptyName)
					return
				}
				for i, entry := range rows {
					a.fruitTreeRow(entry, now, i == len(rows)-1, stock, cfg.emptyName)
				}
			})
		})
		ui.Text("数据来自同步插件；没同步到数据时按一星显示，成熟时间与收获数量显示 --。").
			Style(s.FontSize(12), s.TextColor(a.pal.muted))
	})
}

func sortFruitTrees(rows []nativeFruitTree) {
	sort.SliceStable(rows, func(i, j int) bool {
		left, right := rows[i], rows[j]
		leftStar, rightStar := left.Star, right.Star
		if leftStar <= 0 {
			leftStar = 1
		}
		if rightStar <= 0 {
			rightStar = 1
		}
		if leftStar != rightStar {
			return leftStar > rightStar
		}
		if (left.StateFinishTime <= 0) != (right.StateFinishTime <= 0) {
			return right.StateFinishTime <= 0
		}
		if left.StateFinishTime != right.StateFinishTime {
			return left.StateFinishTime < right.StateFinishTime
		}
		return left.GUID < right.GUID
	})
}

func (a *nativeApp) fruitTreeRow(tree nativeFruitTree, now int64, last bool, stock map[int64]float64, emptyName string) {
	name := plantedEntryName(tree, emptyName)
	star := tree.Star
	if star <= 0 {
		star = 1
	}
	filteredHarvest, filteredCount := filterHarvestItems(tree.Harvest, tree.HarvestCount)
	sub, harvestText := a.formatPlantedHarvest(filteredHarvest, filteredCount, stock)
	ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.BorderColor(a.pal.line), s.BorderWidth(0, 0, borderBottom(last), 0), s.Hover(s.Background(mixColor(a.pal.accentSoft, a.pal.paper, 0.55)))).Children(func() {
		ui.Box().Style(s.Grow(20), s.Padding(11, 10)).Children(func() {
			ui.Column().Style(s.Width(s.Fill), s.Gap(2)).Children(func() {
				ui.Text(name).Style(s.FontSize(13), s.FontWeight(s.Bold), s.Ellipsis(name))
				if sub != "" {
					ui.Text(sub).Style(s.FontSize(12), s.TextColor(a.pal.muted), s.Ellipsis(sub))
				}
			})
		})
		ui.Box().Style(s.Grow(5), s.Padding(11, 6)).Children(func() {
			ui.Text(fmt.Sprintf("%d 星", star)).Style(s.FontSize(13), s.NoWrap(true))
		})
		ui.Box().Style(s.Grow(15), s.Padding(11, 6), s.Align(s.End)).Children(func() {
			ui.Text(fruitTreeTimeText(tree, now)).Style(s.FontSize(13), s.TextAlign(s.End), s.NoWrap(true))
		})
		ui.Box().Style(s.Grow(60), s.Padding(11, 6), s.Align(s.End)).Children(func() {
			ui.Text(harvestText).Style(s.FontSize(11), s.TextAlign(s.End), s.NoWrap(true), s.Ellipsis(harvestText))
		})
	})
}

func fruitTreeReady(tree nativeFruitTree, now int64) bool {
	if tree.State == 4 {
		return true
	}
	return tree.StateFinishTime > 0 && tree.StateFinishTime <= now
}

func fruitTreeTimeText(tree nativeFruitTree, now int64) string {
	if fruitTreeReady(tree, now) {
		return "可收获"
	}
	if tree.StateFinishTime <= 0 {
		return "--"
	}
	return fruitTreeDurationText(tree.StateFinishTime - now)
}

func fruitTreeDurationText(left int64) string {
	if left < 60 {
		return "不到 1 分钟"
	}
	hours := left / 3600
	minutes := left % 3600 / 60
	if hours >= 24 {
		return fmt.Sprintf("%d 天 %d 小时", hours/24, hours%24)
	}
	if hours <= 0 {
		return fmt.Sprintf("%d 分钟", minutes)
	}
	return fmt.Sprintf("%d 小时 %d 分", hours, minutes)
}

// —— 推荐 ——
