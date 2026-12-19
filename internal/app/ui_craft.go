package app

import (
	"fmt"
	"sort"
	"strconv"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const (
	craftCardMin    = 180
	craftCardGap    = 10
	craftCardHeight = 104
	craftDetailGap  = 14
	craftDetailMin  = 320
	craftDetailMax  = 380
	craftPagePad    = 36
)

// craftFacilityFade 复刻 main 设施栏右侧的 60px 渐隐；按视口宽度取比例，
// 1260 宽时约 56px。
var craftFacilityFade = ui.LinearGradient{Angle: 90, Stops: []ui.GradientStop{
	{Color: s.RGB(0, 0, 0), At: 0},
	{Color: s.RGB(0, 0, 0), At: 0.9},
	{Color: s.Transparent, At: 1},
}}

type craftFacilityCount struct {
	Name  string
	Count int
}

func (a *nativeApp) craftFacilityCounts() []craftFacilityCount {
	if a.crafting == nil {
		return nil
	}
	counts := map[string]int{}
	for i := range a.crafting.Items {
		for _, facility := range a.crafting.Items[i].Facilities {
			counts[facility]++
		}
	}
	out := make([]craftFacilityCount, 0, len(counts))
	for name, count := range counts {
		out = append(out, craftFacilityCount{Name: name, Count: count})
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Count != out[j].Count {
			return out[i].Count > out[j].Count
		}
		return out[i].Name < out[j].Name
	})
	return out
}

func (a *nativeApp) filteredCraftItems() []*nativeCraftItem {
	if a.crafting == nil {
		return nil
	}
	query := strings.TrimSpace(a.craft.query)
	rank := map[string]int{}
	for i, facility := range a.craftFacilityCounts() {
		rank[facility.Name] = i
	}
	out := make([]*nativeCraftItem, 0, len(a.crafting.Items))
	for i := range a.crafting.Items {
		item := &a.crafting.Items[i]
		if a.craft.facility != "" && a.craft.facility != "all" && a.craft.facility != "全部设施" {
			if !craftHasFacility(item.Facilities, a.craft.facility) {
				continue
			}
		}
		if a.craft.tab != "" && a.craft.tab != "all" && a.craft.tab != "全部" {
			if item.Tab != a.craft.tab {
				continue
			}
		}
		if pool := a.forgePoolByCraftID[item.ID]; pool != nil {
			if !forgePoolMatchesTier(pool, a.craft.tier) {
				continue
			}
		} else if !nativeTierMatches(item.Tier, a.craft.tier) {
			continue
		}
		if query != "" {
			matched := strings.Contains(item.Name, query)
			if !matched {
				for _, material := range item.Materials {
					if strings.Contains(material.Name, query) {
						matched = true
						break
					}
				}
				for _, material := range item.MaterialOptions {
					if matched {
						break
					}
					if strings.Contains(material.Name, query) {
						matched = true
					}
				}
			}
			if !matched {
				matched = a.forgeSearchMatch(item, query)
			}
			if !matched {
				continue
			}
		}
		out = append(out, item)
	}
	allFacilities := a.craft.facility == "" || a.craft.facility == "all" || a.craft.facility == "全部设施"
	sort.SliceStable(out, func(i, j int) bool {
		left, right := out[i], out[j]
		if allFacilities {
			leftRank, leftOK := rank[firstCraftFacility(left)]
			rightRank, rightOK := rank[firstCraftFacility(right)]
			if !leftOK {
				leftRank = 999
			}
			if !rightOK {
				rightRank = 999
			}
			if leftRank != rightRank {
				return leftRank < rightRank
			}
		}
		leftTab, rightTab := craftTabRank(left.Tab), craftTabRank(right.Tab)
		if leftTab != rightTab {
			return leftTab < rightTab
		}
		leftTier := tierNumber(left.Tier)
		rightTier := tierNumber(right.Tier)
		if leftTier == 0 {
			leftTier = 99
		}
		if rightTier == 0 {
			rightTier = 99
		}
		if leftTier != rightTier {
			return leftTier < rightTier
		}
		leftID, rightID := craftProductIDNum(left.ID), craftProductIDNum(right.ID)
		if leftID != rightID {
			return leftID < rightID
		}
		return left.Name < right.Name
	})
	return out
}

