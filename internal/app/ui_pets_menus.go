package app

import (
	"fmt"
	"math"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func (a *nativeApp) petReleaseTierCounts() map[string]int {
	counts := map[string]int{}
	if a.pets != nil {
		for _, pet := range a.pets.Pets {
			tier, _, _ := a.petRelease(pet)
			if tier != "" {
				counts[tier]++
			}
		}
	}
	return counts
}

// petReleaseMenuSummary 把多选档位压成工具条文案：单档保留原来的
// “放心放生 (55)”，多档显示“放心放生 +N (合计)”。
func petReleaseMenuSummary(selected map[string]bool, counts map[string]int) (string, int, bool) {
	labels := []string{}
	total := 0
	for _, choice := range petReleaseChoices {
		if choice.Value == "" || !selected[choice.Value] {
			continue
		}
		labels = append(labels, choice.Label)
		total += counts[choice.Value]
	}
	switch len(labels) {
	case 0:
		return "放生评估", 0, false
	case 1:
		return fmt.Sprintf("%s (%d)", labels[0], total), total, true
	default:
		return fmt.Sprintf("%s +%d (%d)", labels[0], len(labels)-1, total), total, true
	}
}

// petReleaseToolbarMenu 是放生评估多选菜单：彩点 + 名称 + 数量，
// 支持同时勾选多个档位；“全部”负责清空。
func (a *nativeApp) petReleaseToolbarMenu() {
	counts := a.petReleaseTierCounts()
	total := 0
	if a.pets != nil {
		total = len(a.pets.Pets)
	}
	label, _, active := petReleaseMenuSummary(a.petsState.release, counts)
	width := petToolbarMenuWidth(label, active, false)
	panelWidth := width
	for _, choice := range petReleaseChoices {
		count := total
		if choice.Value != "" {
			count = counts[choice.Value]
		}
		// 和其他筛选一致：复选框 15 + 两段 8px 间距 + 左右 18px 内边距，
		// 再给数字和文字之间留 6px，面板只取最长档位那一行。
		rowWidth := nativeCatalogMeasureText(choice.Label, 13) + nativeCatalogMeasureText(fmt.Sprintf("(%d)", count), 12) + 55
		panelWidth = max32(panelWidth, rowWidth)
	}
	height := float32(len(petReleaseChoices)*33 + 2)
	a.petToolbarPopover("pet-release", width, panelWidth, height, active, a.pets == nil || len(a.pets.Pets) == 0, func() {
		a.clearPetReleaseFilter()
		a.petsState.collection.lastN = -1
	}, func() {
		ui.Row().Style(s.Align(s.Center), s.Gap(6), s.MinWidth(0)).Children(func() {
			if active {
				a.petReleaseDot(a.petReleasePrimary())
			} else {
				a.petToolbarIcon(iconShield, false)
			}
			color := a.pal.ink
			textAttrs := []s.Attr{s.FontSize(12.5), s.NoWrap(true), s.Ellipsis(label)}
			if active {
				color = a.pal.accent
				textAttrs = append(textAttrs, s.FontWeight(s.Bold))
			}
			textAttrs = append(textAttrs, s.TextColor(color))
			ui.Text(label).Style(textAttrs...)
		})
	}, func(rowWidth float32) {
		for _, choice := range petReleaseChoices {
			choice := choice
			count := total
			if choice.Value != "" {
				count = counts[choice.Value]
			}
			selected := false
			if choice.Value == "" {
				selected = !active
			} else {
				selected = a.petsState.release[choice.Value]
			}
			a.petReleaseOptionRow(rowWidth, choice.Value, choice.Label, count, selected, func() {
				if choice.Value == "" {
					a.clearPetReleaseFilter()
				} else if a.petsState.release[choice.Value] {
					delete(a.petsState.release, choice.Value)
				} else {
					a.petsState.release[choice.Value] = true
				}
				if choice.Value != "" && !a.petCardsShowEmptySlots() {
					a.setPetHouse("")
				}
				a.petsState.collection.lastN = -1
				a.invalidate()
			})
		}
	})
}

// petHouseReleaseCounts 单次遍历统计全部与每间小屋符合当前多选档位的数量。
func (a *nativeApp) petHouseReleaseCounts() (int, map[string]int) {
	byBox := map[string]int{}
	if a.pets == nil || !a.petReleaseActive() {
		return 0, byBox
	}
	total := 0
	for _, pet := range a.pets.Pets {
		tier, _, _ := a.petRelease(pet)
		if a.petsState.release[tier] {
			total++
			byBox[fallback(pet.BoxName, "未分小屋")]++
		}
	}
	return total, byBox
}

func petHouseMatchesQuery(index int, name, query string) bool {
	if query == "" {
		return true
	}
	q := strings.ToLower(strings.TrimSpace(query))
	if q == "" {
		return true
	}
	if strings.Contains(strings.ToLower(name), q) {
		return true
	}
	if index > 0 {
		num := fmt.Sprintf("%d", index)
		padded := fmt.Sprintf("%02d", index)
		if strings.Contains(num, q) || strings.Contains(padded, q) || strings.Contains(num+"号", q) {
			return true
		}
	}
	return false
}

func (a *nativeApp) petHouseToolbarMenu() {
	infos := a.petBoxInfos()
	if len(infos) == 0 {
		return
	}
	type houseEntry struct {
		Index   int
		Value   string
		Label   string
		Count   string
		Trigger string
	}
	releaseTotal, releaseByBox := a.petHouseReleaseCounts()
	entries := make([]houseEntry, 0, len(infos)+1)
	allCount := ""
	allTrigger := "全部小屋"
	if a.petReleaseActive() {
		scope := a.petReleaseScope()
		allCount = fmt.Sprintf("%s %d 只", scope, releaseTotal)
		allTrigger = "全部小屋 · " + allCount
	}
	entries = append(entries, houseEntry{Index: 0, Value: "", Label: "全部小屋", Count: allCount, Trigger: allTrigger})
	selectedLabel := allTrigger
	for i, info := range infos {
		label := info.Name
		count := ""
		trigger := info.Name
		if a.petReleaseActive() {
			scope := a.petReleaseScope()
			count = fmt.Sprintf("%s %d 只", scope, releaseByBox[info.Name])
			trigger = info.Name + " · " + count
		} else {
			count = fmt.Sprintf("%d/%d", info.Count, info.Limit)
			trigger = info.Name + " · " + count
		}
		entries = append(entries, houseEntry{Index: i + 1, Value: info.Name, Label: label, Count: count, Trigger: trigger})
		if info.Name == a.petsState.box {
			selectedLabel = trigger
		}
	}
	width := petToolbarMenuWidth(selectedLabel, false, true)
	widthSig := a.petToolbarWidthSignal("pet-house", width)
	panelWidth := width
	for _, entry := range entries {
		panelWidth = max32(panelWidth, nativeCatalogMeasureText(entry.Label, 13)+nativeCatalogMeasureText(entry.Count, 12)+55)
	}
	openSig := a.petToolbarPopoverOpenSignal()
	pal := a.pal
	bgFn := func() s.Color {
		if openSig.Get() && a.petsState.filterDraft.Open == "pet-house" {
			return pal.hover
		}
		return pal.paper
	}
	trigger := motionButton().Style(
		s.Width(widthSig), s.Height(38), s.Padding(0, 11), s.Radius(8),
		s.Background(bgFn), s.BorderWidth(1), s.BorderColor(pal.line),
		s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(9),
		s.Hover(s.Background(pal.hover)),
	).Children(func() {
		ui.Row().Style(s.Grow(1), s.MinWidth(0), s.Align(s.Center), s.Gap(6)).Children(func() {
			a.petToolbarIcon(iconHouse, false)
			ui.Text(selectedLabel).Style(s.FontSize(12.5), s.TextColor(a.pal.ink), s.NoWrap(true), s.Ellipsis(selectedLabel))
		})
	})
	estListH := min32(float32(len(entries)*33+2), 320)
	estPanelH := estListH + 48
	popLayout := a.popoverLayout("toolbar:pet-house")
	makeSpec := func() *petToolbarPopoverSpec {
		querySig := ui.NewSignal("")
		innerW := panelWidth - 10
		return &petToolbarPopoverSpec{
			key:        "pet-house",
			anchor:     trigger,
			panelWidth: panelWidth,
			viewHeight: estPanelH - 10,
			height:     estPanelH - 10,
			cardGap:    5,
			body: func() {
				a.searchField("搜索小屋", querySig, s.Width(innerW), s.Height(32), s.Radius(9), s.Padding(0, 6, 0, 9))
				ui.Dynamic(func() {
					q := strings.TrimSpace(querySig.Get())
					filtered := make([]houseEntry, 0, len(entries))
					for _, entry := range entries {
						if q == "" || petHouseMatchesQuery(entry.Index, entry.Label, q) {
							filtered = append(filtered, entry)
						}
					}
					if len(filtered) == 0 {
						ui.Box().Style(s.Width(innerW), s.Height(40), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
							ui.Text("没有匹配的小屋").Style(s.FontSize(12), s.TextColor(a.pal.muted))
						})
						return
					}
					listHeight := float32(len(filtered)*33 + 2)
					viewHeight := min32(listHeight, 320)
					ui.ScrollView().TrackScroll(a.scrollState("popover:pet-house")).Style(s.Width(innerW), s.Height(viewHeight), s.MinHeight(0)).Children(func() {
						ui.Column().Style(s.Width(innerW), s.Height(listHeight), s.Gap(1)).Children(func() {
							for _, entry := range filtered {
								entry := entry
								a.petSelectOptionRow(innerW, entry.Label, entry.Count, a.petsState.box == entry.Value, false, func() {
									a.petsState.filterDraft.Open = ""
									a.petsPopoverAnimate = ""
									openSig.Set(false)
									a.switchPetHouse(entry.Value, 0)
								})
							}
						})
					})
				})
			},
		}
	}
	trigger.OnClick(func() {
		isSelfOpen := openSig.Peek() && a.petsState.filterDraft.Open == "pet-house"
		if !isSelfOpen {
			a.petsState.filterDraft.Open = "pet-house"
			a.petsPopoverAnimate = "pet-house"
			a.petsState.toolbarPopoverSpec = makeSpec()
			a.prepareAnchoredPopover(popLayout, trigger, panelWidth, estPanelH)
			if openSig.Peek() {
				openSig.Set(false)
			}
			openSig.Set(true)
		} else {
			a.petsState.filterDraft.Open = ""
			a.petsPopoverAnimate = ""
			openSig.Set(false)
		}
	})
}

