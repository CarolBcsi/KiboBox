package app

import (
	"fmt"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

type petToolbarPopoverSpec struct {
	key        string
	anchor     ui.Element
	panelWidth float32
	viewHeight float32
	height     float32
	cardGap    float32
	rows       func(float32)
	body       func()
}

func (a *nativeApp) petToolbarPopoverOpenSignal() *ui.Signal[bool] {
	if a.petsState.toolbarPopoverOpen == nil {
		a.petsState.toolbarPopoverOpen = ui.NewSignal(false)
	}
	return a.petsState.toolbarPopoverOpen
}

// petToolbarPopoverHost 挂在 a.rev 重建之外，保证在工具栏下拉中勾选选项或切换小屋触发 a.invalidate() 时，
// 弹层外壳（DialogBase 与 Liquid Glass 卡片）不会被卸载重挂而重复播放弹出/退场动画。
func (a *nativeApp) petToolbarPopoverHost() {
	openSig := a.petToolbarPopoverOpenSignal()
	ui.DialogBase(openSig, func(backdrop, panel ui.Element) {
		spec := a.petsState.toolbarPopoverSpec
		if spec == nil {
			backdrop.Style(s.Background(s.Transparent), s.Padding(0))
			return
		}
		layout := a.popoverLayout("toolbar:" + spec.key)
		if layout != nil && !layout.ready {
			a.prepareAnchoredPopover(layout, spec.anchor, spec.panelWidth, spec.viewHeight+10)
		}
		var px, py, shiftX, shiftY float32
		scale := float32(0.06)
		if layout != nil {
			px, py, shiftX, shiftY, scale = layout.px, layout.py, layout.shiftX, layout.shiftY, layout.scale
		}
		backdrop.Style(s.Background(s.Transparent), s.Padding(0), s.Align(s.Start), s.Justify(s.Start))
		attrs := []s.Attr{
			s.Position(s.Absolute), s.Left(px), s.Top(py),
			s.Width(spec.panelWidth), s.MaxWidth(spec.panelWidth),
			s.Padding(0), s.Background(s.Transparent), s.BorderWidth(0),
			ui.Animate(settingsGrowMotion),
			s.Exit(s.Translate(shiftX, shiftY), s.Scale(scale)),
		}
		if a.petsPopoverAnimate == spec.key {
			a.petsPopoverAnimate = ""
			attrs = append(attrs, s.Enter(s.Translate(shiftX, shiftY), s.Scale(scale)))
		}
		cardGap := spec.cardGap
		if cardGap <= 0 {
			cardGap = 1
		}
		panel.Style(attrs...).Label("pet-toolbar-popover").Children(func() {
			a.glassPopoverCard(spec.panelWidth, cardGap, func() {
				if spec.body != nil {
					spec.body()
					return
				}
				ui.Dynamic(func() {
					_ = a.rev.Get()
					cur := a.petsState.toolbarPopoverSpec
					if cur == nil || cur.rows == nil {
						return
					}
					ui.ScrollView().TrackScroll(a.scrollState("popover:"+cur.key)).Style(s.Width(cur.panelWidth-10), s.Height(cur.viewHeight), s.MinHeight(0)).Children(func() {
						ui.Column().Style(s.Width(cur.panelWidth-10), s.Height(cur.height), s.Gap(1)).Children(func() {
							cur.rows(cur.panelWidth - 10)
						})
					})
				})
			})
		})
	})
	ui.Effect(func() {
		if !openSig.Get() && a.petsState.toolbarPopoverSpec != nil {
			if a.petsState.filterDraft.Open == a.petsState.toolbarPopoverSpec.key {
				a.petsState.filterDraft.Open = ""
			}
		}
	})
}

func (a *nativeApp) petToolbarPopover(key string, width, panelWidth, height float32, active, disabled bool, onClear func(), summary func(), rows func(float32)) {
	openSig := a.petToolbarPopoverOpenSignal()
	open := a.petsState.filterDraft.Open == key && openSig.Peek()
	pal := a.pal
	border := pal.line
	if active {
		border = pal.accent
	}
	bgFn := func() s.Color {
		if active {
			return pal.accentSoft
		}
		if openSig.Get() && a.petsState.filterDraft.Open == key {
			return pal.hover
		}
		return pal.paper
	}
	opacity := float32(1)
	if disabled {
		opacity = 0.45
	}
	showClear := active && !disabled && onClear != nil
	if showClear {
		width += 24
	}
	widthSig := a.petToolbarWidthSignal(key, width)
	var anchor ui.Element
	var trigger ui.Element
	padRight := float32(11)
	gap := float32(0)
	if showClear {
		padRight = 6
		gap = 4
	}
	rowAttrs := []s.Attr{
		s.Width(widthSig), s.Height(38), s.Padding(0, padRight, 0, 11), s.Radius(8),
		s.Background(bgFn), s.BorderWidth(1), s.BorderColor(border),
		s.Align(s.Center), s.Gap(gap), s.Opacity(opacity),
	}
	if !disabled && !active {
		rowAttrs = append(rowAttrs, s.Hover(s.Background(a.pal.hover)))
	}
	anchor = ui.Row().Style(rowAttrs...).Children(func() {
		triggerAttrs := []s.Attr{
			s.Grow(1), s.MinWidth(0), s.Height(s.Fill), s.Overflow(s.Clip),
			s.Background(s.Transparent), s.Align(s.Center), s.Justify(s.Start),
		}
		if disabled {
			triggerAttrs = append(triggerAttrs, s.Cursor(s.CursorDefault))
			trigger = ui.ButtonBase().Style(triggerAttrs...)
		} else {
			trigger = motionButton().Style(triggerAttrs...)
		}
		trigger.Children(func() {
			ui.Box().Style(s.Grow(1), s.MinWidth(0), s.Overflow(s.Clip)).Children(summary)
		})
		if showClear {
			clearBtn := closeButton().Label("清除筛选").Style(
				s.Width(22), s.Height(22), s.Radius(11), s.NoShrink(true),
				s.Background(s.Transparent), s.Align(s.Center), s.Justify(s.Center),
				s.Hover(s.Background(s.RGBA(189, 53, 75, 0.14))),
			).Children(func() {
				ui.Icon(iconClose).Style(s.Width(12), s.Height(12), s.TextColor(a.pal.accent))
			})
			clearBtn.OnClick(func() {
				a.petsState.filterDraft.Open = ""
				a.petsPopoverAnimate = ""
				openSig.Set(false)
				onClear()
				a.invalidate()
			})
		}
	})
	panelWidth = max32(panelWidth, width)
	viewHeight := min32(height, 240)
	spec := &petToolbarPopoverSpec{
		key:        key,
		anchor:     anchor,
		panelWidth: panelWidth,
		viewHeight: viewHeight,
		height:     height,
		rows:       rows,
	}
	if open {
		a.petsState.toolbarPopoverSpec = spec
	}
	popLayout := a.popoverLayout("toolbar:" + key)
	trigger.OnClick(func() {
		if disabled {
			return
		}
		isSelfOpen := openSig.Peek() && a.petsState.filterDraft.Open == key
		if !isSelfOpen {
			a.petsState.filterDraft.Open = key
			a.petsPopoverAnimate = key
			a.petsState.toolbarPopoverSpec = spec
			a.prepareAnchoredPopover(popLayout, anchor, panelWidth, viewHeight+10)
			if openSig.Peek() {
				// 从另一个工具栏弹层直接切过来时，先关再开以刷新锚点位置
				openSig.Set(false)
			}
			openSig.Set(true)
		} else {
			a.petsState.filterDraft.Open = ""
			a.petsPopoverAnimate = ""
			openSig.Set(false)
		}
	})
}

// petSelectDot 是旧版 .pets-select-option::before 的小圆点。
func (a *nativeApp) petSelectDot(selected bool) {
	color := a.pal.muted
	if selected {
		color = a.pal.accent
	}
	dot := ui.Box().Style(s.Width(6), s.Height(6), s.Radius(3), s.NoShrink(true), s.BorderWidth(1), s.BorderColor(color))
	if selected {
		dot.Style(s.Background(color))
	}
	dot.Children(func() {})
}

// petReleaseDot 是旧版 .release-dot 的彩色圆点；全部档位是空心圆。
func (a *nativeApp) petReleaseDot(tier string) {
	color := a.petReleaseColor(tier)
	if tier == "" {
		ui.Box().Style(s.Width(6), s.Height(6), s.Radius(3), s.NoShrink(true), s.BorderWidth(1), s.BorderColor(a.pal.muted))
		return
	}
	ui.Box().Style(s.Width(6), s.Height(6), s.Radius(3), s.NoShrink(true), s.Background(color))
}

func (a *nativeApp) petReleaseColor(tier string) s.Color {
	dark := a.dark
	switch tier {
	case "safe_release":
		if dark {
			return s.Hex("#74c99b")
		}
		return s.Hex("#3f8f61")
	case "fodder_optional":
		if dark {
			return s.Hex("#e0b061")
		}
		return s.Hex("#b57f24")
	case "value_protect":
		if dark {
			return s.Hex("#8fb6e3")
		}
		return s.Hex("#47719e")
	case "hard_protect":
		if dark {
			return s.Hex("#a4a4ae")
		}
		return s.Hex("#8b8b94")
	}
	return a.pal.muted
}

// petSelectOptionRow 是房屋/排序菜单的一行：圆点 + 名称 + 右侧计数。
func (a *nativeApp) petSelectOptionRow(width float32, label, count string, selected, disabled bool, pick func()) {
	bg := s.RGBA(0, 0, 0, 0)
	textColor := a.pal.ink
	countColor := a.pal.muted
	if selected {
		bg = a.pal.accentSoft
		textColor = a.pal.accent
		countColor = a.pal.accent
	}
	opacity := float32(1)
	if disabled {
		opacity = 0.45
	}
	rowAttrs := []s.Attr{s.Width(width), s.MinHeight(32), s.Padding(7, 9), s.Radius(9), s.Gap(8), s.Align(s.Center), s.Background(bg), s.Opacity(opacity)}
	if disabled {
		rowAttrs = append(rowAttrs, s.Cursor(s.CursorDefault))
	} else {
		rowAttrs = append(rowAttrs, s.Cursor(s.CursorPointer))
		if !selected {
			rowAttrs = append(rowAttrs, s.Hover(s.Background(a.pal.hover)))
		}
	}
	labelAttrs := []s.Attr{s.FontSize(13), s.TextColor(textColor), s.Grow(1), s.MinWidth(0), s.Ellipsis(label)}
	if selected {
		labelAttrs = append(labelAttrs, s.FontWeight(s.Bold))
	}
	row := ui.ButtonBase().Style(rowAttrs...).Unselectable()
	row.Children(func() {
		a.petSelectDot(selected)
		ui.Text(label).Style(labelAttrs...)
		if count != "" {
			ui.Text(count).Style(s.FontSize(12), s.TextColor(countColor), s.NoWrap(true))
		}
	})
	row.OnClick(func() {
		if !disabled {
			pick()
		}
	})
}

// petReleaseOptionRow 是放生评估菜单的多选行：档位色复选框 + 名称 + (数量)。
func (a *nativeApp) petReleaseOptionRow(width float32, tier, label string, count int, selected bool, pick func()) {
	bg := s.RGBA(0, 0, 0, 0)
	textColor := a.pal.ink
	if selected {
		bg = a.pal.accentSoft
		textColor = a.pal.accent
	}
	rowAttrs := []s.Attr{s.Width(width), s.MinHeight(32), s.Padding(7, 9), s.Radius(9), s.Gap(8), s.Align(s.Center), s.Background(bg), s.Cursor(s.CursorPointer)}
	labelAttrs := []s.Attr{s.FontSize(13), s.TextColor(textColor), s.Grow(1), s.MinWidth(0), s.NoWrap(true), s.Ellipsis(label)}
	if selected {
		labelAttrs = append(labelAttrs, s.FontWeight(s.Bold))
	} else {
		rowAttrs = append(rowAttrs, s.Hover(s.Background(a.pal.hover)))
	}
	row := ui.ButtonBase().Style(rowAttrs...).Unselectable()
	row.Children(func() {
		tierColor := a.petReleaseColor(tier)
		border := a.pal.line
		fill := s.RGBA(0, 0, 0, 0)
		if tier != "" {
			border = s.RGBA(tierColor.R, tierColor.G, tierColor.B, 0.55)
		}
		if selected {
			border = tierColor
			fill = tierColor
		}
		ui.Box().Style(s.Width(15), s.Height(15), s.Radius(4), s.NoShrink(true), s.BorderWidth(1), s.BorderColor(border), s.Background(fill), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
			if selected {
				ui.Text("✓").Style(s.FontSize(10), s.FontWeight(s.Bold), s.TextColor(a.pal.paper))
			}
		})
		ui.Text(label).Style(labelAttrs...)
		countColor := a.pal.muted
		if selected {
			countColor = a.pal.accent
		}
		ui.Textf("(%d)", count).Style(s.FontSize(12), s.TextColor(countColor), s.NoWrap(true))
	})
	row.OnClick(func() {
		pick()
	})
}

