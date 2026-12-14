package app

import (
	"fmt"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const (
	guideGridGap = 12
	guideMinCard = 320
	guideColumns = 3
)

// catalogGuideContent 是「家园配置」分区：上面是劳作 / 牧场两个 tab，下面是内容网格。
func (a *nativeApp) catalogGuideContent() {
	c := ui.Current()
	if a.guides == nil {
		a.catalogPanelPlaceholder("家园配置")
		return
	}
	owned := a.guideOwnedCounts()
	width := c.Size().Get().Width
	avail := width - 80
	columns := int((avail + guideGridGap) / (guideMinCard + guideGridGap))
	if columns < 1 {
		columns = 1
	}
	if columns > 4 {
		columns = 4
	}
	cardWidth := (avail - float32(columns-1)*guideGridGap) / float32(columns)
	scrollKey := "catalog:guide:labor"
	if a.catalogState.guideTab == 1 {
		scrollKey = "catalog:guide:ranch"
	}
	ui.ScrollView().TrackScroll(a.scrollState(scrollKey)).Style(s.Grow(1)).Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.Gap(14), s.Padding(16, 0, 36, 0)).Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(12)).Children(func() {
				a.catalogSegmented(a.catalogState.guideTab, []catalogSegment{
					{Label: a.guides.Homestead.Title},
					{Label: a.guideRanchLabel()},
				}, func(i int) {
					a.catalogState.guideTab = i
					a.invalidate()
				})
				if status := a.guideHomeStatus(); status != "" {
					ui.Text(status).Style(s.FontSize(12.5), s.TextColor(a.pal.muted))
				}
			})
			if a.catalogState.guideTab == 1 {
				a.guideRanchContent(owned, columns, cardWidth)
				return
			}
			a.guideHomesteadContent(owned, columns, cardWidth)
		})
	})
}

// guideRanchLabel 把牧场上限拼进 tab 文案，旧版就是这么写的。
func (a *nativeApp) guideRanchLabel() string {
	ranch := a.guides.Ranch
	if a.pets == nil {
		return ranch.Title
	}
	_, observed, _ := a.guideRanchOccupancy()
	if limit := exportedStationLimit(a.pets.PastureLimit, observed); limit > 0 {
		return fmt.Sprintf("%s（%d+1）", ranch.Title, limit)
	}
	if observed > 0 {
		return fmt.Sprintf("%s（≥%d 个产出位）", ranch.Title, observed)
	}
	return ranch.Title
}

func (a *nativeApp) guideHomeStatus() string {
	parts := []string{}
	if lv := a.currentPlayerLevel(); lv > 0 {
		parts = append(parts, fmt.Sprintf("星识 Lv.%d", lv))
	}
	if a.pets == nil {
		return strings.Join(parts, " · ")
	}
	if a.pets.HomeLV > 0 {
		parts = append(parts, fmt.Sprintf("家园 Lv.%d", a.pets.HomeLV))
	}
	used := -1
	if a.pets.HomeStationedCount != nil {
		used = *a.pets.HomeStationedCount
	}
	limit := exportedStationLimit(a.pets.HomeLaborLimit, used)
	if limit == 0 {
		limit = exportedStationLimit(a.pets.HomeStationedLimit, used)
	}
	if limit > 0 {
		if used >= 0 {
			parts = append(parts, fmt.Sprintf("驻扎 %d/%d", used, limit))
		} else {
			parts = append(parts, fmt.Sprintf("驻扎上限 %d 只", limit))
		}
	}
	return strings.Join(parts, " · ")
}

func exportedStationLimit(value, minimum int) int {
	if value > 0 && value >= minimum {
		return value
	}
	return 0
}

// guideOwnedCounts 统计每种奇波在仓库里的个体数，用来挂「已有 N」。
func (a *nativeApp) guideOwnedCounts() map[int]int {
	out := map[int]int{}
	if a.pets == nil {
		return out
	}
	for _, pet := range a.pets.Pets {
		out[pet.PetID]++
	}
	return out
}

// guideRanchOccupancy 读牧场记录：产出位数量、观察到的最大位次、采集位是否已驻。
func (a *nativeApp) guideRanchOccupancy() (used int, observed int, collector bool) {
	if a.pets == nil || len(a.pets.Ranches) == 0 {
		return 0, 0, false
	}
	ranch := a.pets.Ranches[0]
	used = len(ranch.ProductPets)
	observed = used
	for _, slot := range ranch.ProductPets {
		if slot.Slot > observed {
			observed = slot.Slot
		}
	}
	collector = ranch.HarvestPetGUID != "" && ranch.HarvestPetGUID != "0"
	return
}

