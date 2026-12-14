package app

import (
	"fmt"
	"slices"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func (a *nativeApp) petsContent(pets []nativePet, detailMaxHeight float32) {
	boxes := a.petBoxInfos()
	boxIndex := -1
	for i, box := range boxes {
		if box.Name == a.petsState.box {
			boxIndex = i
			break
		}
	}
	showEmptySlots := boxIndex >= 0 && a.petCardsShowEmptySlots()

	var slots []*nativePet
	var unresolved int
	var selected *nativePet
	if showEmptySlots {
		slots, unresolved = a.petSlotLayout(boxes[boxIndex])
		for _, pet := range slots {
			if pet != nil && pet.GUID != "" && pet.GUID == a.petsState.selected {
				selected = pet
				break
			}
		}
	} else {
		for i := range pets {
			if pets[i].GUID == a.petsState.selected {
				selected = &pets[i]
				break
			}
		}
	}
	width := ui.Current().Size().Get().Width
	detailW := petDetailWidth(width)
	const gap float32 = 16
	showDetail := a.petsState.detailOpen && selected != nil
	available := width - 72
	if showDetail {
		available -= detailW + gap
	}
	if available < 300 {
		available = 300
	}
	ui.Column().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Gap(gap), s.Align(s.Start)).Children(func() {
			ui.Column().Style(s.Grow(1), s.MinWidth(0)).Children(func() {
				a.petHouseNav(boxes, boxIndex)
				a.petHouseGrid(func() {
					if showEmptySlots {
						a.petSlotsGrid(slots, unresolved, pets, available)
						return
					}
					a.petsGrid(pets, available)
				})
			})
			if showDetail {
				a.petsSidePane(selected, detailW, detailMaxHeight)
			}
		})
	})
}

// petDetailWidth 是 main 的 clamp(260px, 25vw, 336px)。
func petDetailWidth(viewWidth float32) float32 {
	width := viewWidth * 0.25
	if width < 260 {
		return 260
	}
	if width > 336 {
		return 336
	}
	return width
}

// playPetHouseSwap 重置一次 0.38→1 的透明度和 18px 侧向位移，走 main 的
// motionEase。动画值直接绑到卡片容器的样式上，不依赖节点重新挂载。
func (a *nativeApp) playPetHouseSwap(dir int) {
	if a.petsHouseSlide == nil {
		return
	}
	a.petsHouseDirNow = dir
	a.petsHouseSlide.Jump(0)
	a.petsHouseSlide.Play([]ui.Keyframe{
		{At: 0, Value: 0},
		{At: 190 * time.Millisecond, Value: 1, Ease: ui.CubicBezier(.22, 1, .36, 1)},
	})
}

// playPetDetailEnter 照 main 的 enterView(pets-detail)：换奇波时 y=6、
// opacity .75；工具栏展开时 x=10、opacity .55。都是 190ms motionEase。
func (a *nativeApp) playPetDetailEnter(x, y, opacity float32) {
	if a.petDetailIn == nil {
		return
	}
	a.petDetailEnterX = x
	a.petDetailEnterY = y
	a.petDetailEnterAlpha = opacity
	a.petDetailIn.Jump(0)
	a.petDetailIn.Play([]ui.Keyframe{
		{At: 0, Value: 0},
		{At: 190 * time.Millisecond, Value: 1, Ease: ui.CubicBezier(.22, 1, .36, 1)},
	})
}

// playPetCardsFade 照 main 收起详情时的 enterView(pets-cards, {opacity: .8})。
func (a *nativeApp) playPetCardsFade() {
	if a.petCardsIn == nil {
		return
	}
	a.petCardsIn.Jump(0)
	a.petCardsIn.Play([]ui.Keyframe{
		{At: 0, Value: 0},
		{At: 190 * time.Millisecond, Value: 1, Ease: ui.CubicBezier(.22, 1, .36, 1)},
	})
}

