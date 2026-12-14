package app

import (
	"fmt"
	"sort"
	"strconv"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

var petSixFilterNames = []string{"生命", "攻击", "防御", "暴击率", "破韧值", "超限强度"}

var petGradeChoices = []string{"不限", "F", "E", "D", "C", "B", "A", "S", "SS", "SSS"}

// 选择评级时从高到低展示，读起来更顺手；索引仍按 petGradeChoices 的低到高算。
var petGradeChoicesDesc = []string{"SSS", "SS", "S", "A", "B", "C", "D", "E", "F"}

func petGradeIndex(grade string) int {
	for i, value := range petGradeChoices[1:] {
		if value == grade {
			return i
		}
	}
	return -1
}

func (a *nativeApp) petSixLevels(pet nativePet) map[string]int {
	out := map[string]int{}
	if a.pets == nil {
		return out
	}
	for _, item := range pet.Comprehension {
		name := a.pets.SixDimNames[strconv.Itoa(item.AttrID)]
		if name != "" {
			out[name] = item.Level
		}
	}
	return out
}

func (a *nativeApp) petSpecialKinds(pet nativePet) map[string]bool {
	star := pet.Special&4 != 0
	return map[string]bool{
		"星彩": star,
		"异色": pet.Color > 0 || (!star && pet.IsColor),
		"闪光": pet.IsFlash,
	}
}

func (a *nativeApp) petMatchesAdvancedFilter(pet nativePet) bool {
	f := &a.petsState.filter
	if high := atoiSafe(f.High); high > 0 {
		count := 0
		for _, item := range pet.Comprehension {
			if petGradeIndex(petSixGrade(item.Level)) >= petGradeIndex("S") {
				count++
			}
		}
		if count < high {
			return false
		}
	}
	if favor := atoiSafe(f.Favor); favor > 0 && pet.FavorLV < favor {
		return false
	}
	if len(f.Six) > 0 {
		levels := a.petSixLevels(pet)
		for name, grades := range f.Six {
			if len(grades) == 0 {
				continue
			}
			level, ok := levels[name]
			if !ok || !grades[petSixGrade(level)] {
				return false
			}
		}
	}
	if len(f.Values["工种"]) > 0 {
		minimum := atoiSafe(f.LaborScore)
		matched := false
		for _, labor := range pet.Labor {
			if f.Values["工种"][a.petLaborName(labor.LaborID)] && labor.LaborGrade >= minimum {
				matched = true
				break
			}
		}
		if !matched {
			return false
		}
	}
	if len(f.Values["天赋"]) > 0 {
		minimum := atoiSafe(f.TalentLv)
		matched := false
		for _, id := range pet.TalentIDs {
			talent := a.petTalent(id)
			if talent.Name != "" && f.Values["天赋"][talent.Name] && talent.Level >= minimum {
				matched = true
				break
			}
		}
		if !matched {
			return false
		}
	}
	if len(f.Values["骑乘"]) > 0 {
		item := a.catalogItemByID(fmt.Sprint(pet.PetID))
		matched := false
		if item != nil {
			for _, mount := range item.Facets["骑乘类型"] {
				if f.Values["骑乘"][mount] {
					matched = true
					break
				}
			}
		}
		if !matched {
			return false
		}
	}
	if speed := atoiSafe(f.Speed); speed > 0 && pet.MountSpeed < float64(speed) {
		return false
	}
	if len(f.Values["特殊"]) == 0 {
		return true
	}
	kinds := a.petSpecialKinds(pet)
	if !f.SpecialAll {
		for kind := range f.Values["特殊"] {
			if kinds[kind] {
				return true
			}
		}
		return false
	}
	variantOK := false
	hasVariant := false
	for _, kind := range []string{"星彩", "异色"} {
		if f.Values["特殊"][kind] {
			hasVariant = true
			if kinds[kind] {
				variantOK = true
			}
		}
	}
	if hasVariant && !variantOK {
		return false
	}
	for kind := range f.Values["特殊"] {
		if kind != "星彩" && kind != "异色" && !kinds[kind] {
			return false
		}
	}
	return true
}

func (a *nativeApp) petFilterLaborOptions() []string {
	seen := map[string]bool{}
	values := []string{}
	if a.pets != nil {
		for _, pet := range a.pets.Pets {
			for _, labor := range pet.Labor {
				name := a.petLaborName(labor.LaborID)
				if name != "" && !seen[name] {
					seen[name] = true
					values = append(values, name)
				}
			}
		}
	}
	sort.Strings(values)
	return values
}

func (a *nativeApp) petFilterTalentOptions() []string {
	seen := map[string]bool{}
	values := []string{}
	if a.pets != nil {
		for _, pet := range a.pets.Pets {
			for _, id := range pet.TalentIDs {
				talent := a.petTalent(id)
				if talent.Name != "" && !seen[talent.Name] {
					seen[talent.Name] = true
					values = append(values, talent.Name)
				}
			}
		}
	}
	sort.Strings(values)
	return values
}

func (a *nativeApp) petFilterMountOptions() []string {
	seen := map[string]bool{}
	values := []string{}
	if a.pets != nil {
		for _, pet := range a.pets.Pets {
			item := a.catalogItemByID(fmt.Sprint(pet.PetID))
			if item == nil {
				continue
			}
			for _, mount := range item.Facets["骑乘类型"] {
				if mount != "" && !seen[mount] {
					seen[mount] = true
					values = append(values, mount)
				}
			}
		}
	}
	sort.Strings(values)
	return values
}

// petFilterCardPad 是分组卡片左右的内边距；栅格按它算列宽，改这里两处同时生效。
const petFilterCardPad = 26

// petFilterCard 是一张分组卡片：标题 + 内容，内边距左右对称。
func (a *nativeApp) petFilterCard(title string, body func()) {
	ui.Column().Style(s.Width(s.Fill), s.Padding(10, petFilterCardPad, 14, petFilterCardPad), s.Gap(10), s.BorderWidth(1), s.BorderColor(a.pal.line), s.Radius(12)).Children(func() {
		ui.Text(title).Style(s.FontSize(12), s.FontWeight(s.Bold), s.TextColor(a.pal.muted))
		body()
	})
}

// petFilterField 是「标签 + 控件」的一格，标签与控件之间留 6。
func (a *nativeApp) petFilterField(label string, width float32, body func()) {
	ui.Column().Style(s.Width(width), s.Gap(6)).Children(func() {
		ui.Text(label).Style(s.FontSize(12), s.TextColor(a.pal.muted))
		body()
	})
}

// petFilterSingleSelect 是单选菜单：trigger 显示当前值，弹层里是 radio 行。
func (a *nativeApp) petFilterSingleSelect(key, current string, options []string, width float32, apply func(string)) {
	height := float32(len(options)*33 + 2)
	a.petFilterMenu(key, width, func() float32 { return height }, func() (string, bool) { return current, false }, func(refresh, closeMenu func()) {
		for _, option := range options {
			value := option
			a.petFilterOptionRow(width-10, value, value == current, true, func() {
				apply(value)
				closeMenu()
				refresh()
				a.invalidate()
			})
		}
	})
}

func (a *nativeApp) petFilterNumeric(value *string, width float32) {
	valueSig := ui.NewSignal(*value)
	ui.TextInput(valueSig).Placeholder("不限").Style(s.Width(width), s.Height(38), s.Radius(8), s.Padding(0, 14))
	ui.Effect(func() {
		if v := valueSig.Get(); v != *value {
			*value = v
		}
	})
}

func petFilterPanelSize(width, height float32) (float32, float32) {
	panelW := float32(560)
	if width > 0 {
		panelW = min32(560, max32(width-48, 360))
	}
	panelH := float32(800)
	if height > 0 {
		panelH = min32(800, max32(height-56, 360))
	}
	return panelW, panelH
}

func (a *nativeApp) openPetFilterModal() {
	a.petsState.filterDraft = a.petsState.filter.clone()
	if a.win != nil {
		w, h := a.win.ContentSize()
		panelW, panelH := petFilterPanelSize(float32(w), float32(h))
		a.prepareDialogGrow(&a.petsState.filterGrow, a.petsState.filterAnchor, panelW, panelH)
	}
	a.scrollState("pets:filter").ScrollTo(0, 0)
	a.petsState.filterOpen.Set(true)
}

func (a *nativeApp) petFilterModal() {
	winSize := ui.Current().Size()
	panelW := func() float32 {
		w, _ := petFilterPanelSize(winSize.Get().Width, winSize.Get().Height)
		return w
	}
	panelH := func() float32 {
		_, h := petFilterPanelSize(winSize.Get().Width, winSize.Get().Height)
		return h
	}
	a.anchoredDialog(a.petsState.filterOpen, &a.petsState.filterGrow, 20, panelW, panelH, a.petFilterPage)
}

func (a *nativeApp) petFilterPage(panel ui.Element) {
	f := &a.petsState.filterDraft
	vp := ui.Current().Size().Get()
	panelW, _ := petFilterPanelSize(vp.Width, vp.Height)
	scrollW := panelW - 38
	const (
		colGap2 = 14
		colGap3 = 12
	)
	contentW := float32(scrollW - 5 - 15)
	cardInner := contentW - petFilterCardPad*2
	col2 := (cardInner - colGap2) / 2
	col3 := (cardInner - colGap3*2) / 3
	panel.Style(s.Padding(19)).Children(func() {
		ui.Row().Style(s.Width(scrollW), s.Height(32), s.Margin(0, 0, 13, 0), s.Align(s.Center), s.Justify(s.SpaceBetween)).Children(func() {
			ui.Text("个体筛选").Style(s.FontSize(20), s.FontWeight(s.Bold))
			a.modalCloseButton(func() {
				a.petsState.filterOpen.Set(false)
			})
		})

		ui.ScrollView().TrackScroll(a.scrollState("pets:filter")).Style(s.Width(scrollW), s.Grow(1), s.MinHeight(0), s.Padding(1, 15, 4, 5)).Children(func() {
			ui.Column().Style(s.Width(contentW), s.Gap(12)).Children(func() {
				a.petFilterCard("评级与好感", func() {
					ui.Row().Style(s.Gap(colGap2)).Children(func() {
						a.petFilterField("S 级及以上数量", col2, func() {
							labels := []string{"不限", "至少 1 项", "至少 2 项", "至少 3 项", "至少 4 项", "至少 5 项", "至少 6 项"}
							current := "不限"
							if n := atoiSafe(f.High); n > 0 && n < len(labels) {
								current = labels[n]
							}
							a.petFilterSingleSelect("high", current, labels, col2, func(value string) {
								if value == "不限" {
									f.High = ""
								} else {
									for i, label := range labels {
										if label == value {
											f.High = strconv.Itoa(i)
										}
									}
								}
							})
						})
						a.petFilterField("最低好感等级", col2, func() {
							a.petFilterNumeric(&f.Favor, col2)
						})
					})

					ui.Column().Style(s.Gap(8)).Children(func() {
						for row := 0; row < 2; row++ {
							ui.Row().Style(s.Gap(colGap3)).Children(func() {
								for col := 0; col < 3; col++ {
									index := row*3 + col
									name := petSixFilterNames[index]
									a.petFilterField(name+"评级", col3, func() {
										grades := f.Six[name]
										if grades == nil {
											grades = map[string]bool{}
										}
										f.Six[name] = a.petFilterMulti("six:"+name, "不限", petGradeChoicesDesc, col3, grades)
									})
								}
							})
						}
					})
				})

				a.petFilterCard("家园工种和天赋", func() {
					ui.Row().Style(s.Gap(colGap2)).Children(func() {
						a.petFilterField("家园工种", col2, func() {
							f.Values["工种"] = a.petFilterMulti("labor", "全部工种", a.petFilterLaborOptions(), col2, f.Values["工种"])
						})
						a.petFilterField("最低工种评分", col2, func() {
							a.petFilterNumeric(&f.LaborScore, col2)
						})
					})
					ui.Row().Style(s.Gap(colGap2)).Children(func() {
						a.petFilterField("家园天赋", col2, func() {
							f.Values["天赋"] = a.petFilterMulti("talent", "全部天赋", a.petFilterTalentOptions(), col2, f.Values["天赋"])
						})
						a.petFilterField("最低天赋等级", col2, func() {
							a.petFilterNumeric(&f.TalentLv, col2)
						})
					})
				})

				a.petFilterCard("骑乘", func() {
					ui.Row().Style(s.Gap(colGap2)).Children(func() {
						a.petFilterField("骑乘方式", col2, func() {
							f.Values["骑乘"] = a.petFilterMulti("mount", "全部骑乘", a.petFilterMountOptions(), col2, f.Values["骑乘"])
						})
						a.petFilterField("最低骑乘速度", col2, func() {
							a.petFilterNumeric(&f.Speed, col2)
						})
					})
				})

				a.petFilterCard("特殊类型", func() {
					ui.Row().Style(s.Gap(16), s.Align(s.Center)).Children(func() {
						for _, kind := range []string{"星彩", "异色", "闪光"} {
							checked := f.Values["特殊"][kind]
							checkedSig := ui.NewSignal(checked)
							ui.Checkbox(checkedSig, kind)
							ui.Effect(func() {
								if v := checkedSig.Get(); v != checked {
									if v {
										f.toggle("特殊", kind, false)
									} else {
										delete(f.Values["特殊"], kind)
									}
									a.invalidate()
								}
							})
						}
						mode := "满足任一"
						if f.SpecialAll {
							mode = "同时满足"
						}
						ui.Box().Style(s.Grow(1))
						a.petFilterSingleSelect("specialMode", mode, []string{"满足任一", "同时满足"}, 120, func(value string) {
							f.SpecialAll = value == "同时满足"
						})
					})
					if f.Values["特殊"]["星彩"] && f.Values["特殊"]["异色"] && f.SpecialAll {
						ui.Text("星彩与异色互斥，同时满足时按「二选一」处理。").Style(s.FontSize(10.5), s.TextColor(a.pal.muted))
					}
				})
			})
		})

		ui.Box().Style(s.Width(scrollW), s.Height(1), s.Margin(8, 0, 0, 0), s.Background(a.pal.line))
		ui.Row().Style(s.Width(scrollW), s.Height(51), s.Padding(10, 0, 0, 0), s.Align(s.Start), s.Justify(s.SpaceBetween)).Children(func() {
			clear := motionButton().Style(s.Height(38), s.Padding(11, 0), s.Radius(8), s.Align(s.Center), s.Justify(s.Center), s.Hover(s.Background(a.pal.hover))).Children(func() {
				ui.Text("清空条件").Style(s.FontSize(13), s.TextColor(a.pal.muted))
			})
			clear.OnClick(func() {
				f.clear()
				a.invalidate()
			})

			apply := motionButton().Style(s.Width(108), s.Height(38), s.Padding(15, 0), s.Radius(8), s.Background(a.pal.accentFill), s.Hover(s.Background(primaryButtonHover)), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
				ui.Text("应用筛选").Style(s.FontSize(13), s.FontWeight(s.Bold), s.TextColor(s.Hex("#ffffff")))
			})
			apply.OnClick(func() {
				a.petsState.filter = a.petsState.filterDraft.clone()
				a.petsState.collection.lastN = -1
				a.petsState.filterOpen.Set(false)
				a.invalidate()
			})
		})
	})
}

