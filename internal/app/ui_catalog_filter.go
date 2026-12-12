package app

import (
	"fmt"
	"sort"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"golang.org/x/text/collate"
	"golang.org/x/text/language"
)

// catalogCollator 按中文拼音给筛选项排序，和旧版资料里的顺序一致。
var catalogCollator = collate.New(language.Chinese)

// catalogOpenFilter 打开某个 facet 的筛选弹窗：把已选条件克隆成草稿，取消不改原状态。
func (a *nativeApp) catalogOpenFilter(name string, anchors ...ui.Element) {
	draft := map[string]bool{}
	for value, on := range a.catalogState.selection[name] {
		if on {
			draft[value] = true
		}
	}
	a.catalogState.filterName = name
	a.catalogState.filterDraft = draft
	a.catalogState.filterDraftAll = a.catalogState.allOf[name]
	a.catalogState.filterQuery = ""
	var anchor ui.Element
	if len(anchors) > 0 {
		anchor = anchors[0]
	}
	panelW := float32(480)
	if a.win != nil {
		w, _ := a.win.ContentSize()
		panelW = catalogFilterPanelWidth(float32(w))
	}
	a.prepareDialogGrow(&a.catalogState.filterGrow, anchor, panelW, 420)
	a.scrollState("catalog:filter:" + name).ScrollTo(0, 0)
	a.catalogState.filterOpen.Set(true)
}

func catalogFilterPanelWidth(width float32) float32 {
	if width > 0 {
		return min32(480, max32(width-48, 360))
	}
	return 480
}

func (a *nativeApp) catalogOpenConfig() {
	if a.win != nil {
		w, h := a.win.ContentSize()
		panelW, panelH := catalogConfigPanelSize(float32(w), float32(h))
		a.prepareDialogGrow(&a.catalogState.configGrow, a.catalogState.configAnchor, panelW, panelH)
	}
	a.scrollState("catalog:config").ScrollTo(0, 0)
	a.catalogState.configOpen.Set(true)
}

func (a *nativeApp) catalogFilterModal() {
	a.anchoredDialog(a.catalogState.filterOpen, &a.catalogState.filterGrow, 20, nil, nil, a.catalogFilterDialog)
}

func (a *nativeApp) catalogConfigModal() {
	winSize := ui.Current().Size()
	panelW := func() float32 {
		w, _ := catalogConfigPanelSize(winSize.Get().Width, winSize.Get().Height)
		return w
	}
	panelH := func() float32 {
		_, h := catalogConfigPanelSize(winSize.Get().Width, winSize.Get().Height)
		return h
	}
	a.anchoredDialog(a.catalogState.configOpen, &a.catalogState.configGrow, 20, panelW, panelH, a.catalogConfigDialog)
}

func catalogConfigPanelSize(width, height float32) (float32, float32) {
	panelW := float32(540)
	if width > 0 {
		panelW = min32(540, max32(width-48, 360))
	}
	panelH := float32(765)
	if height > 0 {
		panelH = min32(765, max32(height-56, 360))
	}
	return panelW, panelH
}

// catalogFilterOption 是弹窗里的一行：取值与它当前的命中数量。
type catalogFilterOption struct {
	Value string
	Count int
}

// catalogFilterOptions 按旧版口径统计：数量与结果列表同源，排除掉本 facet 自己的选择。
func (a *nativeApp) catalogFilterOptions(name string) []catalogFilterOption {
	terms := catalogTerms(a.catalogState.query)
	counts := map[string]int{}
	order := []string{}
	for _, item := range a.catalogScopeRows() {
		if !catalogMatchesField(&item, terms, a.catalogState.selection, a.catalogState.allOf, name, a.catalogState.queryField) {
			continue
		}
		for _, value := range item.Facets[name] {
			if counts[value] == 0 {
				order = append(order, value)
			}
			counts[value]++
		}
	}
	// 已选但当前范围里没有取值的项也要留在列表里，否则用户没法取消它。
	for value := range a.catalogState.filterDraft {
		if counts[value] == 0 && !nativeContains(order, value) {
			order = append(order, value)
		}
	}
	// 旧版选项按资料里的拼音顺序排，计数只是显示用的数字，不参与排序。
	sort.SliceStable(order, func(i, j int) bool {
		return catalogCollator.CompareString(order[i], order[j]) < 0
	})
	out := make([]catalogFilterOption, 0, len(order))
	for _, value := range order {
		out = append(out, catalogFilterOption{Value: value, Count: counts[value]})
	}
	return out
}

