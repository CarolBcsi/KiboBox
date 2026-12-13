package app

import (
	"fmt"
	"slices"
	"sort"
	"strconv"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// petOptRow 是设置卡片里的一行；label 和 tip 一起参与搜索匹配（tip 相当于
// HTML 里的 title 属性）。
type petOptRow struct {
	label string
	tip   string
	build func(first bool)
}

func optMatch(query string, terms ...string) bool {
	if query == "" {
		return true
	}
	for _, term := range terms {
		if term != "" && strings.Contains(strings.ToLower(term), query) {
			return true
		}
	}
	return false
}

func optRowsVisible(rows []petOptRow, query string, force bool) []petOptRow {
	if force {
		return rows
	}
	out := make([]petOptRow, 0, len(rows))
	for _, row := range rows {
		if optMatch(query, row.label, row.tip) {
			out = append(out, row)
		}
	}
	return out
}

// optRowFrame 是设置卡片里一行的外框：左标签、右控件，行间一条分隔线。
func (a *nativeApp) optRowFrame(first bool, label string, control func()) {
	row := ui.Row().Style(s.Width(s.Fill), s.MinHeight(48), s.Padding(4, 2), s.Gap(10), s.Align(s.Center), s.Justify(s.SpaceBetween))
	if !first {
		row.Style(s.BorderWidth(1, 0, 0, 0), s.BorderColor(a.pal.line))
	}
	row.Children(func() {
		ui.Text(label).Style(s.FontSize(13), s.TextColor(a.pal.ink))
		prev := a.currentSwitchKey
		a.currentSwitchKey = "opt:" + label
		defer func() { a.currentSwitchKey = prev }()
		control()
	})
}

// optCard 画一张分组卡片；返回是否画了东西。
func (a *nativeApp) optCard(rows []petOptRow, query string, force bool, topMargin float32) bool {
	visible := optRowsVisible(rows, query, force)
	if len(visible) == 0 {
		return false
	}
	card := ui.Column().Style(s.Width(s.Fill), s.Padding(0, 12), s.BorderWidth(1), s.BorderColor(a.pal.line), s.Radius(14), s.Background(a.pal.surface))
	if topMargin > 0 {
		card.Style(s.Margin(topMargin, 0, 0, 0))
	}
	card.Children(func() {
		for i, row := range visible {
			row.build(i == 0)
		}
	})
	return true
}

// optSwitch 是 44×26 的开关：轨道 13 圆角，滑钮 22，开态用 accentFill。
func (a *nativeApp) optSwitch(on *bool) {
	a.optSwitchAction(*on, func(value bool) {
		*on = value
	})
}

func (a *nativeApp) optSwitchAction(value bool, apply func(bool)) ui.Element {
	key := a.currentSwitchKey
	if key == "" {
		key = "opt:default"
	}
	track := a.pluginSwitch(key, value, true, func(next bool) {
		apply(next)
		a.invalidate()
	})
	track.Label("选项开关")
	return track
}

// optSegmentedAction 是两段式分段控件（展开 / 收起）。
func (a *nativeApp) optSegmentedAction(labels []string, selected int, apply func(int), still ...bool) {
	// still=true 用于「展开后才第一次出现」的分段控件：没有旧位置可匹配，
	// 共享元素过渡会让药丸从窗口原点飞进来，所以直接静态落位。
	stillPill := len(still) > 0 && still[0]
	group := fmt.Sprintf("opt-seg:%s#%d", strings.Join(labels, "|"), a.settingsTabSeq)
	trackBG, thumbBG := settingsSegColors(a.dark, a.pal)
	track := ui.Row().Style(s.Height(30), s.Padding(3), s.Radius(15), s.Gap(0), s.NoShrink(true), s.Background(trackBG))
	track.Children(func() {
		for i, label := range labels {
			index := i
			active := selected == index
			attrs := []s.Attr{s.Height(24), s.Padding(4, 9), s.Radius(12), s.Align(s.Center), s.Justify(s.Center), s.Position(s.Relative)}
			if active {
				attrs = append(attrs, s.Background(s.RGBA(0, 0, 0, 0)))
			}
			seg := motionButton().Style(attrs...)
			seg.Children(func() {
				if active {
					if stillPill {
						a.selectionPillStatic(12, thumbBG, s.Shadow(s.BoxShadow{Y: 1, Blur: 4, Color: s.RGBA(0, 0, 0, 0.16)}))
					} else {
						a.selectionPill(group, 12, thumbBG, settingsSegmentMotion, s.Shadow(s.BoxShadow{Y: 1, Blur: 4, Color: s.RGBA(0, 0, 0, 0.16)}))
					}
				}
				labelAttrs := []s.Attr{s.Position(s.Relative), s.ZIndex(1), s.FontSize(12)}
				if active {
					labelAttrs = append(labelAttrs, s.TextColor(a.pal.ink), s.FontWeight(s.Bold))
				} else {
					labelAttrs = append(labelAttrs, s.TextColor(a.pal.muted))
				}
				ui.Text(label).Style(labelAttrs...)
			})
			seg.OnClick(func() {
				apply(index)
				a.invalidate()
			})
		}
	})
}

// optNumber 是右对齐的小数字框。
func (a *nativeApp) optNumber(label string, text *string) {
	sig := ui.NewSignal(*text)
	input := ui.TextInput(sig)
	input.Label(label).Style(s.Width(74), s.Height(30), s.Padding(3, 6), s.Radius(8), s.BorderWidth(1),
		s.BorderColor(a.pal.line), s.Background(a.pal.paper), s.FontSize(13))
	if a.searchRefocus == label {
		input.AutoFocus()
	}
	ui.Effect(func() {
		if v := sig.Get(); v != *text {
			*text = v
			a.invalidateSearch(label)
		}
	})
}

// optPageHeader 画页标题，后面的页在搜索模式下留 18 的上间距。
func (a *nativeApp) optPageHeader(title string, first bool) {
	head := ui.Text(title).Style(s.FontSize(16), s.FontWeight(s.Bold))
	if first {
		head.Style(s.Margin(0, 0, 8, 0))
	} else {
		head.Style(s.Margin(12, 0, 8, 0))
	}
}

// optH4 是卡片上方的小标题。
func (a *nativeApp) optH4(title string) {
	ui.Text(title).Style(s.FontSize(13), s.FontWeight(s.Bold), s.TextColor(a.pal.muted), s.Margin(16, 0, 8, 0))
}

func (a *nativeApp) petOptionsCardsPage(query string, first bool) bool {
	const title = "卡片显示"
	const label = "跳过空白位"
	const tip = "关闭后，单间小屋的卡片按原槽位排列，空格也会显示。"
	const compactLabel = "紧凑视图"
	const compactTip = "6×5 还原游戏小屋布局；卡片缩小并隐藏等级行，按当前小屋实际格数一屏排完，放生时不用再滚动。详情仍在右侧打开。"
	pageMatch := optMatch(query, title)
	if !pageMatch && !optMatch(query, label, tip, "空格", "空位") && !optMatch(query, compactLabel, compactTip, "6×5", "放生") {
		return false
	}

	a.optPageHeader(title, first)
	a.optCard([]petOptRow{{
		label: compactLabel,
		tip:   compactTip,
		build: func(first bool) {
			a.optRowFrame(first, compactLabel, func() {
				a.optSwitchAction(a.releaseConfig.CompactView, func(on bool) {
					cfg := a.releaseConfig
					cfg.CompactView = on
					a.savePetDisplaySettings(cfg)
				}).Label("切换紧凑视图")
			})
		},
	}, {
		label: label,
		tip:   tip,
		build: func(first bool) {
			a.optRowFrame(first, label, func() {
				a.optSwitchAction(!a.releaseConfig.ShowEmptyPetSlots, func(skip bool) {
					cfg := a.releaseConfig
					cfg.ShowEmptyPetSlots = !skip
					a.savePetDisplaySettings(cfg)
				}).Label("切换跳过空白位")
			})
		},
	}}, "", true, 0)
	ui.Text(compactTip).Style(s.FontSize(12), s.TextColor(a.pal.muted), s.Margin(8, 0, 0, 0))
	ui.Text(tip).Style(s.FontSize(12), s.TextColor(a.pal.muted), s.Margin(8, 0, 0, 0))
	return true
}

func (a *nativeApp) petOptionsDetailPage(query string, first bool) bool {
	pageMatch := optMatch(query, "详情卡片")
	collapsed := a.releaseConfig.DetailCollapsed
	baseRows := []petOptRow{{
		label: "卡片默认状态",
		tip:   "打开我的奇波时，默认展开或收起右侧详情卡片。",
		build: func(first bool) {
			a.optRowFrame(first, "卡片默认状态", func() {
				selected := 0
				if collapsed {
					selected = 1
				}
				a.optSegmentedAction([]string{"展开", "收起"}, selected, func(value int) {
					cfg := a.releaseConfig
					cfg.DetailCollapsed = value == 1
					if a.savePetDisplaySettings(cfg) {
						a.petsState.detailOpen = !cfg.DetailCollapsed
					}
				})
			})
		},
	}}

	sectionRows := make([]petOptRow, 0, len(petDetailSectionDefs))
	for _, def := range petDetailSectionDefs {
		key := def.Key
		label := def.Label
		sectionRows = append(sectionRows, petOptRow{
			label: label,
			build: func(first bool) {
				a.optRowFrame(first, label, func() {
					a.optSwitchAction(a.releaseConfig.DetailSections[key], func(value bool) {
						cfg := a.releaseConfig
						cfg.DetailSections = copyBoolMap(cfg.DetailSections)
						cfg.DetailSections[key] = value
						if a.savePetDisplaySettings(cfg) {
							a.petsState.sections[key] = value
						}
					})
				})
			},
		})
	}

	headingMatch := optMatch(query, "默认展开的区块")
	sectionsShown := len(optRowsVisible(sectionRows, query, pageMatch || headingMatch)) > 0
	if !pageMatch && len(optRowsVisible(baseRows, query, false)) == 0 && !sectionsShown {
		return false
	}

	a.optPageHeader("详情卡片", first)
	a.optCard(baseRows, query, pageMatch, 0)
	if sectionsShown {
		if query == "" || pageMatch || headingMatch {
			a.optH4("默认展开的区块")
		}
		a.optCard(sectionRows, query, pageMatch || headingMatch, 0)
	}
	return true
}

func (a *nativeApp) petOptionsProtectionPage(query string, first bool) bool {
	st := &a.petsOptions
	pageMatch := optMatch(query, "放生助手", "保护规则")
	cfg := &st.config

	numberRows := []petOptRow{
		{label: "总评保护门槛", tip: "总评达到此档位的个体获得保护。", build: func(first bool) {
			a.optRowFrame(first, "总评保护门槛", func() { a.optNumber("总评保护门槛数值", &st.gradeText) })
		}},
		{label: "工种保护前 N", tip: "按工种评分保护排名靠前的个体。", build: func(first bool) {
			a.optRowFrame(first, "工种保护前 N", func() { a.optNumber("工种保护前 N数值", &st.laborText) })
		}},
		{label: "对口天赋前 N", tip: "保护拥有对口家园天赋且排名靠前的个体。", build: func(first bool) {
			a.optRowFrame(first, "对口天赋前 N", func() { a.optNumber("对口天赋前 N数值", &st.talentText) })
		}},
		{label: "坐骑移速系数（%）", tip: "达到此百分比的可骑乘奇波会获得保护。游戏面板上的骑乘速度是另一项数值。", build: func(first bool) {
			a.optRowFrame(first, "坐骑移速系数（%）", func() { a.optNumber("坐骑移速系数（%）数值", &st.speedText) })
		}},
	}
	switchRows := []petOptRow{
		{label: "御四家全进化链保护", tip: "保护御四家及其进化链上的所有个体。", build: func(first bool) {
			a.optRowFrame(first, "御四家全进化链保护", func() { a.optSwitch(&cfg.ProtectStarters) })
		}},
		{label: "SS/SSS 资质保护", tip: "保护达到 SS 或 SSS 资质的个体。", build: func(first bool) {
			a.optRowFrame(first, "SS/SSS 资质保护", func() { a.optSwitch(&cfg.ProtectSSDim) })
		}},
		{label: "双 S 资质保护", tip: "保护拥有两项 S 资质的个体。", build: func(first bool) {
			a.optRowFrame(first, "双 S 资质保护", func() { a.optSwitch(&cfg.ProtectDoubleS) })
		}},
		{label: "同种最快坐骑保护", tip: "保留同种可骑乘奇波中移速最快的个体。", build: func(first bool) {
			a.optRowFrame(first, "同种最快坐骑保护", func() { a.optSwitch(&cfg.ProtectFastestPerMount) })
		}},
		{label: "物种独苗保底", tip: "每个物种至少保留一只。", build: func(first bool) {
			a.optRowFrame(first, "物种独苗保底", func() { a.optSwitch(&cfg.KeepOnePerSpecies) })
		}},
	}

	summaryVisible := pageMatch || optMatch(query, "当前生效规则")
	if !pageMatch && len(optRowsVisible(numberRows, query, false)) == 0 &&
		len(optRowsVisible(switchRows, query, false)) == 0 && !summaryVisible {
		return false
	}

	a.optPageHeader("保护规则", first)
	a.optCard(numberRows, query, pageMatch, 0)
	a.optCard(switchRows, query, pageMatch, 12)
	if summaryVisible {
		a.optSummaryCard()
	}
	return true
}

// optSummaryCard 是「当前生效规则」那一块：点一行展开摘要。
func (a *nativeApp) optSummaryCard() {
	st := &a.petsOptions
	ui.Column().Style(s.Width(s.Fill), s.Padding(0, 12), s.BorderWidth(1), s.BorderColor(a.pal.line), s.Radius(14), s.Background(a.pal.surface), s.Margin(12, 0, 0, 0)).Children(func() {
		head := ui.ButtonBase().Style(s.Width(s.Fill), s.Padding(13, 4), s.Radius(10), s.Align(s.Center), s.Hover(s.Background(a.pal.hover))).Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center)).Children(func() {
				ui.Text("当前生效规则").Style(s.FontSize(13), s.Grow(1))
				a.petChevron(st.summaryOpen)
			})
		})
		head.OnClick(func() {
			st.summaryOpen = !st.summaryOpen
			a.invalidate()
		})
		if st.summaryOpen {
			rankNames := map[string]string{}
			if a.pets != nil {
				rankNames = a.pets.ComprehensionRank
			}
			ui.Text(releaseConfigSummary(a.releaseConfig, rankNames)).Style(s.FontSize(13), s.TextColor(a.pal.muted), s.Margin(2, 0, 8, 0), s.LineHeight(1.5))
		}
	})
}

