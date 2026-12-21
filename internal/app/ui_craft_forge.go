package app

import (
	"fmt"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const forgePoolCardHeight = 112

// playForgeDetailSlide 驱动锻造工作台二级导航的水平推入/返回动画：
// dir > 0 表示点装备钻入详情（从右侧轻滑入），dir < 0 表示返回总览（从左侧轻滑回），dir == 0 原地淡入。
func (a *nativeApp) playForgeDetailSlide(dir int) {
	if a.craft.forgeDetailSlide == nil {
		a.craft.forgeDetailSlide = ui.NewAnimated(1, ui.Animation{
			Duration: 220 * time.Millisecond,
			Ease:     ui.CubicBezier(.22, 1, .36, 1),
		})
	}
	a.craft.forgeDetailDir = dir
	a.craft.forgeDetailSlide.Jump(0)
	a.craft.forgeDetailSlide.Play([]ui.Keyframe{
		{At: 0, Value: 0},
		{At: 220 * time.Millisecond, Value: 1, Ease: ui.CubicBezier(.22, 1, .36, 1)},
	})
}

func (a *nativeApp) resetForgeDetailSlide() {
	a.craft.forgeDetailDir = 0
	if a.craft.forgeDetailSlide != nil {
		a.craft.forgeDetailSlide.Jump(1)
	}
}

func (a *nativeApp) forgeDetailSlideStyle() s.Attr {
	return s.Dynamic(func() s.Attr {
		if a.craft.forgeDetailSlide == nil {
			return s.Opacity(1)
		}
		out := 1 - a.craft.forgeDetailSlide.Get()
		if out <= 0 {
			return s.Of()
		}
		dx := float32(a.craft.forgeDetailDir) * 20 * out
		return s.Of(
			s.Translate(dx, 0),
			s.Opacity(1-0.55*out),
		)
	})
}

type forgeTheme struct {
	boardBg            s.Color
	boardBorder        s.Color
	trayBg             s.Color
	trayBorder         s.Color
	cardArtBg          s.Color
	cardArtSelectedBg  s.Color
	cardNameBg         s.Color
	cardSelectedBorder s.Color
	cardSelectedGlow   s.Color
	romanBg            s.Color
	romanBorder        s.Color
	romanText          s.Color
	trackBg            s.Color
	trackBorder        s.Color
	trackDot           s.Color
	trackText          s.Color
	matBg              s.Color
	matBorder          s.Color
	swapBg             s.Color
	swapBorder         s.Color
	swapText           s.Color
	footerBg           s.Color
	footerSubText      s.Color
	footerText         s.Color
}

// forgeColors 严格跟随当前全局调色板 a.pal（浅色/深色自动一致），
// 不再引入偏黄羊皮纸色，保持与工具箱冷灰白/深炭 + 绯红主题色浑然一体。
func (a *nativeApp) forgeColors() forgeTheme {
	glow := s.RGBA(189, 53, 75, 0.14)
	if a.dark {
		glow = s.RGBA(242, 123, 142, 0.18)
	}
	return forgeTheme{
		boardBg:            a.pal.paper,
		boardBorder:        a.pal.line,
		trayBg:             a.pal.surface,
		trayBorder:         mixColor(a.pal.line, a.pal.surface, 0.45),
		cardArtBg:          a.pal.surface,
		cardArtSelectedBg:  mixColor(a.pal.accentSoft, a.pal.surface, 0.55),
		cardNameBg:         a.pal.paper,
		cardSelectedBorder: a.pal.accent,
		cardSelectedGlow:   glow,
		romanBg:            a.pal.paper,
		romanBorder:        a.pal.line,
		romanText:          a.pal.muted,
		trackBg:            a.pal.surface,
		trackBorder:        a.pal.line,
		trackDot:           mixColor(a.pal.muted, a.pal.line, 0.32),
		trackText:          a.pal.muted,
		matBg:              a.pal.surface,
		matBorder:          a.pal.line,
		swapBg:             a.pal.paper,
		swapBorder:         a.pal.accent,
		swapText:           a.pal.accent,
		footerBg:           a.pal.accentFill,
		footerSubText:      s.RGBA(255, 255, 255, 0.78),
		footerText:         s.RGB(255, 255, 255),
	}
}

// forgeRarityPalette 返回装备品质对应的描边色与浅底色，对齐游戏里金/紫/蓝品质框。
func forgeRarityPalette(rarity int) (s.Color, s.Color) {
	switch rarity {
	case 4:
		return s.RGB(214, 164, 52), s.RGBA(232, 186, 74, 0.22)
	case 3:
		return s.RGB(148, 102, 206), s.RGBA(158, 114, 214, 0.18)
	case 2:
		return s.RGB(74, 134, 204), s.RGBA(82, 146, 216, 0.16)
	default:
		return s.RGB(136, 136, 136), s.RGBA(136, 136, 136, 0.14)
	}
}

func (a *nativeApp) forgeRarityFrame(path string, size float32, rarity int, fallback string) ui.Element {
	border, bg := forgeRarityPalette(rarity)
	return ui.Box().Style(
		s.Width(size), s.Height(size), s.Padding(3), s.Radius(10), s.NoShrink(true),
		s.Background(bg), s.BorderWidth(2), s.BorderColor(border),
		s.Align(s.Center), s.Justify(s.Center),
	).Children(func() {
		a.image(nativeDataImagePath(path), size-10, size-10, fallback)
	})
}

// forgeRarityCircle 是游戏同款的圆形品质装备头像框。
func (a *nativeApp) forgeRarityCircle(path string, size float32, rarity int, fallback string, highlight bool) ui.Element {
	border, bg := forgeRarityPalette(rarity)
	borderWidth := float32(2)
	if highlight {
		border = a.pal.accent
		borderWidth = 2.5
	}
	attrs := []s.Attr{
		s.Width(size), s.Height(size), s.Radius(999), s.NoShrink(true),
		s.Background(bg), s.BorderWidth(borderWidth), s.BorderColor(border),
		s.Align(s.Center), s.Justify(s.Center), s.Overflow(s.Clip),
	}
	if highlight {
		attrs = append(attrs, s.Shadow(s.BoxShadow{Y: 2, Blur: 10, Color: s.RGBA(189, 53, 75, 0.28)}))
	}
	return ui.Box().Style(attrs...).Children(func() {
		iconSize := size - 10
		if iconSize < 20 {
			iconSize = size - 4
		}
		a.image(nativeDataImagePath(path), iconSize, iconSize, fallback)
	})
}

// forgeHeroSizes 返回套装组合图的三件固定渲染尺寸（主件、右下副件、左下副件），
// 与开屏预热共用，避免浮点尺寸漂移导致缩略图缓存未命中。
func forgeHeroSizes(width, height float32) (mainSize, subRightSize, subLeftSize float32) {
	switch {
	case height >= 100:
		return 88, 52, 48
	case height >= 80:
		return 68, 40, 38
	default:
		return 48, 28, 26
	}
}

// forgeTargetHeroArt 把培养目标里的上衣、裤子/靴子、饰品错落叠放，
// 还原游戏里左侧目标卡与右上角背景插画的“整套装备组合”视觉。
func (a *nativeApp) forgeTargetHeroArt(pool *nativeForgePool, width, height float32) {
	mainItem, subRight, subLeft := forgeHeroItems(pool)
	ui.Box().Style(s.Width(width), s.Height(height), s.Position(s.Relative), s.NoShrink(true)).Children(func() {
		if mainItem == nil {
			ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
				ui.Text(nativeInitial(pool.Name)).Style(s.FontSize(22), s.FontWeight(s.Bold), s.TextColor(a.pal.muted))
			})
			return
		}
		mainSize, subRightSize, subLeftSize := forgeHeroSizes(width, height)
		mainLeft := (width - mainSize) / 2
		mainTop := (height-mainSize)/2 - height*0.06
		if mainTop < 2 {
			mainTop = 2
		}
		ui.Box().Style(s.Position(s.Absolute), s.Left(mainLeft), s.Top(mainTop)).Children(func() {
			a.image(nativeDataImagePath(mainItem.Image), mainSize, mainSize, nativeInitial(mainItem.Name))
		})
		if subLeft != nil {
			ui.Box().Style(s.Position(s.Absolute), s.Left(width*0.06), s.Bottom(2)).Children(func() {
				a.image(nativeDataImagePath(subLeft.Image), subLeftSize, subLeftSize, nativeInitial(subLeft.Name))
			})
		}
		if subRight != nil {
			ui.Box().Style(s.Position(s.Absolute), s.Right(width*0.04), s.Bottom(0)).Children(func() {
				a.image(nativeDataImagePath(subRight.Image), subRightSize, subRightSize, nativeInitial(subRight.Name))
			})
		}
	})
}