func (a *nativeApp) catalogFilterDialog(panel ui.Element) {
	options := a.catalogFilterOptions(a.catalogState.filterName)
	showSearch := len(options) > 10
	vp := ui.Current().Size().Get()
	panelW := catalogFilterPanelWidth(vp.Width)
	innerW := panelW - 38
	twoColumn := len(options) > 1
	if twoColumn {
		// 只有当选项名称实在太长（两列放不下「复选框 + 名称 + 计数」）时才退回单列。
		maxOptionTextW := (innerW-8-5)/2 - 78
		for _, opt := range options {
			if nativeCatalogMeasureText(opt.Value, 13) > maxOptionTextW {
				twoColumn = false
				break
			}
		}
	}

	query := ""
	if showSearch {
		query = lowerTrim(a.catalogState.filterQuery)
	}
	visible := make([]catalogFilterOption, 0, len(options))
	for _, option := range options {
		if query != "" && !containsText(option.Value, query) {
			continue
		}
		visible = append(visible, option)
	}

	cols := 1
	if twoColumn {
		cols = 2
	}
	perCol := (len(visible) + cols - 1) / cols
	rowsH := float32(0)
	if perCol > 0 {
		rowsH = float32(perCol)*36 + float32(perCol-1)*5 + 8
	} else {
		rowsH = 40
	}
	if rowsH > 520 {
		rowsH = 520
	}
	panelH := float32(38 + 43 + 60)
	if showSearch {
		panelH += 45
	}
	panelH += rowsH + 4
	if h := ui.Current().Size().Get().Height; h > 0 {
		if maxH := max32(h-56, 320); panelH > maxH {
			rowsH = max32(rowsH-(panelH-maxH), 120)
			panelH = maxH
		}
	}

	panel.Style(s.Width(panelW), s.Height(panelH), s.Padding(19)).Children(func() {
		ui.Row().Style(s.Width(innerW), s.Height(30), s.Align(s.Center), s.Justify(s.SpaceBetween)).Children(func() {
			ui.Text(a.catalogState.filterName).Style(s.FontSize(20), s.FontWeight(s.Bold))
			a.catalogCloseButton(func() { a.catalogState.filterOpen.Set(false) })
		})

		if showSearch {
			querySig := ui.NewSignal(a.catalogState.filterQuery)
			a.searchField("搜索选项", querySig, s.Width(innerW), s.Height(36), s.Margin(9, 0, 0, 0))
			ui.Effect(func() {
				if v := querySig.Get(); v != a.catalogState.filterQuery {
					a.catalogState.filterQuery = v
					a.invalidateSearch("搜索选项")
				}
			})
		}

		ui.ScrollView().TrackScroll(a.scrollState("catalog:filter:"+a.catalogState.filterName)).Style(s.Width(innerW), s.Height(rowsH), s.Margin(13, 0, 0, 0)).Children(func() {
			if len(visible) == 0 {
				ui.Text("没有匹配选项").Style(s.FontSize(12), s.TextColor(a.pal.muted), s.Padding(10, 4))
				return
			}
			colW := (innerW - 8 - float32(cols-1)*5) / float32(cols)
			ui.Row().Style(s.Padding(4), s.Gap(5), s.Align(s.Start)).Children(func() {
				// 旧版是 CSS grid，逐行填：第 i 个落在第 i%cols 列，不是整列切分。
				for col := 0; col < cols; col++ {
					ui.Column().Style(s.Width(colW), s.Gap(5)).Children(func() {
						for idx := col; idx < len(visible); idx += cols {
							a.catalogFilterOptionRow(colW, visible[idx])
						}
					})
				}
			})
		})

		ui.Box().Style(s.Width(innerW), s.Height(1), s.Background(a.pal.line), s.Margin(8, 0, 0, 0))
		ui.Row().Style(s.Width(innerW), s.Height(38), s.Margin(13, 0, 0, 0), s.Align(s.Center), s.Gap(8)).Children(func() {
			all := a.catalogState.filterDraftAll
			allRow := ui.ButtonBase().Style(s.Height(38), s.Padding(0, 2), s.Align(s.Center), s.Gap(6)).Children(func() {
				a.checkboxGlyph(all)
				ui.Text("同时满足所选值").Style(s.FontSize(12.5), s.TextColor(a.pal.muted))
			})
			allRow.OnClick(func() {
				a.catalogState.filterDraftAll = !all
				a.invalidate()
			})
			if len(a.catalogState.filterDraft) <= 1 {
				a.catalogState.filterDraftAll = false
			}
			ui.Box().Style(s.Grow(1))
			ui.Row().Style(s.Gap(5)).Children(func() {
				a.catalogQuietButton("清空选择", func() {
					a.catalogState.filterDraft = map[string]bool{}
					a.catalogState.filterDraftAll = false
					a.invalidate()
				})
				a.catalogPrimaryButton("应用筛选", func() {
					name := a.catalogState.filterName
					if len(a.catalogState.filterDraft) == 0 {
						delete(a.catalogState.selection, name)
						delete(a.catalogState.allOf, name)
					} else {
						a.catalogState.selection[name] = a.catalogState.filterDraft
						if a.catalogState.filterDraftAll {
							a.catalogState.allOf[name] = true
						} else {
							delete(a.catalogState.allOf, name)
						}
					}
					a.invalidate()
					a.catalogState.filterOpen.Set(false)
				})
			})
		})
	})
}

