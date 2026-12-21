package app

import (
	"math"
	"testing"
	"time"

	"kogyokubox/internal/data"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func TestSeedShortName(t *testing.T) {
	cases := map[string]string{
		"普通新月薯种子":  "新月薯",
		"优质丰盈玉米种子": "丰盈玉米",
		"卓越金麦种子":   "金麦",
		"云棉种子":     "云棉",
		"月麻种子":     "月麻",
	}
	for input, want := range cases {
		if got := seedShortName(input); got != want {
			t.Errorf("seedShortName(%q) = %q, want %q", input, got, want)
		}
	}
}

func TestBuildSeedBoardDataSplitsWarehouseAndBag(t *testing.T) {
	app := newNativeApp(buildInfo{}, false)
	app.inventory = &data.NativeInventory{
		Items: []nativeInventoryItem{
			{ID: 310007, Name: "优质丰盈玉米种子", ItemType: 310, Count: 164, BagCount: 164, SeedWarehouseCount: 0},
			{ID: 310011, Name: "普通脆心红萝种子", ItemType: 310, Count: 2616, BagCount: 2616, SeedWarehouseCount: 0},
			{ID: 310016, Name: "普通新月薯种子", ItemType: 310, Count: 29, BagCount: 5, SeedWarehouseCount: 24},
			{ID: 310006, Name: "普通丰盈玉米种子", ItemType: 310, Count: 271, BagCount: 0, SeedWarehouseCount: 271},
		},
		SeedWarehouse: []nativeInventoryItem{
			{ID: 310006, Name: "普通丰盈玉米种子", ItemType: 310, Count: 271},
			{ID: 310016, Name: "普通新月薯种子", ItemType: 310, Count: 24},
		},
	}

	board := app.buildSeedBoardData()
	if !board.hasSync {
		t.Fatal("expected hasSync to be true")
	}
	if len(board.warehouse) != 2 {
		t.Fatalf("warehouse len = %d, want 2", len(board.warehouse))
	}
	// 仓库顺序优先遵循 inventory.Items 中 seed_warehouse_count > 0 的出现顺序
	if board.warehouse[0].Name != "普通新月薯种子" || board.warehouse[0].SlotNo != 1 {
		t.Fatalf("unexpected slot 1: %+v", board.warehouse[0])
	}
	if board.warehouse[1].Name != "普通丰盈玉米种子" || board.warehouse[1].SlotNo != 2 {
		t.Fatalf("unexpected slot 2: %+v", board.warehouse[1])
	}
	if len(board.bag) != 3 {
		t.Fatalf("bag len = %d, want 3", len(board.bag))
	}
	if board.bagTotalCount != 2785 {
		t.Fatalf("bagTotalCount = %v, want 2785", board.bagTotalCount)
	}
	// 仓库有 1★ 丰盈玉米，待选里有 2★ 丰盈玉米
	if got := board.maxWhStar["丰盈玉米"]; got != 1 {
		t.Fatalf("maxWhStar[丰盈玉米] = %d, want 1", got)
	}
	if len(board.upgrades) != 1 || board.upgrades[0].BagName != "优质丰盈玉米种子" {
		t.Fatalf("unexpected upgrades: %+v", board.upgrades)
	}

	// 同名种子同时存在于仓库和背包时，findSelected 应按前缀严格区分来源
	whEntry, fromWh := board.findSelected(seedSelKey(seedSelPrefixWh, "普通新月薯种子"))
	if whEntry == nil || !fromWh || whEntry.Count != 24 {
		t.Fatalf("wh selection mismatch: entry=%+v fromWh=%v", whEntry, fromWh)
	}
	bagEntry, fromWh := board.findSelected(seedSelKey(seedSelPrefixBag, "普通新月薯种子"))
	if bagEntry == nil || fromWh || bagEntry.Count != 5 {
		t.Fatalf("bag selection mismatch: entry=%+v fromWh=%v", bagEntry, fromWh)
	}

	// 新版插件带显式 slot 字段时，应严格按 SeedWarehouse 的 slot 顺序，不受 Items 里背包顺序干扰
	app.inventory.SeedWarehouse = []nativeInventoryItem{
		{ID: 310006, Slot: 1, Name: "普通丰盈玉米种子", ItemType: 310, Count: 271},
		{ID: 310016, Slot: 2, Name: "普通新月薯种子", ItemType: 310, Count: 24},
	}
	boardSlotted := app.buildSeedBoardData()
	if len(boardSlotted.warehouse) != 2 || boardSlotted.warehouse[0].Name != "普通丰盈玉米种子" || boardSlotted.warehouse[1].Name != "普通新月薯种子" {
		t.Fatalf("explicit slot order mismatch: %+v", boardSlotted.warehouse)
	}
}

func TestFilterSortSeedBag(t *testing.T) {
	board := seedBoardData{
		maxWhStar: map[string]int{"丰盈玉米": 1},
		bag: []seedSlotEntry{
			{Name: "普通新月薯种子", Short: "新月薯", Star: 1, Count: 50},
			{Name: "优质丰盈玉米种子", Short: "丰盈玉米", Star: 2, Count: 164},
			{Name: "普通脆心红萝种子", Short: "脆心红萝", Star: 1, Count: 2616},
		},
	}

	// 可升星筛选
	up := filterSortSeedBag(board, seedFilterUpgrade, seedSortDefault, "")
	if len(up) != 1 || up[0].Name != "优质丰盈玉米种子" {
		t.Fatalf("upgrade filter got %+v", up)
	}

	// 按数量降序排序
	byCount := filterSortSeedBag(board, seedFilterAll, seedSortCount, "")
	if len(byCount) != 3 || byCount[0].Name != "普通脆心红萝种子" || byCount[1].Name != "优质丰盈玉米种子" {
		t.Fatalf("count sort got %+v", byCount)
	}

	// 按星级降序排序
	byStar := filterSortSeedBag(board, seedFilterAll, seedSortStar, "")
	if len(byStar) != 3 || byStar[0].Name != "优质丰盈玉米种子" {
		t.Fatalf("star sort got %+v", byStar)
	}
}

func TestSeedStarsTextAndGridMinHeight(t *testing.T) {
	if got := seedStarsText(1); got != "★" {
		t.Fatalf("seedStarsText(1) = %q", got)
	}
	if got := seedStarsText(3); got != "★★★" {
		t.Fatalf("seedStarsText(3) = %q", got)
	}
	if got := seedStarsText(5); got != "★★★★★" {
		t.Fatalf("seedStarsText(5) = %q", got)
	}
	if got := seedBagGridMinHeight(0); got != float64(seedCardHeight) {
		t.Fatalf("seedBagGridMinHeight(0) = %v, want %v", got, seedCardHeight)
	}
	if got := seedBagGridMinHeight(11); got != float64(2*seedCardHeight+10) {
		t.Fatalf("seedBagGridMinHeight(11) = %v, want %v", got, 2*seedCardHeight+10)
	}
	if got := seedFormatGrowDuration(60); got != "01时00分" {
		t.Fatalf("seedFormatGrowDuration(60) = %q", got)
	}
	if got := seedFormatGrowDuration(45); got != "45分" {
		t.Fatalf("seedFormatGrowDuration(45) = %q", got)
	}
}

func TestSimulateSeedWarehouseOrderAndPreferHighStar(t *testing.T) {
	now := time.Date(2026, 12, 19, 1, 0, 0, 0, time.Local)
	// 槽位 1：1★ 60分钟 2颗；槽位 2：2★ 120分钟 2颗；共 2 块旱田（当前空闲）
	wh := []seedSlotEntry{
		{
			Name: "普通新月薯种子", Short: "新月薯", Star: 1, SlotNo: 1, Count: 2,
			Row: &cookSeedRow{Seed: &nativeSeed{GrowMinutes: 60, Fields: []string{"旱田", "良田"}}},
		},
		{
			Name: "优质红茄种子", Short: "红茄", Star: 2, SlotNo: 2, Count: 2,
			Row: &cookSeedRow{Seed: &nativeSeed{GrowMinutes: 120, Fields: []string{"旱田", "良田"}}},
		},
	}
	buffs := seedFarmBuffs{GrowFactor: 1.0, SeedRecycle: 0}

	// 按槽位顺序：t=0 播 2 颗 60m -> t=60m 播 2 颗 120m -> t=180m 第一块地空地
	fcSlot := simulateSeedWarehouse(wh, 2, 0, nil, nil, 0, buffs, false, now)
	if math.Abs(fcSlot.FirstIdleSec-180*60) > 1 {
		t.Fatalf("slot order FirstIdleSec = %v, want 10800", fcSlot.FirstIdleSec)
	}
	if fcSlot.Slots[0].DepletedSec != 0 || math.Abs(fcSlot.Slots[1].DepletedSec-60*60) > 1 {
		t.Fatalf("slot order depletion mismatch: %+v", fcSlot.Slots)
	}

	// 优先高星：t=0 先播 2 颗 120m -> t=120m 再播 2 颗 60m -> t=180m 第一块地空地，且结果列表按实际播种顺位排（2★ 在前）
	fcHigh := simulateSeedWarehouse(wh, 2, 0, nil, nil, 0, buffs, true, now)
	if math.Abs(fcHigh.FirstIdleSec-180*60) > 1 {
		t.Fatalf("high star FirstIdleSec = %v, want 10800", fcHigh.FirstIdleSec)
	}
	if fcHigh.Slots[0].Star != 2 || fcHigh.Slots[0].DepletedSec != 0 || fcHigh.Slots[1].Star != 1 || math.Abs(fcHigh.Slots[1].DepletedSec-120*60) > 1 {
		t.Fatalf("high star depletion mismatch: %+v", fcHigh.Slots)
	}
}

func TestSimulateSeedWarehouseRecycleAndFertileSplit(t *testing.T) {
	now := time.Date(2026, 12, 19, 1, 0, 0, 0, time.Local)
	// 1 块旱田（30分后成熟）、1 块良田（0分空闲）
	// 仓库只有 2 颗良田专属种子（60分），没有旱田种子
	wh := []seedSlotEntry{
		{
			Name: "优质金沙南瓜种子", Short: "金沙南瓜", Star: 2, SlotNo: 1, Count: 2,
			Row: &cookSeedRow{Seed: &nativeSeed{GrowMinutes: 60, Fields: []string{"良田"}}},
		},
	}
	buffs := seedFarmBuffs{GrowFactor: 1.0, SeedRecycle: 0.25}
	fc := simulateSeedWarehouse(wh, 1, 1, []float64{30 * 60}, []float64{0}, 2, buffs, false, now)
	// 旱田在 30 分收完后无种可播 -> 最先空地的是旱田（30分）
	if fc.FirstIdleField != "旱田" || math.Abs(fc.FirstIdleSec-30*60) > 1 {
		t.Fatalf("expected 旱田 idle at 1800s, got field=%q sec=%v", fc.FirstIdleField, fc.FirstIdleSec)
	}
	// 良田 2 颗在 25% 省种下每轮扣 0.75：第1次剩1.25、第2次剩0.5（<1）-> 播2次，t=120m 全部停摆
	if fc.TotalPlants != 2 || math.Abs(fc.AllIdleSec-120*60) > 1 {
		t.Fatalf("unexpected totalPlants=%d allIdleSec=%v", fc.TotalPlants, fc.AllIdleSec)
	}
}

func TestResolveSeedFarmBuffsFromFarmHousePets(t *testing.T) {
	app := newNativeApp(buildInfo{}, false)
	app.pets = &nativePetExport{
		BuildNames: map[string]string{"20171": "耕作小屋"},
		HomeTalents: map[string]nativePetTalent{
			"10010310": {Name: "种植先锋", Level: 1, Desc: "种植作物时，作物成熟所需时间-3%。"},
			"10010330": {Name: "种植先锋", Level: 3, Desc: "种植作物时，作物成熟所需时间-10%。"},
			"10020330": {Name: "浇水先锋", Level: 3, Desc: "浇灌作物后，作物成熟所需时间-10%。"},
		},
		LaborEfficiency: map[string]map[string]int{
			"77": {"SeedRecycle": 1563, "SeedHarvest": 1563},
			"80": {"SeedRecycle": 1620, "SeedHarvest": 1620},
			"83": {"WaterTimeReduct": 1537},
		},
		Pets: []nativePet{
			{
				Name: "森浮浮", WorkBuildID: 20171, CapacityID: seedCapPlant,
				Labor:     []nativePetLabor{{LaborID: 5, LaborGrade: 80}},
				TalentIDs: []int64{10010330},
			},
			{
				Name: "森浮浮", WorkBuildID: 20171, CapacityID: seedCapHarvest,
				Labor:     []nativePetLabor{{LaborID: 5, LaborGrade: 77}},
				TalentIDs: []int64{10010310},
			},
			{
				Name: "水岩卫", WorkBuildID: 20171, CapacityID: seedCapWater,
				Labor:     []nativePetLabor{{LaborID: 6, LaborGrade: 83}},
				TalentIDs: []int64{10020330},
			},
		},
	}

	buffs := app.resolveSeedFarmBuffs()
	if buffs.Source != "耕作小屋在岗奇波" {
		t.Fatalf("source = %q", buffs.Source)
	}
	// 播种位(1001) 80 分 + 种植先锋 -10% 不应被收获位(1003)的 77 分 / -3% 拉低均值
	if math.Abs(buffs.PlantPioneer-0.10) > 1e-6 || math.Abs(buffs.WaterPioneer-0.10) > 1e-6 {
		t.Fatalf("pioneer mismatch: %+v", buffs)
	}
	if math.Abs(buffs.SeedRecycle-0.162) > 1e-6 || math.Abs(buffs.SeedHarvest-0.1563) > 1e-6 || math.Abs(buffs.WaterTimeReduct-0.1537) > 1e-6 {
		t.Fatalf("efficiency mismatch: %+v", buffs)
	}
	wantFactor := (1 - 0.1537) * (1 - 0.10 - 0.10)
	if math.Abs(buffs.GrowFactor-wantFactor) > 1e-6 {
		t.Fatalf("GrowFactor = %v, want %v", buffs.GrowFactor, wantFactor)
	}
	if buffs.ReplantDelaySec != seedReplantDelaySec {
		t.Fatalf("ReplantDelaySec = %v, want %v", buffs.ReplantDelaySec, seedReplantDelaySec)
	}
}

func TestBuildSeedWarehouseForecastDeductsFruitTrees(t *testing.T) {
	app := newNativeApp(buildInfo{}, false)
	app.inventory = &data.NativeInventory{
		Farmlands: &nativeFarmlands{Normal: 50, Fertile: 42},
		Trees: []nativeFruitTree{
			{BuildID: 20331, Name: "源脉果树"},
			{BuildID: 20331, Name: "因子果树"},
			{BuildID: 20331, Name: "星语果树"},
			{BuildID: 20331, Name: "因子果树"},
			{BuildID: 20331, Name: "源脉果树"},
			{BuildID: 20331, Name: "星语果树"},
		},
	}
	fc := app.buildSeedWarehouseForecast(seedBoardData{}, false, time.Now())
	// 2 棵因子果树(2×4=8) + 4 棵常规果树(4×1=4) = 12 块；
	// 插件 farmlands.fertile=42 已跳过 6 块主格，未跳过因子果树的 6 块副格 -> 总良田 48，可用良田 36。
	if fc.NormalPlots != 50 || fc.FertilePlots != 36 || fc.TotalFertilePlots != 48 || fc.TreePlots != 12 {
		t.Fatalf("plots mismatch: normal=%d fertile=%d totalFertile=%d trees=%d", fc.NormalPlots, fc.FertilePlots, fc.TotalFertilePlots, fc.TreePlots)
	}

	// 新版插件已直接输出 fertile=36, fertile_total=48, tree_plots=12 时，不再重复扣除
	app.inventory.Farmlands = &nativeFarmlands{Normal: 50, Fertile: 36, FertileTotal: 48, TreePlots: 12}
	fcNew := app.buildSeedWarehouseForecast(seedBoardData{}, false, time.Now())
	if fcNew.NormalPlots != 50 || fcNew.FertilePlots != 36 || fcNew.TotalFertilePlots != 48 || fcNew.TreePlots != 12 {
		t.Fatalf("new format plots mismatch: normal=%d fertile=%d totalFertile=%d trees=%d", fcNew.NormalPlots, fcNew.FertilePlots, fcNew.TotalFertilePlots, fcNew.TreePlots)
	}
}

func TestSeedWarehouseEmptySlotsAlignWithCards(t *testing.T) {
	t.Setenv("LOCALAPPDATA", t.TempDir())
	app := newNativeApp(buildInfo{Version: "0.6.2", Display: "0.6.2"}, false)
	app.loadLocalData()
	names := []string{
		"普通金麦种子", "优质金麦种子", "卓越金麦种子", "完美金麦种子", "臻品金麦种子",
		"普通丰盈玉米种子", "优质丰盈玉米种子", "卓越丰盈玉米种子", "完美丰盈玉米种子", "臻品丰盈玉米种子",
	}
	inv := &data.NativeInventory{}
	for i, name := range names {
		inv.SeedWarehouse = append(inv.SeedWarehouse, nativeInventoryItem{
			ID: int64(310001 + i), Slot: i + 1, Name: name, ItemType: 310, Count: float64(941 + i),
		})
	}
	app.inventory = inv
	app.homeState.tab = 2
	tt := ui.NewTester(app.view, 1260, 900)
	app.setPage(nativePageHome)
	tt.Frame()

	centerX := func(label string) float32 {
		r, ok := tt.Find(label)
		if !ok {
			t.Fatalf("missing %q", label)
		}
		return r.X + r.W/2
	}
	c1 := centerX("941")
	c2 := centerX("942")
	empty := centerX("待添加")
	pitch := c2 - c1
	want := c1 + 4*pitch
	if diff := float64(empty - want); math.Abs(diff) > 0.75 {
		t.Fatalf("empty slot misaligned: first card center=%.2f pitch=%.2f empty center=%.2f want=%.2f (diff=%.2f)", c1, pitch, empty, want, diff)
	}
}

func TestSeedCropAndSemiStocksFiltersZeroAndMapsSemi(t *testing.T) {
	app := newNativeApp(buildInfo{}, false)
	app.homestead = &data.NativeHomestead{
		Items: map[string]data.NativeHomesteadItem{
			"semi-1": {
				Name:  "普通新月薯泥",
				Group: "semi",
				Recipes: []data.NativeFoodRecipe{
					{Required: []data.NativeFoodRequirement{{Name: "普通新月薯", Quantity: 1}}},
				},
			},
			"semi-2": {
				Name:  "优质新月薯泥",
				Group: "semi",
				Recipes: []data.NativeFoodRecipe{
					{Required: []data.NativeFoodRequirement{{Name: "优质新月薯", Quantity: 1}}},
				},
			},
			"semi-3": {
				Name:  "卓越新月薯泥",
				Group: "semi",
				Recipes: []data.NativeFoodRecipe{
					{Required: []data.NativeFoodRequirement{{Name: "卓越新月薯", Quantity: 1}}},
				},
			},
		},
	}
	app.inventory = &data.NativeInventory{
		Items: []nativeInventoryItem{
			{Name: "普通新月薯", Count: 56, ItemType: 305},
			{Name: "优质新月薯", Count: 0, ItemType: 305},
			{Name: "臻品新月薯", Count: 2, ItemType: 305},
			{Name: "普通新月薯泥", Count: 307, ItemType: 317},
			{Name: "优质新月薯泥", Count: 0, ItemType: 317},
			{Name: "卓越新月薯泥", Count: 177, ItemType: 317},
		},
	}

	crops, semis, hasSemi := app.seedCropAndSemiStocks("新月薯")
	if !hasSemi {
		t.Fatal("expected hasSemi to be true")
	}
	if len(crops) != 2 || crops[0].Name != "普通新月薯" || crops[1].Name != "臻品新月薯" {
		t.Fatalf("unexpected crops: %+v", crops)
	}
	if len(semis) != 2 || semis[0].Name != "普通新月薯泥" || semis[1].Name != "卓越新月薯泥" {
		t.Fatalf("unexpected semis: %+v", semis)
	}
}

func TestBuildSeedBoardAndForecastManagedLive(t *testing.T) {
	app := newNativeApp(buildInfo{}, false)
	app.settings.NormalPlots = 1
	app.settings.FertilePlots = 1
	app.homestead = &data.NativeHomestead{
		Seeds: []data.NativeSeed{
			{ID: "310001", Name: "普通金麦种子", Star: 1, Fields: []string{"旱田", "良田"}, GrowMinutes: 60},
			{ID: "310005", Name: "臻品金麦种子", Star: 5, Fields: []string{"旱田", "良田"}, GrowMinutes: 60},
			{ID: "310031", Name: "普通水灵瓜种子", Star: 1, Fields: []string{"旱田", "良田"}, GrowMinutes: 60},
			{ID: "310016", Name: "普通新月薯种子", Star: 1, Fields: []string{"良田"}, GrowMinutes: 60},
		},
	}
	app.buildCookIndexes()

	now := time.Unix(1766300000, 0)
	// 旧的 petbridge 快照里数量已过时，且田地完成时间已过期
	app.inventory = &data.NativeInventory{
		Farmlands: &data.NativeFarmlands{Normal: 1, Fertile: 1, FertileTotal: 1},
		SeedWarehouse: []nativeInventoryItem{
			{ID: 310001, Slot: 1, Name: "普通金麦种子", ItemType: 310, Count: 99},
		},
		Crops: []nativeFruitTree{
			{BuildID: seedNormalPlotBuild, StateFinishTime: now.Unix() - 600},
		},
	}

	autoClaim := true
	app.homeState.seedKeeperLiveOverride = &seedKeeperRuntime{
		Schema: 2,
		Mode:   "target",
		// 实时仓库只有 1 颗 1★ 金麦，背包还有 1 颗 5★ 金麦（目标）与 2 颗 1★ 水灵瓜（兜底）
		WarehouseItems: [][4]int{{310001, 1, 1, 1}},
		BagItems:       [][4]int{{310005, 1, 1, 5}, {310031, 2, 9, 1}},
		// 实时在种田地：旱田还剩 30 分钟，良田还剩 60 分钟
		Crops:         [][3]int64{{seedNormalPlotBuild, now.Unix() + 1800, 2}, {seedFertilePlotBuild, now.Unix() + 3600, 2}},
		StarPriority:  "high",
		AutoClaim:     &autoClaim,
		TargetCrops:   []string{"1"},
		FallbackCrops: []string{"9"},
	}

	board := app.buildSeedBoardData()
	if !board.liveManaged || !board.hasSync {
		t.Fatalf("expected liveManaged=true, hasSync=true, got %+v", board)
	}
	if len(board.warehouse) != 1 || board.warehouse[0].Name != "普通金麦种子" || board.warehouse[0].Count != 1 {
		t.Fatalf("expected live warehouse count 1 (not stale 99), got %+v", board.warehouse)
	}
	if len(board.bag) != 2 || board.bagTotalCount != 3 {
		t.Fatalf("unexpected live bag: %+v", board.bag)
	}

	fc := app.buildSeedWarehouseForecast(board, false, now)
	if !fc.ManagedLive || !fc.LiveCrops || !fc.HasTargetSeeds || !fc.HasFallbackSeeds {
		t.Fatalf("unexpected managed forecast flags: %+v", fc)
	}
	if len(fc.Slots) != 3 {
		t.Fatalf("expected 3 pooled slots (2 target + 1 fallback), got %d", len(fc.Slots))
	}
	// 高星优先：先 5★ 金麦（目标）→ 1★ 金麦（目标）→ 1★ 水灵瓜（兜底）
	if fc.Slots[0].Name != "臻品金麦种子" || fc.Slots[0].Phase != "目标" ||
		fc.Slots[1].Name != "普通金麦种子" || fc.Slots[1].Phase != "目标" ||
		fc.Slots[2].Name != "普通水灵瓜种子" || fc.Slots[2].Phase != "兜底" {
		t.Fatalf("unexpected phase/priority order: %+v", fc.Slots)
	}
	// 旱田 t=1800 播 5★ 金麦（+3600 -> 5400），良田 t=3600 播 1★ 金麦（+3600 -> 7200）→ 目标于 3600s 耗尽
	if math.Abs(fc.TargetDepletedSec-3600) > 1 {
		t.Fatalf("TargetDepletedSec = %v, want 3600", fc.TargetDepletedSec)
	}
	// 切入兜底：旱田 t=5400 播第 1 颗水灵瓜（-> 9000），良田 t=7200 播第 2 颗水灵瓜（-> 10800）→ 全部停摆 10800s
	if math.Abs(fc.AllIdleSec-10800) > 1 {
		t.Fatalf("AllIdleSec = %v, want 10800", fc.AllIdleSec)
	}

	// 验证混合田地阶段屏障：目标只有良田专属种子（2 颗新月薯），旱田先空地待机，等目标耗尽后唤醒播兜底
	app.homeState.seedKeeperLiveOverride = &seedKeeperRuntime{
		Schema:         2,
		Mode:           "target",
		WarehouseItems: [][4]int{{310016, 2, 4, 1}},
		BagItems:       [][4]int{{310031, 1, 9, 1}},
		StarPriority:   "high",
		AutoClaim:      &autoClaim,
		TargetCrops:    []string{"4"},
		FallbackCrops:  []string{"9"},
	}
	boardMixed := app.buildSeedBoardData()
	fcMixed := app.buildSeedWarehouseForecast(boardMixed, true, now)
	if fcMixed.FirstIdleField != "旱田" || math.Abs(fcMixed.FirstIdleSec-0) > 1 {
		t.Fatalf("expected normal plot idle first at 0s, got field=%q sec=%v", fcMixed.FirstIdleField, fcMixed.FirstIdleSec)
	}
	// 良田 t=0 播第 1 颗新月薯，t=3600 播第 2 颗新月薯（目标耗尽）→ 旱田于 t=3600 被唤醒播水灵瓜（-> 7200）
	if math.Abs(fcMixed.TargetDepletedSec-3600) > 1 {
		t.Fatalf("mixed TargetDepletedSec = %v, want 3600", fcMixed.TargetDepletedSec)
	}
	if fcMixed.Slots[1].Phase != "兜底" || fcMixed.Slots[1].PlantedCount != 1 {
		t.Fatalf("expected fallback seed planted after target phase ends, got %+v", fcMixed.Slots[1])
	}
	if math.Abs(fcMixed.AllIdleSec-7200) > 1 {
		t.Fatalf("mixed AllIdleSec = %v, want 7200", fcMixed.AllIdleSec)
	}
}

// TestSimulateSeedKeeperForecastStarlessSharesOneStarTier 验证小玉侧托管预测与插件排序一致：
// 无星云棉与 1★ 同档，按 fallback 列表位置排在 1★ 玉米之后、1★ 水灵瓜之前，高于 2★ 的种子仍靠前；
// 月麻即使排在 fallback 列表第一也固定垫底，不受低星优先模式影响。
func TestSimulateSeedKeeperForecastStarlessSharesOneStarTier(t *testing.T) {
	now := time.Unix(1766300000, 0)
	row := &cookSeedRow{Seed: &nativeSeed{GrowMinutes: 60, Fields: []string{"旱田", "良田"}}}
	entry := func(itemID, cropID int, name, short string, star int) seedSlotEntry {
		return seedSlotEntry{ItemID: itemID, CropID: cropID, Name: name, Short: short, Star: star, Count: 1, Row: row}
	}
	board := seedBoardData{
		bag: []seedSlotEntry{
			entry(310006, 2, "普通丰盈玉米种子", "丰盈玉米", 1),
			entry(310031, 9, "普通水灵瓜种子", "水灵瓜", 1),
			entry(310032, 9, "优质水灵瓜种子", "水灵瓜", 2),
			entry(310901, 11, "月麻种子", "月麻", 0),
			entry(310902, 12, "云棉种子", "云棉", 0),
		},
	}
	assertOrder := func(priority string, want [][2]any) {
		t.Helper()
		autoClaim := true
		sk := seedKeeperRuntime{
			Schema:        2,
			Mode:          "fallback",
			StarPriority:  priority,
			AutoClaim:     &autoClaim,
			TargetCrops:   nil,
			FallbackCrops: []string{"11", "2", "12", "9"}, // 月麻（固定垫底）→ 玉米 → 云棉 → 水灵瓜
		}
		fc := simulateSeedKeeperForecast(board, sk, 1, 0, nil, nil, 0, 0, 0, seedFarmBuffs{}, now)
		if len(fc.Slots) != len(want) {
			t.Fatalf("%s: slots=%d, want %d (%+v)", priority, len(fc.Slots), len(want), fc.Slots)
		}
		for i, w := range want {
			if fc.Slots[i].Short != w[0] || fc.Slots[i].Star != w[1] {
				t.Fatalf("%s: slot[%d]=%s(%d★), want %s(%d★); all=%+v",
					priority, i, fc.Slots[i].Short, fc.Slots[i].Star, w[0], w[1], fc.Slots)
			}
		}
	}
	assertOrder("high", [][2]any{
		{"水灵瓜", 2},
		{"丰盈玉米", 1},
		{"云棉", 0},
		{"水灵瓜", 1},
		{"月麻", 0},
	})
	assertOrder("low", [][2]any{
		{"丰盈玉米", 1},
		{"云棉", 0},
		{"水灵瓜", 1},
		{"水灵瓜", 2},
		{"月麻", 0},
	})
}

func TestSeedForecastCalibrationHarvestReturnAndNoTruncation(t *testing.T) {
	now := time.Unix(1797844200, 0)

	// 1. 验证残余种子不再被 <1 吞掉：11 颗种子在 16.2% 省种下每轮扣 0.838，floor(11/0.838)=13 次
	wh := []seedSlotEntry{
		{
			Name: "卓越狼椒种子", Short: "狼椒", Star: 3, SlotNo: 1, Count: 11,
			Row: &cookSeedRow{Seed: &nativeSeed{GrowMinutes: 60, Fields: []string{"旱田", "良田"}}},
		},
	}
	fcRecycle := simulateSeedWarehouse(wh, 1, 0, nil, nil, 0, seedFarmBuffs{GrowFactor: 1.0, SeedRecycle: 0.162}, false, now)
	if fcRecycle.TotalPlants != 13 {
		t.Fatalf("TotalPlants = %d, want 13 (no <1 truncation)", fcRecycle.TotalPlants)
	}

	// 2. 验证实机在种作物自动校准综合成长系数（state=2 完整耗时 36.55m / 60m ≈ 0.6092）
	app := newNativeApp(buildInfo{}, false)
	app.homestead = &data.NativeHomestead{
		Seeds: []data.NativeSeed{
			{ID: "seed-16", Name: "普通新月薯种子", Star: 1, Fields: []string{"旱田", "良田"}, GrowMinutes: 60},
			{ID: "seed-26", Name: "普通红茄种子", Star: 1, Fields: []string{"旱田", "良田"}, GrowMinutes: 120},
		},
	}
	app.inventory = &data.NativeInventory{
		Crops: []nativeFruitTree{
			{BuildID: seedNormalPlotBuild, SeedID: 16, State: 2, StateStartTime: now.Unix() - 1000, StateFinishTime: now.Unix() - 1000 + 2193},
			{BuildID: seedFertilePlotBuild, SeedID: 26, State: 2, StateStartTime: now.Unix() - 2000, StateFinishTime: now.Unix() - 2000 + 4386},
		},
	}
	buffs := app.resolveSeedFarmBuffs()
	if !buffs.Calibrated {
		t.Fatalf("expected buffs.Calibrated=true, got %+v", buffs)
	}
	if math.Abs(buffs.GrowFactor-0.609167) > 0.002 {
		t.Fatalf("calibrated GrowFactor = %.6f, want ~0.6092", buffs.GrowFactor)
	}

	// 3. 验证托管模式开启自动领暂存时主预测计入收获回流（含开局在种田地回流）+ SafeIdleSec 对齐 AllIdleSec + 换茬间隔生效
	app.settings.NormalPlots = 2
	app.settings.FertilePlots = 0
	app.buildCookIndexes()
	autoClaim := true
	sk := seedKeeperRuntime{
		Schema:         2,
		Mode:           "target",
		WarehouseItems: [][4]int{{310016, 4, 4, 1}},
		BagItems:       [][4]int{{310021, 4, 5, 1}},
		Crops:          [][3]int64{{seedNormalPlotBuild, now.Unix() + 600, 3}, {seedNormalPlotBuild, now.Unix() + 1200, 3}},
		StarPriority:   "high",
		AutoClaim:      &autoClaim,
		TargetCrops:    []string{"4"},
		FallbackCrops:  []string{"5"},
	}
	board := seedBoardData{
		hasSync:     true,
		liveManaged: true,
		seedKeeper:  &sk,
		warehouse: []seedSlotEntry{
			{ItemID: 310016, CropID: 4, Name: "普通新月薯种子", Short: "新月薯", Star: 1, Count: 4, Row: &cookSeedRow{Seed: &nativeSeed{GrowMinutes: 60, Fields: []string{"旱田", "良田"}}}},
		},
		bag: []seedSlotEntry{
			{ItemID: 310021, CropID: 5, Name: "普通狼椒种子", Short: "狼椒", Star: 1, Count: 4, Row: &cookSeedRow{Seed: &nativeSeed{GrowMinutes: 60, Fields: []string{"旱田", "良田"}}}},
		},
	}
	fcManaged := simulateSeedKeeperForecast(
		board, sk, 2, 0, []float64{600, 1200}, nil, 2, 1.0, 0.0,
		seedFarmBuffs{GrowFactor: 1.0, SeedRecycle: 0.20, SeedHarvest: 0.20, ReplantDelaySec: 15}, now,
	)
	if !fcManaged.MainIncludesHarvest {
		t.Fatalf("expected MainIncludesHarvest=true")
	}
	if fcManaged.TargetDepletedSec <= fcManaged.TargetNoHarvestSec {
		t.Fatalf("harvest return should extend TargetDepletedSec: with=%v without=%v", fcManaged.TargetDepletedSec, fcManaged.TargetNoHarvestSec)
	}
	if fcManaged.AllIdleSec <= fcManaged.AllNoHarvestSec {
		t.Fatalf("harvest return should extend AllIdleSec: with=%v without=%v", fcManaged.AllIdleSec, fcManaged.AllNoHarvestSec)
	}
	if fcManaged.SafeIdleSec >= fcManaged.AllNoHarvestSec {
		t.Fatalf("SafeIdleSec should be strictly below recycle AllNoHarvestSec: safe=%v noHarvest=%v", fcManaged.SafeIdleSec, fcManaged.AllNoHarvestSec)
	}
	// 无省种无回流：4+4=8 颗在 2 块旱田（600s, 1200s）各播 4 轮，每次换茬 +15s，总停摆应为 1200 + 4*(3600+15) = 15660s
	wantSafe := 1200.0 + 4*(3600.0+15.0)
	if math.Abs(fcManaged.SafeIdleSec-wantSafe) > 1 {
		t.Fatalf("SafeIdleSec = %v, want %v (aligned to AllIdleSec + replant delay)", fcManaged.SafeIdleSec, wantSafe)
	}
}

func TestSeedForecastPillsSmoothWidthAndSiblingGlide(t *testing.T) {
	app := newNativeApp(buildInfo{}, false)
	app.ensureSeedSignals()
	stateSig := ui.NewSignal(seedWarehouseHeaderState{
		hasSync:      true,
		liveManaged:  true,
		warehouseCnt: 5,
		hasPlots:     true,
		pillText:     "目标撑 <1m · 含兜底 14h 45m",
	})
	tt := ui.NewTester(func() {
		hdr := ui.NewMemo(func() seedWarehouseHeaderState { return stateSig.Get() })
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(10)).Children(func() {
			ui.Text("种子仓库").Style(s.FontSize(15), s.FontWeight(s.Bold))
			ui.Box().Style(s.Grow(1))
			app.seedForecastHeaderControls(hdr)
		})
	}, 960, 80)
	tt.Frame()
	if tt.Animating() {
		t.Fatalf("initial mount should not animate")
	}

	ruleBefore, ok := tt.Find("前往种子仓托管设置")
	if !ok {
		t.Fatalf("managed rule pill not found")
	}
	pillBefore, ok := tt.Find("目标撑 <1m · 含兜底 14h 45m")
	if !ok {
		t.Fatalf("forecast pill text not found")
	}
	gapBefore := pillBefore.X - (ruleBefore.X + ruleBefore.W)

	// 模拟目标种子播完切入纯兜底文案（更宽），验证胶囊宽度平滑伸缩且左侧胶囊同步滑移、间距不跳变
	stateSig.Set(seedWarehouseHeaderState{
		hasSync:      true,
		liveManaged:  true,
		warehouseCnt: 4,
		hasPlots:     true,
		pillText:     "托管可撑 14h 45m · 约 明日 08:45 空地",
	})
	tt.Frame()
	if !tt.Animating() {
		t.Fatalf("expected smooth width & text transition when forecast text changes")
	}
	tt.Advance(90 * time.Millisecond)
	ruleMid, ok := tt.Find("前往种子仓托管设置")
	if !ok {
		t.Fatalf("managed rule pill missing mid-animation")
	}
	for i := 0; i < 60 && tt.Animating(); i++ {
		tt.Advance(16 * time.Millisecond)
	}
	if tt.Animating() {
		t.Fatalf("expected animation to settle within 1s")
	}
	ruleAfter, ok := tt.Find("前往种子仓托管设置")
	if !ok {
		t.Fatalf("managed rule pill missing after animation")
	}
	pillAfter, ok := tt.Find("托管可撑 14h 45m · 约 明日 08:45 空地")
	if !ok {
		t.Fatalf("updated forecast pill text not found")
	}
	gapAfter := pillAfter.X - (ruleAfter.X + ruleAfter.W)
	if ruleAfter.X >= ruleBefore.X-1 {
		t.Fatalf("expected rule pill to shift left as forecast pill widened: before=%.1f after=%.1f", ruleBefore.X, ruleAfter.X)
	}
	if !(ruleMid.X < ruleBefore.X && ruleMid.X > ruleAfter.X) {
		t.Fatalf("expected rule pill X mid-flight to be strictly between before and after: before=%.1f mid=%.1f after=%.1f", ruleBefore.X, ruleMid.X, ruleAfter.X)
	}
	if math.Abs(float64(gapAfter-gapBefore)) > 1.5 {
		t.Fatalf("expected sibling gap to stay stable: before=%.1f after=%.1f", gapBefore, gapAfter)
	}
}
