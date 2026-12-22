package app

import (
	"fmt"
	"strings"
	"time"

	"kogyokubox/internal/config"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const (
	weeklyPanelWidth  = 340
	weeklyPanelHeight = 320
)

// 顶栏浮层和桌面小组件共用旧快照的上限回退值，不修改插件原始数据。
func weeklyWithDefaults(wk nativeWeekly) nativeWeekly {
	if wk.HomeSellLimit <= 0 {
		wk.HomeSellLimit = 10000000
	}
	if wk.WeeklyBossMax <= 0 {
		wk.WeeklyBossMax = 3
	}
	if wk.CrisisKeyMax <= 0 {
		wk.CrisisKeyMax = 10
	}
	if wk.CrisisBrightKeyMax <= 0 {
		wk.CrisisBrightKeyMax = 5
	}
	if wk.AbyssStarMax <= 0 {
		wk.AbyssStarMax = 21
	}
	wk.HomeSellIncome = max(0, wk.HomeSellIncome)
	wk.WeeklyBossRemain = max(0, wk.WeeklyBossRemain)
	return wk
}

func formatIntWithCommas(v int64) string {
	neg := v < 0
	if neg {
		v = -v
	}
	raw := fmt.Sprintf("%d", v)
	n := len(raw)
	if n <= 3 {
		if neg {
			return "-" + raw
		}
		return raw
	}
	var b strings.Builder
	if neg {
		b.WriteByte('-')
	}
	rem := n % 3
	if rem > 0 {
		b.WriteString(raw[:rem])
		if rem < n {
			b.WriteByte(',')
		}
	}
	for i := rem; i < n; i += 3 {
		b.WriteString(raw[i : i+3])
		if i+3 < n {
			b.WriteByte(',')
		}
	}
	return b.String()
}

func formatRemainDHM(d time.Duration) string {
	if d <= 0 {
		return "已结束"
	}
	totalMin := int(d.Minutes())
	if totalMin <= 0 {
		return "不足1分钟"
	}
	days := totalMin / (24 * 60)
	hours := (totalMin % (24 * 60)) / 60
	mins := totalMin % 60
	if days > 0 {
		return fmt.Sprintf("%d天%d小时%d分", days, hours, mins)
	}
	if hours > 0 {
		return fmt.Sprintf("%d小时%d分", hours, mins)
	}
	return fmt.Sprintf("%d分钟", mins)
}

var rareKiboServerLoc = time.FixedZone("CST", 8*3600)

// currentRareKiboCycleKey 返回当前所处的稀有奇波刷新周期键（YYYYMMDD，按服务器时间 UTC+8，
// 对齐游戏 MapStore.BuildMythicalPetExploreTipCycleKey：取最近一个 <= now 的周一或周四 04:00）。
func currentRareKiboCycleKey(now time.Time) string {
	t := now.In(rareKiboServerLoc)
	base := time.Date(t.Year(), t.Month(), t.Day(), 4, 0, 0, 0, rareKiboServerLoc)
	for offset := 0; offset <= 7; offset++ {
		cand := base.AddDate(0, 0, -offset)
		wd := cand.Weekday()
		if (wd == time.Monday || wd == time.Thursday) && !cand.After(t) {
			return cand.Format("20060102")
		}
	}
	return base.Format("20060102")
}

// totalRareKiboCycles 计算自 2026-11-26 04:00 (UTC+8) 起至今累计经历的周一/周四 04:00 刷新轮数。
func totalRareKiboCycles(now time.Time) int {
	t := now.In(rareKiboServerLoc)
	launch := time.Date(2026, 11, 26, 4, 0, 0, 0, rareKiboServerLoc)
	if t.Before(launch) {
		return 0
	}
	count := 1
	cur := launch.AddDate(0, 0, 1)
	for !cur.After(t) {
		wd := cur.Weekday()
		if wd == time.Monday || wd == time.Thursday {
			count++
		}
		cur = cur.AddDate(0, 0, 1)
	}
	return count
}

func rareKiboBaselineKey(playerName, kiboID string) string {
	p := strings.TrimSpace(playerName)
	if p == "" {
		p = "_default"
	}
	return p + ":" + kiboID
}

// syncRareKiboBaselines 在内存和 settings.json 中同步当前角色各稀有奇波的周期基线（仅作旧版插件回退）。
// 优先采用快照自身 CollectedAt 所属周期，避免跨轮重启后把旧快照的数值写入新周期基线；
// 跨轮时一律从当前值重置基线，不再把「上一轮抓完未同步」误判成「本轮先抓后开」。
func (a *nativeApp) syncRareKiboBaselines(now time.Time) {
	if a.inventory == nil || a.inventory.Weekly == nil {
		return
	}
	wk := a.inventory.Weekly
	sampleAt := now
	if wk.CollectedAt > 0 {
		sampleAt = time.Unix(wk.CollectedAt, 0)
	}
	cycles := totalRareKiboCycles(sampleAt)
	if cycles <= 0 {
		return
	}
	changed := false
	if a.settings.RareKiboBaselines == nil {
		a.settings.RareKiboBaselines = map[string]config.RareKiboBaseline{}
	}
	for _, item := range []struct {
		id     string
		obtain *int
	}{
		{id: "500220", obtain: wk.NebulaObtainCount},
		{id: "500313", obtain: wk.VelvetObtainCount},
	} {
		if item.obtain == nil || *item.obtain < 0 {
			continue
		}
		cur := *item.obtain
		key := rareKiboBaselineKey(a.inventory.PlayerName, item.id)
		prev, ok := a.settings.RareKiboBaselines[key]
		if !ok || prev.CycleID < cycles {
			a.settings.RareKiboBaselines[key] = config.RareKiboBaseline{
				CycleID:        cycles,
				BaselineObtain: cur,
				LastObtain:     cur,
			}
			changed = true
			continue
		}
		if prev.CycleID == cycles && cur != prev.LastObtain {
			prev.LastObtain = cur
			if cur < prev.BaselineObtain {
				prev.BaselineObtain = cur
			}
			a.settings.RareKiboBaselines[key] = prev
			changed = true
		}
	}
	if changed {
		_ = (SettingsService{}).Save(a.settings)
	}
}

func (a *nativeApp) rareKiboRemain(wk *nativeWeekly, kiboID string, obtainCount *int, now time.Time) (int, bool) {
	// 1. 优先采用游戏 MapStore 原生同步的幻域兽周期状态（服务器 ClientCustomOptions 权威数据源）。
	if wk != nil && wk.MythicalReady {
		var unlocked, canShow bool
		var processedCycle string
		switch kiboID {
		case "500220":
			unlocked = wk.NebulaMythicalUnlocked
			processedCycle = strings.TrimSpace(wk.NebulaMythicalCycle)
			canShow = wk.NebulaMythicalCanShow
		case "500313":
			unlocked = wk.VelvetMythicalUnlocked
			processedCycle = strings.TrimSpace(wk.VelvetMythicalCycle)
			canShow = wk.VelvetMythicalCanShow
		}
		curCycle := currentRareKiboCycleKey(now)
		if processedCycle != "" && processedCycle == curCycle {
			return 0, true
		}
		if unlocked {
			return 1, true
		}
		if canShow {
			if wk.CollectedAt <= 0 || currentRareKiboCycleKey(time.Unix(wk.CollectedAt, 0)) == curCycle {
				return 1, true
			}
		}
		return 0, false
	}

	// 2. 兼容老版本插件快照（无 mythical_* 字段）：仅按本轮内增量判断，不再用累计总数 >= 轮数硬判已星结。
	if obtainCount == nil || *obtainCount < 0 {
		return 0, false
	}
	cur := *obtainCount
	cycles := totalRareKiboCycles(now)
	if cycles <= 0 {
		return 0, true
	}
	if a.inventory != nil && a.settings.RareKiboBaselines != nil {
		key := rareKiboBaselineKey(a.inventory.PlayerName, kiboID)
		if b, ok := a.settings.RareKiboBaselines[key]; ok && b.CycleID == cycles && cur > b.BaselineObtain {
			return 0, true
		}
	}
	return 1, true
}

// abyssPeriodEnd 返回当前轮换深渊周期的结束时间；若快照未带入时间戳则按配置表 2026-12-22 04:00 起每 14 天轮换推算。
func abyssPeriodEnd(wk *nativeWeekly, now time.Time) time.Time {
	if wk != nil && wk.AbyssEndAt > 0 {
		return time.Unix(wk.AbyssEndAt, 0)
	}
	endAt := time.Date(2026, 12, 22, 4, 0, 0, 0, rareKiboServerLoc)
	for !endAt.After(now) {
		endAt = endAt.AddDate(0, 0, 14)
	}
	return endAt
}

// nextRareKiboRefresh 计算下一个周一或周四 04:00（UTC+8，星云伊欧、绒心布里尼刷新时刻）。
func nextRareKiboRefresh(now time.Time) time.Time {
	t := now.In(rareKiboServerLoc)
	base := time.Date(t.Year(), t.Month(), t.Day(), 4, 0, 0, 0, rareKiboServerLoc)
	for offset := 0; offset <= 7; offset++ {
		cand := base.AddDate(0, 0, offset)
		wd := cand.Weekday()
		if (wd == time.Monday || wd == time.Thursday) && cand.After(t) {
			return cand.In(now.Location())
		}
	}
	return base.AddDate(0, 0, 7).In(now.Location())
}

func (a *nativeApp) jumpToCatalogByKibo(kiboID, kiboName string) {
	if a.weeklyOpen != nil {
		a.weeklyOpen.Set(false)
	}
	a.catalogState.subview = 0
	a.setPage(nativePageCatalog)
	if a.catalog == nil {
		return
	}
	if item := a.catalogItemByID(kiboID); item != nil {
		a.showCatalogDetails(item.ID)
		return
	}
	for i := range a.catalog.Items {
		if a.catalog.Items[i].Name == kiboName {
			a.showCatalogDetails(a.catalog.Items[i].ID)
			return
		}
	}
}

func (a *nativeApp) openWeeklyModal() {
	a.ensureStaminaTicker()
	a.weeklyPanelX, a.weeklyPanelY, a.weeklyShiftX, a.weeklyShiftY, a.weeklyScale =
		a.computeTopGroupPopoverLayout(a.playerNameAnchor, weeklyPanelWidth, weeklyPanelHeight)
	a.weeklyOpen.Set(true)
	a.wakeStaminaTicker()
}

func (a *nativeApp) weeklyModal() {
	ui.DialogBase(a.weeklyOpen, func(backdrop, panel ui.Element) {
		backdrop.Style(s.Background(s.Transparent), s.Padding(0), s.Align(s.Start), s.Justify(s.Start))
		panel.Style(
			s.Position(s.Absolute),
			s.Left(a.weeklyPanelX),
			s.Top(a.weeklyPanelY),
			s.Width(weeklyPanelWidth),
			s.MaxWidth(weeklyPanelWidth),
			s.Padding(0),
			s.Background(s.RGBA(0, 0, 0, 0)),
			s.BorderWidth(0),
			s.Origin(0.5, 0),
			ui.Animate(settingsGrowMotion),
			s.Enter(
				s.Translate(a.weeklyShiftX, a.weeklyShiftY),
				s.Scale(a.weeklyScale),
			),
			s.Exit(
				s.Translate(a.weeklyShiftX, a.weeklyShiftY),
				s.Scale(a.weeklyScale),
			),
		).Label("weekly-popover")
		panel.Children(func() {
			spec := a.glassFloatingCardSpec()
			ui.Column().Style(
				s.Width(s.Fill), s.Radius(radiusDialog), s.Overflow(s.Clip),
				s.BorderWidth(1), s.BorderColor(spec.border), s.Shadow(spec.shadow),
			).Material(spec.material).Children(func() {
				ui.Column().Style(
					s.Width(s.Fill),
					ui.Animate(settingsBodyFadeMotion),
					s.Enter(s.Opacity(0)),
					s.Exit(s.Opacity(0)),
				).Cache().Children(func() {
					a.weeklyPopoverBody(weeklyPanelWidth)
				})
			})
		})
	})
}

func (a *nativeApp) weeklyPopoverBody(innerW float32) {
	var cardBG, cardBorder, trackBG s.Color
	if a.dark {
		cardBG = s.RGBA(255, 255, 255, 0.05)
		cardBorder = s.RGBA(255, 255, 255, 0.09)
		trackBG = s.RGBA(255, 255, 255, 0.12)
	} else {
		cardBG = s.RGBA(255, 255, 255, 0.42)
		cardBorder = s.RGBA(15, 23, 42, 0.08)
		trackBG = s.RGBA(15, 23, 42, 0.10)
	}

	warnColor := s.Hex("#d97706")
	if a.dark {
		warnColor = s.Hex("#fbbf24")
	}

	playerName := "星临者"
	if a.inventory != nil && a.inventory.PlayerName != "" {
		playerName = a.inventory.PlayerName
	}

	ui.Column().Style(s.Width(innerW), s.Padding(12, 14), s.Gap(9)).Children(func() {
		// 1. 标题栏
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(6)).Children(func() {
			ui.Text(playerName).Style(s.FontSize(13.5), s.FontWeight(s.Bold), s.TextColor(a.pal.ink))
			ui.Box().Style(s.Grow(1))
			if a.inventory != nil && a.inventory.PlayerLV > 0 {
				ui.Text(fmt.Sprintf("星识 Lv.%d · 家园 Lv.%d", a.inventory.PlayerLV, a.inventory.HomeLV)).
					Style(s.FontSize(11), s.TextColor(a.pal.muted))
			}
		})

		// 1.5 标签切换：周常进度 | 持有资产
		if a.weeklyTab == nil {
			a.weeklyTab = ui.NewSignal("weekly")
		}
		ui.Row().Style(s.Width(s.Fill), s.Gap(6), s.Align(s.Center)).Children(func() {
			ui.Dynamic(func() {
				cur := a.weeklyTab.Get()
				if cur == "" {
					cur = "weekly"
				}
				a.craftChip("weekly-tab-pill", "weekly", "周常进度", cur == "weekly", func() {
					a.weeklyTab.Set("weekly")
				}).Label("weekly-tab-weekly")
			})
			ui.Dynamic(func() {
				cur := a.weeklyTab.Get()
				if cur == "" {
					cur = "weekly"
				}
				a.craftChip("weekly-tab-pill", "assets", "持有资产", cur == "assets", func() {
					a.weeklyTab.Set("assets")
				}).Label("weekly-tab-assets")
			})
		})

		ui.Dynamic(func() {
			curTab := a.weeklyTab.Get()
			if curTab == "assets" {
				a.weeklyAssetsBody(cardBG, cardBorder)
				return
			}
			a.weeklyProgressBody(innerW, cardBG, cardBorder, trackBG, warnColor)
		})
	})
}

