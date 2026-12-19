package app

import (
	"github.com/egoist/mygo/plugins/glass"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// hudSpring 是一个轻量的二阶欠阻尼弹簧积分器，用于驱动灵动岛胶囊的
// 宽、高与圆角产生真实的 Q 弹回弹与果冻微错拍变形。
type hudSpring struct {
	pos       float64
	vel       float64
	target    float64
	stiffness float64
	damping   float64
}

func hudPaletteFor(dark, found bool) hudGlassPalette {
	if dark {
		if found {
			// 与深色主题绯红品牌色（accent #f27b8e / accentSoft #3b242d）保持一致的液态玻璃
			return hudGlassPalette{
				tint:      s.RGBA(59, 30, 40, 0.56),
				border:    s.RGBA(242, 123, 142, 0.56),
				divider:   s.RGBA(255, 224, 232, 0.18),
				grip:      s.RGBA(255, 224, 232, 0.64),
				gripHover: s.RGBA(255, 255, 255, 0.14),
				iconColor: s.Hex("#f27b8e"),
				mainText:  s.Hex("#fff5f7"),
				subText:   s.RGBA(255, 224, 232, 0.84),
				badgeBG:   s.RGBA(242, 123, 142, 0.24),
				badgeText: s.Hex("#ffd4dc"),
			}
		}
		return hudGlassPalette{
			tint:      s.RGBA(14, 16, 22, 0.50),
			border:    s.RGBA(255, 255, 255, 0.18),
			divider:   s.RGBA(255, 255, 255, 0.16),
			grip:      s.RGBA(245, 245, 247, 0.60),
			gripHover: s.RGBA(255, 255, 255, 0.14),
			iconColor: s.Hex("#f27b8e"),
			mainText:  s.Hex("#f5f5f7"),
			subText:   s.RGBA(245, 245, 247, 0.74),
			badgeBG:   s.RGBA(255, 255, 255, 0.14),
			badgeText: s.RGBA(245, 245, 247, 0.88),
		}
	}
	if found {
		// 与浅色主题绯红品牌色（accent #bd354b / accentSoft #fbeaf0）保持一致的液态玻璃
		return hudGlassPalette{
			tint:      s.RGBA(251, 234, 240, 0.58),
			border:    s.RGBA(189, 53, 75, 0.46),
			divider:   s.RGBA(112, 32, 48, 0.18),
			grip:      s.RGBA(112, 32, 48, 0.58),
			gripHover: s.RGBA(189, 53, 75, 0.10),
			iconColor: s.Hex("#bd354b"),
			mainText:  s.Hex("#2b1218"),
			subText:   s.RGBA(112, 32, 48, 0.84),
			badgeBG:   s.RGBA(189, 53, 75, 0.15),
			badgeText: s.Hex("#9c2237"),
		}
	}
	return hudGlassPalette{
		tint:      s.RGBA(250, 252, 255, 0.48),
		border:    s.RGBA(255, 255, 255, 0.48),
		divider:   s.RGBA(29, 29, 31, 0.14),
		grip:      s.RGBA(29, 29, 31, 0.54),
		gripHover: s.RGBA(29, 29, 31, 0.08),
		iconColor: s.Hex("#bd354b"),
		mainText:  s.Hex("#1d1d1f"),
		subText:   s.RGBA(29, 29, 31, 0.68),
		badgeBG:   s.RGBA(189, 53, 75, 0.10),
		badgeText: s.Hex("#bd354b"),
	}
}

func (a *nativeApp) hudView() {
	c := ui.Current()
	c.Root().Style(s.Background(s.Transparent))
	hud := a.hud
	if hud == nil {
		ui.Box()
		return
	}
	if !hud.springInit {
		hud.initSprings(hud.model)
	}
	ui.Dynamic(func() {
		_ = hud.rev.Get()
		if hud.morphSig != nil {
			_ = hud.morphSig.Get()
		}
		dark := a.hudIsDark()
		if th := c.Theme(); th != nil && a.settings.Theme == "" {
			dark = th.Dark
		}
		a.hudPill(dark)
	})
}

func (a *nativeApp) hudPill(dark bool) {
	hud := a.hud
	m := hud.model
	pal := hudPaletteFor(dark, m.kind == hudKindRadar && m.found)

	curW := float32(hud.wSpring.pos)
	curH := float32(hud.hSpring.pos)
	curR := float32(hud.rSpring.pos)
	if curW < 100 {
		curW = hudIdleW
	}
	if curH < 28 {
		curH = hudIdleH
	}
	if curR < 8 {
		curR = curH / 2
	}
	if curR > curH/2 {
		curR = curH / 2
	}

	bgW, bgH := float32(hud.winW), float32(hud.winH)
	if bgW <= 0 || bgH <= 0 {
		bgW, bgH = curW, curH
	}

	expandAlpha := float32((float64(curW) - (hudIdleW + 40)) / 140)
	if expandAlpha < 0 {
		expandAlpha = 0
	} else if expandAlpha > 1 {
		expandAlpha = 1
	}

	padY, padX := float32(0), float32(12)
	if m.kind == hudKindRadar && m.found {
		padY = 7
	}
	if m.kind == hudKindMessages && len(m.lines) > 0 {
		padY = hudMsgPadY
	}

	pillLeft := float32(hudPillLeft(float64(curW)))

	ui.Box().Style(
		s.Width(s.Fill), s.Height(s.Fill), s.Position(s.Relative), s.Background(s.Transparent),
	).Children(func() {
		ui.Box().Style(
			s.Position(s.Absolute), s.Left(pillLeft), s.Top(0),
			s.Width(curW), s.Height(curH),
			s.Radius(curR), s.Overflow(s.Clip),
		).Children(func() {
			// 底层铺上按像素对齐的实时游戏画面，胶囊向左右对称 Q 弹伸缩时背后画面纹丝不动。
			if hud.backdrop != nil {
				ui.Image(hud.backdrop).Fit(ui.Cover).Style(
					s.Position(s.Absolute),
					s.Left(-pillLeft), s.Top(0),
					s.Width(bgW), s.Height(bgH),
				)
			}
			ui.Row().Style(
				s.Position(s.Absolute), s.Top(0), s.Left(0), s.Right(0), s.Bottom(0),
				s.Padding(padY, padX, padY, 6), s.Gap(8), s.Align(s.Center),
				s.BorderWidth(0.5), s.BorderColor(pal.border),
				s.Radius(curR), s.NoWrap(true),
			).Material(glass.Glass{
				Style:   glass.Regular,
				Tint:    pal.tint,
				Clarity: 0.45,
			}).Children(func() {
				// 最左侧拖拽把手：按住即可拖动 HUD，双击一键回到游戏画面顶部正中。
				ui.Row().Label("拖动 HUD").Style(
					s.Width(24), s.Height(24), s.Radius(6),
					s.Align(s.Center), s.Justify(s.Center), s.NoShrink(true),
					s.Hover(s.Background(pal.gripHover)),
				).DragWindow().OnWindowDoubleClick(func() {
					a.resetHUDPosition()
				}).Children(func() {
					ui.Icon(hudGripIcon).Style(s.Width(13), s.Height(13), s.TextColor(pal.grip))
				})
				ui.Box().Style(s.Width(1), s.Height(14), s.Background(pal.divider), s.NoShrink(true))

				if m.kind == hudKindMessages && len(m.lines) > 0 {
					ui.Icon(hudMessageIcon).Style(s.Width(14), s.Height(14), s.TextColor(pal.iconColor), s.NoShrink(true))
					ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(1)).Children(func() {
						for i, line := range m.lines {
							if i == 0 {
								ui.Text(line).Style(s.FontSize(12.5), s.FontWeight(s.Bold), s.TextColor(pal.mainText),
									s.MaxLines(1), s.NoWrap(true), s.Ellipsis("…"))
							} else {
								ui.Text(line).Style(s.FontSize(11), s.TextColor(pal.subText),
									s.MaxLines(1), s.NoWrap(true), s.Ellipsis("…"))
							}
						}
					})
				} else if m.found {
					ui.Icon(heroDiamondSolid).Style(s.Width(14), s.Height(14), s.TextColor(pal.iconColor), s.NoShrink(true))
					ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(1)).Children(func() {
						ui.Text(m.main).Style(s.FontSize(13), s.FontWeight(s.Bold), s.TextColor(pal.mainText),
							s.MaxLines(1), s.NoWrap(true))
						if m.sub != "" {
							ui.Text(m.sub).Style(s.FontSize(10.5), s.TextColor(pal.subText), s.Opacity(expandAlpha),
								s.MaxLines(1), s.NoWrap(true))
						}
					})
				} else {
					icon := heroDiamondOutline
					if m.kind == hudKindMessages {
						icon = hudMessageIcon
					}
					ui.Icon(icon).Style(s.Width(13), s.Height(13), s.TextColor(pal.iconColor), s.NoShrink(true))
					ui.Text(m.main).Style(s.Grow(1), s.MinWidth(0), s.FontSize(13), s.FontWeight(s.Medium),
						s.TextColor(pal.mainText), s.MaxLines(1), s.NoWrap(true))
				}

				if m.kind == hudKindRadar && m.badge != "" && expandAlpha > 0.05 {
					ui.Row().Style(
						s.Padding(3, 9), s.Radius(999), s.Background(pal.badgeBG), s.Opacity(expandAlpha),
						s.Align(s.Center), s.Justify(s.Center), s.NoShrink(true),
					).Children(func() {
						ui.Text(m.badge).Style(s.FontSize(11), s.FontWeight(s.Medium), s.TextColor(pal.badgeText),
							s.MaxLines(1), s.NoWrap(true))
					})
				}
			})
		})
	})
}