func (a *nativeApp) petOptionsBoxesPage(query string, first bool) bool {
	st := &a.petsOptions
	pageMatch := optMatch(query, "免检小屋")
	boxes := a.petBoxNames()

	rows := make([]petOptRow, 0, len(boxes))
	for _, name := range boxes {
		box := name
		label := fmt.Sprintf("%s（%d 只）", box, a.petBoxCount(box))
		rows = append(rows, petOptRow{label: label, tip: "开启后，该小屋中的所有个体都会获得硬保护。", build: func(first bool) {
			a.optRowFrame(first, label, func() {
				a.optSwitchAction(a.releaseDraftExempt(box), func(value bool) {
					st.exempt[box] = value
					st.resetExempt = false
				})
			})
		}})
	}

	if len(rows) == 0 {
		if !pageMatch {
			return false
		}
		a.optPageHeader("免检小屋", first)
		ui.Text("载入仓库数据后即可设置免检小屋。").Style(s.FontSize(13), s.TextColor(a.pal.muted), s.Margin(6, 0, 0, 0))
		return true
	}
	if !pageMatch && len(optRowsVisible(rows, query, false)) == 0 {
		return false
	}
	a.optPageHeader("免检小屋", first)
	if !a.optCard(rows, query, pageMatch, 0) {
		return false
	}
	return true
}