func (a *nativeApp) weeklyProgressBody(innerW float32, cardBG, cardBorder, trackBG, warnColor s.Color) {

		var wk *nativeWeekly
		if a.inventory != nil {
			wk = a.inventory.Weekly
		}
		if wk == nil {
			ui.Column().Style(
				s.Width(s.Fill), s.Padding(12, 12), s.Radius(12),
				s.Background(cardBG), s.BorderWidth(1), s.BorderColor(cardBorder), s.Gap(4),
			).Children(func() {
				ui.Text("暂无周常快照").Style(s.FontSize(12.5), s.FontWeight(s.Bold), s.TextColor(a.pal.ink))
				ui.Text("请进入游戏大世界后点击右上角刷新按钮重新同步。").
					Style(s.FontSize(11), s.TextColor(a.pal.muted))
			})
			return
		}

		// 2. 本周出售硬币
		progress := weeklyWithDefaults(*wk)
		limit, income := progress.HomeSellLimit, progress.HomeSellIncome
		remainSell := limit - income
		if remainSell < 0 {
			remainSell = 0
		}
		ratio := float32(income) / float32(limit)
		if ratio < 0 {
			ratio = 0
		}
		if ratio > 1 {
			ratio = 1
		}
		barW := (innerW - 28 - 20) * ratio
		ui.Column().Style(
			s.Width(s.Fill), s.Padding(9, 10), s.Radius(12),
			s.Background(cardBG), s.BorderWidth(1), s.BorderColor(cardBorder), s.Gap(6),
		).Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center)).Children(func() {
				ui.Text("本周出售硬币").Style(s.FontSize(11.5), s.FontWeight(s.Bold), s.TextColor(a.pal.ink))
				ui.Box().Style(s.Grow(1))
				ui.Text(fmt.Sprintf("%s / %s", formatIntWithCommas(income), formatIntWithCommas(limit))).
					Style(s.FontSize(11.5), s.FontWeight(s.Bold), s.TextColor(a.pal.ink))
			})
			ui.Box().Style(s.Width(s.Fill), s.Height(5), s.Radius(999), s.Background(trackBG), s.Overflow(s.Clip)).Children(func() {
				if barW > 0 {
					ui.Box().Style(s.Width(barW), s.Height(5), s.Radius(999), s.Background(a.pal.accent))
				}
			})
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center)).Children(func() {
				if remainSell > 0 {
					ui.Text(fmt.Sprintf("本周剩余可售 %s", formatIntWithCommas(remainSell))).
						Style(s.FontSize(11), s.TextColor(a.pal.muted))
				} else {
					ui.Text("本周出售额度已达上限").Style(s.FontSize(11), s.TextColor(a.pal.muted))
				}
				ui.Box().Style(s.Grow(1))
				ui.Text("周一 00:00 刷新").Style(s.FontSize(10.5), s.TextColor(a.pal.muted))
			})
		})

		// 3. 周本与危机讨伐
		bossMax, bossRemain := progress.WeeklyBossMax, progress.WeeklyBossRemain
		ui.Column().Style(
			s.Width(s.Fill), s.Padding(9, 10), s.Radius(12),
			s.Background(cardBG), s.BorderWidth(1), s.BorderColor(cardBorder), s.Gap(6),
		).Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center)).Children(func() {
				ui.Text("周本剩余领奖次数").Style(s.FontSize(11.5), s.TextColor(a.pal.muted))
				ui.Box().Style(s.Grow(1))
				if bossRemain > 0 {
					ui.Row().Style(s.Align(s.Center), s.Gap(6)).Children(func() {
						ui.Row().Style(s.Padding(1, 6), s.Radius(999), s.Background(s.RGBA(217, 119, 6, 0.14))).Children(func() {
							ui.Text("周常前用掉").Style(s.FontSize(10), s.TextColor(warnColor))
						})
						ui.Text(fmt.Sprintf("%d/%d", bossRemain, bossMax)).
							Style(s.FontSize(12), s.FontWeight(s.Bold), s.TextColor(warnColor))
					})
				} else {
					ui.Text(fmt.Sprintf("0/%d · 已用完", bossMax)).
						Style(s.FontSize(11.5), s.TextColor(a.pal.ink))
				}
			})
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center)).Children(func() {
				ui.Text("幻域兽每周星结").Style(s.FontSize(11.5), s.TextColor(a.pal.muted))
				ui.Box().Style(s.Grow(1))
				if wk.ResonanceCrystal > 0 {
					ui.Text("未星结").Style(s.FontSize(11.5), s.FontWeight(s.Bold), s.TextColor(warnColor))
				} else {
					ui.Text("已星结").Style(s.FontSize(11.5), s.TextColor(a.pal.ink))
				}
			})
			ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(cardBorder))
			crisisKeyMax, crisisBrightMax := progress.CrisisKeyMax, progress.CrisisBrightKeyMax
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
				ui.Text("危机讨伐 · 晶钥石").Style(s.FontSize(11.5), s.TextColor(a.pal.muted))
				ui.Text(fmt.Sprintf("%d/%d", wk.CrisisKey, crisisKeyMax)).
					Style(s.FontSize(12), s.FontWeight(s.Bold), s.TextColor(a.pal.ink))
				ui.Box().Style(s.Grow(1))
				ui.Text("异辉晶钥石").Style(s.FontSize(11.5), s.TextColor(a.pal.muted))
				ui.Text(fmt.Sprintf("%d/%d", wk.CrisisBrightKey, crisisBrightMax)).
					Style(s.FontSize(12), s.FontWeight(s.Bold), s.TextColor(a.pal.ink))
			})
		})

		// 4. 轮换深渊周期 & 稀有奇波刷新倒计时（随 staminaTick 每秒刷新）
		ui.Dynamic(func() {
			if a.staminaTick != nil {
				_ = a.staminaTick.Get()
			}
			now := time.Now()
			ui.Column().Style(
				s.Width(s.Fill), s.Padding(9, 10), s.Radius(12),
				s.Background(cardBG), s.BorderWidth(1), s.BorderColor(cardBorder), s.Gap(6),
			).Children(func() {
				endAt := abyssPeriodEnd(wk, now)
				abyssMax := progress.AbyssStarMax
				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center)).Children(func() {
					ui.Text("轮换深渊周期").Style(s.FontSize(11.5), s.TextColor(a.pal.muted))
					ui.Box().Style(s.Grow(1))
					ui.Text(fmt.Sprintf("%d/%d 星 · 剩 %s", wk.AbyssStar, abyssMax, formatRemainDHM(endAt.Sub(now)))).
						Style(s.FontSize(11.5), s.FontWeight(s.Bold), s.TextColor(a.pal.ink))
				})
				ui.Text(fmt.Sprintf("本轮将于 %s 结束", endAt.Format("01/02 15:04"))).
					Style(s.FontSize(10.5), s.TextColor(a.pal.muted))
				ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(cardBorder))
				nextRare := nextRareKiboRefresh(now)
				wdLabel := "周一"
				if nextRare.Weekday() == time.Thursday {
					wdLabel = "周四"
				}
				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center)).Children(func() {
					ui.Text("稀有奇波刷新").Style(s.FontSize(11.5), s.TextColor(a.pal.muted))
					ui.Box().Style(s.Grow(1))
					ui.Text(fmt.Sprintf("%s 04:00 · 剩 %s", wdLabel, formatRemainDHM(nextRare.Sub(now)))).
						Style(s.FontSize(11.5), s.FontWeight(s.Bold), s.TextColor(a.pal.ink))
				})
				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(6)).Children(func() {
					for _, target := range []struct {
						id     string
						name   string
						obtain *int
					}{
						{id: "500220", name: "星云伊欧", obtain: wk.NebulaObtainCount},
						{id: "500313", name: "绒心布里尼", obtain: wk.VelvetObtainCount},
					} {
						id, name := target.id, target.name
						remain, known := a.rareKiboRemain(wk, id, target.obtain, now)
						pillBG := s.RGBA(128, 128, 128, 0.08)
						pillBorder := cardBorder
						nameColor := a.pal.ink
						if known && remain > 0 {
							pillBG = a.pal.accentSoft
							pillBorder = a.pal.accent
							nameColor = a.pal.accent
						} else if known {
							nameColor = a.pal.muted
						}
						btn := motionButton().Label("rare-kibo-" + id).Style(
							s.Padding(3, 9),
							s.Radius(999),
							s.Background(pillBG),
							s.BorderWidth(1),
							s.BorderColor(pillBorder),
							s.Gap(5),
							s.Align(s.Center),
							s.Hover(s.Background(a.pal.hover)),
						).Children(func() {
							if known && remain > 0 {
								ui.Box().Style(s.Width(5), s.Height(5), s.Radius(3), s.Background(a.pal.accent), s.NoShrink(true))
							}
							ui.Text(name).Style(s.FontSize(11), s.TextColor(nameColor), s.NoWrap(true))
							if known {
								if remain > 0 {
									ui.Text("可星结").Style(s.FontSize(10.5), s.FontWeight(s.Bold), s.TextColor(a.pal.accent), s.NoWrap(true))
								} else {
									ui.Text("已星结").Style(s.FontSize(10.5), s.TextColor(a.pal.muted), s.NoWrap(true))
								}
							}
						})
						btn.OnClick(func() {
							a.jumpToCatalogByKibo(id, name)
						})
					}
				})
			})
		})
}

