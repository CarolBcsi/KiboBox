package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// installFakePluginWithMods 造一个带两个模组、状态文件和日志的包，用于渲染检查。
func installFakePluginWithMods(t *testing.T, digest string) {
	t.Helper()
	dir, err := petPluginPackageDir(configRoot(), digest)
	if err != nil {
		t.Fatal(err)
	}
	write := func(rel, content string) {
		path := filepath.Join(dir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0600); err != nil {
			t.Fatal(err)
		}
	}
	write("manifest.json", `{"id":"kogyoku.pets","version":"0.1.0","protocol_version":1,"entry":"KogyokuPetPlugin.exe","mods":["kogyoku.petbridge","kibo.hudrange"]}`)
	write(petPluginEntry, "MZ")
	write("runtime/enabled.ini", "[mods]\r\nkogyoku.petbridge=1\r\nkibo.hudrange=0\r\n")
	write("runtime/mods/kogyoku.petbridge/mod.ini", "[mod]\nid=kogyoku.petbridge\nname=奇波/家园数据采集\nversion=0.1.0\ndescription=按工具箱请求分批采集奇波与家园数据。\nenabled=true\n")
	write("runtime/mods/kibo.hudrange/mod.ini", "[mod]\nid=kibo.hudrange\nname=特殊奇波超视距雷达（安全脉冲优化版）\nversion=0.2.1\ndescription=平时保持原值，按 V 脉冲扫描。\nenabled=true\n")
	write("runtime/mods/kibo.hudrange/config.ui.json", `{"schema":1,"title":"雷达","fields":[
		{"key":"range_m","type":"integer","label":"探测范围（米）","default":5000,"min":50,"max":50000,"step":50},
		{"key":"pulse_sec","type":"integer","label":"脉冲时长（秒）","default":5,"min":2,"max":30,"step":1},
		{"key":"always_on","type":"checkbox","label":"初始常驻","default":false}]}`)
	write("runtime/config/kibo.hudrange.ini", "[options]\r\nrange_m=10000\r\npulse_sec=3\r\nalways_on=0\r\n")
	write("runtime/status.json", `{"schema":1,"pid":4242,"runtime":"ready","mods":[
		{"id":"kogyoku.petbridge","state":"active","message":"等待小玉请求"},
		{"id":"kibo.hudrange","state":"disabled","message":""}]}`)
	write("runtime/logs/azlua-4242.log", "hello")
}

func TestSettingsPluginSwitchAnimatesAndUpdatesStateImmediately(t *testing.T) {
	t.Setenv("LOCALAPPDATA", t.TempDir())
	digest := strings.Repeat("ef", 32)
	installFakePluginWithMods(t, digest)
	app := newNativeApp(buildInfo{}, false)
	app.settings.PetPluginPackage = digest
	app.settings.PetPluginEnabled = true
	tester := ui.NewTester(func() {
		ui.Dynamic(func() {
			_ = app.rev.Get()
			app.pluginsPage()
		})
	}, 1100, 760)
	tester.Frame()

	key := digest + "|kogyoku.petbridge"
	if err := tester.Click("选项开关 " + key); err != nil {
		t.Fatalf("开关不可点：%v", err)
	}
	pos := app.pluginSwitchPos[key]
	if pos == nil {
		t.Fatal("开关没有建立位置信号")
	}
	tester.Advance(60 * time.Millisecond)
	if v := pos.Get(); v <= 0.01 || v >= 0.99 {
		t.Fatalf("开关应处于滑动过程中，pos=%v", v)
	}
	if !tester.HasText("已停用") {
		t.Fatal("关闭后状态没有立即变成已停用")
	}
}