func (a *nativeApp) petOptionsWhitelistPage(query string, first bool) bool {
	st := &a.petsOptions
	pageMatch := optMatch(query, "物种保护白名单", "添加保护物种", "物种名称或编号")
	if !pageMatch && query != "" {
		return false
	}

	a.optPageHeader("物种保护白名单", first)
	ui.Column().Style(s.Width(s.Fill), s.Padding(0, 12), s.BorderWidth(1), s.BorderColor(a.pal.line), s.Radius(14), s.Background(a.pal.surface)).Children(func() {
		a.optRowFrame(true, "添加保护物种", func() {
			speciesSig := ui.NewSignal(st.speciesQuery)
			a.searchField("物种名称或编号", speciesSig, s.Width(230), s.Height(34), s.Background(a.pal.paper))
			ui.Effect(func() {
				if v := speciesSig.Get(); v != st.speciesQuery {
					st.speciesQuery = v
					a.invalidateSearch("物种名称或编号")
				}
			})
		})

		if q := strings.ToLower(strings.TrimSpace(st.speciesQuery)); q != "" {
			matches := a.petSpeciesMatches(q)
			ui.Column().Style(s.Width(s.Fill), s.Gap(1), s.Padding(0, 2, 8, 2)).Children(func() {
				if len(matches) == 0 {
					ui.Text("没有匹配的物种").Style(s.FontSize(12), s.TextColor(a.pal.muted), s.Padding(5, 8))
				}
				for _, item := range matches {
					id := item.id
					protected := st.whitelistHas(id)
					label := item.name
					note := item.number
					if protected {
						note = "已保护"
					} else if note != "" {
						note = "No. " + note
					}
					rowAttrs := []s.Attr{s.Width(s.Fill), s.Height(32), s.Padding(7, 8), s.Radius(9), s.Align(s.Center)}
					if protected {
						rowAttrs = append(rowAttrs, s.Opacity(0.55), s.Cursor(s.CursorDefault))
					} else {
						rowAttrs = append(rowAttrs, s.Cursor(s.CursorPointer), s.Hover(s.Background(a.pal.hover)))
					}
					row := ui.ButtonBase().Style(rowAttrs...).Children(func() {
						ui.Row().Style(s.Width(s.Fill), s.Align(s.Center)).Children(func() {
							ui.Text(label).Style(s.FontSize(13), s.Grow(1))
							ui.Text(note).Style(s.FontSize(11), s.TextColor(a.pal.muted))
						})
					})
					if !protected {
						row.OnClick(func() {
							st.whitelist = append(st.whitelist, id)
							st.speciesQuery = ""
							a.invalidate()
						})
					}
				}
			})
		}

		// 白名单标签：横向滚动一行，和详情卡里的判定依据同一套做法。
		ui.Column().Style(s.Width(s.Fill), s.Padding(0, 2, 10, 2)).Children(func() {
			if len(st.whitelist) == 0 {
				ui.Text("暂无自选保护物种").Style(s.FontSize(12), s.TextColor(a.pal.muted))
				return
			}
			ui.ScrollView().Style(s.Direction(s.Horizontal), s.Overflow(s.ScrollX), s.Height(26)).Children(func() {
				ui.Row().Style(s.Gap(6)).Children(func() {
					for _, id := range st.whitelist {
						species := id
						chip := ui.Row().Style(s.Height(26), s.Padding(0, 3, 0, 10), s.Radius(13), s.Background(a.pal.paper), s.Align(s.Center)).Children(func() {
							ui.Text(a.petSpeciesName(species)).Style(s.FontSize(12))
							remove := closeButton().Style(s.Width(18), s.Height(18), s.Radius(9), s.Align(s.Center), s.Justify(s.Center), s.Hover(s.Background(a.pal.hover))).Children(func() {
								ui.Text("×").Style(s.FontSize(13), s.TextColor(a.pal.muted))
							})
							remove.OnClick(func() {
								st.removeWhitelist(species)
								a.invalidate()
							})
						})
						_ = chip
					}
				})
			})
		})
	})
	return true
}

