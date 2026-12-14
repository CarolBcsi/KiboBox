package app

import (
	"fmt"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func (a *nativeApp) petToolbarPopover(key string, width, panelWidth, height float32, active, disabled bool, onClear func(), summary func(), rows func(float32)) {
	open := a.petsState.filterDraft.Open == key
	poppedSig := ui.NewSignal(open)
	bg, border := a.pal.paper, a.pal.line
	if active {
		bg, border = a.pal.accentSoft, a.pal.accent
	} else if open {
		bg = a.pal.hover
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
	if showClear {
		anchor = ui.Row().Style(
			s.Width(widthSig), s.Height(38), s.Padding(0, 6, 0, 11), s.Radius(8),
			s.Background(bg), s.BorderWidth(1), s.BorderColor(border),
			s.Align(s.Center), s.Gap(4), s.Opacity(opacity),
		).Children(func() {
			trigger = motionButton().Style(s.Grow(1), s.MinWidth(0), s.Height(s.Fill), s.Overflow(s.Clip), s.Background(s.Transparent), s.Align(s.Center), s.Justify(s.Start)).Children(func() {
				ui.Box().Style(s.Grow(1), s.MinWidth(0), s.Overflow(s.Clip)).Children(summary)
			})
			clearBtn := closeButton().Label("清除筛选").Style(
				s.Width(22), s.Height(22), s.Radius(11), s.NoShrink(true),
				s.Background(s.Transparent), s.Align(s.Center), s.Justify(s.Center),
				s.Hover(s.Background(s.RGBA(189, 53, 75, 0.14))),
			).Children(func() {
				ui.Icon(iconClose).Style(s.Width(12), s.Height(12), s.TextColor(a.pal.accent))
			})
			clearBtn.OnClick(func() {
				a.petsState.filterDraft.Open = ""
				poppedSig.Set(false)
				onClear()
				a.invalidate()
			})
		})
	} else {
		triggerAttrs := []s.Attr{
			s.Width(widthSig), s.Height(38), s.Padding(0, 11), s.Radius(8),
			s.Background(bg), s.BorderWidth(1), s.BorderColor(border),
			s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(9), s.Opacity(opacity),
		}
		if disabled {
			triggerAttrs = append(triggerAttrs, s.Cursor(s.CursorDefault))
			trigger = ui.ButtonBase().Style(triggerAttrs...)
		} else {
			if !active {
				triggerAttrs = append(triggerAttrs, s.Hover(s.Background(a.pal.hover)))
			}
			trigger = motionButton().Style(triggerAttrs...)
		}
		trigger.Children(func() {
			ui.Row().Style(s.Grow(1), s.MinWidth(0), s.Align(s.Center), s.Justify(s.Start)).Children(func() {
				ui.Box().Style(s.Grow(1), s.MinWidth(0)).Children(summary)
			})
		})
		anchor = trigger
	}
	panelWidth = max32(panelWidth, width)
	viewHeight := min32(height, 240)
	popLayout := a.popoverLayout("toolbar:" + key)
	trigger.OnClick(func() {
		if disabled {
			return
		}
		next := !poppedSig.Get()
		if next {
			a.petsState.filterDraft.Open = key
			a.petsPopoverAnimate = key
			a.prepareAnchoredPopover(popLayout, anchor, panelWidth, viewHeight+10)
		} else {
			a.petsState.filterDraft.Open = ""
			a.petsPopoverAnimate = ""
		}
		poppedSig.Set(next)
	})
	a.anchoredPopoverDialog(anchor, poppedSig, popLayout, "pet-toolbar-popover", panelWidth, viewHeight+10, func() bool {
		if a.petsPopoverAnimate == key {
			a.petsPopoverAnimate = ""
			return true
		}
		return false
	}, func() {
		a.glassPopoverCard(panelWidth, 1, func() {
			ui.ScrollView().TrackScroll(a.scrollState("popover:"+key)).Style(s.Width(panelWidth-10), s.Height(viewHeight), s.MinHeight(0)).Children(func() {
				ui.Column().Style(s.Width(panelWidth-10), s.Height(height), s.Gap(1)).Children(func() {
					rows(panelWidth - 10)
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