func (a *nativeApp) guideOverview(title string, paragraphs, pills []string) {
	ui.Column().Style(s.Width(s.Fill), s.BorderWidth(1), s.BorderColor(a.pal.line), s.Radius(16), s.Background(a.pal.paper), s.Padding(16, 18), s.Gap(8)).Children(func() {
		ui.Text(title).Style(s.FontSize(18), s.FontWeight(s.Bold))
		for _, text := range paragraphs {
			if strings.TrimSpace(text) == "" {
				continue
			}
			ui.Text(text).Style(s.FontSize(12), s.TextColor(a.pal.muted), s.LineHeight(1.55))
		}
		if len(pills) > 0 {
			ui.Row().Style(s.Width(s.Fill), s.Gap(6), s.Margin(2, 0, 0, 0)).Children(func() {
				for _, text := range pills {
					ui.Text(text).Style(s.FontSize(12), s.FontWeight(s.Bold), s.TextColor(a.pal.accent), s.Padding(4, 10), s.Radius(999), s.Background(a.pal.accentSoft))
				}
			})
		}
	})
}

// guideGrid 按固定列数排卡片，最后一行补空位撑住宽度。
func (a *nativeApp) guideGrid(cards []func(), columns int, cardWidth float32) {
	ui.Column().Style(s.Width(s.Fill), s.Gap(guideGridGap)).Children(func() {
		for i := 0; i < len(cards); i += columns {
			ui.Row().Style(s.Width(s.Fill), s.Gap(guideGridGap), s.Align(s.Stretch)).Children(func() {
				end := i + columns
				if end > len(cards) {
					end = len(cards)
				}
				for _, card := range cards[i:end] {
					card := card
					ui.Box().Style(s.Width(cardWidth)).Children(func() { card() })
				}
				for fill := end; fill < i+columns; fill++ {
					ui.Box().Style(s.Width(cardWidth))
				}
			})
		}
	})
}

func (a *nativeApp) guideCard(collector bool, body func()) {
	border := a.pal.line
	background := a.pal.paper
	if collector {
		border = mixColor(a.pal.accent, a.pal.line, 0.42)
		background = mixColor(a.pal.accentSoft, a.pal.paper, 0.32)
	}
	ui.Column().Style(s.Width(s.Fill), s.BorderWidth(1), s.BorderColor(border), s.Radius(14), s.Background(background), s.Padding(14, 16), s.Gap(10)).Children(body)
}

func mixColor(over, under s.Color, weight float32) s.Color {
	blend := func(a, b uint8) uint8 { return uint8(float32(a)*weight + float32(b)*(1-weight)) }
	return s.RGBA(blend(over.R, under.R), blend(over.G, under.G), blend(over.B, under.B), 1)
}

func (a *nativeApp) guideCardHead(title, note, badge string, accentBadge bool) {
	a.guideCardHeadWithTip(title, note, badge, "", accentBadge)
}

func (a *nativeApp) guideCardHeadWithTip(title, note, badge, badgeTip string, accentBadge bool) {
	ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(8)).Children(func() {
		ui.Row().Style(s.Align(s.End), s.Gap(8), s.Overflow(s.Clip)).Children(func() {
			ui.Text(title).Style(s.FontSize(15), s.FontWeight(s.Bold), s.NoWrap(true))
			if note != "" {
				ui.Text(note).Style(s.FontSize(15), s.FontWeight(s.Bold), s.TextColor(a.pal.accent), s.NoWrap(true))
			}
		})
		if badge != "" {
			a.guideBadgeWithTip(badge, badgeTip, accentBadge)
		}
	})
}

func (a *nativeApp) guideBadge(text string, accent bool) {
	a.guideBadgeWithTip(text, "", accent)
}

func (a *nativeApp) guideBadgeWithTip(text, tip string, accent bool) {
	background := a.pal.surface
	color := a.pal.muted
	if accent {
		background = a.pal.accentSoft
		color = a.pal.accent
	}
	el := ui.Text(text).Style(s.FontSize(11), s.FontWeight(s.Bold), s.TextColor(color), s.NoWrap(true), s.Padding(2, 8), s.Radius(999), s.Background(background))
	if tip != "" {
		el.Tooltip(tip)
	}
}

func (a *nativeApp) guideKibos(ids []string, owned map[int]int) {
	ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Gap(6)).Children(func() {
		for _, id := range ids {
			a.guideKibo(id, owned)
		}
	})
}

// guideKibo 是一颗物种按钮：立绘 + 名字 + 绿色「已有 N」，点开图鉴详情。
func (a *nativeApp) guideKibo(id string, owned map[int]int) {
	item := a.catalogItemByID(id)
	if item == nil {
		return
	}
	count := owned[item.PetIDValue()]
	button := ui.ButtonBase().Style(s.Padding(4, 9, 4, 5), s.Radius(10), s.BorderWidth(1), s.BorderColor(a.pal.line), s.Background(a.pal.surface), s.Align(s.Center), s.Gap(6), s.Hover(s.BorderColor(a.pal.accent), s.Background(a.pal.accentSoft))).Children(func() {
		a.catalogPicture(item, 28, 28)
		ui.Text(item.Name).Style(s.FontSize(12.5), s.FontWeight(s.Bold), s.NoWrap(true))
		if count > 0 {
			ui.Textf("已有 %d", count).Style(s.FontSize(10.5), s.FontWeight(s.Bold), s.NoWrap(true), s.TextColor(s.Hex("#2f6b47")), s.Padding(1, 5), s.Radius(5), s.Background(s.Hex("#e4f0e8")))
		}
	})
	button.OnClick(func() {
		a.showCatalogDetails(id)
	})
}