var petQueryFieldChoices = []petMenuChoice{
	{"race", "种族"},
	{"name", "名称"},
	{"number", "编号"},
	{"gene", "词条"},
}

func petQueryFieldValue(field string) string {
	for _, choice := range petQueryFieldChoices {
		if choice.Value == field {
			return field
		}
	}
	return "race"
}

func petQueryPlaceholder(field string) string {
	switch petQueryFieldValue(field) {
	case "name":
		return "搜索名称"
	case "number":
		return "搜索编号"
	case "gene":
		return "搜索词条"
	default:
		return "搜索种族"
	}
}

type scopedQueryBox struct {
	choices     []petMenuChoice
	current     string
	placeholder string
	querySig    *ui.Signal[string]
	width       float32
	height      float32
	isOpen      func() bool
	shouldAnim  func() bool
	onToggle    func(bool)
	onSelect    func(string)
}

func (a *nativeApp) petQuerySearchBox(querySig *ui.Signal[string]) {
	current := petQueryFieldValue(a.petsState.queryField)
	boxWidth := float32(220)
	if w := ui.Current().Size().Get().Width; w > 0 && w < 1120 {
		boxWidth = 168
	}
	a.scopedQuerySearchBox(scopedQueryBox{
		choices:     petQueryFieldChoices,
		current:     current,
		placeholder: petQueryPlaceholder(current),
		querySig:    querySig,
		width:       boxWidth,
		height:      38,
		isOpen:      func() bool { return a.petsState.filterDraft.Open == "pet-query-field" },
		shouldAnim: func() bool {
			if a.petsPopoverAnimate == "pet-query-field" {
				a.petsPopoverAnimate = ""
				return true
			}
			return false
		},
		onToggle: func(next bool) {
			if next {
				a.petsState.filterDraft.Open = "pet-query-field"
				a.petsPopoverAnimate = "pet-query-field"
			} else {
				a.petsState.filterDraft.Open = ""
				a.petsPopoverAnimate = ""
			}
		},
		onSelect: func(val string) {
			a.petsState.queryField = val
			a.petsState.filterDraft.Open = ""
			a.petsState.collection.lastN = -1
			a.invalidate()
		},
	})
}