func (a *nativeApp) forgeDifficultyBadge(difficulty int, large bool) {
	fontSize := float32(10.5)
	padX := float32(6)
	if large {
		fontSize = 13
		padX = 8
	}
	ui.Text(forgeRoman(difficulty)).Style(
		s.FontSize(fontSize), s.FontWeight(s.Bold), s.TextColor(a.pal.accent),
		s.Background(a.pal.accentSoft), s.Padding(1, padX), s.Radius(6), s.NoWrap(true),
	)
}

// forgePoolRarityLine 用品质色直接标出池内金/紫/蓝装概率，卡片上一眼能看出是什么品质。
func (a *nativeApp) forgePoolRarityLine(pool *nativeForgePool, fontSize float32) {
	ui.Row().Style(s.Align(s.Center), s.Gap(6), s.Overflow(s.ClipX)).Children(func() {
		for _, rarity := range []int{4, 3, 2} {
			p, ok := pool.RarityRates[fmt.Sprint(rarity)]
			if !ok || p <= 0 {
				continue
			}
			color, _ := forgeRarityPalette(rarity)
			label := fmt.Sprintf("%s %.0f%%", forgeRarityName(rarity), p)
			if p != float64(int(p)) {
				label = fmt.Sprintf("%s %.2f%%", forgeRarityName(rarity), p)
			}
			ui.Text(label).Style(s.FontSize(fontSize), s.FontWeight(s.Bold), s.TextColor(color), s.NoWrap(true))
		}
	})
}

func (a *nativeApp) forgeBackButton(label string, action func()) {
	b := motionButton().Label("forge-back").Style(
		s.Padding(3, 10), s.Radius(999), s.Background(a.pal.surface),
		s.BorderWidth(1), s.BorderColor(a.pal.line), s.NoShrink(true),
		s.Hover(s.BorderColor(a.pal.accent)),
	)
	b = b.Children(func() {
		ui.Text("← "+label).Style(s.FontSize(11.5), s.TextColor(a.pal.muted), s.NoWrap(true))
	})
	b.OnClick(action)
}

// forgeWorkshopView 是「锻造铺」卡片模式下的专属游戏风双栏工作台：
// 左侧按培养目标聚合为 2 列竖版大卡，右侧直接展开宽幅「装备制作」面板。
func (a *nativeApp) forgeWorkshopView(items []*nativeCraftItem, avail, detailMaxHeight float32, stacked bool) {
	groups := a.forgeGroupTargets(items)
	if len(groups) == 0 {
		a.craftEmptyNotice("没有匹配的锻造目标，换个品阶或关键词。")
		return
	}

	// 确保当前有一个可见的锻造目标被选中：点进锻造铺即自动呈现右侧工作台。
	var activeItem *nativeCraftItem
	var activePool *nativeForgePool
	for _, it := range items {
		if it.ID == a.craft.selected {
			if pool := a.forgePoolByCraftID[it.ID]; pool != nil {
				activeItem = it
				activePool = pool
				break
			}
		}
	}
	if activeItem == nil {
		activeItem = groups[0].DefaultItem
		activePool = groups[0].DefaultPool
		a.craft.selected = activeItem.ID
		a.craft.forgeItemID = ""
	}

	ft := a.forgeColors()
	leftWidth := avail * 0.35
	if leftWidth < 300 {
		leftWidth = 300
	}
	if leftWidth > 392 {
		leftWidth = 392
	}
	const gap = float32(16)
	rightWidth := avail - leftWidth - gap
	if stacked {
		leftWidth = avail
		rightWidth = avail
	}

	renderTargets := func() {
		cols := 2
		if stacked && avail >= 640 {
			cols = 4
		} else if stacked && avail >= 480 {
			cols = 3
		}
		const cardGap = float32(10)
		innerWidth := leftWidth - 28 // 左右各 14px 内边距
		if innerWidth < 200 {
			innerWidth = 200
		}
		cardWidth := (innerWidth - float32(cols-1)*cardGap) / float32(cols)

		ui.Column().Style(
			s.Width(leftWidth), s.NoShrink(true),
			s.Background(ft.boardBg), s.BorderWidth(1), s.BorderColor(ft.boardBorder),
			s.Radius(16), s.Padding(14), s.Gap(12),
		).Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween)).Children(func() {
				ui.Row().Style(s.Align(s.Baseline), s.Gap(8)).Children(func() {
					ui.Text("培养目标").Style(s.FontSize(15), s.FontWeight(s.Bold), s.TextColor(a.pal.ink))
					ui.Text(fmt.Sprintf("%d 套", len(groups))).Style(s.FontSize(11.5), s.TextColor(a.pal.muted))
				})
				ui.Text("点击切换").Style(s.FontSize(11), s.TextColor(a.pal.muted))
			})
			ui.Column().Style(s.Width(s.Fill), s.Gap(cardGap)).Children(func() {
				for start := 0; start < len(groups); start += cols {
					begin := start
					ui.Row().Style(s.Width(s.Fill), s.Gap(cardGap)).Children(func() {
						for i := begin; i < begin+cols && i < len(groups); i++ {
							a.forgeTargetCard(groups[i], activePool, cardWidth, ft)
						}
					})
				}
			})
		})
	}

	renderRight := func() {
		a.forgeWorkshopPanel(activeItem, activePool, items, rightWidth, detailMaxHeight, stacked)
	}

	if stacked {
		ui.Column().Style(s.Width(s.Fill), s.Gap(gap)).Children(func() {
			renderTargets()
			renderRight()
		})
	} else {
		ui.Row().Style(s.Width(s.Fill), s.Gap(gap), s.Align(s.Start)).Children(func() {
			renderTargets()
			renderRight()
		})
	}
}