func craftHasFacility(facilities []string, target string) bool {
	for _, facility := range facilities {
		if facility == target {
			return true
		}
	}
	return false
}

func craftTabRank(tab string) int {
	switch tab {
	case "生产":
		return 0
	case "装饰":
		return 1
	case "商品", "星结卡", "工业半成品", "恢复药剂":
		return 2
	case "冒险", "记忆":
		return 3
	case "武器":
		return 4
	case "上衣":
		return 5
	case "裤子":
		return 6
	case "耳环":
		return 7
	case "戒指":
		return 8
	case "任务道具":
		return 9
	case "":
		return 10
	default:
		return 5
	}
}

func craftProductIDNum(id string) int {
	if idx := strings.LastIndex(id, "-"); idx >= 0 && idx+1 < len(id) {
		id = id[idx+1:]
	}
	var n int
	fmt.Sscan(id, &n)
	if n <= 0 {
		return 1 << 30
	}
	return n
}

func (a *nativeApp) craftTabCounts() []craftFacilityCount {
	if a.crafting == nil || a.craft.facility == "" || a.craft.facility == "all" || a.craft.facility == "全部设施" {
		return nil
	}
	counts := map[string]int{}
	for i := range a.crafting.Items {
		item := &a.crafting.Items[i]
		if !craftHasFacility(item.Facilities, a.craft.facility) || item.Tab == "" {
			continue
		}
		counts[item.Tab]++
	}
	if len(counts) < 2 {
		return nil
	}
	out := make([]craftFacilityCount, 0, len(counts))
	for name, count := range counts {
		out = append(out, craftFacilityCount{Name: name, Count: count})
	}
	sort.SliceStable(out, func(i, j int) bool {
		li, ri := craftTabRank(out[i].Name), craftTabRank(out[j].Name)
		if li != ri {
			return li < ri
		}
		return out[i].Name < out[j].Name
	})
	return out
}

func firstCraftFacility(item *nativeCraftItem) string {
	if len(item.Facilities) == 0 {
		return ""
	}
	return item.Facilities[0]
}

func tierNumber(tier string) int {
	runes := []rune(tier)
	if len(runes) == 0 {
		return 0
	}
	value, _ := strconv.Atoi(string(runes[0]))
	return value
}

func (a *nativeApp) craftFacilitySignal() *ui.Signal[string] {
	if a.craft.facilitySig == nil {
		initial := a.craft.facility
		if initial == "" || initial == "全部设施" {
			initial = "all"
		}
		a.craft.facilitySig = ui.NewSignal(initial)
	}
	return a.craft.facilitySig
}

func (a *nativeApp) setCraftFacility(facility string) {
	if facility == "" || facility == "全部设施" {
		facility = "all"
	}
	prev := a.craft.facility
	a.craft.facility = facility
	a.craft.tab = "all"
	a.craftTabSignal().Set("all")
	a.craftFacilitySignal().Set(facility)
	// 锻造铺卡片模式会直接展开右侧「装备制作」面板，进入时补一次面板入场动画；
	// 否则首次打开加工页点击锻造铺时 panelIn 仍是初始值 1，面板会突然出现。
	if facility == "锻造铺" && prev != "锻造铺" && a.craft.mode == 0 {
		a.playPanelEnter()
	}
}

func (a *nativeApp) craftTabSignal() *ui.Signal[string] {
	if a.craft.tabSig == nil {
		initial := a.craft.tab
		if initial == "" || initial == "全部" {
			initial = "all"
		}
		a.craft.tabSig = ui.NewSignal(initial)
	}
	return a.craft.tabSig
}

