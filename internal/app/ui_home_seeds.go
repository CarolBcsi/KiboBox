package app

import (
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const (
	seedWarehouseSlots = 12
	seedGridCols       = 6
	seedCardHeight     = 134
)

const (
	seedFilterAll      = 0
	seedFilterUpgrade  = 1
	seedFilterFertile  = 2
	seedSortDefault    = 0
	seedSortCount      = 1
	seedSortStar       = 2
	seedSortEfficiency = 3
	seedSelPrefixWh    = "wh:"
	seedSelPrefixBag   = "bag:"
)

var (
	// 详情弹窗内切换「基础信息 / 作物数量 / 半成品数量」时的平滑高度伸缩动画
	seedDetailHeightMotion = &ui.Transition{
		Animation: ui.Animation{Spring: ui.SpringOptions{Duration: 300 * time.Millisecond, Bounce: 0.04}},
		Height:    true,
	}
	// 饱满圆角五角星，替代字号偏小的文本 ★
	iconSeedStar   = ui.MustParseSVG([]byte(`<svg viewBox="0 0 24 24" fill="currentColor"><path d="M12 2.4c.5 0 .95.28 1.17.73l2.44 4.94 5.45.79c.5.07.91.42 1.07.9.15.48.02 1-.34 1.35l-3.94 3.84.93 5.43c.09.5-.12 1-.53 1.29-.41.3-.95.34-1.4.1L12 19.2l-4.85 2.57c-.45.24-.99.2-1.4-.1-.41-.29-.62-.79-.53-1.29l.93-5.43-3.94-3.84c-.36-.35-.49-.87-.34-1.35.16-.48.57-.83 1.07-.9l5.45-.79 2.44-4.94c.22-.45.67-.73 1.17-.73z"/></svg>`))
	iconSeedClock  = ui.MustParseSVG([]byte(`<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><circle cx="12" cy="12" r="9"/><path d="M12 7v5l3 2"/></svg>`))
	iconSeedBasket = ui.MustParseSVG([]byte(`<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M5 11h14l-1.5 8h-11L5 11z"/><path d="M9 11l2-6"/><path d="M15 11l-2-6"/><path d="M3 11h18"/></svg>`))
)

type seedSlotEntry struct {
	ItemID int
	CropID int
	Name   string
	Count  float64
	Row    *cookSeedRow
	Star   int
	Image  string
	Short  string
	SlotNo int // 1-based，仅仓库槽位使用
}

type seedUpgradeHint struct {
	Short   string
	BagStar int
	WhStar  int
	BagName string
}

type seedBoardData struct {
	warehouse     []seedSlotEntry
	bag           []seedSlotEntry
	bagTotalCount float64
	catalogCount  int
	hasSync       bool
	liveManaged   bool               // true 表示当前仓库/背包由 kogyoku.seedkeeper 实时提供
	seedKeeper    *seedKeeperRuntime // 实时托管状态与生效规则
	maxWhStar     map[string]int     // 仓库内每种作物当前最高星级
	whByName      map[string]seedSlotEntry
	bagByName     map[string]seedSlotEntry
	upgrades      []seedUpgradeHint // 待选里比仓库同作物更高星的种子
}

func seedSelKey(source, name string) string {
	return source + name
}

func parseSeedSelKey(key string) (source, name string) {
	if strings.HasPrefix(key, seedSelPrefixWh) {
		return seedSelPrefixWh, strings.TrimPrefix(key, seedSelPrefixWh)
	}
	if strings.HasPrefix(key, seedSelPrefixBag) {
		return seedSelPrefixBag, strings.TrimPrefix(key, seedSelPrefixBag)
	}
	return "", key
}

func seedShortName(name string) string {
	short := strings.TrimSpace(name)
	for _, prefix := range []string{"普通", "优质", "卓越", "完美", "臻品", "耀目"} {
		if strings.HasPrefix(short, prefix) && len(short) > len(prefix) {
			short = strings.TrimPrefix(short, prefix)
			break
		}
	}
	short = strings.TrimSuffix(short, "种子")
	if short == "" {
		return strings.TrimSpace(name)
	}
	return short
}

func seedCropBaseKey(row *cookSeedRow, name string) string {
	if row != nil && row.Metrics.CropName != "" {
		return seedShortName(row.Metrics.CropName)
	}
	return seedShortName(name)
}

func seedStarColor(star int) s.Color {
	switch star {
	case 2:
		return s.Hex("#59a96a") // 优质 · 翠绿
	case 3:
		return s.Hex("#4a8fd9") // 卓越 · 天蓝
	case 4:
		return s.Hex("#9a63d6") // 完美 · 星紫
	case 5:
		return s.Hex("#d99538") // 臻品 · 流金
	default:
		return s.Hex("#9ea5b1") // 普通 · 灰银
	}
}

func seedInferStar(row *cookSeedRow, name string) int {
	if row != nil && row.Seed != nil && row.Seed.Star > 0 {
		return row.Seed.Star
	}
	trimmed := strings.TrimSpace(name)
	switch {
	case strings.HasPrefix(trimmed, "臻品"), strings.HasPrefix(trimmed, "耀目"):
		return 5
	case strings.HasPrefix(trimmed, "完美"):
		return 4
	case strings.HasPrefix(trimmed, "卓越"):
		return 3
	case strings.HasPrefix(trimmed, "优质"):
		return 2
	default:
		return 1
	}
}

func seedStarLabel(star int) string {
	switch star {
	case 1:
		return "普通"
	case 2:
		return "优质"
	case 3:
		return "卓越"
	case 4:
		return "完美"
	case 5:
		return "臻品"
	default:
		return "未知"
	}
}

func seedStarsCount(star int) int {
	if star < 1 {
		return 1
	}
	if star > 5 {
		return 5
	}
	return star
}

func seedStarsText(star int) string {
	return strings.Repeat("★", seedStarsCount(star))
}

func seedFormatGrowDuration(minutes float64) string {
	if minutes <= 0 {
		return "—"
	}
	total := int(math.Round(minutes))
	h := total / 60
	m := total % 60
	if h > 0 {
		return fmt.Sprintf("%02d时%02d分", h, m)
	}
	return fmt.Sprintf("%02d分", m)
}

func seedBagGridMinHeight(totalBag int) float64 {
	rows := (totalBag + seedGridCols - 1) / seedGridCols
	if rows < 1 {
		rows = 1
	}
	return float64(rows*seedCardHeight + (rows-1)*10)
}

func seedOnlyFertile(row *cookSeedRow) bool {
	if row == nil || row.Seed == nil {
		return false
	}
	hasFertile := false
	for _, field := range row.Seed.Fields {
		if field == "良田" {
			hasFertile = true
		}
		if field == "旱田" {
			return false
		}
	}
	return hasFertile
}

func (b seedBoardData) isHigherThanWarehouse(entry seedSlotEntry) bool {
	whStar := b.maxWhStar[seedCropBaseKey(entry.Row, entry.Name)]
	return whStar > 0 && entry.Star > whStar
}

func (b seedBoardData) findSelected(selKey string) (entry *seedSlotEntry, fromWarehouse bool) {
	if selKey == "" {
		return nil, false
	}
	src, name := parseSeedSelKey(selKey)
	if src == seedSelPrefixWh || src == "" {
		for i := range b.warehouse {
			if b.warehouse[i].Name == name {
				return &b.warehouse[i], true
			}
		}
	}
	if src == seedSelPrefixBag || src == "" {
		for i := range b.bag {
			if b.bag[i].Name == name {
				return &b.bag[i], false
			}
		}
	}
	return nil, false
}

func (a *nativeApp) buildSeedBoardData() seedBoardData {
	allSeeds := a.analyzeCook().Seeds
	res := seedBoardData{
		catalogCount: len(allSeeds),
		maxWhStar:    map[string]int{},
		whByName:     map[string]seedSlotEntry{},
		bagByName:    map[string]seedSlotEntry{},
	}
	byName := map[string]*cookSeedRow{}
	byID := map[int]*cookSeedRow{}
	byBaseStar := map[string]*cookSeedRow{}
	for _, row := range allSeeds {
		if row == nil || row.Seed == nil {
			continue
		}
		byName[row.Seed.Name] = row
		if id, err := strconv.Atoi(strings.TrimSpace(row.Seed.ID)); err == nil && id > 0 {
			byID[id] = row
		}
		if itemIDStr, ok := a.cookSeedItem[row.Seed.Name]; ok {
			if id, err := strconv.Atoi(strings.TrimSpace(itemIDStr)); err == nil && id > 0 {
				byID[id] = row
			}
		}
		base := seedCropBaseKey(row, row.Seed.Name)
		star := seedInferStar(row, row.Seed.Name)
		if base != "" && star > 0 {
			byBaseStar[fmt.Sprintf("%s#%d", base, star)] = row
		}
	}
	invNameByID := map[int]string{}
	if a.inventory != nil {
		for _, it := range a.inventory.Items {
			if it.ID > 0 && strings.TrimSpace(it.Name) != "" {
				invNameByID[int(it.ID)] = strings.TrimSpace(it.Name)
			}
		}
		for _, it := range a.inventory.SeedWarehouse {
			if it.ID > 0 && strings.TrimSpace(it.Name) != "" {
				invNameByID[int(it.ID)] = strings.TrimSpace(it.Name)
			}
		}
	}

	if sk, ok := a.activeSeedKeeperRuntime(); ok {
		return a.buildSeedBoardFromSeedKeeper(res, sk, byName, byID, byBaseStar, invNameByID)
	}
	if a.inventory == nil {
		return res
	}
	res.hasSync = len(a.inventory.SeedWarehouse) > 0 || len(a.inventory.Items) > 0

	// 1. 种子仓库：优先按 inventory.Items 中 seed_warehouse_count > 0 的出现顺序还原（更贴近游戏内顺序），
	//    再用 inventory.SeedWarehouse 补齐缺失项。
	whSeen := map[string]bool{}
	appendWh := func(name string, count float64) {
		name = strings.TrimSpace(name)
		if name == "" || count <= 0 || whSeen[name] {
			return
		}
		whSeen[name] = true
		row := byName[name]
		star := seedInferStar(row, name)
		image := ""
		if row != nil && row.Seed != nil {
			image = row.Seed.Image
		}
		entry := seedSlotEntry{
			Name:   name,
			Count:  count,
			Row:    row,
			Star:   star,
			Image:  image,
			Short:  seedShortName(name),
			SlotNo: len(res.warehouse) + 1,
		}
		res.warehouse = append(res.warehouse, entry)
		res.whByName[name] = entry
		base := seedCropBaseKey(row, name)
		if star > res.maxWhStar[base] {
			res.maxWhStar[base] = star
		}
	}
	hasExplicitSlot := false
	for _, it := range a.inventory.SeedWarehouse {
		if it.Slot > 0 {
			hasExplicitSlot = true
			break
		}
	}
	if hasExplicitSlot {
		ordered := append([]nativeInventoryItem(nil), a.inventory.SeedWarehouse...)
		sort.SliceStable(ordered, func(i, j int) bool {
			si, sj := ordered[i].Slot, ordered[j].Slot
			if si <= 0 {
				si = 1 << 30
			}
			if sj <= 0 {
				sj = 1 << 30
			}
			return si < sj
		})
		for _, it := range ordered {
			cnt := it.SeedWarehouseCount
			if cnt <= 0 {
				cnt = it.Count
			}
			appendWh(it.Name, cnt)
		}
		for _, it := range a.inventory.Items {
			if it.ItemType == 310 && it.SeedWarehouseCount > 0 {
				appendWh(it.Name, it.SeedWarehouseCount)
			}
		}
	} else {
		for _, it := range a.inventory.Items {
			if it.ItemType == 310 && it.SeedWarehouseCount > 0 {
				appendWh(it.Name, it.SeedWarehouseCount)
			}
		}
		for _, it := range a.inventory.SeedWarehouse {
			cnt := it.SeedWarehouseCount
			if cnt <= 0 {
				cnt = it.Count
			}
			appendWh(it.Name, cnt)
		}
	}

	// 2. 待选种子：仅包含背包内有余量（bag_count > 0）的种子。
	bagSeen := map[string]bool{}
	for _, it := range a.inventory.Items {
		if it.ItemType != 310 || it.BagCount <= 0 {
			continue
		}
		name := strings.TrimSpace(it.Name)
		if name == "" || bagSeen[name] {
			continue
		}
		bagSeen[name] = true
		row := byName[name]
		star := seedInferStar(row, name)
		image := ""
		if row != nil && row.Seed != nil {
			image = row.Seed.Image
		}
		entry := seedSlotEntry{
			Name:  name,
			Count: it.BagCount,
			Row:   row,
			Star:  star,
			Image: image,
			Short: seedShortName(name),
		}
		res.bag = append(res.bag, entry)
		res.bagByName[name] = entry
		res.bagTotalCount += it.BagCount
		base := seedCropBaseKey(row, name)
		if whStar := res.maxWhStar[base]; whStar > 0 && star > whStar {
			res.upgrades = append(res.upgrades, seedUpgradeHint{
				Short:   entry.Short,
				BagStar: star,
				WhStar:  whStar,
				BagName: name,
			})
		}
	}
	return res
}

func (a *nativeApp) seedDetailOpenSignal() *ui.Signal[bool] {
	if a.homeState.seedDetailOpen == nil {
		a.homeState.seedDetailOpen = ui.NewSignal(false)
	}
	return a.homeState.seedDetailOpen
}

func (a *nativeApp) ensureSeedSignals() {
	if a.homeState.seedViewSig == nil {
		a.homeState.seedViewSig = ui.NewSignal(a.homeState.seedView)
	}
	if a.homeState.seedFilterSig == nil {
		a.homeState.seedFilterSig = ui.NewSignal(a.homeState.seedFilter)
	}
	if a.homeState.seedSortSig == nil {
		a.homeState.seedSortSig = ui.NewSignal(a.homeState.seedSort)
	}
	if a.homeState.seedQuerySig == nil {
		a.homeState.seedQuerySig = ui.NewSignal(a.homeState.seedQuery)
	}
	if a.homeState.seedSelSig == nil {
		a.homeState.seedSelSig = ui.NewSignal(a.homeState.seedSelected)
	}
	if a.homeState.seedDetailTabSig == nil {
		a.homeState.seedDetailTabSig = ui.NewSignal(0)
	}
	if a.homeState.seedPreferHighStarSig == nil {
		a.homeState.seedPreferHighStar = a.settings.SeedPreferHighStar
		a.homeState.seedPreferHighStarSig = ui.NewSignal(a.homeState.seedPreferHighStar)
	}
	_ = a.seedDetailOpenSignal()
	_ = a.seedForecastOpenSignal()
	_ = a.seedLiveHeaderSignal()
	_ = a.seedLiveBagSignal()
	_ = a.seedLiveModalSignal()
	for i := 0; i < seedWarehouseSlots; i++ {
		_ = a.seedLiveSlotSignal(i)
	}
	if a.homeState.seedViewSig.Peek() != a.homeState.seedView {
		a.homeState.seedViewSig.Set(a.homeState.seedView)
	}
	if a.homeState.seedFilterSig.Peek() != a.homeState.seedFilter {
		a.homeState.seedFilterSig.Set(a.homeState.seedFilter)
	}
	if a.homeState.seedSortSig.Peek() != a.homeState.seedSort {
		a.homeState.seedSortSig.Set(a.homeState.seedSort)
	}
	if a.homeState.seedQuerySig.Peek() != a.homeState.seedQuery {
		a.homeState.seedQuerySig.Set(a.homeState.seedQuery)
	}
	if a.homeState.seedSelSig.Peek() != a.homeState.seedSelected {
		a.homeState.seedSelSig.Set(a.homeState.seedSelected)
	}
	if a.homeState.seedPreferHighStarSig.Peek() != a.homeState.seedPreferHighStar {
		a.homeState.seedPreferHighStarSig.Set(a.homeState.seedPreferHighStar)
	}
}

func (a *nativeApp) seedDetailPanelSize() (float32, float32) {
	w, h := float32(396), float32(340)
	if a.win != nil {
		ww, wh := a.win.ContentSize()
		if ww > 0 {
			w = min32(w, max32(float32(ww)-48, 320))
		}
		if wh > 0 {
			h = min32(h, max32(float32(wh)-64, 280))
		}
	}
	return w, h
}

func (a *nativeApp) openSeedDetail(selKey string, anchor ui.Element) {
	a.ensureSeedSignals()
	panelW, panelH := a.seedDetailPanelSize()
	a.prepareDialogGrow(&a.homeState.seedDetailGrow, anchor, panelW, panelH)
	a.homeState.seedSelected = selKey
	a.homeState.seedSelSig.Set(selKey)
	a.homeState.seedDetailTabSig.Set(0)
	a.seedDetailOpenSignal().Set(true)
}

func (a *nativeApp) homeSeeds() {
	a.ensureSeedSignals()
	a.syncSeedKeeperLiveWatcher()
	board := a.buildSeedBoardData()
	a.recordSeedLiveFingerprints(board)
	// 数据刷新后若此前选中的种子已不在仓库/背包中，预先清理选中态
	if a.homeState.seedSelected != "" {
		if entry, _ := board.findSelected(a.homeState.seedSelected); entry == nil {
			a.homeState.seedSelected = ""
			a.homeState.seedSelSig.Set("")
			a.seedDetailOpenSignal().Set(false)
		}
	}
	viewPillKey := nextPillMountKey("seed-view")
	ui.Column().Style(s.Width(s.Fill), s.Gap(14)).Children(func() {
		a.homeSeedsHeaderBar(viewPillKey)
		a.innerSwap(a.homeState.seedViewSig, false, 0, func(view int) {
			if view == 1 {
				a.homeSeedsCatalog()
				return
			}
			ui.Column().Style(s.Width(s.Fill), s.Gap(14)).Children(func() {
				a.homeSeedsWarehouseCard()
				a.homeSeedsBagSection()
			})
		})
	})
}

type seedTopBarState struct {
	hasSync     bool
	liveManaged bool
	summary     string
}

func (a *nativeApp) homeSeedsHeaderBar(viewPillKey string) {
	topMemo := ui.NewMemo(func() seedTopBarState {
		_ = a.seedLiveHeaderSignal().Get()
		board := a.buildSeedBoardData()
		summary := fmt.Sprintf("尚未同步游戏种子数据，可先切到「全部图鉴」查看 %d 种种子指标。", board.catalogCount)
		if board.hasSync {
			summary = fmt.Sprintf("种子仓库 %d/%d · 待选种子 %d 种 · 背包共 %s 颗",
				len(board.warehouse), seedWarehouseSlots, len(board.bag), a.fmtCount(board.bagTotalCount))
		}
		return seedTopBarState{
			hasSync:     board.hasSync,
			liveManaged: board.liveManaged,
			summary:     summary,
		}
	})
	hasSyncMemo := ui.NewMemo(func() bool { return topMemo.Get().hasSync })
	syncBadgeStyle := s.Of(
		s.Background(mixColor(a.pal.line, a.pal.paper, 0.35)),
		s.BorderColor(a.pal.line),
	)
	liveBadgeStyle := s.Of(
		s.Background(mixColor(s.Hex("#1f7a4c"), a.pal.paper, 0.10)),
		s.BorderColor(mixColor(s.Hex("#1f7a4c"), a.pal.line, 0.30)),
	)
	ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(12), s.Wrap(true)).Children(func() {
		ui.Row().Style(s.Align(s.Center), s.Gap(10), s.Wrap(true)).Children(func() {
			ui.Dynamic(func() {
				if !hasSyncMemo.Get() {
					return
				}
				ui.Box().Style(
					s.Width(68), s.Padding(2, 0), s.Radius(999),
					s.Align(s.Center), s.Justify(s.Center),
					s.BorderWidth(1), s.Overflow(s.Clip),
					ui.Animate(pillSizeMotion),
					s.Dynamic(func() s.Attr {
						if topMemo.Get().liveManaged {
							return liveBadgeStyle
						}
						return syncBadgeStyle
					}),
				).Children(func() {
					ui.Text(func() string {
						if topMemo.Get().liveManaged {
							return "托管实时"
						}
						return "同步快照"
					}).Style(
						s.FontSize(11), s.FontWeight(s.Bold), s.NoWrap(true),
						ui.Animate(pillSizeMotion),
						s.TextColor(func() s.Color {
							if topMemo.Get().liveManaged {
								return s.Hex("#1f7a4c")
							}
							return a.pal.muted
						}),
					).ContentTransition(pillTextMorphMotion)
				})
			})
			ui.Text(func() string {
				return topMemo.Get().summary
			}).Style(s.FontSize(12.5), s.TextColor(a.pal.muted)).ContentTransition(pillTextMorphMotion)
		})
		ui.Box().Style(s.Grow(1))
		ui.Dynamic(func() {
			cur := a.homeState.seedViewSig.Get()
			ui.Row().Key("seed-view-seg").Style(
				s.Gap(2), s.Padding(3), s.Radius(999),
				s.Background(mixColor(a.pal.paper, a.pal.line, 0.25)),
				s.BorderWidth(1), s.BorderColor(a.pal.line),
			).Children(func() {
				for i, label := range []string{"仓库视图", "全部图鉴"} {
					idx := i
					active := cur == idx
					b := motionButton().Key("seed-view-"+label).Style(
						s.Padding(5, 13), s.Radius(999), s.Position(s.Relative),
						s.Background(s.RGBA(0, 0, 0, 0)),
					).Children(func() {
						if active {
							a.selectionPill(viewPillKey, 999, a.pal.accentSoft, selectionPillMotion,
								s.BorderWidth(1), s.BorderColor(mixColor(a.pal.accent, a.pal.line, 0.45))).Key("pill")
						}
						tc := a.pal.muted
						fw := s.Regular
						if active {
							tc = a.pal.accent
							fw = s.Bold
						}
						ui.Text(label).Key("label").Style(
							s.Position(s.Relative), s.ZIndex(1),
							s.FontSize(12), s.FontWeight(fw), s.TextColor(tc), s.NoWrap(true),
						)
					})
					b.OnClick(func() {
						old := a.homeState.seedView
						if old != idx {
							if idx > old {
								a.innerDirection = -1
							} else {
								a.innerDirection = 1
							}
							a.homeState.seedView = idx
							a.homeState.seedViewSig.Set(idx)
						}
					})
				}
			})
		})
	})
}

