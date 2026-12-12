package app

import (
	"fmt"
	"sort"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

type petMenuChoice struct {
	Value string
	Label string
}

var (
	iconSparkle   = ui.MustParseSVG([]byte(`<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><path d="M12 3l2.2 6.2L20.5 12l-6.3 2.8L12 21l-2.2-6.2L3.5 12l6.3-2.8z"/></svg>`))
	iconHouse     = ui.MustParseSVG([]byte(`<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><path d="M3 10.5L12 3l9 7.5"/><path d="M5 9.5V20a1 1 0 0 0 1 1h12a1 1 0 0 0 1-1V9.5"/><path d="M9.5 21v-6h5v6"/></svg>`))
	iconShield    = ui.MustParseSVG([]byte(`<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><path d="M12 3l7 3v5c0 5-3.2 8.4-7 10-3.8-1.6-7-5-7-10V6l7-3z"/></svg>`))
	iconBriefcase = ui.MustParseSVG([]byte(`<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><rect x="3" y="7" width="18" height="13" rx="2"/><path d="M8 7V5a2 2 0 0 1 2-2h4a2 2 0 0 1 2 2v2"/><path d="M3 12h18"/></svg>`))
	iconSort      = ui.MustParseSVG([]byte(`<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><path d="M7 4v16"/><path d="M3 8l4-4 4 4"/><path d="M17 20V4"/><path d="M13 16l4 4 4-4"/></svg>`))
)

var petElementChoices = []petMenuChoice{
	{"火", "火"}, {"水", "水"}, {"冰", "冰"}, {"风", "风"}, {"木", "木"},
	{"地", "地"}, {"雷", "雷"}, {"光", "光"}, {"暗", "暗"}, {"无", "无"},
}

var petAssignmentChoices = []petMenuChoice{
	{"home", "劳作"}, {"home-idle", "劳作·无业"}, {"ranch", "牧场"}, {"unassigned", "未派驻"},
}

var petReleaseChoices = []petMenuChoice{
	{"", "全部"}, {"safe_release", "放心放生"}, {"fodder_optional", "狗粮备选"},
	{"value_protect", "建议保留"}, {"hard_protect", "硬保护"},
}

func (a *nativeApp) petsToolbar() {
	c := ui.Current()
	toolbarWidth := c.Size().Get().Width - 84
	ui.Column().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
		ui.Row().Style(s.Width(toolbarWidth), s.Gap(8), s.Align(s.Center), s.Wrap(true)).Children(func() {
			placeholder := petQueryPlaceholder(a.petsState.queryField)
			querySig := ui.NewSignal(a.petsState.query)
			a.petQuerySearchBox(querySig)
			ui.Effect(func() {
				if v := querySig.Get(); v != a.petsState.query {
					a.petsState.query = v
					a.invalidateSearch(placeholder)
				}
			})

			if a.petsState.filter.Values["元素"] == nil {
				a.petsState.filter.Values["元素"] = map[string]bool{}
			}
			a.petMultiToolbarMenu("pet-element", "全部元素", petElementChoices, a.petsState.filter.Values["元素"])

			a.petHouseToolbarMenu()

			a.petReleaseToolbarMenu()

			if a.petsState.assignments == nil {
				a.petsState.assignments = map[string]bool{}
			}
			a.petMultiToolbarMenu("pet-assignment", "全部派驻", petAssignmentChoices, a.petsState.assignments)

			if !a.petCardsShowEmptySlots() {
				a.petSortToolbarMenu()
			}

			filterCount := a.petFilterChipCount()
			filterLabel := "筛选"
			if filterCount > 0 {
				filterLabel = fmt.Sprintf("筛选 (%d)", filterCount)
			}
			if len(a.pets.Pets) == 0 {
				a.petsState.filterAnchor = ui.Element{}
				a.petDisabledButton(filterLabel)
			} else {
				a.petsState.filterAnchor = a.petToolButton(filterLabel, filterCount > 0, a.openPetFilterModal)
			}
			a.petQuietButton("重置", func() {
				a.petsState.query = ""
				a.petsState.queryField = "race"
				a.petsState.filter.clear()
				a.clearPetReleaseFilter()
				a.petsState.assignments = map[string]bool{}
				a.petsState.sort = "box"
				if boxes := a.petBoxes(); len(boxes) > 0 {
					a.setPetHouse(boxes[0])
				}
				a.petsState.collection.lastN = -1
				a.invalidate()
			})
			if len(a.pets.Pets) > 0 {
				if a.petsState.selected == "" {
					a.petDisabledButton("展开详情")
				} else {
					detailLabel := "展开详情"
					if a.petsState.detailOpen {
						detailLabel = "收起详情"
					}
					a.petToolButton(detailLabel, false, func() {
						a.petsState.detailOpen = !a.petsState.detailOpen
						if a.petsState.detailOpen {
							a.playPetDetailEnter(10, 0, 0.55)
						} else {
							a.playPetCardsFade()
						}
						a.invalidate()
					})
				}
			}
			// 插件供数时没有文件可盯，「实时」只在 JSON 数据源下出现。
			if !a.petPluginSnapshot {
				ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
					a.petLiveButton()
				})
			}
		})
		a.petFilterChips()
		a.petSourceLine()
	})
}

