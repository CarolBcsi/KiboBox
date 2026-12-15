package app

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// 没点过任何奇波时不该自动选中；收起详情只关面板，不能清掉选中。
func TestPetSelectionFollowsDetail(t *testing.T) {
	app := newNativeApp(buildInfo{Version: "0.4.0", Display: "0.4.0"}, false)
	app.loadLocalData()
	app.page.Set(nativePagePets)
	pets := app.filteredPets()
	if len(pets) == 0 {
		t.Skip("no pets")
	}
	app.petsState.selected = ""
	app.petsState.detailOpen = false
	app.invalidate()
	tt := ui.NewTester(app.view, 1260, 900)
	tt.Frame()
	if app.petsState.selected != "" {
		t.Fatalf("page opened with %q selected, want nothing", app.petsState.selected)
	}
	if _, ok := tt.Find("选择一只奇波"); ok {
		t.Fatal("page opened with an empty detail pane")
	}

	if err := tt.Click(pets[0].Name); err != nil {
		t.Fatalf("click pet while collapsed: %v", err)
	}
	tt.Frame()
	if app.petsState.selected != pets[0].GUID {
		t.Fatalf("clicking a pet selected=%q, want %q", app.petsState.selected, pets[0].GUID)
	}
	if app.petsState.detailOpen {
		t.Fatal("clicking a card re-opened the collapsed detail pane")
	}
	if _, ok := tt.Find("pets-detail-panel"); ok {
		t.Fatal("collapsed detail pane appeared after clicking a card")
	}

	if err := tt.Click("展开详情"); err != nil {
		t.Fatalf("open detail: %v", err)
	}
	tt.Frame()
	if !app.petsState.detailOpen {
		t.Fatal("展开详情 did not open the detail pane")
	}
	if _, ok := tt.Find("pets-detail-panel"); !ok {
		t.Fatal("expanded detail pane is missing")
	}

	if err := tt.Click("收起详情"); err != nil {
		t.Fatalf("close detail: %v", err)
	}
	tt.Frame()
	if app.petsState.detailOpen {
		t.Fatal("collapse did not close the detail pane")
	}
	if app.petsState.selected == "" {
		t.Fatal("collapse cleared the selected pet")
	}
	if _, ok := tt.Find("pets-detail-panel"); ok {
		t.Fatal("collapsed detail pane is still visible")
	}

	// 收起状态下点另一张卡只换选中，不把详情重新展开。
	var other nativePet
	for _, pet := range pets[1:] {
		if pet.Name != pets[0].Name {
			other = pet
			break
		}
	}
	if other.GUID == "" {
		t.Skip("need a second named pet")
	}
	if err := tt.Click(other.Name); err != nil {
		t.Fatalf("click pet while collapsed: %v", err)
	}
	tt.Frame()
	if app.petsState.selected != other.GUID {
		t.Fatalf("selected=%q, want %q", app.petsState.selected, other.GUID)
	}
	if app.petsState.detailOpen {
		t.Fatal("clicking a card re-opened the collapsed detail pane")
	}
	if _, ok := tt.Find("pets-detail-panel"); ok {
		t.Fatal("collapsed detail pane appeared after clicking a card")
	}
	if err := tt.Click("展开详情"); err != nil {
		t.Fatalf("reopen detail: %v", err)
	}
	tt.Frame()
	if !app.petsState.detailOpen {
		t.Fatal("展开详情 did not open the detail pane")
	}
	if _, ok := tt.Find("pets-detail-panel"); !ok {
		t.Fatal("expanded detail pane is missing")
	}
	if app.petsState.selected != other.GUID {
		t.Fatal("expanding detail lost the selected pet")
	}
}