func (a *nativeApp) homeSeedsWarehouseCard() {
	ui.Column().Style(
		s.Width(s.Fill),
		s.Padding(16, 18),
		s.Gap(12),
		s.Radius(16),
		s.Background(a.pal.paper),
		s.BorderWidth(1),
		s.BorderColor(a.pal.line),
	).Children(func() {
		hdr := a.seedWarehouseHeaderMemo()
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(10), s.Wrap(true)).Children(func() {
			ui.Text("种子仓库").Style(s.FontSize(15), s.FontWeight(s.Bold), s.TextColor(a.pal.ink))
			ui.Row().Style(s.Grow(1), s.MinWidth(0), s.Align(s.Center), s.Gap(10), s.Wrap(true)).Children(func() {
				ui.Box().Style(
					s.Padding(2, 8), s.Radius(999), s.Background(a.pal.accentSoft),
					s.Overflow(s.Clip), ui.Animate(pillSizeMotion),
				).Children(func() {
					ui.Text(func() string {
						return fmt.Sprintf("%d / %d", hdr.Get().warehouseCnt, seedWarehouseSlots)
					}).Style(s.FontSize(11.5), s.FontWeight(s.Bold), s.TextColor(a.pal.accent), s.NoWrap(true)).
						ContentTransition(pillNumericMotion)
				})
				ui.Text(func() string {
					st := hdr.Get()
					if st.liveManaged {
						if st.lowStarFirst {
							return "种子仓托管中 · 按低星优先（1★→5★）自动补仓与排序"
						}
						return "种子仓托管中 · 按高星优先（5★→1★）自动补仓与排序"
					}
					if st.preferHigh {
						return "已开启优先播种高星（同星按仓库槽位依次播种）"
					}
					return "奇波会按仓库槽位依次播种"
				}).Style(s.FontSize(12), s.TextColor(a.pal.muted)).ContentTransition(pillTextMorphMotion)
				ui.Box().Style(s.Grow(1))
				a.seedForecastHeaderControls(hdr)
			})
		})
		ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(a.pal.line))

		// 固定 6 × 2 共 12 槽位：每格独立订阅自己的信号，只重绘真正变化的那一格
		for rowIdx := 0; rowIdx < 2; rowIdx++ {
			ui.Row().Style(s.Width(s.Fill), s.Gap(10)).Children(func() {
				for colIdx := 0; colIdx < seedGridCols; colIdx++ {
					slotIdx := rowIdx*seedGridCols + colIdx
					ui.Row().Style(s.Grow(1), s.Basis(0), s.MinWidth(0)).Children(func() {
						ui.Dynamic(func() {
							_ = a.seedLiveSlotSignal(slotIdx).Get()
							board := a.buildSeedBoardData()
							if slotIdx < len(board.warehouse) {
								a.seedUnifiedCard(board.warehouse[slotIdx], seedSelPrefixWh, false)
							} else {
								a.seedEmptySlotCard()
							}
						})
					})
				}
			})
		}
	})
}