var iconChevronsUpDown = ui.MustParseSVG([]byte(`<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><path d="M7 15l5 5 5-5"/><path d="M7 9l5-5 5 5"/></svg>`))

// petChevron 画 macOS / shadcn 风格极细双向微箭头（无需展开时翻转）。
func (a *nativeApp) petChevron(open bool) {
	color := a.pal.muted
	if open {
		color = a.pal.ink
	}
	ui.Icon(iconChevronsUpDown).Style(s.Width(13), s.Height(13), s.NoShrink(true), s.TextColor(color))
}

// petFilterMenu 画 trigger 和它的弹层外壳；只靠局部信号刷新触发器与列表，避免勾选选项时整窗重建并重播弹窗动画。
func (a *nativeApp) petFilterMenu(key string, width float32, heightFn func() float32, summaryFn func() (string, bool), rows func(refresh, closeMenu func())) {
	open := a.petsState.filterDraft.Open == key
	poppedSig := ui.NewSignal(open)
	menuRev := ui.NewSignal(0)
	refresh := func() {
		menuRev.Set(menuRev.Peek() + 1)
	}
	animKey := "filter:" + key
	closeMenu := func() {
		if a.petsState.filterDraft.Open == key {
			a.petsState.filterDraft.Open = ""
		}
		if a.petsPopoverAnimate == animKey {
			a.petsPopoverAnimate = ""
		}
		poppedSig.Set(false)
	}

	trigger := motionButton().Style(s.Width(width), s.Height(38), s.Padding(0), s.Radius(8), s.Background(s.Transparent), s.BorderWidth(0)).Children(func() {
		ui.Dynamic(func() {
			_ = menuRev.Get()
			isOpen := poppedSig.Get()
			summary, mutedSummary := summaryFn()
			active := !mutedSummary
			bg, border := a.pal.paper, a.pal.line
			attrs := []s.Attr{s.Width(s.Fill), s.Height(s.Fill), s.Padding(0, 14), s.Radius(8), s.BorderWidth(1), s.Align(s.Center), s.Justify(s.SpaceBetween)}
			if active {
				bg, border = a.pal.accentSoft, a.pal.accent
			} else {
				attrs = append(attrs, s.Hover(s.Background(a.pal.hover)))
			}
			attrs = append(attrs, s.Background(bg), s.BorderColor(border))
			ui.Row().Style(attrs...).Children(func() {
				textAttrs := []s.Attr{s.FontSize(13), s.Ellipsis(summary)}
				if active {
					textAttrs = append(textAttrs, s.TextColor(a.pal.accent), s.FontWeight(s.Bold))
				} else {
					textAttrs = append(textAttrs, s.TextColor(a.pal.muted))
				}
				ui.Text(summary).Style(textAttrs...)
				a.petChevron(isOpen)
			})
		})
	})

	initViewHeight := min32(heightFn(), 240)
	popLayout := a.popoverLayout(animKey)
	trigger.OnClick(func() {
		next := !poppedSig.Get()
		if next {
			vh := min32(heightFn(), 240)
			a.petsState.filterDraft.Open = key
			a.petsPopoverAnimate = animKey
			a.prepareAnchoredPopover(popLayout, trigger, width, vh+10)
		} else {
			a.petsState.filterDraft.Open = ""
			a.petsPopoverAnimate = ""
		}
		poppedSig.Set(next)
	})
	a.anchoredPopoverDialog(trigger, poppedSig, popLayout, "pet-filter-popover", width, initViewHeight+10, func() bool {
		if a.petsPopoverAnimate == animKey {
			a.petsPopoverAnimate = ""
			return true
		}
		return false
	}, func() {
		a.glassPopoverCard(width, 1, func() {
			ui.Dynamic(func() {
				_ = menuRev.Get()
				h := heightFn()
				vh := min32(h, 240)
				ui.ScrollView().TrackScroll(a.scrollState("filter-menu:"+key)).Style(s.Width(width-10), s.Height(vh), s.MinHeight(0)).Children(func() {
					ui.Column().Style(s.Width(width-10), s.Height(h), s.Gap(1)).Children(func() {
						rows(refresh, closeMenu)
					})
				})
			})
		})
	})
	ui.Effect(func() {
		if !poppedSig.Get() && a.petsState.filterDraft.Open == key {
			a.petsState.filterDraft.Open = ""
		}
	})
}

