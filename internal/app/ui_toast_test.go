package app

import (
	"math"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func TestToastQueueDedupEvictionAndHoverPause(t *testing.T) {
	t.Setenv("LOCALAPPDATA", t.TempDir())
	app := newNativeApp(buildInfo{Version: "0.5.3", Display: "0.5.3"}, false)

	// 1. 推入一条带 OnClick 的重要更新通知（默认 5s）
	app.pushToast(ToastItem{
		Key:      "plugin-update",
		Level:    ToastInfo,
		Title:    "发现插件新版本",
		Subtitle: "可在设置 → 插件页更新",
		OnClick:  func() {},
	})
	if len(app.toasts) != 1 || app.toasts[0].remain != 5*time.Second {
		t.Fatalf("unexpected initial toast: len=%d remain=%v", len(app.toasts), app.toasts[0].remain)
	}

	// 2. 推入一条普通单行轻提示（默认 2.5s），最新置顶
	app.pushToast(ToastItem{
		Key:   "data-refresh",
		Level: ToastSuccess,
		Title: "数据已刷新",
	})
	if len(app.toasts) != 2 {
		t.Fatalf("len(toasts) = %d, want 2", len(app.toasts))
	}
	if app.toasts[0].item.Key != "data-refresh" || app.toasts[1].item.Key != "plugin-update" {
		t.Fatalf("expected newest on top, got [%s, %s]", app.toasts[0].item.Key, app.toasts[1].item.Key)
	}

	// 3. 推进 1s 后，用相同 Key 再次触发，应原地更新文案并重置计时，数量不变
	app.stepToasts(1 * time.Second)
	app.pushToast(ToastItem{
		Key:   "data-refresh",
		Level: ToastSuccess,
		Title: "数据已再次刷新",
	})
	if len(app.toasts) != 2 {
		t.Fatalf("dedup failed: len(toasts) = %d, want 2", len(app.toasts))
	}
	if app.toasts[0].item.Title != "数据已再次刷新" || app.toasts[0].remain != 2500*time.Millisecond {
		t.Fatalf("dedup did not update in place: title=%q remain=%v", app.toasts[0].item.Title, app.toasts[0].remain)
	}

	// 4. 推入第 3 条 Error 通知：上限 2 条，应优先淘汰无 OnClick 的 data-refresh，保留带 OnClick 的 plugin-update
	app.pushToast(ToastItem{
		Key:      "pet-refresh",
		Level:    ToastError,
		Title:    "数据同步失败",
		Subtitle: "等待游戏连接",
	})
	if len(app.toasts) != 2 {
		t.Fatalf("max visible failed: len(toasts) = %d, want 2", len(app.toasts))
	}
	if app.toasts[0].item.Key != "pet-refresh" || app.toasts[1].item.Key != "plugin-update" {
		t.Fatalf("eviction should keep clickable toast, got [%s, %s]", app.toasts[0].item.Key, app.toasts[1].item.Key)
	}
	if app.toasts[0].remain != 4*time.Second {
		t.Fatalf("error toast default duration = %v, want 4s", app.toasts[0].remain)
	}

	// 5. 悬停任意一条卡片时，全栈倒计时暂停；移开后恢复并到期移除
	topID := app.toasts[0].id
	app.toastHovered[topID] = true
	before0, before1 := app.toasts[0].remain, app.toasts[1].remain
	app.stepToasts(3 * time.Second)
	if app.toasts[0].remain != before0 || app.toasts[1].remain != before1 {
		t.Fatalf("hover pause failed: got (%v, %v), want (%v, %v)", app.toasts[0].remain, app.toasts[1].remain, before0, before1)
	}
	delete(app.toastHovered, topID)
	app.stepToasts(5 * time.Second)
	if len(app.toasts) != 0 {
		t.Fatalf("expected all toasts expired after unhover, still have %d", len(app.toasts))
	}
}

func TestToastTopCenteredCompactAndClickableAction(t *testing.T) {
	t.Setenv("LOCALAPPDATA", t.TempDir())
	app := newNativeApp(buildInfo{Version: "0.5.3", Display: "0.5.3"}, false)
	app.settings.DataSyncNoticeShown = true
	app.loadLocalData()

	tt := ui.NewTester(app.view, 1280, 720)
	tt.Frame()

	clicked := false
	app.pushToast(ToastItem{
		Key:      "plugin-update",
		Level:    ToastInfo,
		Title:    "发现插件新版本",
		Subtitle: "可在设置 → 插件页更新",
		OnClick: func() {
			clicked = true
			if !app.settingsOpen.Peek() {
				app.openSettings()
			}
			app.selectSettingsPage(settingsPagePlugins, "", "")
		},
	})
	app.pushToast(ToastItem{
		Key:   "mirror-save",
		Level: ToastSuccess,
		Title: "已保存自定义镜像",
	})
	tt.Frame()
	tt.Advance(320 * time.Millisecond)
	tt.Frame()

	compactRect, ok := tt.Find("toast-mirror-save")
	if !ok {
		t.Fatal("compact toast-mirror-save not found")
	}
	updateRect, ok := tt.Find("toast-plugin-update")
	if !ok {
		t.Fatal("double-line toast-plugin-update not found")
	}
	// 单行胶囊约 36~40px 高，在最上方；双行卡片在下方
	if compactRect.H > 44 {
		t.Fatalf("compact toast height = %.1f, want <= 44", compactRect.H)
	}
	if updateRect.Y <= compactRect.Y+compactRect.H {
		t.Fatalf("expected update card below compact capsule: compact=%+v update=%+v", compactRect, updateRect)
	}
	centerX := compactRect.X + compactRect.W/2
	wantCenterX := app.sidebarWidth() + (1280-app.sidebarWidth())/2
	if math.Abs(float64(centerX-wantCenterX)) > 20 {
		t.Fatalf("toast centerX = %.1f, want centered near %.1f in content area", centerX, wantCenterX)
	}
	if !tt.HasText("发现插件新版本") || !tt.HasText("›") {
		t.Fatal("update toast missing title or chevron")
	}

	if err := tt.Click("toast-plugin-update"); err != nil {
		t.Fatalf("click toast-plugin-update: %v", err)
	}
	tt.Frame()
	if !clicked {
		t.Fatal("clicking toast-plugin-update did not trigger action")
	}
	if !app.settingsOpen.Peek() || app.settingsTab != settingsPagePlugins {
		t.Fatalf("expected settings open on plugins tab, got open=%v tab=%q", app.settingsOpen.Peek(), app.settingsTab)
	}
}