func (a *nativeApp) petDetailEnterStyle() s.Attr {
	return s.Dynamic(func() s.Attr {
		if a.petDetailIn == nil {
			return s.Opacity(1)
		}
		out := 1 - a.petDetailIn.Get()
		return s.Of(
			s.Translate(a.petDetailEnterX*out, a.petDetailEnterY*out),
			s.Opacity(1-(1-a.petDetailEnterAlpha)*out),
		)
	})
}

func (a *nativeApp) petHouseGrid(render func()) {
	ui.Column().Style(
		s.Width(s.Fill),
		s.Dynamic(func() s.Attr {
			out := 1 - a.petsHouseSlide.Get()
			cardsOut := float32(0)
			if a.petCardsIn != nil {
				cardsOut = 1 - a.petCardsIn.Get()
			}
			return s.Of(
				s.Translate(float32(a.petsHouseDirNow)*18*out, 0),
				s.Opacity((1-0.62*out)*(1-0.2*cardsOut)),
			)
		}),
	).Children(render)
}

func petGridLayout(available float32) (int, float32) {
	cols := int((available + petCardGap) / (petCardMinWidth + petCardGap))
	if cols < 1 {
		cols = 1
	}
	cardWidth := (available - float32(cols-1)*petCardGap) / float32(cols)
	return cols, cardWidth
}

// petGridMetrics 返回当前密度下的列数、卡片宽高。紧凑视图固定 6 列，
// 和游戏小屋 6×5 的摆法一致；普通视图继续按可用宽度自动排。
func (a *nativeApp) petGridMetrics(available float32) (int, float32, float32) {
	if a.releaseConfig.CompactView {
		const cols = 6
		width := (available - float32(cols-1)*petCardGap) / float32(cols)
		return cols, width, petCardCompactHeight
	}
	cols, width := petGridLayout(available)
	return cols, width, petCardHeight
}

func (a *nativeApp) petsGrid(pets []nativePet, available float32) {
	if len(pets) == 0 {
		ui.Column().Style(s.Width(s.Fill), s.Padding(24, 0), s.Gap(6)).Children(func() {
			ui.Text("—").Style(s.FontSize(24), s.TextColor(a.pal.muted))
			ui.Text("没有匹配的奇波。").Style(s.FontSize(12.5), s.TextColor(a.pal.muted))
		})
		return
	}
	cols, cardWidth, cardHeight := a.petGridMetrics(available)
	a.petsState.collection.topInset = 12
	reveal := slices.IndexFunc(pets, func(pet nativePet) bool {
		return a.petsState.revealGUID != "" && pet.GUID == a.petsState.revealGUID
	})
	list := a.petsState.collection.render(len(pets), petCardGap, petCardMinWidth, cardWidth, cardHeight, available, cols, func(i int) {
		a.petCard(&pets[i], cardWidth, cardHeight, 0, true)
	})
	if reveal >= 0 {
		list.Keep(func() []int { return []int{reveal / cols} })
	}
}

func (a *nativeApp) petsSidePane(selected *nativePet, width, maxHeight float32) {
	detailKey := "pets-detail:empty"
	if selected != nil {
		detailKey = "pets-detail:" + selected.GUID
	}
	ui.Column().Style(s.Width(width), s.MaxHeight(maxHeight), s.Position(s.Sticky), s.Top(12), s.Background(a.pal.paper), s.BorderWidth(1), s.BorderColor(a.pal.line), s.Radius(20), s.Overflow(s.Clip), s.Padding(14, 6, 14, 14), a.petDetailEnterStyle()).Label("pets-detail-panel").Children(func() {
		if selected == nil {
			ui.Text("奇波详情").Style(s.FontSize(11), s.FontWeight(s.Bold), s.TextColor(a.pal.accent))
			ui.Text("选择一只奇波").Style(s.FontSize(20), s.FontWeight(s.Bold))
			ui.Text("点左侧卡片查看个体资料。").Style(s.FontSize(12), s.TextColor(a.pal.muted))
			return
		}
		ui.ScrollView().TrackScroll(a.scrollState(detailKey)).Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0)).Children(func() {
			ui.Column().Style(s.Width(s.Fill), s.NoShrink(true), s.Padding(0, 10, 0, 0), s.Gap(0)).Children(func() {
				a.petDetailPane(selected)
			})
		})
	})
}