func (a *nativeApp) guideReason(text string) {
	if text == "" {
		return
	}
	ui.Text(text).Style(s.FontSize(12.5), s.TextColor(a.pal.muted), s.LineHeight(1.55))
}

func (a *nativeApp) guideMetrics(rows [][2]string) {
	ui.Column().Style(s.Width(s.Fill), s.Background(a.pal.surface), s.Radius(9), s.Padding(8, 10), s.Gap(4)).Children(func() {
		for _, row := range rows {
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Baseline), s.Gap(8)).Children(func() {
				ui.Box().Style(s.Width(56)).Children(func() {
					ui.Text(row[0]).Style(s.FontSize(11.5), s.TextColor(a.pal.muted), s.NoWrap(true))
				})
				ui.Text(row[1]).Style(s.FontSize(12), s.Grow(1), s.NoWrap(true), s.Ellipsis(row[1]))
			})
		}
	})
}

// ---------------------------------------------------------------- 牧场 tab

func (a *nativeApp) guideRanchContent(owned map[int]int, columns int, cardWidth float32) {
	ranch := a.guides.Ranch
	used, observed, collectorUsed := a.guideRanchOccupancy()
	limit := 0
	if a.pets != nil {
		limit = exportedStationLimit(a.pets.PastureLimit, observed)
	}
	slots := limit
	if slots == 0 {
		slots = observed
	}
	if slots == 0 {
		slots = len(ranch.Groups) * 3
	}
	plan := a.guideRanchPlan(ranch.Groups, slots)

	hasRanch := a.pets != nil && len(a.pets.Ranches) > 0
	capacity := ""
	switch {
	case limit > 0 && hasRanch:
		capacity = fmt.Sprintf("产出位已驻扎 %d/%d 只", used, limit)
	case limit > 0:
		capacity = fmt.Sprintf("产出位上限 %d 只", limit)
	case hasRanch:
		capacity = fmt.Sprintf("产出位已驻扎 %d 只 · 上限未导出", used)
		if observed > 0 {
			capacity += fmt.Sprintf("（至少 %d 位）", observed)
		}
	default:
		capacity = "载入牧场记录后显示驻扎数量，当前为基础参考配置。"
	}
	productCount := 0
	seen := map[string]bool{}
	for _, allocation := range plan {
		if allocation.Count == 0 {
			continue
		}
		for _, product := range allocation.Products {
			if !seen[product.Name] {
				seen[product.Name] = true
				productCount++
			}
		}
	}
	pills := []string{fmt.Sprintf("%d 个基础位 · 覆盖 %d 种产物", planBase(plan), productCount)}
	if flex := planFlex(plan); flex > 0 {
		pills = append(pills, fmt.Sprintf("%d 个弹性位 · 默认分给奶、蛋、原石、蜜汁", flex))
	}
	pills = append(pills, "日产按图鉴基础产量计算")

	collectorBadge := "全牧场提效"
	if hasRanch {
		collectorBadge = fmt.Sprintf("采集位 %d/1", boolToInt(collectorUsed))
	}

	a.guideOverview(a.guideRanchLabel(), []string{capacity}, pills)

	// 采集位在 main 里是 guide-content 的直接子卡，横跨整行；只有排班卡进网格。
	a.guideCard(true, func() {
		a.guideCardHead(ranch.Collector.Title, "", collectorBadge, true)
		a.guideKibos(ranch.Collector.Kibos, owned)
		a.guideReason(ranch.Collector.Reason)
	})
	cards := make([]func(), 0, len(plan))
	for _, allocation := range plan {
		allocation := allocation
		cards = append(cards, func() {
			badge := fmt.Sprintf("%d 只", allocation.Count)
			if allocation.Extra > 0 {
				badge = fmt.Sprintf("%d 只（含弹性 +%d）", allocation.Count, allocation.Extra)
			}
			a.guideCard(false, func() {
				a.guideCardHead(allocation.Group.Name, "", badge, false)
				a.guideKibos(allocation.Group.Kibos, owned)
				a.guideMetrics([][2]string{
					{"单只日产", guideDailyText(allocation.Products, 1)},
					{"合计日产", guideDailyText(allocation.Products, allocation.Count)},
				})
				a.guideReason(allocation.Group.Reason)
			})
		})
	}
	a.guideGrid(cards, columns, cardWidth)
}

type guideRanchAllocation struct {
	Group    nativeRanchGroup
	Count    int
	Extra    int
	Products []nativeCatalogRanch
}
