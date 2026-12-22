package app

import (
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// 左侧边栏统一线性图标（16×16，1.75px 描边，对齐 Apple / Linear 桌面侧栏质感）。
var (
	iconNavPets    = ui.MustParseSVG([]byte(`<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.75" stroke-linecap="round" stroke-linejoin="round"><circle cx="7.5" cy="9.5" r="1.8"/><circle cx="12" cy="6.8" r="1.8"/><circle cx="16.5" cy="9.5" r="1.8"/><path d="M12 12c-3.1 0-5.4 2.1-5.4 4.6 0 1.4 1.1 2.4 2.6 2.4 1 0 1.8-.4 2.8-.4s1.8.4 2.8.4c1.5 0 2.6-1 2.6-2.4C17.4 14.1 15.1 12 12 12z"/></svg>`))
	iconNavHeroes  = ui.MustParseSVG([]byte(`<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.75" stroke-linecap="round" stroke-linejoin="round"><circle cx="12" cy="8.2" r="3.6"/><path d="M5.2 19.2c1.2-3.2 3.8-4.8 6.8-4.8s5.6 1.6 6.8 4.8"/></svg>`))
	iconNavGacha   = ui.MustParseSVG([]byte(`<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.75" stroke-linecap="round" stroke-linejoin="round"><path d="M12 3l2.1 5.8L20 11l-5.9 2.2L12 19l-2.1-5.8L4 11l5.9-2.2z"/><path d="M19 4v3"/><path d="M17.5 5.5h3"/></svg>`))
	iconNavHome    = ui.MustParseSVG([]byte(`<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.75" stroke-linecap="round" stroke-linejoin="round"><path d="M4 11h16v2.5A6.5 6.5 0 0 1 13.5 20h-3A6.5 6.5 0 0 1 4 13.5V11z"/><path d="M9 7.5c0-1.1.8-1.8.8-3"/><path d="M15 7.5c0-1.1.8-1.8.8-3"/><path d="M12 6.8c0-1.1.8-1.8.8-3"/></svg>`))
	iconNavCraft   = ui.MustParseSVG([]byte(`<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.75" stroke-linecap="round" stroke-linejoin="round"><path d="M14.7 6.3a4 4 0 0 0-5.4 5.4l-5.1 5.1a1.6 1.6 0 1 0 2.3 2.3l5.1-5.1a4 4 0 0 0 5.4-5.4l-2.2 2.2-2.3-2.3z"/></svg>`))
	iconNavStorage = ui.MustParseSVG([]byte(`<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.75" stroke-linecap="round" stroke-linejoin="round"><path d="M12 3l8 4.5v9L12 21l-8-4.5v-9L12 3z"/><path d="M12 12l8-4.5"/><path d="M12 12v9"/><path d="M12 12L4 7.5"/></svg>`))
	iconNavCatalog   = ui.MustParseSVG([]byte(`<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.75" stroke-linecap="round" stroke-linejoin="round"><path d="M4.5 6.5A2.5 2.5 0 0 1 7 4h12.5v15H7a2.5 2.5 0 0 0-2.5 2.5z"/><path d="M4.5 19.5V6.5"/><path d="M9 8.5h6.5"/><path d="M9 12h4.5"/></svg>`))
	iconNavPlugins   = ui.MustParseSVG([]byte(`<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.75" stroke-linecap="round" stroke-linejoin="round"><rect x="4" y="4" width="7" height="7" rx="1.6"/><rect x="13" y="4" width="7" height="7" rx="1.6"/><rect x="4" y="13" width="7" height="7" rx="1.6"/><path d="M16.5 13.5v6"/><path d="M13.5 16.5h6"/></svg>`))
	iconNavWallpaper = ui.MustParseSVG([]byte(`<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.75" stroke-linecap="round" stroke-linejoin="round"><rect x="3" y="4" width="18" height="13" rx="2.2"/><path d="M8 20h8"/><path d="M12 17v3"/><circle cx="8.5" cy="9" r="1.2"/><path d="M21 13.5l-4.2-4.2a1.2 1.2 0 0 0-1.7 0L9.5 15"/></svg>`))

	iconSidebarCollapse = ui.MustParseSVG([]byte(`<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.75" stroke-linecap="round" stroke-linejoin="round"><rect x="3" y="4" width="18" height="16" rx="2.5"/><path d="M9 4v16"/><path d="M15.5 9.5L13 12l2.5 2.5"/></svg>`))
	iconSidebarExpand   = ui.MustParseSVG([]byte(`<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.75" stroke-linecap="round" stroke-linejoin="round"><rect x="3" y="4" width="18" height="16" rx="2.5"/><path d="M9 4v16"/><path d="M13 9.5l2.5 2.5-2.5 2.5"/></svg>`))
)

type sidebarNavItem struct {
	page  nativePage
	label string
	icon  *ui.SVG
}

type sidebarNavGroup struct {
	title string
	items []sidebarNavItem
}

var sidebarNavGroups = []sidebarNavGroup{
	{
		title: "养成",
		items: []sidebarNavItem{
			{page: nativePagePets, label: "我的奇波", icon: iconNavPets},
			{page: nativePageHeroes, label: "我的角色", icon: iconNavHeroes},
			{page: nativePageGacha, label: "抽卡", icon: iconNavGacha},
		},
	},
	{
		title: "家园",
		items: []sidebarNavItem{
			{page: nativePageHome, label: "烹饪", icon: iconNavHome},
			{page: nativePageCraft, label: "加工", icon: iconNavCraft},
			{page: nativePageStorage, label: "仓库", icon: iconNavStorage},
		},
	},
	{
		title: "工具",
		items: []sidebarNavItem{
			{page: nativePageCatalog, label: "图鉴", icon: iconNavCatalog},
			{page: nativePagePlugins, label: "插件", icon: iconNavPlugins},
			{page: nativePageWallpaper, label: "壁纸", icon: iconNavWallpaper},
		},
	},
}

func nativePageTitle(page nativePage) string {
	switch page {
	case nativePagePets:
		return "我的奇波"
	case nativePageHeroes:
		return "我的角色"
	case nativePageCatalog:
		return "图鉴"
	case nativePageHome:
		return "烹饪"
	case nativePageCraft:
		return "加工"
	case nativePageStorage:
		return "仓库"
	case nativePageGacha:
		return "抽卡"
	case nativePagePlugins:
		return "插件"
	case nativePageWallpaper:
		return "壁纸"
	default:
		return "小玉工具箱"
	}
}

func (a *nativeApp) sidebarIsCollapsed() bool {
	if a.sidebarCollapsed != nil {
		return a.sidebarCollapsed.Peek()
	}
	return a.settings.SidebarCollapsed
}

func (a *nativeApp) sidebarWidth() float32 {
	if a.sidebarIsCollapsed() {
		return sidebarCollapsedW
	}
	return sidebarExpandedW
}

// contentWidth 返回扣除左侧边栏后的右侧主内容区可用宽度，供所有页面网格与工具栏统一使用。
func (a *nativeApp) contentWidth() float32 {
	var total float32
	if c := ui.Current(); c != nil {
		total = c.Size().Get().Width
	}
	if total <= 0 && a.win != nil {
		w, _ := a.win.ContentSize()
		total = float32(w)
	}
	if total <= 0 {
		total = 1260
	}
	avail := total - a.sidebarWidth() - contentInsetGap
	if avail < 320 {
		avail = 320
	}
	return avail
}

var sidebarTooltipMotion = &ui.Transition{
	Animation:    ui.Animation{Duration: 130 * time.Millisecond, Ease: ui.EaseOut},
	Pose:         true,
	Opacity:      true,
	ExitDuration: 100 * time.Millisecond,
}

func (a *nativeApp) toggleSidebar() {
	a.clearSidebarTooltip()
	next := !a.sidebarIsCollapsed()
	a.settings.SidebarCollapsed = next
	// 280ms 弹簧留足收敛余量：动画窗口期内（含本次 toggle 的 invalidate）推进
	// sidebarToggleSeq，让全站 selectionPill 换代落位、不跨坐标补间，同时仍登记
	// 新坐标供动画结束后首次切换时丝滑滑动。
	a.sidebarAnimUntil = time.Now().Add(360 * time.Millisecond)
	if a.sidebarCollapsed != nil {
		a.sidebarCollapsed.Set(next)
	}
	_ = (SettingsService{}).Save(a.settings)
	a.invalidate()
}

func (a *nativeApp) ensureSidebarAnim() {
	if a.sidebarCollapsed == nil {
		a.sidebarCollapsed = ui.NewSignal(a.settings.SidebarCollapsed)
	}
	if a.sidebarTooltipText == nil {
		a.sidebarTooltipText = ui.NewSignal("")
	}
	if a.sidebarWidthAnim == nil {
		a.sidebarWidthAnim = ui.Spring(func() float32 {
			if a.sidebarCollapsed.Get() {
				return sidebarCollapsedW
			}
			return sidebarExpandedW
		}, ui.SpringOptions{Duration: 280 * time.Millisecond, Bounce: 0.04})
	}
}

func (a *nativeApp) setSidebarTooltip(label string, anchor ui.Element, hover bool) {
	a.setHoverTip(label, anchor, false, hover)
}

func (a *nativeApp) setHoverTip(label string, anchor ui.Element, below bool, hover bool) {
	if a.sidebarTooltipText == nil {
		return
	}
	if !hover {
		if a.sidebarTooltipText.Peek() == label {
			a.sidebarTooltipText.Set("")
		}
		return
	}
	bounds := anchor.Bounds()
	a.sidebarTooltipBelow = below
	if below {
		a.sidebarTooltipX = bounds.X
		a.sidebarTooltipY = bounds.Y + bounds.H + 6
	} else {
		a.sidebarTooltipX = sidebarCollapsedW + 8
		if bounds.H > 0 {
			a.sidebarTooltipY = bounds.Y + bounds.H/2
		}
	}
	a.sidebarTooltipText.Set(label)
}

func (a *nativeApp) clearSidebarTooltip() {
	if a.sidebarTooltipText != nil && a.sidebarTooltipText.Peek() != "" {
		a.sidebarTooltipText.Set("")
	}
}

// sidebarTooltipOverlay 渲染白底悬浮卡片风提示，供窄侧栏图标（右侧弹出）与顶栏折叠按钮（下方弹出）共用。
func (a *nativeApp) sidebarTooltipOverlay() {
	a.ensureSidebarAnim()
	ui.Dynamic(func() {
		text := a.sidebarTooltipText.Get()
		_ = a.rev.Get()
		if text == "" || (!a.sidebarTooltipBelow && !a.sidebarIsCollapsed()) {
			return
		}
		bg := a.pal.paper
		border := s.RGBA(0, 0, 0, 0.08)
		shadow := s.BoxShadow{X: 0, Y: 4, Blur: 14, Color: s.RGBA(15, 23, 42, 0.12)}
		if a.dark {
			bg = a.pal.surface
			border = s.RGBA(255, 255, 255, 0.12)
			shadow = s.BoxShadow{X: 0, Y: 6, Blur: 18, Color: s.RGBA(0, 0, 0, 0.42)}
		}
		left := a.sidebarTooltipX
		top := a.sidebarTooltipY
		enterAttr := s.Enter(s.Opacity(0), s.Translate(0, -4))
		exitAttr := s.Exit(s.Opacity(0), s.Translate(0, -3))
		if !a.sidebarTooltipBelow {
			top = a.sidebarTooltipY - 14
			enterAttr = s.Enter(s.Opacity(0), s.Translate(-4, 0))
			exitAttr = s.Exit(s.Opacity(0), s.Translate(-3, 0))
		}
		if left < 8 {
			left = 8
		}
		if top < 8 {
			top = 8
		}
		ui.Overlay(func() {
			ui.Box().PassThrough(true).Style(
				s.Position(s.Absolute),
				s.Left(left), s.Top(top),
				s.Height(28), s.Padding(0, 10), s.Radius(radiusControl),
				s.Background(bg), s.BorderWidth(1), s.BorderColor(border),
				s.Shadow(shadow), s.Align(s.Center), s.Justify(s.Center),
				s.ZIndex(960),
				ui.Animate(sidebarTooltipMotion),
				enterAttr,
				exitAttr,
			).Children(func() {
				ui.Text(text).Style(
					s.FontSize(12.5), s.FontWeight(s.Medium),
					s.TextColor(a.pal.ink), s.NoWrap(true),
				)
			})
		})
	})
}

func (a *nativeApp) sideBar() {
	a.ensureSidebarAnim()
	widthAttr := s.Width(func() float32 { return a.sidebarWidthAnim.Get() })

	// 外层侧栏容器与 ScrollView 常驻不销毁：切页只局部更新按钮选中态，
	// 保证白色选中块共享元素滑动与宽度弹簧动画丝滑无卡顿。
	ui.Column().Style(
		widthAttr,
		s.Height(s.Fill),
		s.NoShrink(true),
		s.Overflow(s.Clip),
		s.Dynamic(func() s.Attr {
			_ = a.rev.Get()
			return s.Background(a.pal.sidebar)
		}),
	).Children(func() {
		// 1. 导航分组列表（品牌与折叠按钮已统一至通栏顶栏左上角）
		ui.ScrollView().Scrollbars(false).Style(
			s.Width(s.Fill), s.Grow(1), s.MinHeight(0),
		).Children(func() {
			ui.Dynamic(func() {
				collapsed := a.sidebarCollapsed.Get()
				_ = a.rev.Get()
				pillKey := "side-nav-exp"
				if collapsed {
					pillKey = "side-nav-col"
				}
				ui.Column().Style(
					s.Width(s.Fill), s.Padding(6, 8, 12, 8), s.Gap(2),
				).Children(func() {
					for gi, group := range sidebarNavGroups {
						if gi > 0 {
							ui.Box().Style(s.Width(s.Fill), s.Padding(6, 10)).Children(func() {
								ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(a.pal.lineSubtle))
							})
						}
						for _, item := range group.items {
							if item.page == nativePageWallpaper && !wallpaperFeatureEnabled {
								continue
							}
							a.sideNavButton(item, collapsed, pillKey)
						}
					}
				})
			})
		})

		// 2. 底部常驻设置入口与版本标识
		ui.Column().Style(
			s.Width(s.Fill), s.NoShrink(true),
			s.Padding(8, 8, contentInsetGap+2, 8), s.Gap(4),
			s.Align(s.Center),
		).Children(func() {
			ui.Dynamic(func() {
				collapsed := a.sidebarCollapsed.Get()
				_ = a.rev.Get()
				a.settingsAnchor = a.sidebarSettingsButton(collapsed)
			})
		})
	})
}

