package app

import (
	"sort"
	"strconv"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func (a *nativeApp) catalogPage() {
	a.catalogInit()
	items := a.catalogVisibleItems()
	subSig := ui.NewSignal(a.catalogState.subview)
	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Padding(14, catalogPageInset, 0, catalogPageInset), s.Gap(14)).Children(func() {
		ui.Dynamic(func() {
			_ = subSig.Get()
			a.catalogHero(subSig)
		})
		a.innerSwap(subSig, true, 14, func(subview int) {
			switch subview {
			case 1:
				a.catalogCounterPanel()
			case 2:
				a.catalogGuidePanel()
			default:
				a.catalogFilterCard()
				a.catalogResultBar(len(items))
				if len(items) == 0 {
					a.emptyState("没有匹配的奇波，试试放宽筛选条件。")
					return
				}
				if a.catalogState.view == 1 {
					a.catalogTable(items)
				} else {
					a.catalogGrid(items)
				}
			}
		})
	})
}

// catalogHero switches between the three catalog sections.
func (a *nativeApp) catalogHero(subSig *ui.Signal[int]) {
	ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(12)).Children(func() {
		a.catalogSegmented(a.catalogState.subview, []catalogSegment{
			{Label: "奇波一览"}, {Label: "属性克制"}, {Label: "家园配置"},
		}, func(i int) {
			if i > a.catalogState.subview {
				a.innerDirection = -1
			} else if i < a.catalogState.subview {
				a.innerDirection = 1
			}
			a.catalogState.subview = i
			subSig.Set(i)
		})
	})
}

type catalogSegment struct {
	Label    string
	Count    string
	Disabled bool
}

// catalogSegmented 是旧版 .views：surface 轨道、圆角 14、内 3px，
// 选中项是纸白底 + accent 字 + 加粗，hover 出灰底并把字压成墨色。
func (a *nativeApp) catalogSegmented(selected int, items []catalogSegment, onSelect func(int)) {
	group := "catalog-seg"
	for _, item := range items {
		group += "|" + item.Label
	}
	track, thumb := settingsSegColors(a.dark, a.pal)
	ui.Row().Style(s.Background(track), s.Radius(radiusCard), s.Padding(3), s.Gap(3), s.Align(s.Center)).Children(func() {
		for i := range items {
			index := i
			item := items[index]
			active := selected == index && !item.Disabled
			attrs := []s.Attr{s.Height(30), s.Padding(0, 11), s.Radius(radiusControl), s.Align(s.Center), s.Gap(4), s.Position(s.Relative)}
			var b ui.Element
			if item.Disabled {
				attrs = append(attrs, s.Background(s.RGBA(0, 0, 0, 0)), s.Opacity(0.45), s.Cursor(s.CursorDefault))
				b = ui.ButtonBase().Style(attrs...)
			} else {
				if active {
					attrs = append(attrs, s.Background(s.RGBA(0, 0, 0, 0)))
				} else {
					attrs = append(attrs, s.Hover(s.Background(a.pal.hover), s.TextColor(a.pal.ink)))
				}
				b = motionButton().Key("catalog-seg-" + item.Label).Style(attrs...)
			}
			b.Children(func() {
				if active {
					a.selectionPill(group, radiusControl, thumb, selectionPillMotion, s.Shadow(pillIndicatorShadow)).Key("pill")
				}
				labelColor := a.pal.muted
				if active {
					labelColor = a.pal.accent
				}
				labelAttrs := []s.Attr{s.Position(s.Relative), s.ZIndex(1), s.FontSize(13), s.TextColor(labelColor), s.NoWrap(true)}
				if active {
					labelAttrs = append(labelAttrs, s.FontWeight(s.Bold))
				}
				ui.Text(item.Label).Key("label").Style(labelAttrs...)
				if item.Count != "" {
					countColor := a.pal.muted
					if active {
						countColor = a.pal.accent
					}
					ui.Text(item.Count).Style(s.Position(s.Relative), s.ZIndex(1), s.FontSize(11), s.TextColor(countColor), s.NoWrap(true))
				}
			})
			b.OnClick(func() {
				if !item.Disabled {
					onSelect(index)
				}
			})
		}
	})
}