// forgeTargetCard 是左侧「培养目标」的竖版卡片：左上角罗马数字 + 套装组合大图 + 底部铭牌，
// 完全跟随全局主题配色（surface + paper + accent）。
func (a *nativeApp) forgeTargetCard(group forgeTargetGroup, activePool *nativeForgePool, width float32, ft forgeTheme) {
	selected := activePool != nil && activePool.Name == group.Name
	displayPool := group.DefaultPool
	if selected {
		displayPool = activePool
	}

	borderColor := ft.boardBorder
	borderWidth := float32(1)
	artBg := ft.cardArtBg
	if selected {
		borderColor = ft.cardSelectedBorder
		borderWidth = 1.5
		artBg = ft.cardArtSelectedBg
	}
	cardAttrs := []s.Attr{
		ui.Animate(cardHoverMotion),
		s.Width(width), s.Height(158), s.Radius(12), s.Overflow(s.Clip),
		s.Background(artBg), s.BorderWidth(borderWidth), s.BorderColor(borderColor),
		s.Padding(0), s.Align(s.Stretch), s.Justify(s.Start),
		s.Pressed(s.Scale(0.985)),
	}
	if selected {
		cardAttrs = append(cardAttrs, s.Translate(0, -1), s.Shadow(s.BoxShadow{Y: 4, Blur: 14, Color: ft.cardSelectedGlow}))
	} else {
		cardAttrs = append(cardAttrs, s.Hover(s.BorderColor(mixColor(a.pal.muted, a.pal.line, 0.35)), s.Shadow(s.BoxShadow{Y: 4, Blur: 14, Color: s.RGBA(22, 22, 31, 0.08)})))
	}

	romanBg := ft.romanBg
	romanBorder := ft.romanBorder
	romanText := ft.romanText
	if selected {
		romanBg = a.pal.accentSoft
		romanBorder = a.pal.accent
		romanText = a.pal.accent
	}

	b := ui.ButtonBase().Key("forge-target:" + group.Name).Label(group.Name).Style(cardAttrs...).Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
			// 上半部：主题柔底 + 左上角罗马数字 + 套装组合图
			ui.Box().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0), s.Position(s.Relative), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
				a.forgeTargetHeroArt(displayPool, width-12, 114)
				// 左上角难度徽章
				ui.Text(forgeRoman(displayPool.Difficulty)).Style(
					s.Position(s.Absolute), s.Top(6), s.Left(6),
					s.FontSize(11), s.FontWeight(s.Bold), s.TextColor(romanText),
					s.Background(romanBg), s.BorderWidth(1), s.BorderColor(romanBorder),
					s.Padding(1, 6), s.Radius(6), s.NoWrap(true),
				)
				// 如果包含多个难度，右上角给极简档位范围提示
				if len(group.Pools) > 1 {
					rangeText := forgeRoman(group.Pools[0].Difficulty) + "–" + forgeRoman(group.Pools[len(group.Pools)-1].Difficulty)
					ui.Text(rangeText).Style(
						s.Position(s.Absolute), s.Top(7), s.Right(7),
						s.FontSize(9.5), s.TextColor(a.pal.muted), s.NoWrap(true),
					)
				}
			})
			// 底部铭牌
			nameColor := a.pal.ink
			if selected {
				nameColor = a.pal.accent
			}
			ui.Box().Style(
				s.Width(s.Fill), s.Height(34), s.NoShrink(true),
				s.Background(ft.cardNameBg), s.BorderColor(ft.boardBorder), s.BorderWidth(1, 0, 0, 0),
				s.Align(s.Center), s.Justify(s.Center), s.Padding(0, 6),
			).Children(func() {
				ui.Text(group.Name).Style(s.FontSize(13), s.FontWeight(s.Bold), s.TextColor(nameColor), s.NoWrap(true), s.Ellipsis(group.Name))
			})
		})
	})
	b.Tooltip(fmt.Sprintf("%s · %s · %d 件掉落", group.Name, forgePoolRarityText(displayPool), len(displayPool.Items)))
	b.OnClick(func() {
		if selected && a.craft.forgeItemID == "" {
			return
		}
		a.craft.selected = group.DefaultItem.ID
		a.craft.forgeItemID = ""
		a.craft.detailOpen.Set(true)
		a.resetForgeDetailSlide()
		a.playPanelEnter()
		a.invalidate()
	})
}

// forgeWorkshopPanel 是右侧宽幅「装备制作」工作台面板。
func (a *nativeApp) forgeWorkshopPanel(item *nativeCraftItem, pool *nativeForgePool, items []*nativeCraftItem, width, maxHeight float32, stacked bool) {
	ui.Shortcut(0, ui.KeyEscape, func() {
		if a.page.Peek() == nativePageCraft && a.craft.forgeItemID != "" && !a.settingsOpen.Peek() {
			a.craft.forgeItemID = ""
			a.playForgeDetailSlide(-1)
			a.invalidate()
		}
	})

	ft := a.forgeColors()
	var forgeItem *nativeForgeItem
	if pool != nil && a.craft.forgeItemID != "" {
		fi := a.forgeItemByID[a.craft.forgeItemID]
		if fi != nil && forgePoolItemByID(pool, a.craft.forgeItemID) != nil {
			forgeItem = fi
		}
	}

	panelAttrs := []s.Attr{
		s.Width(width),
		s.Background(ft.boardBg),
		s.BorderWidth(1),
		s.BorderColor(ft.boardBorder),
		s.Radius(16),
		s.Overflow(s.Clip),
		a.panelEnterStyle(),
	}
	if !stacked {
		panelAttrs = append(panelAttrs, s.MaxHeight(maxHeight), s.Position(s.Sticky), s.Top(12))
	}

	detailKey := "forge-workshop:" + item.ID
	if forgeItem != nil {
		detailKey += ":item:" + forgeItem.ID
	}

	ui.Column().Style(panelAttrs...).Label("craft-detail-panel").Children(func() {
		if forgeItem != nil {
			ui.Row().Style(s.Width(s.Fill), s.Padding(12, 18), s.Align(s.Center), s.Gap(8), s.BorderColor(ft.boardBorder), s.BorderWidth(0, 0, 1, 0)).Children(func() {
				ui.Text("装备详情").Style(s.FontSize(12.5), s.FontWeight(s.Bold), s.TextColor(a.pal.muted))
				ui.Box().Style(s.Grow(1))
				a.forgeBackButton("返回 "+pool.Name, func() {
					a.craft.forgeItemID = ""
					a.playForgeDetailSlide(-1)
					a.invalidate()
				})
			})
		}

		body := func() {
			if forgeItem != nil {
				a.forgeDetailBody(item, forgeItem, pool, items)
				return
			}
			a.forgePoolDetailContent(item, pool, items, width, true)
		}

		if stacked {
			body()
		} else {
			ui.ScrollView().TrackScroll(a.scrollState(detailKey)).Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0)).Children(body)
		}
	})
}

