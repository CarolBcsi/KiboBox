package app

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func catalogGridWidth(viewWidth float32) float32 {
	// MyGo 的滚动条覆盖内容。这里单独预留 main 的稳定滚动条宽度。
	return max32(1, viewWidth-2*catalogPageInset-catalogScrollbarGutter)
}

// catalogGrid 按行铺卡片。用 Scroll 而不是虚拟 List：List 量到的高度是整窗，
// 在自己的容器里会被上下居中，首行美术区就被顶出去了。
func (a *nativeApp) catalogGrid(items []nativeCatalogItem) {
	available := catalogGridWidth(a.contentWidth())
	columns := catalogColumns(available)
	cardWidth := (available - float32(columns-1)*catalogCardGap) / float32(columns)
	ui.ScrollView().TrackScroll(a.scrollState("catalog:grid")).Style(s.Grow(1)).Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.Gap(catalogCardGap), s.Padding(8, catalogScrollbarGutter, 30, 0)).Children(func() {
			for start := 0; start < len(items); start += columns {
				begin := start
				ui.Row().Style(s.Width(s.Fill), s.Gap(catalogCardGap), s.Align(s.Stretch)).Children(func() {
					for i := begin; i < begin+columns && i < len(items); i++ {
						a.catalogCard(&items[i], cardWidth)
					}
				})
			}
		})
	})
}

// catalogColumns 对应 main 的 repeat(auto-fill, minmax(175px, 1fr))：列数只由
// 可用宽度决定，不设上限。
func catalogColumns(avail float32) int {
	columns := int((avail + catalogCardGap) / (cardMinWidth + catalogCardGap))
	if columns < 1 {
		columns = 1
	}
	return columns
}

func (a *nativeApp) catalogCard(item *nativeCatalogItem, width float32) {
	model := a.catalogCardModel(item)
	model.Badges = a.catalogTierBadges(item)
	if spec := nativeCatalogSortSpec(a.catalogState.sortKey); spec != nil && len(model.Summary) >= 2 {
		val := "—"
		if score, ok := a.catalogScore(item); ok {
			val = trimNumber(score)
		}
		model.Summary[1] = cardSummaryRow{Label: a.catalogState.sortKey, Value: val}
	}
	a.cardView(model, width, a.catalogState.selected == item.ID, func() {
		a.showCatalogDetails(item.ID)
	})
}

// catalogTierBadges 把强度口径折成卡片上的徽章文本，T0 与 T1 分开配色。
func (a *nativeApp) catalogTierBadges(item *nativeCatalogItem) []cardBadgeModel {
	rating := a.ratings[item.ID]
	if len(rating) == 0 {
		return nil
	}
	out := []cardBadgeModel{}
	for _, mode := range []struct{ key, label string }{{"duel", "奇波对决"}, {"coop", "协战"}} {
		value, ok := rating[mode.key]
		if !ok || value.Tier == "" {
			continue
		}
		text := mode.label + " " + value.Tier
		if value.Variant != "" {
			text += " · " + value.Variant
		}
		out = append(out, cardBadgeModel{Text: text, Tier: value.Tier})
	}
	return out
}

// catalogTable 是「列表」视图：旧版那张七列表格，选了排序字段时右侧多一列数值。
func (a *nativeApp) catalogTable(items []nativeCatalogItem) {
	spec := nativeCatalogSortSpec(a.catalogState.sortKey)
	const (
		colNumber = 60
		colName   = 200
		colTier   = 150
		colElem   = 60
		colDuel   = 130
		colLabor  = 120
	)
	ui.ScrollView().TrackScroll(a.scrollState("catalog:table")).Style(s.Grow(1)).Children(func() {
		ui.Column().Style(s.Width(s.Fill)).Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.Height(34), s.Padding(0, 8), s.Gap(10), s.Align(s.Center), s.BorderColor(a.pal.line), s.BorderWidth(0, 0, 1, 0)).Children(func() {
				a.catalogCellText("编号", colNumber, true)
				a.catalogCellText("名称", colName, true)
				a.catalogCellText("强度", colTier, true)
				a.catalogCellText("元素", colElem, true)
				a.catalogCellText("对决标签", colDuel, true)
				a.catalogCellText("家园工种", colLabor, true)
				a.catalogCellText("捕捉地图", 0, true)
				if spec != nil {
					a.catalogCellText(a.catalogState.sortKey, 96, true)
				}
			})
			for i := range items {
				a.catalogTableRow(&items[i], spec, colNumber, colName, colTier, colElem, colDuel, colLabor)
			}
			ui.Box().Style(s.Width(s.Fill), s.Height(10))
		})
	})
}