func (a *nativeApp) catalogPanelPlaceholder(title string) {
	ui.Box().Style(s.Width(s.Fill), s.Background(a.pal.paper), s.BorderWidth(1), s.BorderColor(a.pal.line), s.Radius(17), s.Padding(20)).Children(func() {
		ui.Column().Style(s.Gap(6)).Children(func() {
			ui.Text(title).Style(s.FontSize(16), s.FontWeight(s.Bold))
			ui.Text("这一块随后迁移，先不动。").Style(s.FontSize(12), s.TextColor(a.pal.muted))
		})
	})
}

func (a *nativeApp) catalogCounterPanel() {
	a.catalogCounterTable()
}

func (a *nativeApp) catalogGuidePanel() {
	if a.guides == nil {
		a.catalogPanelPlaceholder("家园配置")
		return
	}
	a.catalogGuideContent()
}

// catalogFilterCard 是筛选卡：左半按行铺 facet 按钮，右半是搜索、重置、配置筛选。
func (a *nativeApp) catalogFilterCard() {
	const (
		toolsWidth float32 = 452
		gap        float32 = 8
	)
	width := a.contentWidth()
	cardInner := width - 72 - 30
	available := cardInner - toolsWidth - 12
	type facetButton struct {
		name   string
		width  float32
		values string
		active bool
	}
	buttons := make([]facetButton, 0, len(a.catalogState.layout))
	extras := 0
	for index, facet := range a.catalogState.layout {
		if !facet.Visible {
			continue
		}
		values := ""
		selected := a.catalogState.selection[facet.Name]
		if len(selected) > 0 {
			list := make([]string, 0, len(selected))
			for value := range selected {
				list = append(list, value)
			}
			sort.Strings(list)
			values = strings.Join(list, "、")
		}
		active := values != ""
		if index >= 7 && !a.catalogState.showMore && !active {
			extras++
			continue
		}
		buttonWidth := nativeCatalogMeasureText(facet.Name, 13) + 22
		if values != "" {
			buttonWidth += gap + nativeCatalogMeasureText(values, 13)
		}
		buttons = append(buttons, facetButton{name: facet.Name, width: buttonWidth, values: values, active: active})
	}

	ui.Box().Style(s.Width(s.Fill), s.Background(a.pal.paper), s.BorderWidth(1), s.BorderColor(a.pal.line), s.Radius(17), s.Padding(15)).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Start), s.Gap(12)).Children(func() {
			ui.Column().Style(s.Width(available), s.MinWidth(0), s.Gap(gap)).Children(func() {
				// 旧版按行折行；原生没有 wrap，按估算宽度自己分行。
				var rows [][]facetButton
				var row []facetButton
				var used float32
				push := func(button facetButton) {
					if used > 0 && used+button.width > available {
						rows = append(rows, row)
						row = nil
						used = 0
					}
					row = append(row, button)
					used += button.width + gap
				}
				for _, button := range buttons {
					push(button)
				}
				if extras > 0 || a.catalogState.showMore {
					push(facetButton{name: "更多筛选", width: 88})
				}
				if len(row) > 0 {
					rows = append(rows, row)
				}
				if len(rows) == 0 {
					rows = append(rows, nil)
				}
				for _, line := range rows {
					ui.Row().Style(s.Width(s.Fill), s.Gap(gap)).Children(func() {
						for _, button := range line {
							a.catalogFacetButton(button.name, button.values, button.active && button.name != "更多筛选")
						}
					})
				}
			})
			ui.Row().Style(s.Gap(gap), s.Align(s.Center)).Children(func() {
				querySig := ui.NewSignal(a.catalogState.query)
				placeholder := catalogQueryPlaceholder(a.catalogState.queryField)
				a.catalogQuerySearchBox(querySig, placeholder)
				ui.Effect(func() {
					if v := querySig.Get(); v != a.catalogState.query {
						a.catalogState.query = v
						a.invalidateSearch(placeholder)
					}
				})
				a.catalogQuietButton("重置", func() {
					a.catalogState.selection = map[string]map[string]bool{}
					a.catalogState.allOf = map[string]bool{}
					a.catalogState.query = ""
					a.catalogState.queryField = "all"
					a.catalogState.queryFieldOpen = false
					a.catalogState.sortKey = "图鉴编号"
					a.catalogState.strength = catalogDefaultStrength
					a.catalogState.sortScope = "自动"
					a.catalogState.descending = false
					a.catalogState.scope = "全部"
					a.invalidate()
				})
				a.catalogState.configAnchor = a.catalogOutlineButton("配置筛选", a.catalogTrigramIcon, a.catalogOpenConfig)
			})
		})
	})
}