// forgePoolCard 是「全部设施」视图里的锻造铺紧凑卡片，保留风格一致。
func (a *nativeApp) forgePoolCard(item *nativeCraftItem, pool *nativeForgePool, width float32) {
	selected := a.craft.selected == item.ID
	border := a.pal.line
	background := a.pal.paper
	if selected {
		border = a.pal.accent
		background = a.pal.accentSoft
	}
	info := a.craftInfo(item)
	time := a.craftTimeInfo(item)
	cardAttrs := []s.Attr{
		ui.Animate(cardHoverMotion),
		s.Width(width), s.Height(forgePoolCardHeight), s.Radius(12), s.Background(background),
		s.BorderWidth(1), s.BorderColor(border), s.Padding(12),
		s.Align(s.Stretch), s.Justify(s.Start),
		s.Pressed(s.Scale(0.985)),
	}
	if selected {
		cardAttrs = append(cardAttrs, s.Translate(0, -1), s.Shadow(s.BoxShadow{Y: 4, Blur: 14, Color: s.RGBA(189, 53, 75, 0.14)}))
	} else {
		cardAttrs = append(cardAttrs, s.Hover(s.BorderColor(mixColor(a.pal.muted, a.pal.line, 0.35)), s.Shadow(s.BoxShadow{Y: 4, Blur: 14, Color: s.RGBA(22, 22, 31, 0.08)})))
	}
	preview := forgePreviewPoolItem(pool)
	image, rarity, fallback := "", 0, nativeInitial(pool.Name)
	if preview != nil {
		image, rarity, fallback = preview.Image, preview.Rarity, nativeInitial(preview.Name)
	}
	b := ui.ButtonBase().Style(cardAttrs...).Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Justify(s.SpaceBetween)).Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(10)).Children(func() {
				a.forgeRarityCircle(image, 42, rarity, fallback, false)
				ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
					ui.Row().Style(s.Align(s.Center), s.Gap(5), s.MinWidth(0)).Children(func() {
						a.forgeDifficultyBadge(pool.Difficulty, false)
						ui.Text(pool.Name).Style(s.FontSize(13.5), s.FontWeight(s.Bold), s.Ellipsis(pool.Name))
					})
					sub := fmt.Sprintf("锻造铺 · %d 件掉落", len(pool.Items))
					ui.Text(sub).Style(s.FontSize(11), s.TextColor(a.pal.muted), s.NoWrap(true), s.Ellipsis(sub))
					a.forgePoolRarityLine(pool, 10.5)
				})
			})
			ui.Box().Style(s.Width(s.Fill), s.Position(s.Relative)).Children(func() {
				a.craftStatePill(info)
				stats := craftFootText(info, time.Current)
				ui.Text(stats).Style(s.FontSize(11.5), s.TextColor(a.pal.muted), s.NoWrap(true), s.Position(s.Absolute), s.Right(0), s.Top(0))
			})
		})
	})
	b.OnClick(func() {
		changed := a.craft.selected != item.ID || !a.craft.detailOpen.Get()
		a.craft.selected = item.ID
		a.craft.forgeItemID = ""
		a.craft.detailOpen.Set(true)
		if changed {
			a.playPanelEnter()
		}
		a.invalidate()
	})
	if a.craft.revealID == item.ID {
		a.craft.revealID = ""
		b.ScrollIntoView(ui.ScrollIntoViewOptions{Align: s.Center, Animation: &ui.Smooth})
	}
}

func (a *nativeApp) forgePoolTableRow(item *nativeCraftItem, pool *nativeForgePool, nameWidth, facilityWidth, roundsWidth, durationWidth, priceWidth float32, last bool) {
	selected := a.craft.selected == item.ID
	background := a.pal.paper
	if selected {
		background = mixColor(a.pal.accentSoft, a.pal.paper, 0.7)
	}
	info := a.craftInfo(item)
	time := a.craftTimeInfo(item)
	rowAttrs := []s.Attr{s.Width(s.Fill), s.Padding(0), s.Background(background), s.BorderColor(a.pal.line), s.Align(s.Stretch), s.Justify(s.Start), s.BorderWidth(0, 0, borderBottom(last), 0)}
	if !selected {
		rowAttrs = append(rowAttrs, s.Hover(s.Background(mixColor(a.pal.accentSoft, a.pal.paper, 0.55))))
	}
	preview := forgePreviewPoolItem(pool)
	image, rarity, fallback := "", 0, nativeInitial(pool.Name)
	if preview != nil {
		image, rarity, fallback = preview.Image, preview.Rarity, nativeInitial(preview.Name)
	}
	b := ui.ButtonBase().Style(rowAttrs...).Children(func() {
		ui.Box().Style(s.Width(nameWidth), s.Padding(11, 14), s.Overflow(s.Clip)).Children(func() {
			ui.Row().Style(s.Gap(9), s.Align(s.Center)).Children(func() {
				a.forgeRarityCircle(image, 28, rarity, fallback, false)
				ui.Column().Style(s.MinWidth(0), s.Gap(2)).Children(func() {
					titleColor := a.pal.ink
					if selected {
						titleColor = a.pal.accent
					}
					ui.Row().Style(s.Align(s.Center), s.Gap(5), s.MinWidth(0)).Children(func() {
						a.forgeDifficultyBadge(pool.Difficulty, false)
						ui.Text(pool.Name).Style(s.FontSize(13), s.FontWeight(s.Bold), s.TextColor(titleColor), s.Ellipsis(pool.Name))
					})
					sub := fmt.Sprintf("%s · %d 件掉落", forgePoolRarityText(pool), len(pool.Items))
					ui.Text(sub).Style(s.FontSize(11), s.TextColor(a.pal.muted), s.NoWrap(true), s.Ellipsis(sub))
				})
			})
		})
		ui.Box().Style(s.Width(facilityWidth), s.Padding(11, 14)).Children(func() {
			ui.Text("锻造铺").Style(s.FontSize(12.5), s.TextColor(a.pal.muted), s.NoWrap(true))
		})
		ui.Box().Style(s.Width(roundsWidth), s.Padding(11, 14)).Children(func() {
			attrs := []s.Attr{s.FontSize(13), s.TextAlign(s.End), s.NoWrap(true)}
			if info.HasInfo && info.Rounds == 0 {
				attrs = append(attrs, s.TextColor(a.pal.accent))
			}
			ui.Text(craftRoundsText(info)).Style(attrs...)
		})
		ui.Box().Style(s.Width(durationWidth), s.Padding(11, 14)).Children(func() {
			el := ui.Text(fmtDuration(time.Current)).Style(s.FontSize(13), s.TextAlign(s.End), s.NoWrap(true))
			if time.Base > 0 {
				el.Tooltip("初始 " + fmtDuration(time.Base))
			}
		})
		ui.Box().Style(s.Width(priceWidth), s.Padding(11, 14)).Children(func() {
			ui.Text("—").Style(s.FontSize(13), s.TextColor(a.pal.muted), s.TextAlign(s.End), s.NoWrap(true))
		})
	})
	b.OnClick(func() {
		changed := a.craft.selected != item.ID || !a.craft.detailOpen.Get()
		a.craft.selected = item.ID
		a.craft.forgeItemID = ""
		a.craft.detailOpen.Set(true)
		if changed {
			a.playPanelEnter()
		}
		a.invalidate()
	})
	if a.craft.revealID == item.ID {
		a.craft.revealID = ""
		b.ScrollIntoView(ui.ScrollIntoViewOptions{Align: s.Center, Animation: &ui.Smooth})
	}
}

// forgePoolDetailBody 供通用右侧详情抽屉（全部设施 / 列表模式）复用游戏风锻造详情。
func (a *nativeApp) forgePoolDetailBody(item *nativeCraftItem, pool *nativeForgePool, items []*nativeCraftItem) {
	a.forgePoolDetailContent(item, pool, items, craftDetailMax, false)
}

// forgePoolDetailContent 渲染游戏同款「装备制作」详情：
// 顶部标题与套装插画 + 罗马数字难度进度条 + 圆形品质掉落网格 + 横向圆形材料槽 + 底部生产信息栏。
func (a *nativeApp) forgePoolDetailContent(item *nativeCraftItem, pool *nativeForgePool, items []*nativeCraftItem, panelWidth float32, workshop bool) {
	padX := float32(18)
	padY := float32(16)
	gap := float32(16)
	if workshop {
		padX = 24
		padY = 20
		gap = 18
	}
	ui.Column().Style(s.Width(s.Fill), s.NoShrink(true), s.Padding(padY, padX, padY, padX), s.Gap(gap), a.forgeDetailSlideStyle()).Children(func() {
		a.forgePoolHeroHeader(pool, workshop)
		a.forgePoolDifficultyBar(pool, workshop)
		a.forgePoolDrops(pool, items, panelWidth-padX*2, workshop)
		a.forgeDetailRecipe(pool, items, workshop)
		a.forgePoolFooterBar(item, pool, workshop)
	})
}

