package app

import (
	"fmt"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

var (
	widgetNormalLayerIcon = ui.MustParseSVG([]byte(`<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><rect x="3" y="4" width="14" height="12" rx="2"/><path d="M7 20h14V8"/></svg>`))
	widgetOpenIcon        = ui.MustParseSVG([]byte(`<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M13 4H5a2 2 0 0 0-2 2v13a2 2 0 0 0 2 2h13a2 2 0 0 0 2-2v-7M14 3h7v7M21 3 10 14"/></svg>`))
)

func (a *nativeApp) desktopWidgetView() {
	c := ui.Current()
	c.Root().Style(s.Background(s.Transparent))
	d := a.desktopWidget
	ui.Dynamic(func() {
		m := d.model.Get()
		pal := nativePaletteFor(m.dark)
		green := s.Hex("#137450")
		if m.dark {
			green = s.Hex("#79e1ae")
		}
		// 在合成层一起调整卡片和阴影的透明度，避免切换 Windows 分层窗口样式。
		ui.Themed(nativeTheme(pal, m.dark)).Style(s.Width(desktopWidgetW), s.Height(float32(m.height())),
			s.Background(s.Transparent), s.Padding(widgetMargin), s.Opacity(float32(m.opacity)/100)).Children(func() {
			card := ui.Column().Label("桌面小组件卡片").Style(s.Width(s.Fill), s.Height(s.Fill),
				s.Padding(widgetPadding), s.Gap(widgetGap), s.Radius(22),
				ui.GradientFill(ui.LinearGradient{From: mixColor(pal.accentSoft, pal.paper, .62), To: pal.paper, Angle: 145, End: .66}),
				s.Shadow(s.BoxShadow{Y: 2, Blur: 6, Color: s.RGBA(0, 0, 0, .18)}))
			card.DragWindow()
			card.Children(func() {
				a.widgetHeader(m, pal)
				if m.maximum == 0 {
					motionButton().Style(s.Width(s.Fill), s.Height(widgetEmptyH), s.Background(pal.accentSoft),
						s.Radius(12), s.Hover(s.Background(pal.hover))).OnClick(a.showMainFromWidget).Children(func() {
						ui.Text("暂无同步快照，点击打开小玉").Style(s.FontSize(13), s.TextColor(pal.accent))
					})
					return
				}
				widgetStamina(m, pal, green)
				if m.droplets > 0 {
					ui.Row().Style(s.Width(s.Fill), s.Height(widgetDropletH), s.Align(s.Center), s.Gap(5),
						s.Padding(0, 9), s.Radius(10), s.Background(pal.warnSoft)).Children(func() {
						a.widgetIcon(dropletTimedIconPath, 18)
						ui.Textf("凝萃原初水滴 × %d", m.droplets).Style(s.FontSize(11.5), s.TextColor(pal.warn), s.FontWeight(s.Bold))
						ui.Box().Style(s.Grow(1))
						ui.Text(m.expiry).Style(s.FontSize(11), s.TextColor(pal.warn), s.NoWrap(true))
					})
				}
				if len(m.weekly) > 0 {
					widgetWeeklyGrid(m.weekly, pal, green)
				}
				if len(m.currencies) > 0 {
					a.widgetCurrencies(m.currencies, pal)
				}
			})
		})
	})
}

func (a *nativeApp) widgetIcon(path string, size float32) {
	if bmp := a.staminaWarmIcon(path, int(size*2)); bmp != nil {
		ui.Image(bmp).Fit(ui.Contain).Style(s.Width(size), s.Height(size), s.NoShrink(true))
	}
}

func (a *nativeApp) widgetHeader(m desktopWidgetModel, pal nativePalette) {
	ui.Row().Style(s.Width(s.Fill), s.Height(widgetHeaderH), s.Align(s.Center), s.Gap(6)).Children(func() {
		a.widgetIcon(staminaIconPath, 24)
		ui.Text("原初之流").Style(s.FontSize(14), s.FontWeight(s.Bold), s.TextColor(pal.ink))
		ui.Box().Style(s.Grow(1))
		// 按钮常驻同一命中区域，悬停时只改透明度，不挤压标题或打断拖动。
		ui.Row().Group().Style(s.Height(widgetHeaderH), s.Gap(4), s.Align(s.Center)).Children(func() {
			button := func(label string, icon *ui.SVG, click func()) {
				motionButton().Label(label).Style(s.Width(26), s.Height(26), s.Radius(9), s.Opacity(0),
					s.GroupHover(s.Opacity(1)), s.Background(pal.surface), s.Hover(s.Background(pal.hover))).
					OnClick(click).Children(func() {
					ui.Icon(icon).Style(s.Width(15), s.Height(15), s.TextColor(pal.ink))
				})
			}
			layerIcon := widgetNormalLayerIcon
			if m.pinned {
				layerIcon = iconPin
			}
			button("切换显示层级", layerIcon, func() {
				a.settings.DesktopWidgetPinTop = !a.settings.DesktopWidgetPinTop
				a.desktopWidgetSettingsChanged()
			})
			button("打开主界面", widgetOpenIcon, a.showMainFromWidget)
			button("关闭小组件", iconClose, func() {
				a.settings.DesktopWidgetEnabled = false
				a.desktopWidgetSettingsChanged()
			})
		})
	})
}

func widgetStamina(m desktopWidgetModel, pal nativePalette, green s.Color) {
	full := m.current >= m.maximum
	bar := ui.LinearGradient{From: pal.accent, To: s.Hex("#fc8d9c"), Angle: 90}
	if full {
		bar.From, bar.To = green, s.Hex("#49c999")
	}
	ui.Column().Style(s.Width(s.Fill), s.Height(widgetStaminaH), s.Gap(8)).Children(func() {
		ui.Row().Style(s.Height(widgetStaminaH-14), s.Width(s.Fill), s.Align(s.Center), s.Gap(6)).Children(func() {
			ui.Text(fmt.Sprint(m.current)).Style(s.FontSize(34), s.LineHeight(1.1), s.FontWeight(s.Bold), s.TextColor(pal.ink))
			ui.Textf("/ %d", m.maximum).Style(s.FontSize(16), s.FontWeight(s.Medium), s.TextColor(pal.muted), s.Margin(10, 0, 0, 0))
			ui.Box().Style(s.Grow(1))
			if full {
				ui.Icon(iconCheck).Style(s.Width(15), s.Height(15), s.TextColor(green))
				ui.Text("已回满").Style(s.FontSize(14), s.FontWeight(s.Bold), s.TextColor(green))
			} else {
				ui.Column().Style(s.Align(s.End), s.Gap(2)).Children(func() {
					ui.Text(m.fullAt).Style(s.FontSize(13), s.FontWeight(s.Bold), s.TextColor(pal.ink))
					ui.Text(m.countdown).Style(s.FontSize(11.5), s.TextColor(pal.muted))
				})
			}
		})
		ui.Box().Label("体力进度").Style(s.Width(s.Fill), s.Height(6), s.Background(pal.line), s.Radius(3)).Draw(func(p *ui.Painter, r ui.Rect) {
			r.W *= min(1, float32(m.current)/float32(m.maximum))
			if r.W > 0 {
				p.FillGradient(r, bar, 3)
			}
		})
	})
}

func widgetWeeklyGrid(items []widgetItem, pal nativePalette, green s.Color) {
	cols := len(items)
	if cols == 4 {
		cols = 2
	}
	ui.Column().Style(s.Width(s.Fill), s.Gap(widgetGridGap)).Children(func() {
		for i := 0; i < len(items); i += cols {
			ui.Row().Style(s.Width(s.Fill), s.Height(widgetWeeklyH), s.Gap(widgetGridGap)).Children(func() {
				for _, item := range items[i : i+cols] {
					bg, fg := pal.surface, pal.ink
					if item.done {
						bg, fg = mixColor(green, pal.paper, .12), green
					}
					ui.Column().Label("周常-"+item.key).Style(s.Grow(1), s.Basis(0), s.MinWidth(0), s.Height(widgetWeeklyH),
						s.Justify(s.Center), s.Align(s.Center), s.Radius(14), s.Background(bg), s.Gap(2)).Children(func() {
						ui.Row().Style(s.Align(s.Center), s.Gap(3)).Children(func() {
							if item.done {
								ui.Icon(iconCheck).Style(s.Width(12), s.Height(12), s.TextColor(green))
							}
							ui.Text(desktopWidgetItemName(item.key)).Style(s.FontSize(11), s.TextColor(pal.muted), s.NoWrap(true))
						})
						widgetValue(item.value, cols, fg)
					})
				}
			})
		}
	})
}

func widgetValue(value string, cols int, color s.Color) {
	width := float32(desktopWidgetW-2*(widgetMargin+widgetPadding)-(cols-1)*widgetGridGap)/float32(cols) - 5
	size := min(float32(12.5), width/nativeCatalogMeasureText(value, 1))
	ui.Text(value).Style(s.FontSize(size), s.FontWeight(s.Bold), s.TextColor(color), s.NoWrap(true))
}

func (a *nativeApp) widgetCurrencies(items []widgetItem, pal nativePalette) {
	icons := map[string]string{"rainbow_crystal": "diamond", "star_rainbow": "starcolor", "yuni": "gold", "home_coin": "home_01"}
	ui.Row().Style(s.Width(s.Fill), s.Height(widgetAssetsH), s.Padding(6, 0, 0, 0), s.Gap(widgetGridGap),
		s.BorderWidth(1, 0, 0, 0), s.BorderColor(pal.line)).Children(func() {
		for _, item := range items {
			ui.Column().Label("资产-"+item.key).Style(s.Grow(1), s.Basis(0), s.MinWidth(0), s.Height(36), s.Align(s.Center), s.Gap(2)).Children(func() {
				ui.Row().Style(s.Gap(3), s.Align(s.Center)).Children(func() {
					a.widgetIcon("data/icons/tex_icon_currency_"+icons[item.key]+".webp", 15)
					ui.Text(desktopWidgetItemName(item.key)).Style(s.FontSize(11), s.TextColor(pal.muted))
				})
				widgetValue(item.value, len(items), pal.ink)
			})
		}
	})
}