// 工具条下拉必须照 main 播放入场：240ms 后落定。
func TestPetToolbarPopoverEntersWithMotion(t *testing.T) {
	t.Setenv("LOCALAPPDATA", t.TempDir())
	app := newNativeApp(buildInfo{Version: "0.4.0", Display: "0.4.0"}, false)
	app.loadLocalData()
	if app.pets == nil || len(app.pets.Pets) == 0 {
		app.pets = &nativePetExport{
			Pets: []nativePet{{GUID: "1", PetID: 500611, Name: "梦华九尾"}},
		}
		app.applyPetsOptions()
	}
	app.page.Set(nativePagePets)
	app.petsState.filterDraft = app.petsState.filter.clone()
	tt := ui.NewTester(app.view, 1260, 900)
	tt.Frame()
	if err := tt.Click("特殊类型"); err != nil {
		t.Fatalf("open special menu: %v", err)
	}
	tt.Frame()
	if _, ok := tt.Find("pet-toolbar-popover"); !ok {
		t.Fatal("special menu did not open")
	}
	if !tt.Animating() {
		t.Fatal("element menu opened without enter motion")
	}
	tt.Advance(900 * time.Millisecond)
	tt.Frame()
	if tt.Animating() {
		t.Fatal("element menu is still animating after spring settle")
	}

	// 点击外部关闭下拉后，再触发整页重绘（如点奇波卡片）不应把下拉重新弹出来。
	tt.ClickAt(ui.Point{X: 20, Y: 20})
	tt.Frame()
	if app.petsState.filterDraft.Open != "" {
		t.Fatalf("点击外部关闭下拉后应清空 Open，实际 = %q", app.petsState.filterDraft.Open)
	}
	app.invalidate()
	tt.Frame()
	if _, ok := tt.Find("pet-toolbar-popover"); ok {
		t.Fatal("关闭下拉后重绘不应重新弹出下拉菜单")
	}

	// 我的奇波搜索范围下拉也应带入场动画
	if err := tt.Click("种族"); err != nil {
		t.Fatalf("open pet query field menu: %v", err)
	}
	tt.Frame()
	if !tt.Animating() {
		t.Fatal("pet query field menu opened without enter motion")
	}
	tt.Advance(900 * time.Millisecond)
	tt.Frame()

	// 图鉴搜索范围下拉也应带入场动画，点空白处关闭后重绘不应重新弹出
	app.setPage(nativePageCatalog)
	tt.Frame()
	if err := tt.Click("全部"); err != nil {
		t.Fatalf("open catalog query field menu: %v", err)
	}
	tt.Frame()
	if !tt.Animating() {
		t.Fatal("catalog query field menu opened without enter motion")
	}
	tt.Advance(900 * time.Millisecond)
	tt.Frame()
	tt.ClickAt(ui.Point{X: 20, Y: 20})
	tt.Frame()
	if app.catalogState.queryFieldOpen {
		t.Fatal("点击外部关闭图鉴搜索下拉后应清空 queryFieldOpen")
	}
	app.invalidate()
	tt.Frame()
	if _, ok := tt.Find("pet-toolbar-popover"); ok {
		t.Fatal("关闭图鉴搜索下拉后重绘不应重新弹出")
	}
}

// 展开状态下换奇波，详情卡照 main 从 y=6 / opacity .75 弹入；
// 同一只不重播，收起详情时卡片区淡入。
func TestPetDetailEntranceMatchesMain(t *testing.T) {
	app := newNativeApp(buildInfo{Version: "0.4.0", Display: "0.4.0"}, false)
	app.loadLocalData()
	app.page.Set(nativePagePets)
	pets := app.filteredPets()
	if len(pets) < 2 {
		t.Skip("need two pets")
	}
	var other nativePet
	for _, pet := range pets[1:] {
		if pet.Name != pets[0].Name {
			other = pet
			break
		}
	}
	if other.GUID == "" {
		t.Skip("need a second named pet")
	}
	app.petsState.selected = pets[0].GUID
	app.petsState.detailOpen = true
	app.invalidate()
	tt := ui.NewTester(app.view, 1260, 900)
	tt.Frame()

	if err := tt.Click(other.Name); err != nil {
		t.Fatalf("click another pet: %v", err)
	}
	tt.Frame()
	if app.petsState.detailOpen != true || app.petsState.selected != other.GUID {
		t.Fatalf("selected=%q detail=%v", app.petsState.selected, app.petsState.detailOpen)
	}
	if got := app.petDetailIn.Get(); got >= 1 {
		t.Fatalf("detail entrance did not restart, value=%v", got)
	}
	tt.Advance(100 * time.Millisecond)
	if got := app.petDetailIn.Get(); got <= 0 || got >= 1 {
		t.Fatalf("detail entrance is not in flight halfway, value=%v", got)
	}
	tt.Advance(200 * time.Millisecond)
	if got := app.petDetailIn.Get(); got != 1 {
		t.Fatalf("detail entrance did not settle, value=%v", got)
	}

	if err := tt.Click(other.Name); err != nil {
		t.Fatalf("click same pet: %v", err)
	}
	tt.Frame()
	if got := app.petDetailIn.Get(); got != 1 {
		t.Fatalf("clicking the same pet replayed the entrance, value=%v", got)
	}

	if err := tt.Click("收起详情"); err != nil {
		t.Fatalf("collapse detail: %v", err)
	}
	tt.Frame()
	if got := app.petCardsIn.Get(); got >= 1 {
		t.Fatalf("card fade did not start, value=%v", got)
	}
	tt.Advance(260 * time.Millisecond)
	if got := app.petCardsIn.Get(); got != 1 {
		t.Fatalf("card fade did not settle, value=%v", got)
	}
	if err := tt.Click("展开详情"); err != nil {
		t.Fatalf("expand detail: %v", err)
	}
	tt.Frame()
	if got := app.petDetailIn.Get(); got >= 1 {
		t.Fatalf("expanding detail did not play the entrance, value=%v", got)
	}
}

