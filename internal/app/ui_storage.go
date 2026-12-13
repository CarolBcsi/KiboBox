package app

import (
	"fmt"
	"sort"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

var nativeStorageGroupOrder = []string{
	"初级农产品",
	"料理半成品",
	"奇波产物",
	"矿产",
	"冶炼半成品",
	"木材与皮革",
	"种子",
	"收藏品",
	"养成材料",
	"药剂",
	"任务道具",
	"其他",
}

const (
	storageCardMin    = 180
	storageCardGap    = 10
	storageDetailGap  = 14
	storageDetailMin  = 320
	storageDetailMax  = 380
	storagePagePad    = 36
	storageCardHeight = 96
)

func (a *nativeApp) filteredStorageRows() []nativeStorageRow {
	query := strings.TrimSpace(a.storage.query)
	out := make([]nativeStorageRow, 0, len(a.storageRows))
	for _, row := range a.storageRows {
		if a.storage.group != "" && a.storage.group != "all" && row.Group != a.storage.group {
			continue
		}
		if query != "" && !strings.Contains(row.Item.Name, query) {
			continue
		}
		out = append(out, row)
	}
	return out
}

func (a *nativeApp) storageGroupSignal() *ui.Signal[string] {
	if a.storage.groupSig == nil {
		initial := a.storage.group
		if initial == "" {
			initial = "all"
		}
		a.storage.groupSig = ui.NewSignal(initial)
	}
	return a.storage.groupSig
}

func (a *nativeApp) setStorageGroup(group string) {
	if group == "" {
		group = "all"
	}
	a.storage.group = group
	a.storageGroupSignal().Set(group)
}

func (a *nativeApp) storagePage() {
	c := ui.Current()
	groupSig := a.storageGroupSignal()
	curGroup := a.storage.group
	if curGroup == "" {
		curGroup = "all"
	}
	if groupSig.Peek() != curGroup {
		groupSig.Set(curGroup)
	}

	width := c.Size().Get().Width
	detailMaxHeight := a.detailPanelMaxHeight()
	avail := width - storagePagePad*2
	detailWidth := width * 0.30
	if detailWidth < storageDetailMin {
		detailWidth = storageDetailMin
	}
	if detailWidth > storageDetailMax {
		detailWidth = storageDetailMax
	}
	stacked := width <= 900

	ui.ScrollView().TrackScroll(a.scrollState("page:storage")).Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.Padding(14, storagePagePad, 48, storagePagePad), s.Gap(16)).Children(func() {
			a.storageSummary()
			a.storageToolbar()
			ui.Dynamic(func() {
				_ = groupSig.Get()
				rows := a.filteredStorageRows()
				if a.storage.selected != "" {
					visible := false
					for i := range rows {
						if rows[i].Item.Name == a.storage.selected {
							visible = true
							break
						}
					}
					if !visible {
						a.storage.selected = ""
						a.storage.detailOpen.Set(false)
					}
				}
				leftWidth := avail
				if a.storage.detailOpen.Get() && !stacked {
					leftWidth = avail - detailWidth - storageDetailGap
				}
				columns := int((leftWidth + storageCardGap) / (storageCardMin + storageCardGap))
				if columns < 1 {
					columns = 1
				}
				cardWidth := (leftWidth - float32(columns-1)*storageCardGap) / float32(columns)
				listBody := func() {
					switch {
					case a.inventory == nil:
						a.storageEmptyNotice(a.storageEmptyMessage())
					case len(rows) == 0:
						a.storageEmptyNotice("没有匹配的物品。")
					case a.storage.mode == 1:
						a.storageTable(rows, leftWidth)
					default:
						a.storageGrid(rows, columns, cardWidth)
					}
				}
				if stacked {
					ui.Column().Style(s.Width(s.Fill), s.Gap(storageDetailGap)).Children(func() {
						listBody()
						if a.storage.detailOpen.Get() {
							a.storageDetail(rows, leftWidth, detailMaxHeight, true)
						}
					})
				} else {
					ui.Row().Style(s.Width(s.Fill), s.Gap(storageDetailGap), s.Align(s.Start)).Children(func() {
						ui.Box().Style(s.Grow(1), s.MinWidth(0)).Children(listBody)
						if a.storage.detailOpen.Get() {
							a.storageDetail(rows, detailWidth, detailMaxHeight, false)
						}
					})
				}
			})
		})
	})
}

