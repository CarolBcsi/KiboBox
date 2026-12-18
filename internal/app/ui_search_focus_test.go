package app

import (
	"fmt"
	"testing"

	"github.com/egoist/mygo/ui"
)

// 根视图是整树重建的，搜索框每输入一个字都会重建。这里锁住重建后焦点仍在、
// 且第二个字能真正写进查询，避免退回“只能输第一个字”。
func TestSearchKeepsFocus(t *testing.T) {
	t.Setenv("LOCALAPPDATA", t.TempDir())
	app := newNativeApp(buildInfo{Version: "0.4.0", Display: "0.4.0"}, false)
	app.loadLocalData()
	if app.pets == nil || len(app.pets.Pets) == 0 {
		app.pets = &nativePetExport{
			Pets: []nativePet{{GUID: "1", PetID: 500611, Name: "梦华九尾"}},
		}
		app.applyPetsOptions()
	}
	tt := ui.NewTester(app.view, 1260, 900)

	cases := []struct {
		name string
		page nativePage
		ph   string
		q    func() string
	}{
		{"craft", nativePageCraft, "搜索产物或材料", func() string { return app.craft.query }},
		{"storage", nativePageStorage, "搜索库存物品", func() string { return app.storage.query }},
		{"pets", nativePagePets, "搜索种族", func() string { return app.petsState.query }},
		{"catalog", nativePageCatalog, "搜索名称、编号、工种", func() string { return app.catalogState.query }},
	}
	for _, c := range cases {
		app.setPage(c.page)
		tt.Frame()
		if err := tt.Focus(c.ph); err != nil {
			t.Fatalf("%s focus: %v", c.name, err)
		}
		tt.Type("木")
		tt.Frame()
		tt.Type("材")
		tt.Frame()
		if got := c.q(); got != "木材" {
			t.Errorf("%s query=%q, want 木材", c.name, got)
		}
		if !tt.Focused(c.ph) {
			t.Errorf("%s lost focus after typing", c.name)
		}
	}

	// 点工具条上的 chip 应当把焦点从搜索框拿走，重建时不能被 AutoFocus 抢回去。
	app.setPage(nativePageCraft)
	tt.Frame()
	if err := tt.Focus("搜索产物或材料"); err != nil {
		t.Fatalf("craft focus: %v", err)
	}
	tt.Type("木")
	tt.Frame()
	if err := tt.Click(fmt.Sprintf("全部设施 %d", len(app.crafting.Items))); err != nil {
		t.Fatalf("click facility chip: %v", err)
	}
	tt.Frame()
	if tt.Focused("搜索产物或材料") {
		t.Error("search kept focus after clicking a chip")
	}

	app.setPage(nativePagePets)
	app.openSettings()
	tt.Frame()
	if err := tt.Focus("搜索设置"); err != nil {
		t.Fatalf("settings focus: %v", err)
	}
	tt.Type("主")
	tt.Frame()
	tt.Type("题")
	tt.Frame()
	if !tt.Focused("搜索设置") {
		t.Error("settings search lost focus after typing")
	}
}

// 搜索框在文本中间删除或插入字符时，整树重建后必须保留光标位置，不能跳回末尾。
func TestSearchKeepsCaretWhenEditingMiddle(t *testing.T) {
	t.Setenv("LOCALAPPDATA", t.TempDir())
	app := newNativeApp(buildInfo{Version: "0.4.0", Display: "0.4.0"}, false)
	app.loadLocalData()
	tt := ui.NewTester(app.view, 1260, 900)

	app.setPage(nativePageCatalog)
	tt.Frame()
	ph := "搜索名称、编号、工种"
	if err := tt.Focus(ph); err != nil {
		t.Fatalf("catalog focus: %v", err)
	}
	tt.Type("*水岩卫")
	tt.Frame()

	// 把光标从末尾左移两格到「*水|岩卫」，连续 Backspace 两次应当删掉「水」和「*」，留下「岩卫」。
	tt.Key(0, ui.KeyLeft)
	tt.Key(0, ui.KeyLeft)
	tt.Frame()
	tt.Key(0, ui.KeyBackspace)
	tt.Frame()
	if got := app.catalogState.query; got != "*岩卫" {
		t.Fatalf("after 1st backspace query=%q, want *岩卫", got)
	}
	tt.Key(0, ui.KeyBackspace)
	tt.Frame()
	if got := app.catalogState.query; got != "岩卫" {
		t.Fatalf("after 2nd backspace query=%q, want 岩卫 (caret jumped to end?)", got)
	}

	// 再在当前光标位置（开头「|岩卫」）输入「小」，应当插在最前面变成「小岩卫」。
	tt.Type("小")
	tt.Frame()
	if got := app.catalogState.query; got != "小岩卫" {
		t.Fatalf("after middle insert query=%q, want 小岩卫", got)
	}
}