const (
	petCardMinWidth      float32 = 146
	petCardGap           float32 = 10
	petCardHeight        float32 = 196
	petCardCompactHeight float32 = 104
)

func petHouseShortLabel(pet *nativePet) string {
	name := strings.TrimSpace(pet.BoxName)
	if name == "" && pet.BoxIndex > 0 {
		name = fmt.Sprintf("奇波小屋%d号", pet.BoxIndex)
	}
	if strings.HasPrefix(name, "奇波小屋") {
		rest := strings.TrimSpace(strings.TrimPrefix(name, "奇波小屋"))
		rest = strings.TrimSuffix(rest, "号")
		if rest != "" {
			return rest + "号"
		}
	}
	return name
}

// petPortraitGlow 用元素色做头像底光；被筛选掉的卡片连底光一起去色，
// 不然黑白图标压在一圈暖色光晕上，看上去还是彩色的。
func (a *nativeApp) petPortraitGlow(tint s.Color, matches bool) ui.RadialGradient {
	if !matches {
		tint = s.Hex("#e6e6e6")
		if a.dark {
			tint = s.Hex("#2d2d2d")
		}
	}
	return ui.RadialGradient{
		Stops: []ui.GradientStop{
			{Color: tint, At: 0},
			{Color: s.RGBA(tint.R, tint.G, tint.B, 0), At: 0.78},
		},
		Center: ui.Point{X: 0.5, Y: 0.5},
	}
}