func (a *nativeApp) forgePoolHeroHeader(pool *nativeForgePool, workshop bool) {
	ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(12)).Children(func() {
		ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(4)).Children(func() {
			ui.Text("装备制作").Style(s.FontSize(12), s.FontWeight(s.Bold), s.TextColor(a.pal.muted), s.NoWrap(true))
			titleSize := float32(22)
			if workshop {
				titleSize = 26
			}
			ui.Text(pool.Name).Style(s.FontSize(titleSize), s.FontWeight(s.Bold), s.LineHeight(1.2), s.TextColor(a.pal.ink), s.Ellipsis(pool.Name))
			ui.Row().Style(s.Align(s.Center), s.Gap(8), s.Margin(2, 0, 0, 0), s.Wrap(true)).Children(func() {
				a.forgePoolRarityLine(pool, 11.5)
				ui.Text("·").Style(s.FontSize(11), s.TextColor(a.pal.muted))
				ui.Text(fmt.Sprintf("%d 件掉落", len(pool.Items))).Style(s.FontSize(11.5), s.TextColor(a.pal.muted), s.NoWrap(true))
			})
		})
		if workshop {
			a.forgeTargetHeroArt(pool, 108, 86)
		} else {
			a.forgeTargetHeroArt(pool, 74, 62)
		}
	})
}

// forgePoolDifficultyBar 还原游戏里的 `I ····· II ····· III ····· IV` 横向胶囊进度条，
// 并复用全站统一的 selectionPill 弹簧滑动切换动画。
func (a *nativeApp) forgePoolDifficultyBar(pool *nativeForgePool, workshop bool) {
	siblings := forgePoolsByName(a.forging, pool.Name)
	if len(siblings) == 0 {
		return
	}
	ft := a.forgeColors()
	trackWidth := float32(280)
	if workshop {
		trackWidth = 360
	}
	if len(siblings) == 1 {
		trackWidth = 96
	} else if len(siblings) == 2 {
		trackWidth = 200
	} else if len(siblings) == 3 {
		trackWidth = 280
	}
	// 与 homeSegmentedPick 同款稳定 Match Key：同目标内切换难度时选中圆环丝滑滑动。
	pillMatchKey := "forge-diff:" + pool.Name
	ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.Start)).Children(func() {
		ui.Box().Style(
			s.Width(trackWidth), s.Height(38), s.Radius(999),
			s.Background(ft.trackBg), s.BorderWidth(1), s.BorderColor(ft.trackBorder),
			s.Padding(0, 5),
			s.Align(s.Center), s.Justify(s.Center),
		).Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween)).Children(func() {
				for idx, sibling := range siblings {
					sib := sibling
					active := sib.ID == pool.ID
					if idx > 0 {
						ui.Row().Style(s.Grow(1), s.Align(s.Center), s.Justify(s.Center), s.Gap(5)).Children(func() {
							dots := 5
							if !workshop {
								dots = 3
							}
							for d := 0; d < dots; d++ {
								ui.Box().Style(s.Width(3), s.Height(3), s.Radius(999), s.Background(ft.trackDot))
							}
						})
					}
					nodeAttrs := []s.Attr{
						s.Width(38), s.Height(28), s.Radius(999), s.NoShrink(true),
						s.Align(s.Center), s.Justify(s.Center),
						s.Background(s.Transparent), s.Position(s.Relative),
					}
					textColor := ft.trackText
					if active {
						textColor = a.pal.accent
						nodeAttrs = append(nodeAttrs, s.ZIndex(2))
					} else {
						nodeAttrs = append(nodeAttrs, s.Hover(s.Background(a.pal.paper), s.TextColor(a.pal.ink)))
					}
					roman := forgeRoman(sib.Difficulty)
					btn := motionButton().Key("forge-diff-node:" + roman).Label("forge-diff-" + roman).Style(nodeAttrs...).Children(func() {
						if active {
							a.selectionPill(pillMatchKey, 999, a.pal.accentSoft, selectionPillMotion,
								s.BorderWidth(1.5), s.BorderColor(a.pal.accent),
								s.Shadow(pillIndicatorShadow)).Key("pill")
						}
						textAttrs := []s.Attr{s.Position(s.Relative), s.ZIndex(1), s.FontSize(13), s.TextColor(textColor), s.NoWrap(true)}
						if active {
							textAttrs = append(textAttrs, s.FontWeight(s.Bold))
						} else {
							textAttrs = append(textAttrs, s.FontWeight(s.Medium))
						}
						ui.Text(roman).Key("label").Style(textAttrs...)
					})
					btn.Tooltip(fmt.Sprintf("%s · 难度 %s（%s）", sib.Name, roman, forgePoolRarityText(sib)))
					btn.OnClick(func() {
						if sib.ID == pool.ID {
							return
						}
						a.craft.selected = forgePoolCraftID(sib.ID)
						a.craft.forgeItemID = ""
						a.craft.detailOpen.Set(true)
						a.resetForgeDetailSlide()
						a.invalidate()
					})
				}
			})
		})
	})
}

func (a *nativeApp) forgeSectionHeading(title, trailing string) {
	ft := a.forgeColors()
	ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(10)).Children(func() {
		ui.Text(title).Style(s.FontSize(13), s.FontWeight(s.Bold), s.TextColor(a.pal.ink), s.NoWrap(true))
		ui.Box().Style(s.Grow(1), s.Height(1), s.Background(ft.boardBorder))
		if trailing != "" {
			ui.Text(trailing).Style(s.FontSize(11), s.TextColor(a.pal.muted), s.NoWrap(true))
		}
	})
}

// forgePoolDrops 是游戏同款的「可能掉落」圆形品质装备网格：紧凑清爽，一屏即可看完所有掉落。
func (a *nativeApp) forgePoolDrops(pool *nativeForgePool, items []*nativeCraftItem, contentWidth float32, workshop bool) {
	sorted := forgePoolItemsSorted(pool)
	query := strings.TrimSpace(a.craft.query)
	ft := a.forgeColors()

	iconSize := float32(52)
	cellGap := float32(10)
	trayPad := float32(14)
	if !workshop {
		iconSize = 44
		cellGap = 8
		trayPad = 10
	}
	inner := contentWidth - trayPad*2
	if inner < 200 {
		inner = 200
	}
	columns := int((inner + cellGap) / (iconSize + 10 + cellGap))
	if workshop {
		if columns < 5 {
			columns = 5
		}
		if columns > 7 {
			columns = 7
		}
	} else {
		if columns < 4 {
			columns = 4
		}
		if columns > 5 {
			columns = 5
		}
	}

	ui.Column().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
		a.forgeSectionHeading("可能掉落", fmt.Sprintf("%d 件 · 点击查看装备与品阶概率", len(sorted)))
		ui.Box().Style(
			s.Width(s.Fill), s.Radius(14), s.Background(ft.trayBg),
			s.BorderWidth(1), s.BorderColor(ft.trayBorder),
			s.Padding(trayPad),
		).Children(func() {
			ui.Column().Style(s.Width(s.Fill), s.Gap(cellGap)).Children(func() {
				for start := 0; start < len(sorted); start += columns {
					begin := start
					ui.Row().Style(s.Width(s.Fill), s.Gap(cellGap), s.Align(s.Start)).Children(func() {
						for i := begin; i < begin+columns; i++ {
							if i >= len(sorted) {
								ui.Box().Style(s.Grow(1), s.Basis(0), s.MinWidth(0), s.Padding(3, 2))
								continue
							}
							a.forgeDropCircle(sorted[i], iconSize, query)
						}
					})
				}
			})
		})
	})
}