// TestSettingsPluginSwitchFollowsRuntimeState 开关以宿主实际状态为准：
// enabled.ini 写着关，但模组在游戏里跑着时，开关应显示为开。
func TestSettingsPluginSwitchFollowsRuntimeState(t *testing.T) {
	t.Setenv("LOCALAPPDATA", t.TempDir())
	digest := strings.Repeat("ab", 32)
	installFakePluginWithMods(t, digest)
	dir, _ := petPluginPackageDir(configRoot(), digest)
	status := `{"schema":1,"pid":4242,"runtime":"ready","mods":[
		{"id":"kogyoku.petbridge","state":"active","message":""},
		{"id":"kibo.hudrange","state":"active","message":"常驻"}]}`
	if err := os.WriteFile(filepath.Join(dir, "runtime", "status.json"), []byte(status), 0600); err != nil {
		t.Fatal(err)
	}
	app := newNativeApp(buildInfo{}, false)
	app.settings.PetPluginPackage = digest
	app.settings.PetPluginEnabled = true
	tester := ui.NewTester(func() {
		ui.Dynamic(func() {
			_ = app.rev.Get()
			app.pluginsPage()
		})
	}, 1100, 760)
	tester.Frame()
	tester.Advance(250 * time.Millisecond)

	key := digest + "|kibo.hudrange"
	pos := app.pluginSwitchPos[key]
	if pos == nil {
		t.Fatal("开关没有建立位置信号")
	}
	if v := pos.Get(); v < 0.99 {
		t.Fatalf("宿主说在跑，开关应为开，pos=%v", v)
	}
	if !tester.HasText("运行中") {
		t.Fatal("状态文案应显示运行中")
	}
}

// TestModStateLabelCustomStates 模组自定义状态不能被误判成「等待游戏」。
func TestModStateLabelCustomStates(t *testing.T) {
	cases := []struct {
		state   string
		enabled bool
		want    string
	}{
		{"active", true, "运行中"},
		{"idle", true, "待命"},
		{"idle", false, "已停用"},
		{"waiting_world", true, "等待进入大世界"},
		{"paused", true, "已暂停"},
		{"error", true, "运行异常"},
		{"hidden", true, "运行中"},
		{"waiting_bridge", true, "等待同步桥"},
		{"", true, "等待游戏"},
		{"disabled", false, "已停用"},
	}
	for _, c := range cases {
		if got := modStateLabel(c.state, c.enabled); got != c.want {
			t.Fatalf("modStateLabel(%q, %v) = %q, want %q", c.state, c.enabled, got, c.want)
		}
	}
	if got := effectiveModStateLabel("idle", false); got != "已停用" {
		t.Fatalf("关掉后待命模组应显示已停用，got %q", got)
	}
	if !modActuallyOn("idle", true) || modActuallyOn("idle", false) {
		t.Fatal("idle 模组的开关判定应回落到 enabled")
	}
}

// TestPetModPinnedState 用宿主提示判断常驻开关的实时状态。
func TestPetModPinnedState(t *testing.T) {
	cases := []struct {
		msg    string
		pinned bool
		ok     bool
	}{
		{"常驻：特殊奇波 5000m", true, true},
		{"待机：已还原 1225", false, true},
		{"脉冲扫描中：3.0s 后还原", false, true},
		{"等待小玉工具箱请求奇波数据", false, false},
	}
	for _, c := range cases {
		pinned, ok := petModPinnedState(petModRuntime{Message: c.msg})
		if pinned != c.pinned || ok != c.ok {
			t.Fatalf("%q => %v,%v want %v,%v", c.msg, pinned, ok, c.pinned, c.ok)
		}
	}
}