func (a *nativeApp) setCraftTab(tab string) {
	if tab == "" || tab == "全部" {
		tab = "all"
	}
	a.craft.tab = tab
	a.craftTabSignal().Set(tab)
}

func (a *nativeApp) craftTabBar() {
	tabs := a.craftTabCounts()
	if len(tabs) < 2 {
		return
	}
	total := 0
	for _, t := range tabs {
		total += t.Count
	}
	tabSig := a.craftTabSignal()
	const pillMatchKey = "craft-tab-pill"
	ui.Row().Style(s.Width(s.Fill), s.Gap(6), s.Align(s.Center), s.Wrap(true)).Children(func() {
		ui.Dynamic(func() {
			cur := tabSig.Get()
			a.craftChip(pillMatchKey, "tab:all", fmt.Sprintf("全部 %d", total), cur == "all", func() {
				a.setCraftTab("all")
			})
		})
		for _, t := range tabs {
			tab := t
			label := fmt.Sprintf("%s %d", tab.Name, tab.Count)
			ui.Dynamic(func() {
				cur := tabSig.Get()
				a.craftChip(pillMatchKey, "tab:"+tab.Name, label, cur == tab.Name, func() {
					a.setCraftTab(tab.Name)
				})
			})
		}
	})
}

func (a *nativeApp) craftPage() {
	c := ui.Current()
	facSig := a.craftFacilitySignal()
	tabSig := a.craftTabSignal()
	curFac := a.craft.facility
	if curFac == "" || curFac == "全部设施" {
		curFac = "all"
	}
	if facSig.Peek() != curFac {
		facSig.Set(curFac)
	}
	curTab := a.craft.tab
	if curTab == "" || curTab == "全部" {
		curTab = "all"
	}
	if tabSig.Peek() != curTab {
		tabSig.Set(curTab)
	}

	width := c.Size().Get().Width
	detailMaxHeight := a.detailPanelMaxHeight()
	avail := width - craftPagePad*2
	detailWidth := width * 0.30
	if detailWidth < craftDetailMin {
		detailWidth = craftDetailMin
	}
	if detailWidth > craftDetailMax {
		detailWidth = craftDetailMax
	}
	stacked := width <= 900

	ui.ScrollView().TrackScroll(a.scrollState("page:craft")).Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.Padding(14, craftPagePad, 48, craftPagePad), s.Gap(14)).Children(func() {
			a.craftSummary()
			a.craftToolbar()
			ui.Dynamic(func() {
				_ = facSig.Get()
				a.craftTabBar()
			})
			ui.Dynamic(func() {
				_ = facSig.Get()
				_ = tabSig.Get()
				items := a.filteredCraftItems()
				if a.craft.selected != "" {
					visible := false
					for _, item := range items {
						if item.ID == a.craft.selected {
							visible = true
							break
						}
					}
					if !visible {
						a.craft.selected = ""
						a.craft.forgeItemID = ""
						a.craft.detailOpen.Set(false)
					}
				}
				if a.craft.facility == "锻造铺" && a.craft.mode == 0 && a.crafting != nil && len(items) > 0 {
					a.forgeWorkshopView(items, avail, detailMaxHeight, stacked)
					return
				}
				leftWidth := avail
				if a.craft.detailOpen.Get() && !stacked {
					leftWidth = avail - detailWidth - craftDetailGap
				}
				columns := int((leftWidth + craftCardGap) / (craftCardMin + craftCardGap))
				if columns < 1 {
					columns = 1
				}
				cardWidth := (leftWidth - float32(columns-1)*craftCardGap) / float32(columns)
				listBody := func() {
					switch {
					case a.crafting == nil:
						a.craftEmptyNotice(fallback(a.errorSuffix(a.craftingErr), "加工数据没有载入。"))
					case len(items) == 0:
						a.craftEmptyNotice("没有匹配的产物，换个设施或关键词。")
					case a.craft.mode == 1:
						a.craftTable(items, leftWidth)
					default:
						a.craftCardGrid(items, columns, cardWidth)
					}
				}
				if stacked {
					ui.Column().Style(s.Width(s.Fill), s.Gap(craftDetailGap)).Children(func() {
						listBody()
						if a.craft.detailOpen.Get() {
							a.craftDetail(items, leftWidth, detailMaxHeight, true)
						}
					})
				} else {
					ui.Row().Style(s.Width(s.Fill), s.Gap(craftDetailGap), s.Align(s.Start)).Children(func() {
						ui.Box().Style(s.Grow(1), s.MinWidth(0)).Children(listBody)
						if a.craft.detailOpen.Get() {
							a.craftDetail(items, detailWidth, detailMaxHeight, false)
						}
					})
				}
			})
		})
	})
}