func (st *nativePetsOptionsState) whitelistHas(id int) bool {
	for _, current := range st.whitelist {
		if current == id {
			return true
		}
	}
	return false
}

func (st *nativePetsOptionsState) removeWhitelist(id int) {
	out := st.whitelist[:0]
	for _, current := range st.whitelist {
		if current != id {
			out = append(out, current)
		}
	}
	st.whitelist = out
}

type petSpeciesMatch struct {
	id     int
	name   string
	number string
}

// petSpeciesMatches 在本地图鉴里按名称、编号、ID 搜物种。
func (a *nativeApp) petSpeciesMatches(query string) []petSpeciesMatch {
	out := []petSpeciesMatch{}
	if a.catalog == nil {
		return out
	}
	query = strings.TrimPrefix(query, "no.")
	query = strings.TrimPrefix(query, "no ")
	for _, item := range a.catalog.Items {
		name := strings.ToLower(item.Name)
		number := strings.ToLower(item.Number)
		if strings.Contains(name, query) || strings.Contains(number, query) || item.ID == query {
			id, err := strconv.Atoi(item.ID)
			if err != nil {
				continue
			}
			out = append(out, petSpeciesMatch{id: id, name: item.Name, number: item.Number})
			if len(out) >= 30 {
				break
			}
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].number < out[j].number })
	return out
}

