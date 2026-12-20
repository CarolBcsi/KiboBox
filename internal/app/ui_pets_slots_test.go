package app

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func TestPetCardsOptionKeepsHousePositions(t *testing.T) {
	t.Setenv("LOCALAPPDATA", t.TempDir())
	app := newNativeApp(buildInfo{}, false)
	app.pets = &nativePetExport{
		Boxes: []nativePetBox{
			{Index: 1, Name: "主力", Limit: 30, Count: 3},
			{Index: 2, Name: "空小屋", Limit: 12},
		},
		Pets: []nativePet{
			{GUID: "snow", Name: "霜尾", BoxName: "主力", BoxSlot: 30, Grade: 11944, GradeRank: 6},
			{GUID: "ember", Name: "炽尾", BoxName: "主力", BoxSlot: 1, Grade: 9300, GradeRank: 5},
			{GUID: "egg", Name: "奇波蛋", BoxName: "主力", BoxSlot: 15},
		},
	}

	app.releaseConfig.DetailCollapsed = false
	app.settingsTab = settingsPagePets
	app.settings.DataSyncNoticeShown = true
	tt := ui.NewTester(app.view, 1260, 1360)
	tt.Frame()
	click := func(label string) {
		t.Helper()
		if err := tt.Click(label); err != nil {
			t.Fatalf("click %q: %v", label, err)
		}
		tt.Advance(400 * time.Millisecond)
		tt.Frame()
	}
	require := func(label string) {
		t.Helper()
		if _, ok := tt.Find(label); !ok {
			t.Fatalf("missing %q", label)
		}
	}

	grid := "pet-cards-with-empty-slots"
	require(grid)
	click("设置")
	click("设置分类 我的奇波")
	require("跳过空白位")
	click("切换跳过空白位")
	click("关闭弹窗")
	if _, ok := tt.Find(grid); ok {
		t.Fatal("enabling skip did not remove empty slots")
	}
	click("设置")
	click("设置分类 我的奇波")
	click("切换跳过空白位")
	if !app.releaseConfig.ShowEmptyPetSlots {
		t.Fatal("the display setting did not take effect immediately")
	}
	click("关闭弹窗")
	if !loadReleaseConfig().ShowEmptyPetSlots {
		t.Fatal("card display option was not saved")
	}
	require(grid)
	require("01 号位 · 炽尾")
	require("15 号位 · 奇波蛋")
	require("20 号位 · 空位")
	require("30 号位 · 霜尾")
	click("30 号位 · 霜尾")
	require("pets-detail-panel")
	if app.petsState.selected != "snow" {
		t.Fatalf("selected %q, want snow", app.petsState.selected)
	}
	_ = tt.Click("20 号位 · 空位")
	tt.Frame()
	if app.petsState.selected != "snow" {
		t.Fatal("clicking an empty slot changed the selection")
	}

	app.petsState.queryField = "name"
	app.petsState.query = "霜尾"
	app.invalidate()
	tt.Frame()
	if _, ok := tt.Find(grid); ok {
		t.Fatal("query filter should hide empty slots and non-matching cards")
	}
	require("霜尾")
	if _, ok := tt.Find("炽尾"); ok {
		t.Fatal("query filter should not show non-matching card")
	}
	if _, ok := tt.Find("20 号位 · 空位"); ok {
		t.Fatal("query filter should not show empty slots")
	}
	app.petsState.query = ""
	app.invalidate()
	tt.Frame()
	require(grid)

	click("›")
	require("12 号位 · 空位")
	if _, ok := tt.Find("13 号位 · 空位"); ok {
		t.Fatal("the 12-slot house showed a thirteenth slot")
	}

	click("空小屋 · 0/12")
	click("全部小屋")
	if _, ok := tt.Find(grid); ok {
		t.Fatal("all houses showed slot placeholders")
	}
	click("›")
	require("30 号位 · 霜尾")
	if app.petsState.selected != "snow" {
		t.Fatal("returning to the house lost the selected pet")
	}

	click("设置")
	click("设置分类 我的奇波")
	click("切换跳过空白位")
	click("关闭弹窗")
	if _, ok := tt.Find(grid); ok {
		t.Fatal("turning the option back on did not remove the placeholders")
	}
}