func (a *nativeApp) forgeDropCircle(pi nativeForgePoolItem, iconSize float32, query string) {
	matched := query != "" && (strings.Contains(pi.Name, query) || strings.Contains(pi.SetName, query) || strings.Contains(pi.SlotName, query))
	tip := fmt.Sprintf("%s · %s · %s", pi.Name, forgeRarityName(pi.Rarity), pi.SlotName)
	if pi.SetName != "" {
		tip += " · " + pi.SetName
	}
	tip += fmt.Sprintf(" · 单件 %.2f%%（点击查看详情）", pi.Chance)

	b := motionButton().Label(pi.Name).Style(
		s.Grow(1), s.Basis(0), s.MinWidth(0), s.Padding(3, 2), s.Radius(12),
		s.Background(s.Transparent), s.Align(s.Center), s.Justify(s.Center),
		s.Hover(s.Background(a.pal.paper)),
	).Children(func() {
		ui.Column().Style(s.Align(s.Center), s.Gap(3)).Children(func() {
			a.forgeRarityCircle(pi.Image, iconSize, pi.Rarity, nativeInitial(pi.Name), matched)
			chanceColor := a.pal.muted
			if matched {
				chanceColor = a.pal.accent
			}
			ui.Text(fmt.Sprintf("%.2f%%", pi.Chance)).Style(
				s.FontSize(10), s.FontWeight(s.Bold), s.TextColor(chanceColor), s.NoWrap(true), s.TextAlign(s.Center),
			)
		})
	})
	b.Tooltip(tip)
	b.OnClick(func() {
		a.craft.forgeItemID = pi.ID
		a.craft.detailOpen.Set(true)
		a.playForgeDetailSlide(1)
		a.invalidate()
	})
}

// forgeDetailRecipe 是游戏同款的横向圆形材料槽：
// 可选材料组带右上角 `⇄` 切换角标，点击可在组内轮换预览；固定材料点击跳配方/仓库。
func (a *nativeApp) forgeDetailRecipe(pool *nativeForgePool, items []*nativeCraftItem, workshop bool) {
	if pool == nil {
		return
	}
	ft := a.forgeColors()
	iconSize := float32(50)
	if !workshop {
		iconSize = 44
	}
	trailing := ""
	if pool.Locate != nil {
		have := a.stock[pool.Locate.Name]
		trailing = fmt.Sprintf("定向：%s ×%s（拥有 %s）", pool.Locate.Name, a.fmtCount(pool.Locate.Quantity), forgeCompactCount(have))
	}

	ui.Column().Style(s.Width(s.Fill), s.Gap(10)).Children(func() {
		a.forgeSectionHeading("消耗材料", trailing)
		if len(pool.Materials) == 0 && len(pool.MaterialGroups) == 0 {
			ui.Text("无固定材料。").Style(s.FontSize(12), s.TextColor(a.pal.muted), s.Padding(4, 0))
			return
		}
		ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Gap(14), s.Align(s.Start)).Children(func() {
			// 可选材料组排在最前（与游戏界面顺序一致，带 ⇄ 切换角标）。
			for gIdx, group := range pool.MaterialGroups {
				if len(group.Materials) == 0 {
					continue
				}
				a.forgeMaterialGroupSlot(pool.ID, gIdx, group, iconSize, ft)
			}
			// 固定消耗材料。
			for i := range pool.Materials {
				a.forgeMaterialSlot(pool.Materials[i], iconSize, items, ft)
			}
		})
	})
}

func (a *nativeApp) forgeMaterialGroupSlot(poolID, groupIdx int, group nativeForgeMaterialGroup, iconSize float32, ft forgeTheme) {
	key := fmt.Sprintf("%d:%d", poolID, groupIdx)
	pick := 0
	if a.craft.forgeMatPick != nil {
		pick = a.craft.forgeMatPick[key]
	}
	if pick < 0 || pick >= len(group.Materials) {
		pick = 0
	}
	cur := group.Materials[pick]
	have := a.stock[cur.Name]
	need := cur.Quantity
	short := have < need

	tipParts := make([]string, 0, len(group.Materials))
	for _, m := range group.Materials {
		tipParts = append(tipParts, fmt.Sprintf("%s %s/%s", m.Name, forgeCompactCount(a.stock[m.Name]), a.fmtCount(m.Quantity)))
	}
	tip := fmt.Sprintf("可选材料（任选其一，点击切换预览）：%s", strings.Join(tipParts, " ｜ "))

	borderColor := ft.matBorder
	if short {
		borderColor = a.pal.accent
	}
	b := motionButton().Style(
		s.Padding(4, 4), s.Radius(12), s.Background(s.Transparent),
		s.Align(s.Center),
		s.Hover(s.Background(a.pal.surface)),
	).Children(func() {
		ui.Column().Style(s.Align(s.Center), s.Gap(4), s.Width(iconSize+18)).Children(func() {
			ui.Box().Style(s.Width(iconSize), s.Height(iconSize), s.Position(s.Relative)).Children(func() {
				ui.Box().Style(
					s.Width(iconSize), s.Height(iconSize), s.Radius(999),
					s.Background(ft.matBg), s.BorderWidth(1.5), s.BorderColor(borderColor),
					s.Align(s.Center), s.Justify(s.Center), s.Overflow(s.Clip),
				).Children(func() {
					a.image(a.storageImageByName(cur.Name), iconSize-12, iconSize-12, nativeInitial(cur.Name))
				})
				// 游戏同款右上角切换角标（跟随主题色）
				ui.Box().Style(
					s.Position(s.Absolute), s.Top(-2), s.Right(-2),
					s.Width(18), s.Height(18), s.Radius(999),
					s.Background(ft.swapBg), s.BorderWidth(1.5), s.BorderColor(ft.swapBorder),
					s.Align(s.Center), s.Justify(s.Center),
				).Children(func() {
					ui.Text("⇄").Style(s.FontSize(10), s.FontWeight(s.Bold), s.TextColor(ft.swapText), s.NoWrap(true))
				})
			})
			countColor := a.pal.ink
			if short {
				countColor = a.pal.accent
			}
			ui.Text(fmt.Sprintf("%s/%s", forgeCompactCount(have), a.fmtCount(need))).Style(
				s.FontSize(11.5), s.FontWeight(s.Bold), s.TextColor(countColor), s.NoWrap(true), s.TextAlign(s.Center),
			)
			ui.Text(cur.Name).Style(
				s.Width(s.Fill), s.FontSize(10), s.TextColor(a.pal.muted), s.NoWrap(true), s.Ellipsis(cur.Name), s.TextAlign(s.Center),
			)
		})
	})
	b.Tooltip(tip)
	b.OnClick(func() {
		if a.craft.forgeMatPick == nil {
			a.craft.forgeMatPick = map[string]int{}
		}
		a.craft.forgeMatPick[key] = (pick + 1) % len(group.Materials)
		a.invalidate()
	})
}