func (a *nativeApp) petSpeciesName(id int) string {
	if item := a.catalogItemByID(strconv.Itoa(id)); item != nil && item.Name != "" {
		return item.Name
	}
	if a.pets != nil {
		for _, species := range a.pets.SpeciesCounts {
			if species.PetID == id && species.Name != "" {
				return species.Name
			}
		}
	}
	return fmt.Sprintf("物种 %d", id)
}

// petBoxNames 按小屋序号返回所有小屋名（去重）。
func (a *nativeApp) petBoxNames() []string {
	return a.petBoxes()
}

func (a *nativeApp) petBoxCount(name string) int {
	count := 0
	if a.pets != nil {
		for _, pet := range a.pets.Pets {
			if strings.TrimSpace(pet.BoxName) == name {
				count++
			}
		}
	}
	return count
}

func (a *nativeApp) loadReleaseDraft(cfg ReleaseConfig) {
	st := &a.petsOptions
	st.config = cfg
	st.whitelist = slices.Clone(cfg.WhitelistSpeciesIDs)
	st.exempt = make(map[string]bool)
	st.resetExempt = false
	for _, box := range a.petBoxNames() {
		st.exempt[box] = releaseBoxExempt(box, cfg)
	}
	for _, box := range cfg.ExemptBoxes {
		st.exempt[box] = true
	}
	st.speciesQuery = ""
	st.summaryOpen = false
	st.gradeText = strconv.Itoa(cfg.MinGradeRank)
	st.laborText = strconv.Itoa(cfg.LaborTopN)
	st.talentText = strconv.Itoa(cfg.MatchedTalentLaborTopN)
	st.speedText = trimFloat(cfg.MinMountSpeedCoeff / 100)
}

