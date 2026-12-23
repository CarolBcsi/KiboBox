package app

import (
	"image"
	"image/color"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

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

func writeHUDFakeMod(t *testing.T, dir, id, name string) {
	t.Helper()
	modDir := filepath.Join(dir, "runtime", "mods", id)
	if err := os.MkdirAll(modDir, 0o700); err != nil {
		t.Fatal(err)
	}
	content := "[mod]\nid=" + id + "\nname=" + name + "\nenabled=true\n"
	if err := os.WriteFile(filepath.Join(modDir, "mod.ini"), []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

func writeHUDStatus(t *testing.T, dir, status string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, "runtime", "status.json"), []byte(status), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestHUDSettingsModeSelector(t *testing.T) {
	t.Setenv("LOCALAPPDATA", t.TempDir())
	digest := strings.Repeat("ef", 32)
	installFakePluginWithMods(t, digest)
	app := newNativeApp(buildInfo{}, false)
	app.settings.PetPluginPackage = digest
	app.settings.PetPluginEnabled = true
	app.setPetPluginModEnabled(digest, "kibo.hudrange", true)
	if app.hudMode() != hudModeRadar {
		t.Fatalf("默认 HUD 模式应为雷达，实际 %q", app.hudMode())
	}
	app.pluginModExpanded = map[string]bool{digest + "|kibo.hudrange": true}
	tester := ui.NewTester(func() {
		ui.Dynamic(func() {
			_ = app.rev.Get()
			app.settingsPluginsPage()
		})
	}, 960, 1300)
	tester.Frame()
	if !tester.HasText("通用配置") {
		t.Fatal("HUD 设置卡片应有「通用配置」标题")
	}
	if !tester.HasText("显示内容") || !tester.HasText("模组消息") || !tester.HasText("自动") {
		t.Fatal("HUD 设置应展示显示内容三档选择")
	}
	if err := tester.Click("模组消息"); err != nil {
		t.Fatalf("点击模组消息失败：%v", err)
	}
	if app.hudMode() != hudModeMessages {
		t.Fatalf("点击后模式应为 messages，实际 %q", app.hudMode())
	}
	loaded, err := (SettingsService{}).Load()
	if err != nil {
		t.Fatal(err)
	}
	if loaded.HUDMode != hudModeMessages {
		t.Fatalf("模式未持久化：%q", loaded.HUDMode)
	}
	// 模组消息模式下关闭雷达不应连带关闭 HUD。
	app.setPetPluginModEnabled(digest, "kibo.hudrange", false)
	if !app.hudEnabled() {
		t.Fatal("模组消息模式关闭雷达后应保留 HUD 开关")
	}
	if err := tester.Click("自动"); err != nil {
		t.Fatalf("点击自动失败：%v", err)
	}
	if app.hudMode() != hudModeAuto {
		t.Fatalf("点击后模式应为 auto，实际 %q", app.hudMode())
	}
	tester.Advance(400 * time.Millisecond)
	tester.Frame()
	if err := tester.Click("雷达"); err != nil {
		t.Fatalf("点击雷达失败：%v", err)
	}
	if app.hudMode() != hudModeRadar {
		t.Fatalf("点击后模式应为 radar，实际 %q", app.hudMode())
	}
	if normalizeHUDMode("bogus") != hudModeRadar {
		t.Fatal("非法模式应回落到雷达")
	}
}

func TestHUDMessageModelParsesAndFilters(t *testing.T) {
	t.Setenv("LOCALAPPDATA", t.TempDir())
	digest := strings.Repeat("a1", 32)
	installFakePluginWithMods(t, digest)
	dir, _ := petPluginPackageDir(configRoot(), digest)
	writeHUDFakeMod(t, dir, "world.collectibles", "大世界探索助手")
	writeHUDFakeMod(t, dir, "qibo.farm", "奇波屠村")
	writeHUDFakeMod(t, dir, "kibo.disabled", "未启用模组")
	enabled := "[mods]\r\nkogyoku.petbridge=1\r\nkibo.hudrange=1\r\nworld.collectibles=1\r\nqibo.farm=1\r\nkibo.disabled=0\r\n"
	if err := os.WriteFile(filepath.Join(dir, "runtime", "enabled.ini"), []byte(enabled), 0o600); err != nil {
		t.Fatal(err)
	}
	status := `{"schema":1,"pid":4242,"runtime":"ready","mods":[
		{"id":"kogyoku.petbridge","state":"active","message":"内部消息不应展示"},
		{"id":"kibo.hudrange","state":"active","message":"常驻：特殊奇波 5000m（内存=25000000.0，发现=2）"},
		{"id":"world.collectibles","state":"active","message":"一键奇波已停止 · 已击杀 36218 · 已抓捕 0\r\n【迅狼】（闪光）未星结（已保留）\r\n\r\n  【加多利】（闪光+星彩）星结中  \r\n【小浮蝶】（异色）星结中\r\n【拉加野猪】（异色）星结中\r\n第六行\r\n第七行应被截断"},
		{"id":"qibo.farm","state":"idle","message":"待命 · 未勾选奇波"},
		{"id":"kibo.disabled","state":"active","message":"已关闭模组的消息不应展示"}
	]}`
	writeHUDStatus(t, dir, status)
	app := newNativeApp(buildInfo{}, false)
	app.settings.PetPluginPackage = digest
	app.settings.PetPluginEnabled = true
	app.settings.HUDMode = hudModeMessages
	m := app.buildHUDModel(true)
	if m.kind != hudKindMessages {
		t.Fatalf("消息模式 kind=%v", m.kind)
	}
	want := []string{
		"一键奇波已停止 · 已击杀 36218 · 已抓捕 0",
		"【迅狼】（闪光）未星结（已保留）",
		"【加多利】（闪光+星彩）星结中",
		"【小浮蝶】（异色）星结中",
		"【拉加野猪】（异色）星结中",
		"第六行",
	}
	if len(m.lines) != len(want) {
		t.Fatalf("消息行数=%d，内容=%q", len(m.lines), m.lines)
	}
	for i := range want {
		if m.lines[i] != want[i] {
			t.Fatalf("第 %d 行=%q，想要 %q", i, m.lines[i], want[i])
		}
	}
	if m.main != want[0] {
		t.Fatalf("main=%q", m.main)
	}

	// 另一个模组的消息发生变化后，应切到最新变化的那条消息。
	changed := `{"schema":1,"pid":4242,"runtime":"ready","mods":[
		{"id":"world.collectibles","state":"active","message":"一键奇波已停止 · 已击杀 36218 · 已抓捕 0\r\n【迅狼】（闪光）未星结（已保留）\r\n\r\n  【加多利】（闪光+星彩）星结中  \r\n【小浮蝶】（异色）星结中\r\n【拉加野猪】（异色）星结中\r\n第六行\r\n第七行应被截断"},
		{"id":"qibo.farm","state":"active","message":"自动屠村运行中 · 已击杀 10"}
	]}`
	writeHUDStatus(t, dir, changed)
	m = app.buildHUDModel(true)
	if len(m.lines) != 1 || m.lines[0] != "自动屠村运行中 · 已击杀 10" {
		t.Fatalf("最新变化的消息应优先展示，实际 %q", m.lines)
	}

	// 状态文件过期后不再展示旧消息。
	old := time.Now().Add(-time.Minute)
	if err := os.Chtimes(filepath.Join(dir, "runtime", "status.json"), old, old); err != nil {
		t.Fatal(err)
	}
	m = app.buildHUDModel(true)
	if len(m.lines) != 0 || m.main != "暂无模组消息" {
		t.Fatalf("过期状态不应展示旧消息：%+v", m)
	}

	long := hudMessageLines(strings.Repeat("长", hudMsgMaxLineLen+20))
	if len(long) != 1 || len([]rune(long[0])) != hudMsgMaxLineLen || !strings.HasSuffix(long[0], "…") {
		t.Fatalf("超长单行截断异常：%q", long)
	}
}

func TestHUDAutoModePriority(t *testing.T) {
	t.Setenv("LOCALAPPDATA", t.TempDir())
	digest := strings.Repeat("a2", 32)
	installFakePluginWithMods(t, digest)
	dir, _ := petPluginPackageDir(configRoot(), digest)
	writeHUDFakeMod(t, dir, "world.collectibles", "大世界探索助手")
	enabled := "[mods]\r\nkogyoku.petbridge=1\r\nkibo.hudrange=1\r\nworld.collectibles=1\r\n"
	if err := os.WriteFile(filepath.Join(dir, "runtime", "enabled.ini"), []byte(enabled), 0o600); err != nil {
		t.Fatal(err)
	}
	app := newNativeApp(buildInfo{}, false)
	app.settings.PetPluginPackage = digest
	app.settings.PetPluginEnabled = true
	app.settings.HUDMode = hudModeAuto

	writeStatus := func(radarMsg string) {
		status := `{"schema":1,"pid":4242,"runtime":"ready","mods":[
			{"id":"kibo.hudrange","state":"active","message":"` + radarMsg + `"},
			{"id":"world.collectibles","state":"active","message":"一键奇波已停止 · 已击杀 10 · 已抓捕 0\r\n【小浮蝶】（异色）星结中"}
		]}`
		writeHUDStatus(t, dir, status)
	}

	// 雷达空闲时让位给模组消息。
	writeStatus("待机：已还原 1225（内存=1225.0，按 V 扫 5 秒 / F9 常驻）")
	m := app.buildHUDModel(true)
	if m.kind != hudKindMessages || len(m.lines) != 2 {
		t.Fatalf("自动模式雷达空闲时应显示模组消息：%+v", m)
	}
	// 雷达发现特殊奇波时雷达优先。
	writeStatus("常驻：特殊奇波 5000m（内存=25000000.0，发现=2）")
	m = app.buildHUDModel(true)
	if m.kind != hudKindRadar || !m.found || m.main != "已发现特殊奇波 ×2" {
		t.Fatalf("自动模式雷达发现时应优先显示雷达：%+v", m)
	}
	// 雷达脉冲扫描时雷达优先。
	writeStatus("脉冲扫描中：3.5s 后还原 1225（发现=0）")
	m = app.buildHUDModel(true)
	if m.kind != hudKindRadar || !m.pulsing || m.main != "脉冲扫描中 · 剩余 3.5s" {
		t.Fatalf("自动模式雷达扫描时应优先显示雷达：%+v", m)
	}
	// 模组消息模式不受雷达状态影响。
	app.settings.HUDMode = hudModeMessages
	writeStatus("常驻：特殊奇波 5000m（内存=25000000.0，发现=2）")
	m = app.buildHUDModel(true)
	if m.kind != hudKindMessages {
		t.Fatalf("模组消息模式不应被雷达抢占：%+v", m)
	}
}

func TestHUDMessageViewGeometryAndRender(t *testing.T) {
	lines := []string{
		"一键奇波已停止 · 已击杀 36218 · 已抓捕 0",
		"【迅狼】（闪光）未星结（已保留）",
		"【加多利】（闪光+星彩）星结中",
		"【小浮蝶】（异色）星结中",
	}
	m := hudModel{kind: hudKindMessages, game: true, plugin: true, main: lines[0], lines: lines}
	w, h, _ := hudTargetGeometry(m)
	wantH := float64(hudMsgPadY*2 + hudMsgTitleH + (len(lines)-1)*hudMsgLineH)
	if w != hudMsgW || h != wantH || h > hudCanvasH {
		t.Fatalf("消息卡片尺寸=(%v,%v)，想要 (%v,%v) 且不超过画布 %d", w, h, hudMsgW, wantH, hudCanvasH)
	}
	if iw, ih, _ := hudTargetGeometry(hudModel{kind: hudKindMessages, main: "暂无模组消息"}); iw != hudIdleW || ih != hudIdleH {
		t.Fatalf("无消息时应回落紧凑胶囊：(%v,%v)", iw, ih)
	}

	app := newNativeApp(buildInfo{}, false)
	app.hud = &pluginHUD{rev: ui.NewSignal(0), morphSig: ui.NewSignal(0), model: m}
	app.hud.initSprings(m)
	tester := ui.NewTester(app.hudView, hudCanvasW, hudCanvasH)
	tester.Frame()
	for _, line := range lines {
		if !tester.HasText(line) {
			t.Fatalf("消息卡片缺少文本：%s", line)
		}
	}
	if _, ok := tester.AccessNamed("拖动 HUD"); !ok {
		t.Fatal("消息卡片最左侧应保留拖动把手")
	}
	left := int(hudPillLeft(w))
	rect := hudDragInputRect(left, int(h))
	if rect.Width != hudDragHitW || rect.Height != int(h) {
		t.Fatalf("消息卡片输入区域异常：%+v", rect)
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
	if idle.X != left || idle.Y != hudPillTop || idle.Width != hudDragHitW || idle.Height != hudIdleH {
		t.Fatalf("待机态输入区域 = %+v", idle)
	}
	if idle.Width >= hudCanvasW/4 {
		t.Fatalf("输入区域过宽（%d / %d），会遮挡游戏操作", idle.Width, hudCanvasW)
	}
}

func TestHUDBackdropLumaHysteresis(t *testing.T) {
	darkImg := image.NewRGBA(image.Rect(0, 0, hudCanvasW, hudCanvasH))
	for i := 0; i < len(darkImg.Pix); i += 4 {
		darkImg.Pix[i], darkImg.Pix[i+1], darkImg.Pix[i+2], darkImg.Pix[i+3] = 24, 28, 36, 255
	}
	luma, ok := sampleHUDBackdropLuma(darkImg, hudPillLeft(hudIdleW), hudPillTop, hudIdleW, hudIdleH, hudCanvasW, hudCanvasH)
	if !ok || luma >= 0.2 {
		t.Fatalf("暗背景采样异常：luma=%.3f ok=%v", luma, ok)
	}
	h := &pluginHUD{}
	h.updateBackdropLuma(luma)
	if !h.backdropLumaInit || !h.adaptiveDark {
		t.Fatalf("暗背景首次采样应进入暗玻璃：%+v", h)
	}
	// 略高于中值的灰色不应因轻微波动立刻跳切（迟滞保护）。
	h.updateBackdropLuma(0.58)
	if !h.adaptiveDark {
		t.Fatal("迟滞区间内不应闪烁切到浅玻璃")
	}
	// 持续高亮度画面应平滑切到浅玻璃。
	brightImg := image.NewRGBA(image.Rect(0, 0, hudCanvasW, hudCanvasH))
	c := color.RGBA{R: 235, G: 240, B: 248, A: 255}
	for y := 0; y < hudCanvasH; y++ {
		for x := 0; x < hudCanvasW; x++ {
			brightImg.SetRGBA(x, y, c)
		}
	}
	brightLuma, ok := sampleHUDBackdropLuma(brightImg, hudPillLeft(hudIdleW), hudPillTop, hudIdleW, hudIdleH, hudCanvasW, hudCanvasH)
	if !ok || brightLuma <= 0.85 {
		t.Fatalf("亮背景采样异常：luma=%.3f ok=%v", brightLuma, ok)
	}
	for i := 0; i < 12; i++ {
		h.updateBackdropLuma(brightLuma)
	}
	if h.adaptiveDark {
		t.Fatalf("持续亮背景应切到浅玻璃，当前 luma=%.3f", h.backdropLuma)
	}
}

func TestHUDPositionClampsToVisibleDisplay(t *testing.T) {
	primary := mygo.Rectangle{X: 0, Y: 0, Width: 1920, Height: 1040}
	secondary := mygo.Rectangle{X: 1920, Y: 0, Width: 1920, Height: 1040}

	// 仍在副屏内：保持在副屏且右边界夹紧。
	x, y := clampHUDPosition(3500, 100, hudCanvasW, hudCanvasH, []mygo.Rectangle{primary, secondary}, primary)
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
