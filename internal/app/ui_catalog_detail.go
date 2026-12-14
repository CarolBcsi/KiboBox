package app

import (
	"fmt"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func (a *nativeApp) showCatalogDetails(id string) {
	a.catalogState.selected = id
	a.scrollState("catalog:detail").ScrollTo(0, 0)
	if a.catalogState.detailOpen.Peek() {
		a.invalidate()
	} else {
		a.catalogState.detailOpen.Set(true)
	}
}

// catalogDetailDialog 是旧版 #detail-dialog：最大 900 宽、顶部 49 高的工具栏，
// 下面左栏是贴住滚动区的立绘卡，右栏是一列分区内容。
func (a *nativeApp) catalogDetailDialog(panel ui.Element) {
	item := a.catalogItemByID(a.catalogState.selected)
	if item == nil {
		return
	}
	const toolbar float32 = 49
	viewport := ui.Current().Size().Get()
	panelW := min32(900, viewport.Width-38)
	panelH := viewport.Height * 0.88
	bodyH := panelH - toolbar
	sideW := min32(216, max32(172, panelW*0.24))
	a.applyGlassDialogSurface(panel.Label("catalog-detail-dialog").Style(s.Width(panelW), s.Height(panelH), s.Padding(0)), 20).Children(func() {
		ui.Row().Style(s.Width(panelW), s.Height(toolbar), s.Padding(0, 12, 0, 18), s.Align(s.Center), s.BorderColor(a.pal.line), s.BorderWidth(0, 0, 1, 0)).Children(func() {
			ui.Text("图鉴编号 "+item.Number).Style(s.FontSize(12), s.TextColor(a.pal.muted), s.Grow(1))
			a.catalogCloseButton(func() { a.catalogState.detailOpen.Set(false) })
		})

		ui.Row().Style(s.Width(panelW), s.Height(bodyH), s.MinHeight(0), s.Align(s.Start)).Children(func() {
			ui.Box().Style(s.Width(sideW), s.NoShrink(true), s.Padding(18, 0, 18, 18)).Children(func() {
				a.catalogDetailHero(item, sideW-18)
			})
			ui.ScrollView().TrackScroll(a.scrollState("catalog:detail")).
				Style(s.Grow(1), s.MinWidth(0), s.Height(bodyH)).Children(func() {
				ui.Column().Style(s.Width(s.Fill), s.Padding(22, 24, 26, 24)).Children(func() {
					a.catalogSectionTitle("进化路线")
					a.catalogDetailEvolutions(item)

					a.catalogDetailFields(item)

					a.catalogDetailCapture(item)

					a.catalogDetailStrength(item)
					a.catalogDetailTeams(item)

					ui.Row().Style(s.Width(s.Fill), s.Justify(s.End), s.Margin(15, 0, 0, 0)).Children(func() {
						a.catalogLink("查看来源详情 ↗", "https://promilia.wiki/pet/"+item.ID, 13)
					})
				})
			})
		})
	})
}

// catalogDetailHero 是左侧贴顶的立绘卡：元素底色大图 + 名称 + 对决标签 + 元素方徽章。
func (a *nativeApp) catalogDetailHero(item *nativeCatalogItem, width float32) {
	element := firstFacet(item, "元素")
	tones := elementPalette(element, a.dark)
	ui.Column().Style(s.Width(width), s.Radius(20), s.Background(a.pal.surface), s.Padding(18, 14), s.Gap(14)).Children(func() {
		ui.Box().Style(s.Width(s.Fill), s.Height(152), s.Radius(14), s.Align(s.Center), s.Justify(s.Center),
			ui.GradientFill(ui.RadialGradient{Stops: []ui.GradientStop{
				{Color: tones.tint, At: 0}, {Color: a.pal.surface, At: 0.76},
			}})).Children(func() {
			a.catalogPicture(item, min32(150, width-28), 142)
		})
		ui.Text(item.Name).Style(s.Width(s.Fill), s.FontSize(23), s.FontWeight(s.Bold))
		a.cardTags(item.Facets["对决标签"])
		chips := item.Facets["元素"]
		if len(chips) > 0 {
			ui.Row().Style(s.Width(s.Fill), s.Gap(4)).Children(func() {
				for _, chip := range chips {
					a.cardElementBadge(chip, elementPalette(chip, a.dark))
				}
			})
		}
	})
}

// catalogLink 是旧版的 externalSource 链接：accent 字，悬停下划线并压深，点击交给系统浏览器。
func (a *nativeApp) catalogLink(label, url string, size float32) {
	if strings.TrimSpace(url) == "" {
		return
	}
	b := ui.ButtonBase().Style(s.Padding(0), s.Background(s.Transparent)).Children(func() {
		ui.Text(label).Style(s.FontSize(size), s.TextColor(a.pal.accent), s.Hover(s.TextColor(a.pal.accentFill), s.Underline(true)))
	})
	b.Role(ui.RoleLink)
	b.OnClick(func() {
		_ = (SettingsService{}).OpenExternal(url)
	})
}

func (a *nativeApp) catalogSectionTitle(text string) {
	ui.Text(text).Style(s.FontSize(15), s.FontWeight(s.Bold), s.Margin(0, 0, 9, 0))
}

// catalogDetailEvolutions 画旧版那条横向进化链：节点是立绘 + 名称 + 阶段，
// 中间是 Lv 条件与材料的小箭头；点别的节点直接换到那只奇波。
func (a *nativeApp) catalogDetailEvolutions(item *nativeCatalogItem) {
	chain := a.evolutions[item.ID]
	if len(chain) < 2 {
		ui.Text("无进化路线（独立形态）").Style(s.FontSize(13), s.TextColor(a.pal.muted), s.Margin(0, 0, 24, 0))
		return
	}
	ui.Row().Style(s.Width(s.Fill), s.Padding(8), s.Radius(14), s.Background(a.pal.surface), s.Align(s.Center), s.Gap(6), s.Wrap(true), s.Margin(0, 0, 24, 0)).Children(func() {
		for index, step := range chain {
			target := a.catalogItemByID(step.ID)
			current := step.ID == item.ID
			bg := a.pal.paper
			if current {
				bg = a.pal.accentSoft
			}
			name := "未收录"
			stage := ""
			var art *nativeCatalogItem
			if target != nil {
				name = target.Name
				stage = firstFacet(target, "阶段")
				art = target
			}
			node := ui.ButtonBase().Style(s.Width(112), s.Padding(0), s.Radius(11), s.Background(bg)).Children(func() {
				ui.Column().Style(s.Width(s.Fill), s.Padding(9, 10), s.Gap(3), s.Align(s.Center)).Children(func() {
					if art != nil {
						a.catalogPicture(art, 48, 48)
					} else {
						ui.Box().Style(s.Width(48), s.Height(48))
					}
					ui.Text(name).Style(s.FontSize(12.5), s.FontWeight(s.Bold), s.NoWrap(true))
					if stage != "" {
						ui.Text(stage).Style(s.FontSize(10.5), s.TextColor(a.pal.muted), s.NoWrap(true))
					}
				})
			})
			if !current && art != nil {
				node.Style(ui.Animate(cardHoverMotion), s.Cursor(s.CursorPointer), s.Hover(s.Background(a.pal.hover), s.Translate(0, -1)))
				node.OnClick(func() { a.showCatalogDetails(art.ID) })
			} else {
				node.Style(s.Cursor(s.CursorDefault))
			}
			if index == len(chain)-1 {
				continue
			}
			ui.Column().Style(s.Width(56), s.Gap(2), s.Align(s.Center)).Children(func() {
				if step.Level > 0 {
					ui.Textf("Lv.%d", step.Level).Style(s.FontSize(10), s.FontWeight(s.Bold), s.NoWrap(true), s.Padding(1, 6), s.Radius(999), s.BorderWidth(1), s.BorderColor(a.pal.line), s.Background(a.pal.paper))
				}
				ui.Text("→").Style(s.FontSize(14), s.TextColor(a.pal.muted))
				if step.Material != "" {
					ui.Text(step.Material).Style(s.FontSize(10), s.TextColor(a.pal.muted), s.NoWrap(true), s.Ellipsis(step.Material))
				}
			})
		}
	})
}

// catalogDetailFields 是「图鉴资料」：16 个 facet 加上捕捉地图、野外等级、
// 工种评分、牧场每日期望、骑乘速度，两列一格摊开。
func (a *nativeApp) catalogDetailFields(item *nativeCatalogItem) {
	fields := [][2]string{}
	for _, name := range nativeCatalogFacetOrder {
		if name == "捕捉地图" && len(item.CaptureRegions) > 0 {
			parts := make([]string, 0, len(item.CaptureRegions))
			for _, region := range item.CaptureRegions {
				if label := catalogRegionLabel(region); label != "" {
					parts = append(parts, label)
				}
			}
			if len(parts) > 0 {
				fields = append(fields, [2]string{name, strings.Join(parts, "、")})
				continue
			}
		}
		values := item.Facets[name]
		if len(values) == 0 {
			continue
		}
		fields = append(fields, [2]string{name, strings.Join(values, " · ")})
	}
	if len(item.CaptureRegions) > 0 && item.WildLevel != "" {
		fields = append(fields, [2]string{"野外等级", item.WildLevel})
	}
	if len(item.Labor) > 0 {
		parts := make([]string, 0, len(item.Labor))
		for _, labor := range item.Labor {
			minVal, maxVal := a.adjustedLaborRange(labor.Min, labor.Max)
			parts = append(parts, fmt.Sprintf("%s %s–%s", labor.Name, trimNumber(minVal), trimNumber(maxVal)))
		}
		fields = append(fields, [2]string{"工种评分", strings.Join(parts, " · ")})
	}
	if len(item.Ranch) > 0 {
		parts := make([]string, 0, len(item.Ranch))
		for _, ranch := range item.Ranch {
			parts = append(parts, fmt.Sprintf("%s %s", ranch.Name, trimNumber(ranch.ExpectedPerDay)))
		}
		fields = append(fields, [2]string{"牧场每日期望", strings.Join(parts, " · ")})
	}
	if item.Mount != nil {
		fields = append(fields, [2]string{"骑乘速度", fmt.Sprintf("%s–%s", trimNumber(item.Mount.Min), trimNumber(item.Mount.Max))})
	}

	a.catalogSectionTitle("图鉴资料")
	ui.Column().Style(s.Width(s.Fill), s.Gap(1), s.Radius(14), s.Background(a.pal.line), s.Overflow(s.Clip), s.Margin(0, 0, 24, 0)).
		Children(func() {
			for i := 0; i < len(fields); i += 2 {
				ui.Row().Style(s.Width(s.Fill), s.Gap(1), s.Align(s.Stretch)).Children(func() {
					a.catalogFieldCell(fields[i][0], fields[i][1])
					if i+1 < len(fields) {
						a.catalogFieldCell(fields[i+1][0], fields[i+1][1])
					}
				})
			}
		})
}

func (a *nativeApp) catalogFieldCell(label, value string) {
	ui.Box().Style(s.Grow(1), s.Basis(0), s.MinWidth(0), s.Background(a.pal.surface), s.Padding(8, 10)).Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.Gap(3)).Children(func() {
			ui.Text(label).Style(s.FontSize(12), s.TextColor(a.pal.muted), s.NoWrap(true))
			ui.Text(value).Style(s.Width(s.Fill), s.FontSize(13))
		})
	})
}