func (a *nativeApp) savePetDisplaySettings(cfg ReleaseConfig) bool {
	if err := saveReleaseConfig(cfg); err != nil {
		a.settingsError = "保存失败：" + err.Error()
		return false
	}
	a.releaseConfig = cfg
	a.settingsError = ""
	return true
}

func clampInt(text string, lo, hi, fallback int) int {
	value, err := strconv.Atoi(strings.TrimSpace(text))
	if err != nil {
		return fallback
	}
	if value < lo {
		return lo
	}
	if value > hi {
		return hi
	}
	return value
}

func (a *nativeApp) releaseDraftExempt(name string) bool {
	if exempt, ok := a.petsOptions.exempt[name]; ok {
		return exempt
	}
	return releaseBoxExempt(name, a.petsOptions.config)
}

func (a *nativeApp) releaseExemptChanged() bool {
	for name, exempt := range a.petsOptions.exempt {
		if releaseBoxExempt(name, a.releaseConfig) != exempt {
			return true
		}
	}
	return false
}

func (a *nativeApp) releaseDraftDirty() bool {
	st, cfg := &a.petsOptions, a.releaseConfig
	return !slices.Equal(st.config.ExemptKeywords, cfg.ExemptKeywords) ||
		st.config.MinNonInnateGoldGenes != cfg.MinNonInnateGoldGenes ||
		(st.resetExempt && cfg.ExemptBoxes != nil) ||
		st.config.ProtectStarters != cfg.ProtectStarters ||
		st.config.ProtectSSDim != cfg.ProtectSSDim ||
		st.config.ProtectDoubleS != cfg.ProtectDoubleS ||
		st.config.ProtectFastestPerMount != cfg.ProtectFastestPerMount ||
		st.config.KeepOnePerSpecies != cfg.KeepOnePerSpecies ||
		st.gradeText != strconv.Itoa(cfg.MinGradeRank) ||
		st.laborText != strconv.Itoa(cfg.LaborTopN) ||
		st.talentText != strconv.Itoa(cfg.MatchedTalentLaborTopN) ||
		st.speedText != trimFloat(cfg.MinMountSpeedCoeff/100) ||
		!slices.Equal(st.whitelist, cfg.WhitelistSpeciesIDs) ||
		a.releaseExemptChanged()
}