// TestSettingsPluginPageShowsRuntimeDetails 覆盖展开后的模组行与配置项。
func TestSettingsPluginPageShowsRuntimeDetails(t *testing.T) {
	t.Setenv("LOCALAPPDATA", t.TempDir())
	digest := strings.Repeat("cd", 32)
	installFakePluginWithMods(t, digest)
	dir, err := petPluginPackageDir(configRoot(), digest)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "runtime", "enabled.ini"), []byte("[mods]\r\nkogyoku.petbridge=1\r\nkibo.hudrange=1\r\n"), 0600); err != nil {
		t.Fatal(err)
	}
	status := `{"schema":1,"pid":4242,"runtime":"ready","mods":[
		{"id":"kogyoku.petbridge","state":"active","message":"等待小玉请求"},
		{"id":"kibo.hudrange","state":"active","message":""}]}`
	if err := os.WriteFile(filepath.Join(dir, "runtime", "status.json"), []byte(status), 0600); err != nil {
		t.Fatal(err)
	}
	app := newNativeApp(buildInfo{}, false)
	app.settings.PetPluginPackage = digest
	app.settings.PetPluginEnabled = true
	tester := ui.NewTester(func() {
		ui.Dynamic(func() {
			_ = app.rev.Get()
			app.pluginsPage()
		})
	}, 1100, 760)
	tester.Frame()
	if !tester.HasText("奇波/家园数据采集") || !tester.HasText("按工具箱请求分批采集奇波与家园数据。") {
		t.Fatal("默认选中的数据采集模组信息缺失")
	}
	if err := tester.Click("选择模组 特殊奇波超视距雷达（安全脉冲优化版）"); err != nil {
		t.Fatalf("切换到雷达模组失败: %v", err)
	}
	tester.Frame()

	for _, want := range []string{
		"奇波/家园数据采集",
		"特殊奇波超视距雷达（安全脉冲优化版）",
		"平时保持原值，按 V 脉冲扫描。",
		"配置",
		"探测范围（米）",
		"10k",
		"脉冲时长（秒）",
		"初始常驻",
	} {
		if !tester.HasText(want) {
			t.Fatalf("缺少渲染内容：%s", want)
		}
	}

	// 改范围写进 [options]；模组每 0.25s 读一次，改完即生效。
	if err := tester.Click("5k"); err != nil {
		t.Fatalf("范围分段不可点：%v", err)
	}
	options := readModOptions(filepath.Join(dir, "runtime", "config", "kibo.hudrange.ini"))
	if options["range_m"] != "5000" {
		t.Fatalf("范围未写入：%v", options)
	}
	if options["pulse_sec"] != "3" {
		t.Fatalf("其它键被破坏：%v", options)
	}
}

// TestSettingsPluginPageCollapsesDisabledMod 停用的模组只保留标题行，
// 不再展示描述和配置项，避免停用项继续占满整页。
func TestSettingsPluginPageCollapsesDisabledMod(t *testing.T) {
	t.Setenv("LOCALAPPDATA", t.TempDir())
	digest := strings.Repeat("ef", 32)
	installFakePluginWithMods(t, digest)
	app := newNativeApp(buildInfo{}, false)
	app.settings.PetPluginPackage = digest
	app.settings.PetPluginEnabled = true
	tester := ui.NewTester(func() {
		ui.Dynamic(func() {
			_ = app.rev.Get()
			app.pluginsPage()
		})
	}, 1100, 760)
	tester.Frame()
	if err := tester.Click("选择模组 特殊奇波超视距雷达（安全脉冲优化版）"); err != nil {
		t.Fatalf("选中停用模组失败: %v", err)
	}
	tester.Frame()

	if !tester.HasText("特殊奇波超视距雷达（安全脉冲优化版）") {
		t.Fatal("停用模组的标题不应消失")
	}
	if !tester.HasText("已停用") || !tester.HasText("该模组当前已停用") {
		t.Fatal("停用模组应显示已停用提示")
	}
	for _, unwanted := range []string{
		"探测范围（米）",
		"脉冲时长（秒）",
		"初始常驻",
	} {
		if tester.HasText(unwanted) {
			t.Fatalf("停用模组不应展示配置项：%s", unwanted)
		}
	}
}