func (a *nativeApp) seedStarIcons(star int, size float32, color s.Color) {
	count := seedStarsCount(star)
	ui.Row().Style(s.Align(s.Center), s.Gap(1.5)).Children(func() {
		for i := 0; i < count; i++ {
			ui.Icon(iconSeedStar).Style(s.Width(size), s.Height(size), s.TextColor(color))
		}
	})
}

// seedUnifiedCard 统一仓库槽位与待选种子的卡片视觉语言：
// 顶部左圆角五角星 SVG、右角标（更高星/良田）、居中大号 66px 图标、粗体数量、底部 3px 品质色条。
// 去掉卡片文字名，点击卡片以 iOS 风格锚点弹窗展开完整详情。
func (a *nativeApp) seedUnifiedCard(entry seedSlotEntry, sourcePrefix string, higherThanWh bool) {
	starColor := seedStarColor(entry.Star)
	selKey := seedSelKey(sourcePrefix, entry.Name)
	var cardEl ui.Element
	ui.Column().Key("seed-card:"+selKey).Ref(&cardEl).Style(
		s.Grow(1),
		s.Basis(0),
		s.MinWidth(0),
		s.Height(seedCardHeight),
		s.Radius(12),
		s.Background(mixColor(a.pal.paper, a.pal.canvas, 0.28)),
		s.BorderWidth(1),
		s.BorderColor(a.pal.line),
		s.Overflow(s.Clip),
		s.Cursor(s.CursorPointer),
		s.Hover(s.Background(mixColor(a.pal.accentSoft, a.pal.paper, 0.45)), s.BorderColor(mixColor(a.pal.accent, a.pal.line, 0.45))),
	).OnClick(func() {
		a.openSeedDetail(selKey, cardEl)
	}).Children(func() {
		ui.Column().Style(
			s.Width(s.Fill),
			s.Grow(1),
			s.Padding(7, 9, 6, 9),
			s.Gap(2),
			s.Align(s.Center),
			s.Justify(s.SpaceBetween),
		).Children(func() {
			// 顶栏：左侧圆角五角星 SVG，右侧状态角标
			ui.Row().Style(s.Width(s.Fill), s.Height(16), s.Align(s.Center), s.Justify(s.SpaceBetween)).Children(func() {
				a.seedStarIcons(entry.Star, 13, starColor)
				if higherThanWh {
					ui.Box().Style(s.Padding(1, 5), s.Radius(999), s.Background(a.pal.accentSoft)).Children(func() {
						ui.Text("更高星").Style(s.FontSize(9.5), s.FontWeight(s.Bold), s.TextColor(a.pal.accent), s.NoWrap(true))
					})
				} else if seedOnlyFertile(entry.Row) {
					ui.Text("良田").Style(s.FontSize(10), s.TextColor(a.pal.muted), s.NoWrap(true))
				}
			})
			a.image(nativeDataImagePath(entry.Image), 76, 76, nativeInitial(entry.Short))
			ui.Text(a.fmtCount(entry.Count)).Style(s.FontSize(13.5), s.FontWeight(s.Bold), s.TextColor(a.pal.ink), s.NoWrap(true))
		})
		// 底部 3px 品质星级色条
		ui.Box().Style(s.Width(s.Fill), s.Height(3), s.Background(starColor))
	})
}