// petMultiToolbarMenu 是工具条上的多选菜单：摘要按选项顺序拼接，弹层是勾选行。
func (a *nativeApp) petMultiToolbarMenu(key, emptyLabel string, choices []petMenuChoice, selected map[string]bool) {
	if selected == nil {
		selected = map[string]bool{}
	}
	names := []string{}
	for _, choice := range choices {
		if selected[choice.Value] {
			names = append(names, choice.Label)
		}
	}
	summary := emptyLabel
	if n := len(names); n == 1 {
		summary = names[0]
	} else if n > 1 {
		joined := strings.Join(names, "、")
		if len([]rune(joined)) <= 5 {
			summary = joined
		} else if len([]rune(names[0])) == 1 && len([]rune(names[1])) == 1 {
			if n == 2 {
				summary = names[0] + "、" + names[1]
			} else {
				summary = fmt.Sprintf("%s、%s +%d", names[0], names[1], n-2)
			}
		} else {
			summary = fmt.Sprintf("%s +%d", names[0], n-1)
		}
	}
	width := petToolbarMenuWidth(summary, false, false)
	panelWidth := width
	for _, choice := range choices {
		panelWidth = max32(panelWidth, nativeCatalogMeasureText(choice.Label, 13)+52)
	}
	height := float32(len(choices)*33 + 2)
	a.petToolbarPopover(key, width, panelWidth, height, len(names) > 0, false, func() {
		for value := range selected {
			delete(selected, value)
		}
		a.petsState.collection.lastN = -1
	}, func() {
		active := len(names) > 0
		color := a.pal.ink
		if active {
			color = a.pal.accent
		}
		icon := iconSparkle
		if key == "pet-assignment" {
			icon = iconBriefcase
		}
		ui.Row().Style(s.Align(s.Center), s.Gap(6), s.MinWidth(0)).Children(func() {
			a.petToolbarIcon(icon, active)
			textAttrs := []s.Attr{s.FontSize(12.5), s.TextColor(color), s.NoWrap(true), s.Ellipsis(summary)}
			if active {
				textAttrs = append(textAttrs, s.FontWeight(s.Bold))
			}
			ui.Text(summary).Style(textAttrs...)
		})
	}, func(rowWidth float32) {
		for _, choice := range choices {
			choice := choice
			a.petFilterOptionRow(rowWidth, choice.Label, selected[choice.Value], false, func() {
				if selected[choice.Value] {
					delete(selected, choice.Value)
				} else {
					selected[choice.Value] = true
				}
				a.invalidate()
			})
		}
	})
}