// TestUninstallAndReinstallSameDigestRefreshesModCache 确保卸载并重装同一摘要的包后，
// 不会沿用卸载前的模组开关缓存，避免开关单独模组时其他模组状态突然跳变。
func TestUninstallAndReinstallSameDigestRefreshesModCache(t *testing.T) {
	t.Setenv("LOCALAPPDATA", t.TempDir())
	digest := strings.Repeat("12", 32)
	installFakePluginWithMods(t, digest)
	app := newNativeApp(buildInfo{}, false)
	app.settings.PetPluginPackage = digest

	// 卸载前先缓存了 kibo.hudrange=false
	before := app.loadPetPluginMods(digest)
	if len(before) != 2 || before[1].Enabled {
		t.Fatalf("expected kibo.hudrange disabled before uninstall: %+v", before)
	}

	// 模拟卸载
	if !app.savePetPlugin("", false) {
		t.Fatal("savePetPlugin empty failed")
	}
	app.removePetPluginPackage(digest)

	// 模拟重装同一摘要包，但新包的 enabled.ini 把 kibo.hudrange 设为 1
	installFakePluginWithMods(t, digest)
	dir, err := petPluginPackageDir(configRoot(), digest)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "runtime", "enabled.ini"), []byte("[mods]\r\nkogyoku.petbridge=1\r\nkibo.hudrange=1\r\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if !app.savePetPlugin(digest, false) {
		t.Fatal("savePetPlugin reinstall failed")
	}

	after := app.loadPetPluginMods(digest)
	if len(after) != 2 || !after[1].Enabled {
		t.Fatalf("stale cache returned after reinstall: %+v", after)
	}
}