func (a *nativeApp) scopedQuerySearchBox(cfg scopedQueryBox) {
	label := cfg.choices[0].Label
	for _, choice := range cfg.choices {
		if choice.Value == cfg.current {
			label = choice.Label
			break
		}
	}

	borderColor := s.RGBA(0, 0, 0, 0.08)
	hoverBorder := s.RGBA(0, 0, 0, 0.16)
	if a.dark {
		borderColor = s.RGBA(255, 255, 255, 0.09)
		hoverBorder = s.RGBA(255, 255, 255, 0.18)
	}
	iconColor := s.RGBA(a.pal.muted.R, a.pal.muted.G, a.pal.muted.B, 0.72)

	poppedSig := ui.NewSignal(cfg.isOpen != nil && cfg.isOpen())
	var trigger, shell ui.Element
	shell = ui.Row().Style(
		s.Basis(cfg.width), s.MinWidth(180), s.MaxWidth(cfg.width), s.Shrink(1), s.Height(cfg.height),
		s.Radius(10), s.Padding(0, 8, 0, 4), s.Gap(6), s.Align(s.Center),
		s.Background(a.pal.surface), s.BorderWidth(1), s.BorderColor(borderColor),
		s.Hover(s.BorderColor(hoverBorder)),
	).Children(func() {
		trigger = motionButton().Label(label).Style(
			s.Height(30), s.Padding(0, 8), s.Radius(7), s.NoShrink(true),
			s.Background(s.Transparent), s.BorderWidth(0),
			s.Align(s.Center), s.Justify(s.Center),
			s.Hover(s.Background(a.pal.hover)),
		).Children(func() {
			ui.Row().Style(s.Align(s.Center), s.Gap(3)).Children(func() {
				ui.Text(label).Style(s.FontSize(12.5), s.TextColor(a.pal.ink), s.NoWrap(true))
				ui.Text("▾").Style(s.FontSize(10), s.TextColor(a.pal.muted), s.NoWrap(true))
			})
		})
		ui.Box().Style(s.Width(1), s.Height(18), s.Background(a.pal.line), s.NoShrink(true))
		ui.Icon(iconSearch).Style(s.Width(14), s.Height(14), s.NoShrink(true), s.TextColor(iconColor))
		el := ui.TextInput(cfg.querySig).Placeholder(cfg.placeholder)
		el.Style(
			s.Grow(1), s.MinWidth(0), s.Height(s.Fill),
			s.Padding(0), s.BorderWidth(0), s.Background(s.Transparent),
			s.FontSize(12.5), s.TextColor(a.pal.ink),
		)
		a.bindSearchInput(cfg.placeholder, el)
		if cfg.querySig.Peek() != "" {
			clearBtn := closeButton().Label("清空搜索").Style(
				s.Width(20), s.Height(20), s.Radius(10), s.NoShrink(true),
				s.Background(s.Transparent), s.Align(s.Center), s.Justify(s.Center),
				s.Hover(s.Background(a.pal.hover)),
			).Children(func() {
				ui.Icon(iconClose).Style(s.Width(11), s.Height(11), s.TextColor(a.pal.muted))
			})
			clearBtn.OnClick(func() {
				cfg.querySig.Set("")
			})
		}
	})

	panelWidth := float32(96)
	for _, choice := range cfg.choices {
		panelWidth = max32(panelWidth, nativeCatalogMeasureText(choice.Label, 13)+42)
	}
	height := float32(len(cfg.choices)*33 + 2)
	popKey := "scoped-query:" + cfg.current
	if len(cfg.choices) > 0 {
		popKey = "scoped-query:" + cfg.choices[0].Value
	}
	popLayout := a.popoverLayout(popKey)
	popLayout.alignStart = true
	trigger.OnClick(func() {
		next := !poppedSig.Get()
		if cfg.onToggle != nil {
			cfg.onToggle(next)
		}
		if next {
			a.prepareAnchoredPopover(popLayout, shell, panelWidth, height+10)
		}
		poppedSig.Set(next)
	})
	a.anchoredPopoverDialog(shell, poppedSig, popLayout, "pet-toolbar-popover", panelWidth, height+10, cfg.shouldAnim, func() {
		a.glassPopoverCard(panelWidth, 1, func() {
			ui.Column().Style(s.Width(panelWidth-10), s.Height(height), s.Gap(1)).Children(func() {
				for _, choice := range cfg.choices {
					choice := choice
					a.petSelectOptionRow(panelWidth-10, choice.Label, "", cfg.current == choice.Value, false, func() {
						if cfg.onSelect != nil {
							cfg.onSelect(choice.Value)
						}
					})
				}
			})
		})
	})
	ui.Effect(func() {
		if !poppedSig.Get() && cfg.isOpen != nil && cfg.isOpen() && cfg.onToggle != nil {
			cfg.onToggle(false)
		}
	})
}

