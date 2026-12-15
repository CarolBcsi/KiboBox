package app

import (
	"math"
	"testing"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// 开关必须在点击回调里写入状态，不能依赖构建期局部变量回写。
func TestOptSwitchActionCommitsOnClick(t *testing.T) {
	app := newNativeApp(buildInfo{Version: "0.4.0", Display: "0.4.0"}, false)
	value := false
	calls := 0
	tt := ui.NewTester(func() {
		ui.Column().Style(s.Width(160)).Children(func() {
			app.optSwitchAction(value, func(v bool) {
				value = v
				calls++
			})
		})
	}, 160, 60)
	tt.Frame()
	if err := tt.Click("选项开关"); err != nil {
		t.Fatalf("click switch: %v", err)
	}
	tt.Frame()
	if !value || calls != 1 {
		t.Fatalf("switch value=%v calls=%d, want true/1", value, calls)
	}
}

// 分段控件同样要在点击回调里提交选项。
func TestOptSegmentedActionCommitsOnClick(t *testing.T) {
	app := newNativeApp(buildInfo{Version: "0.4.0", Display: "0.4.0"}, false)
	selected := 0
	tt := ui.NewTester(func() {
		ui.Column().Style(s.Width(200)).Children(func() {
			app.optSegmentedAction([]string{"展开", "收起"}, selected, func(v int) {
				selected = v
			})
		})
	}, 200, 60)
	tt.Frame()
	if err := tt.Click("收起"); err != nil {
		t.Fatalf("click segmented option: %v", err)
	}
	tt.Frame()
	if selected != 1 {
		t.Fatalf("segmented selected=%d, want 1", selected)
	}
}

// 单选菜单要在点击选项时提交，而不是等构建期读返回值。
func TestPetFilterSingleSelectCommitsOnPick(t *testing.T) {
	app := newNativeApp(buildInfo{Version: "0.4.0", Display: "0.4.0"}, false)
	app.petsState.filterDraft.Open = "high"
	current := "不限"
	applied := ""
	tt := ui.NewTester(func() {
		ui.Column().Style(s.Width(320), s.Height(220)).Children(func() {
			app.petFilterSingleSelect("high", current, []string{"不限", "SS"}, 240, func(v string) {
				current = v
				applied = v
			})
		})
	}, 320, 220)
	tt.Frame()
	if err := tt.Click("SS"); err != nil {
		t.Fatalf("click single select option: %v", err)
	}
	tt.Frame()
	if applied != "SS" {
		t.Fatalf("applied=%q, want SS", applied)
	}
	if app.petsState.filterDraft.Open != "" {
		t.Fatalf("menu should close after pick, open=%q", app.petsState.filterDraft.Open)
	}
}

// 首页特殊类型下拉：支持「任意特殊」一键切换，且勾选星彩 + 异色并切到“同时满足”后互斥提示立刻出现。
func TestPetFilterSpecialHintRefreshesImmediately(t *testing.T) {
	app := newNativeApp(buildInfo{Version: "0.4.0", Display: "0.4.0"}, false)
	app.pets = &nativePetExport{
		Pets: []nativePet{{GUID: "1", PetID: 500611, Name: "梦华九尾"}},
	}
	app.page.Set(nativePagePets)
	app.petsState.filter = newFilterState()
	app.petsState.filterDraft = app.petsState.filter.clone()
	tt := ui.NewTester(app.view, 1260, 900)
	tt.Frame()

	if err := tt.Click("特殊类型"); err != nil {
		t.Fatalf("open special menu: %v", err)
	}
	tt.Advance(900 * time.Millisecond)
	tt.Frame()
	popBefore, ok := tt.Find("pet-toolbar-popover")
	if !ok {
		t.Fatal("special popover did not open")
	}

	// 点击「任意特殊」应一键勾选星彩/异色/闪光并保持满足任一，且弹层不重播弹出动画
	if err := tt.Click("任意特殊"); err != nil {
		t.Fatalf("click 任意特殊: %v", err)
	}
	tt.Frame()
	tt.Advance(20 * time.Millisecond)
	tt.Frame()
	popAfter, ok := tt.Find("pet-toolbar-popover")
	if !ok {
		t.Fatal("special popover closed unexpectedly after clicking 任意特殊")
	}
	if math.Abs(float64(popAfter.W-popBefore.W)) > 1 || math.Abs(float64(popAfter.X-popBefore.X)) > 1 || math.Abs(float64(popAfter.Y-popBefore.Y)) > 1 {
		t.Fatalf("special popover replayed enter/exit animation: before=%+v after=%+v", popBefore, popAfter)
	}
	for _, kind := range []string{"星彩", "异色", "闪光"} {
		if !app.petsState.filter.Values["特殊"][kind] {
			t.Fatalf("任意特殊 did not select %s", kind)
		}
	}
	if app.petsState.filter.SpecialAll {
		t.Fatal("任意特殊 should keep SpecialAll=false")
	}

	// 再次点击「任意特殊」清空
	if err := tt.Click("任意特殊"); err != nil {
		t.Fatalf("unclick 任意特殊: %v", err)
	}
	tt.Frame()
	if len(app.petsState.filter.Values["特殊"]) != 0 {
		t.Fatalf("second click on 任意特殊 should clear selection, got %+v", app.petsState.filter.Values["特殊"])
	}

	// 勾选星彩 + 异色并切到「同时满足」后互斥提示立刻出现
	for _, label := range []string{"星彩", "异色"} {
		if err := tt.Click(label); err != nil {
			t.Fatalf("click %s: %v", label, err)
		}
		tt.Frame()
	}
	if err := tt.Click("同时满足"); err != nil {
		t.Fatalf("pick special mode: %v", err)
	}
	tt.Frame()
	if !app.petsState.filter.SpecialAll {
		t.Fatal("special mode did not switch to all")
	}
	if _, ok := tt.Find("星彩与异色互斥，同时满足时按「二选一」处理。"); !ok {
		t.Fatal("mutual exclusion hint did not refresh immediately")
	}
}

// 筛选弹窗中「元素」卡片应支持多选并在应用后计入筛选条件与 chip。
func TestPetFilterModalElementCard(t *testing.T) {
	app := newNativeApp(buildInfo{Version: "0.4.0", Display: "0.4.0"}, false)
	app.petsState.filter = newFilterState()
	app.petsState.filterDraft = newFilterState()
	app.petsState.filterOpen.Set(true)
	tt := ui.NewTester(func() {
		ui.Dynamic(func() {
			_ = app.rev.Get()
			ui.DialogBase(app.petsState.filterOpen, func(_, panel ui.Element) {
				app.petFilterPage(panel)
			})
		})
	}, 900, 900)
	tt.Frame()
	tt.Scroll(ui.Point{X: 450, Y: 450}, 0, 600)
	tt.Frame()
	if err := tt.Click("火"); err != nil {
		t.Fatalf("click 火 element: %v", err)
	}
	tt.Frame()
	if err := tt.Click("应用筛选"); err != nil {
		t.Fatalf("click 应用筛选: %v", err)
	}
	tt.Frame()
	if !app.petsState.filter.Values["元素"]["火"] {
		t.Fatal("element filter 火 was not applied")
	}
	if app.petFilterChipCount() != 1 {
		t.Fatalf("expected filter chip count 1 for element filter, got %d", app.petFilterChipCount())
	}
}

// 详情卡默认状态和区块开关即时写入仓库配置。
func TestPetOptionsDetailPageCommitsConfig(t *testing.T) {
	t.Setenv("LOCALAPPDATA", t.TempDir())
	app := newNativeApp(buildInfo{Version: "0.4.0", Display: "0.4.0"}, false)
	app.releaseConfig.DetailCollapsed = false
	tt := ui.NewTester(func() {
		ui.Column().Style(s.Width(520), s.Height(760)).Children(func() {
			app.petOptionsDetailPage("", true)
		})
	}, 520, 760)
	tt.Frame()
	if err := tt.Click("收起"); err != nil {
		t.Fatalf("click detail default: %v", err)
	}
	tt.Frame()
	if !loadReleaseConfig().DetailCollapsed {
		t.Fatal("detail default state did not switch to collapsed")
	}

	key := petDetailSectionDefs[0].Key
	before := app.releaseConfig.DetailSections[key]
	if err := tt.Click("选项开关"); err != nil {
		t.Fatalf("click detail section switch: %v", err)
	}
	tt.Frame()
	if loadReleaseConfig().DetailSections[key] == before {
		t.Fatalf("detail section %q did not toggle", key)
	}
}

// 在个体筛选多选下拉框中勾选或清空选项时，只就地刷新列表和触发器，不能重建弹窗重播弹出动画。
func TestPetFilterMultiSelectDoesNotReplayDialogEnter(t *testing.T) {
	t.Setenv("LOCALAPPDATA", t.TempDir())
	app := newNativeApp(buildInfo{Version: "0.4.0", Display: "0.4.0"}, false)
	app.settings.DataSyncNoticeShown = true
	app.pets = &nativePetExport{
		LaborNames: map[string]string{"3": "伐木", "5": "耕作"},
		Boxes:      []nativePetBox{{Index: 1, Name: "主力", Limit: 30}},
		Pets: []nativePet{
			{GUID: "1", PetID: 500517, Name: "林蓬蓬", BoxIndex: 1, BoxSlot: 1, Labor: []nativePetLabor{{LaborID: 5, LaborGrade: 75}}},
			{GUID: "2", PetID: 500137, Name: "磐甲兽", BoxIndex: 1, BoxSlot: 2, Labor: []nativePetLabor{{LaborID: 3, LaborGrade: 54}}},
		},
	}
	tt := ui.NewTester(app.view, 1260, 900)
	tt.Frame()

	app.openPetFilterModal()
	tt.Frame()
	tt.Advance(450 * time.Millisecond)
	tt.Frame()

	titleBefore, ok := tt.Find("个体筛选")
	if !ok {
		t.Fatal("filter modal did not open")
	}

	if err := tt.Click("全部工种"); err != nil {
		t.Fatalf("open labor menu: %v", err)
	}
	tt.Frame()
	tt.Advance(450 * time.Millisecond)
	tt.Frame()

	popBefore, ok := tt.Find("pet-filter-popover")
	if !ok {
		t.Fatal("pet-filter-popover did not open")
	}

	if err := tt.Click("耕作"); err != nil {
		t.Fatalf("pick 耕作: %v", err)
	}
	tt.Frame()
	tt.Advance(20 * time.Millisecond)
	tt.Frame()

	if !app.petsState.filterDraft.Values["工种"]["耕作"] {
		t.Fatal("耕作 was not selected in filterDraft")
	}
	popAfter, ok := tt.Find("pet-filter-popover")
	if !ok {
		t.Fatal("pet-filter-popover closed unexpectedly after multi-select pick")
	}
	if math.Abs(float64(popAfter.W-popBefore.W)) > 1 || math.Abs(float64(popAfter.X-popBefore.X)) > 1 {
		t.Fatalf("pet-filter-popover replayed grow animation: before=%+v after=%+v", popBefore, popAfter)
	}
	titleAfter, ok := tt.Find("个体筛选")
	if !ok || math.Abs(float64(titleAfter.X-titleBefore.X)) > 1 || math.Abs(float64(titleAfter.Y-titleBefore.Y)) > 1 {
		t.Fatalf("filter modal shifted/replayed enter animation: before=%+v after=%+v", titleBefore, titleAfter)
	}

	if err := tt.Click("清空选择"); err != nil {
		t.Fatalf("click 清空选择: %v", err)
	}
	tt.Frame()
	tt.Advance(20 * time.Millisecond)
	tt.Frame()
	if len(app.petsState.filterDraft.Values["工种"]) != 0 {
		t.Fatalf("清空选择 did not clear labor draft: %+v", app.petsState.filterDraft.Values["工种"])
	}
	if _, ok := tt.Find("全部工种"); !ok {
		t.Fatal("trigger summary did not revert to 全部工种 after 清空选择")
	}
}

// 工具栏多选菜单（如「全部派驻」）点击选项后必须立刻写入状态并刷新触发器摘要。
func TestPetToolbarMultiSelectCommitsOnClick(t *testing.T) {
	t.Setenv("LOCALAPPDATA", t.TempDir())
	app := newNativeApp(buildInfo{Version: "0.4.0", Display: "0.4.0"}, false)
	app.settings.DataSyncNoticeShown = true
	app.pets = &nativePetExport{
		Boxes: []nativePetBox{{Index: 1, Name: "主力", Limit: 30}},
		Pets: []nativePet{
			{GUID: "1", PetID: 500517, Name: "林蓬蓬", BoxIndex: 1, BoxSlot: 1, InHomeHub: true},
		},
	}
	tt := ui.NewTester(app.view, 1260, 900)
	tt.Frame()

	if err := tt.Click("全部派驻"); err != nil {
		t.Fatalf("open 全部派驻: %v", err)
	}
	tt.Frame()
	tt.Advance(450 * time.Millisecond)
	tt.Frame()

	if err := tt.Click("劳作·无业"); err != nil {
		t.Fatalf("click 劳作·无业: %v", err)
	}
	tt.Frame()
	if !app.petsState.assignments["home-idle"] {
		t.Fatalf("assignments did not select home-idle: %+v", app.petsState.assignments)
	}
	if _, ok := tt.Find("全部派驻"); ok {
		t.Fatal("trigger summary stayed 全部派驻 after selecting 劳作·无业")
	}
}