func (a *nativeApp) petOptionsSave() {
	st := &a.petsOptions
	cfg := a.releaseConfig
	cfg.ExemptKeywords = slices.Clone(st.config.ExemptKeywords)
	cfg.MinNonInnateGoldGenes = st.config.MinNonInnateGoldGenes
	cfg.ProtectStarters = st.config.ProtectStarters
	cfg.ProtectSSDim = st.config.ProtectSSDim
	cfg.ProtectDoubleS = st.config.ProtectDoubleS
	cfg.ProtectFastestPerMount = st.config.ProtectFastestPerMount
	cfg.KeepOnePerSpecies = st.config.KeepOnePerSpecies
	cfg.MinGradeRank = clampInt(st.gradeText, 1, 9, cfg.MinGradeRank)
	cfg.LaborTopN = clampInt(st.laborText, 1, 50, cfg.LaborTopN)
	cfg.MatchedTalentLaborTopN = clampInt(st.talentText, 1, 50, cfg.MatchedTalentLaborTopN)
	if speed, err := strconv.ParseFloat(strings.TrimSpace(st.speedText), 64); err == nil {
		cfg.MinMountSpeedCoeff = min(200, max(100, speed)) * 100
	}
	cfg.WhitelistSpeciesIDs = slices.Clone(st.whitelist)
	if st.resetExempt {
		cfg.ExemptBoxes = nil
	} else if a.releaseExemptChanged() {
		cfg.ExemptBoxes = []string{}
		for name, exempt := range st.exempt {
			if exempt {
				cfg.ExemptBoxes = append(cfg.ExemptBoxes, name)
			}
		}
		sort.Strings(cfg.ExemptBoxes)
	}
	if !a.savePetDisplaySettings(cfg) {
		return
	}
	a.recomputeRelease()
	a.loadReleaseDraft(cfg)
}

func copyBoolMap(src map[string]bool) map[string]bool {
	out := make(map[string]bool, len(src))
	for key, value := range src {
		out[key] = value
	}
	return out
}