func (a *nativeApp) forgeMaterialSlot(material nativeMaterial, iconSize float32, items []*nativeCraftItem, ft forgeTheme) {
	have := a.stock[material.Name]
	need := material.Quantity
	short := have < need
	recipe := a.craftByName[material.Name]
	storageRow := a.storageRowByName(material.Name)
	clickable := recipe != nil || storageRow != nil

	borderColor := ft.matBorder
	if short {
		borderColor = a.pal.accent
	}
	attrs := []s.Attr{
		s.Padding(4, 4), s.Radius(12), s.Background(s.Transparent),
		s.Align(s.Center),
	}
	if clickable {
		attrs = append(attrs, s.Hover(s.Background(a.pal.surface)))
	} else {
		attrs = append(attrs, s.Cursor(s.CursorDefault))
	}

	b := motionButton().Style(attrs...).Children(func() {
		ui.Column().Style(s.Align(s.Center), s.Gap(4), s.Width(iconSize+18)).Children(func() {
			ui.Box().Style(
				s.Width(iconSize), s.Height(iconSize), s.Radius(999),
				s.Background(ft.matBg), s.BorderWidth(1.5), s.BorderColor(borderColor),
				s.Align(s.Center), s.Justify(s.Center), s.Overflow(s.Clip),
			).Children(func() {
				a.image(a.storageImageByName(material.Name), iconSize-12, iconSize-12, nativeInitial(material.Name))
			})
			countColor := a.pal.ink
			if short {
				countColor = a.pal.accent
			}
			ui.Text(fmt.Sprintf("%s/%s", forgeCompactCount(have), a.fmtCount(need))).Style(
				s.FontSize(11.5), s.FontWeight(s.Bold), s.TextColor(countColor), s.NoWrap(true), s.TextAlign(s.Center),
			)
			ui.Text(material.Name).Style(
				s.Width(s.Fill), s.FontSize(10), s.TextColor(a.pal.muted), s.NoWrap(true), s.Ellipsis(material.Name), s.TextAlign(s.Center),
			)
		})
	})

	tip := fmt.Sprintf("%s · 拥有 %s / 需要 %s", material.Name, a.fmtCount(have), a.fmtCount(need))
	switch {
	case recipe != nil:
		b.Tooltip(tip + "（点击查看加工配方）")
		b.OnClick(func() {
			a.jumpCraftTarget(recipe.ID, items)
		})
	case storageRow != nil:
		b.Tooltip(tip + "（点击在仓库查看）")
		b.OnClick(func() {
			a.openStorageItemByName(material.Name)
		})
	default:
		b.Tooltip(tip)
	}
}

// forgePoolFooterBar 还原游戏底部的「可做轮数 + 单轮耗时胶囊」，配色对齐全站主题。
func (a *nativeApp) forgePoolFooterBar(item *nativeCraftItem, pool *nativeForgePool, workshop bool) {
	ft := a.forgeColors()
	info := a.craftInfo(item)
	timeInfo := a.craftTimeInfo(item)
	roundsText := "—"
	roundsAccent := false
	if info.HasInfo {
		if info.Rounds > 0 {
			roundsText = fmt.Sprintf("可做 %s 轮", craftRoundsText(info))
		} else {
			roundsText = "固定材料不足"
			roundsAccent = true
		}
	}
	timeTip := "按当前加工提速折算"
	if timeInfo.Reduction > 0 {
		timeTip = fmt.Sprintf("初始 %s，耗时减少 %s%%", fmtDuration(timeInfo.Base), a.fmtCount(timeInfo.Reduction))
	} else if timeInfo.Speed > 0 {
		timeTip = fmt.Sprintf("初始 %s，加工提速 %s%%", fmtDuration(timeInfo.Base), a.fmtCount(timeInfo.Speed))
	} else if pool != nil && pool.TimeMinutes > 0 {
		timeTip = fmt.Sprintf("初始 %g 分钟/轮", pool.TimeMinutes)
	}

	ui.Row().Style(
		s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(10), s.Wrap(true),
		s.Padding(12, 0, 0, 0), s.BorderColor(ft.boardBorder), s.BorderWidth(1, 0, 0, 0),
	).Children(func() {
		ui.Row().Style(s.Align(s.Center), s.Gap(8), s.Wrap(true)).Children(func() {
			pillBg := a.pal.surface
			pillColor := a.pal.ink
			if roundsAccent {
				pillBg = a.pal.accentSoft
				pillColor = a.pal.accent
			}
			ui.Text(roundsText).Style(
				s.FontSize(12.5), s.FontWeight(s.Bold), s.TextColor(pillColor),
				s.Background(pillBg), s.BorderWidth(1), s.BorderColor(a.pal.line),
				s.Padding(5, 12), s.Radius(999), s.NoWrap(true),
			).Tooltip("按固定材料库存估算可锻造轮数")
			if pool.Locate != nil && workshop {
				ui.Text("定向 · " + pool.Locate.Name).Style(
					s.FontSize(11.5), s.FontWeight(s.Bold), s.TextColor(a.pal.accent),
					s.Background(a.pal.accentSoft), s.BorderWidth(1), s.BorderColor(mixColor(a.pal.accent, a.pal.line, 0.45)),
					s.Padding(5, 11), s.Radius(999), s.NoWrap(true),
				).Tooltip(fmt.Sprintf("使用 %s ×%s 可指定锻造该池中的某一件装备", pool.Locate.Name, a.fmtCount(pool.Locate.Quantity)))
			}
		})
		ui.Row().Style(
			s.Align(s.Center), s.Gap(8), s.Background(ft.footerBg),
			s.Padding(7, 16), s.Radius(999), s.NoShrink(true),
		).Children(func() {
			ui.Text("单轮耗时").Style(s.FontSize(11.5), s.TextColor(ft.footerSubText), s.NoWrap(true))
			ui.Text(forgeFormatClock(timeInfo.Current)).Style(s.FontSize(13), s.FontWeight(s.Bold), s.TextColor(ft.footerText), s.NoWrap(true))
		}).Tooltip(timeTip)
	})
}

// forgeDetailBody 是锻造副本内点开某件装备后的详情：装备信息、主配方材料、随机产出池与织造图谱品阶概率。
func (a *nativeApp) forgeDetailBody(item *nativeCraftItem, fi *nativeForgeItem, pool *nativeForgePool, items []*nativeCraftItem) {
	ui.Column().Style(s.Width(s.Fill), s.NoShrink(true), s.Padding(16, 20, 20, 20), s.Gap(16), a.forgeDetailSlideStyle()).Children(func() {
		a.forgeDetailHead(fi, pool)
		a.forgeDetailStats(item, fi, pool)
		a.forgeDetailRecipe(pool, items, false)
		a.forgeDetailGradeTable(fi)
		if pool != nil {
			a.forgeDetailPool(fi, pool, items)
		}
		a.forgeDetailDesc(fi)
	})
}

func (a *nativeApp) forgeDetailHead(fi *nativeForgeItem, pool *nativeForgePool) {
	ui.Row().Style(s.Width(s.Fill), s.Align(s.Start), s.Gap(14)).Children(func() {
		a.forgeRarityCircle(fi.Image, 60, fi.Rarity, nativeInitial(fi.Name), false)
		ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(3)).Children(func() {
			ui.Text(fi.Name).Style(s.FontSize(20), s.FontWeight(s.Bold), s.LineHeight(1.25))
			ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Gap(4), s.Margin(4, 0, 0, 0)).Children(func() {
				a.craftDetailTag(fi.Tier, false)
				a.craftDetailTag(forgeRarityName(fi.Rarity), false)
				if fi.SlotName != "" {
					a.craftDetailTag(fi.SlotName, false)
				}
				if fi.SetName != "" {
					a.craftDetailTag(fi.SetName, false)
				}
				a.craftDetailTag(fi.Facility, true)
				if pool != nil {
					a.craftDetailTag(pool.Name+" "+forgeRoman(pool.Difficulty), false)
				}
			})
		})
	})
}

