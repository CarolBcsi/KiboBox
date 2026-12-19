package app

import (
	"fmt"
	"sort"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// forgeDetailBody 是装备锻造条目的详情：装备信息、主配方材料、随机产出池与织造图谱品阶概率。
func (a *nativeApp) forgeDetailBody(item *nativeCraftItem, fi *nativeForgeItem, items []*nativeCraftItem) {
	pool := a.forgePoolByID[fi.PrimaryPoolID]
	ui.Column().Style(s.Width(s.Fill), s.NoShrink(true), s.Padding(14, 16, 16, 16), s.Gap(14)).Children(func() {
		a.forgeDetailHead(fi)
		a.forgeDetailStats(item, fi)
		a.forgeDetailRecipe(fi, pool, items)
		if pool != nil {
			a.forgeDetailPool(fi, pool, items)
		}
		a.forgeDetailGradeTable(fi)
		a.forgeDetailDesc(fi)
	})
}

func (a *nativeApp) forgeDetailHead(fi *nativeForgeItem) {
	ui.Row().Style(s.Width(s.Fill), s.Align(s.Start), s.Gap(12)).Children(func() {
		a.image(nativeDataImagePath(fi.Image), 56, 56, nativeInitial(fi.Name))
		ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
			ui.Text(fi.Name).Style(s.FontSize(20), s.FontWeight(s.Bold), s.LineHeight(1.25))
			ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Gap(4), s.Margin(5, 0, 0, 0)).Children(func() {
				a.craftDetailTag(fi.Tier, false)
				a.craftDetailTag(forgeRarityName(fi.Rarity), false)
				if fi.SlotName != "" {
					a.craftDetailTag(fi.SlotName, false)
				}
				if fi.SetName != "" {
					a.craftDetailTag(fi.SetName, false)
				}
				a.craftDetailTag(fi.Facility, true)
			})
		})
	})
}