func (a *nativeApp) craftEmptyNotice(message string) {
	ui.Column().Style(s.Width(s.Fill), s.Padding(24, 0), s.Gap(6)).Children(func() {
		ui.Text("—").Style(s.FontSize(24), s.TextColor(a.pal.muted))
		ui.Text(message).Style(s.FontSize(12.5), s.TextColor(a.pal.muted))
	})
}

func (a *nativeApp) craftSummary() {
	if a.crafting == nil {
		a.notice("加工数据没有载入。" + a.errorSuffix(a.craftingErr))
		return
	}
	ready, blocked := 0, 0
	for i := range a.crafting.Items {
		info := a.craftInfo(&a.crafting.Items[i])
		if !info.HasInfo {
			continue
		}
		if info.Rounds > 0 {
			ready++
		} else {
			blocked++
		}
	}
	ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(16), s.Padding(8, 14), s.BorderWidth(1), s.BorderColor(a.pal.line), s.Radius(12), s.Background(a.pal.paper), s.Overflow(s.Clip)).Children(func() {
		a.craftStat(a.fmtCount(float64(len(a.crafting.Items))), "个配方", false)
		a.craftStat(a.fmtCount(float64(ready)), "现在能搓", false)
		a.craftStat(a.fmtCount(float64(blocked)), "缺料", false)
		ui.Textf("%d 个设施 · 按设施分组", len(a.craftFacilityCounts())).
			Style(s.FontSize(12), s.TextColor(a.pal.muted), s.NoWrap(true), s.Ellipsis("按设施分组"), s.Grow(1))
		speed := a.settings.CraftSpeedPct
		text := fmt.Sprintf("%s%%", a.fmtCount(speed))
		speedTip := "按加工提速比例显示"
		if a.settings.CraftTimeReductPct > 0 {
			text = fmt.Sprintf("-%s%%", a.fmtCount(a.settings.CraftTimeReductPct))
			speedTip = "按加工耗时减少比例显示"
		}
		ui.Row().Style(s.Align(s.Baseline), s.Gap(6)).Children(func() {
			ui.Text("加工提速").Style(s.FontSize(12), s.TextColor(a.pal.muted), s.NoWrap(true))
			ui.Text(text).Style(s.FontSize(15), s.FontWeight(s.Bold), s.TextColor(a.pal.accent)).Tooltip(speedTip)
		})
	})
}

func (a *nativeApp) craftStat(value, label string, accent bool) {
	ui.Row().Style(s.Align(s.Baseline), s.Gap(6)).Children(func() {
		attrs := []s.Attr{s.FontSize(15), s.FontWeight(s.Bold)}
		if accent {
			attrs = append(attrs, s.TextColor(a.pal.accent))
		}
		ui.Text(value).Style(attrs...)
		ui.Text(label).Style(s.FontSize(12), s.TextColor(a.pal.muted), s.NoWrap(true))
	})
	ui.Box().Style(s.Width(1), s.Height(16), s.Background(a.pal.line))
}