func (a *nativeApp) petSortToolbarMenu() {
	laborEnabled := len(a.petsState.filter.Values["工种"]) == 1
	if a.petsState.sort == "labor" && !laborEnabled {
		a.petsState.sort = "box"
	}
	type sortEntry struct {
		Value    string
		Label    string
		Disabled bool
	}
	entries := []sortEntry{
		{"box", "小屋顺序", false},
		{"grade", "总评降序", false},
		{"level", "等级降序", false},
		{"number", "图鉴编号", false},
		{"favor", "好感等级降序", false},
		{"speed", "骑乘速度降序", false},
		{"labor", "所选工种评分降序", !laborEnabled},
	}
	label := "小屋顺序"
	for _, entry := range entries {
		if entry.Value == a.petsState.sort {
			label = entry.Label
			break
		}
	}
	width := petToolbarMenuWidth(label, false, true)
	panelWidth := width
	for _, entry := range entries {
		panelWidth = max32(panelWidth, nativeCatalogMeasureText(entry.Label, 13)+42)
	}
	height := float32(len(entries)*33 + 2)
	a.petToolbarPopover("pet-sort", width, panelWidth, height, false, false, nil, func() {
		ui.Row().Style(s.Align(s.Center), s.Gap(6), s.MinWidth(0)).Children(func() {
			a.petToolbarIcon(iconSort, false)
			ui.Text(label).Style(s.FontSize(12.5), s.TextColor(a.pal.ink), s.NoWrap(true), s.Ellipsis(label))
		})
	}, func(rowWidth float32) {
		for _, entry := range entries {
			entry := entry
			a.petSelectOptionRow(rowWidth, entry.Label, "", a.petsState.sort == entry.Value, entry.Disabled, func() {
				a.petsState.sort = entry.Value
				a.petsState.filterDraft.Open = ""
				a.petsState.collection.lastN = -1
				a.invalidate()
			})
		}
	})
}