func (a *nativeApp) seedEmptySlotCard() {
	// 注意：这里的 padding/border 必须与 seedUnifiedCard 的基准占位一致（都只有 1px 边框、无内边距）。
	// 框架的 flex 布局会把子项 padding+border 计入 flex base，再在剩余空间上等分 Grow；
	// 若空槽位自带 Padding(8)，它会比种子卡片宽出约 16px。
	ui.Column().Style(
		s.Grow(1),
		s.Basis(0),
		s.MinWidth(0),
		s.Height(seedCardHeight),
		s.Align(s.Center),
		s.Justify(s.Center),
		s.Radius(12),
		s.Background(mixColor(a.pal.canvas, a.pal.paper, 0.5)),
		s.BorderWidth(1),
		s.BorderColor(mixColor(a.pal.line, a.pal.canvas, 0.35)),
	).Children(func() {
		ui.Text("待添加").Style(s.FontSize(11.5), s.TextColor(mixColor(a.pal.muted, a.pal.paper, 0.4)), s.NoWrap(true))
	})
}

// seedDetailModal 挂在根视图 a.rev 之外，复用 anchoredDialog 实现「从点击卡片弹起展开、关闭缩回卡片」的玻璃弹窗动画。
func (a *nativeApp) seedDetailModal() {
	winSize := ui.Current().Size()
	panelW := func() float32 {
		target := float32(396)
		if w := winSize.Get().Width; w > 0 {
			return min32(target, max32(w-48, 320))
		}
		return target
	}
	// 内容高度会随页签伸缩：不把整个弹窗放进离屏缓存层，否则高度动画期间缓存层每帧改尺寸重绘会掉帧；
	// 顶部不随页签变化的部分在 seedDetailModalBody 里单独缓存。
	a.anchoredDialogUncached(a.seedDetailOpenSignal(), &a.homeState.seedDetailGrow, 18, panelW, nil, func(content ui.Element) {
		a.ensureSeedSignals()
		_ = a.seedLiveModalSignal().Get()
		selKey := a.homeState.seedSelSig.Get()
		board := a.buildSeedBoardData()
		found, fromWh := board.findSelected(selKey)
		if found == nil {
			return
		}
		content.Style(s.Width(s.Fill), s.Padding(18, 20), s.Gap(14)).Children(func() {
			a.seedDetailModalBody(board, found, fromWh)
		})
	})
}