// 小屋左右箭头必须真的切屋并重建，不能只改状态。
func TestPetHouseArrowsSwitchBox(t *testing.T) {
	app := newNativeApp(buildInfo{Version: "0.4.0", Display: "0.4.0"}, false)
	app.loadLocalData()
	app.page.Set(nativePagePets)
	app.page.Set(nativePagePets)
	boxes := app.petBoxes()
	if len(boxes) < 2 {
		t.Skip("need at least two boxes")
	}
	tt := ui.NewTester(app.view, 1260, 900)

	app.petsState.box = boxes[0]
	app.petsState.boxReady = true
	tt.Frame()

	if err := tt.Click("›"); err != nil {
		t.Fatalf("click next: %v", err)
	}
	tt.Frame()
	if app.petsState.box != boxes[1] {
		t.Fatalf("next box=%q, want %q", app.petsState.box, boxes[1])
	}

	if err := tt.Click("‹"); err != nil {
		t.Fatalf("click prev: %v", err)
	}
	tt.Frame()
	if app.petsState.box != boxes[0] {
		t.Fatalf("prev box=%q, want %q", app.petsState.box, boxes[0])
	}

	// 全部小屋状态下，右箭头进入第一间，左箭头进入最后一间。
	app.petsState.box = ""
	app.invalidate()
	tt.Frame()
	if err := tt.Click("›"); err != nil {
		t.Fatalf("click next from all: %v", err)
	}
	tt.Frame()
	if app.petsState.box != boxes[0] {
		t.Fatalf("all -> next box=%q, want %q", app.petsState.box, boxes[0])
	}

	app.petsState.box = ""
	app.invalidate()
	tt.Frame()
	if err := tt.Click("‹"); err != nil {
		t.Fatalf("click prev from all: %v", err)
	}
	tt.Frame()
	if app.petsState.box != boxes[len(boxes)-1] {
		t.Fatalf("all -> prev box=%q, want %q", app.petsState.box, boxes[len(boxes)-1])
	}
}

func TestPetHouseRestoresSelection(t *testing.T) {
	app := newNativeApp(buildInfo{}, false)
	app.pets = &nativePetExport{
		Boxes: []nativePetBox{
			{Index: 1, Name: "林间小屋"},
			{Index: 2, Name: "溪边小屋"},
			{Index: 3, Name: "空小屋"},
		},
		Pets: []nativePet{
			{GUID: "forest-first", Name: "林间甲", BoxName: "林间小屋", BoxIndex: 1, BoxSlot: 1, Lv: 5},
			{GUID: "forest-second", Name: "林间乙", BoxName: "林间小屋", BoxIndex: 1, BoxSlot: 2, Lv: 10},
			{GUID: "stream-first", Name: "溪边甲", BoxName: "溪边小屋", BoxIndex: 2, BoxSlot: 1, Lv: 15},
			{GUID: "stream-second", Name: "溪边乙", BoxName: "溪边小屋", BoxIndex: 2, BoxSlot: 2, Lv: 20},
		},
	}
	app.releaseConfig.ShowEmptyPetSlots = false
	app.petsState.sort = "level"
	app.petsState.detailOpen = false

	tt := ui.NewTester(app.view, 1260, 900)
	tt.Frame()
	click := func(label string) {
		t.Helper()
		if err := tt.Click(label); err != nil {
			t.Fatalf("click %q: %v", label, err)
		}
		tt.Frame()
		tt.Advance(400 * time.Millisecond)
	}
	pickHouse := func(trigger, house string) {
		t.Helper()
		click(trigger)
		click(house)
	}
	check := func(house, guid string) {
		t.Helper()
		if app.petsState.box != house || app.petsState.selected != guid {
			t.Fatalf("got house %q, selected %q, want %q, %q", app.petsState.box, app.petsState.selected, house, guid)
		}
	}

	check("林间小屋", "")
	click("林间甲")
	click("›")
	check("溪边小屋", "stream-second")
	if _, ok := tt.Find("pets-detail-panel"); ok {
		t.Fatal("switching houses reopened the detail pane")
	}
	click("溪边甲")
	click("‹")
	check("林间小屋", "forest-first")
	pickHouse("林间小屋 · 2/2", "溪边小屋")
	check("溪边小屋", "stream-first")
	pickHouse("溪边小屋 · 2/2", "溪边小屋")
	check("溪边小屋", "stream-first")

	pickHouse("溪边小屋 · 2/2", "全部小屋")
	check("", "stream-second")
	click("林间乙")
	click("›")
	check("林间小屋", "forest-first")
	pickHouse("林间小屋 · 2/2", "全部小屋")
	check("", "forest-second")

	click("展开详情")
	click("›")
	check("林间小屋", "forest-first")
	if _, ok := tt.Find("pets-detail-panel"); !ok {
		t.Fatal("switching houses hid the open detail pane")
	}

	app.petsState.queryField = "name"
	app.petsState.query = "乙"
	app.invalidate()
	tt.Frame()
	click("›")
	check("溪边小屋", "stream-second")
	click("›")
	check("空小屋", "")
	if _, ok := tt.Find("pets-detail-panel"); ok {
		t.Fatal("empty house still shows a detail pane")
	}

	app.petsState.query = ""
	app.pets.Pets[0].BoxName = "溪边小屋"
	click("›")
	check("林间小屋", "forest-second")
}
