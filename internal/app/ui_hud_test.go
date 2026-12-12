package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

func TestHUDSettingsCard(t *testing.T) {
	t.Setenv("LOCALAPPDATA", t.TempDir())
	digest := strings.Repeat("ef", 32)
	installFakePluginWithMods(t, digest)
	app := newNativeApp(buildInfo{}, false)
	app.settings.PetPluginPackage = digest
	app.settings.PetPluginEnabled = true
	// 开启奇波雷达时应默认开启游戏 HUD。
	off := false
	app.settings.HUDEnabled = &off
	app.setPetPluginModEnabled(digest, "kibo.hudrange", true)
	if !app.hudEnabled() {
		t.Fatal("开启奇波雷达后应自动开启游戏 HUD")
	}
	app.pluginModExpanded = map[string]bool{
		digest + "|kibo.hudrange": true,
	}
	tester := ui.NewTester(func() {
		ui.Dynamic(func() {
			_ = app.rev.Get()
			app.settingsPluginsPage()
		})
	}, 900, 900)
	tester.Frame()
	if !tester.HasText("游戏 HUD") || !tester.HasText("HUD 热键") {
		t.Fatal("奇波雷达展开区应有游戏 HUD 开关与热键设置")
	}
	if tester.HasText("插件浮窗") {
		t.Fatal("旧的插件浮窗入口不应保留")
	}
	app.setPetPluginModEnabled(digest, "kibo.hudrange", false)
	if app.hudEnabled() {
		t.Fatal("关闭奇波雷达后应自动关闭游戏 HUD")
	}
}

func TestHUDModelReadsRadarCount(t *testing.T) {
	t.Setenv("LOCALAPPDATA", t.TempDir())
	digest := strings.Repeat("ab", 32)
	installFakePluginWithMods(t, digest)
	dir, _ := petPluginPackageDir(configRoot(), digest)
	if err := os.WriteFile(filepath.Join(dir, "runtime", "enabled.ini"), []byte("[mods]\r\nkogyoku.petbridge=1\r\nkibo.hudrange=1\r\n"), 0600); err != nil {
		t.Fatal(err)
	}
	status := `{"schema":1,"pid":4242,"runtime":"ready","mods":[
		{"id":"kogyoku.petbridge","state":"active","message":""},
		{"id":"kibo.hudrange","state":"active","message":"常驻：特殊奇波 5000m（内存=25000000.0，发现=3）"}]}`
	if err := os.WriteFile(filepath.Join(dir, "runtime", "status.json"), []byte(status), 0600); err != nil {
		t.Fatal(err)
	}
	app := newNativeApp(buildInfo{}, false)
	app.settings.PetPluginPackage = digest
	app.settings.PetPluginEnabled = true
	m := app.buildHUDModel(true)
	if !m.found || !m.countKnown || m.count != 3 {
		t.Fatalf("HUD 状态 = %+v，想要发现 3 个", m)
	}
	if m.main != "已发现特殊奇波 ×3" || m.sub != "F9 开关常驻" {
		t.Fatalf("HUD 文案 = %q / %q", m.main, m.sub)
	}
}

func TestHUDIdleAndFoundView(t *testing.T) {
	app := newNativeApp(buildInfo{}, false)
	app.hud = &pluginHUD{rev: ui.NewSignal(0), morphSig: ui.NewSignal(0), model: hudModel{game: true, plugin: true, main: "雷达待机"}}
	app.hud.initSprings(app.hud.model)
	tester := ui.NewTester(app.hudView, hudCanvasW, hudCanvasH)
	tester.Frame()
	if !tester.HasText("雷达待机") {
		t.Fatal("待机态应显示雷达待机")
	}

	app.hud.model = hudModel{
		game: true, plugin: true, radar: true, found: true,
		main: "已发现特殊奇波 ×3", sub: "F9 开关常驻", count: 3, countKnown: true,
	}
	app.animateHUDTo(app.hud.model)
	app.hud.rev.Update(func(v int) int { return v + 1 })
	tester.Frame()
	if !tester.HasText("已发现特殊奇波 ×3") || !tester.HasText("F9 开关常驻") {
		t.Fatal("发现态应显示数量与 F9 提示")
	}
	if _, ok := tester.AccessNamed("拖动 HUD"); !ok {
		t.Fatal("HUD 最左侧应有拖动把手")
	}
}

func TestHUDHiddenWhenDisabled(t *testing.T) {
	app := newNativeApp(buildInfo{}, false)
	if app.hudEnabled() {
		t.Fatal("未显式开启时，游戏 HUD 应默认关闭")
	}
	app.hud = &pluginHUD{rev: ui.NewSignal(0), visible: true, watching: true}
	off := false
	app.settings.HUDEnabled = &off
	if cont := app.pollHUD(); cont {
		t.Fatal("关闭 HUD 后不应继续轮询")
	}
	if app.hud.visible || app.hud.shown || app.hud.watching {
		t.Fatal("关闭 HUD 后不应继续显示或轮询")
	}
}