func (a *nativeApp) forgeDetailStats(item *nativeCraftItem, fi *nativeForgeItem) {
	info := a.craftInfo(item)
	time := a.craftTimeInfo(item)
	rounds := "—"
	if info.HasInfo {
		rounds = craftRoundsText(info) + " 轮"
	}
	currentTip := "按当前加工提速折算"
	if time.Reduction > 0 {
		currentTip = fmt.Sprintf("基础 %s，耗时减少 %s%%", fmtDuration(time.Base), a.fmtCount(time.Reduction))
	} else if time.Speed > 0 {
		currentTip = fmt.Sprintf("基础 %s，按加工提速 %s%% 折算", fmtDuration(time.Base), a.fmtCount(time.Speed))
	}
	baseTip := ""
	if pool := a.forgePoolByID[fi.PrimaryPoolID]; pool != nil && pool.TimeMinutes > 0 {
		baseTip = fmt.Sprintf("%g 分钟/轮", pool.TimeMinutes)
	}
	stats := [][3]string{
		{"拥有", a.fmtCount(a.stock[item.Name]), ""},
		{"单件概率", fmt.Sprintf("%.2f%%", forgePrimaryChance(fi)), "主配方随机池中产出这件装备的概率"},
		{"单轮产出", "×1", ""},
		{"当前耗时", fmtDuration(time.Current), currentTip},
		{"初始耗时", fmtDuration(time.Base), baseTip},
		{"最多可做", rounds, "按主配方固定材料库存估算"},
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

func (a *nativeApp) forgeDetailRecipe(fi *nativeForgeItem, pool *nativeForgePool, items []*nativeCraftItem) {
	if pool == nil {
		return
	}
	title := fmt.Sprintf("配方 · 上游 · %s · 难度%d", pool.Name, pool.Difficulty)
	count := ""
	if len(pool.Materials) > 0 {
		count = fmt.Sprintf("%d 种材料", len(pool.Materials))
	}
	a.craftDetailSectionBlock(func() {
		a.craftDetailSectionHead(title, count)
		if len(pool.Materials) > 0 {
			for i := range pool.Materials {
				a.craftMaterialRow(pool.Materials[i], i == len(pool.Materials)-1 && len(pool.MaterialGroups) == 0 && pool.Locate == nil, items)
			}
		} else {
			ui.Text("无固定材料。").Style(s.FontSize(12.5), s.TextColor(a.pal.muted), s.Padding(7, 0))
		}
		if len(pool.MaterialGroups) > 0 {
			ui.Column().Style(s.Width(s.Fill), s.Gap(5), s.Padding(4, 0, 0, 0)).Children(func() {
				ui.Text("可选材料（任选一种）").Style(s.FontSize(11), s.TextColor(a.pal.muted), s.NoWrap(true))
				for _, group := range pool.MaterialGroups {
					ui.Row().Style(s.Width(s.Fill), s.Gap(10), s.Wrap(true), s.Align(s.Center)).Children(func() {
						for _, m := range group.Materials {
							ui.Row().Style(s.Align(s.Center), s.Gap(4)).Children(func() {
								a.image(a.storageImageByName(m.Name), 20, 20, nativeInitial(m.Name))
								ui.Text(fmt.Sprintf("%s ×%s", m.Name, a.fmtCount(m.Quantity))).Style(s.FontSize(11.5), s.TextColor(a.pal.ink), s.NoWrap(true))
							})
						}
					})
				}
			})
		}
		if pool.Locate != nil {
			ui.Text(fmt.Sprintf("%s ×%s（使用织造图谱指定该装备时额外消耗；不用图谱则从随机池抽取）", pool.Locate.Name, a.fmtCount(pool.Locate.Quantity))).
				Style(s.FontSize(11), s.TextColor(a.pal.muted), s.LineHeight(1.5), s.Padding(4, 0, 0, 0))
		}
	})
}

func (a *nativeApp) forgeDetailPool(fi *nativeForgeItem, pool *nativeForgePool, items []*nativeCraftItem) {
	a.craftDetailSectionBlock(func() {
		a.craftDetailSectionHead(fmt.Sprintf("随机产出池 · %s · 难度%d", pool.Name, pool.Difficulty), forgePoolRarityText(pool))
		ui.Text("不使用织造图谱时，先从池中按概率抽 1 件装备，再按锻造评分抽品阶；单件概率已含稀有度与权重。").Style(s.FontSize(11), s.TextColor(a.pal.muted), s.LineHeight(1.5))
		// 详情里把高稀有度排前面，金装池的当前装备更容易直接看到。
		poolItems := make([]nativeForgePoolItem, len(pool.Items))
		copy(poolItems, pool.Items)
		sort.SliceStable(poolItems, func(i, j int) bool {
			if poolItems[i].Rarity != poolItems[j].Rarity {
				return poolItems[i].Rarity > poolItems[j].Rarity
			}
			if poolItems[i].Chance != poolItems[j].Chance {
				return poolItems[i].Chance > poolItems[j].Chance
			}
			return poolItems[i].Name < poolItems[j].Name
		})
		for i := range poolItems {
			pi := poolItems[i]
			last := i == len(poolItems)-1
			current := pi.ID == fi.ID
			borderWidth := float32(1)
			if last {
				borderWidth = float32(0)
			}
			background := s.Transparent
			nameColor := a.pal.ink
			if current {
				background = mixColor(a.pal.accentSoft, a.pal.paper, 0.45)
				nameColor = a.pal.accent
			}
			rowAttrs := []s.Attr{
				s.Width(s.Fill), s.Padding(5, 4), s.Radius(9), s.Background(background),
				s.BorderColor(a.pal.line), s.Align(s.Center), s.Gap(8), s.BorderWidth(0, 0, borderWidth, 0),
				s.Cursor(s.CursorPointer),
			}
			if !current {
				rowAttrs = append(rowAttrs, s.Hover(s.Background(mixColor(a.pal.accentSoft, a.pal.paper, 0.58))), ui.Animate(buttonPressMotion), s.Pressed(s.Scale(0.992)))
			}
			row := ui.ButtonBase().Style(rowAttrs...).Children(func() {
				a.image(nativeDataImagePath(pi.Image), 26, 26, nativeInitial(pi.Name))
				ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(1)).Children(func() {
					ui.Text(pi.Name).Style(s.FontSize(12), s.FontWeight(s.Bold), s.TextColor(nameColor), s.Ellipsis(pi.Name))
					sub := forgeRarityName(pi.Rarity)
					if pi.SlotName != "" {
						sub += " · " + pi.SlotName
					}
					if pi.SetName != "" {
						sub += " · " + pi.SetName
					}
					ui.Text(sub).Style(s.FontSize(10.5), s.TextColor(a.pal.muted), s.NoWrap(true), s.Ellipsis(sub))
				})
				ui.Text(fmt.Sprintf("%.2f%%", pi.Chance)).Style(s.FontSize(11.5), s.FontWeight(s.Bold), s.TextColor(a.pal.ink), s.NoWrap(true))
			})
			if !current {
				id := forgeCraftPrefix + pi.ID
				row.OnClick(func() {
					a.jumpCraftTarget(id, items)
				})
			}
		}
		if len(fi.Pools) > 1 {
			ui.Column().Style(s.Width(s.Fill), s.Gap(3), s.Padding(6, 0, 0, 0)).Children(func() {
				ui.Text("其他产出配方").Style(s.FontSize(11), s.FontWeight(s.Bold), s.TextColor(a.pal.muted))
				for _, ref := range fi.Pools {
					if ref.PoolID == fi.PrimaryPoolID {
						continue
					}
					text := fmt.Sprintf("%s · 难度%d · 单件 %.2f%%", ref.PoolName, ref.Difficulty, ref.Chance)
					ui.Text(text).Style(s.FontSize(11), s.TextColor(a.pal.muted), s.NoWrap(true), s.Ellipsis(text))
				}
			})
		}
	})
}

func (a *nativeApp) forgeDetailGradeTable(fi *nativeForgeItem) {
	if a.forging == nil {
		return
	}
	names := a.forging.GradeNames(fi.Rarity)
	scores := []int{0, 50, 60, 70, 80, 87, 88, 100}
	a.craftDetailSectionBlock(func() {
		a.craftDetailSectionHead("织造图谱 · 品阶概率", forgeRarityName(fi.Rarity)+" "+fi.Tier)
		ui.Text("用织造图谱指定该装备时，按派驻奇波锻造评分抽品阶（不派驻 = 无奇波）；普通随机锻造出金装后同样按这张表抽品阶。").Style(s.FontSize(11), s.TextColor(a.pal.muted), s.LineHeight(1.5))
		ui.Row().Style(s.Width(s.Fill), s.Gap(4), s.Align(s.Center)).Children(func() {
			ui.Text("评分").Style(s.Width(40), s.FontSize(10.5), s.TextColor(a.pal.muted), s.NoWrap(true))
			for _, name := range names {
				ui.Text(name).Style(s.Grow(1), s.FontSize(10.5), s.TextColor(a.pal.muted), s.NoWrap(true), s.TextAlign(s.End))
			}
		})
		for _, score := range scores {
			rates := a.forging.GradeRates(fi.Rarity, score)
			label := fmt.Sprintf("%d", score)
			if score == 0 {
				label = "不派驻"
			}
			ui.Row().Style(s.Width(s.Fill), s.Gap(4), s.Align(s.Center)).Children(func() {
				ui.Text(label).Style(s.Width(40), s.FontSize(10.5), s.TextColor(a.pal.muted), s.NoWrap(true))
				for i := range names {
					v := 0.0
					if i < len(rates) {
						v = rates[i]
					}
					ui.Text(fmt.Sprintf("%.2f%%", v)).Style(s.Grow(1), s.FontSize(10.5), s.NoWrap(true), s.TextAlign(s.End))
				}
			})
		}
		ui.Text("评分 1–100 完整表按官方公示公式计算；不派驻行即随机锻造出金后的基础分布。").Style(s.FontSize(10.5), s.TextColor(a.pal.muted), s.LineHeight(1.5), s.Padding(4, 0, 0, 0))
	})
}

func (a *nativeApp) forgeDetailDesc(fi *nativeForgeItem) {
	a.craftDetailSectionBlock(func() {
		a.craftDetailSectionHead("说明", "")
		if fi.SetName != "" {
			ui.Text("套装："+fi.SetName).Style(s.FontSize(12.5), s.LineHeight(1.6))
		}
		if fi.Desc != "" {
			ui.Text(fi.Desc).Style(s.FontSize(12.5), s.LineHeight(1.65))
		} else if fi.SetName == "" {
			ui.Text("暂无说明。").Style(s.FontSize(12.5), s.TextColor(a.pal.muted), s.Padding(7, 0))
		}
	})
}
