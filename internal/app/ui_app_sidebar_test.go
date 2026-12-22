package app

import (
	"math"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// TestSidebarToggleKeepsIconsAnchoredAndInvalidatesPillGeneration 验证：
// 1. 侧边栏从展开切换到折叠时，即使外层宽度仍处于 196px 或过渡态，导航图标和底部设置图标
//    的 X 坐标始终固定在 22px（8+14），不会先右跳居中再向左滑回；
// 2. 切换侧边栏及动画窗口期内重绘会推进 sidebarToggleSeq，防止内容区 selectionPill 跨位置滞后，
//    动画结束后再重绘则保持同一世代以维持正常滑动过渡。
func TestSidebarToggleKeepsIconsAnchoredAndInvalidatesPillGeneration(t *testing.T) {
	t.Setenv("LOCALAPPDATA", t.TempDir())
	app := newNativeApp(buildInfo{}, false)
	app.settings.SidebarCollapsed = false

	tester := ui.NewTester(func() {
		app.sideBar()
	}, 400, 700)
	tester.Frame()

	iconX := func(label string) float32 {
		t.Helper()
		r, ok := tester.Find(label)
		if !ok {
			t.Fatalf("missing sidebar icon %q", label)
		}
		return r.X
	}

	expNavX := iconX("side-nav-icon-插件")
	expSetX := iconX("side-nav-icon-设置")
	if math.Abs(float64(expNavX-22)) > 0.5 || math.Abs(float64(expSetX-22)) > 0.5 {
		t.Fatalf("expanded icon X = (nav %.1f, set %.1f), want 22", expNavX, expSetX)
	}

	// 触发收起：此时弹簧动画刚起步，宽度仍接近 196px，图标必须稳在 22px 不右跳。
	app.toggleSidebar()
	if app.sidebarToggleSeq != 1 {
		t.Fatalf("sidebarToggleSeq after toggle = %d, want 1", app.sidebarToggleSeq)
	}
	tester.Frame()

	midNavX := iconX("side-nav-icon-插件")
	midSetX := iconX("side-nav-icon-设置")
	if math.Abs(float64(midNavX-expNavX)) > 0.5 || math.Abs(float64(midSetX-expSetX)) > 0.5 {
		t.Fatalf("icon jumped on collapse start: nav %.1f->%.1f, set %.1f->%.1f", expNavX, midNavX, expSetX, midSetX)
	}

	// 动画窗口期内额外触发 invalidate（如插件轮询）也应推进世代，杜绝中途滞后。
	app.invalidate()
	if app.sidebarToggleSeq != 2 {
		t.Fatalf("sidebarToggleSeq during animation invalidate = %d, want 2", app.sidebarToggleSeq)
	}

	// 动画结束后再 invalidate，世代不再变化，确保后续点击选项能正常滑动。
	app.sidebarAnimUntil = time.Now().Add(-time.Second)
	app.invalidate()
	if app.sidebarToggleSeq != 2 {
		t.Fatalf("sidebarToggleSeq after animation ended = %d, want 2", app.sidebarToggleSeq)
	}
}