func TestPetSlotGridKeepsPositionsWhileFiltering(t *testing.T) {
	t.Setenv("LOCALAPPDATA", t.TempDir())
	app := newNativeApp(buildInfo{}, false)
	app.releaseConfig.ShowEmptyPetSlots = true
	app.pets = &nativePetExport{
		Boxes: []nativePetBox{{Name: "主力", Limit: 12, Count: 3}},
		Pets: []nativePet{
			{GUID: "laborer", Name: "耕者", BoxName: "主力", BoxSlot: 1, WorkBuildID: 9001, Grade: 9000, GradeRank: 5},
			{GUID: "rancher", Name: "牧者", BoxName: "主力", BoxSlot: 2, RanchBlockID: 7, Grade: 8900, GradeRank: 5},
			{GUID: "idler", Name: "闲者", BoxName: "主力", BoxSlot: 3, Grade: 8800, GradeRank: 5},
		},
	}

	tt := ui.NewTester(app.view, 1260, 900)
	tt.Frame()
	grid := "pet-cards-with-empty-slots"
	if _, ok := tt.Find(grid); !ok {
		t.Fatal("house without filters should show the slot grid")
	}

	// 非放生筛选（如派驻状态「劳作」）只展示命中的卡片，隐藏未匹配与空位。
	app.petsState.assignments = map[string]bool{"home": true}
	app.invalidate()
	tt.Frame()
	if _, ok := tt.Find(grid); ok {
		t.Fatal("non-release filter should hide the empty slot grid")
	}
	if _, ok := tt.Find("耕者"); !ok {
		t.Fatal("matching card missing")
	}
	if _, ok := tt.Find("牧者"); ok {
		t.Fatal("non-release filter should hide non-matching card")
	}
	if _, ok := tt.Find("筛选结果共 1 只 · 1 种"); !ok {
		t.Fatal("count should report the filtered result")
	}

	// 放生评估筛选保留全部号位，未匹配卡片标「未匹配」置灰留在原地，方便对照放生。
	app.petsState.assignments = map[string]bool{}
	app.petsState.release = map[string]bool{"safe_release": true}
	app.releaseVerdicts = map[string]releaseVerdict{
		"laborer": {Tier: "safe_release"},
	}
	app.invalidate()
	tt.Frame()
	if _, ok := tt.Find(grid); !ok {
		t.Fatal("release filter should keep the slot grid inside a house")
	}
	if _, ok := tt.Find("01 号位 · 耕者"); !ok {
		t.Fatal("matching slot card missing in release filter")
	}
	if _, ok := tt.Find("02 号位 · 牧者 · 未匹配"); !ok {
		t.Fatal("non-matching slot card should stay in place in release filter")
	}
	app.petsState.release = nil

	// 全部小屋不看号位，只列命中的卡片。
	app.petsState.assignments = map[string]bool{"home": true}
	app.petsState.box = ""
	app.petsState.boxReady = true
	app.invalidate()
	tt.Frame()
	if _, ok := tt.Find(grid); ok {
		t.Fatal("all houses should not show slot placeholders")
	}
	if got := len(app.filteredPets()); got != 1 {
		t.Fatalf("filtered pets = %d, want 1", got)
	}
}

func TestPetSlotLayoutTracksUnresolvedOccupancy(t *testing.T) {
	app := newNativeApp(buildInfo{}, false)
	app.pets = &nativePetExport{
		Boxes: []nativePetBox{{Name: "主力", Limit: 6, Count: 4}},
		Pets: []nativePet{
			{GUID: "known", BoxName: "主力", BoxSlot: 4},
			{GUID: "unpositioned", BoxName: "主力", BoxSlot: 0},
			{GUID: "different-house", BoxName: "第二间", BoxSlot: 1},
		},
	}
	slots, unresolved := app.petSlotLayout(app.petBoxInfos()[0])
	if len(slots) != 6 || unresolved != 3 || slots[0] != nil || slots[3] == nil || slots[3].GUID != "known" {
		t.Fatalf("unexpected slot layout: slots=%v unresolved=%d", slots, unresolved)
	}
}