// catalogFilterOptionRow 是旧版 .catalog-filter-option：36 高、圆角 9、surface 底，
// 选中时换成 accent-soft 底 + accent 字 + 加粗，计数也跟随变 accent。
func (a *nativeApp) catalogFilterOptionRow(width float32, option catalogFilterOption) {
	value := option.Value
	checked := a.catalogState.filterDraft[value]
	rowBG := a.pal.surface
	if checked {
		rowBG = a.pal.accentSoft
	}
	rowAttrs := []s.Attr{s.Width(width), s.Height(36), s.Padding(7, 9), s.Radius(9), s.Background(rowBG), s.Align(s.Center), s.Gap(8)}
	if !checked {
		rowAttrs = append(rowAttrs, s.Hover(s.Background(a.pal.hover)))
	}
	row := ui.ButtonBase().Style(rowAttrs...).Children(func() {
		a.checkboxGlyph(checked)
		if checked {
			ui.Text(value).Style(s.FontSize(13), s.FontWeight(s.Bold), s.TextColor(a.pal.accent), s.NoWrap(true), s.Ellipsis(value))
		} else {
			ui.Text(value).Style(s.FontSize(13), s.NoWrap(true), s.Ellipsis(value))
		}
		ui.Box().Style(s.Grow(1))
		countColor := a.pal.muted
		if checked {
			countColor = a.pal.accent
		}
		ui.Text(fmt.Sprint(option.Count)).Style(s.FontSize(12), s.TextColor(countColor), s.NoWrap(true))
	})
	row.OnClick(func() {
		if a.catalogState.filterDraft[value] {
			delete(a.catalogState.filterDraft, value)
		} else {
			a.catalogState.filterDraft[value] = true
		}
		a.invalidate()
	})
}

// catalogCloseButton 复用全站统一的圆形关闭按钮。
func (a *nativeApp) catalogCloseButton(action func()) {
	a.modalCloseButton(action)
}

// catalogCheckbox 是同一套方框的可点击版本，供配置筛选的开关行使用。
func (a *nativeApp) catalogCheckbox(on *bool) {
	value := *on
	box := ui.ButtonBase().Style(s.Width(18), s.Height(18), s.Radius(3), s.Padding(0))
	if value {
		box.Style(s.Background(a.pal.accent), s.BorderWidth(1.5), s.BorderColor(a.pal.accent))
	} else {
		box.Style(s.BorderWidth(1.5), s.BorderColor(s.RGBA(a.pal.ink.R, a.pal.ink.G, a.pal.ink.B, 0.32)))
	}
	box.Draw(func(p *ui.Painter, r ui.Rect) {
		if !value {
			return
		}
		cx, cy := r.X+r.W/2, r.Y+r.H/2
		bar := func(x, y, w float32, deg float32) {
			p.Transform(ui.Rotation(deg).Around(x, y), func() {
				p.Fill(ui.Rect{X: x - w/2, Y: y - 0.9, W: w, H: 1.8}, a.pal.paper, 0.9)
			})
		}
		bar(cx-2.1, cy+2.4, 4.4, 45)
		bar(cx+1.6, cy-0.2, 7.4, -45)
	})
	box.OnClick(func() {
		*on = !value
		a.invalidate()
	})
}

