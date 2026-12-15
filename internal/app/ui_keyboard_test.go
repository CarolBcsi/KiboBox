package app

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// 标题栏齿轮、对话框 Escape、Tab 轮转都要走真实入口，不能只验证直接改信号。
func TestSettingsKeyboardAndTitleBar(t *testing.T) {
	t.Setenv("LOCALAPPDATA", t.TempDir())
	app := newNativeApp(buildInfo{Version: "0.4.0", Display: "0.4.0"}, false)
	app.loadLocalData()
	// 首次同步说明是独立弹窗，会优先处理 Escape；本用例只验证设置本身。
	app.settings.DataSyncNoticeShown = true
	tt := ui.NewTester(app.view, 1260, 900)
	tt.Frame()

	if err := tt.Click("设置"); err != nil {
		t.Fatalf("click title-bar settings: %v", err)
	}
	tt.Frame()
	if !app.settingsOpen.Peek() {
		t.Fatal("settings did not open from the title bar")
	}

	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if app.settingsOpen.Peek() {
		t.Fatal("Escape did not close settings")
	}

	if err := tt.Click("设置"); err != nil {
		t.Fatalf("reopen settings: %v", err)
	}
	tt.Frame()
	if err := tt.Focus("搜索设置"); err != nil {
		t.Fatalf("focus settings search: %v", err)
	}
	tt.Key(0, ui.KeyTab)
	tt.Frame()
	if tt.Focused("搜索设置") {
		t.Fatal("Tab did not move focus out of the settings search")
	}
}

// 触控板两指滚动最终就是 Wheel 事件，这里锁住仓库长列表能被滚轮带动。
func TestStorageWheelScrolls(t *testing.T) {
	app := newNativeApp(buildInfo{Version: "0.4.0", Display: "0.4.0"}, false)
	app.loadLocalData()
	tt := ui.NewTester(app.view, 1260, 900)
	app.setPage(nativePageStorage)
	tt.Frame()

	tt.MoveTo(ui.Point{X: 630, Y: 500})
	tt.Frame()
	before := cloneRGBA(tt.Image())
	for i := 0; i < 4; i++ {
		tt.Wheel(ui.Point{X: 630, Y: 500}, 0, 240, false, 0)
		tt.Advance(80e6)
	}
	tt.Frame()
	if sameImage(before, tt.Image()) {
		t.Fatal("wheel did not scroll the storage page")
	}
}