func (a *nativeApp) craftToolbar() {
	facSig := a.craftFacilitySignal()
	// 仅在首次进入或切页回到加工页时刷新 Match Key；页内异步图片加载触发 a.invalidate()
	// 重建页面时复用同一 Key，避免正在滑向目标设施的 selectionPill 动画被瞬间掐断。
	if a.craft.facilityPillKey == "" {
		a.craft.facilityPillKey = nextPillMountKey("craft-facility")
	}
	pillMatchKey := a.craft.facilityPillKey
	ui.Row().Style(s.Width(s.Fill), s.MinWidth(0), s.Overflow(s.ClipX), s.Align(s.Center), s.Gap(10)).Children(func() {
		ui.Row().Style(s.Grow(1), s.MinWidth(0), s.Align(s.Center), s.Gap(6)).Children(func() {
			ui.Dynamic(func() {
				cur := facSig.Get()
				a.craftChip(pillMatchKey, "all", "全部设施 "+fmt.Sprint(len(a.itemsOrEmpty())), cur == "" || cur == "all" || cur == "全部设施", func() {
					a.setCraftFacility("all")
				})
			})
			a.craftFacilityRail(pillMatchKey)
		})
		ui.Row().Style(s.NoShrink(true), s.Align(s.Center), s.Gap(8)).Children(func() {
			a.searchBox("搜索产物或材料", &a.craft.query)
			ui.Text("品阶").Style(s.FontSize(12.5), s.TextColor(a.pal.muted), s.NoWrap(true))
			a.craftTierMenu()
		})
		a.homeSegmentedPick(&a.craft.mode, []string{"卡片", "列表"}, func(index, _ int) {
			a.craft.mode = index
			modeName := "cards"
			if index == 1 {
				modeName = "list"
			}
			if a.settings.CraftView != modeName {
				a.settings.CraftView = modeName
				_ = (SettingsService{}).Save(a.settings)
			}
			// 从列表切回卡片时，锻造铺会重新展开工作台面板，同样补一次入场动画。
			if modeName == "cards" && a.craft.facility == "锻造铺" {
				a.playPanelEnter()
			}
			a.invalidate()
		})
	})
}

// craftTierMenu 是品阶单选：沿用我的奇波同款下拉，弹层与触发按钮同宽。
func (a *nativeApp) craftTierMenu() {
	options := []string{"全部", "1星", "2星", "3星", "4星", "5星"}
	width := petSelectButtonWidth(a.craft.tier, 12.5, 11, 62, 0)
	a.petSelectMenu(a.craft.tier, options, petSelectConfig{
		Width:    width,
		FontSize: 12.5,
		Active:   a.craft.tier != "" && a.craft.tier != "全部",
		Label:    "craft-tier-trigger",
	}, func(value string) {
		a.craft.tier = value
		a.craft.tierOpen = false
		a.invalidate()
	})
}

// craftFacilityRail 是「全部设施」之后的设施胶囊横排。滚动条不再显示，
// 直接按住任意设施名称左右拖动；全部设施固定在最左边，不参与滚动。
func (a *nativeApp) craftFacilityRail(pillMatchKey string) {
	if a.craft.facilityDrag == nil {
		a.craft.facilityDrag = ui.NewSignal(ui.Point{})
	}
	drag := a.craft.facilityDrag
	scroll := a.scrollState("craft:facilities")
	facSig := a.craftFacilitySignal()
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
			// 甩一下时按 main / iOS 的减速曲线继续滑一段；不甩就停在松手处。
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
	ui.ScrollView().Key("craft-facilities-scroll").Ref(&scroller).TrackScroll(scroll).Scrollbars(false).
		Style(s.Direction(s.Horizontal), s.Overflow(s.ScrollX), s.Grow(1), s.MinWidth(0), s.Height(32)).
		Mask(ui.Mask{Image: craftFacilityFade}).Children(func() {
		ui.Row().Style(s.Gap(6)).Children(func() {
			for _, facility := range a.craftFacilityCounts() {
				f := facility
				label := fmt.Sprintf("%s %d", f.Name, f.Count)
				ui.Dynamic(func() {
					cur := facSig.Get()
					chip := a.craftChip(pillMatchKey, f.Name, label, cur == f.Name, func() {
						a.setCraftFacility(f.Name)
					})
					chip.Draggable(drag, opts)
				})
			}
		})
	})
}