func (a *nativeApp) seedDetailModalBody(board seedBoardData, found *seedSlotEntry, fromWh bool) {
	starColor := seedStarColor(found.Star)
	buffs := a.resolveSeedFarmBuffs()
	baseGrowMin := 0.0
	effGrowMin := 0.0
	baseYield := 0.0
	effYield := 0.0
	effPlotHours := 0.0
	cropName := found.Short
	if found.Row != nil && found.Row.Seed != nil {
		baseGrowMin = found.Row.Seed.GrowMinutes
		if baseGrowMin <= 0 {
			baseGrowMin = found.Row.Metrics.BaseGrowMin
		}
		if baseGrowMin > 0 {
			effGrowMin = baseGrowMin * buffs.GrowFactor
			if effGrowMin < 1 {
				effGrowMin = 1
			}
		}
		baseYield = found.Row.Metrics.BaseYield
		effYield = found.Row.Metrics.EffYield
		if effYield > 0 && effGrowMin > 0 {
			effPlotHours = (effGrowMin / 60) / effYield
		} else {
			effPlotHours = found.Row.Metrics.PlotHoursPerUnit
		}
		if found.Row.Metrics.CropName != "" {
			cropName = found.Row.Metrics.CropName
		}
	}

	baseGrowText := seedFormatGrowDuration(baseGrowMin)
	effGrowText := seedFormatGrowDuration(effGrowMin)
	baseYieldText := "—"
	effYieldText := "—"
	if baseYield > 0 {
		baseYieldText = cookFmtQty(math.Round(baseYield*100) / 100)
	}
	if effYield > 0 {
		effYieldText = cookFmtQty(math.Round(effYield*100) / 100)
	}

	locTag := "待选背包"
	if fromWh {
		locTag = "种子仓库"
	}

	baseCrop := seedCropBaseKey(found.Row, found.Name)
	cropStocks, semiStocks, hasSemiRecipe := a.seedCropAndSemiStocks(baseCrop)

	// 顶部静态区（头部、指标胶囊、页签栏）不随页签伸缩，单独缓存，避免高度动画时重复绘制。
	ui.Column().Style(s.Width(s.Fill), s.Gap(14)).Cache().Children(func() {
		// 顶部：大图标 + 种子全名 + 品质星级与库存胶囊 + 关闭按钮
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Start), s.Gap(12)).Children(func() {
			ui.Box().Style(
				s.Width(58), s.Height(58), s.Radius(14),
				s.Align(s.Center), s.Justify(s.Center),
				s.Background(mixColor(a.pal.paper, a.pal.canvas, 0.35)),
				s.BorderWidth(1), s.BorderColor(mixColor(starColor, a.pal.line, 0.55)),
			).Children(func() {
				a.image(nativeDataImagePath(found.Image), 48, 48, nativeInitial(found.Short))
			})
			ui.Column().Style(s.Grow(1), s.Gap(6)).Children(func() {
				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
					ui.Text(found.Name).Style(s.FontSize(17), s.FontWeight(s.Bold), s.TextColor(a.pal.ink))
					ui.Box().Style(s.Grow(1))
					a.modalCloseButton(func() {
						a.seedDetailOpenSignal().Set(false)
					})
				})
				ui.Row().Style(s.Align(s.Center), s.Gap(8), s.Wrap(true)).Children(func() {
					ui.Row().Style(s.Align(s.Center), s.Gap(5)).Children(func() {
						a.seedStarIcons(found.Star, 14, starColor)
						ui.Text(seedStarLabel(found.Star)).Style(s.FontSize(12), s.FontWeight(s.Bold), s.TextColor(starColor), s.NoWrap(true))
					})
					ui.Box().Style(
						s.Padding(2, 9), s.Radius(999),
						s.Background(a.pal.accentSoft),
					).Children(func() {
						ui.Textf("%s · %s 颗", locTag, a.fmtCount(found.Count)).
							Style(s.FontSize(11), s.FontWeight(s.Bold), s.TextColor(a.pal.accent), s.NoWrap(true))
					})
				})
			})
		})

		// 核心指标胶囊条：标准 → 有效（无加成时仅显示单值）
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8), s.Wrap(true)).Children(func() {
			a.seedDetailComparePill(iconSeedClock, baseGrowText, effGrowText, "")
			a.seedDetailComparePill(iconSeedBasket, baseYieldText, effYieldText, "个")
		})

		// 指标 / 作物数量 / 半成品数量 切换栏：
		// 使用单个持久化局部坐标指示块（TranslatePercent 0%/100%/200%），
		// 避免 anchoredDialog 入场缩放与弹窗高度伸缩导致 Match 共享元素首次切换起始位置偏移。
		ui.Box().Style(
			s.Width(s.Fill), s.Padding(3), s.Radius(10),
			s.Background(mixColor(a.pal.paper, a.pal.line, 0.28)),
			s.BorderWidth(1), s.BorderColor(a.pal.line),
		).Children(func() {
			ui.Box().Style(s.Width(s.Fill), s.Position(s.Relative)).Children(func() {
				ui.Box().Key("seed-detail-tab-indicator").Style(
					s.Position(s.Absolute), s.Top(0), s.Bottom(0), s.Left(0),
					s.Width(s.Percent(100.0/3.0)), s.Radius(8),
					s.Background(a.pal.paper),
					s.BorderWidth(1), s.BorderColor(mixColor(a.pal.accent, a.pal.line, 0.5)),
					s.ZIndex(0),
					ui.Animate(&ui.Transition{Animation: selectionPillMotion, Pose: true}),
					s.Dynamic(func() s.Attr {
						return s.TranslatePercent(float32(a.homeState.seedDetailTabSig.Get())*100, 0)
					}),
				)
				ui.Dynamic(func() {
					curTab := a.homeState.seedDetailTabSig.Get()
					ui.Row().Key("seed-detail-tabs").Style(s.Width(s.Fill), s.Position(s.Relative), s.ZIndex(1)).Children(func() {
						for i, label := range []string{"基础信息", "作物数量", "半成品数量"} {
							idx := i
							active := curTab == idx
							tc := a.pal.muted
							fw := s.Regular
							if active {
								tc = a.pal.accent
								fw = s.Bold
							}
							b := ui.ButtonBase().Key("seed-dtab-"+label).Style(
								s.Grow(1), s.Basis(0), s.MinWidth(0), s.Height(28), s.Radius(8),
								s.Justify(s.Center), s.Align(s.Center),
								s.Background(s.RGBA(0, 0, 0, 0)),
							).Children(func() {
								ui.Text(label).Key("label").Style(
									s.FontSize(12), s.FontWeight(fw), s.TextColor(tc), s.NoWrap(true),
								)
							})
							b.OnClick(func() {
								prev := a.homeState.seedDetailTabSig.Peek()
								if prev != idx {
									if idx > prev {
										a.innerDirection = -1
									} else {
										a.innerDirection = 1
									}
									a.homeState.seedDetailTabSig.Set(idx)
								}
							})
						}
					})
				})
			})
		})
	})

	// 指标信息面板：外框使用 Height:true 平滑伸缩高度，内部复用 innerSwap 做左右滑切淡入
	ui.Column().Style(
		s.Width(s.Fill),
		s.Padding(12, 14),
		s.Radius(12),
		s.Background(mixColor(a.pal.paper, a.pal.canvas, 0.35)),
		s.BorderWidth(1),
		s.BorderColor(a.pal.line),
		s.Overflow(s.Clip),
		ui.Animate(seedDetailHeightMotion),
	).Children(func() {
		a.innerSwap(a.homeState.seedDetailTabSig, false, 9, func(curTab int) {
			switch curTab {
			case 1:
				a.seedDetailStockList(cropStocks, fmt.Sprintf("当前背包暂无「%s」成熟作物库存。", baseCrop))
			case 2:
				emptyMsg := fmt.Sprintf("当前背包暂无「%s」对应半成品库存。", baseCrop)
				if !hasSemiRecipe {
					emptyMsg = fmt.Sprintf("「%s」暂无对应的加工半成品。", baseCrop)
				}
				a.seedDetailStockList(semiStocks, emptyMsg)
			default:
				if found.Row != nil && found.Row.Seed != nil {
					row := found.Row
					a.seedDetailRow("收获作物", cropName)
					a.seedDetailRow("适种田地", fallback(strings.Join(row.Seed.Fields, " / "), "—"))
					waterText := "无需浇水"
					if row.Seed.NeedsWater {
						waterText = "需要浇水"
					}
					a.seedDetailRow("浇水需求", waterText)
					a.seedDetailRow("田·时 / 份", cookPlotHoursText(effPlotHours))
					if row.Seed.DailyBuyLimit > 0 {
						a.seedDetailRow("每日限购", fmt.Sprintf("%.0f (%.0f/包)", row.Seed.DailyBuyLimit, row.Seed.PackPrice))
					}
				} else {
					a.seedDetailRow("收获作物", cropName)
				}
				// 若另一侧也有同款库存，或待选星级高于仓库，顺带提示
				if fromWh {
					if bagEntry, ok := board.bagByName[found.Name]; ok && bagEntry.Count > 0 {
						a.seedDetailRow("背包余量", fmt.Sprintf("%s 颗", a.fmtCount(bagEntry.Count)))
					}
				} else {
					if whEntry, ok := board.whByName[found.Name]; ok && whEntry.Count > 0 {
						a.seedDetailRow("仓库已有", fmt.Sprintf("%s 颗", a.fmtCount(whEntry.Count)))
					} else if whStar := board.maxWhStar[seedCropBaseKey(found.Row, found.Name)]; whStar > 0 && found.Star > whStar {
						a.seedDetailRow("升星提示", fmt.Sprintf("高于仓库同作物（%s）", seedStarLabel(whStar)))
					}
				}
			}
		})
	})
}