var petSpecialChoices = []string{"星彩", "异色", "闪光"}

// petSpecialToolbarMenu 是首页工具栏的「特殊类型」多选下拉：
// 顶部提供「任意特殊」一键快捷项，中间为星彩/异色/闪光多选，底部提供「满足任一 / 同时满足」切换。
func (a *nativeApp) petSpecialToolbarMenu() {
	f := &a.petsState.filter
	if f.Values == nil {
		f.Values = map[string]map[string]bool{}
	}
	if f.Values["特殊"] == nil {
		f.Values["特殊"] = map[string]bool{}
	}
	selected := f.Values["特殊"]
	anySpecial := selected["星彩"] && selected["异色"] && selected["闪光"] && !f.SpecialAll
	picked := []string{}
	for _, kind := range petSpecialChoices {
		if selected[kind] {
			picked = append(picked, kind)
		}
	}

	summary := "特殊类型"
	switch {
	case anySpecial:
		summary = "任意特殊"
	case len(picked) == 1:
		summary = picked[0]
	case len(picked) > 1:
		if f.SpecialAll {
			variant := []string{}
			others := []string{}
			for _, kind := range picked {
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
			summary = strings.Join(parts, "+")
		} else {
			summary = strings.Join(picked, "/")
		}
	}

	active := len(picked) > 0
	showConflictHint := selected["星彩"] && selected["异色"] && f.SpecialAll
	width := petToolbarMenuWidth(summary, false, false)
	panelWidth := max32(width, nativeCatalogMeasureText("任意特殊", 13)+52)
	// 任意特殊(33) + 分割线(9) + 3 个选项(99) + 分割线(9) + 模式切换(34) + 留白(4)
	height := float32(33 + 9 + len(petSpecialChoices)*33 + 9 + 34 + 4)
	if showConflictHint {
		height += 38
	}

	a.petToolbarPopover("pet-special", width, panelWidth, height, active, false, func() {
		delete(f.Values, "特殊")
		f.SpecialAll = false
		a.petsState.collection.lastN = -1
	}, func() {
		color := a.pal.ink
		if active {
			color = a.pal.accent
		}
		ui.Row().Style(s.Align(s.Center), s.Gap(6), s.MinWidth(0)).Children(func() {
			a.petToolbarIcon(iconSparkle, active)
			textAttrs := []s.Attr{s.FontSize(12.5), s.TextColor(color), s.NoWrap(true), s.Ellipsis(summary)}
			if active {
				textAttrs = append(textAttrs, s.FontWeight(s.Bold))
			}
			ui.Text(summary).Style(textAttrs...)
		})
	}, func(rowWidth float32) {
		// 1. 「任意特殊」一键快捷项
		a.petFilterOptionRow(rowWidth, "任意特殊", anySpecial, false, func() {
			if anySpecial {
				for _, kind := range petSpecialChoices {
					delete(selected, kind)
				}
				f.SpecialAll = false
			} else {
				for _, kind := range petSpecialChoices {
					selected[kind] = true
				}
				f.SpecialAll = false
			}
			a.invalidate()
		})

		ui.Box().Style(s.Width(rowWidth), s.Height(1), s.Margin(4, 0, 4, 0), s.Background(a.pal.line))

		// 2. 星彩 / 异色 / 闪光多选
		for _, kind := range petSpecialChoices {
			kind := kind
			a.petFilterOptionRow(rowWidth, kind, selected[kind], false, func() {
				if selected[kind] {
					delete(selected, kind)
					if len(selected) == 0 {
						f.SpecialAll = false
					}
				} else {
					selected[kind] = true
				}
				a.invalidate()
			})
		}

		ui.Box().Style(s.Width(rowWidth), s.Height(1), s.Margin(4, 0, 4, 0), s.Background(a.pal.line))

		// 3. 底部「任一 / 同时」两段滑动胶囊切换
		ui.Row().Style(
			s.Width(rowWidth), s.Height(30), s.Padding(2), s.Gap(4),
			s.Radius(8), s.Background(a.pal.hover), s.Align(s.Center),
		).Children(func() {
			for _, item := range []struct {
				label string
				all   bool
			}{
				{"任一", false},
				{"同时", true},
			} {
				item := item
				on := f.SpecialAll == item.all
				btnAttrs := []s.Attr{
					s.Grow(1), s.Height(26), s.Radius(6), s.Position(s.Relative),
					s.Background(s.Transparent), s.Align(s.Center), s.Justify(s.Center),
				}
				textColor := a.pal.muted
				if on {
					textColor = a.pal.accent
				} else {
					btnAttrs = append(btnAttrs, s.Hover(s.Background(a.pal.paper)))
				}
				btn := motionButton().Key("pet-special-mode-" + item.label).Style(btnAttrs...).Label(item.label).Children(func() {
					if on {
						a.selectionPill("pet-special-mode", 6, a.pal.paper, selectionPillMotion,
							s.BorderWidth(1), s.BorderColor(a.pal.line), s.Shadow(pillIndicatorShadow)).Key("pill")
					}
					tAttrs := []s.Attr{s.Position(s.Relative), s.ZIndex(1), s.FontSize(12), s.TextColor(textColor), s.NoWrap(true)}
					if on {
						tAttrs = append(tAttrs, s.FontWeight(s.Bold))
					}
					ui.Text(item.label).Key("label").Style(tAttrs...)
				})
				btn.OnClick(func() {
					if f.SpecialAll != item.all {
						f.SpecialAll = item.all
						a.invalidate()
					}
				})
			}
		})

		if showConflictHint {
			ui.Text("星彩与异色互斥，同时满足时按「二选一」处理。").Style(
				s.Width(rowWidth), s.Margin(4, 2, 0, 2), s.FontSize(10.5), s.LineHeight(1.3), s.TextColor(a.pal.muted),
			)
		}
	})
}