// petFilterOptionRow 是一整行可点的选择项：左侧方框或圆环，选中整行浅粉底 + 红字。
func (a *nativeApp) petFilterOptionRow(width float32, label string, checked, radio bool, pick func()) {
	background := s.RGBA(0, 0, 0, 0)
	if checked {
		background = a.pal.accentSoft
	}
	rowAttrs := []s.Attr{s.Width(width), s.MinHeight(32), s.Padding(7, 9), s.Radius(9), s.Gap(8), s.Align(s.Center), s.Cursor(s.CursorPointer), s.Background(background)}
	if !checked {
		rowAttrs = append(rowAttrs, s.Hover(s.Background(a.pal.hover)))
	}
	row := ui.ButtonBase().Style(rowAttrs...).Unselectable()
	row.Children(func() {
		border := s.RGBA(200, 200, 206, 1)
		fill := s.RGBA(255, 255, 255, 1)
		if checked {
			border, fill = a.pal.accent, a.pal.accent
		}
		radius := float32(4)
		if radio {
			radius = 8
		}
		control := ui.Box().Style(s.Width(16), s.Height(16), s.Radius(radius), s.BorderWidth(1), s.BorderColor(border), s.Background(fill), s.Align(s.Center), s.Justify(s.Center), s.NoShrink(true))
		control.Children(func() {
			switch {
			case !checked:
				return
			case radio:
				ui.Box().Style(s.Width(6), s.Height(6), s.Radius(3), s.Background(a.pal.paper))
			default:
				ui.Text("✓").Style(s.FontSize(10), s.FontWeight(s.Bold), s.TextColor(a.pal.paper))
			}
		})
		attrs := []s.Attr{s.FontSize(13), s.Grow(1), s.SingleLine(true)}
		if checked {
			attrs = append(attrs, s.TextColor(a.pal.accent), s.FontWeight(s.Bold))
		} else {
			attrs = append(attrs, s.TextColor(a.pal.ink))
		}
		ui.Text(label).Style(attrs...)
	})
	row.OnClick(func() {
		pick()
	})
}

