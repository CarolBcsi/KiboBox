package app

import (
	"fmt"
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

// TestModStatusDetailKeepsStatusBarCompact 顶部状态条只展示运行状态与任务进度，
// 其他运行结果交给下方「运行信息」栏展示。
func TestModStatusDetailKeepsStatusBarCompact(t *testing.T) {
	cases := []struct {
		state, msg, want string
	}{
		{"active", "待机：已还原 1225（发现=4，目标=异色·尾火羊）", ""},
		{"active", "目标模式（有待领取暂存） · 种子仓 12/12", ""},
		{"hidden", "大世界已就绪，等待小玉工具箱同步", ""},
		{"active", "星结中 · 已抓 3 只", "星结中 · 已抓 3 只"},
		{"idle", "待命 · 新芽山谷 · 当前没有追踪目标", "待命 · 新芽山谷 · 当前没有追踪目标"},
		{"disabled", "旧状态", ""},
		{"error", "", "请点击顶部「日志目录」查看详情"},
	}
	for _, c := range cases {
		if got := modStatusDetail(petModRuntime{State: c.state, Message: c.msg}); got != c.want {
			t.Fatalf("modStatusDetail(%q, %q) = %q, want %q", c.state, c.msg, got, c.want)
		}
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
		{"id":"kibo.hudrange","state":"active","message":"待机：已还原 1225（发现=1，目标=星彩 · 左前 769m）"}]}`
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
		"运行信息",
		"待机：已还原 1225",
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

func TestReadCaptureResultAcceptsStringEventCard(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "result-1797940546-000001-295857.json")
	raw := `{"schema":1,"id":"1797940546-000001-295857","mode":"work","job":6,"threshold":83,"state":"stopped","reason":"离开大世界，已自动停止","point":7,"points":11,"pass":1,"passes":3,"rows":[{"name":"水岩灵","score":79,"card":1000004,"state":"released","detail":"已确认离库"},{"name":"水岩卫","score":69,"card":1000004,"state":"protected","detail":"其他工种 84 分达到保护线 80"}],"events":[{"name":"水岩灵","card":"1000004","detail":"服务器确认出卡"},{"name":"水岩卫","card":"","detail":"跳过点位"}]}`
	if err := os.WriteFile(path, []byte(raw), 0o600); err != nil {
		t.Fatal(err)
	}
	res, ok := readCaptureResult(path)
	if !ok {
		t.Fatal("readCaptureResult should parse events with string card id")
	}
	if len(res.Rows) != 2 || len(res.Events) != 2 {
		t.Fatalf("unexpected rows/events count: rows=%d events=%d", len(res.Rows), len(res.Events))
	}
	if int(res.Events[0].Card) != 1000004 || int(res.Events[1].Card) != 0 {
		t.Fatalf("unexpected parsed event cards: %v, %v", res.Events[0].Card, res.Events[1].Card)
	}
	summary := res.summary(true)
	if !strings.Contains(summary, "浇水 ≥83") || !strings.Contains(summary, "已停止") || !strings.Contains(summary, "已抓 2") {
		t.Fatalf("unexpected capture summary: %q", summary)
	}
}

func TestCaptureWorkProtectDynamicLinesAndPreview(t *testing.T) {
	t.Setenv("LOCALAPPDATA", t.TempDir())
	digest := strings.Repeat("bc", 32)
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
		{"key":"work_job","type":"select","label":"目标家园工种","default":"6","options":[{"value":"6","label":"浇水"}]},
		{"key":"protect_other_work_mode","type":"select","label":"其他工种保护线","default":"auto","when":{"mode":["work"]},"options":[{"value":"auto","label":"按奇波库自动"},{"value":"fixed","label":"固定分数"}]},
		{"key":"protect_other_work_score","type":"integer","label":"其他工种固定保护分","min":0,"max":100,"default":0,"when":{"mode":["work"],"protect_other_work_mode":["fixed"]}}
	]}`)
	write("runtime/config/kogyoku.capture.ini", "[options]\r\nmode=work\r\nwork_job=6\r\nprotect_other_work_mode=auto\r\n")

	app := newNativeApp(buildInfo{}, false)
	app.settings.PetPluginPackage = digest
	app.settings.PetPluginEnabled = true
	app.pets = &nativePetExport{
		PlayerLV: 67,
		Pets: []nativePet{
			{Labor: []nativePetLabor{{LaborID: 9, LaborGrade: 91}, {LaborID: 7, LaborGrade: 66}}, TalentIDs: []int64{50010230, 20030130}},
			{Labor: []nativePetLabor{{LaborID: 9, LaborGrade: 89}, {LaborID: 7, LaborGrade: 66}}, TalentIDs: []int64{50010230, 20030130}},
			{Labor: []nativePetLabor{{LaborID: 9, LaborGrade: 85}, {LaborID: 7, LaborGrade: 65}}, TalentIDs: []int64{50010230, 20030130}},
			{Labor: []nativePetLabor{{LaborID: 5, LaborGrade: 80}, {LaborID: 7, LaborGrade: 65}}, TalentIDs: []int64{10010330, 20030130}},
			{Labor: []nativePetLabor{{LaborID: 5, LaborGrade: 69}, {LaborID: 7, LaborGrade: 66}}, TalentIDs: []int64{10010330, 20030230}},
			{Labor: []nativePetLabor{{LaborID: 5, LaborGrade: 63}, {LaborID: 1, LaborGrade: 68}}, TalentIDs: []int64{10010330, 30030230}},
			{Labor: []nativePetLabor{{LaborID: 1, LaborGrade: 67}}, TalentIDs: []int64{30030230}},
			{Labor: []nativePetLabor{{LaborID: 1, LaborGrade: 66}}, TalentIDs: []int64{30030230}},
			// 高分但非熔炼先锋 Lv.3（90分返料Lv.2 / 85分小胃口 / 82分先锋Lv.2）不应计入熔炉效率赛道
			{Labor: []nativePetLabor{{LaborID: 1, LaborGrade: 90}}, TalentIDs: []int64{30030220}},
			{Labor: []nativePetLabor{{LaborID: 1, LaborGrade: 85}}, TalentIDs: []int64{30030320}},
			{Labor: []nativePetLabor{{LaborID: 1, LaborGrade: 82}}, TalentIDs: []int64{30030120}},
		},
	}

	snap, ok := app.buildCaptureWorkProtectSnapshot(digest)
	if !ok || snap.Live || snap.Schema != 2 {
		t.Fatalf("expected offline schema 2 snapshot from local pets, got ok=%v live=%v schema=%d", ok, snap.Live, snap.Schema)
	}
	tracks := map[string]captureWorkProtectTrack{}
	for _, line := range snap.Lines {
		for _, tr := range line.Tracks {
			tracks[tr.ID] = tr
		}
	}
	// 照料：牧场纯评分仅比第 1（91分）、投食点仅比第 1、孵化桩仍按前 3（85/83/81 带 -1800s 应超过 330%）
	if tracks["care_pasture"].SlotN != 1 || tracks["care_pasture"].BaselineText != "91分" {
		t.Fatalf("照料牧场纯评分应仅比第1(91分)，实得 %+v", tracks["care_pasture"])
	}
	if tracks["care_hunt"].SlotN != 1 || tracks["water_eff"].SlotN != 1 || tracks["elem_eff"].SlotN != 1 || tracks["elem_ref"].SlotN != 1 ||
		tracks["lumber_eff"].SlotN != 1 || tracks["forge_eff"].SlotN != 1 || tracks["fire_eff"].SlotN != 1 || tracks["fire_ref"].SlotN != 1 ||
		tracks["leather_eff"].SlotN != 1 || tracks["spin_eff"].SlotN != 1 || tracks["mill_eff"].SlotN != 1 ||
		tracks["farm_sow"].SlotN != 1 || tracks["farm_harvest"].SlotN != 1 {
		t.Fatalf("除矿场(5)与孵化桩(3)外各岗位应仅比第1，实得 lumber=%d forge=%d fire=%d farm_sow=%d farm_harvest=%d",
			tracks["lumber_eff"].SlotN, tracks["forge_eff"].SlotN, tracks["fire_eff"].SlotN, tracks["farm_sow"].SlotN, tracks["farm_harvest"].SlotN)
	}
	if tracks["care_hatch"].SlotN != 3 || tracks["care_hatch"].Baseline < 3.30 {
		t.Fatalf("照料孵化桩应仍按前3且带 -1800s 效率应超过 330%%，实得 %+v", tracks["care_hatch"])
	}
	// 采矿：前 5 带先锋/直觉效率应约 39.5%，高于 73 分白板保底（~30.5%）
	if tracks["mine_eff"].SlotN != 5 || tracks["mine_eff"].FloorUsed || tracks["mine_eff"].Baseline < 0.39 {
		t.Fatalf("采矿前5带天赋效率应超过 39%% 且不回退白板保底，实得 %+v", tracks["mine_eff"])
	}
	// 耕作：播种综合仅比第 1（80分+种植先锋 Lv.3），收获纯评分仅比第 1（80分，高于世界5保底 78分）
	if tracks["farm_sow"].FloorUsed || tracks["farm_sow"].Baseline < 0.30 {
		t.Fatalf("耕作播种综合仅比第 1 且吃种植先锋 Lv.3 应超过 30%%，实得 %+v", tracks["farm_sow"])
	}
	if tracks["farm_harvest"].BaselineText != "80分" || tracks["farm_harvest"].FloorUsed {
		t.Fatalf("耕作收获纯评分仅比第 1（80分 > 78分保底），实得 %+v", tracks["farm_harvest"])
	}
	// 燃火效率：90分返料Lv.2/85分小胃口/82分先锋Lv.2均不得入榜，应走世界5先锋Lv.3+83分保底（Lv3/+500.6%）
	if tracks["fire_eff"].Count != 0 || !tracks["fire_eff"].FloorUsed || tracks["fire_eff"].BaselineText != "Lv3/+500.6%" {
		t.Fatalf("燃火效率仅收熔炼先锋 Lv.3，实得 %+v", tracks["fire_eff"])
	}
	// 燃火返料：已有 3 只 Lv.3（68/67/66，最高 68 低于世界 5 保底 83分），凑满第 1 名后套用世界保底 Lv3/83分
	if tracks["fire_ref"].BaselineText != "Lv3/83分" || !tracks["fire_ref"].FloorUsed {
		t.Fatalf("燃火返料已有 Lv.3 且第 1 只低于世界保底时应走 Lv3/83分 保底，实得 %+v", tracks["fire_ref"])
	}

	tester := ui.NewTester(func() {
		ui.Dynamic(func() {
			_ = app.rev.Get()
			app.pluginsPage()
		})
	}, 1100, 760)
	tester.Frame()
	if !tester.HasText("奇波库快照") || !tester.HasText("目标·浇水") || !tester.HasText(">91分") || !tester.HasText(">+39.") {
		t.Fatal("自动模式下应渲染目标工种与其他各工种综合保护线预览胶囊")
	}
	if tester.HasExactText("其他工种固定保护分") {
		t.Fatal("自动模式下不应展示固定保护分输入框")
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

func TestCaptureWorkJobMultiSelectAndPreview(t *testing.T) {
	t.Setenv("LOCALAPPDATA", t.TempDir())
	digest := strings.Repeat("bc", 32)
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
		{"key":"work_job","type":"multi_select","label":"目标家园工种","default":"6","when":{"mode":["work"]},"options":[
			{"value":"1","label":"燃火"},{"value":"6","label":"浇水"},{"value":"7","label":"采矿"}
		]},
		{"key":"work_min_score","type":"integer","label":"工种评分达标线","min":1,"max":100,"step":5,"default":80,"when":{"mode":["work"]}},
		{"key":"protect_other_work_mode","type":"select","label":"工种留存与保护线","default":"auto","when":{"mode":["work"]},"options":[{"value":"auto","label":"按奇波库自动"},{"value":"fixed","label":"固定分数"}]}
	]}`)
	write("runtime/state/kogyoku.capture/score-recommendation.json",
		`{"schema":1,"job":6,"jobs":[6],"player_level":67,"maximum":88,"min_maximum":88,"max_maximum":88,"by_job":{"1":93,"6":88,"7":83}}`)
	write("runtime/config/kogyoku.capture.ini", "[options]\r\nmode=work\r\nwork_job=6\r\nwork_min_score=80\r\nprotect_other_work_mode=auto\r\n")

	app := newNativeApp(buildInfo{}, false)
	app.settings.PetPluginPackage = digest
	app.settings.PetPluginEnabled = true
	app.pets = &nativePetExport{
		PlayerLV: 67,
		Pets: []nativePet{
			{Labor: []nativePetLabor{{LaborID: 6, LaborGrade: 83}}},
		},
	}

	tester := ui.NewTester(func() {
		ui.Dynamic(func() {
			_ = app.rev.Get()
			app.pluginsPage()
		})
	}, 1100, 760)
	tester.Frame()

	// 仅剩最后一项（浇水）时点击不可清空
	if err := tester.Click("目标家园工种 浇水"); err != nil {
		t.Fatalf("click single selected job failed: %v", err)
	}
	tester.Frame()
	if got := readModOptions(filepath.Join(dir, "runtime", "config", "kogyoku.capture.ini"))["work_job"]; got != "6" {
		t.Fatalf("最后一项不可取消，work_job=%q，期望 6", got)
	}

	// 追加选择燃火和采矿
	if err := tester.Click("目标家园工种 燃火"); err != nil {
		t.Fatalf("click 燃火 failed: %v", err)
	}
	tester.Frame()
	if err := tester.Click("目标家园工种 采矿"); err != nil {
		t.Fatalf("click 采矿 failed: %v", err)
	}
	tester.Frame()
	if got := readModOptions(filepath.Join(dir, "runtime", "config", "kogyoku.capture.ini"))["work_job"]; got != "1,6,7" {
		t.Fatalf("多选后 work_job=%q，期望 1,6,7", got)
	}
	if !tester.HasText("已选 3 项") {
		t.Fatal("多选后应展示已选计数徽标")
	}
	if !tester.HasExactText("当前世界最高 83~93 · 应用 83") {
		t.Fatal("多选不同上限工种时应展示上限区间并推荐应用最低上限 83")
	}
	if !tester.HasText("目标·燃火") || !tester.HasText("目标·浇水") || !tester.HasText("目标·采矿") {
		t.Fatal("保护线预览应高亮所有已选目标工种")
	}
	if err := tester.Click("当前世界最高 83~93 · 应用 83"); err != nil {
		t.Fatalf("点击应用推荐分失败：%v", err)
	}
	tester.Frame()
	if got := readModOptions(filepath.Join(dir, "runtime", "config", "kogyoku.capture.ini"))["work_min_score"]; got != "83" {
		t.Fatalf("应用后 work_min_score=%q，期望 83", got)
	}

	// 取消燃火，仅剩 6,7
	if err := tester.Click("目标家园工种 燃火"); err != nil {
		t.Fatalf("unselect 燃火 failed: %v", err)
	}
	tester.Frame()
	if got := readModOptions(filepath.Join(dir, "runtime", "config", "kogyoku.capture.ini"))["work_job"]; got != "6,7" {
		t.Fatalf("取消燃火后 work_job=%q，期望 6,7", got)
	}

	// 多工种结果摘要文案
	res := captureResult{Mode: "work", Job: 5, Jobs: []int{5, 6}, Threshold: 83, State: "completed"}
	if got := res.summary(false); !strings.HasPrefix(got, "耕作、浇水 ≥83 · 已完成") {
		t.Fatalf("多工种结果摘要不正确：%q", got)
	}
	resPerJob := captureResult{
		Mode:          "work",
		Job:           5,
		Jobs:          []int{5, 6, 7},
		Threshold:     83,
		JobThresholds: map[string]int{"5": 83, "6": 88, "7": 83},
		State:         "completed",
	}
	if got := resPerJob.summary(false); !strings.HasPrefix(got, "耕作≥83、浇水≥88、采矿≥83 · 已完成") {
		t.Fatalf("分工作不同门槛摘要不正确：%q", got)
	}
}

func TestCaptureWorkScoreModeAutoAndPerJobManual(t *testing.T) {
	t.Setenv("LOCALAPPDATA", t.TempDir())
	digest := strings.Repeat("cd", 32)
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
		{"key":"work_job","type":"multi_select","label":"目标家园工种","default":"5,6","when":{"mode":["work"]},"options":[
			{"value":"1","label":"燃火"},{"value":"5","label":"耕作"},{"value":"6","label":"浇水"},{"value":"7","label":"采矿"}
		]},
		{"key":"work_score_mode","type":"select","label":"工种评分达标线","default":"auto","when":{"mode":["work"]},"options":[
			{"value":"auto","label":"按世界高档"},{"value":"manual","label":"按工种单独设"}
		]},
		{"key":"work_job_scores","type":"per_option_int","source_field":"work_job","label":"各工种评分达标线","min":1,"max":100,"step":5,"default":60,"when":{"mode":["work"],"work_score_mode":["manual"]}}
	]}`)
	write("runtime/state/kogyoku.capture/score-recommendation.json",
		`{"schema":1,"job":5,"jobs":[5,6],"player_level":67,"maximum":88,"by_job":{"1":93,"5":88,"6":88,"7":83},"auto_by_job":{"1":88,"5":83,"6":88,"7":83}}`)
	write("runtime/config/kogyoku.capture.ini", "[options]\r\nmode=work\r\nwork_job=5,6\r\nwork_score_mode=auto\r\n")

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

	// 自动模式：展示实时高档微胶囊（耕作 83档、浇水 88档），不展示逐工种输入框
	if !tester.HasText("实时高档") || !tester.HasText("83档") || !tester.HasText("88档") {
		t.Fatal("自动模式下应渲染各已选工种的实时高档微胶囊")
	}
	if tester.HasExactText("各工种评分达标线") {
		t.Fatal("自动模式下不应展示各工种单独配置行")
	}

	// 切换到「按工种单独设」
	if err := tester.Click("按工种单独设"); err != nil {
		t.Fatalf("切换按工种单独设失败：%v", err)
	}
	tester.Frame()
	if !tester.HasExactText("各工种评分达标线") {
		t.Fatal("手动模式下应展开各工种评分达标线")
	}
	if !tester.HasText("推荐 83（上限 88）· 应用") || !tester.HasText("当前世界最高值 88 · 点击应用") {
		t.Fatal("手动模式下应分别为耕作与浇水展示各自的推荐按钮")
	}
	if err := tester.Click("耕作 推荐 83（上限 88）· 应用"); err != nil {
		t.Fatalf("点击耕作推荐应用失败：%v", err)
	}
	tester.Frame()
	if err := tester.Click("浇水 当前世界最高值 88 · 点击应用"); err != nil {
		t.Fatalf("点击浇水推荐应用失败：%v", err)
	}
	tester.Frame()
	if got := readModOptions(filepath.Join(dir, "runtime", "config", "kogyoku.capture.ini"))["work_job_scores"]; got != "5:83,6:88" {
		t.Fatalf("按工种应用后 work_job_scores=%q，期望 5:83,6:88", got)
	}
}