func (a *nativeApp) weeklyAssetsBody(cardBG, cardBorder s.Color) {
	var cur *nativeCurrencies
	if a.inventory != nil {
		cur = a.inventory.Currencies
	}
	itemCount := func(id int64) int64 {
		if a.inventory == nil {
			return 0
		}
		for _, it := range a.inventory.Items {
			if it.ID == id {
				return int64(it.Count)
			}
		}
		return 0
	}
	brightTrace := itemCount(501001)
	prismTrace := itemCount(501002)
	pureTrace := itemCount(501000)

	formatCur := func(v int64, ok bool) string {
		if !ok {
			return "待同步"
		}
		return formatIntWithCommas(v)
	}

	ui.Column().Style(s.Width(s.Fill), s.Gap(9)).Children(func() {
		// 1. 星石与忆痕
		ui.Column().Style(
			s.Width(s.Fill), s.Padding(9, 10), s.Radius(12),
			s.Background(cardBG), s.BorderWidth(1), s.BorderColor(cardBorder), s.Gap(6),
		).Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(6)).Children(func() {
				ui.Text("星石与忆痕").Style(s.FontSize(11.5), s.FontWeight(s.Bold), s.TextColor(a.pal.ink))
				ui.Box().Style(s.Grow(1))
				if cur != nil {
					totalCharPulls := (cur.RainbowCrystal+cur.StarRainbow)/160 + brightTrace
					ui.Row().Style(s.Padding(2, 7), s.Radius(999), s.Background(a.pal.accentSoft)).Children(func() {
						ui.Text(fmt.Sprintf("限定角色约 %d 抽", totalCharPulls)).
							Style(s.FontSize(10), s.FontWeight(s.Bold), s.TextColor(a.pal.accent))
					})
				}
			})
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(4)).Children(func() {
				label := "秘虹晶"
				if cur != nil {
					label = fmt.Sprintf("秘虹晶（约 %d 抽）", cur.RainbowCrystal/160)
				}
				ui.Text(label).Style(s.FontSize(11.5), s.TextColor(a.pal.muted))
				ui.Box().Style(s.Grow(1))
				val := int64(0)
				if cur != nil {
					val = cur.RainbowCrystal
				}
				ui.Text(formatCur(val, cur != nil)).
					Style(s.FontSize(12), s.FontWeight(s.Bold), s.TextColor(a.pal.ink))
			})
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center)).Children(func() {
				ui.Text("星虹").Style(s.FontSize(11.5), s.TextColor(a.pal.muted))
				ui.Box().Style(s.Grow(1))
				val := int64(0)
				if cur != nil {
					val = cur.StarRainbow
				}
				ui.Text(formatCur(val, cur != nil)).
					Style(s.FontSize(12), s.FontWeight(s.Bold), s.TextColor(a.pal.ink))
			})
			ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(cardBorder))
			ui.Row().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
				for _, tr := range []struct {
					label string
					sub   string
					count int64
				}{
					{label: "璀璨忆痕", sub: "限定角色", count: brightTrace},
					{label: "析光忆痕", sub: "限定武器", count: prismTrace},
					{label: "纯粹忆痕", sub: "常驻", count: pureTrace},
				} {
					ui.Column().Style(
						s.Grow(1), s.Basis(0), s.Padding(6, 8), s.Radius(8),
						s.Background(s.RGBA(128, 128, 128, 0.08)), s.Gap(2),
					).Children(func() {
						ui.Text(tr.label).Style(s.FontSize(10.5), s.TextColor(mixColor(a.pal.ink, a.pal.muted, 0.35)))
						ui.Text(tr.sub).Style(s.FontSize(9), s.TextColor(mixColor(a.pal.muted, a.pal.canvas, 0.35)))
						ui.Text(formatIntWithCommas(tr.count)).
							Style(s.FontSize(12.5), s.FontWeight(s.Bold), s.TextColor(a.pal.ink))
					})
				}
			})
		})

		// 2. 货币储备
		ui.Column().Style(
			s.Width(s.Fill), s.Padding(9, 10), s.Radius(12),
			s.Background(cardBG), s.BorderWidth(1), s.BorderColor(cardBorder), s.Gap(6),
		).Children(func() {
			ui.Text("货币储备").Style(s.FontSize(11.5), s.FontWeight(s.Bold), s.TextColor(a.pal.ink))
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center)).Children(func() {
				ui.Text("尤尼").Style(s.FontSize(11.5), s.TextColor(a.pal.muted))
				ui.Box().Style(s.Grow(1))
				val := int64(0)
				if cur != nil {
					val = cur.Yuni
				}
				ui.Text(formatCur(val, cur != nil)).
					Style(s.FontSize(12), s.FontWeight(s.Bold), s.TextColor(a.pal.ink))
			})
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center)).Children(func() {
				ui.Text("家园币（闪亮的硬币）").Style(s.FontSize(11.5), s.TextColor(a.pal.muted))
				ui.Box().Style(s.Grow(1))
				val := int64(0)
				if cur != nil {
					val = cur.HomeCoin
				}
				ui.Text(formatCur(val, cur != nil)).
					Style(s.FontSize(12), s.FontWeight(s.Bold), s.TextColor(a.pal.ink))
			})
		})

		if cur == nil {
			ui.Text("货币数据需在游戏大世界同步一次后显示").
				Style(s.FontSize(10.5), s.TextColor(a.pal.muted))
		}
	})
}