// checkboxGlyph 是和星结页同款的 18×18 方框，这里只负责画，交互交给外层行。
func (a *nativeApp) checkboxGlyph(on bool) {
	box := ui.Box().Style(s.Width(18), s.Height(18), s.Radius(3))
	if on {
		box.Style(s.Background(a.pal.accent), s.BorderWidth(1.5), s.BorderColor(a.pal.accent))
	} else {
		box.Style(s.BorderWidth(1.5), s.BorderColor(s.RGBA(a.pal.ink.R, a.pal.ink.G, a.pal.ink.B, 0.32)))
	}
	box.Draw(func(p *ui.Painter, r ui.Rect) {
		if !on {
			return
		}
		cx, cy := r.X+r.W/2, r.Y+r.H/2
		bar := func(x, y, w float32, deg float32) {
			p.Transform(ui.Rotation(deg).Around(x, y), func() {
				p.Fill(ui.Rect{X: x - w/2, Y: y - 0.9, W: w, H: 1.8}, a.pal.paper, 0.9)
			})
		}
		bar(cx-2.1, cy+2.4, 4.4, 45)
		bar(cx+1.6, cy-0.2, 7.4, -45)
	})
}

// catalogPrimaryButton 是旧版 .primary：padding 10/15、accent-fill 底、白字 600，
// hover 压深到 --accent-hover #922437。
func (a *nativeApp) catalogPrimaryButton(label string, action func()) {
	b := motionButton().Style(s.Height(38), s.Padding(0, 15), s.Radius(8), s.Background(a.pal.accentFill), s.Align(s.Center), s.Hover(s.Background(s.Hex("#922437")))).Children(func() {
		ui.Text(label).Style(s.FontSize(13), s.FontWeight(s.Bold), s.TextColor(s.Hex("#ffffff")))
	})
	b.OnClick(func() {
		action()
	})
}

// catalogConfigDialog 是「配置筛选项」：每个 facet 一行，控制显隐和顺序。
func (a *nativeApp) catalogConfigDialog(panel ui.Element) {
	if a.catalogState.configDraft == nil {
		a.catalogState.configDraft = append([]nativeCatalogFacet(nil), a.catalogState.layout...)
	}
	// 旧版 .layout-dialog：宽 min(100%-36px, 540px)、内边距 19、高度自适应（最高 85vh）。
	vp := ui.Current().Size().Get()
	panelW, _ := catalogConfigPanelSize(vp.Width, vp.Height)
	innerW := panelW - 38
	cardW := innerW
	rowW := cardW - 26 // 卡片左右各 12 内边距 + 1 边框
	panel.Style(s.Padding(19)).Children(func() {
		ui.Row().Style(s.Width(innerW), s.Height(30), s.Align(s.Center), s.Justify(s.SpaceBetween)).Children(func() {
			ui.Text("配置筛选项").Style(s.FontSize(20), s.FontWeight(s.Bold))
			// 旧版 .close：32 圆、灰底 .11、hover .18、按下缩到 .88，叉是 16px 细描边 SVG。
			a.catalogCloseButton(func() { a.catalogState.configOpen.Set(false) })
		})

		ui.ScrollView().TrackScroll(a.scrollState("catalog:config")).Style(s.Width(innerW), s.Grow(1), s.MinHeight(0), s.Margin(12, 0, 0, 0)).Children(func() {
			// 旧版是一整块 .settings-card：圆角 14、1px 边、纸白底、左右 12 内边距。
			ui.Box().Style(s.Width(cardW), s.Radius(14), s.BorderWidth(1), s.BorderColor(a.pal.line), s.Background(a.pal.surface), s.Padding(0, 12)).Children(func() {
				for index := range a.catalogState.configDraft {
					i := index
					item := a.catalogState.configDraft[i]
					if i > 0 {
						ui.Box().Style(s.Width(rowW), s.Height(1), s.Background(a.pal.line))
					}
					ui.Row().Style(s.Width(rowW), s.Height(48), s.Padding(4, 2), s.Align(s.Center), s.Gap(10)).Children(func() {
						// 旧版 label 占满剩余宽度：名称靠左、开关贴右，点名称也能切换。
						nameBtn := ui.ButtonBase().Style(s.Grow(1), s.Height(40), s.Padding(0), s.Background(a.pal.surface), s.Align(s.Center), s.Justify(s.Start)).Children(func() {
							ui.Text(item.Name).Style(s.FontSize(13))
						})
						nameBtn.OnClick(func() {
							a.catalogState.configDraft[i].Visible = !a.catalogState.configDraft[i].Visible
							a.invalidate()
						})
						a.catalogSwitch("catalog:"+item.Name, &a.catalogState.configDraft[i].Visible)
						a.catalogArrowButton("↑", "上移"+item.Name, i == 0, func() {
							if i == 0 {
								return
							}
							a.catalogState.configDraft[i], a.catalogState.configDraft[i-1] = a.catalogState.configDraft[i-1], a.catalogState.configDraft[i]
							a.invalidate()
						})
						a.catalogArrowButton("↓", "下移"+item.Name, i == len(a.catalogState.configDraft)-1, func() {
							if i == len(a.catalogState.configDraft)-1 {
								return
							}
							a.catalogState.configDraft[i], a.catalogState.configDraft[i+1] = a.catalogState.configDraft[i+1], a.catalogState.configDraft[i]
							a.invalidate()
						})
					})
				}
			})
		})

		ui.Box().Style(s.Width(innerW), s.Height(1), s.Background(a.pal.line), s.Margin(8, 0, 0, 0))
		ui.Row().Style(s.Width(innerW), s.Height(38), s.Margin(10, 0, 0, 0), s.Align(s.Center), s.Gap(8)).Children(func() {
			a.catalogQuietButton("恢复默认", func() {
				a.catalogState.configDraft = defaultCatalogLayout()
				a.invalidate()
			})
			ui.Box().Style(s.Grow(1))
			a.catalogPrimaryButton("保存布局", func() {
				a.catalogState.layout = append([]nativeCatalogFacet(nil), a.catalogState.configDraft...)
				for _, facet := range a.catalogState.layout {
					if !facet.Visible {
						delete(a.catalogState.selection, facet.Name)
						delete(a.catalogState.allOf, facet.Name)
					}
				}
				saveCatalogLayout(a.catalogState.layout)
				a.invalidate()
				a.catalogState.configOpen.Set(false)
			})
		})
	})
}