func (a *nativeApp) forgeDetailStats(item *nativeCraftItem, fi *nativeForgeItem, pool *nativeForgePool) {
	info := a.craftInfo(item)
	time := a.craftTimeInfo(item)
	rounds := "—"
	if info.HasInfo {
		rounds = craftRoundsText(info) + " 轮"
	}
	currentTip := "按当前加工提速折算"
	if time.Reduction > 0 {
		currentTip = fmt.Sprintf("基础 %s，耗时减少 %s%%", fmtDuration(time.Base), a.fmtCount(time.Reduction))
	} else if time.Speed > 0 {
		currentTip = fmt.Sprintf("基础 %s，按加工提速 %s%% 折算", fmtDuration(time.Base), a.fmtCount(time.Speed))
	}
	baseTip := ""
	if pool != nil && pool.TimeMinutes > 0 {
		baseTip = fmt.Sprintf("%g 分钟/轮", pool.TimeMinutes)
	}
	chance := forgePoolItemChance(pool, fi.ID)
	stats := [][3]string{
		{"拥有", a.fmtCount(a.stock[fi.Name]), ""},
		{"单件概率", fmt.Sprintf("%.2f%%", chance), "当前副本池中产出这件装备的概率"},
		{"单轮产出", "×1", ""},
		{"当前耗时", fmtDuration(time.Current), currentTip},
		{"初始耗时", fmtDuration(time.Base), baseTip},
		{"最多可做", rounds, "按固定材料库存估算"},
	}
	ui.Column().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
		for start := 0; start < len(stats); start += 3 {
			begin := start
			ui.Row().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
				for i := begin; i < begin+3 && i < len(stats); i++ {
					a.craftDetailStat(stats[i][0], stats[i][1], stats[i][2], i == 3)
				}
			})
		}
	})
}

func (a *nativeApp) forgeDetailPool(fi *nativeForgeItem, pool *nativeForgePool, items []*nativeCraftItem) {
	a.craftDetailSectionBlock(func() {
		a.craftDetailSectionHead(fmt.Sprintf("可能掉落 · %s · 难度%s", pool.Name, forgeRoman(pool.Difficulty)), forgePoolRarityText(pool))
		ui.Text("不使用织造图谱时，先从池中按概率抽 1 件装备，再按锻造评分抽品阶；单件概率已含稀有度与权重。").Style(s.FontSize(11), s.TextColor(a.pal.muted), s.LineHeight(1.5))
		poolItems := forgePoolItemsSorted(pool)
		ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Gap(8), s.Padding(4, 0)).Children(func() {
			for i := range poolItems {
				pi := poolItems[i]
				current := pi.ID == fi.ID
				b := motionButton().Style(
					s.Padding(3), s.Radius(10), s.Background(s.Transparent),
					s.Align(s.Center),
					s.Hover(s.Background(a.pal.surface)),
				).Children(func() {
					ui.Column().Style(s.Align(s.Center), s.Gap(2)).Children(func() {
						a.forgeRarityCircle(pi.Image, 40, pi.Rarity, nativeInitial(pi.Name), current)
						c := a.pal.muted
						if current {
							c = a.pal.accent
						}
						ui.Text(fmt.Sprintf("%.2f%%", pi.Chance)).Style(s.FontSize(9.5), s.FontWeight(s.Bold), s.TextColor(c), s.NoWrap(true))
					})
				})
				b.Tooltip(fmt.Sprintf("%s · %s · %s · %.2f%%", pi.Name, forgeRarityName(pi.Rarity), pi.SlotName, pi.Chance))
				if !current {
					b.OnClick(func() {
						a.craft.forgeItemID = pi.ID
						a.craft.detailOpen.Set(true)
						a.playForgeDetailSlide(0)
						a.invalidate()
					})
				}
			}
		})
		other := make([]nativeForgePoolRef, 0, len(fi.Pools))
		for _, ref := range fi.Pools {
			if ref.PoolID == pool.ID {
				continue
			}
			if a.forgePoolByID[ref.PoolID] == nil {
				continue
			}
			other = append(other, ref)
		}
		if len(other) > 0 {
			ui.Column().Style(s.Width(s.Fill), s.Gap(4), s.Padding(6, 0, 0, 0)).Children(func() {
				ui.Text("其他产出副本").Style(s.FontSize(11), s.FontWeight(s.Bold), s.TextColor(a.pal.muted))
				for _, ref := range other {
					ref := ref
					label := fmt.Sprintf("%s · 难度%s · 单件 %.2f%%", ref.PoolName, forgeRoman(ref.Difficulty), ref.Chance)
					btn := motionButton().Style(s.Width(s.Fill), s.Padding(4, 6), s.Radius(8), s.Background(s.Transparent), s.Align(s.Center), s.Hover(s.Background(mixColor(a.pal.accentSoft, a.pal.paper, 0.58)))).Children(func() {
						ui.Text(label).Style(s.FontSize(11), s.TextColor(a.pal.muted), s.NoWrap(true), s.Ellipsis(label))
					})
					btn.OnClick(func() {
						a.craft.selected = forgePoolCraftID(ref.PoolID)
						a.craft.forgeItemID = fi.ID
						a.craft.detailOpen.Set(true)
						a.invalidate()
					})
				}
			})
		}
	})
}

func (a *nativeApp) forgeDetailGradeTable(fi *nativeForgeItem) {
	if a.forging == nil {
		return
	}
	names := a.forging.GradeNames(fi.Rarity)
	scores := []int{0, 50, 60, 70, 80, 87, 88, 100}
	a.craftDetailSectionBlock(func() {
		a.craftDetailSectionHead("织造图谱 · 品阶概率", forgeRarityName(fi.Rarity)+" "+fi.Tier)
		ui.Text("用织造图谱指定该装备时，按派驻奇波锻造评分抽品阶（不派驻 = 无奇波）；普通随机锻造出金装后同样按这张表抽品阶。").Style(s.FontSize(11), s.TextColor(a.pal.muted), s.LineHeight(1.5))
		ui.Row().Style(s.Width(s.Fill), s.Gap(4), s.Align(s.Center)).Children(func() {
			ui.Text("评分").Style(s.Width(40), s.FontSize(10.5), s.TextColor(a.pal.muted), s.NoWrap(true))
			for _, name := range names {
				ui.Text(name).Style(s.Grow(1), s.FontSize(10.5), s.TextColor(a.pal.muted), s.NoWrap(true), s.TextAlign(s.End))
			}
		})
		for _, score := range scores {
			rates := a.forging.GradeRates(fi.Rarity, score)
			label := fmt.Sprintf("%d", score)
			if score == 0 {
				label = "不派驻"
			}
			ui.Row().Style(s.Width(s.Fill), s.Gap(4), s.Align(s.Center)).Children(func() {
				ui.Text(label).Style(s.Width(40), s.FontSize(10.5), s.TextColor(a.pal.muted), s.NoWrap(true))
				for i := range names {
					v := 0.0
					if i < len(rates) {
						v = rates[i]
					}
					ui.Text(fmt.Sprintf("%.2f%%", v)).Style(s.Grow(1), s.FontSize(10.5), s.NoWrap(true), s.TextAlign(s.End))
				}
			})
		}
		ui.Text("评分 1–100 完整表按官方公示公式计算；不派驻行即随机锻造出金后的基础分布。").Style(s.FontSize(10.5), s.TextColor(a.pal.muted), s.LineHeight(1.5), s.Padding(4, 0, 0, 0))
	})
}

func (a *nativeApp) forgeDetailDesc(fi *nativeForgeItem) {
	a.craftDetailSectionBlock(func() {
		a.craftDetailSectionHead("说明", "")
		if fi.SetName != "" {
			ui.Text("套装："+fi.SetName).Style(s.FontSize(12.5), s.LineHeight(1.6))
		}
		if fi.Desc != "" {
			ui.Text(fi.Desc).Style(s.FontSize(12.5), s.LineHeight(1.65))
		} else if fi.SetName == "" {
			ui.Text("暂无说明。").Style(s.FontSize(12.5), s.TextColor(a.pal.muted), s.Padding(7, 0))
		}
	})
}