// catalogDetailStrength 是「强度」分区：协战 / 奇波对决两张卡。
func (a *nativeApp) catalogDetailStrength(item *nativeCatalogItem) bool {
	ratings := a.ratings[item.ID]
	if len(ratings) == 0 {
		return false
	}
	type entry struct {
		label  string
		rating nativeRating
		ok     bool
	}
	entries := []entry{
		{label: "奇波对决", rating: ratings["duel"], ok: ratings["duel"].Tier != ""},
		{label: "协战", rating: ratings["coop"], ok: ratings["coop"].Tier != ""},
	}
	if !entries[0].ok && !entries[1].ok {
		return false
	}
	a.catalogSectionTitle("强度")
	ui.Row().Style(s.Width(s.Fill), s.Gap(9), s.Margin(0, 0, 24, 0), s.Align(s.Start)).Children(func() {
		for _, e := range entries {
			label := e.label
			rating := e.rating
			ok := e.ok
			ui.Column().Style(s.Grow(1), s.BorderWidth(1), s.BorderColor(a.pal.line), s.Radius(10), s.Padding(11, 12), s.Gap(0)).Children(func() {
				ui.Row().Style(s.Width(s.Fill), s.Align(s.End), s.Justify(s.SpaceBetween), s.Gap(8)).Children(func() {
					ui.Text(label).Style(s.FontSize(13), s.FontWeight(s.Bold))
					if ok {
						a.cardBadgeModel(cardBadgeModel{Text: tierText(label, rating), Tier: rating.Tier})
					} else {
						ui.Text("暂无").Style(s.FontSize(12), s.TextColor(a.pal.muted))
					}
				})
				if ok {
					if rating.Note != "" {
						ui.Text(rating.Note).Style(s.FontSize(13), s.Margin(6, 0, 0, 0))
					}
					ui.Row().Style(s.Width(s.Fill), s.Justify(s.SpaceBetween), s.Margin(7, 0, 0, 0)).Children(func() {
						ui.Text(rating.Scope).Style(s.FontSize(12), s.TextColor(a.pal.muted))
						a.catalogLink("查看来源 ↗", rating.Source, 12)
					})
				}
			})
		}
	})
	return true
}