func (a *nativeApp) petCard(pet *nativePet, width, height float32, slot int, matches bool) {
	if a.releaseConfig.CompactView {
		a.petCompactCard(pet, width, height, slot, matches)
		return
	}
	selected := a.petsState.selected == pet.GUID
	border := a.pal.line
	bg := a.pal.paper
	if selected {
		border = a.pal.accent
		bg = a.pal.accentSoft
	}
	item := a.catalogItemByID(fmt.Sprint(pet.PetID))
	firstElement := ""
	if item != nil && len(item.Facets["元素"]) > 0 {
		firstElement = item.Facets["元素"][0]
	}
	tones := elementPalette(firstElement, a.dark)
	portraitGlow := a.petPortraitGlow(tones.tint, matches)

	verdict := a.releaseVerdicts[pet.GUID]
	protected := a.petReleaseActive() && (verdict.Tier == "hard_protect" || verdict.Tier == "value_protect")
	cardStyle := []s.Attr{
		ui.Animate(cardHoverMotion),
		s.Width(width), s.Height(height), s.Radius(14), s.Background(bg),
		s.BorderWidth(1), s.BorderColor(border), s.Padding(10),
		s.Align(s.Stretch), s.Justify(s.Start),
		s.Hover(s.BorderColor(a.pal.muted), s.Translate(0, -2), s.Shadow(s.BoxShadow{Y: 8, Blur: 22, Color: s.RGBA(22, 22, 31, 0.082)})),
	}
	if protected {
		cardStyle = append(cardStyle, s.Opacity(0.55))
	}

	assignLabel := a.petAssignBadgeLabel(*pet)
	houseLabel := ""
	if slot > 0 {
		houseLabel = fmt.Sprintf("%02d", slot)
	} else if a.petsState.box == "" {
		houseLabel = petHouseShortLabel(pet)
	}

	b := ui.ButtonBase().Style(cardStyle...).Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.Gap(5)).Children(func() {
			ui.Box().Style(s.Width(s.Fill), s.Height(82), s.Radius(9), s.Overflow(s.Clip), s.Position(s.Relative), ui.GradientFill(portraitGlow)).Children(func() {
				ui.Row().Style(s.Width(s.Fill), s.Height(82), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
					a.petArtElementFiltered(pet, 74, selected, !matches)
				})
				if houseLabel != "" {
					ui.Box().Style(s.Position(s.Absolute), s.Top(0), s.Left(0), s.Padding(1, 5), s.Radius(5), s.Background(a.pal.surface)).Children(func() {
						ui.Text(houseLabel).Style(s.FontSize(10.5), s.TextColor(a.pal.muted), s.NoWrap(true))
					})
				}
				if assignLabel != "" {
					ui.Box().Style(s.Position(s.Absolute), s.Top(0), s.Right(0), s.Padding(2, 5), s.Radius(5), s.Background(s.Hex("#a8323c"))).Children(func() {
						ui.Text(assignLabel).Style(s.FontSize(10.5), s.TextColor(s.Hex("#ffffff")), s.NoWrap(true))
					})
				}
				if verdict.Tier == "safe_release" || verdict.Tier == "fodder_optional" {
					badgeText := "可放生"
					badgeBg := s.Hex("#e8f6ec")
					badgeColor := s.Hex("#2c7a4b")
					if a.dark {
						badgeBg = s.Hex("#1e3327")
						badgeColor = s.Hex("#8fd6aa")
					}
					if verdict.Tier == "fodder_optional" {
						badgeText = "可选放"
						badgeBg = s.Hex("#fdf1da")
						badgeColor = s.Hex("#8a5a14")
						if a.dark {
							badgeBg = s.Hex("#3a2f1c")
							badgeColor = s.Hex("#e9c07a")
						}
					}
					posAttr := s.Top(0)
					if houseLabel != "" {
						posAttr = s.Bottom(0)
					}
					ui.Box().Style(s.Position(s.Absolute), posAttr, s.Left(0), s.Padding(1, 5), s.Radius(5), s.Background(badgeBg)).Children(func() {
						ui.Text(badgeText).Style(s.FontSize(10), s.FontWeight(s.Bold), s.TextColor(badgeColor), s.NoWrap(true))
					})
				}
			})
			ui.Row().Style(s.Width(s.Fill), s.Gap(4), s.Align(s.Center)).Children(func() {
				nameWidth := width - 22
				if pet.IsLock {
					nameWidth -= 17
				}
				ui.Text(pet.Name).Style(s.FontSize(13.5), s.FontWeight(s.Bold), s.MaxLines(1), s.MaxWidth(nameWidth), s.Ellipsis("…"))
				if pet.IsLock {
					ui.Icon(iconLock).Style(s.Width(13), s.Height(13), s.NoShrink(true), s.TextColor(a.pal.muted))
				}
			})
			number := fmt.Sprint(pet.PetID)
			if item != nil && item.Number != "" {
				number = item.Number
			}
			meta := fmt.Sprintf("Lv. %d · No. %s", pet.Lv, number)
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center)).Children(func() {
				ui.Text(meta).Style(s.FontSize(11), s.TextColor(a.pal.muted), s.Grow(1), s.MaxLines(1))
			})
			ui.Row().Style(s.Gap(5), s.Align(s.Center)).Children(func() {
				grade := petGradeLetter(pet.GradeRank)
				if grade != "" {
					letterBG := s.Hex("#e8efe4")
					letterFG := s.Hex("#3c6a4f")
					if a.dark {
						letterBG = s.Hex("#28362c")
						letterFG = s.Hex("#9cd0ad")
					}
					if grade == "S" || grade == "SS" || grade == "SSS" {
						letterBG = s.Hex("#f8ecd0")
						letterFG = s.Hex("#815414")
						if a.dark {
							letterBG = s.Hex("#3d311c")
							letterFG = s.Hex("#f0c476")
						}
					}
					ui.Box().Style(s.Padding(1, 4), s.Radius(4), s.Background(letterBG)).Children(func() {
						ui.Text(grade).Style(s.FontSize(10), s.FontWeight(s.Bold), s.TextColor(letterFG), s.NoWrap(true))
					})
				}
				ui.Text(a.fmtCount(pet.Grade)).Style(s.FontSize(12), s.FontWeight(s.Bold), s.TextColor(a.pal.ink))
			})
			ui.Row().Style(s.Width(s.Fill), s.Gap(4), s.Align(s.Center), s.Padding(0), s.Overflow(s.Clip)).Children(func() {
				if pet.Rank > 0 {
					rankBG := s.Hex("#e6efe4")
					rankFG := s.Hex("#3c6a4f")
					if a.dark {
						rankBG = s.Hex("#243429")
						rankFG = s.Hex("#9cd0ad")
					}
					if pet.Rank >= 2 {
						rankBG = s.Hex("#f6ecd4")
						rankFG = s.Hex("#7a5a20")
						if a.dark {
							rankBG = s.Hex("#3a2f1c")
							rankFG = s.Hex("#e9c07a")
						}
					}
					ui.Box().Style(s.Padding(1, 5), s.Radius(4), s.Background(rankBG)).Children(func() {
						ui.Text(fmt.Sprintf("%d 阶", pet.Rank)).Style(s.FontSize(10), s.FontWeight(s.Bold), s.TextColor(rankFG), s.NoWrap(true))
					})
				}
				for _, flag := range petFlags(pet) {
					a.petFlagBadge(flag, flag == "星彩")
				}
			})
		})
	})
	if slot > 0 {
		label := fmt.Sprintf("%02d 号位 · %s", slot, pet.Name)
		if !matches {
			label += " · 未匹配"
		}
		b.Label(label)
	}
	if pet.GUID != "" {
		b.OnClick(func() { a.pickPet(pet.GUID) })
		a.revealPetCard(pet.GUID, b)
	}
}

