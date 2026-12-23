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
			// 深色背景上的绯红液态玻璃：低不透明度保留游戏折射光影，靠顶部镜面高光与红调阴影拉出通透感
			return hudGlassPalette{
				tint:         s.RGBA(92, 24, 42, 0.34),
				clarity:      0.72,
				border:       s.RGBA(255, 152, 170, 0.52),
				topHighlight: s.RGBA(255, 224, 232, 0.62),
				shadow:       s.BoxShadow{X: 0, Y: 10, Blur: 30, Spread: 0, Color: s.RGBA(36, 6, 14, 0.52)},
				grip:         s.RGBA(255, 232, 238, 0.30),
				gripHover:    s.RGBA(255, 255, 255, 0.16),
				iconColor:    s.Hex("#ff8599"),
				mainText:     s.Hex("#fff7f8"),
				subText:      s.RGBA(255, 228, 235, 0.88),
				badgeBG:      s.RGBA(255, 133, 153, 0.20),
				badgeBorder:  s.RGBA(255, 180, 194, 0.34),
				badgeText:    s.Hex("#ffe0e6"),
			}
		}
		return hudGlassPalette{
			tint:         s.RGBA(16, 18, 26, 0.34),
			clarity:      0.78,
			border:       s.RGBA(255, 255, 255, 0.24),
			topHighlight: s.RGBA(255, 255, 255, 0.52),
			shadow:       s.BoxShadow{X: 0, Y: 10, Blur: 28, Spread: 0, Color: s.RGBA(0, 0, 0, 0.44)},
			grip:         s.RGBA(255, 255, 255, 0.28),
			gripHover:    s.RGBA(255, 255, 255, 0.14),
			iconColor:    s.Hex("#ff8599"),
			mainText:     s.Hex("#ffffff"),
			subText:      s.RGBA(245, 245, 247, 0.82),
			badgeBG:      s.RGBA(255, 255, 255, 0.12),
			badgeBorder:  s.RGBA(255, 255, 255, 0.20),
			badgeText:    s.RGBA(255, 255, 255, 0.92),
		}
	}
	if found {
		// 浅色背景上的绯红液态玻璃：通透玫瑰晶质感
		return hudGlassPalette{
			tint:         s.RGBA(255, 230, 238, 0.34),
			clarity:      0.72,
			border:       s.RGBA(224, 92, 118, 0.46),
			topHighlight: s.RGBA(255, 255, 255, 0.88),
			shadow:       s.BoxShadow{X: 0, Y: 10, Blur: 26, Spread: 0, Color: s.RGBA(130, 24, 48, 0.24)},
			grip:         s.RGBA(112, 32, 48, 0.28),
			gripHover:    s.RGBA(189, 53, 75, 0.12),
			iconColor:    s.Hex("#bd354b"),
			mainText:     s.Hex("#260d13"),
			subText:      s.RGBA(104, 28, 44, 0.88),
			badgeBG:      s.RGBA(189, 53, 75, 0.12),
			badgeBorder:  s.RGBA(189, 53, 75, 0.24),
			badgeText:    s.Hex("#9c2237"),
		}
	}
	return hudGlassPalette{
		tint:         s.RGBA(252, 253, 255, 0.24),
		clarity:      0.78,
		border:       s.RGBA(255, 255, 255, 0.68),
		topHighlight: s.RGBA(255, 255, 255, 0.94),
		shadow:       s.BoxShadow{X: 0, Y: 8, Blur: 24, Spread: 0, Color: s.RGBA(15, 23, 42, 0.18)},
		grip:         s.RGBA(29, 29, 31, 0.26),
		gripHover:    s.RGBA(29, 29, 31, 0.09),
		iconColor:    s.Hex("#bd354b"),
		mainText:     s.Hex("#141416"),
		subText:      s.RGBA(29, 29, 31, 0.76),
		badgeBG:      s.RGBA(189, 53, 75, 0.10),
		badgeBorder:  s.RGBA(189, 53, 75, 0.20),
		badgeText:    s.Hex("#a8243b"),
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

	padY, padX := float32(0), float32(14)
	if m.kind == hudKindRadar && m.found {
		padY = 7
	}
	if m.kind == hudKindMessages && len(m.lines) > 0 {
		padY = hudMsgPadY
	}

	pillLeft := float32(hudPillLeft(float64(curW)))
	pillTop := float32(hudPillTop)
	rimInset := curR * 0.62

	ui.Box().Style(
		s.Width(s.Fill), s.Height(s.Fill), s.Position(s.Relative), s.Background(s.Transparent),
	).Children(func() {
		// 外层不裁切，专门承托柔散悬浮投影，让液态玻璃真正浮在游戏画面之上。
		ui.Box().Style(
			s.Position(s.Absolute), s.Left(pillLeft), s.Top(pillTop),
			s.Width(curW), s.Height(curH),
			s.Radius(curR), s.Shadow(pal.shadow),
		).Children(func() {
			ui.Box().Style(
				s.Width(s.Fill), s.Height(s.Fill), s.Position(s.Relative),
				s.Radius(curR), s.Overflow(s.Clip),
			).Children(func() {
				// 底层铺上按像素对齐的实时游戏画面，胶囊向左右对称 Q 弹伸缩时背后画面纹丝不动。
				if hud.backdrop != nil {
					ui.Image(hud.backdrop).Fit(ui.Cover).Style(
						s.Position(s.Absolute),
						s.Left(-pillLeft), s.Top(-pillTop),
						s.Width(bgW), s.Height(bgH),
					)
				}
				ui.Row().Style(
					s.Position(s.Absolute), s.Top(0), s.Left(0), s.Right(0), s.Bottom(0),
					s.Padding(padY, padX, padY, 8), s.Gap(7), s.Align(s.Center),
					s.BorderWidth(1), s.BorderColor(pal.border),
					s.Radius(curR), s.NoWrap(true),
				).Material(glass.Glass{
					Style:   glass.Regular,
					Tint:    pal.tint,
					Clarity: pal.clarity,
				}).Children(func() {
					// 顶部受光镜面高光（Specular Rim），仅保留 1px 细高光，避免纯色色块在玻璃中腰切出断层。
					ui.Box().Style(
						s.Position(s.Absolute), s.Top(0), s.Left(rimInset), s.Right(rimInset),
						s.Height(1), s.Radius(1), s.Background(pal.topHighlight),
					)

					// 最左侧极简拖拽热区：平时低存在感融入灵动岛，悬停显现底色，双击回到顶部正中。
					ui.Row().Label("拖动 HUD").Style(
						s.Width(22), s.Height(22), s.Radius(999),
						s.Align(s.Center), s.Justify(s.Center), s.NoShrink(true),
						s.Hover(s.Background(pal.gripHover)),
					).DragWindow().OnWindowDoubleClick(func() {
						a.resetHUDPosition()
					}).Children(func() {
						ui.Icon(hudGripIcon).Style(s.Width(11), s.Height(11), s.TextColor(pal.grip))
					})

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
							s.Padding(3, 9), s.Radius(999), s.Background(pal.badgeBG),
							s.BorderWidth(0.5), s.BorderColor(pal.badgeBorder),
							s.Opacity(expandAlpha),
							s.Align(s.Center), s.Justify(s.Center), s.NoShrink(true),
						).Children(func() {
							ui.Text(m.badge).Style(s.FontSize(11), s.FontWeight(s.Medium), s.TextColor(pal.badgeText),
								s.MaxLines(1), s.NoWrap(true))
						})
					}
				})
			})
		})
	})
}