var catalogQueryFieldChoices = []petMenuChoice{
	{"all", "全部"},
	{"name", "名称"},
	{"number", "编号"},
	{"labor", "工种"},
}

func catalogQueryFieldValue(field string) string {
	for _, choice := range catalogQueryFieldChoices {
		if choice.Value == field {
			return field
		}
	}
	return "all"
}

func catalogQueryPlaceholder(field string) string {
	switch catalogQueryFieldValue(field) {
	case "name":
		return "搜索名称"
	case "number":
		return "搜索编号"
	case "labor":
		return "搜索工种"
	default:
		return "搜索名称、编号、工种"
	}
}

func (a *nativeApp) catalogQuerySearchBox(querySig *ui.Signal[string], placeholder string) {
	current := catalogQueryFieldValue(a.catalogState.queryField)
	a.scopedQuerySearchBox(scopedQueryBox{
		choices:     catalogQueryFieldChoices,
		current:     current,
		placeholder: placeholder,
		querySig:    querySig,
		width:       258,
		height:      36,
		isOpen:      func() bool { return a.catalogState.queryFieldOpen },
		shouldAnim: func() bool {
			if a.petsPopoverAnimate == "catalog-query-field" {
				a.petsPopoverAnimate = ""
				return true
			}
			return false
		},
		onToggle: func(next bool) {
			a.catalogState.queryFieldOpen = next
			if next {
				a.petsPopoverAnimate = "catalog-query-field"
			} else if a.petsPopoverAnimate == "catalog-query-field" {
				a.petsPopoverAnimate = ""
			}
		},
		onSelect: func(val string) {
			a.catalogState.queryField = val
			a.catalogState.queryFieldOpen = false
			a.invalidate()
		},
	})
}

func (a *nativeApp) catalogFacetButton(name, values string, active bool) {
	if name == "更多筛选" {
		a.catalogMoreButton()
		return
	}
	bg := a.pal.paper
	border := a.pal.line
	text := a.pal.ink
	attrs := []s.Attr{s.Height(34), s.Padding(7, 11), s.Radius(8), s.BorderWidth(1), s.Align(s.Center), s.Gap(8)}
	if active {
		bg = a.pal.accentSoft
		border = a.pal.accent
		text = a.pal.accent
	} else {
		attrs = append(attrs, s.Hover(s.Background(a.pal.hover)))
	}
	attrs = append(attrs, s.BorderColor(border), s.Background(bg))
	b := motionButton().Style(attrs...).Children(func() {
		ui.Text(name).Style(s.FontSize(13), s.TextColor(text), s.NoWrap(true))
		if values != "" {
			ui.Text(values).Style(s.FontSize(13), s.FontWeight(s.Bold), s.TextColor(text), s.NoWrap(true))
		}
	})
	b.OnClick(func() {
		a.catalogOpenFilter(name, b)
	})
}

// catalogMoreButton 是旧版 .filter-more：quiet 样式、无边框，文案在
// 「更多筛选 / 收起筛选」之间切换，右侧是 6px 描边折角箭头，展开时翻 225°。
func (a *nativeApp) catalogMoreButton() {
	open := a.catalogState.showMore
	label := "更多筛选"
	if open {
		label = "收起筛选"
	}
	b := motionButton().Style(s.Height(34), s.Padding(7, 11), s.Radius(8), s.Background(s.RGBA(0, 0, 0, 0)), s.Align(s.Center), s.Gap(7), s.Hover(s.Background(a.pal.hover))).Children(func() {
		ui.Text(label).Style(s.FontSize(13), s.TextColor(a.pal.muted), s.NoWrap(true))
		a.catalogChevron(open)
	})
	b.OnClick(func() {
		a.catalogState.showMore = !open
		a.invalidate()
	})
}

