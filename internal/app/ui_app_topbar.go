package app

import (
	"fmt"
	"math"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func (a *nativeApp) topBar() {
	collapsed := a.sidebarIsCollapsed()
	toggleIcon := iconSidebarCollapse
	toggleTip := "收起侧边栏"
	if collapsed {
		toggleIcon = iconSidebarExpand
		toggleTip = "展开侧边栏"
	}
	ui.Row().Style(
		s.Height(topBarHeight), s.Width(s.Fill), s.NoShrink(true),
		s.Padding(0, 14, 0, 0), s.Align(s.Center),
		s.Background(a.pal.sidebar),
	).DragWindow().Children(func() {
		// 左侧 60px 品牌位：头像严格居中对齐下方 60px 图标轨中轴线。
		ui.Box().Style(
			s.Width(sidebarCollapsedW), s.Height(s.Fill), s.NoShrink(true),
			s.Align(s.Center), s.Justify(s.Center),
		).Children(func() {
			if bmp := a.iconBitmap(a.currentIconVariant(), 64); bmp != nil {
				ui.Image(bmp).Fit(ui.Contain).Style(s.Width(26), s.Height(26), s.Radius(7), s.NoShrink(true))
			}
		})
		// 紧贴 60px 轨道右侧：固定位置展开/收起按钮 + 极淡竖线 + 当前页标题。
		ui.Row().Style(s.Align(s.Center), s.Gap(8), s.NoShrink(true)).Children(func() {
			var toggleBtn ui.Element
			toggleBtn = motionButton().Label(toggleTip).Style(
				s.Width(28), s.Height(28), s.Radius(7), s.NoShrink(true),
				s.Background(s.Transparent), s.Align(s.Center), s.Justify(s.Center),
				s.Hover(s.Background(a.pal.hover)),
			).Children(func() {
				ui.Icon(toggleIcon).Style(s.Width(16), s.Height(16), s.TextColor(a.pal.muted))
			})
			toggleBtn.OnHover(func(in bool) { a.setHoverTip(toggleTip, toggleBtn, true, in) })
			toggleBtn.OnClick(a.toggleSidebar)
			ui.Box().Style(s.Width(1), s.Height(14), s.Background(a.pal.line), s.Opacity(0.75), s.NoShrink(true))
			curPage := a.page.Get()
			ui.Text(nativePageTitle(curPage)).Style(
				s.FontSize(14), s.FontWeight(s.Bold), s.TextColor(a.pal.ink), s.NoWrap(true), s.NoShrink(true),
			)
			if curPage == nativePageWallpaper {
				ui.Box().Style(
					s.Padding(2, 6),
					s.Radius(radiusPill),
					s.Background(a.pal.accentSoft),
					s.BorderWidth(1),
					s.BorderColor(s.RGBA(a.pal.accent.R, a.pal.accent.G, a.pal.accent.B, 0.28)),
					s.Align(s.Center),
					s.Justify(s.Center),
					s.NoShrink(true),
				).Children(func() {
					ui.Text("BETA").Style(
						s.FontSize(9.5),
						s.FontWeight(s.Bold),
						s.TextColor(a.pal.accent),
						s.NoWrap(true),
					)
				})
			}
		})
		ui.Box().Style(s.Grow(1), s.MinWidth(0))
		ui.Row().Style(s.Gap(2), s.Align(s.Center), s.NoShrink(true)).Children(func() {
			a.playerNameAnchor = ui.Element{}
			if a.inventory != nil && a.inventory.PlayerName != "" {
				btn := motionButton().Label("player-name-badge").Style(
					s.Height(28),
					s.MaxWidth(112),
					s.Padding(0, 10),
					s.Radius(radiusPill),
					s.Background(a.pal.surface),
					s.BorderColor(a.pal.line),
					s.BorderWidth(1),
					s.Align(s.Center),
					s.Margin(0, 4, 0, 0),
					s.NoShrink(true),
					s.Hover(s.Background(a.pal.hover)),
				).Children(func() {
					ui.Text(a.inventory.PlayerName).Style(s.FontSize(12), s.TextColor(a.pal.ink), s.NoWrap(true), s.SingleLine(true), s.Ellipsis("…"), s.MaxWidth(92))
				})
				btn.OnClick(func() {
					if a.weeklyOpen.Peek() {
						a.weeklyOpen.Set(false)
						return
					}
					if a.staminaOpen.Peek() {
						a.staminaOpen.Set(false)
					}
					a.openWeeklyModal()
				})
				a.playerNameAnchor = btn
			}
			a.topStaminaBadge()
			a.refreshButton()
			a.pinButton()
			ui.Box().Style(s.Width(1), s.Height(18), s.Background(a.pal.line), s.Margin(6, 8, 6, 4))
			a.iconButton(iconMinimize, "最小化", false, func() {
				if a.win != nil {
					a.win.Minimize()
				}
			})
			maxIcon, maxLabel := iconMaximize, "最大化"
			if a.win != nil && a.win.IsMaximized() {
				maxIcon, maxLabel = iconRestore, "还原"
			}
			a.iconButton(maxIcon, maxLabel, false, func() {
				if a.win != nil {
					a.win.ToggleMaximize()
					a.invalidate()
				}
			})
			a.iconButton(iconClose, "关闭", false, func() {
				if a.win != nil {
					a.win.Close()
				}
			})
		})
	})
}

func nativePageKey(page nativePage) string {
	switch page {
	case nativePagePets:
		return "pets"
	case nativePageCatalog:
		return "catalog"
	case nativePageHome:
		return "home"
	case nativePageCraft:
		return "craft"
	case nativePageStorage:
		return "storage"
	case nativePageHeroes:
		return "heroes"
	case nativePageGacha:
		return "gacha"
	case nativePagePlugins:
		return "plugins"
	case nativePageWallpaper:
		return "wallpaper"
	}
	return ""
}

func parseNativePageKey(name string) (nativePage, bool) {
	switch name {
	case "pets":
		return nativePagePets, true
	case "catalog":
		return nativePageCatalog, true
	case "home":
		return nativePageHome, true
	case "craft":
		return nativePageCraft, true
	case "storage":
		return nativePageStorage, true
	case "heroes":
		return nativePageHeroes, true
	case "gacha":
		return nativePageGacha, true
	case "plugins":
		return nativePagePlugins, true
	case "wallpaper":
		if wallpaperFeatureEnabled {
			return nativePageWallpaper, true
		}
		return nativePagePets, false
	}
	return nativePagePets, false
}

const (
	// 涟漪一圈 1.4s；加载至少转满一圈。
	refreshRippleCycle = 1.4
	refreshSpinMinimum = 1400 * time.Millisecond
	// 结束后定格停留时间，再淡回箭头。
	refreshHoldSuccess = 1000 * time.Millisecond
	refreshHoldError   = 1400 * time.Millisecond
	refreshRingSize    = 22.0
	refreshRingStroke  = 2.5
)

// refreshButton 是右上角的通用刷新：空闲箭头，加载涟漪，结束定格对勾或叉。
func (a *nativeApp) refreshButton() {
	if a.refreshTick == nil {
		a.refreshTick = ui.NewSignal(0)
	}
	b := motionButton().Style(s.Width(36), s.Height(36), s.Radius(8), s.Background(s.Transparent), s.Hover(s.Background(a.pal.hover))).Children(func() {
		ui.Box().Style(s.Width(36), s.Height(36), s.Position(s.Relative)).Children(func() {
			ui.Dynamic(func() {
				_ = a.refreshTick.Get()
				fade := a.refreshFade
				if fade < 1 {
					ui.Icon(iconRefresh).Style(
						s.Position(s.Absolute), s.Left(9.5), s.Top(9.5),
						s.Width(17), s.Height(17), s.TextColor(a.pal.muted), s.Opacity(1-fade))
				}
				if fade > 0 {
					a.refreshIndicator(fade)
				}
			})
		})
	})
	b.Label("刷新数据")
	b.Tooltip(a.refreshButtonTooltip())
	b.OnClick(a.refreshData)
}

func (a *nativeApp) refreshButtonTooltip() string {
	refLabel := a.refreshShortcut().String()
	if refLabel == "" {
		refLabel = "Ctrl+R"
	}
	parts := []string{"刷新数据 (" + refLabel + ")"}
	if !a.petAutoSyncLastAt.IsZero() {
		ts := a.petAutoSyncLastAt.Format("15:04:05")
		if a.petAutoSyncLastMode != "" {
			parts = append(parts, fmt.Sprintf("上次同步 %s（%s）", ts, a.petAutoSyncLastMode))
		} else {
			parts = append(parts, "上次同步 "+ts)
		}
	} else if a.petPluginCachedAt != "" {
		parts = append(parts, "上次同步 "+a.petPluginCachedAt)
	}
	if a.settings.PetPluginEnabled && a.settings.PetPluginAutoSync {
		sec := a.petPluginSyncIntervalSec()
		if sec >= 60 && sec%60 == 0 {
			parts = append(parts, fmt.Sprintf("后台同步 每 %d 分钟", sec/60))
		} else {
			parts = append(parts, fmt.Sprintf("后台同步 每 %d 秒", sec))
		}
	}
	return strings.Join(parts, " · ")
}

// refreshIndicator 按状态画涟漪、定格圆环与对勾/叉。
func (a *nativeApp) refreshIndicator(fade float32) {
	rose := s.Hex("#f43f5e")
	red := s.Hex("#ef4444")
	const center = 18.0
	t := a.refreshT
	switch a.refreshPhase {
	case "loading":
		for i := 0; i < 2; i++ {
			p := math.Mod(float64(t)/refreshRippleCycle+float64(i)*0.5, 1)
			scale := 0.12 + 0.88*float64(cubicY(float32(p), 0, 0.2, 0.8, 1))
			size := refreshRingSize * scale
			ui.Box().Style(
				s.Position(s.Absolute),
				s.Left(float32(center-size/2)), s.Top(float32(center-size/2)),
				s.Width(float32(size)), s.Height(float32(size)), s.Radius(999),
				s.BorderWidth(refreshRingStroke), s.BorderColor(rose),
				s.Opacity(fade*float32(1-p)),
			)
		}
	case "success", "error":
		color := s.Hex("#22c55e")
		if a.refreshPhase == "error" {
			color = red
		}
		// 圆环弹性放大：0.65 → 1，0.5s，带回弹。
		ringScale := 0.65 + 0.35*cubicY(minF32(t/0.5, 1), 0.34, 1, 0.56, 1)
		size := refreshRingSize * float64(ringScale)
		dx := float32(0)
		if a.refreshPhase == "error" {
			dx = refreshShake(t)
		}
		ui.Box().Style(
			s.Position(s.Absolute),
			s.Left(float32(center-size/2)+dx), s.Top(float32(center-size/2)),
			s.Width(float32(size)), s.Height(float32(size)), s.Radius(999),
			s.BorderWidth(refreshRingStroke), s.BorderColor(color), s.Opacity(fade),
		)
		// 对勾/叉弹入：0.12s 后开始，0.3s 到 1。
		glyph := iconCheck
		if a.refreshPhase == "error" {
			glyph = iconCross
		}
		if pop := cubicY(minF32((t-0.12)/0.3, 1), 0.34, 1.2, 0.64, 1); t > 0.12 && pop > 0 {
			ui.Icon(glyph).Style(
				s.Position(s.Absolute), s.Left(center-7+dx), s.Top(center-7),
				s.Width(14), s.Height(14), s.TextColor(color),
				s.Opacity(fade*pop), s.Scale(0.6+0.4*pop))
		}
	}
}

// refreshShake 复刻 0.42s 的横向抖动，0.1s 后开始。
func refreshShake(t float32) float32 {
	u := (t - 0.1) / 0.42
	if u < 0 || u > 1 {
		return 0
	}
	switch {
	case u < 0.2:
		return -4 * (u / 0.2)
	case u < 0.4:
		return -4 + 8*((u-0.2)/0.2)
	case u < 0.6:
		return 4 - 7*((u-0.4)/0.2)
	case u < 0.8:
		return -3 + 5*((u-0.6)/0.2)
	}
	return 2 - 2*((u-0.8)/0.2)
}

func minF32(v, limit float32) float32 {
	if v < 0 {
		return 0
	}
	if v > limit {
		return limit
	}
	return v
}

// cubicY 求 cubic-bezier(x1,y1,x2,y2) 在 x 处的 y；y 可超过 1（回弹用）。
func cubicY(x, x1, y1, x2, y2 float32) float32 {
	curve := func(t, c1, c2 float32) float32 {
		u := 1 - t
		return 3*u*u*t*c1 + 3*u*t*t*c2 + t*t*t
	}
	slope := func(t, c1, c2 float32) float32 {
		u := 1 - t
		return 3*u*u*c1 + 6*u*t*(c2-c1) + 3*t*t*(1-c2)
	}
	t := x
	for i := 0; i < 8; i++ {
		d := slope(t, x1, x2)
		if d == 0 {
			break
		}
		t -= (curve(t, x1, x2) - x) / d
		t = clampSpinner(t)
	}
	return curve(t, y1, y2)
}

func clampSpinner(v float32) float32 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

// refreshData 按当前数据源刷新：插件启用时走游戏采集，否则重读本地 JSON。