func TestPluginNumberStepperAndHotkeyConfig(t *testing.T) {
	t.Setenv("LOCALAPPDATA", t.TempDir())
	digest := strings.Repeat("34", 32)
	dir, err := petPluginPackageDir(configRoot(), digest)
	if err != nil {
		t.Fatal(err)
	}
	write := func(rel, content string) {
		p := filepath.Join(dir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write("manifest.json", `{"id":"kogyoku.pets","version":"0.1.0","protocol_version":1,"entry":"KogyokuPetPlugin.exe"}`)
	write("KogyokuPetPlugin.exe", "stub")
	write("runtime/enabled.ini", "[mods]\r\nkibo.eggprobe=1\r\n")
	write("runtime/mods/kibo.eggprobe/mod.ini", "[mod]\nid=kibo.eggprobe\nname=全图奇波蛋显示\nversion=0.1.40\nenabled=true\n")
	write("runtime/mods/kibo.eggprobe/config.ui.json", `{
		"schema":1,
		"fields":[
			{"key":"egg_font_size","type":"integer","label":"奇波蛋标记字号","min":12,"max":48,"step":1,"default":20},
			{"key":"toggle_hotkey","type":"hotkey","label":"切换奇波蛋显示","default":{"key":219}}
		]
	}`)

	app := newNativeApp(buildInfo{}, false)
	app.settings.PetPluginPackage = digest
	app.settings.PetPluginEnabled = true
	tester := ui.NewTester(func() {
		ui.Dynamic(func() {
			_ = app.rev.Get()
			app.pluginsPage()
		})
	}, 1100, 760)
	tester.Frame()

	if !tester.HasExactText("20") || tester.HasExactText("点击修改") || tester.HasExactText("输入") {
		t.Fatalf("clickable number control not rendered")
	}
	if err := tester.Click("修改 奇波蛋标记字号，当前 20"); err != nil {
		t.Fatalf("click number to edit failed: %v", err)
	}
	tester.Frame()
	if !tester.HasExactText("数值输入 奇波蛋标记字号") || tester.HasExactText("输入") {
		t.Fatal("plugin numeric value should open inline editing without a separate input button")
	}
	opts := readModOptions(filepath.Join(dir, "runtime", "config", "kibo.eggprobe.ini"))
	if opts["egg_font_size"] != "" {
		t.Fatalf("opening inline editor should not save an unchanged value, got %q", opts["egg_font_size"])
	}
	if keyNameToVK("[") != 219 || vkToKeyName(219) != "[" {
		t.Fatalf("vk mapping failed")
	}
}

func TestPluginScoreClickToEdit(t *testing.T) {
	t.Setenv("LOCALAPPDATA", t.TempDir())
	digest := strings.Repeat("78", 32)
	dir, err := petPluginPackageDir(configRoot(), digest)
	if err != nil {
		t.Fatal(err)
	}
	write := func(rel, content string) {
		path := filepath.Join(dir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0600); err != nil {
			t.Fatal(err)
		}
	}
	write("manifest.json", `{"id":"kogyoku.pets","version":"0.1.0","protocol_version":1,"entry":"KogyokuPetPlugin.exe"}`)
	write("KogyokuPetPlugin.exe", "stub")
	write("runtime/enabled.ini", "[mods]\r\nkogyoku.capture=1\r\n")
	write("runtime/mods/kogyoku.capture/mod.ini", "[mod]\nid=kogyoku.capture\nname=奇波全能星结助手\nenabled=true\n")
	write("runtime/mods/kogyoku.capture/config.ui.json", `{"schema":1,"fields":[
		{"key":"mode","type":"select","label":"运行模式","default":"work","options":[{"value":"work","label":"工作奇波"}]},
		{"key":"work_min_score","type":"integer","label":"工种评分达标线","description":"目标职业评分门槛。","min":1,"max":100,"step":5,"default":80,"when":{"mode":["work"]}},
		{"key":"protect_other_work_score","type":"integer","label":"其他工种保护线","description":"达到此分数就保留。","min":0,"max":100,"step":5,"default":0,"when":{"mode":["work"]}}
	]}`)
	write("runtime/state/kogyoku.capture/score-recommendation.json", `{"schema":1,"job":6,"player_level":67,"maximum":93}`)
	write("runtime/config/kogyoku.capture.ini", "[options]\r\nmode=work\r\nwork_job=6\r\nwork_min_score=80\r\n")
	app := newNativeApp(buildInfo{}, false)
	app.settings.PetPluginPackage = digest
	app.settings.PetPluginEnabled = true
	tester := ui.NewTester(func() {
		ui.Dynamic(func() {
			_ = app.rev.Get()
			app.pluginsPage()
		})
	}, 1100, 760)
	tester.Frame()
	if !tester.HasText("80") || !tester.HasText("跟随达标线") || !tester.HasExactText("当前世界最高值 93 · 点击应用") {
		t.Fatal("评分应以紧凑、可点击的数值显示")
	}
	if err := tester.Click("当前世界最高值 93 · 点击应用"); err != nil {
		t.Fatalf("应用当前世界最高值失败：%v", err)
	}
	tester.Frame()
	if got := readModOptions(filepath.Join(dir, "runtime", "config", "kogyoku.capture.ini"))["work_min_score"]; got != "93" {
		t.Fatalf("应用当前世界最高值后 work_min_score=%q，期望 93", got)
	}
	if err := tester.Click("修改 工种评分达标线，当前 93"); err != nil {
		t.Fatalf("点击评分编辑失败：%v", err)
	}
	tester.Frame()
	if !tester.HasExactText("数值输入 工种评分达标线") {
		t.Fatal("点击评分后应就地显示数值输入框")
	}
}

// TestPluginNumberCapsuleSpringWidth 验证数值胶囊复用 pillSizeMotion 物理弹簧：
// 1. 点击进入编辑态时，胶囊宽度连续弹簧展开，右侧推荐按钮保持原位不消失；
// 2. 编辑态输入变长后胶囊继续弹性拓宽；
// 3. 提交退出编辑态时，宽度连续弹簧缩回（不残留固定宽度），「跟随达标线」与数字间切换也能平滑伸缩。
func TestPluginNumberCapsuleSpringWidth(t *testing.T) {
	t.Setenv("LOCALAPPDATA", t.TempDir())
	digest := strings.Repeat("9a", 32)
	dir, err := petPluginPackageDir(configRoot(), digest)
	if err != nil {
		t.Fatal(err)
	}
	write := func(rel, content string) {
		path := filepath.Join(dir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write("manifest.json", `{"id":"kogyoku.pets","version":"0.1.0","protocol_version":1,"entry":"KogyokuPetPlugin.exe"}`)
	write("KogyokuPetPlugin.exe", "stub")
	write("runtime/enabled.ini", "[mods]\r\nkogyoku.capture=1\r\n")
	write("runtime/mods/kogyoku.capture/mod.ini", "[mod]\nid=kogyoku.capture\nname=奇波全能星结助手\nenabled=true\n")
	write("runtime/mods/kogyoku.capture/config.ui.json", `{"schema":1,"fields":[
		{"key":"mode","type":"select","label":"运行模式","default":"work","options":[{"value":"work","label":"工作奇波"}]},
		{"key":"work_min_score","type":"integer","label":"工种评分达标线","min":1,"max":100000000,"step":5,"default":80,"when":{"mode":["work"]}},
		{"key":"protect_other_work_score","type":"integer","label":"其他工种保护线","min":0,"max":100,"step":5,"default":0,"when":{"mode":["work"]}}
	]}`)
	write("runtime/state/kogyoku.capture/score-recommendation.json", `{"schema":1,"job":6,"player_level":67,"maximum":93}`)
	write("runtime/config/kogyoku.capture.ini", "[options]\r\nmode=work\r\nwork_job=6\r\nwork_min_score=80\r\n")

	app := newNativeApp(buildInfo{}, false)
	app.settings.PetPluginPackage = digest
	app.settings.PetPluginEnabled = true
	tester := ui.NewTester(func() {
		ui.Dynamic(func() {
			_ = app.rev.Get()
			app.pluginsPage()
		})
	}, 1100, 760)
	tester.Frame()

	findRect := func(label string) ui.Rect {
		t.Helper()
		r, ok := tester.Find(label)
		if !ok {
			t.Fatalf("missing element %q", label)
		}
		return r
	}

	initCap := findRect("数值胶囊 工种评分达标线")
	initRec := findRect("当前世界最高值 93 · 点击应用")
	initProtect := findRect("数值胶囊 其他工种保护线")
	t.Logf("init: scoreCap=(x=%.2f,w=%.2f,r=%.2f) recX=%.2f protectCap=(x=%.2f,w=%.2f,r=%.2f)",
		initCap.X, initCap.W, initCap.X+initCap.W, initRec.X, initProtect.X, initProtect.W, initProtect.X+initProtect.W)
	if diff := (initCap.X + initCap.W) - (initProtect.X + initProtect.W); diff < -1 || diff > 1 {
		t.Fatalf("工种评分达标线胶囊应与下方数值胶囊右对齐: scoreRight=%.2f protectRight=%.2f",
			initCap.X+initCap.W, initProtect.X+initProtect.W)
	}
	if initRec.X >= initCap.X {
		t.Fatalf("推荐胶囊应位于标题旁而非挤在右侧数值胶囊右边: recX=%.2f scoreCapX=%.2f", initRec.X, initCap.X)
	}

	// 1. 点击进入编辑态：右侧推荐按钮不能消失或乱跳，胶囊宽度应平滑弹簧展开。
	if err := tester.Click("修改 工种评分达标线，当前 80"); err != nil {
		t.Fatalf("click edit failed: %v", err)
	}
	tester.Frame()
	if !tester.HasExactText("当前世界最高值 93 · 点击应用") {
		t.Fatal("进入编辑态后右侧推荐按钮不应消失")
	}
	editRec := findRect("当前世界最高值 93 · 点击应用")
	if diff := editRec.X - initRec.X; diff < -1 || diff > 1 {
		t.Fatalf("编辑态右侧推荐按钮发生位移: %.2f -> %.2f", initRec.X, editRec.X)
	}
	tester.Advance(60 * time.Millisecond)
	midExpand := findRect("数值胶囊 工种评分达标线")
	tester.Advance(500 * time.Millisecond)
	endExpand := findRect("数值胶囊 工种评分达标线")
	t.Logf("expand: init=%.2f mid(60ms)=%.2f end=%.2f", initCap.W, midExpand.W, endExpand.W)
	if !(midExpand.W > initCap.W+2 && midExpand.W < endExpand.W-1) {
		t.Fatalf("展开未呈连续宽度过渡: init=%.2f mid=%.2f end=%.2f", initCap.W, midExpand.W, endExpand.W)
	}

	// 2. 编辑态输入长数字后，胶囊继续弹性撑宽。
	scoreKey := digest + "|" + captureResultsModID + "|work_min_score"
	app.pluginConfigNumSigs[scoreKey].Set("123456789")
	tester.Frame()
	tester.Advance(60 * time.Millisecond)
	midGrow := findRect("数值胶囊 工种评分达标线")
	tester.Advance(500 * time.Millisecond)
	endGrow := findRect("数值胶囊 工种评分达标线")
	t.Logf("grow: start=%.2f mid(60ms)=%.2f end=%.2f", endExpand.W, midGrow.W, endGrow.W)
	if !(endGrow.W > endExpand.W+10 && midGrow.W > endExpand.W+1 && midGrow.W < endGrow.W-1) {
		t.Fatalf("输入变长未弹性拓宽: start=%.2f mid=%.2f end=%.2f", endExpand.W, midGrow.W, endGrow.W)
	}

	// 3. 点击推荐按钮一键应用退出编辑态：胶囊应平滑弹簧缩回展示态宽度（不能卡死在 96/112px）。
	if err := tester.Click("当前世界最高值 93 · 点击应用"); err != nil {
		t.Fatalf("click apply failed: %v", err)
	}
	tester.Frame()
	tester.Advance(60 * time.Millisecond)
	midShrink := findRect("数值胶囊 工种评分达标线")
	tester.Advance(500 * time.Millisecond)
	endShrink := findRect("数值胶囊 工种评分达标线")
	t.Logf("shrink: start=%.2f mid(60ms)=%.2f end=%.2f", endGrow.W, midShrink.W, endShrink.W)
	if !(midShrink.W < endGrow.W-2 && midShrink.W > endShrink.W+1) {
		t.Fatalf("收起未呈连续宽度过渡: start=%.2f mid=%.2f end=%.2f", endGrow.W, midShrink.W, endShrink.W)
	}
	if diff := endShrink.W - initCap.W; diff < -2 || diff > 2 {
		t.Fatalf("退出编辑后胶囊宽度未回弹至展示宽: init=%.2f end=%.2f", initCap.W, endShrink.W)
	}
}

// TestPluginSwitchSurvivesRebuildDuringAnimation 验证开关在滑动途中发生整页重建时不会卡死。
func TestPluginSwitchSurvivesRebuildDuringAnimation(t *testing.T) {
	t.Setenv("LOCALAPPDATA", t.TempDir())
	digest := strings.Repeat("56", 32)
	installFakePluginWithMods(t, digest)
	app := newNativeApp(buildInfo{}, false)
	app.settings.PetPluginPackage = digest
	app.settings.PetPluginEnabled = true
	tester := ui.NewTester(func() {
		ui.Dynamic(func() {
			_ = app.rev.Get()
			app.pluginsPage()
		})
	}, 1100, 760)
	tester.Frame()

	key := digest + "|kogyoku.petbridge"
	// 先模拟一次重建触发的半途动画，再立刻打断重建，确保后续点击不会卡死。
	app.pluginSwitchPos[key].Set(0.5)
	app.invalidate()
	tester.Frame()
	tester.Advance(50 * time.Millisecond)
	app.invalidate()
	tester.Frame()

	// 再点击关闭，应当能顺利滑到 0
	if err := tester.Click("选项开关 " + key); err != nil {
		t.Fatalf("click switch failed: %v", err)
	}
	tester.Advance(250 * time.Millisecond)
	if v := app.pluginSwitchPos[key].Get(); v > 0.01 {
		t.Fatalf("switch stuck after rebuild, pos=%v", v)
	}
}