type seedStockEntry struct {
	Name  string
	Star  int // 0 表示无星级（如云棉、云棉布）
	Count float64
}

func (a *nativeApp) seedCropAndSemiStocks(baseCrop string) (crops []seedStockEntry, semis []seedStockEntry, hasSemiRecipe bool) {
	if baseCrop == "" {
		return nil, nil, false
	}
	invByName := map[string]float64{}
	if a.inventory != nil {
		for _, it := range a.inventory.Items {
			if it.ItemType == 310 || it.Count <= 0 {
				continue
			}
			invByName[strings.TrimSpace(it.Name)] += it.Count
		}
	}

	// 1. 成熟作物：先检查无星前缀同名（如云棉、月麻），再按 1★~5★ 依次检查
	if cnt := invByName[baseCrop]; cnt > 0 {
		crops = append(crops, seedStockEntry{Name: baseCrop, Star: 0, Count: cnt})
	}
	prefixes := []struct {
		star   int
		prefix string
	}{
		{1, "普通"},
		{2, "优质"},
		{3, "卓越"},
		{4, "完美"},
		{5, "臻品"},
	}
	for _, p := range prefixes {
		full := p.prefix + baseCrop
		if cnt := invByName[full]; cnt > 0 {
			crops = append(crops, seedStockEntry{Name: full, Star: p.star, Count: cnt})
		}
	}

	// 2. 半成品：收集 homestead.Items 中 group=="semi" 且配方原料包含该作物的条目，以及 crafting.json 中直接以该作物为原料的半成品
	semiSeen := map[string]bool{}
	semiOrder := make([]seedStockEntry, 0)
	addSemi := func(name string, star int) {
		name = strings.TrimSpace(name)
		if name == "" || semiSeen[name] {
			return
		}
		semiSeen[name] = true
		hasSemiRecipe = true
		if cnt := invByName[name]; cnt > 0 {
			semiOrder = append(semiOrder, seedStockEntry{Name: name, Star: star, Count: cnt})
		}
	}
	if a.homestead != nil {
		for _, it := range a.homestead.Items {
			if it.Group != "semi" {
				continue
			}
			matched := false
			for _, rec := range it.Recipes {
				for _, req := range rec.Required {
					if seedShortName(req.Name) == baseCrop {
						matched = true
						break
					}
				}
				if matched {
					break
				}
			}
			if matched {
				addSemi(it.Name, seedInferStar(nil, it.Name))
			}
		}
	}
	if a.crafting != nil {
		for _, it := range a.crafting.Items {
			matched := false
			for _, mat := range it.Materials {
				if seedShortName(mat.Name) == baseCrop {
					matched = true
					break
				}
			}
			if matched {
				st := 0
				for _, p := range prefixes {
					if strings.HasPrefix(it.Name, p.prefix) {
						st = p.star
						break
					}
				}
				addSemi(it.Name, st)
			}
		}
	}
	sort.SliceStable(semiOrder, func(i, j int) bool {
		if semiOrder[i].Star != semiOrder[j].Star {
			return semiOrder[i].Star < semiOrder[j].Star
		}
		return semiOrder[i].Name < semiOrder[j].Name
	})
	return crops, semiOrder, hasSemiRecipe
}