func (a *nativeApp) catalogCellText(text string, width float32, header bool) {
	if width > 0 {
		ui.Box().Style(s.Width(width)).Children(func() {
			if header {
				ui.Text(text).Style(s.FontSize(11), s.TextColor(a.pal.muted), s.Ellipsis(text))
				return
			}
			ui.Text(text).Style(s.FontSize(12), s.Ellipsis(text))
		})
		return
	}
	if header {
		ui.Text(text).Style(s.FontSize(11), s.TextColor(a.pal.muted), s.Grow(1))
		return
	}
	ui.Text(text).Style(s.FontSize(12), s.Grow(1), s.Ellipsis(text))
}

func (a *nativeApp) catalogTableRow(item *nativeCatalogItem, spec *nativeCatalogSort, colNumber, colName, colTier, colElem, colDuel, colLabor float32) {
	selected := a.catalogState.selected == item.ID
	rowBG := a.pal.paper
	if selected {
		rowBG = a.pal.accentSoft
	}
	rowAttrs := []s.Attr{s.Width(s.Fill), s.Height(42), s.Padding(0, 8), s.Background(rowBG), s.BorderColor(a.pal.line), s.Align(s.Center), s.Gap(10), s.BorderWidth(0, 0, 1, 0)}
	if !selected {
		rowAttrs = append(rowAttrs, s.Hover(s.Background(a.pal.hover)))
	}
	b := ui.ButtonBase().Style(rowAttrs...).Children(func() {
		ui.Box().Style(s.Width(colNumber)).Children(func() {
			ui.Text(item.Number).Style(s.FontSize(12), s.TextColor(a.pal.muted), s.NoWrap(true))
		})
		ui.Box().Style(s.Width(colName), s.Overflow(s.Clip)).Children(func() {
			ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
				a.image(nativeCatalogArtPath(*item), 26, 26, nativeInitial(item.Name))
				ui.Text(item.Name).Style(s.FontSize(13), s.FontWeight(s.Bold), s.Ellipsis(item.Name))
			})
		})
		ui.Box().Style(s.Width(colTier)).Children(func() {
			badges := a.catalogTierBadges(item)
			if len(badges) == 0 {
				ui.Text("—").Style(s.FontSize(12), s.TextColor(a.pal.muted))
				return
			}
			ui.Row().Style(s.Gap(4), s.Align(s.Center)).Children(func() {
				for _, badge := range badges {
					a.cardBadgeModel(badge)
				}
			})
		})
		a.catalogCellText(nativeJoin(item.Facets["元素"], " · "), colElem, false)
		a.catalogCellText(nativeJoin(item.Facets["对决标签"], " · "), colDuel, false)
		a.catalogCellText(nativeJoin(item.Facets["家园工种"], " · "), colLabor, false)
		a.catalogCellText(fallback(nativeJoin(item.Facets["捕捉地图"], " · "), "—"), 0, false)
		if spec != nil {
			text := "—"
			if value, ok := a.catalogScore(item); ok {
				text = nativeFloat(value)
			}
			ui.Box().Style(s.Width(96)).Children(func() {
				ui.Text(text).Style(s.FontSize(12), s.NoWrap(true))
			})
		}
	})
	b.OnClick(func() {
		a.showCatalogDetails(item.ID)
	})
	_ = selected
}

// catalogDetailContent 是图鉴详情的正文，图鉴详情弹层和星结补漏的弹层共用。
func (a *nativeApp) catalogDetailContent(item *nativeCatalogItem) {
	a.detailHeader(nativeCatalogArtPath(*item), item.Name, "#"+item.Number, nativeInitial(item.Name))
	ui.ScrollView().TrackScroll(a.scrollState("catalog-detail:" + item.ID)).Style(s.Grow(1)).Children(func() {
		ui.Column().Style(s.Gap(10)).Children(func() {
			for _, key := range nativeCatalogFacetOrder {
				values := item.Facets[key]
				if len(values) == 0 {
					continue
				}
				ui.Column().Style(s.Gap(3)).Children(func() {
					ui.Text(key).Style(s.FontSize(10), s.TextColor(a.pal.muted))
					ui.Text(nativeJoin(values, " · ")).Style(s.FontSize(12), s.LineHeight(1.45))
				})
			}
		})
	})
}