func TestPetSlotGridMatchesMainColumnsAtMinWindow(t *testing.T) {
	t.Setenv("LOCALAPPDATA", t.TempDir())
	app := newNativeApp(buildInfo{}, false)
	app.releaseConfig.ShowEmptyPetSlots = true
	app.releaseConfig.DetailCollapsed = false
	app.petsState.detailOpen = true
	app.petsState.selected = "p1"
	app.pets = &nativePetExport{
		Boxes: []nativePetBox{{Index: 1, Name: "主力", Limit: 12, Count: 6}},
		Pets: []nativePet{
			{GUID: "p1", Name: "奇波一号", BoxName: "主力", BoxSlot: 1, Grade: 11000, GradeRank: 5},
			{GUID: "p2", Name: "奇波二号", BoxName: "主力", BoxSlot: 2, Grade: 10900, GradeRank: 5},
			{GUID: "p3", Name: "奇波三号", BoxName: "主力", BoxSlot: 3, Grade: 10800, GradeRank: 5},
			{GUID: "p4", Name: "奇波四号", BoxName: "主力", BoxSlot: 4, Grade: 10700, GradeRank: 5},
			{GUID: "p5", Name: "奇波五号", BoxName: "主力", BoxSlot: 5, Grade: 10600, GradeRank: 5},
			{GUID: "p6", Name: "奇波六号", BoxName: "主力", BoxSlot: 6, Grade: 10500, GradeRank: 5},
		},
	}

	tt := ui.NewTester(app.view, 1000, 680)
	tt.Frame()

	first, ok := tt.Find("01 号位 · 奇波一号")
	if !ok {
		t.Fatal("missing first slot card")
	}
	second, ok := tt.Find("02 号位 · 奇波二号")
	if !ok {
		t.Fatal("missing second slot card")
	}
	third, ok := tt.Find("03 号位 · 奇波三号")
	if !ok {
		t.Fatal("missing third slot card")
	}
	fifth, ok := tt.Find("05 号位 · 奇波五号")
	if !ok {
		t.Fatal("missing fifth slot card")
	}
	// 1000px 最小窗口下展开侧边栏，内容区扣除详情面板后每行可放 2 张卡片。
	if first.Y != second.Y {
		t.Fatalf("expected 2 cards on first row at 1000px width, got slot1.Y=%v slot2.Y=%v", first.Y, second.Y)
	}
	if third.Y <= first.Y {
		t.Fatalf("expected slot 3 on second row at 1000px width, got slot1.Y=%v slot3.Y=%v", first.Y, third.Y)
	}
	if fifth.Y <= third.Y {
		t.Fatalf("expected slot 5 on third row at 1000px width, got slot3.Y=%v slot5.Y=%v", third.Y, fifth.Y)
	}
	if first.W < petCardMinWidth {
		t.Fatalf("slot card width %v is smaller than petCardMinWidth %v", first.W, petCardMinWidth)
	}
}

func TestPetSlotLayoutCompactUsesActualCellCount(t *testing.T) {
	app := newNativeApp(buildInfo{}, false)
	app.pets = &nativePetExport{
		BoxLimit: 30,
		Pets: []nativePet{
			{GUID: "a", Name: "甲", BoxName: "主力", BoxSlot: 1},
			{GUID: "b", Name: "乙", BoxName: "主力", BoxSlot: 2},
			{GUID: "c", Name: "丙", BoxName: "主力", BoxSlot: 3},
		},
	}
	box := petBoxInfo{Name: "主力", Limit: 30, Count: 20}

	app.releaseConfig.CompactView = true
	slots, _ := app.petSlotLayout(box)
	if len(slots) != 20 {
		t.Fatalf("compact slots = %d, want actual box count 20", len(slots))
	}

	// 最后一个实际占用位比 count 大时不能裁掉，否则会丢奇波。
	app.pets.Pets = append(app.pets.Pets, nativePet{GUID: "last", Name: "尾", BoxName: "主力", BoxSlot: 28})
	slots, _ = app.petSlotLayout(box)
	if len(slots) != 28 || slots[27] == nil {
		t.Fatalf("compact slots = %d, want 28 with occupied slot 28", len(slots))
	}

	app.releaseConfig.CompactView = false
	slots, _ = app.petSlotLayout(box)
	if len(slots) != 30 {
		t.Fatalf("comfortable slots = %d, want full box limit 30", len(slots))
	}
}

