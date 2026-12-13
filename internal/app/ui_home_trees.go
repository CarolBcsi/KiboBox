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

func (a *nativeApp) homeCrops() {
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

// —— 果树 ——

func (a *nativeApp) homeTrees() {
	var trees []nativeFruitTree
	if a.inventory != nil {
		trees = a.inventory.Trees
	}
	rows := make([]nativeFruitTree, len(trees))
	copy(rows, trees)
	sortFruitTrees(rows)
	now := time.Now().Unix()
	stock := map[int64]float64{}
	if a.inventory != nil {
		for _, item := range a.inventory.Items {
			stock[item.ID] = item.Count
		}
	}
	ready := 0
	for _, tree := range rows {
		if fruitTreeReady(tree, now) {
			ready++
		}
	}
	ui.Column().Style(s.Width(s.Fill), s.Gap(14)).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.End), s.Gap(16), s.Wrap(true)).Children(func() {
			ui.Column().Style(s.Grow(1), s.Gap(1)).Children(func() {
				title := "已种植 0 棵果树"
				if len(rows) > 0 {
					title = fmt.Sprintf("已种植 %d 棵果树", len(rows))
				}
				ui.Text(title).Style(s.FontSize(16), s.FontWeight(s.Bold))
				summary := "插件还没有采到果树数据。"
				if len(rows) > 0 {
					summary = fmt.Sprintf("%d 棵可收获；按星级从高到低排序，同星级按成熟时间。", ready)
				}
				ui.Text(summary).Style(s.FontSize(12), s.TextColor(a.pal.muted))
			})
			ui.Text("在小玉设置 → 插件里刷新后与游戏同步").
				Style(s.FontSize(12), s.TextColor(a.pal.muted))
		})
		ui.Column().Style(s.Width(s.Fill), s.Background(a.pal.paper), s.BorderWidth(1), s.BorderColor(a.pal.line), s.Radius(14), s.Overflow(s.Clip)).Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.Height(38), s.Align(s.Center), s.Background(a.pal.paper), s.BorderColor(a.pal.line), s.BorderWidth(0, 0, 1, 0)).Children(func() {
				a.cropHeaderCell("果树", 20, false)
				a.cropHeaderCell("星级", 5, false)
				a.cropHeaderCell("剩余成熟时间", 15, true)
				a.cropHeaderCell("收获数量", 60, true)
			})
			ui.Column().Style(s.Width(s.Fill)).Children(func() {
				if len(rows) == 0 {
					a.fruitTreeRow(nativeFruitTree{}, now, true, stock)
					return
				}
				for i, tree := range rows {
					a.fruitTreeRow(tree, now, i == len(rows)-1, stock)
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

func (a *nativeApp) fruitTreeRow(tree nativeFruitTree, now int64, last bool, stock map[int64]float64) {
	name := strings.TrimSpace(tree.Name)
	if name == "" {
		if tree.SeedID > 0 {
			name = fmt.Sprintf("种子 %d", tree.SeedID)
		} else {
			name = "未读到果树"
		}
	}
	star := tree.Star
	if star <= 0 {
		star = 1
	}
	detail := make([]string, 0, len(tree.Harvest))
	for _, item := range tree.Harvest {
		label := strings.TrimSpace(item.Name)
		if label == "" {
			label = fmt.Sprintf("道具 %d", item.ID)
		}
		detail = append(detail, fmt.Sprintf("%s ×%d（%s）", label, item.Count, a.fmtCount(stock[item.ID])))
	}
	harvestText := "--"
	if len(detail) > 0 {
		harvestText = strings.Join(detail, "、")
	} else if tree.HarvestCount > 0 {
		harvestText = fmt.Sprintf("共 %d 个", tree.HarvestCount)
	}
	sub := "--"
	if tree.HarvestCount > 0 {
		sub = fmt.Sprintf("共 %d 个", tree.HarvestCount)
	}
	ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.BorderColor(a.pal.line), s.BorderWidth(0, 0, borderBottom(last), 0), s.Hover(s.Background(mixColor(a.pal.accentSoft, a.pal.paper, 0.55)))).Children(func() {
		ui.Box().Style(s.Grow(20), s.Padding(11, 10)).Children(func() {
			ui.Column().Style(s.Width(s.Fill), s.Gap(2)).Children(func() {
				ui.Text(name).Style(s.FontSize(13), s.FontWeight(s.Bold), s.Ellipsis(name))
				ui.Text(sub).Style(s.FontSize(12), s.TextColor(a.pal.muted), s.Ellipsis(sub))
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
	left := tree.StateFinishTime - now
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