func TestHUDModelDoesNotFalseReportWhenZeroOrUnknown(t *testing.T) {
	t.Setenv("LOCALAPPDATA", t.TempDir())
	digest := strings.Repeat("cd", 32)
	installFakePluginWithMods(t, digest)
	dir, _ := petPluginPackageDir(configRoot(), digest)
	if err := os.WriteFile(filepath.Join(dir, "runtime", "enabled.ini"), []byte("[mods]\r\nkogyoku.petbridge=1\r\nkibo.hudrange=1\r\n"), 0600); err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		name      string
		msg       string
		wantMain  string
		wantBadge string
	}{
		{"常驻无数量", "常驻：特殊奇波 5000m（内存=25000000.0，按 F9 回安全脉冲）", "雷达常驻中", "探查中"},
		{"常驻发现0", "常驻：特殊奇波 5000m（内存=25000000.0，发现=0）", "雷达常驻中", "未发现特殊奇波"},
		{"脉冲无数量", "脉冲扫描中：3.5s 后还原 1225（内存=25000000.0）", "脉冲扫描中 · 剩余 3.5s", "探查中"},
		{"脉冲发现0", "脉冲扫描中：3.5s 后还原 1225（发现=0）", "脉冲扫描中 · 剩余 3.5s", "未发现特殊奇波"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			status := `{"schema":1,"pid":4242,"runtime":"ready","mods":[{"id":"kibo.hudrange","state":"active","message":"` + tc.msg + `"}]}`
			if err := os.WriteFile(filepath.Join(dir, "runtime", "status.json"), []byte(status), 0600); err != nil {
				t.Fatal(err)
			}
			app := newNativeApp(buildInfo{}, false)
			app.settings.PetPluginPackage = digest
			app.settings.PetPluginEnabled = true
			m := app.buildHUDModel(true)
			if m.found {
				t.Fatalf("未发现特殊奇波时不应标记 found=true：%#v", m)
			}
			if m.main != tc.wantMain || m.badge != tc.wantBadge {
				t.Fatalf("HUD = (%q, %q)，想要 (%q, %q)", m.main, m.badge, tc.wantMain, tc.wantBadge)
			}
		})
	}
	// 带目标类型、相对方位与距离时应展示在副标题中。
	targetStatus := `{"schema":1,"pid":4242,"runtime":"ready","mods":[{"id":"kibo.hudrange","state":"active","message":"待机：已还原 1225（内存=1225.0，按 V 扫 5 秒 / F9 常驻）（发现=1，目标=星彩 · 左前 769m）"}]}`
	if err := os.WriteFile(filepath.Join(dir, "runtime", "status.json"), []byte(targetStatus), 0600); err != nil {
		t.Fatal(err)
	}
	app := newNativeApp(buildInfo{}, false)
	app.settings.PetPluginPackage = digest
	app.settings.PetPluginEnabled = true
	m := app.buildHUDModel(true)
	if !m.found || m.main != "已发现特殊奇波 ×1" || m.sub != "星彩 · 左前 769m · F9 开关常驻" {
		t.Fatalf("带目标方位时 HUD 展示异常：%#v", m)
	}
}

func TestHUDGlassPaletteFollowsTheme(t *testing.T) {
	lightIdle := hudPaletteFor(false, false)
	darkIdle := hudPaletteFor(true, false)
	if lightIdle.tint == darkIdle.tint || lightIdle.mainText == darkIdle.mainText {
		t.Fatal("浅色与深色主题的毛玻璃底色和字色应区分")
	}
	darkFound := hudPaletteFor(true, true)
	if darkFound.border == darkIdle.border {
		t.Fatal("发现态应使用独立的强调描边色")
	}
}

func TestHUDInputRegionOnlyCoversDragHandle(t *testing.T) {
	left := int(hudPillLeft(hudIdleW))
	idle := hudDragInputRect(left, hudIdleH)
	if idle.X != left || idle.Y != 0 || idle.Width != hudDragHitW || idle.Height != hudIdleH {
		t.Fatalf("待机态输入区域 = %+v", idle)
	}
	if idle.Width >= hudCanvasW/4 {
		t.Fatalf("输入区域过宽（%d / %d），会遮挡游戏操作", idle.Width, hudCanvasW)
	}
}