// catalogChevron 画 6px 的折角箭头：关闭时朝下(45°)，展开时朝上(225°)。
func (a *nativeApp) catalogChevron(open bool) {
	angle := float32(45)
	if open {
		angle = 225
	}
	ui.Box().Style(s.Width(10), s.Height(10), s.NoShrink(true), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
		ui.Box().Style(
			s.Width(6), s.Height(6),
			s.BorderWidth(0, 1.5, 1.5, 0), s.BorderColor(a.pal.muted),
			s.Rotate(angle),
		)
	})
}

// catalogQuietButton 是旧版 .quiet：透明底透明边、muted 字、padding 8/11、hover 出灰底。
func (a *nativeApp) catalogQuietButton(label string, action func()) {
	b := motionButton().Style(s.Height(34), s.Padding(0, 11), s.Radius(8), s.Background(s.RGBA(0, 0, 0, 0)), s.Align(s.Center), s.Hover(s.Background(a.pal.hover))).Children(func() {
		ui.Text(label).Style(s.FontSize(13), s.TextColor(a.pal.muted))
	})
	b.OnClick(func() {
		action()
	})
}

// catalogOutlineButton 是旧版 .outline：白底细边、墨色字；带 icon 的按钮把图标画出来，
// 不依赖字体里有没有 ☷ 这类符号。
func (a *nativeApp) catalogOutlineButton(label string, icon func(), action func()) ui.Element {
	b := motionButton().Style(s.Height(34), s.Padding(0, 11), s.Radius(8), s.BorderWidth(1), s.BorderColor(a.pal.line), s.Background(a.pal.paper), s.Align(s.Center), s.Gap(7), s.Hover(s.Background(a.pal.hover))).Children(func() {
		if icon != nil {
			icon()
		}
		ui.Text(label).Style(s.FontSize(13), s.TextColor(a.pal.ink), s.NoWrap(true))
	})
	b.OnClick(func() {
		action()
	})
	return b
}

// catalogDirectionButton 是旧版 .outline.direction：36 宽、38 高的方形描边按钮，与同行下拉框等高。
func (a *nativeApp) catalogDirectionButton(label string, action func()) {
	b := motionButton().Style(s.Width(36), s.Height(38), s.Padding(0), s.Radius(8), s.BorderWidth(1), s.BorderColor(a.pal.line), s.Background(a.pal.paper), s.Align(s.Center), s.Justify(s.Center), s.Hover(s.Background(a.pal.hover))).Children(func() {
		ui.Text(label).Style(s.FontSize(13), s.TextColor(a.pal.ink), s.NoWrap(true))
	})
	b.OnClick(func() {
		action()
	})
}

// catalogTrigramIcon 是旧版配置按钮前的 ☷：三条断开的横线。
func (a *nativeApp) catalogTrigramIcon() {
	ui.Box().Style(s.Width(14), s.Height(14)).Draw(func(p *ui.Painter, r ui.Rect) {
		thickness := float32(1.2)
		segment := r.W * 0.34
		gap := r.W * 0.30
		for i := 0; i < 3; i++ {
			y := r.Y + r.H*0.20 + float32(i)*r.H*0.30
			p.Fill(ui.Rect{X: r.X, Y: y, W: segment, H: thickness}, a.pal.ink, 1)
			p.Fill(ui.Rect{X: r.X + segment + gap, Y: y, W: segment, H: thickness}, a.pal.ink, 1)
		}
	})
}