// storageSummary 是旧版那条概览横条：数值 + 标签，中间竖线分隔。
func (a *nativeApp) storageSummary() {
	total := 0.0
	star := 0.0
	for _, row := range a.storageRows {
		total += row.Count
		if strings.Contains(row.Item.Name, "星结卡") {
			star += row.Count
		}
	}
	top := ""
	counts := map[string]float64{}
	for _, row := range a.storageRows {
		counts[row.Group] += row.Count
	}
	groups := []string{}
	for _, group := range nativeStorageGroupOrder {
		if _, ok := counts[group]; ok {
			groups = append(groups, group)
		}
	}
	sort.SliceStable(groups, func(i, j int) bool { return counts[groups[i]] > counts[groups[j]] })
	if len(groups) > 0 {
		top = groups[0]
	}

	kinds := "—"
	totalText := "—"
	topText := "—"
	starText := "—"
	if a.inventory != nil {
		kinds = a.fmtCount(float64(len(a.storageRows)))
		totalText = a.fmtCount(total)
		topText = fallback(top, "—")
		starText = a.fmtCount(star)
	}

	ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(16), s.Padding(8, 14), s.BorderWidth(1), s.BorderColor(a.pal.line), s.Radius(12), s.Background(a.pal.paper), s.Overflow(s.Clip)).Children(func() {
		a.storageStat(kinds, "种物品")
		a.storageStat(totalText, "总件数")
		a.storageStat(topText, "最多库存")
		a.storageStat(starText, "星结卡")
		ui.Text("按件数 · 含种子仓").Style(s.FontSize(12), s.TextColor(a.pal.muted), s.NoWrap(true), s.Ellipsis("按件数 · 含种子仓"), s.Grow(1))
	})
}

func (a *nativeApp) storageStat(value, label string) {
	ui.Row().Style(s.Align(s.Baseline), s.Gap(6)).Children(func() {
		ui.Text(value).Style(s.FontSize(15), s.FontWeight(s.Bold))
		ui.Text(label).Style(s.FontSize(12), s.TextColor(a.pal.muted), s.NoWrap(true))
	})
	ui.Box().Style(s.Width(1), s.Height(16), s.Background(a.pal.line))
}

func (a *nativeApp) storageToolbar() {
	if a.storage.groupDrag == nil {
		a.storage.groupDrag = ui.NewSignal(ui.Point{})
	}
	drag := a.storage.groupDrag
	scroll := a.scrollState("storage:groups")
	var scroller ui.Element
	opts := ui.DraggableOptions{
		Axis:      s.Horizontal,
		Animation: ui.Snappy,
		OnDragEnd: func(velocity ui.Point) {
			offset := drag.Peek().X
			max := scroll.MaxX()
			base := scroll.X() - offset
			if base < 0 {
				base = 0
			}
			if base > max {
				base = max
			}
			target := base
			if velocity.X < -20 || velocity.X > 20 {
				target = ui.Project(base, -velocity.X)
			}
			if target < 0 {
				target = 0
			}
			if target > max {
				target = max
			}
			drag.Set(ui.Point{})
			scroller.ScrollTo(target, 0, ui.Snappy)
		},
	}
	groupSig := a.storageGroupSignal()
	pillMatchKey := nextPillMountKey("storage-group")
	ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(10)).Children(func() {
		ui.Row().Style(s.Grow(1), s.MinWidth(0), s.Align(s.Center), s.Gap(6)).Children(func() {
			ui.Dynamic(func() {
				cur := groupSig.Get()
				a.storageChip(pillMatchKey, "all", "全部 "+a.fmtCount(a.totalStorageCount()), cur == "" || cur == "all", func() {
					a.setStorageGroup("all")
				})
			})
			ui.ScrollView().Key("storage-groups-scroll").Ref(&scroller).TrackScroll(scroll).Scrollbars(false).
				Style(s.Direction(s.Horizontal), s.Overflow(s.ScrollX), s.Grow(1), s.MinWidth(0), s.Height(32)).
				Mask(ui.Mask{Image: craftFacilityFade}).Children(func() {
				ui.Row().Style(s.Gap(6)).Children(func() {
					for _, group := range nativeStorageGroupOrder {
						count, ok := a.storageGroups[group]
						if !ok {
							continue
						}
						g := group
						label := group + " " + a.fmtCount(count)
						ui.Dynamic(func() {
							cur := groupSig.Get()
							chip := a.storageChip(pillMatchKey, g, label, cur == g, func() {
								a.setStorageGroup(g)
							})
							chip.Draggable(drag, opts)
						})
					}
				})
			})
		})
		a.searchBox("搜索库存物品", &a.storage.query)
		a.storageSortSegmented()
		a.storageSegmented()
	})
}