func (a *nativeApp) seedDetailStockList(rows []seedStockEntry, emptyText string) {
	if len(rows) == 0 {
		ui.Text(emptyText).Style(s.FontSize(12.5), s.TextColor(a.pal.muted), s.Padding(6, 0))
		return
	}
	hasAnyStar := false
	for _, r := range rows {
		if r.Star > 0 {
			hasAnyStar = true
			break
		}
	}
	var total float64
	for _, r := range rows {
		total += r.Count
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(8)).Children(func() {
			ui.Row().Style(s.Grow(1), s.Align(s.Center), s.Gap(8)).Children(func() {
				if hasAnyStar {
					ui.Box().Style(s.Width(68), s.Align(s.Start)).Children(func() {
						if r.Star > 0 {
							a.seedStarIcons(r.Star, 12, seedStarColor(r.Star))
						}
					})
				}
				ui.Text(r.Name).Style(s.FontSize(12.5), s.TextColor(a.pal.ink), s.NoWrap(true))
			})
			ui.Text(a.fmtCount(r.Count)).Style(s.FontSize(13), s.FontWeight(s.Bold), s.TextColor(a.pal.ink), s.NoWrap(true))
		})
	}
	if len(rows) > 1 {
		ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(a.pal.line))
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween)).Children(func() {
			ui.Text("合计").Style(s.FontSize(12), s.TextColor(a.pal.muted))
			ui.Text(a.fmtCount(total)).Style(s.FontSize(13), s.FontWeight(s.Bold), s.TextColor(a.pal.accent))
		})
	}
}

func (a *nativeApp) seedDetailComparePill(icon *ui.SVG, baseText, effText, unit string) {
	ui.Row().Style(
		s.Padding(4, 10), s.Radius(999), s.Gap(5), s.Align(s.Center),
		s.Background(mixColor(a.pal.ink, a.pal.paper, 0.07)),
		s.BorderWidth(1), s.BorderColor(a.pal.line),
	).Children(func() {
		ui.Icon(icon).Style(s.Width(13), s.Height(13), s.TextColor(a.pal.muted))
		if baseText != "—" && effText != "—" && baseText != effText {
			ui.Text(baseText).Style(s.FontSize(11.5), s.TextColor(a.pal.muted), s.NoWrap(true))
			ui.Text("→").Style(s.FontSize(11), s.TextColor(a.pal.muted), s.NoWrap(true))
			ui.Text(effText+unit).Style(s.FontSize(12), s.FontWeight(s.Bold), s.TextColor(a.pal.ink), s.NoWrap(true))
		} else {
			val := effText
			if val == "—" {
				val = baseText
			}
			if val != "—" {
				val += unit
			}
			ui.Text(val).Style(s.FontSize(12), s.FontWeight(s.Bold), s.TextColor(a.pal.ink), s.NoWrap(true))
		}
	})
}

func (a *nativeApp) seedDetailRow(label, value string) {
	ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(12)).Children(func() {
		ui.Text(label).Style(s.FontSize(12.5), s.TextColor(a.pal.muted), s.NoWrap(true))
		ui.Text(value).Style(s.FontSize(13), s.FontWeight(s.Bold), s.TextColor(a.pal.ink), s.NoWrap(true))
	})
}