// petCompactCard 是 6×5 紧凑布局的横向密度卡：图标、名字、资质和评分保留，
// 去掉普通卡里的「Lv. / No.」等级行，整卡高度约为普通卡的一半。
func (a *nativeApp) petCompactCard(pet *nativePet, width, height float32, slot int, matches bool) {
	selected := a.petsState.selected == pet.GUID
	border := a.pal.line
	bg := a.pal.paper
	if selected {
		border = a.pal.accent
		bg = a.pal.accentSoft
	}
	item := a.catalogItemByID(fmt.Sprint(pet.PetID))
	firstElement := ""
	if item != nil && len(item.Facets["元素"]) > 0 {
		firstElement = item.Facets["元素"][0]
	}
	tones := elementPalette(firstElement, a.dark)
	portraitGlow := a.petPortraitGlow(tones.tint, matches)

	verdict := a.releaseVerdicts[pet.GUID]
	protected := a.petReleaseActive() && (verdict.Tier == "hard_protect" || verdict.Tier == "value_protect")
	cardStyle := []s.Attr{
		ui.Animate(cardHoverMotion),
		s.Width(width), s.Height(height), s.Radius(11), s.Background(bg),
		s.BorderWidth(1), s.BorderColor(border), s.Padding(6),
		s.Align(s.Stretch), s.Justify(s.Start),
		s.Hover(s.BorderColor(a.pal.muted), s.Translate(0, -1), s.Shadow(s.BoxShadow{Y: 5, Blur: 14, Color: s.RGBA(22, 22, 31, 0.07)})),
	}
	if protected {
		cardStyle = append(cardStyle, s.Opacity(0.55))
	}

	assignLabel := a.petAssignBadgeLabel(*pet)
	houseLabel := ""
	if slot > 0 {
		houseLabel = fmt.Sprintf("%02d", slot)
	} else if a.petsState.box == "" {
		houseLabel = petHouseShortLabel(pet)
	}

	b := ui.ButtonBase().Style(cardStyle...).Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.Gap(2)).Children(func() {
			ui.Box().Style(s.Width(s.Fill), s.Height(54), s.Radius(7), s.Overflow(s.Clip), s.Position(s.Relative), ui.GradientFill(portraitGlow)).Children(func() {
				ui.Row().Style(s.Width(s.Fill), s.Height(54), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
					a.petArtElementFiltered(pet, 48, selected, !matches)
				})
				if houseLabel != "" {
					ui.Box().Style(s.Position(s.Absolute), s.Top(0), s.Left(0), s.Padding(1, 4), s.Radius(4), s.Background(a.pal.surface)).Children(func() {
						ui.Text(houseLabel).Style(s.FontSize(9), s.TextColor(a.pal.muted), s.NoWrap(true))
					})
				}
				if assignLabel != "" {
					ui.Box().Style(s.Position(s.Absolute), s.Top(0), s.Right(0), s.Padding(1, 4), s.Radius(4), s.Background(s.Hex("#a8323c"))).Children(func() {
						ui.Text(assignLabel).Style(s.FontSize(9), s.TextColor(s.Hex("#ffffff")), s.NoWrap(true))
					})
				}
				if verdict.Tier == "safe_release" || verdict.Tier == "fodder_optional" {
					badgeText := "可放生"
					badgeBg := s.Hex("#e8f6ec")
					badgeColor := s.Hex("#2c7a4b")
					if a.dark {
						badgeBg = s.Hex("#1e3327")
						badgeColor = s.Hex("#8fd6aa")
					}
					if verdict.Tier == "fodder_optional" {
						badgeText = "可选放"
						badgeBg = s.Hex("#fdf1da")
						badgeColor = s.Hex("#8a5a14")
						if a.dark {
							badgeBg = s.Hex("#3a2f1c")
							badgeColor = s.Hex("#e9c07a")
						}
					}
					posAttr := s.Top(0)
					if houseLabel != "" {
						posAttr = s.Bottom(0)
					}
					ui.Box().Style(s.Position(s.Absolute), posAttr, s.Left(0), s.Padding(1, 4), s.Radius(4), s.Background(badgeBg)).Children(func() {
						ui.Text(badgeText).Style(s.FontSize(9), s.FontWeight(s.Bold), s.TextColor(badgeColor), s.NoWrap(true))
					})
				}
			})
			ui.Row().Style(s.Width(s.Fill), s.Gap(3), s.Align(s.Center)).Children(func() {
				nameWidth := width - 18
				if pet.IsLock {
					nameWidth -= 13
				}
				ui.Text(pet.Name).Style(s.FontSize(12), s.FontWeight(s.Bold), s.MaxLines(1), s.MaxWidth(nameWidth), s.Ellipsis("…"))
				if pet.IsLock {
					ui.Icon(iconLock).Style(s.Width(10), s.Height(10), s.NoShrink(true), s.TextColor(a.pal.muted))
				}
			})
			ui.Row().Style(s.Width(s.Fill), s.Gap(4), s.Align(s.Center)).Children(func() {
				grade := petGradeLetter(pet.GradeRank)
				if grade != "" {
					letterBG := s.Hex("#e8efe4")
					letterFG := s.Hex("#3c6a4f")
					if a.dark {
						letterBG = s.Hex("#28362c")
						letterFG = s.Hex("#9cd0ad")
					}
					if grade == "S" || grade == "SS" || grade == "SSS" {
						letterBG = s.Hex("#f8ecd0")
						letterFG = s.Hex("#815414")
						if a.dark {
							letterBG = s.Hex("#3d311c")
							letterFG = s.Hex("#f0c476")
						}
					}
					ui.Box().Style(s.Padding(0, 3), s.Radius(3), s.Background(letterBG)).Children(func() {
						ui.Text(grade).Style(s.FontSize(9), s.FontWeight(s.Bold), s.TextColor(letterFG), s.NoWrap(true))
					})
				}
				ui.Text(a.fmtCount(pet.Grade)).Style(s.FontSize(11), s.FontWeight(s.Bold), s.TextColor(a.pal.ink))
			})
		})
	})
	if slot > 0 {
		label := fmt.Sprintf("%02d 号位 · %s", slot, pet.Name)
		if !matches {
			label += " · 未匹配"
		}
		b.Label(label)
	}
	if pet.GUID != "" {
		b.OnClick(func() { a.pickPet(pet.GUID) })
		a.revealPetCard(pet.GUID, b)
	}
}