// storageChip 复刻家园页的胶囊 chip：纸白底、细边、选中 accent-soft。
func (a *nativeApp) storageChip(pillMatchKey, key, label string, selected bool, action func()) ui.Element {
	background := a.pal.paper
	border := a.pal.line
	color := a.pal.muted
	bold := false
	if selected {
		background = s.RGBA(0, 0, 0, 0)
		border = s.RGBA(0, 0, 0, 0)
		color = a.pal.accent
		bold = true
	}
	b := motionButton().Key("storage-chip:"+key).Style(s.Padding(5, 11), s.Radius(999), s.Background(background), s.BorderWidth(1), s.BorderColor(border), s.Position(s.Relative))
	if !selected {
		// 和加工设施一致：悬浮用中性色，accent 只表示选中。
		b = b.Style(s.Hover(s.Background(a.pal.surface), s.BorderColor(a.pal.muted)))
	}
	b = b.Group().Children(func() {
		if selected {
			a.selectionPill(pillMatchKey, 999, a.pal.accentSoft, selectionPillMotion,
				s.BorderWidth(1), s.BorderColor(a.pal.accent),
				s.GroupHover(s.Background(mixColor(a.pal.accent, a.pal.accentSoft, 0.10)))).Key("pill")
		}
		attrs := []s.Attr{s.FontSize(12.5), s.TextColor(color), s.NoWrap(true)}
		if bold {
			attrs = append(attrs, s.FontWeight(s.Bold))
		}
		ui.Text(label).Key("label").Style(attrs...)
	})
	b.OnClick(func() {
		action()
	})
	return b
}

func (a *nativeApp) storageSortSegmented() {
	a.homeSegmentedPick(&a.storage.sortMode, []string{"游戏顺序", "按数量"}, func(index, _ int) {
		a.storage.sortMode = index
		sortName := "game"
		if index == 1 {
			sortName = "count"
		}
		if a.settings.StorageSort != sortName {
			a.settings.StorageSort = sortName
			_ = (SettingsService{}).Save(a.settings)
		}
		a.sortStorageRows()
		a.invalidate()
	})
}

func (a *nativeApp) storageSegmented() {
	a.homeSegmentedPick(&a.storage.mode, []string{"卡片", "列表"}, func(index, _ int) {
		a.storage.mode = index
		modeName := "cards"
		if index == 1 {
			modeName = "list"
		}
		if a.settings.StorageView != modeName {
			a.settings.StorageView = modeName
			_ = (SettingsService{}).Save(a.settings)
		}
		a.invalidate()
	})
}

// homeSegmented 是加工 / 仓库共用的「卡片 / 列表」分段控件。
func (a *nativeApp) homeSegmented(mode *int, labels []string) {
	a.homeSegmentedPick(mode, labels, nil)
}

// homeSegmentedPick 是分段控件的共用实现；给了 onPick 时由调用方接管
// 选中后的重建或面板转场，没给时保持原来的整页 invalidate。
func (a *nativeApp) homeSegmentedPick(mode *int, labels []string, onPick func(index, old int)) {
	group := fmt.Sprintf("home-seg:%d:%s", a.page.Peek(), strings.Join(labels, "|"))
	ui.Row().Style(s.Background(a.pal.paper), s.BorderWidth(1), s.BorderColor(a.pal.line), s.Radius(12), s.Padding(3), s.Gap(2), s.Align(s.Center), s.AlignSelf(s.Start)).Children(func() {
		for i, label := range labels {
			index := i
			selected := *mode == index
			textColor := a.pal.muted
			background := s.Transparent
			if selected {
				textColor = a.pal.accent
				background = s.RGBA(0, 0, 0, 0)
			}
			bAttrs := []s.Attr{s.Padding(7, 14), s.Radius(9), s.Background(background), s.Position(s.Relative)}
			if !selected {
				bAttrs = append(bAttrs, s.Hover(s.Background(a.pal.surface), s.TextColor(a.pal.ink)))
			}
			b := motionButton().Key("home-seg-" + label).Style(bAttrs...).Children(func() {
				if selected {
					a.selectionPill(group, 9, a.pal.accentSoft, selectionPillMotion, s.Shadow(pillIndicatorShadow)).Key("pill")
				}
				attrs := []s.Attr{s.Position(s.Relative), s.ZIndex(1), s.FontSize(13), s.TextColor(textColor), s.NoWrap(true)}
				if selected {
					attrs = append(attrs, s.FontWeight(s.Bold))
				}
				ui.Text(label).Key("label").Style(attrs...)
			})
			b.OnClick(func() {
				old := *mode
				*mode = index
				if onPick != nil {
					onPick(index, old)
					return
				}
				a.invalidate()
			})
		}
	})
}