func (a *nativeApp) homeSeedsBagSection() {
	filterPillKey := nextPillMountKey("seed-filter")
	sortPillKey := nextPillMountKey("seed-sort")
	ui.Column().Style(
		s.Width(s.Fill),
		s.Padding(16, 18),
		s.Gap(12),
		s.Radius(16),
		s.Background(a.pal.paper),
		s.BorderWidth(1),
		s.BorderColor(a.pal.line),
	).Children(func() {
		bagCountMemo := ui.NewMemo(func() int {
			_ = a.seedLiveBagSignal().Get()
			board := a.buildSeedBoardData()
			curFilter := a.homeState.seedFilterSig.Get()
			curQuery := a.homeState.seedQuerySig.Get()
			return len(filterSortSeedBag(board, curFilter, a.homeState.seedSortSig.Peek(), curQuery))
		})
		upgradeCountMemo := ui.NewMemo(func() int {
			_ = a.seedLiveBagSignal().Get()
			return len(a.buildSeedBoardData().upgrades)
		})
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(10), s.Wrap(true)).Children(func() {
			ui.Text("待选种子").Style(s.FontSize(15), s.FontWeight(s.Bold), s.TextColor(a.pal.ink))
			ui.Box().Style(
				s.MinWidth(48), s.Padding(2, 8), s.Radius(999),
				s.Align(s.Center), s.Justify(s.Center),
				s.Background(mixColor(a.pal.line, a.pal.paper, 0.35)),
				s.Overflow(s.Clip), ui.Animate(pillSizeMotion),
			).Children(func() {
				ui.Text(func() string {
					return fmt.Sprintf("%d 种", bagCountMemo.Get())
				}).Style(s.FontSize(11.5), s.FontWeight(s.Bold), s.TextColor(a.pal.muted), s.NoWrap(true)).
					ContentTransition(pillNumericMotion)
			})
			ui.Dynamic(func() {
				cur := a.homeState.seedFilterSig.Get()
				ui.Row().Key("seed-filter-row").Style(s.Gap(6)).Children(func() {
					a.seedChip(filterPillKey, "seed-filter-all", "全部", cur == seedFilterAll, func() {
						if a.homeState.seedFilter != seedFilterAll {
							a.homeState.seedFilter = seedFilterAll
							a.homeState.seedFilterSig.Set(seedFilterAll)
						}
					})
					a.seedChipDynamic(filterPillKey, "seed-filter-upgrade", func() string {
						if n := upgradeCountMemo.Get(); n > 0 {
							return fmt.Sprintf("可升星 %d", n)
						}
						return "可升星"
					}, cur == seedFilterUpgrade, func() {
						if a.homeState.seedFilter != seedFilterUpgrade {
							a.homeState.seedFilter = seedFilterUpgrade
							a.homeState.seedFilterSig.Set(seedFilterUpgrade)
						}
					})
					a.seedChip(filterPillKey, "seed-filter-fertile", "只能种良田", cur == seedFilterFertile, func() {
						if a.homeState.seedFilter != seedFilterFertile {
							a.homeState.seedFilter = seedFilterFertile
							a.homeState.seedFilterSig.Set(seedFilterFertile)
						}
					})
				})
			})
			ui.Box().Style(s.Width(1), s.Height(16), s.Background(a.pal.line))
			ui.Dynamic(func() {
				cur := a.homeState.seedSortSig.Get()
				ui.Row().Key("seed-sort-row").Style(s.Gap(6)).Children(func() {
					for i, label := range []string{"默认", "数量", "星级", "效率"} {
						idx := i
						a.seedChip(sortPillKey, "seed-sort-"+label, label, cur == idx, func() {
							if a.homeState.seedSort != idx {
								a.homeState.seedSort = idx
								a.homeState.seedSortSig.Set(idx)
							}
						})
					}
				})
			})
			ui.Box().Style(s.Grow(1))
			a.searchField("搜索作物或种子", a.homeState.seedQuerySig, s.Width(220), s.Height(34))
			ui.Effect(func() {
				a.homeState.seedQuery = a.homeState.seedQuerySig.Get()
			})
		})
		ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(a.pal.line))

		ui.Dynamic(func() {
			_ = a.seedLiveBagSignal().Get()
			board := a.buildSeedBoardData()
			if !board.hasSync {
				ui.Text("尚未同步背包种子数据。").Style(s.FontSize(12.5), s.TextColor(a.pal.muted), s.Padding(12, 0))
				return
			}
			// 锁定待选网格最小高度为全量行数高度，避免下拉到底部切换筛选时内容变矮导致滚动条跳回顶部
			gridMinH := seedBagGridMinHeight(len(board.bag))
			rows := filterSortSeedBag(board, a.homeState.seedFilterSig.Get(), a.homeState.seedSortSig.Get(), a.homeState.seedQuerySig.Get())
			ui.Column().Style(s.Width(s.Fill), s.MinHeight(gridMinH)).Children(func() {
				if len(rows) == 0 {
					ui.Text("当前筛选下没有待选种子。").Style(s.FontSize(12.5), s.TextColor(a.pal.muted), s.Padding(12, 0))
					return
				}
				// 固定 6 列等分网格，与上方种子仓库列宽严格垂直对齐
				ui.Column().Style(s.Width(s.Fill), s.Gap(10)).Children(func() {
					for start := 0; start < len(rows); start += seedGridCols {
						end := start + seedGridCols
						if end > len(rows) {
							end = len(rows)
						}
						ui.Row().Style(s.Width(s.Fill), s.Gap(10)).Children(func() {
							for _, entry := range rows[start:end] {
								a.seedUnifiedCard(entry, seedSelPrefixBag, board.isHigherThanWarehouse(entry))
							}
							for pad := end - start; pad < seedGridCols; pad++ {
								// 透明 1px 边框让占位盒与种子卡片有相同的 flex base（padding+border），列宽才能严格对齐。
								ui.Box().Style(s.Grow(1), s.Basis(0), s.MinWidth(0), s.BorderWidth(1), s.BorderColor(s.Transparent))
							}
						})
					}
				})
			})
		})
	})
}

func filterSortSeedBag(board seedBoardData, filter, sortMode int, rawQuery string) []seedSlotEntry {
	rows := make([]seedSlotEntry, 0, len(board.bag))
	query := strings.ToLower(strings.TrimSpace(rawQuery))
	for _, entry := range board.bag {
		switch filter {
		case seedFilterUpgrade:
			if !board.isHigherThanWarehouse(entry) {
				continue
			}
		case seedFilterFertile:
			if !seedOnlyFertile(entry.Row) {
				continue
			}
		}
		if query != "" {
			hay := strings.ToLower(entry.Name + " " + entry.Short)
			if entry.Row != nil {
				hay += " " + strings.ToLower(entry.Row.Metrics.CropName)
			}
			if !strings.Contains(hay, query) {
				continue
			}
		}
		rows = append(rows, entry)
	}
	switch sortMode {
	case seedSortCount: // 按数量降序
		sort.SliceStable(rows, func(i, j int) bool {
			if rows[i].Count != rows[j].Count {
				return rows[i].Count > rows[j].Count
			}
			return rows[i].Star > rows[j].Star
		})
	case seedSortStar: // 按星级降序
		sort.SliceStable(rows, func(i, j int) bool {
			if rows[i].Star != rows[j].Star {
				return rows[i].Star > rows[j].Star
			}
			return rows[i].Count > rows[j].Count
		})
	case seedSortEfficiency: // 按田·时/份升序
		sort.SliceStable(rows, func(i, j int) bool {
			li := math.MaxFloat64
			lj := math.MaxFloat64
			if rows[i].Row != nil && rows[i].Row.Metrics.PlotHoursPerUnit > 0 {
				li = rows[i].Row.Metrics.PlotHoursPerUnit
			}
			if rows[j].Row != nil && rows[j].Row.Metrics.PlotHoursPerUnit > 0 {
				lj = rows[j].Row.Metrics.PlotHoursPerUnit
			}
			if li != lj {
				return li < lj
			}
			return rows[i].Count > rows[j].Count
		})
	}
	return rows
}

func (a *nativeApp) seedChip(pillMatchKey, key, label string, selected bool, action func()) {
	a.seedChipDynamic(pillMatchKey, key, func() string { return label }, selected, action)
}

func (a *nativeApp) seedChipDynamic(pillMatchKey, key string, labelFn func() string, selected bool, action func()) {
	background := a.pal.paper
	border := a.pal.line
	color := a.pal.muted
	chipAttrs := []s.Attr{s.Padding(5, 11), s.Radius(999), s.BorderWidth(1), s.Position(s.Relative)}
	if selected {
		background = s.RGBA(0, 0, 0, 0)
		border = s.RGBA(0, 0, 0, 0)
		color = a.pal.accent
	} else {
		chipAttrs = append(chipAttrs, s.Hover(s.Background(a.pal.hover), s.BorderColor(mixColor(a.pal.muted, a.pal.line, 0.45))))
	}
	chipAttrs = append(chipAttrs, s.Background(background), s.BorderColor(border))
	b := motionPillButton().Key(key).Style(chipAttrs...).Children(func() {
		if selected {
			a.selectionPill(pillMatchKey, 999, a.pal.accentSoft, selectionPillMotion,
				s.BorderWidth(1), s.BorderColor(a.pal.accent)).Key("pill")
		}
		labelAttrs := []s.Attr{s.Position(s.Relative), s.ZIndex(1), s.FontSize(12.5), s.TextColor(color), s.NoWrap(true)}
		if selected {
			labelAttrs = append(labelAttrs, s.FontWeight(s.Bold))
		}
		ui.Text(labelFn).Key("label").Style(labelAttrs...).ContentTransition(pillTextMorphMotion)
	})
	b.OnClick(func() {
		action()
	})
}