func (a *nativeApp) revealPetCard(guid string, card ui.Element) {
	if guid == "" || a.petsState.revealGUID != guid {
		return
	}
	a.petsState.revealGUID = ""
	card.ScrollIntoView(ui.ScrollIntoViewOptions{Align: s.Center, Animation: &ui.Smooth})
	card.AutoFocus(ui.FocusOptions{PreventScroll: true})
}

func (a *nativeApp) petAssignBadgeLabel(pet nativePet) string {
	switch a.petAssignmentKind(pet) {
	case "ranch":
		switch pet.RanchRole {
		case "harvest":
			return "牧场采集"
		case "product":
			return "牧场产出"
		default:
			return "牧场"
		}
	case "home":
		if a.petIsHomeIdle(pet) {
			return "劳作·无业"
		}
		return "劳作"
	}
	return ""
}

func (a *nativeApp) petBadge(text string, accent bool) {
	bg := a.pal.surface
	color := a.pal.muted
	if accent {
		bg = a.pal.accentSoft
		color = a.pal.accent
	}
	ui.Box().Style(s.Padding(3, 10), s.Radius(12), s.Background(bg)).Children(func() {
		ui.Text(text).Style(s.FontSize(11.5), s.FontWeight(s.Bold), s.NoWrap(true), s.TextColor(color))
	})
}