func (a *nativeApp) totalStorageCount() float64 {
	total := 0.0
	for _, row := range a.storageRows {
		total += row.Count
	}
	return total
}

func (a *nativeApp) storageEmptyMessage() string {
	if a.inventoryErr != nil && strings.TrimSpace(a.inventoryErr.Error()) != "" {
		return a.inventoryErr.Error()
	}
	return "还没有读到库存存档。"
}

func (a *nativeApp) storageEmptyNotice(message string) {
	ui.Column().Style(s.Width(s.Fill), s.Padding(24, 0), s.Gap(6)).Children(func() {
		ui.Text("—").Style(s.FontSize(24), s.TextColor(a.pal.muted))
		ui.Text(message).Style(s.FontSize(12.5), s.TextColor(a.pal.muted))
	})
}

func (a *nativeApp) storageGrid(rows []nativeStorageRow, columns int, cardWidth float32) {
	ui.Column().Style(s.Width(s.Fill), s.Gap(storageCardGap)).Children(func() {
		for start := 0; start < len(rows); start += columns {
			begin := start
			ui.Row().Style(s.Width(s.Fill), s.Gap(storageCardGap)).Children(func() {
				for i := begin; i < begin+columns && i < len(rows); i++ {
					a.storageCard(&rows[i], cardWidth)
				}
			})
		}
	})
}

func (a *nativeApp) storageCard(row *nativeStorageRow, width float32) {
	selected := a.storage.selected == row.Item.Name
	border := a.pal.line
	background := a.pal.paper
	if selected {
		border = a.pal.accent
		background = a.pal.accentSoft
	}
	cardAttrs := []s.Attr{
		ui.Animate(cardHoverMotion),
		s.Width(width), s.Height(storageCardHeight), s.Radius(12), s.Background(background),
		s.BorderWidth(1), s.BorderColor(border), s.Padding(12),
		s.Align(s.Stretch), s.Justify(s.Start),
		s.Pressed(s.Scale(0.985)),
	}
	if selected {
		cardAttrs = append(cardAttrs, s.Translate(0, -1), s.Shadow(s.BoxShadow{Y: 4, Blur: 14, Color: s.RGBA(189, 53, 75, 0.14)}))
	} else {
		cardAttrs = append(cardAttrs, s.Hover(s.BorderColor(mixColor(a.pal.muted, a.pal.line, 0.35)), s.Shadow(s.BoxShadow{Y: 4, Blur: 14, Color: s.RGBA(22, 22, 31, 0.08)})))
	}
	b := ui.ButtonBase().Style(cardAttrs...).Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Justify(s.SpaceBetween)).Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(10)).Children(func() {
				a.image(a.storageIcon(row), 38, 38, nativeInitial(row.Item.Name))
				ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(3)).Children(func() {
					ui.Text(row.Item.Name).Style(s.FontSize(13.5), s.FontWeight(s.Bold), s.Ellipsis(row.Item.Name))
					ui.Text(row.Group+seedSuffix(row.FromSeed)).Style(s.FontSize(11.5), s.TextColor(a.pal.muted), s.Ellipsis(row.Group+seedSuffix(row.FromSeed)))
				})
			})
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
				ui.Text(a.fmtCount(row.Count)+" 件").Style(s.FontSize(12), s.FontWeight(s.Bold), s.NoWrap(true))
				ui.Box().Style(s.Grow(1))
				shortUsage := a.storageCardUsage(row)
				usageEl := ui.Text(storageEllipsis(shortUsage, width-106, 11)).Style(s.FontSize(11), s.TextColor(a.pal.muted), s.NoWrap(true))
				if row.Usage != "" && row.Usage != "—" {
					usageEl.Tooltip(row.Usage)
				}
			})
		})
	})
	b.OnClick(func() {
		changed := a.storage.selected != row.Item.Name || !a.storage.detailOpen.Get()
		a.storage.selected = row.Item.Name
		a.storage.detailOpen.Set(true)
		if changed {
			a.playPanelEnter()
		}
		a.invalidate()
	})
	if a.storage.revealName == row.Item.Name {
		a.storage.revealName = ""
		b.ScrollIntoView(ui.ScrollIntoViewOptions{Align: s.Center, Animation: &ui.Smooth})
	}
}