func (a *nativeApp) itemsOrEmpty() []nativeCraftItem {
	if a.crafting == nil {
		return nil
	}
	return a.crafting.Items
}

// craftChip 是加工页的设施胶囊：比仓库略小一号。
func (a *nativeApp) craftChip(pillMatchKey, key, label string, selected bool, action func()) ui.Element {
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
	chipAttrs := []s.Attr{s.Padding(5, 9), s.Radius(999), s.Background(background), s.BorderWidth(1), s.BorderColor(border), s.Position(s.Relative)}
	if selected {
		// 选中按钮提升层叠顺序，确保从右往左切换时滑动胶囊始终浮在未选中按钮之上，不被纯白背景遮挡。
		chipAttrs = append(chipAttrs, s.ZIndex(2))
	} else {
		// 悬浮只给中性反馈；accent 留给选中态，避免鼠标一移过去就像已经选中。
		chipAttrs = append(chipAttrs, s.Hover(s.Background(a.pal.surface), s.BorderColor(a.pal.muted)))
	}
	b := motionButton().Key("craft-chip:"+key).Style(chipAttrs...)
	b = b.Group().Children(func() {
		if selected {
			a.selectionPill(pillMatchKey, 999, a.pal.accentSoft, selectionPillMotion,
				s.BorderWidth(1), s.BorderColor(a.pal.accent),
				s.GroupHover(s.Background(mixColor(a.pal.accent, a.pal.accentSoft, 0.10)))).Key("pill")
		}
		attrs := []s.Attr{s.Position(s.Relative), s.ZIndex(1), s.FontSize(12), s.TextColor(color), s.NoWrap(true)}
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

func (a *nativeApp) craftCardGrid(items []*nativeCraftItem, columns int, cardWidth float32) {
	ui.Column().Style(s.Width(s.Fill), s.Gap(craftCardGap)).Children(func() {
		for start := 0; start < len(items); start += columns {
			begin := start
			ui.Row().Style(s.Width(s.Fill), s.Gap(craftCardGap)).Children(func() {
				for i := begin; i < begin+columns && i < len(items); i++ {
					a.craftCard(items[i], cardWidth)
				}
			})
		}
	})
}

func (a *nativeApp) craftCard(item *nativeCraftItem, width float32) {
	if pool := a.forgePoolByCraftID[item.ID]; pool != nil {
		a.forgePoolCard(item, pool, width)
		return
	}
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
		s.Width(width), s.Height(craftCardHeight), s.Radius(12), s.Background(background),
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
				a.image(nativeDataImagePath(item.Image), 38, 38, nativeInitial(item.Name))
				ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(3)).Children(func() {
					ui.Text(item.Name).Style(s.FontSize(13.5), s.FontWeight(s.Bold), s.Ellipsis(item.Name))
					facility := nativeJoin(item.Facilities, " · ")
					ui.Text(fallback(facility, "—")).Style(s.FontSize(11.5), s.TextColor(a.pal.muted), s.NoWrap(true), s.Ellipsis(fallback(facility, "—")), s.MaxWidth(width-84))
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

func (a *nativeApp) craftStatePill(info nativeCraftInfo) {
	text := craftStateText(info)
	background := a.pal.surface
	color := a.pal.muted
	if info.HasInfo && info.Rounds <= 0 {
		background = a.pal.accentSoft
		color = a.pal.accent
	}
	ui.Text(text).Style(s.FontSize(10.5), s.TextColor(color), s.NoWrap(true), s.AlignSelf(s.Start), s.Padding(1, 7), s.Radius(999), s.Background(background))
}

// craftTable 是五列列表：产物 / 设施 / 可做 / 单轮耗时 / 交易站价。
func (a *nativeApp) craftTable(items []*nativeCraftItem, width float32) {
	nameWidth := width * 0.42
	facilityWidth := width * 0.26
	remain := width - nameWidth - facilityWidth
	roundsWidth := remain * 0.30
	durationWidth := remain * 0.34
	priceWidth := remain - roundsWidth - durationWidth

	ui.Column().Style(s.Width(s.Fill), s.Background(a.pal.paper), s.BorderWidth(1), s.BorderColor(a.pal.line), s.Radius(14), s.Overflow(s.Clip)).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Height(41), s.Position(s.Sticky), s.Top(0), s.ZIndex(1), s.Background(a.pal.paper), s.Align(s.Center), s.BorderColor(a.pal.line), s.BorderWidth(0, 0, 1, 0)).Children(func() {
			a.craftHeaderCell("产物", nameWidth, false)
			a.craftHeaderCell("设施", facilityWidth, false)
			a.craftHeaderCell("可做", roundsWidth, true)
			a.craftHeaderCell("单轮耗时", durationWidth, true)
			a.craftHeaderCell("交易站价", priceWidth, true)
		})
		ui.Column().Style(s.Width(s.Fill)).Children(func() {
			for i, item := range items {
				if pool := a.forgePoolByCraftID[item.ID]; pool != nil {
					a.forgePoolTableRow(item, pool, nameWidth, facilityWidth, roundsWidth, durationWidth, priceWidth, i == len(items)-1)
					continue
				}
				a.craftTableRow(item, nameWidth, facilityWidth, roundsWidth, durationWidth, priceWidth, i == len(items)-1)
			}
		})
	})
}

func (a *nativeApp) craftHeaderCell(label string, width float32, right bool) {
	ui.Box().Style(s.Width(width), s.Padding(0, 14)).Children(func() {
		attrs := []s.Attr{s.FontSize(12), s.FontWeight(s.Bold), s.TextColor(a.pal.muted), s.NoWrap(true)}
		if right {
			attrs = append(attrs, s.TextAlign(s.End))
		}
		ui.Text(label).Style(attrs...)
	})
}

func (a *nativeApp) craftTableRow(item *nativeCraftItem, nameWidth, facilityWidth, roundsWidth, durationWidth, priceWidth float32, last bool) {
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
	b := ui.ButtonBase().Style(rowAttrs...).Children(func() {
		ui.Box().Style(s.Width(nameWidth), s.Padding(11, 14), s.Overflow(s.Clip)).Children(func() {
			ui.Row().Style(s.Gap(9), s.Align(s.Center)).Children(func() {
				a.image(nativeDataImagePath(item.Image), 26, 26, nativeInitial(item.Name))
				ui.Column().Style(s.MinWidth(0), s.Gap(2)).Children(func() {
					titleColor := a.pal.ink
					if selected {
						titleColor = a.pal.accent
					}
					ui.Text(item.Name).Style(s.FontSize(13), s.FontWeight(s.Bold), s.TextColor(titleColor), s.Ellipsis(item.Name))
					sub := nativeJoin([]string{item.Tier, item.Category}, " · ")
					ui.Text(fallback(sub, "—")).Style(s.FontSize(11), s.TextColor(a.pal.muted))
				})
			})
		})
		ui.Box().Style(s.Width(facilityWidth), s.Padding(11, 14)).Children(func() {
			facility := nativeJoin(item.Facilities, " / ")
			ui.Text(fallback(facility, "—")).Style(s.FontSize(12.5), s.TextColor(a.pal.muted), s.NoWrap(true), s.Ellipsis(fallback(facility, "—")), s.MaxWidth(facilityWidth-28))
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
			el := ui.Text(priceText(item.SellPrice)).Style(s.FontSize(13), s.TextAlign(s.End), s.NoWrap(true))
			if item.SellPrice != nil && *item.SellPrice > 0 {
				el.Tooltip("交易站挂牌卖价")
			}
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