// catalogResultBar 是结果栏：标题 + 计数 + 全部/已开/未开，右侧排序与视图切换。
func (a *nativeApp) catalogResultBar(found int) {
	all, unlocked, locked, available := a.catalogScopeCounts()
	if !available {
		a.catalogState.scope = "全部"
	}
	scopeTotal := all
	switch a.catalogState.scope {
	case "已开":
		scopeTotal = unlocked
	case "未开":
		scopeTotal = locked
	}
	scopeItems := []catalogSegment{
		{Label: "全部", Count: strconv.Itoa(all)},
		{Label: "已开", Count: strconv.Itoa(unlocked)},
		{Label: "未开", Count: strconv.Itoa(locked)},
	}
	if !available {
		scopeItems = []catalogSegment{
			{Label: "全部", Count: strconv.Itoa(all)},
			{Label: "已开", Count: "—", Disabled: true},
			{Label: "未开", Count: "—", Disabled: true},
		}
	}
	scopeIndex := 0
	for i, name := range nativeCatalogScopes {
		if name == a.catalogState.scope {
			scopeIndex = i
		}
	}

	ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(14)).Children(func() {
		ui.Text("奇波一览").Style(s.FontSize(22), s.FontWeight(s.Bold), s.NoWrap(true))
		ui.Textf("%d / %d 只", found, scopeTotal).Style(s.FontSize(13), s.TextColor(a.pal.muted), s.Width(76), s.NoWrap(true))
		a.catalogSegmented(scopeIndex, scopeItems, func(i int) {
			a.catalogState.scope = nativeCatalogScopes[i]
			a.invalidate()
		})
		if !available {
			scopeIndex = 0
		}

		ui.Box().Style(s.Grow(1))

		a.petSelectMenu(a.catalogState.strength, nativeCatalogStrengthModes, petSelectConfig{Width: petSelectButtonWidth(a.catalogState.strength, 13, 11, 62, 0)}, func(v string) {
			a.catalogState.strength = v
			a.invalidate()
		})
		a.petSelectMenu(a.catalogState.sortKey, nativeCatalogSortKeys, petSelectConfig{Width: petSelectButtonWidth(a.catalogState.sortKey, 13, 11, 62, 0)}, func(v string) {
			a.catalogState.sortKey = v
			a.invalidate()
		})
		if spec := nativeCatalogSortSpec(a.catalogState.sortKey); spec != nil {
			options := []string{"自动"}
			options = append(options, a.catalogFacetValues(spec.Facet, "不可骑乘")...)
			if !nativeContains(options, a.catalogState.sortScope) {
				a.catalogState.sortScope = "自动"
			}
			a.petSelectMenu(a.catalogState.sortScope, options, petSelectConfig{Width: petSelectButtonWidth(a.catalogState.sortScope, 13, 11, 62, 0)}, func(v string) {
				a.catalogState.sortScope = v
				a.invalidate()
			})
		}
		if !nativeContains(nativeCatalogSortKeys, a.catalogState.sortKey) {
			a.catalogState.sortKey = "图鉴编号"
		}
		arrow := "↑"
		if a.catalogState.descending {
			arrow = "↓"
		}
		a.catalogDirectionButton(arrow, func() {
			a.catalogState.descending = !a.catalogState.descending
			a.invalidate()
		})
		a.catalogSegmented(a.catalogState.view, []catalogSegment{{Label: "卡片"}, {Label: "列表"}}, func(i int) {
			a.catalogState.view = i
			a.invalidate()
		})
	})
}

func nativeContains(values []string, target string) bool {
	for _, value := range values {
		if value == target {
			return true
		}
	}
	return false
}

// catalogFacetValues 汇总某个 facet 的所有取值，按出现次数排，可排除个别值。
func (a *nativeApp) catalogFacetValues(facet, exclude string) []string {
	counts := map[string]int{}
	order := []string{}
	for _, item := range a.catalogAllItems() {
		for _, value := range item.Facets[facet] {
			if value == exclude {
				continue
			}
			if counts[value] == 0 {
				order = append(order, value)
			}
			counts[value]++
		}
	}
	sort.SliceStable(order, func(i, j int) bool {
		if counts[order[i]] != counts[order[j]] {
			return counts[order[i]] > counts[order[j]]
		}
		return order[i] < order[j]
	})
	return order
}

const (
	catalogPageInset       float32 = 36
	catalogCardGap         float32 = 15
	catalogScrollbarGutter float32 = 12
)