// TestPluginSwitchDoesNotStuckOnConsecutiveRebuildsOrReload 复现导入模组后开关卡在 0 的两类竞态：
// 1. reloadPetPluginMods 临时写 enabled.ini=0 期间，loadPetPluginMods 应保留内存开启态不闪烁关掉；
// 2. 开关刚启动 0->1 动画尚未走帧时遭遇连续整页重建，新作用域应无缝接管动画并顺利滑到 1。
func TestPluginSwitchDoesNotStuckOnConsecutiveRebuildsOrReload(t *testing.T) {
	t.Setenv("LOCALAPPDATA", t.TempDir())
	digest := strings.Repeat("78", 32)
	installFakePluginWithMods(t, digest)
	dir, err := petPluginPackageDir(configRoot(), digest)
	if err != nil {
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

	key := digest + "|kogyoku.petbridge"
	if v := app.pluginSwitchPos[key].Get(); v < 0.99 {
		t.Fatalf("初始开启模组开关应为 1，实得 %v", v)
	}

	// 场景 1：模拟 reloadPetPluginMods 期间 enabled.ini 被临时写 0，UI 刷新不应把开关拉回 0
	app.pluginReloadingMods.Store(true)
	if err := os.WriteFile(filepath.Join(dir, "runtime", "enabled.ini"), []byte("[mods]\r\nkogyoku.petbridge=0\r\nkibo.hudrange=0\r\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	app.invalidate()
	tester.Frame()
	tester.Advance(250 * time.Millisecond)
	if v := app.pluginSwitchPos[key].Get(); v < 0.99 {
		t.Fatalf("重载临时写 0 期间开关不应被滑回关闭，pos=%v", v)
	}
	app.pluginReloadingMods.Store(false)
	if err := os.WriteFile(filepath.Join(dir, "runtime", "enabled.ini"), []byte("[mods]\r\nkogyoku.petbridge=1\r\nkibo.hudrange=0\r\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	// 场景 2：pos 处于 0 而真实状态为开启，连续触发两次整页重建（未等动画跑完），新作用域应接管并滑满 1
	app.pluginSwitchPos[key].Set(0)
	app.invalidate()
	tester.Frame()
	app.invalidate()
	tester.Frame()
	tester.Advance(250 * time.Millisecond)
	if v := app.pluginSwitchPos[key].Get(); v < 0.99 {
		t.Fatalf("连续整页重建后开关动画不应卡死在 0，pos=%v", v)
	}
}

func TestPluginActionToggleByRuntimeState(t *testing.T) {
	t.Setenv("LOCALAPPDATA", t.TempDir())
	digest := strings.Repeat("de", 32)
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
	write("runtime/mods/kogyoku.capture/config.ui.json", `{"schema":1,"actions_position":"top","fields":[],"actions":[
		{"id":"start","label":"开始星结 / 巡回","when_state":["!running","!loading"],"values":{"action":"start"}},
		{"id":"stop","label":"停止巡回","variant":"danger","when_state":["running","loading"],"save_fields":false,"values":{"action":"stop"}},
		{"id":"scan","label":"刷新扫描","save_fields":false,"values":{"action":"scan"}}
	]}`)
	// 游戏在线且待命（idle）时：只显示「开始星结 / 巡回」和「刷新扫描」，不显示「停止巡回」
	write("runtime/status.json", fmt.Sprintf(`{"schema":1,"pid":%d,"runtime":"ready","mods":[{"id":"kogyoku.capture","state":"idle","message":"待命中"}]}`, os.Getpid()))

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
	if !tester.HasExactText("开始星结 / 巡回") || !tester.HasExactText("刷新扫描") {
		t.Fatal("待命时应展示开始星结 / 巡回和刷新扫描")
	}
	if tester.HasExactText("停止巡回") {
		t.Fatal("待命时不应同时展示停止巡回")
	}

	// 切换为巡回中（running）：原地切换为「停止巡回」，隐藏「开始星结 / 巡回」
	write("runtime/status.json", fmt.Sprintf(`{"schema":1,"pid":%d,"runtime":"ready","mods":[{"id":"kogyoku.capture","state":"running","message":"巡回中 · 第 1/3 轮"}]}`, os.Getpid()))
	app.pluginRuntimeAt = time.Time{}
	app.invalidate()
	tester.Frame()
	if !tester.HasExactText("停止巡回") || !tester.HasExactText("刷新扫描") {
		t.Fatal("巡回中应展示停止巡回和刷新扫描")
	}
	if tester.HasExactText("开始星结 / 巡回") {
		t.Fatal("巡回中不应再展示开始星结 / 巡回")
	}

	// 巡回传送切图瞬间（loading）：仍应保持「停止巡回」，不闪回「开始星结 / 巡回」
	write("runtime/status.json", fmt.Sprintf(`{"schema":1,"pid":%d,"runtime":"ready","mods":[{"id":"kogyoku.capture","state":"loading","message":"等待场景加载…"}]}`, os.Getpid()))
	app.pluginRuntimeAt = time.Time{}
	app.invalidate()
	tester.Frame()
	if !tester.HasExactText("停止巡回") {
		t.Fatal("传送加载期间仍应保持停止巡回")
	}
	if tester.HasExactText("开始星结 / 巡回") {
		t.Fatal("传送加载期间不应闪回开始星结 / 巡回")
	}
}

// TestPluginHeaderDoesNotDuplicateRuntimeInfoOnWorldSwitch 回归：切换大世界期间（waiting_world），
// 非星结助手的完整消息已展示在下方「运行信息」栏，顶部状态条只保留状态标签，不再把多行运行信息重复塞进顶栏。
func TestPluginHeaderDoesNotDuplicateRuntimeInfoOnWorldSwitch(t *testing.T) {
	worldSwitchMsg := "等待游戏加载完成\r\n跨图轮采 · 等待切图至 弗利斯城邦（0s）\r\n当前地图已识别的奇波蛋已全部收集 · 已收集 4 · 失败 0"
	cases := []struct {
		modID   string
		running bool
		rt      petModRuntime
		want    string
	}{
		{"kogyoku.world", true, petModRuntime{State: "waiting_world", Message: worldSwitchMsg}, ""},
		{"kogyoku.petbridge", true, petModRuntime{State: "active", Message: "等待进入大世界"}, ""},
		{"kogyoku.world", true, petModRuntime{State: "error", Message: ""}, "请点击顶部「日志目录」查看详情"},
		{"kogyoku.world", false, petModRuntime{State: "failed", Message: "加载失败：缺少依赖"}, "加载失败：缺少依赖"},
		{captureResultsModID, true, petModRuntime{State: "waiting_world", Message: "等待场景加载…"}, ""},
		{captureResultsModID, true, petModRuntime{State: "running", Message: "巡回中 · 第 1/3 轮"}, ""},
	}
	for _, c := range cases {
		if got := modHeaderStatusDetail(c.modID, c.running, c.rt); got != c.want {
			t.Fatalf("modHeaderStatusDetail(%q, %v, %+v) = %q, want %q", c.modID, c.running, c.rt, got, c.want)
		}
	}

	t.Setenv("LOCALAPPDATA", t.TempDir())
	digest := strings.Repeat("e1", 32)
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
	write("runtime/enabled.ini", "[mods]\r\nkogyoku.world=1\r\n")
	write("runtime/mods/kogyoku.world/mod.ini", "[mod]\nid=kogyoku.world\nname=大世界全能助手\nversion=1.0.1\nenabled=true\n")
	write("runtime/status.json", fmt.Sprintf(`{"schema":1,"pid":%d,"runtime":"ready","mods":[{"id":"kogyoku.world","state":"waiting_world","message":%q}]}`, os.Getpid(), worldSwitchMsg))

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

	if !tester.HasExactText("等待进入大世界") {
		t.Fatal("切图期间顶部状态条应展示状态标签「等待进入大世界」")
	}
	if tester.HasExactText("·") {
		t.Fatal("切图期间顶部状态条不应再拼接运行信息明细")
	}
	if !tester.HasText("运行信息") || !tester.HasText("跨图轮采 · 等待切图至 弗利斯城邦（0s）") {
		t.Fatal("下方「运行信息」栏应完整展示切图运行信息")
	}
}

// TestCaptureLiveStatusMovesIntoResultsCard 星结助手顶栏统一只留状态标签，实时运行文案挪入下方「本轮结果」栏。
func TestCaptureLiveStatusMovesIntoResultsCard(t *testing.T) {
	t.Setenv("LOCALAPPDATA", t.TempDir())
	digest := strings.Repeat("e2", 32)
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
	liveText := "首领清次中 · 第 1 轮 · 站点 2/11 · 等待地形加载: 蓝晶刺（今日剩 3/5）"
	write("manifest.json", `{"id":"kogyoku.pets","version":"0.1.0","protocol_version":1,"entry":"KogyokuPetPlugin.exe"}`)
	write("KogyokuPetPlugin.exe", "stub")
	write("runtime/enabled.ini", "[mods]\r\nkogyoku.capture=1\r\n")
	write("runtime/mods/kogyoku.capture/mod.ini", "[mod]\nid=kogyoku.capture\nname=奇波全能星结助手\nversion=0.1.0\nenabled=true\n")
	write("runtime/status.json", fmt.Sprintf(`{"schema":1,"pid":%d,"runtime":"ready","mods":[{"id":"kogyoku.capture","state":"running","message":%q}]}`, os.Getpid(), liveText))
	write("runtime/state/kogyoku.capture/result-1798000001-000001-100001.json",
		`{"schema":1,"id":"1798000001-000001-100001","mode":"boss","state":"running","pass":1,"passes":3,"point":2,"points":11,"rows":[{"name":"蓝晶刺","card":1000009,"state":"passed"}]}`)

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

	if !tester.HasExactText("运行中") {
		t.Fatal("星结助手顶部状态条应展示状态标签「运行中」")
	}
	if tester.HasExactText("·") {
		t.Fatal("星结助手顶部状态条不应再拼接实时进度明细")
	}
	if !tester.HasText("本轮结果") || !tester.HasText("当前：等待地形加载: 蓝晶刺（今日剩 3/5）") {
		t.Fatal("下方「本轮结果」栏应展示去重后的当前实时动作文案")
	}
	if tester.HasText("站点 2/11") {
		t.Fatal("「本轮结果」第二行不应再重复显示已存在于第一行的轮次/站点信息")
	}
}

// TestCaptureRedesignedTabsQuickActionsAndFeedback 验证新版星结助手的 3 页轻量胶囊 Tab、
// 动态主按钮、默认仅展示「残血锁 1 血」、自定义快捷按钮 0~3 上限与空选不回退、when_not 联动隐藏以及点击即时回执。
func TestCaptureRedesignedTabsQuickActionsAndFeedback(t *testing.T) {
	t.Setenv("LOCALAPPDATA", t.TempDir())
	digest := strings.Repeat("e3", 32)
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
	cfgRaw, err := os.ReadFile(`D:\WindowsDev\KogyokuMods\kogyoku.capture\config.ui.json`)
	if err != nil {
		t.Fatalf("read capture config.ui.json: %v", err)
	}
	write("manifest.json", `{"id":"kogyoku.pets","version":"0.1.0","protocol_version":1,"entry":"KogyokuPetPlugin.exe"}`)
	write("KogyokuPetPlugin.exe", "stub")
	write("runtime/enabled.ini", "[mods]\r\nkogyoku.capture=1\r\n")
	write("runtime/mods/kogyoku.capture/mod.ini", "[mod]\nid=kogyoku.capture\nname=奇波全能星结助手\nversion=0.1.0\nenabled=true\n")
	write("runtime/mods/kogyoku.capture/config.ui.json", string(cfgRaw))
	write("runtime/config/kogyoku.capture.ini", "[options]\r\nmode=work\r\n")
	write("runtime/status.json", fmt.Sprintf(`{"schema":1,"pid":%d,"runtime":"ready","mods":[{"id":"kogyoku.capture","state":"idle","message":"大世界已就绪"}]}`, os.Getpid()))

	app := newNativeApp(buildInfo{}, false)
	app.settings.PetPluginPackage = digest
	app.settings.PetPluginEnabled = true
	tester := ui.NewTester(func() {
		ui.Dynamic(func() {
			_ = app.rev.Get()
			app.pluginsPage()
		})
	}, 1160, 860)
	tester.Frame()

	// 1. 首屏：动态主按钮「开始刷工作奇波」、默认只展示「残血锁 1 血」、巡回轮数直接可见、3 个 Tab 均可见，且空闲时不显示「修改即保存」
	for _, want := range []string{"开始刷工作奇波", "残血锁 1 血", "玩法与巡回", "星结卡与保护", "捕捉与高级", "巡回轮数上限", "待命"} {
		if !tester.HasText(want) {
			t.Fatalf("首屏缺少期望内容：%s", want)
		}
	}
	if tester.HasText("修改即保存") {
		t.Fatal("空闲态不应再展示「修改即保存」")
	}
	for _, hidden := range []string{"一键清今日首领", "直飞特殊 / 未图鉴", "快速补星结卡"} {
		if tester.HasText(hidden) {
			t.Fatalf("默认未勾选的顶栏快捷按钮不应显示：%s", hidden)
		}
	}

	// 1.5 点击主按钮「开始刷工作奇波」不应弹出多余的绿色回执条（按钮与状态胶囊自身会切换）
	if err := tester.Click("执行 开始刷工作奇波"); err != nil {
		t.Fatalf("click 开始刷工作奇波: %v", err)
	}
	tester.Frame()
	if tester.HasText("✓ 已触发「开始刷工作奇波」") {
		t.Fatal("启停主按钮成功时不应在下方重复弹出绿色回执条")
	}

	// 2. 点击「残血锁 1 血」开关态按钮：文案切换为已开，且底部出现动态回执条
	if err := tester.Click("执行 残血锁 1 血"); err != nil {
		t.Fatalf("click 残血锁 1 血: %v", err)
	}
	tester.Frame()
	if !tester.HasText("残血锁 1 血 · 已开") || !tester.HasText("✓ 已开启「残血锁 1 血」") {
		t.Fatal("点击残血锁 1 血后应高亮切换文案并显示已开启回执")
	}

	// 3. 切到首领模式：动态主按钮改名「开始首领巡回」，且 boss_clear_all 默认开启时隐藏「巡回轮数上限」
	if err := tester.Click("运行模式 首领巡回"); err != nil {
		t.Fatalf("click 首领巡回: %v", err)
	}
	tester.Frame()
	if !tester.HasText("开始首领巡回") {
		t.Fatal("切到首领巡回后主按钮应动态显示「开始首领巡回」")
	}
	if tester.HasText("巡回轮数上限") {
		t.Fatal("首领巡回默认开启清完今日次数时，巡回轮数上限应自动隐藏")
	}

	// 4. 切到第 3 页「捕捉与高级」：沿用 innerSwap 方向动画，测试自定义顶栏快捷按钮（最多 3 个 + 允许清空为 0 且不回退默认值）
	if err := tester.Click("捕捉与高级"); err != nil {
		t.Fatalf("click 捕捉与高级 tab: %v", err)
	}
	if app.innerDirection != -1 {
		t.Fatalf("向右切换分页应设置 innerDirection=-1，实际 %d", app.innerDirection)
	}
	tester.Advance(300 * time.Millisecond)
	if !tester.HasText("自定义顶栏展示按钮（最多 3 个）") || !tester.HasText("已选 1 / 3") {
		t.Fatal("第 3 页应展示自定义顶栏快捷按钮及已选计数 1 / 3")
	}
	// 再选 2 个（达到 3 个上限）
	if err := tester.Click("自定义顶栏展示按钮（最多 3 个） 一键清今日首领"); err != nil {
		t.Fatalf("select 一键清今日首领: %v", err)
	}
	tester.Frame()
	if err := tester.Click("自定义顶栏展示按钮（最多 3 个） 快速补星结卡"); err != nil {
		t.Fatalf("select 快速补星结卡: %v", err)
	}
	tester.Frame()
	if !tester.HasText("已选 3 / 3") || !tester.HasText("一键清今日首领") || !tester.HasText("快速补星结卡") {
		t.Fatal("勾选至 3 个后顶栏应同步显示所选快捷按钮")
	}
	// 再点第 4 个应触发上限提示而不超过 3 个
	if err := tester.Click("自定义顶栏展示按钮（最多 3 个） 手动清理缓存"); err != nil {
		t.Fatalf("select 4th button: %v", err)
	}
	tester.Frame()
	if !tester.HasText("最多可选 3 项") || !tester.HasText("已选 3 / 3") {
		t.Fatal("选满 3 个后再点第 4 个应提示上限并维持 3 / 3")
	}
	// 点顶栏「一键清今日首领」应立即展示 ✓ 短态反馈与回执条
	if err := tester.Click("执行 一键清今日首领"); err != nil {
		t.Fatalf("click 一键清今日首领: %v", err)
	}
	tester.Frame()
	if !tester.HasText("✓ 一键清今日首领") || !tester.HasText("✓ 已触发「一键清今日首领」") {
		t.Fatal("点击一次性快捷按钮后按钮与回执条应立即反馈")
	}

	// 全部取消：应允许变为 0 / 3，且不回退默认值
	for _, lbl := range []string{"残血锁 1 血", "一键清今日首领", "快速补星结卡"} {
		if err := tester.Click("自定义顶栏展示按钮（最多 3 个） " + lbl); err != nil {
			t.Fatalf("unselect %s: %v", lbl, err)
		}
		tester.Frame()
	}
	if !tester.HasText("已选 0 / 3") {
		t.Fatal("全部取消后应允许保持 0 / 3，不能回退默认值")
	}

	// 向左切回第 1 页「玩法与巡回」：应反向触发 innerDirection=+1
	if err := tester.Click("玩法与巡回"); err != nil {
		t.Fatalf("click 玩法与巡回 tab: %v", err)
	}
	if app.innerDirection != 1 {
		t.Fatalf("向左切换分页应设置 innerDirection=1，实际 %d", app.innerDirection)
	}
	tester.Advance(300 * time.Millisecond)
	if !tester.HasText("目标与模式") {
		t.Fatal("切回第 1 页后应展示「目标与模式」")
	}
}

// TestSeedKeeperHeaderStatePillAndSeedsJumpButton 验证种子仓托管统一使用第一行状态小胶囊，
// 且「查看种子库」按钮迁移到分组标题行右侧后依然可见并可正常跳转至家园种子页。
func TestSeedKeeperHeaderStatePillAndSeedsJumpButton(t *testing.T) {
	t.Setenv("LOCALAPPDATA", t.TempDir())
	digest := strings.Repeat("e4", 32)
	descriptor := `{
		"schema":1,
		"title":"种子仓托管",
		"fields":[
			{"key":"star_priority","type":"select","group":"种子仓规则","label":"星级优先顺序","default":"high","options":[{"label":"高星优先","value":"high"},{"label":"低星优先","value":"low"}]}
		]
	}`
	writeModConfigFixture(t, digest, seedKeeperModID, descriptor)
	app := newNativeApp(buildInfo{}, false)
	app.settings.PetPluginPackage = digest
	app.settings.PetPluginEnabled = true
	tester := expandModConfig(t, app)

	for _, want := range []string{"运行中", "种子仓规则", "查看种子库"} {
		if !tester.HasText(want) {
			t.Fatalf("种子仓托管页缺少期望内容：%s", want)
		}
	}
	if err := tester.Click("前往烹饪-种子"); err != nil {
		t.Fatalf("点击查看种子库按钮失败: %v", err)
	}
	if app.page.Peek() != nativePageHome || app.homeState.tab != 2 {
		t.Fatalf("点击查看种子库后应跳转至家园-种子页，实际 page=%v tab=%d", app.page.Peek(), app.homeState.tab)
	}
}