func TestPetSlotLayoutObservedLimitWithoutBoxLimit(t *testing.T) {
	app := newNativeApp(buildInfo{}, false)
	app.pets = &nativePetExport{
		Pets: []nativePet{
			{GUID: "a", Name: "甲", BoxName: "林间小屋", BoxSlot: 1},
			{GUID: "b", Name: "乙", BoxName: "林间小屋", BoxSlot: 7},
		},
	}
	box := petBoxInfo{Name: "林间小屋"}
	slots, _ := app.petSlotLayout(box)
	if len(slots) != 7 {
		t.Fatalf("slots = %d, want observed limit 7", len(slots))
	}
}

func TestPetMatchesQueryByField(t *testing.T) {
	app := newNativeApp(buildInfo{}, false)
	app.catalog = &nativeCatalog{
		Items: []nativeCatalogItem{{
			ID:     "171",
			Name:   "森彩灵蝶",
			Number: "171",
			Facets: map[string][]string{"种族": {"虫族"}},
		}},
	}
	app.pets = &nativePetExport{
		GeneNames:   map[string]string{"101": "小巧身姿"},
		HomeTalents: map[string]nativePetTalent{"201": {Name: "加速", Desc: "小幅提升攻击"}},
	}
	pet := nativePet{
		PetID:     171,
		Name:      "小蝶",
		Genes:     []nativePetGene{{GeneID: 101}},
		TalentIDs: []int64{201},
	}
	other := nativePet{
		PetID:     195,
		Name:      "燎焰炽龙",
		TalentIDs: []int64{201},
	}

	// 默认（种族）：匹配图鉴种族与图鉴品种名，不匹配自定义昵称/词条/天赋描述
	if !app.petMatchesQuery(pet, "虫族") || !app.petMatchesQuery(pet, "灵蝶") {
		t.Fatal("default race query should match 虫族 and catalog species name")
	}
	if app.petMatchesQuery(pet, "小蝶") {
		t.Fatal("default race query should not match custom pet nickname")
	}
	if app.petMatchesQuery(other, "小") {
		t.Fatal("race query should not match talent description")
	}

	// 名称：只匹配名称
	app.petsState.queryField = "name"
	if !app.petMatchesQuery(pet, "小") || app.petMatchesQuery(other, "小") {
		t.Fatal("name query should match 小蝶 only")
	}

	// 编号：只匹配编号
	app.petsState.queryField = "number"
	if !app.petMatchesQuery(pet, "171") || !app.petMatchesQuery(pet, "no.171") || app.petMatchesQuery(other, "171") {
		t.Fatal("number query failed")
	}

	// 词条：只匹配词条名称
	app.petsState.queryField = "gene"
	if !app.petMatchesQuery(pet, "小巧") || app.petMatchesQuery(other, "小") {
		t.Fatal("gene query should match gene name only")
	}
}

func TestPetHomeIdleBadgeDistinguished(t *testing.T) {
	for _, compact := range []bool{false, true} {
		t.Setenv("LOCALAPPDATA", t.TempDir())
		app := newNativeApp(buildInfo{}, false)
		app.releaseConfig.CompactView = compact
		app.petsState.box = "家园1队"
		app.petsState.boxReady = true
		app.pets = &nativePetExport{
			Boxes: []nativePetBox{{Index: 6, Name: "家园1队", Limit: 30}},
			Pets: []nativePet{
				{GUID: "idle", Name: "空闲喵", BoxIndex: 6, BoxName: "家园1队", BoxSlot: 12, InHomeHub: true},
				{GUID: "busy", Name: "上班喵", BoxIndex: 6, BoxName: "家园1队", BoxSlot: 13, InHomeHub: true, WorkBuildID: 30231},
			},
		}
		tt := ui.NewTester(app.view, 1260, 900)
		tt.Frame()
		if _, ok := tt.Find("劳作·无业"); !ok {
			t.Fatalf("compact=%v missing 劳作·无业 badge for idle home hub pet", compact)
		}
		if _, ok := tt.Find("劳作"); !ok {
			t.Fatalf("compact=%v missing 劳作 badge for building-assigned pet", compact)
		}
	}
}