func (a *nativeApp) sideNavButton(item sidebarNavItem, collapsed bool, pillKey string) {
	ui.Dynamic(func() {
		selected := a.page.Get() == item.page
		fg := a.pal.muted
		if selected {
			fg = a.pal.accent
		}
		pillBG := a.pal.paper
		if a.dark {
			pillBG = a.pal.surface
		}

		// 展开与折叠统一采用 PaddingLeft(14) + Justify(Start)：
		// 折叠目标宽 60px 时 8+14+16+14+8=60 天然居中，避免收起瞬间在 196px 宽度下
		// 切 Justify(Center) 导致图标先右跳 +68px 再左滑回来。
		style := []s.Attr{
			s.Position(s.Relative), s.Width(s.Fill), s.Height(36), s.Padding(0, 10, 0, 14), s.Radius(9),
			s.Align(s.Center), s.Justify(s.Start), s.Gap(10), s.Background(s.Transparent),
		}
		if selected {
			style = append(style, s.ZIndex(1))
		} else {
			style = append(style, s.Hover(s.Background(a.pal.hover), s.TextColor(a.pal.ink)))
		}

		var b ui.Element
		b = ui.ButtonBase().Key("side-nav-btn-" + item.label).Label(item.label).Style(style...)
		if collapsed {
			b.OnHover(func(in bool) { a.setSidebarTooltip(item.label, b, in) })
		}
		b.Children(func() {
			if selected {
				// 绯红细指示条挂在白框内部，随选中药丸作为整体一起滑动，不再提前瞬移。
				a.selectionPill(pillKey, 9, pillBG, selectionPillMotion, s.ZIndex(0), s.Shadow(pillIndicatorShadow)).Key("pill").Children(func() {
					ui.Box().PassThrough(true).Style(
						s.Position(s.Absolute), s.Left(2), s.Top(8), s.Bottom(8), s.Width(3),
						s.Radius(999), s.Background(a.pal.accent),
					)
				})
			}
			ui.Icon(item.icon).Label("side-nav-icon-" + item.label).Style(
				s.Position(s.Relative), s.ZIndex(2),
				s.Width(16), s.Height(16), s.NoShrink(true), s.TextColor(fg),
			)
			if !collapsed {
				textAttrs := []s.Attr{
					s.Position(s.Relative), s.ZIndex(2),
					s.FontSize(13), s.TextColor(fg), s.NoWrap(true), s.Grow(1),
				}
				if selected {
					textAttrs = append(textAttrs, s.FontWeight(s.Bold))
				} else {
					textAttrs = append(textAttrs, s.FontWeight(s.Medium))
				}
				ui.Text(item.label).Style(textAttrs...)
			}
		})
		b.OnClick(func() {
			a.clearSidebarTooltip()
			a.setPage(item.page)
		})
	})
}