func (a *nativeApp) petFilterMulti(key, emptyLabel string, options []string, width float32, selected map[string]bool) map[string]bool {
	if selected == nil {
		selected = map[string]bool{}
	}
	summaryFn := func() (string, bool) {
		names := []string{}
		for _, option := range options {
			if selected[option] {
				names = append(names, option)
			}
		}
		if len(names) > 0 {
			return strings.Join(names, "、"), false
		}
		return emptyLabel, true
	}
	heightFn := func() float32 {
		h := float32(len(options)*33 + 2)
		if len(selected) > 0 {
			h += 33
		}
		return h
	}
	a.petFilterMenu(key, width, heightFn, summaryFn, func(refresh, _ func()) {
		if len(options) == 0 {
			ui.Text("暂无可选项").Style(s.FontSize(12.5), s.TextColor(a.pal.muted), s.Padding(8, 9))
			return
		}
		for _, option := range options {
			value := option
			a.petFilterOptionRow(width-10, value, selected[value], false, func() {
				if selected[value] {
					delete(selected, value)
				} else {
					selected[value] = true
				}
				refresh()
			})
		}
		if len(selected) > 0 {
			clear := motionButton().Style(s.Width(width-10), s.Height(30), s.Padding(8, 0), s.Margin(2, 0, 0, 0), s.Radius(6), s.Align(s.Center), s.Justify(s.Center), s.Hover(s.Background(a.pal.hover))).Children(func() {
				ui.Text("清空选择").Style(s.FontSize(12), s.TextColor(a.pal.muted))
			})
			clear.OnClick(func() {
				for value := range selected {
					delete(selected, value)
				}
				refresh()
			})
		}
	})
	return selected
}