type petFilterChip struct {
	Label  string
	Remove func()
}

func sortedPetValues(values map[string]bool, order []string) []string {
	out := []string{}
	if len(order) > 0 {
		for _, value := range order {
			if values[value] {
				out = append(out, value)
			}
		}
		return out
	}
	for value := range values {
		out = append(out, value)
	}
	sort.Strings(out)
	return out
}

func (a *nativeApp) petFilterChipList() []petFilterChip {
	f := &a.petsState.filter
	chips := []petFilterChip{}
	if high := atoiSafe(f.High); high > 0 {
		chips = append(chips, petFilterChip{
			Label:  fmt.Sprintf("至少 %d 项 S+", high),
			Remove: func() { f.High = "" },
		})
	}
	if favor := atoiSafe(f.Favor); favor > 0 {
		chips = append(chips, petFilterChip{
			Label:  fmt.Sprintf("好感 ≥ Lv.%d", favor),
			Remove: func() { f.Favor = "" },
		})
	}
	for _, name := range petSixFilterNames {
		name := name
		grades := f.Six[name]
		if len(grades) == 0 {
			continue
		}
		selected := sortedPetValues(grades, petGradeChoicesDesc)
		chips = append(chips, petFilterChip{
			Label:  name + " " + strings.Join(selected, "、"),
			Remove: func() { delete(f.Six, name) },
		})
	}
	if len(f.Values["工种"]) > 0 {
		names := sortedPetValues(f.Values["工种"], nil)
		label := strings.Join(names, "、")
		if score := atoiSafe(f.LaborScore); score > 0 {
			label += fmt.Sprintf(" ≥ %d", score)
		}
		chips = append(chips, petFilterChip{
			Label: label,
			Remove: func() {
				delete(f.Values, "工种")
				f.LaborScore = ""
			},
		})
	}
	if len(f.Values["天赋"]) > 0 {
		names := sortedPetValues(f.Values["天赋"], nil)
		label := strings.Join(names, "、")
		if level := atoiSafe(f.TalentLv); level > 0 {
			label += fmt.Sprintf(" ≥ Lv.%d", level)
		}
		chips = append(chips, petFilterChip{
			Label: label,
			Remove: func() {
				delete(f.Values, "天赋")
				f.TalentLv = ""
			},
		})
	}
	if len(f.Values["骑乘"]) > 0 {
		chips = append(chips, petFilterChip{
			Label:  strings.Join(sortedPetValues(f.Values["骑乘"], nil), "、"),
			Remove: func() { delete(f.Values, "骑乘") },
		})
	}
	if speed := atoiSafe(f.Speed); speed > 0 {
		chips = append(chips, petFilterChip{
			Label:  fmt.Sprintf("骑乘速度 ≥ %d", speed),
			Remove: func() { f.Speed = "" },
		})
	}
	if len(f.Values["特殊"]) > 0 {
		variant := []string{}
		others := []string{}
		for _, kind := range sortedPetValues(f.Values["特殊"], []string{"星彩", "异色", "闪光"}) {
			if kind == "星彩" || kind == "异色" {
				variant = append(variant, kind)
			} else {
				others = append(others, kind)
			}
		}
		parts := []string{}
		if len(variant) > 0 {
			parts = append(parts, strings.Join(variant, "/"))
		}
		parts = append(parts, others...)
		join := " 或 "
		if f.SpecialAll {
			join = " 且 "
		}
		chips = append(chips, petFilterChip{
			Label: strings.Join(parts, join),
			Remove: func() {
				delete(f.Values, "特殊")
				f.SpecialAll = false
			},
		})
	}
	return chips
}

func (a *nativeApp) petFilterChipCount() int {
	return len(a.petFilterChipList())
}