// storageTable 是「列表」视图：物品 / 用途分组 / 数量 / 能用来做什么。
func (a *nativeApp) storageTable(rows []nativeStorageRow, width float32) {
	nameWidth := width * 0.36
	groupWidth := width * 0.14
	countWidth := width * 0.12
	usageWidth := width - nameWidth - groupWidth - countWidth

	ui.Column().Style(s.Width(s.Fill), s.Background(a.pal.paper), s.BorderWidth(1), s.BorderColor(a.pal.line), s.Radius(14), s.Overflow(s.Clip)).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Height(41), s.Position(s.Sticky), s.Top(0), s.ZIndex(1), s.Background(a.pal.paper), s.Padding(0), s.Align(s.Center), s.BorderColor(a.pal.line), s.BorderWidth(0, 0, 1, 0)).Children(func() {
			a.storageHeaderCell("物品", nameWidth, false)
			a.storageHeaderCell("用途分组", groupWidth, false)
			a.storageHeaderCell("数量", countWidth, true)
			a.storageHeaderCell("能用来做什么", usageWidth, false)
		})
		ui.Column().Style(s.Width(s.Fill)).Children(func() {
			for i := range rows {
				a.storageTableRow(&rows[i], nameWidth, groupWidth, countWidth, usageWidth, i == len(rows)-1)
			}
		})
	})
}

func (a *nativeApp) storageHeaderCell(label string, width float32, right bool) {
	ui.Box().Style(s.Width(width), s.Padding(0, 14)).Children(func() {
		attrs := []s.Attr{s.FontSize(12), s.FontWeight(s.Bold), s.TextColor(a.pal.muted), s.NoWrap(true)}
		if right {
			attrs = append(attrs, s.TextAlign(s.End))
		}
		ui.Text(label).Style(attrs...)
	})
}

func (a *nativeApp) storageTableRow(row *nativeStorageRow, nameWidth, groupWidth, countWidth, usageWidth float32, last bool) {
	selected := a.storage.selected == row.Item.Name
	background := a.pal.paper
	if selected {
		background = mixColor(a.pal.accentSoft, a.pal.paper, 0.7)
	}
	rowAttrs := []s.Attr{s.Width(s.Fill), s.Padding(0), s.Background(background), s.BorderColor(a.pal.line), s.Align(s.Stretch), s.Justify(s.Start), s.BorderWidth(0, 0, borderBottom(last), 0)}
	if !selected {
		rowAttrs = append(rowAttrs, s.Hover(s.Background(mixColor(a.pal.accentSoft, a.pal.paper, 0.55))))
	}
	b := ui.ButtonBase().Style(rowAttrs...).Children(func() {
		ui.Box().Style(s.Width(nameWidth), s.Padding(11, 14), s.Overflow(s.Clip)).Children(func() {
			ui.Row().Style(s.Gap(9), s.Align(s.Center)).Children(func() {
				a.image(a.storageIcon(row), 26, 26, nativeInitial(row.Item.Name))
				ui.Column().Style(s.MinWidth(0), s.Gap(2)).Children(func() {
					titleColor := a.pal.ink
					if selected {
						titleColor = a.pal.accent
					}
					ui.Text(row.Item.Name).Style(s.FontSize(13), s.FontWeight(s.Bold), s.TextColor(titleColor), s.Ellipsis(row.Item.Name))
					ui.Text(map[bool]string{true: "种子仓", false: "背包"}[row.FromSeed]).Style(s.FontSize(11), s.TextColor(a.pal.muted))
				})
			})
		})
		ui.Box().Style(s.Width(groupWidth), s.Padding(11, 14)).Children(func() {
			ui.Text(row.Group+seedSuffix(row.FromSeed)).Style(s.FontSize(12.5), s.TextColor(a.pal.muted), s.NoWrap(true))
		})
		ui.Box().Style(s.Width(countWidth), s.Padding(11, 14)).Children(func() {
			ui.Text(a.fmtCount(row.Count)).Style(s.FontSize(13), s.TextAlign(s.End))
		})
		ui.Box().Style(s.Width(usageWidth), s.Padding(11, 14), s.Overflow(s.Clip)).Children(func() {
			text := storageEllipsis(fallback(row.Usage, "—"), usageWidth-28, 12.5)
			ui.Text(text).Style(s.FontSize(12.5), s.TextColor(a.pal.muted), s.NoWrap(true))
		})
	})
	b.OnClick(func() {
		changed := a.storage.selected != row.Item.Name || !a.storage.detailOpen.Get()
		a.storage.selected = row.Item.Name
		a.storage.detailOpen.Set(true)
		if changed {
			a.playPanelEnter()
		}
		a.invalidate()
	})
	if a.storage.revealName == row.Item.Name {
		a.storage.revealName = ""
		b.ScrollIntoView(ui.ScrollIntoViewOptions{Align: s.Center, Animation: &ui.Smooth})
	}
}