// drawCloseCross 画旧版 .close 里的 16px 细叉（24 网格、1.75 描边、圆头）。
// 按钮是 32 圆，叉只占中间 16px。
func (a *nativeApp) drawCloseCross(p *ui.Painter, box ui.Rect) {
	icon := box.W * 0.5
	length := icon * 0.707
	thickness := icon * 0.073
	cx, cy := box.X+box.W/2, box.Y+box.H/2
	for _, deg := range []float32{45, -45} {
		p.Transform(ui.Rotation(deg).Around(cx, cy), func() {
			p.Fill(ui.Rect{X: cx - length/2, Y: cy - thickness/2, W: length, H: thickness},
				a.pal.muted, thickness/2)
		})
	}
}

// catalogSwitch 是旧版 input.settings-switch：44×26 胶囊、白色圆点 22、开启填 accent。
func (a *nativeApp) catalogSwitch(key string, on *bool) {
	a.pluginSwitch(key, *on, true, func(next bool) {
		*on = next
		a.invalidate()
	})
}

// catalogArrowButton 是旧版 .settings-action：透明底、无边框、accent 字色的 ↑ / ↓；
// 禁用时沿用旧版 button:disabled 的 opacity .35，不是换色。
func (a *nativeApp) catalogArrowButton(label, tip string, disabled bool, action func()) {
	attrs := []s.Attr{s.Width(32), s.Height(30), s.Radius(8), s.Background(s.RGBA(0, 0, 0, 0)), s.Align(s.Center), s.Justify(s.Center)}
	var b ui.Element
	if disabled {
		attrs = append(attrs, s.Cursor(s.CursorDefault))
		b = ui.ButtonBase().Style(attrs...)
	} else {
		attrs = append(attrs, s.Hover(s.Background(a.pal.hover)))
		b = motionButton().Style(attrs...)
	}
	b.Children(func() {
		text := ui.Text(label).Style(s.FontSize(13), s.TextColor(a.pal.accent))
		if disabled {
			text.Style(ui.LiveOpacity(0.35))
		}
	})
	_ = tip
	b.OnClick(func() {
		if disabled {
			return
		}
		action()
	})
}

func lowerTrim(text string) string {
	out := make([]rune, 0, len(text))
	for _, r := range text {
		if r == ' ' || r == '\t' || r == '\n' {
			continue
		}
		if r >= 'A' && r <= 'Z' {
			r += 'a' - 'A'
		}
		out = append(out, r)
	}
	return string(out)
}

func containsText(text, query string) bool {
	return len(query) == 0 || strings.Contains(strings.ToLower(text), query)
}
