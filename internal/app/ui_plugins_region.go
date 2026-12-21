package app

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// pluginsRegionSelectSpec 描述插件页顶栏区服下拉的弹层内容。
type pluginsRegionSelectSpec struct {
	anchor     ui.Element
	current    string
	options    []string
	panelWidth float32
	viewHeight float32
	fontSize   float32
	pick       func(string)
}

func (a *nativeApp) pluginsRegionSelectOpenSignal() *ui.Signal[bool] {
	if a.pluginsRegionOpen == nil {
		a.pluginsRegionOpen = ui.NewSignal(false)
	}
	return a.pluginsRegionOpen
}

// pluginsRegionSelect 复用「我的奇波」同款单选下拉的视觉，但把弹层挂到 rev 重建之外的
// pluginsRegionSelectHost，避免插件页每秒轮询 invalidate 时弹层被销毁重挂、反复重播入场动画。
func (a *nativeApp) pluginsRegionSelect(current string, options []string, cfg petSelectConfig, pick func(string)) {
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
	open := a.pluginsRegionSelectOpenSignal()
	triggerLabel := "pet-select-trigger"
	if cfg.Label != "" {
		triggerLabel = cfg.Label
	}
	bg, border := a.pal.paper, a.pal.line
	if cfg.Active {
		bg, border = a.pal.accentSoft, a.pal.accent
	}
	triggerAttrs := []s.Attr{
		s.Width(width), s.Height(cfg.Height), s.Padding(0, cfg.PadX), s.Radius(8),
		s.Background(bg), s.BorderWidth(1), s.BorderColor(border),
	}
	if !cfg.Active {
		triggerAttrs = append(triggerAttrs, s.Hover(s.Background(a.pal.hover)))
	}
	var trigger ui.Element
	trigger = motionButton().Style(triggerAttrs...).Label(triggerLabel).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.MinWidth(0), s.Align(s.Center), s.Gap(9)).Children(func() {
			color := a.pal.ink
			labelAttrs := []s.Attr{s.FontSize(cfg.FontSize), s.Grow(1), s.MinWidth(0), s.Ellipsis(current), s.NoWrap(true)}
			if cfg.Active {
				color = a.pal.accent
				labelAttrs = append(labelAttrs, s.FontWeight(s.Bold))
			}
			labelAttrs = append(labelAttrs, s.TextColor(color))
			ui.Text(current).Style(labelAttrs...)
			ui.Dynamic(func() {
				a.petChevron(open.Get())
			})
		})
	})
	panelWidth := max32(width, petSelectPanelWidth(options, cfg.FontSize))
	panelHeight := float32(len(options))*33 + 10
	viewHeight := min32(panelHeight, 240)
	popLayout := a.popoverLayout("plugins-region-select")

	trigger.OnClick(func() {
		if open.Peek() {
			a.pluginsRegionAnimate = false
			open.Set(false)
			return
		}
		a.pluginsRegionSpec = &pluginsRegionSelectSpec{
			anchor:     trigger,
			current:    current,
			options:    options,
			panelWidth: panelWidth,
			viewHeight: viewHeight,
			fontSize:   cfg.FontSize,
			pick:       pick,
		}
		a.pluginsRegionAnimate = true
		a.prepareAnchoredPopover(popLayout, trigger, panelWidth, viewHeight+10)
		open.Set(true)
	})
}

// pluginsRegionSelectHost 挂在 a.rev 重建之外，独立持有弹层外壳与进出场动画。
func (a *nativeApp) pluginsRegionSelectHost() {
	openSig := a.pluginsRegionSelectOpenSignal()
	ui.DialogBase(openSig, func(backdrop, panel ui.Element) {
		spec := a.pluginsRegionSpec
		if spec == nil {
			backdrop.Style(s.Background(s.Transparent), s.Padding(0))
			return
		}
		layout := a.popoverLayout("plugins-region-select")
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
		if a.pluginsRegionAnimate {
			a.pluginsRegionAnimate = false
			attrs = append(attrs, s.Enter(s.Translate(shiftX, shiftY), s.Scale(scale)))
		}
		panel.Style(attrs...).Label("pet-select-popover").Children(func() {
			a.glassPopoverCard(spec.panelWidth, 1, func() {
				innerWidth := spec.panelWidth - 10
				panelHeight := float32(len(spec.options))*33 + 10
				viewHeight := min32(panelHeight, 240)
				fontSize := spec.fontSize
				if fontSize == 0 {
					fontSize = 13
				}
				ui.ScrollView().Style(s.Width(innerWidth), s.Height(viewHeight), s.MinHeight(0)).Children(func() {
					ui.Column().Style(s.Width(innerWidth), s.Height(panelHeight), s.Gap(1)).Children(func() {
						for _, option := range spec.options {
							value := option
							selected := spec.current == value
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
							optTextAttrs := []s.Attr{s.FontSize(fontSize), s.TextColor(textColor), s.Grow(1), s.MinWidth(0), s.Ellipsis(value), s.NoWrap(true)}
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
								a.pluginsRegionAnimate = false
								openSig.Set(false)
								if value != spec.current && spec.pick != nil {
									spec.pick(value)
								}
							})
						}
					})
				})
			})
		})
	})
}