// catalogDetailTeams 是「适配队伍」：只列包含这只奇波（或它的可替换位）的队伍。
func (a *nativeApp) catalogDetailTeams(item *nativeCatalogItem) {
	matches := make([]nativeTeam, 0, len(a.teams))
	for _, team := range a.teams {
		for _, slot := range team.Slots {
			if slot.Kibo == item.ID || nativeContains(slot.Alternatives, item.ID) {
				matches = append(matches, team)
				break
			}
		}
	}
	if len(matches) == 0 {
		return
	}
	a.catalogSectionTitle("适配队伍")
	ui.Column().Style(s.Width(s.Fill), s.Gap(9), s.Margin(0, 0, 24, 0)).Children(func() {
		for _, team := range matches {
			a.catalogTeamCard(team, item.ID)
		}
	})
}

func (a *nativeApp) catalogTeamCard(team nativeTeam, currentID string) {
	mode := "协战"
	if team.Mode == "duel" {
		mode = "奇波对决"
	}
	ui.Column().Style(s.Width(s.Fill), s.BorderWidth(1), s.BorderColor(a.pal.line), s.Radius(10), s.Padding(11, 12)).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.End), s.Justify(s.SpaceBetween), s.Gap(8)).Children(func() {
			ui.Text(team.Name).Style(s.FontSize(13), s.FontWeight(s.Bold))
			ui.Text(mode).Style(s.FontSize(12), s.TextColor(a.pal.muted))
		})
		ui.Row().Style(s.Width(s.Fill), s.Gap(6), s.Margin(8, 0, 8, 0)).Children(func() {
			for _, slot := range team.Slots {
				active := slot.Kibo == currentID || nativeContains(slot.Alternatives, currentID)
				bg := a.pal.surface
				if active {
					bg = a.pal.accentSoft
				}
				slot := slot
				ui.Column().Style(s.Grow(1), s.Background(bg), s.Radius(6), s.Padding(7, 8), s.Gap(3)).Children(func() {
					ui.Text(fallback(slot.Character, fallback(slot.Position, "暂无"))).Style(s.FontSize(11), s.TextColor(a.pal.muted), s.NoWrap(true))
					ui.Text(a.catalogNameByID(slot.Kibo)).Style(s.FontSize(13), s.FontWeight(s.Bold), s.NoWrap(true))
					if len(slot.Alternatives) > 0 {
						names := make([]string, 0, len(slot.Alternatives))
						for _, id := range slot.Alternatives {
							names = append(names, a.catalogNameByID(id))
						}
						ui.Text("可替换："+strings.Join(names, "、")).Style(s.FontSize(11), s.TextColor(a.pal.muted), s.NoWrap(true))
					}
				})
			}
		})
		ui.Row().Style(s.Width(s.Fill), s.Justify(s.SpaceBetween)).Children(func() {
			scope := team.Scope
			if team.Mode == "duel" {
				scope += " · 队员为奇波"
			}
			ui.Text(scope).Style(s.FontSize(12), s.TextColor(a.pal.muted))
			a.catalogLink("查看来源 ↗", team.Source, 12)
		})
	})
}

func (a *nativeApp) catalogNameByID(id string) string {
	if item := a.catalogItemByID(id); item != nil {
		return item.Name
	}
	return "暂无"
}

func firstFacet(item *nativeCatalogItem, name string) string {
	if values := item.Facets[name]; len(values) > 0 {
		return values[0]
	}
	return ""
}

func tierText(label string, rating nativeRating) string {
	text := label + " " + rating.Tier
	if rating.Variant != "" {
		text += " · " + rating.Variant
	}
	return text
}

func catalogRegionLabel(region nativeCatalogRegion) string {
	if len(region.Locations) == 0 {
		return region.Name
	}
	parts := make([]string, 0, len(region.Locations))
	for _, location := range region.Locations {
		parts = append(parts, region.Name+"·"+location)
	}
	return strings.Join(parts, "、")
}

func trimNumber(value float64) string {
	if value == float64(int64(value)) {
		return fmt.Sprintf("%d", int64(value))
	}
	return strings.TrimRight(strings.TrimRight(fmt.Sprintf("%.2f", value), "0"), ".")
}