func (a *nativeApp) petHouseButton(label string, disabled bool, action func()) {
	opacity := float32(1)
	attrs := []s.Attr{s.Width(42), s.Height(40), s.Radius(9), s.Background(a.pal.paper), s.BorderWidth(1), s.BorderColor(a.pal.line), s.Align(s.Center), s.Justify(s.Center)}
	var b ui.Element
	if disabled {
		opacity = 0.4
		attrs = append(attrs, s.Opacity(opacity), s.Cursor(s.CursorDefault))
		b = ui.ButtonBase().Style(attrs...)
	} else {
		attrs = append(attrs, s.Opacity(opacity), s.Hover(s.Background(a.pal.hover)))
		b = motionButton().Style(attrs...)
	}
	b.Children(func() {
		ui.Text(label).Style(s.FontSize(24), s.TextColor(a.pal.ink))
	})
	b.OnClick(func() {
		if !disabled {
			action()
		}
	})
}

// petLiveButton 是工具条上的「实时」开关，对应旧版 .quiet.pets-live：
// 无边框、透明底、muted 文字；开启时 accent-soft 底 + accent 字，圆点转绿并带脉冲。
func (a *nativeApp) petLiveButton() {
	on := a.petsState.live
	text := a.pal.muted
	bg := s.RGBA(0, 0, 0, 0)
	attrs := []s.Attr{s.Height(38), s.Radius(8), s.Padding(0, 12, 0, 6), s.BorderWidth(1), s.BorderColor(s.RGBA(0, 0, 0, 0)), s.Align(s.Center), s.Justify(s.Center)}
	if on {
		text = a.pal.accent
		bg = a.pal.accentSoft
	} else {
		attrs = append(attrs, s.Hover(s.Background(a.pal.hover)))
	}
	attrs = append(attrs, s.Background(bg))
	b := motionButton().Style(attrs...).Children(func() {
		ui.Row().Style(s.Gap(2), s.Align(s.Center)).Children(func() {
			a.petLiveDot(on)
			ui.Text("实时").Style(s.FontSize(12.5), s.TextColor(text), s.NoWrap(true))
		})
	})
	b.OnClick(func() {
		a.setPetsLive(!on)
	})
}