func (a *nativeApp) petFilterChips() {
	chips := a.petFilterChipList()
	if len(chips) == 0 {
		return
	}
	ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Gap(6), s.Align(s.Center), s.Margin(2, 0, 0, 0)).Children(func() {
		for _, chip := range chips {
			chip := chip
			button := motionButton().Style(s.Height(28), s.Padding(5, 10), s.Radius(8), s.BorderWidth(1), s.BorderColor(a.pal.line), s.Background(a.pal.paper), s.Align(s.Center), s.Justify(s.Center), s.Hover(s.Background(a.pal.hover))).Children(func() {
				ui.Text(chip.Label+" ×").Style(s.FontSize(12), s.TextColor(a.pal.ink), s.NoWrap(true))
			})
			button.OnClick(func() {
				chip.Remove()
				a.petsState.collection.lastN = -1
				a.invalidate()
			})
		}
		if len(chips) > 1 {
			clear := motionButton().Style(s.Height(28), s.Padding(5, 10), s.Radius(8), s.Align(s.Center), s.Justify(s.Center), s.Hover(s.Background(a.pal.hover))).Children(func() {
				ui.Text("清空全部").Style(s.FontSize(12), s.TextColor(a.pal.muted), s.NoWrap(true))
			})
			clear.OnClick(func() {
				a.petsState.filter.clear()
				a.petsState.collection.lastN = -1
				a.invalidate()
			})
		}
	})
}

func (a *nativeApp) petToolButton(label string, active bool, action func()) ui.Element {
	bg := a.pal.paper
	border := a.pal.line
	textColor := a.pal.ink
	attrs := []s.Attr{s.Width(petToolbarButtonWidth(label)), s.Height(38), s.Padding(0, 11), s.Radius(8), s.BorderWidth(1), s.Align(s.Center), s.Justify(s.Center)}
	if active {
		bg = a.pal.accentSoft
		border = a.pal.accent
		textColor = a.pal.accent
	} else {
		attrs = append(attrs, s.Hover(s.Background(a.pal.hover)))
	}
	attrs = append(attrs, s.Background(bg), s.BorderColor(border))
	b := motionButton().Style(attrs...).Children(func() {
		weight := s.FontWeight(400)
		if active {
			weight = s.FontWeight(s.Bold)
		}
		ui.Text(label).Style(s.FontSize(12.5), s.TextColor(textColor), s.NoWrap(true), s.Ellipsis(label), weight)
	})
	b.OnClick(func() {
		action()
	})
	return b
}

func (a *nativeApp) petDisabledButton(label string) {
	ui.Box().Style(s.Width(petToolbarButtonWidth(label)), s.Height(38), s.Padding(0, 11), s.Radius(8), s.Background(a.pal.paper), s.BorderWidth(1), s.BorderColor(a.pal.line), s.Align(s.Center), s.Justify(s.Center), s.Opacity(0.45)).Children(func() {
		ui.Text(label).Style(s.FontSize(12.5), s.TextColor(a.pal.muted), s.NoWrap(true), s.Ellipsis(label))
	})
}

func (a *nativeApp) petQuietButton(label string, action func()) {
	b := motionButton().Style(s.Width(petToolbarButtonWidth(label)), s.Height(38), s.Radius(8), s.Background(s.RGBA(0, 0, 0, 0)), s.BorderWidth(1), s.BorderColor(s.RGBA(0, 0, 0, 0)), s.Align(s.Center), s.Justify(s.Center), s.Hover(s.Background(a.pal.hover))).Children(func() {
		ui.Text(label).Style(s.FontSize(12.5), s.TextColor(a.pal.muted), s.NoWrap(true), s.Ellipsis(label))
	})
	b.OnClick(func() {
		action()
	})
}

// petToolbarButtonWidth 对应旧版 .outline/.quiet 的内容宽度：左右各 11px。
func petToolbarButtonWidth(label string) float32 {
	return max32(nativeCatalogMeasureText(label, 12.5)+28, 42)
}

// petToolbarMenuWidth 为 Linear 风格左侧 14px 语义图标 + 文字留足宽度，不再挂右侧下拉箭头。
func petToolbarMenuWidth(label string, dot, selectFilter bool) float32 {
	width := nativeCatalogMeasureText(label, 12.5) + 48
	if dot {
		width += 4
	}
	if selectFilter {
		width = max32(width, 126)
	}
	return min32(width, 190)
}

func (a *nativeApp) petToolbarIcon(icon *ui.SVG, active bool) {
	color := a.pal.muted
	if active {
		color = a.pal.accent
	}
	ui.Icon(icon).Style(s.Width(14), s.Height(14), s.NoShrink(true), s.TextColor(color))
}

// petToolbarPopover 是工具条上的通用弹层：触发按钮按内容宽，面板
// 取 max(触发按钮宽, 最长选项内容宽)；传入 onClear 且处于激活态时，右侧直接提供一键清除按钮。