func (a *nativeApp) petPlainBadge(text string) {
	ui.Text(text).Style(s.FontSize(9), s.TextColor(a.pal.accent))
}

func (a *nativeApp) petElementBadge(element string) {
	label := element
	if runes := []rune(element); len(runes) > 1 {
		label = string(runes[0])
	}
	tones := elementPalette(element, a.dark)
	ui.Box().Style(s.Width(23), s.Height(23), s.AlignSelf(s.Start), s.Radius(6), s.Background(s.RGBA(tones.tone.R, tones.tone.G, tones.tone.B, 0.10)), s.BorderWidth(1), s.BorderColor(s.RGBA(tones.tone.R, tones.tone.G, tones.tone.B, 0.24)), s.Align(s.Center), s.Justify(s.Center)).Label("pet-element-badge").Children(func() {
		ui.Text(label).Style(s.FontSize(11), s.FontWeight(s.Bold), s.NoWrap(true), s.TextColor(tones.tone))
	})
}

// petElementTint mirrors main's [data-element] --tint values for the detail
// hero. The card itself keeps its paper background; only this header is tinted.
func (a *nativeApp) petElementTint(element string) s.Color {
	if a.dark {
		switch element {
		case "木", "风":
			return s.Hex("#263b34")
		case "火":
			return s.Hex("#432d2c")
		case "水", "冰":
			return s.Hex("#253745")
		case "雷", "暗":
			return s.Hex("#382d48")
		case "地", "光":
			return s.Hex("#413728")
		case "无":
			return s.Hex("#2e3230")
		}
		return s.Hex("#2e2e36")
	}
	switch element {
	case "木":
		return s.Hex("#e1ebd5")
	case "火":
		return s.Hex("#f2e1d4")
	case "水":
		return s.Hex("#dfeaf1")
	case "风":
		return s.Hex("#dcebe5")
	case "冰":
		return s.Hex("#deedf0")
	case "雷":
		return s.Hex("#eae1f3")
	case "地":
		return s.Hex("#eee5d1")
	case "光":
		return s.Hex("#f2ead1")
	case "暗":
		return s.Hex("#e6e3ee")
	case "无":
		return s.Hex("#e9ece7")
	}
	return s.Hex("#e3ebe0")
}

func (a *nativeApp) petReasonBadge(text string) {
	ui.Box().Style(s.Padding(2, 8), s.Radius(12), s.BorderWidth(1), s.BorderColor(a.pal.line)).Children(func() {
		ui.Text(text).Style(s.FontSize(11), s.NoWrap(true), s.TextColor(a.pal.muted))
	})
}

func (a *nativeApp) petFlagBadge(text string, star bool) {
	color := s.Hex("#8a5a33")
	bg := s.Hex("#f2e7d8")
	if star {
		color = s.Hex("#3f8a63")
		bg = s.Hex("#eef7f1")
	}
	ui.Box().Style(s.Padding(1, 5), s.Radius(4), s.Background(bg)).Children(func() {
		ui.Text(text).Style(s.FontSize(10), s.NoWrap(true), s.TextColor(color))
	})
}