func (a *nativeApp) sidebarSettingsButton(collapsed bool) ui.Element {
	showDot := a.updateStatus.State == "ready" || a.updateStatus.State == "applied" || a.petPluginUpdateAvail
	if collapsed {
		var b ui.Element
		b = motionButton().Label("设置").Style(
			s.Position(s.Relative), s.Width(s.Fill), s.Height(36), s.Padding(0, 10, 0, 14), s.Radius(9),
			s.Background(s.Transparent), s.Align(s.Center), s.Justify(s.Start), s.Gap(10),
			s.Hover(s.Background(a.pal.hover)),
		).Children(func() {
			ui.Icon(iconGear).Label("side-nav-icon-设置").Style(s.Width(16), s.Height(16), s.NoShrink(true), s.TextColor(a.pal.muted))
			if showDot {
				ui.Box().Style(
					s.Position(s.Absolute), s.Top(6), s.Left(28),
					s.Width(7), s.Height(7), s.Radius(999), s.Background(a.pal.success),
				)
			}
		})
		b.OnHover(func(in bool) { a.setSidebarTooltip("设置", b, in) })
		b.OnClick(func() {
			a.clearSidebarTooltip()
			a.openSettings()
		})
		return b
	}

	b := motionButton().Label("设置").Style(
		s.Width(s.Fill), s.Height(36), s.Padding(0, 10, 0, 14), s.Radius(9),
		s.Background(s.Transparent), s.Align(s.Center), s.Justify(s.Start), s.Gap(10),
		s.Hover(s.Background(a.pal.hover)),
	).Children(func() {
		ui.Icon(iconGear).Label("side-nav-icon-设置").Style(s.Width(16), s.Height(16), s.NoShrink(true), s.TextColor(a.pal.muted))
		ui.Text("设置").Style(s.FontSize(13), s.FontWeight(s.Medium), s.TextColor(a.pal.ink), s.NoWrap(true), s.Grow(1))
		if showDot {
			ui.Box().Style(s.Width(7), s.Height(7), s.Radius(999), s.NoShrink(true), s.Background(a.pal.success))
		}
		if a.build.Display != "" {
			ui.Text("v"+a.build.Display).Style(s.FontSize(11), s.TextColor(a.pal.muted), s.NoWrap(true), s.Opacity(0.72))
		}
	})
	b.OnClick(a.openSettings)
	return b
}
