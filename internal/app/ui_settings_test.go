package app

import (
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func TestUpdateModalCloseButtonClosesDialog(t *testing.T) {
	app := newNativeApp(buildInfo{Version: "0.4.0", Display: "0.4.0"}, false)
	app.updateOpen.Set(true)
	tt := ui.NewTester(func() {
		ui.Dynamic(func() {
			_ = app.rev.Get()
			app.updateModal()
		})
	}, 900, 700)
	tt.Frame()
	if err := tt.Click("关闭弹窗"); err != nil {
		t.Fatalf("click update close: %v", err)
	}
	tt.Frame()
	if app.updateOpen.Get() {
		t.Fatal("update dialog stayed open after close")
	}
}

func TestUpdateHintForStates(t *testing.T) {
	app := newNativeApp(buildInfo{Version: "0.4.0", Display: "0.4.0"}, false)
	cases := []struct {
		status UpdateStatus
		want   string
	}{
		{UpdateStatus{State: "checking"}, "正在检查 GitHub Releases…"},
		{UpdateStatus{State: "downloading", Downloaded: 1 << 20, Total: 4 << 20}, "发现新版本，正在静默下载（25% · 1.0 MB / 4.0 MB）"},
		{UpdateStatus{State: "downloading"}, "发现新版本，正在静默下载…"},
		{UpdateStatus{State: "ready"}, "新版本已下载完成，下次启动时将自动更新。"},
		{UpdateStatus{State: "up_to_date"}, "当前已是最新版本。"},
		{UpdateStatus{State: "applied"}, "新版本已替换就位，请手动关闭并重新打开小玉工具箱。"},
		{UpdateStatus{State: "error", Error: "boom"}, "检查更新未完成。"},
	}
	for _, tc := range cases {
		if got := app.updateHintFor(tc.status); got != tc.want {
			t.Errorf("%s hint = %q, want %q", tc.status.State, got, tc.want)
		}
	}
	if got := app.settingsUpdateHint(); got != "" {
		t.Fatalf("idle settings hint = %q, want empty", got)
	}
	app.updateStatus = UpdateStatus{State: "ready"}
	if got := app.settingsUpdateHint(); got != "新版本已下载完成，下次启动将自动更新。" {
		t.Fatalf("ready settings hint = %q", got)
	}
	app.updateStatus = UpdateStatus{State: "downloading"}
	if got := app.settingsUpdateHint(); got != "正在后台下载新版本…" {
		t.Fatalf("downloading settings hint = %q", got)
	}
	app.updateStatus = UpdateStatus{State: "applied"}
	if got := app.settingsUpdateHint(); got != "新版本已就位，请关闭并重新打开程序。" {
		t.Fatalf("applied settings hint = %q", got)
	}
}

func TestUpdateProgressMatchesMain(t *testing.T) {
	cases := []struct {
		status UpdateStatus
		want   int
	}{
		{UpdateStatus{}, 0},
		{UpdateStatus{Downloaded: 1, Total: 3}, 33},
		{UpdateStatus{Downloaded: 2, Total: 3}, 67},
		{UpdateStatus{Downloaded: 99, Total: 100}, 99},
		{UpdateStatus{Downloaded: 120, Total: 100}, 100},
	}
	for _, tc := range cases {
		if got := updateProgressPercent(tc.status); got != tc.want {
			t.Errorf("progress(%+v) = %d, want %d", tc.status, got, tc.want)
		}
	}
	if got := updateRecheckDisabled(UpdateStatus{State: "downloading"}); !got {
		t.Fatal("downloading should disable recheck")
	}
	if got := updateRecheckDisabled(UpdateStatus{State: "ready"}); got {
		t.Fatal("ready should keep recheck enabled")
	}
}

func TestUpdateModalLongNotesFitsViewport(t *testing.T) {
	app := newNativeApp(buildInfo{Version: "0.4.0", Display: "0.4.0"}, false)
	app.updateStatus = UpdateStatus{
		State: "downloading", CurrentDisplay: "0.4.21", LatestLabel: "0.4.22",
		Downloaded: 10 << 20, Total: 20 << 20,
		Notes: strings.Repeat("- 修复一个很长很长的更新说明，确认弹窗不会被内容顶出视口。\n", 40),
	}
	app.updateHint = app.updateHintFor(app.updateStatus)
	app.updateOpen.Set(true)
	tt := ui.NewTester(func() {
		ui.Dynamic(func() {
			_ = app.rev.Get()
			app.updateModal()
		})
	}, 900, 700)
	tt.Frame()
	panel, ok := tt.Find("update-panel")
	if !ok {
		t.Fatal("update panel not rendered")
	}
	if panel.Y < 0 || panel.Y+panel.H > 700 {
		t.Fatalf("update panel out of viewport: y=%.1f h=%.1f", panel.Y, panel.H)
	}
	if _, ok := tt.Find("发现新版本，正在静默下载（50% · 10.0 MB / 20.0 MB）"); !ok {
		t.Fatal("downloading status text missing")
	}
}

func TestUnifiedSettingsSearchAndReleaseDraft(t *testing.T) {
	t.Setenv("LOCALAPPDATA", t.TempDir())
	app := newNativeApp(buildInfo{}, false)
	app.settings.DataSyncNoticeShown = true
	app.pets = &nativePetExport{Boxes: []nativePetBox{{Index: 1, Name: "主力", Limit: 30}}}
	tt := ui.NewTester(app.view, 1260, 900)
	tt.Frame()
	click := func(label string) {
		t.Helper()
		if err := tt.Click(label); err != nil {
			t.Fatalf("click %q: %v", label, err)
		}
		tt.Advance(450 * time.Millisecond)
		tt.Frame()
	}
	find := func(label string, want bool) {
		t.Helper()
		if _, ok := tt.Find(label); ok != want {
			t.Fatalf("visible %q = %v, want %v", label, ok, want)
		}
	}

	click("设置")
	if err := tt.Focus("搜索设置"); err != nil {
		t.Fatal(err)
	}
	tt.Type("空格")
	tt.Frame()
	find("定位 跳过空白位", true)
	click("定位 跳过空白位")
	if app.settingsTab != settingsPagePets || app.settingsSpotlight != "跳过空白位" {
		t.Fatalf("search did not open the card setting: %q / %q", app.settingsTab, app.settingsSpotlight)
	}
	click("切换跳过空白位")
	if loadReleaseConfig().ShowEmptyPetSlots {
		t.Fatal("display setting was not saved immediately")
	}
	find("保存规则", false)
	click("放生助手")
	find("保存规则", false)
	click("选项开关")
	find("保存规则", true)
	if app.releaseConfig.ProtectStarters == app.petsOptions.config.ProtectStarters {
		t.Fatal("rule edit was applied before saving")
	}
	click("取消修改")
	find("保存规则", false)
	click("选项开关")
	click("保存规则")
	saved := loadReleaseConfig()
	if saved.ProtectStarters || saved.ShowEmptyPetSlots || !app.settingsOpen.Peek() {
		t.Fatal("saving release rules did not preserve display preference or settings window")
	}

	click("关闭弹窗")
	find("仓库设置", false)
	find("仓库选项", false)
	click("设置")
	click("设置分类 我的奇波")
	if app.settingsTab != settingsPagePets || !app.settingsOpen.Peek() {
		t.Fatal("the title-bar settings did not open the warehouse preferences")
	}
	find("跳过空白位", true)
}

func TestSettingsIconPixelToggle(t *testing.T) {
	t.Setenv("LOCALAPPDATA", t.TempDir())
	app := newNativeApp(buildInfo{}, false)
	app.settings.DataSyncNoticeShown = true
	tt := ui.NewTester(app.view, 1260, 900)
	tt.Frame()

	if err := tt.Click("设置"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(450 * time.Millisecond)
	tt.Frame()
	if err := tt.Click("设置分类 外观"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()

	// 连续快速点击青华幼狐 5 次：启用像素小狐狸
	for i := 0; i < 5; i++ {
		if err := tt.Click("青华幼狐"); err != nil {
			t.Fatalf("click 青华幼狐 #%d: %v", i+1, err)
		}
		tt.Frame()
	}

	if !app.settings.IconPixel {
		t.Fatal("5 rapid clicks on 青华幼狐 did not enable IconPixel")
	}
	if app.toastText != "您已启用像素小狐狸" {
		t.Fatalf("toast = %q, want 您已启用像素小狐狸", app.toastText)
	}
	if got := app.currentIconPath(); got != "data/art-pixel/500609.webp" {
		t.Fatalf("pixel icon path = %q, want data/art-pixel/500609.webp", got)
	}

	// 再次连续点击 5 次：切回高清小狐狸
	for i := 0; i < 5; i++ {
		if err := tt.Click("青华幼狐"); err != nil {
			t.Fatalf("click 青华幼狐 second round #%d: %v", i+1, err)
		}
		tt.Frame()
	}

	if app.settings.IconPixel {
		t.Fatal("second 5 rapid clicks did not disable IconPixel")
	}
	if app.toastText != "您已启用高清小狐狸" {
		t.Fatalf("toast = %q, want 您已启用高清小狐狸", app.toastText)
	}
	if got := app.currentIconPath(); got != "data/art/500609.webp" {
		t.Fatalf("hd icon path = %q, want data/art/500609.webp", got)
	}
}

func TestSettingsAboutShowsUpdateProgressBar(t *testing.T) {
	t.Setenv("LOCALAPPDATA", t.TempDir())
	app := newNativeApp(buildInfo{Version: "0.4.50", Display: "0.4.50 · 20261208"}, false)
	app.settingsTab = settingsPageAbout
	app.settingsOpen.Set(true)
	app.updateStatus = UpdateStatus{
		State:       "downloading",
		LatestLabel: "0.5.0 · 20261208",
		Downloaded:  25 * 1024 * 1024,
		Total:       100 * 1024 * 1024,
	}

	tt := ui.NewTester(app.view, 1260, 900)
	tt.Frame()

	if _, ok := tt.Find("update-progress-bar"); !ok {
		t.Fatal("missing update progress bar during silent download")
	}
	if _, ok := tt.Find("正在后台下载 0.5.0 · 20261208"); !ok {
		t.Fatal("missing downloading label in settings about page")
	}
	if _, ok := tt.Find("查看详情"); !ok {
		t.Fatal("missing detail action button during download")
	}

	app.updateStatus.State = "ready"
	app.updateStatus.Downloaded = app.updateStatus.Total
	app.invalidate()
	tt.Frame()

	if _, ok := tt.Find("update-progress-bar"); !ok {
		t.Fatal("missing full progress bar when update is ready")
	}
	if _, ok := tt.Find("查看更新"); !ok {
		t.Fatal("missing view update action button when ready")
	}
}

func TestSettingsDefaultTabIsPetsAndDataTabRemoved(t *testing.T) {
	t.Setenv("LOCALAPPDATA", t.TempDir())
	if len(settingsTabs) == 0 || settingsTabs[0].key != settingsPagePets {
		t.Fatalf("first settings tab = %+v, want %q", settingsTabs, settingsPagePets)
	}
	for _, tab := range settingsTabs {
		if tab.label == "数据与同步" || tab.key == "data" {
			t.Fatalf("unexpected legacy data tab remaining: %+v", tab)
		}
	}
	app := newNativeApp(buildInfo{Version: "0.5.3", Display: "0.5.3"}, false)
	app.openSettings()
	if app.settingsTab != settingsPagePets {
		t.Fatalf("default settingsTab = %q, want %q", app.settingsTab, settingsPagePets)
	}
}

func TestDataSyncNoticeShowsOnceAndJumpsToPlugins(t *testing.T) {
	t.Setenv("LOCALAPPDATA", t.TempDir())
	app := newNativeApp(buildInfo{Version: "0.5.3", Display: "0.5.3"}, false)
	if app.dataSyncNoticeOpen.Get() {
		t.Fatal("data sync notice should not open before opening settings")
	}
	app.openSettings()
	if !app.dataSyncNoticeOpen.Get() {
		t.Fatal("expected data sync notice to open on first settings open")
	}
	if !app.settings.DataSyncNoticeShown {
		t.Fatal("expected DataSyncNoticeShown to be marked true")
	}

	tt := ui.NewTester(func() {
		ui.Dynamic(func() {
			_ = app.rev.Get()
			app.dataSyncNoticeModal()
		})
	}, 900, 700)
	tt.Frame()
	if _, ok := tt.Find("data-sync-notice-panel"); !ok {
		t.Fatal("data sync notice panel did not render")
	}
	if err := tt.Click("前往插件设置"); err != nil {
		t.Fatalf("click 前往插件设置: %v", err)
	}
	tt.Frame()
	if app.dataSyncNoticeOpen.Get() {
		t.Fatal("data sync notice stayed open after clicking 前往插件设置")
	}
	if !app.settingsOpen.Get() || app.settingsTab != settingsPagePlugins {
		t.Fatalf("settingsOpen=%t tab=%q, want open on %q", app.settingsOpen.Get(), app.settingsTab, settingsPagePlugins)
	}

	// Second launch loads saved settings and should not show the notice again when opening settings.
	loaded, err := (SettingsService{}).Load()
	if err != nil {
		t.Fatalf("load saved settings: %v", err)
	}
	app2 := newNativeApp(buildInfo{Version: "0.5.3", Display: "0.5.3"}, false)
	app2.settings = loaded
	app2.openSettings()
	if app2.dataSyncNoticeOpen.Get() {
		t.Fatal("data sync notice should only pop up once")
	}
}