// petLiveDot 画 7px 状态点；开启时外加一圈从 0 扩到 6px 再淡出的脉冲光晕，
// 对应 .live-dot 上的 box-shadow 动画与 @keyframes live-pulse（2s ease-out）。
// 只通过局部信号重绘这颗 19×19 的圆点，不再每 16ms 调 a.invalidate() 重建整页，
// 避免频繁重建把按钮点击吞掉或拖卡主线程。
func (a *nativeApp) petLiveDot(on bool) {
	const box = 19
	tick := ui.NewSignal(0)
	ui.Dynamic(func() {
		_ = tick.Get()
		c := ui.Current()
		liveNow := a.petsState.live
		ui.Box().Style(s.Width(box), s.Height(box), s.NoShrink(true)).Draw(func(p *ui.Painter, r ui.Rect) {
			cx, cy := r.X+r.W/2, r.Y+r.H/2
			if liveNow {
				phase := float32(time.Since(a.livePulseStart).Seconds() / 2)
				phase -= float32(math.Floor(float64(phase)))
				// 0→70% 扩散并淡出；70→100% 两端都是透明，不用画。
				if phase < 0.7 {
					q := cssEaseOut(phase / 0.7)
					radius := 3.5 + 6*q
					p.Fill(ui.Rect{X: cx - radius, Y: cy - radius, W: radius * 2, H: radius * 2},
						s.RGBA(63, 138, 99, 0.33*(1-q)), radius)
				}
			}
			p.Fill(ui.Rect{X: cx - 3.5, Y: cy - 3.5, W: 7, H: 7}, a.liveDotColor(liveNow), 3.5)
		})
		if liveNow || time.Since(a.liveDotAt) < 250*time.Millisecond {
			c.After(16*time.Millisecond, func() {
				if a.petsState.live || time.Since(a.liveDotAt) < 250*time.Millisecond {
					tick.Update(func(v int) int { return v + 1 })
				}
			})
		}
	})
}

// liveDotColor 让圆点底色按 .live-dot 的 transition .2s ease-out 过渡，而不是硬切。
func (a *nativeApp) liveDotColor(on bool) s.Color {
	from, to := s.Hex("#b4c1b6"), s.Hex("#3f8a63")
	if !on {
		from, to = to, from
	}
	k := float32(time.Since(a.liveDotAt).Seconds() / 0.2)
	if k >= 1 {
		return to
	}
	k = cssEaseOut(k)
	mix := func(f, t uint8) uint8 {
		return uint8(float32(f) + (float32(t)-float32(f))*k)
	}
	return s.RGBA(mix(from.R, to.R), mix(from.G, to.G), mix(from.B, to.B), float32(mix(from.A, to.A))/255)
}

// cssEaseOut 求 CSS ease-out（cubic-bezier(0,0,.58,1)）在 t 处的进度。
