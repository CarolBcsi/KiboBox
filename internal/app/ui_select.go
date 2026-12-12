package app

import (
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// petSelectConfig 描述一个「我的奇波」样式下拉的尺寸与状态。
type petSelectConfig struct {
	Width    float32
	Height   float32
	FontSize float32
	PadX     float32
	Active   bool
	// Label 只用于需要区分的页面/预览；为空时用通用标签。
	Label string
	// Key 是弹层开关状态的键；同一页多个下拉必须唯一。
	Key string
}

// petSelectButtonWidth 对应「我的奇波」触发按钮的量法：按当前值文本量宽，
// 再按本页自己的最小/最大控件宽夹取。不要跨页套用其他页面的数字。
func petSelectButtonWidth(label string, fontSize, padX, min, max float32) float32 {
	width := nativeCatalogMeasureText(label, fontSize) + 10 + 9 + padX*2 + 2
	if min > 0 && width < min {
		width = min
	}
	if max > 0 && width > max {
		width = max
	}
	return width
}

// petSelectPanelWidth 对应「我的奇波」弹层的量法：取最长选项需要的宽度。
// 面板左右各 5、行左右各 9、圆点 6、点与文字间距 8（合计 42），
// 让左侧外框到圆点的留白（14px）与右侧最长文字到外框的留白（14px）严格对称。
func petSelectPanelWidth(labels []string, fontSize float32) float32 {
	width := float32(0)
	for _, label := range labels {
		if w := nativeCatalogMeasureText(label, fontSize) + 42; w > width {
			width = w
		}
	}
	return width
}

// petSelectMenu 是「我的奇波」同款单选下拉：38 高的自绘触发按钮，
// 240ms 淡入位移动画，选中行浅红底、红字和圆点，不使用原生下拉的勾。
// 宽度规则与 petToolbarPopover 一致：按钮按当前值量宽，弹层取
// max(按钮宽, 最长选项宽)，以按钮为中心展开，不强行同宽。
func (a *nativeApp) petSelectMenu(current string, options []string, cfg petSelectConfig, pick func(string)) {
	if cfg.Height == 0 {
		cfg.Height = 38
	}
	if cfg.FontSize == 0 {
		cfg.FontSize = 13
	}
	if cfg.PadX == 0 {
		cfg.PadX = 11
	}
	width := cfg.Width
	if width <= 0 {
		width = petSelectButtonWidth(current, cfg.FontSize, cfg.PadX, 0, 240)
	}

	openKey := cfg.Key
	if openKey == "" {
		openKey = cfg.Label
	}
	if openKey == "" {
		openKey = current + "|" + strings.Join(options, "|")
	}
	open := ui.NewSignal(a.selectOpen[openKey])
	bg, border := a.pal.paper, a.pal.line
	if cfg.Active {
		bg, border = a.pal.accentSoft, a.pal.accent
	}
	triggerLabel := "pet-select-trigger"
	if cfg.Label != "" {
		triggerLabel = cfg.Label
	}
	triggerAttrs := []s.Attr{
		s.Width(width), s.Height(cfg.Height), s.Padding(0, cfg.PadX), s.Radius(8),
		s.Background(bg), s.BorderWidth(1), s.BorderColor(border),
	}
	if !cfg.Active {
		triggerAttrs = append(triggerAttrs, s.Hover(s.Background(a.pal.hover)))
	}
	trigger := motionButton().Style(triggerAttrs...).Label(triggerLabel).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.MinWidth(0), s.Align(s.Center), s.Gap(9)).Children(func() {
			color := a.pal.ink
			labelAttrs := []s.Attr{s.FontSize(cfg.FontSize), s.Grow(1), s.MinWidth(0), s.Ellipsis(current), s.NoWrap(true)}
			if cfg.Active {
				color = a.pal.accent
				labelAttrs = append(labelAttrs, s.FontWeight(s.Bold))
			}
			labelAttrs = append(labelAttrs, s.TextColor(color))
			ui.Text(current).Style(labelAttrs...)
			a.petChevron(open.Get())
		})
	})
	panelWidth := max32(width, petSelectPanelWidth(options, cfg.FontSize))
	innerWidth := panelWidth - 10
	panelHeight := float32(len(options))*33 + 10
	viewHeight := min32(panelHeight, 240)
	popLayout := a.popoverLayout("select:" + openKey)

	trigger.OnClick(func() {
		next := !a.selectOpen[openKey]
		for key := range a.selectOpen {
			a.selectOpen[key] = false
		}
		a.selectOpen[openKey] = next
		if next {
			a.prepareAnchoredPopover(popLayout, trigger, panelWidth, viewHeight+10)
		}
		open.Set(next)
	})

	a.anchoredPopoverDialog(trigger, open, popLayout, "pet-select-popover", panelWidth, viewHeight+10, nil, func() {
		a.glassPopoverCard(panelWidth, 1, func() {
			ui.ScrollView().Style(s.Width(innerWidth), s.Height(viewHeight), s.MinHeight(0)).Children(func() {
				ui.Column().Style(s.Width(innerWidth), s.Height(panelHeight), s.Gap(1)).Children(func() {
					for _, option := range options {
						value := option
						selected := current == value
						rowBG := s.RGBA(0, 0, 0, 0)
						textColor := a.pal.ink
						if selected {
							rowBG = a.pal.accentSoft
							textColor = a.pal.accent
						}
						rowAttrs := []s.Attr{
							s.Width(innerWidth), s.MinHeight(32), s.Padding(7, 9), s.Radius(9), s.Gap(8),
							s.Align(s.Center), s.Background(rowBG), s.Cursor(s.CursorPointer),
						}
						optTextAttrs := []s.Attr{s.FontSize(cfg.FontSize), s.TextColor(textColor), s.Grow(1), s.MinWidth(0), s.Ellipsis(value), s.NoWrap(true)}
						if selected {
							optTextAttrs = append(optTextAttrs, s.FontWeight(s.Bold))
						} else {
							rowAttrs = append(rowAttrs, s.Hover(s.Background(a.pal.hover)))
						}
						row := ui.ButtonBase().Style(rowAttrs...).Children(func() {
							a.petSelectDot(selected)
							ui.Text(value).Style(optTextAttrs...)
						})
						row.OnClick(func() {
							a.selectOpen[openKey] = false
							open.Set(false)
							if value != current {
								pick(value)
							}
						})
					}
				})
			})
		})
	})
	ui.Effect(func() {
		a.selectOpen[openKey] = open.Get()
	})
}