func TestHUDPositionClampsToVisibleDisplay(t *testing.T) {
	primary := mygo.Rectangle{X: 0, Y: 0, Width: 1920, Height: 1040}
	secondary := mygo.Rectangle{X: 1920, Y: 0, Width: 1920, Height: 1040}

	// 仍在副屏内：保持在副屏且右边界夹紧。
	x, y := clampHUDPosition(3600, 100, hudCanvasW, hudCanvasH, []mygo.Rectangle{primary, secondary}, primary)
	if x != 3840-hudCanvasW || y != 100 {
		t.Fatalf("副屏右边界夹紧 = (%d, %d)，想要 (%d, 100)", x, y, 3840-hudCanvasW)
	}

	// 拔掉副屏后原坐标掉出屏幕外：自动拉回主屏可见区域内。
	x, y = clampHUDPosition(2500, 200, hudCanvasW, hudCanvasH, []mygo.Rectangle{primary}, primary)
	if x != 1920-hudCanvasW || y != 200 {
		t.Fatalf("拔副屏回退 = (%d, %d)，想要 (%d, 200)", x, y, 1920-hudCanvasW)
	}

	// 负坐标跑出左上角：拉回 (0, 0)。
	x, y = clampHUDPosition(-400, -100, hudCanvasW, hudCanvasH, []mygo.Rectangle{primary}, primary)
	if x != 0 || y != 0 {
		t.Fatalf("负坐标夹紧 = (%d, %d)，想要 (0, 0)", x, y)
	}
}

func TestHUDSpringOvershootsAndSettles(t *testing.T) {
	sp := hudSpring{pos: hudIdleW, target: hudScanW, stiffness: 320, damping: 18}
	maxPos := sp.pos
	settled := false
	for i := 0; i < 180; i++ {
		moving := sp.step(1.0 / 60.0)
		if sp.pos > maxPos {
			maxPos = sp.pos
		}
		if !moving {
			settled = true
			break
		}
	}
	if maxPos <= hudScanW+4 {
		t.Fatalf("欠阻尼灵动岛弹簧应产生明显 Q 弹过冲，maxPos=%.1f target=%d", maxPos, hudScanW)
	}
	if !settled || sp.pos != hudScanW {
		t.Fatalf("弹簧最终应落定在目标值，settled=%v pos=%.2f", settled, sp.pos)
	}
}

func TestHUDResetPositionClearsSavedCoords(t *testing.T) {
	t.Setenv("LOCALAPPDATA", t.TempDir())
	app := newNativeApp(buildInfo{}, false)
	x, y := 120, 240
	app.settings.HUDX = &x
	app.settings.HUDY = &y
	app.resetHUDPosition()
	if app.settings.HUDX != nil || app.settings.HUDY != nil {
		t.Fatalf("重置后不应保留自定义坐标：HUDX=%v HUDY=%v", app.settings.HUDX, app.settings.HUDY)
	}
}

func TestShutdownDisablesAllPluginModsAndRestoresOnNextLaunch(t *testing.T) {
	t.Setenv("LOCALAPPDATA", t.TempDir())
	digest := strings.Repeat("ef", 32)
	installFakePluginWithMods(t, digest)
	dir, _ := petPluginPackageDir(configRoot(), digest)
	iniPath := filepath.Join(dir, "runtime", "enabled.ini")
	original := "[mods]\r\nkogyoku.petbridge=1\r\nkibo.hudrange=0\r\n; comment\r\n"
	if err := os.WriteFile(iniPath, []byte(original), 0600); err != nil {
		t.Fatal(err)
	}
	app := newNativeApp(buildInfo{}, false)
	app.settings.PetPluginPackage = digest
	app.settings.PetPluginEnabled = true
	app.hud = &pluginHUD{rev: ui.NewSignal(0), visible: true, watching: true}

	// 退出时全部被动置 0，连续调用两次也不应把备份覆盖成全 0。
	app.shutdownHUDAndPlugins()
	app.shutdownHUDAndPlugins()

	if app.hud.visible || app.hud.watching {
		t.Fatal("退出时应停止 HUD 轮询并隐藏 HUD")
	}
	raw, err := os.ReadFile(iniPath)
	if err != nil {
		t.Fatal(err)
	}
	text := string(raw)
	if !strings.Contains(text, "kogyoku.petbridge=0") || !strings.Contains(text, "kibo.hudrange=0") {
		t.Fatalf("退出时应把所有模组置为 0，实际：\n%s", text)
	}
	if !strings.Contains(text, "; comment") {
		t.Fatalf("应保留原有注释，实际：\n%s", text)
	}

	// 下次启动时按用户上次配置恢复（petbridge=1，hudrange=0），并清理备份文件。
	app.restorePetPluginModsOnLaunch()
	restored, err := os.ReadFile(iniPath)
	if err != nil {
		t.Fatal(err)
	}
	if string(restored) != original {
		t.Fatalf("重启后未按上次用户配置恢复：\n实际：%q\n想要：%q", string(restored), original)
	}
	if _, err := os.Stat(filepath.Join(dir, "runtime", petSavedEnabledModsName)); !os.IsNotExist(err) {
		t.Fatalf("恢复后应删除临时备份文件，err=%v", err)
	}
}
