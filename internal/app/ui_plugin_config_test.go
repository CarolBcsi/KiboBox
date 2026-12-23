package app

import (
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func writeModConfigFixture(t *testing.T, digest, modID, descriptor string) string {
	t.Helper()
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
	write("runtime/enabled.ini", "[mods]\r\n"+modID+"=1\r\n")
	write("runtime/mods/"+modID+"/mod.ini", "[mod]\nid="+modID+"\nname=配置测试模组\nversion=1.0.0\ndescription=模组简述。\nenabled=true\n")
	write("runtime/mods/"+modID+"/config.ui.json", descriptor)
	write("runtime/status.json", `{"schema":1,"pid":4242,"runtime":"ready","mods":[{"id":"`+modID+`","state":"active","message":""}]}`)
	return dir
}

func expandModConfig(t *testing.T, app *nativeApp) *ui.Tester {
	t.Helper()
	tester := ui.NewTester(func() {
		ui.Dynamic(func() {
			_ = app.rev.Get()
			app.pluginsPage()
		})
	}, 1100, 1500)
	tester.Frame()
	return tester
}

// TestPluginConfigShowsHeaderGroupDescriptionDefaultsAndActions 覆盖
// config.ui.json 的标题/总说明、字段说明、分组、默认勾选与动作按钮。
func TestPluginConfigShowsHeaderGroupDescriptionDefaultsAndActions(t *testing.T) {
	t.Setenv("LOCALAPPDATA", t.TempDir())
	digest := strings.Repeat("71", 32)
	modID := "test.config"
	descriptor := `{
		"schema":1,
		"title":"测试配置页标题",
		"description":"配置页整段说明，记得先看这里。",
		"fields":[
			{"key":"auto_attack","type":"checkbox","label":"自动秒杀","description":"秒杀说明文字。","default":true},
			{"key":"range_m","type":"integer","label":"搜索半径","description":"半径说明文字。","default":1000,"min":50,"max":50000,"step":1},
			{"key":"gather_items","type":"checkbox","label":"采集物","group":"采集类别","description":"采集说明文字。","default":true},
			{"key":"note","type":"text","label":"备注","group":"采集类别","description":"备注说明文字。","default":"初始","max_length":4}
		],
		"actions":[
			{"id":"start","label":"开始执行","save_fields":true,"values":{"action":"start"}},
			{"id":"stop","label":"停止执行","save_fields":false,"values":{"action":"stop"}}
		]
	}`
	dir := writeModConfigFixture(t, digest, modID, descriptor)
	app := newNativeApp(buildInfo{}, false)
	app.settings.PetPluginPackage = digest
	app.settings.PetPluginEnabled = true
	tester := expandModConfig(t, app)

	for _, want := range []string{
		"配置页整段说明，记得先看这里。",
		"秒杀说明文字。",
		"半径说明文字。",
		"采集类别",
		"采集说明文字。",
		"备注说明文字。",
		"开始执行",
		"停止执行",
	} {
		if !tester.HasText(want) {
			t.Fatalf("缺少配置页内容：%s", want)
		}
	}
	if tester.HasText("修改即保存") {
		t.Fatal("空闲态不应再展示冗余的「修改即保存」提示")
	}

	// 没有 ini 时，默认开启的勾选项必须显示为开。
	for _, key := range []string{"auto_attack", "gather_items"} {
		pos := app.pluginSwitchPos["cfg|"+digest+"|"+modID+"|"+key]
		if pos == nil || pos.Get() < 0.99 {
			t.Fatalf("%s 默认开启，但界面开关没有处于开位置", key)
		}
	}

	// 勾选关闭后写入 true/false 并保留默认值语义。
	if err := tester.Click("选项开关 cfg|" + digest + "|" + modID + "|auto_attack"); err != nil {
		t.Fatalf("点击勾选开关失败: %v", err)
	}
	tester.Advance(250 * time.Millisecond)
	opts := readModOptions(filepath.Join(dir, "runtime", "config", modID+".ini"))
	if opts["auto_attack"] != "false" {
		t.Fatalf("auto_attack=%q，期望 false", opts["auto_attack"])
	}

	// 文本字段提交时裁剪空白并按 max_length 截断。
	if err := tester.Focus("配置文本 备注"); err != nil {
		t.Fatalf("聚焦文本输入失败: %v", err)
	}
	tester.Key(ui.Ctrl, ui.KeyA)
	tester.Type("  超长文本内容  ")
	tester.Key(0, ui.KeyEnter)
	opts = readModOptions(filepath.Join(dir, "runtime", "config", modID+".ini"))
	if opts["note"] != "超长文本" {
		t.Fatalf("note=%q，期望按 max_length 截断为 超长文本", opts["note"])
	}

	// 动作按钮写入动作值并生成新的 revision。
	if err := tester.Click("执行 开始执行"); err != nil {
		t.Fatalf("点击动作按钮失败: %v", err)
	}
	opts = readModOptions(filepath.Join(dir, "runtime", "config", modID+".ini"))
	firstRevision := opts["revision"]
	if opts["action"] != "start" || len(firstRevision) != 32 {
		t.Fatalf("动作写入异常：action=%q revision=%q", opts["action"], firstRevision)
	}
	if err := tester.Click("执行 停止执行"); err != nil {
		t.Fatalf("点击停止按钮失败: %v", err)
	}
	opts = readModOptions(filepath.Join(dir, "runtime", "config", modID+".ini"))
	if opts["action"] != "stop" || opts["revision"] == firstRevision || len(opts["revision"]) != 32 {
		t.Fatalf("停止动作应更新 action 与 revision：%v", opts)
	}
	if opts["note"] != "超长文本" || opts["auto_attack"] != "false" {
		t.Fatalf("save_fields=false 不应破坏已保存字段：%v", opts)
	}
}

// TestPluginConfigOrderedListAddReorderRemove 覆盖 ordered_list 字段：默认顺序展示、上移/下移、
// 移除、追加与清空，并校验写回配置的顺序字符串。
func TestPluginConfigOrderedListAddReorderRemove(t *testing.T) {
	t.Setenv("LOCALAPPDATA", t.TempDir())
	digest := strings.Repeat("74", 32)
	modID := "test.ordered"
	descriptor := `{
		"schema":1,
		"fields":[
			{"key":"crops","type":"ordered_list","label":"目标作物","description":"从上到下优先级由高到低","default":"1,8,6,4","options":[
				{"label":"金麦","value":"1"},
				{"label":"派派","value":"8"},
				{"label":"红茄","value":"6"},
				{"label":"新月薯","value":"4"},
				{"label":"月麻","value":"11"}
			]}
		]
	}`
	dir := writeModConfigFixture(t, digest, modID, descriptor)
	iniPath := filepath.Join(dir, "runtime", "config", modID+".ini")
	app := newNativeApp(buildInfo{}, false)
	app.settings.PetPluginPackage = digest
	app.settings.PetPluginEnabled = true
	tester := expandModConfig(t, app)

	for _, want := range []string{"目标作物", "已选 4 项", "金麦", "派派", "红茄", "新月薯", "添加 月麻"} {
		if !tester.HasText(want) {
			t.Fatalf("ordered_list 缺少渲染内容：%s", want)
		}
	}
	// 不同长度的作物名不能挤动右侧操作按钮：各行的上移/下移/移除按钮必须保持在同一列。
	baseUp, ok := tester.Find("上移 金麦")
	if !ok {
		t.Fatal("找不到第一行上移按钮")
	}
	baseDown, _ := tester.Find("下移 金麦")
	baseRemove, _ := tester.Find("移除 金麦")
	for _, name := range []string{"派派", "红茄", "新月薯"} {
		up, ok := tester.Find("上移 " + name)
		if !ok {
			t.Fatalf("找不到上移按钮：%s", name)
		}
		down, _ := tester.Find("下移 " + name)
		remove, _ := tester.Find("移除 " + name)
		if math.Abs(float64(up.X-baseUp.X)) > 0.5 || math.Abs(float64(down.X-baseDown.X)) > 0.5 || math.Abs(float64(remove.X-baseRemove.X)) > 0.5 {
			t.Fatalf("行 %s 操作按钮未对齐：upX=%.1f(want %.1f) downX=%.1f(want %.1f) removeX=%.1f(want %.1f)",
				name, up.X, baseUp.X, down.X, baseDown.X, remove.X, baseRemove.X)
		}
	}

	// 默认顺序来自 default，首次操作写回 [options]。
	if err := tester.Click("下移 金麦"); err != nil {
		t.Fatalf("点击下移 金麦失败: %v", err)
	}
	tester.Frame()
	opts := readModOptions(iniPath)
	if opts["crops"] != "8,1,6,4" {
		t.Fatalf("下移后 crops=%q, want 8,1,6,4", opts["crops"])
	}

	if err := tester.Click("上移 新月薯"); err != nil {
		t.Fatalf("点击上移 新月薯失败: %v", err)
	}
	tester.Frame()
	opts = readModOptions(iniPath)
	if opts["crops"] != "8,1,4,6" {
		t.Fatalf("上移后 crops=%q, want 8,1,4,6", opts["crops"])
	}

	if err := tester.Click("移除 派派"); err != nil {
		t.Fatalf("点击移除 派派失败: %v", err)
	}
	tester.Frame()
	opts = readModOptions(iniPath)
	if opts["crops"] != "1,4,6" {
		t.Fatalf("移除后 crops=%q, want 1,4,6", opts["crops"])
	}

	if err := tester.Click("添加 派派"); err != nil {
		t.Fatalf("点击添加 派派失败: %v", err)
	}
	tester.Frame()
	opts = readModOptions(iniPath)
	if opts["crops"] != "1,4,6,8" {
		t.Fatalf("添加后 crops=%q, want 1,4,6,8", opts["crops"])
	}

	if err := tester.Click("清空 目标作物"); err != nil {
		t.Fatalf("点击清空列表失败: %v", err)
	}
	tester.Frame()
	opts = readModOptions(iniPath)
	if opts["crops"] != "" {
		t.Fatalf("清空后 crops=%q, want empty", opts["crops"])
	}
	if !tester.HasText("列表为空") {
		t.Fatal("清空后未显示空列表提示")
	}
}

// TestPluginConfigOrderedListExcludeFieldHidesTargetCrops 覆盖兜底列表 exclude_field：
// 已在目标作物中的作物不在兜底列表的已选项和可添加项里重复出现；从目标移除后恢复可选。
func TestPluginConfigOrderedListExcludeFieldHidesTargetCrops(t *testing.T) {
	t.Setenv("LOCALAPPDATA", t.TempDir())
	digest := strings.Repeat("75", 32)
	modID := "test.ordered.exclude"
	options := `[
		{"label":"金麦","value":"1"},
		{"label":"派派","value":"8"},
		{"label":"红茄","value":"6"},
		{"label":"月麻","value":"11"}
	]`
	descriptor := `{
		"schema":1,
		"fields":[
			{"key":"target_crops","type":"ordered_list","label":"目标作物","default":"1,8","options":` + options + `},
			{"key":"fallback_crops","type":"ordered_list","label":"兜底作物","default":"","exclude_field":"target_crops","options":` + options + `}
		]
	}`
	dir := writeModConfigFixture(t, digest, modID, descriptor)
	iniPath := filepath.Join(dir, "runtime", "config", modID+".ini")
	if err := os.MkdirAll(filepath.Dir(iniPath), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(iniPath, []byte("[options]\r\ntarget_crops=1,8\r\nfallback_crops=1,6\r\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	app := newNativeApp(buildInfo{}, false)
	app.settings.PetPluginPackage = digest
	app.settings.PetPluginEnabled = true
	tester := expandModConfig(t, app)

	if _, ok := tester.Find("移除 红茄"); !ok {
		t.Fatal("兜底列表应显示未与目标重复的红茄")
	}
	if _, ok := tester.Find("添加 派派"); ok {
		t.Fatal("已在目标中的派派不应出现在兜底可添加列表")
	}
	if _, ok := tester.Find("添加 金麦"); ok {
		t.Fatal("已在目标中的金麦不应出现在兜底可添加列表")
	}
	if _, ok := tester.Find("添加 月麻"); !ok {
		t.Fatal("未在目标中的月麻应可添加到兜底列表")
	}

	// 移除兜底里的红茄后，保存结果应为空，证明兜底列表里与目标重复的金麦也被过滤掉了。
	if err := tester.Click("移除 红茄"); err != nil {
		t.Fatalf("移除兜底红茄失败: %v", err)
	}
	tester.Frame()
	opts := readModOptions(iniPath)
	if opts["fallback_crops"] != "" {
		t.Fatalf("fallback_crops=%q, want empty（与目标重复的金麦不应保留）", opts["fallback_crops"])
	}

	// 从目标移除派派后，兜底列表应重新出现派派可选。
	if err := tester.Click("移除 派派"); err != nil {
		t.Fatalf("移除目标派派失败: %v", err)
	}
	tester.Frame()
	if _, ok := tester.Find("添加 派派"); !ok {
		t.Fatal("从目标移除派派后，兜底列表应恢复可选")
	}
}

// TestPluginConfigNumberInputSupportsValuesBeyondPresets 覆盖 range_m 超过 10000
// 以及非预设值的显示与直接输入。
func TestPluginConfigNumberInputSupportsValuesBeyondPresets(t *testing.T) {
	t.Setenv("LOCALAPPDATA", t.TempDir())
	digest := strings.Repeat("72", 32)
	modID := "test.range"
	descriptor := `{
		"schema":1,
		"fields":[
			{"key":"range_m","type":"integer","label":"大地图距离","description":"范围 1 到 50000。","default":5000,"min":1,"max":50000,"step":1}
		]
	}`
	dir := writeModConfigFixture(t, digest, modID, descriptor)
	iniPath := filepath.Join(dir, "runtime", "config", modID+".ini")
	if err := os.MkdirAll(filepath.Dir(iniPath), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(iniPath, []byte("[options]\r\nrange_m=20000\r\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	app := newNativeApp(buildInfo{}, false)
	app.settings.PetPluginPackage = digest
	app.settings.PetPluginEnabled = true
	tester := expandModConfig(t, app)

	if !tester.HasText("20000") {
		t.Fatalf("非预设值 20000 没有显示出来")
	}
	// 预设仍然保留，点击 5k 仍能写入。
	if err := tester.Click("5k"); err != nil {
		t.Fatalf("预设档位不可点：%v", err)
	}
	opts := readModOptions(iniPath)
	if opts["range_m"] != "5000" {
		t.Fatalf("点击 5k 后 range_m=%q", opts["range_m"])
	}

	// 直接输入 50000。
	if err := tester.Click("修改 大地图距离，当前 5000"); err != nil {
		t.Fatalf("进入数值输入失败：%v", err)
	}
	tester.Frame()
	if err := tester.Focus("数值输入 大地图距离"); err != nil {
		t.Fatalf("聚焦数值输入失败：%v", err)
	}
	tester.Key(ui.Ctrl, ui.KeyA)
	tester.Type("50000")
	tester.Key(0, ui.KeyEnter)
	opts = readModOptions(iniPath)
	if opts["range_m"] != "50000" {
		t.Fatalf("直接输入后 range_m=%q，期望 50000", opts["range_m"])
	}
	if !tester.HasText("50000") {
		t.Fatalf("输入后界面没有显示 50000")
	}
}

// TestPluginConfigUidDisplayCompatDescriptor 覆盖未自带 config.ui.json 的第三方
// uid.display 模组：应使用内置兼容配置页，读写原版管理器的 mode/custom_uid/name_enabled/custom_name。
func TestPluginConfigUidDisplayCompatDescriptor(t *testing.T) {
	t.Setenv("LOCALAPPDATA", t.TempDir())
	digest := strings.Repeat("75", 32)
	modID := "uid.display"
	dir := writeModConfigFixture(t, digest, modID, `{"schema":1,"fields":[{"key":"dummy","type":"text","label":"dummy"}]}`)
	if err := os.Remove(filepath.Join(dir, "runtime", "mods", modID, "config.ui.json")); err != nil {
		t.Fatal(err)
	}
	app := newNativeApp(buildInfo{}, false)
	app.settings.PetPluginPackage = digest
	app.settings.PetPluginEnabled = true
	tester := expandModConfig(t, app)

	for _, want := range []string{
		"UID 显示模式", "原始显示", "隐藏 UID", "自定义 UID",
		"自定义玩家名称", "执行 恢复原始显示",
	} {
		if !tester.HasText(want) {
			t.Fatalf("缺少 UID 配置页内容：%s", want)
		}
	}
	if tester.HasText("该模组无需额外配置") {
		t.Fatalf("uid.display 不应显示为无需配置")
	}
	if tester.HasText("显示名称") {
		t.Fatalf("未开启自定义名称时不应显示名称输入项")
	}

	if err := tester.Click("自定义 UID"); err != nil {
		t.Fatalf("切换自定义 UID 失败：%v", err)
	}
	tester.Advance(200 * time.Millisecond)
	if err := tester.Focus("配置文本 自定义 UID"); err != nil {
		t.Fatalf("聚焦自定义 UID 输入失败：%v", err)
	}
	tester.Key(ui.Ctrl, ui.KeyA)
	tester.Type("000123")
	tester.Key(0, ui.KeyEnter)
	tester.Advance(200 * time.Millisecond)

	if err := tester.Click("选项开关 cfg|" + digest + "|" + modID + "|name_enabled"); err != nil {
		t.Fatalf("开启自定义玩家名称失败：%v", err)
	}
	tester.Advance(200 * time.Millisecond)
	if !tester.HasText("显示名称") {
		t.Fatalf("开启自定义玩家名称后应显示名称输入项")
	}
	if err := tester.Focus("配置文本 显示名称"); err != nil {
		t.Fatalf("聚焦显示名称输入失败：%v", err)
	}
	tester.Type("小玉")
	tester.Key(0, ui.KeyEnter)
	tester.Advance(200 * time.Millisecond)

	iniPath := filepath.Join(dir, "runtime", "config", modID+".ini")
	opts := readModOptions(iniPath)
	if opts["mode"] != "custom" || opts["custom_uid"] != "000123" || opts["name_enabled"] != "true" || opts["custom_name"] != "小玉" {
		t.Fatalf("uid.display 配置写入异常：%v", opts)
	}

	if err := tester.Click("执行 恢复原始显示"); err != nil {
		t.Fatalf("点击恢复原始显示失败：%v", err)
	}
	tester.Advance(200 * time.Millisecond)
	opts = readModOptions(iniPath)
	if opts["mode"] != "original" || opts["name_enabled"] != "false" {
		t.Fatalf("恢复原始显示写入异常：%v", opts)
	}
}

// TestPluginConfigHotkeyWritesModifiers 覆盖热键字段的修饰键读写。
func TestPluginConfigHotkeyWritesModifiers(t *testing.T) {
	t.Setenv("LOCALAPPDATA", t.TempDir())
	digest := strings.Repeat("73", 32)
	modID := "test.hotkey"
	descriptor := `{
		"schema":1,
		"fields":[
			{"key":"toggle_hotkey","type":"hotkey","label":"切换显示","default":{"key":118,"control":true,"alt":false,"shift":false}}
		]
	}`
	dir := writeModConfigFixture(t, digest, modID, descriptor)
	app := newNativeApp(buildInfo{}, false)
	app.settings.PetPluginPackage = digest
	app.settings.PetPluginEnabled = true
	tester := expandModConfig(t, app)

	sigKey := digest + "|" + modID + "|toggle_hotkey"
	sig := app.pluginHotkeySigs[sigKey]
	if sig == nil {
		t.Fatal("热键信号未创建")
	}
	sig.Set(ui.KeyShortcut{Mods: ui.Ctrl | ui.Shift, Key: ui.Key(0x4B)})
	tester.Frame()
	tester.Frame()
	opts := readModOptions(filepath.Join(dir, "runtime", "config", modID+".ini"))
	if opts["toggle_hotkey_vk"] != "75" || opts["toggle_hotkey_ctrl"] != "true" ||
		opts["toggle_hotkey_alt"] != "false" || opts["toggle_hotkey_shift"] != "true" {
		t.Fatalf("热键修饰键写入异常：%v", opts)
	}
}

// TestModOptionsUTF16Compatibility 验证官方 UTF-16 BOM 配置可读，写回也保持 UTF-16 BOM。
func TestModOptionsUTF16Compatibility(t *testing.T) {
	t.Setenv("LOCALAPPDATA", t.TempDir())
	digest := strings.Repeat("74", 32)
	dir := writeModConfigFixture(t, digest, "test.utf16", `{"schema":1,"fields":[{"key":"range_m","type":"integer","label":"范围","min":1,"max":50000,"step":1}]}`)
	iniPath := filepath.Join(dir, "runtime", "config", "test.utf16.ini")
	if err := os.MkdirAll(filepath.Dir(iniPath), 0o700); err != nil {
		t.Fatal(err)
	}
	text := "[options]\r\nrange_m=20000\r\nother_key=keep\r\n[other]\r\nignored=1\r\n"
	raw := []byte{0xff, 0xfe}
	for _, r := range text {
		raw = append(raw, byte(r), byte(r>>8))
	}
	if err := os.WriteFile(iniPath, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	opts := readModOptions(iniPath)
	if opts["range_m"] != "20000" || opts["other_key"] != "keep" {
		t.Fatalf("UTF-16 配置读取失败：%v", opts)
	}
	if _, ok := opts["ignored"]; ok {
		t.Fatalf("不应读取 [other] 段的键：%v", opts)
	}
	if err := writeModOption(digest, "test.utf16", "range_m", "50000"); err != nil {
		t.Fatal(err)
	}
	written, err := os.ReadFile(iniPath)
	if err != nil {
		t.Fatal(err)
	}
	if len(written) < 2 || written[0] != 0xff || written[1] != 0xfe {
		t.Fatalf("写回文件缺少 UTF-16LE BOM")
	}
	opts = readModOptions(iniPath)
	if opts["range_m"] != "50000" || opts["other_key"] != "keep" {
		t.Fatalf("写回后配置异常：%v", opts)
	}
}

func TestPetModConfigFieldHelpers(t *testing.T) {
	if on, ok := petModCheckboxValue("", true); !on || !ok {
		t.Fatal("空勾选值应回落到默认 true")
	}
	if on, ok := petModCheckboxValue("0", true); on || !ok {
		t.Fatal("已保存的 0 应覆盖默认 true")
	}
	if on, ok := petModCheckboxValue("bogus", true); !on || ok {
		t.Fatal("无效值应回落默认并标记 invalid")
	}
	field := petModField{Key: "range_m", Type: "integer", Min: 50, Max: 10000, Step: 50}
	if got := petModFieldPresets(field); len(got) != 4 {
		t.Fatalf("range_m 预设档位=%v", got)
	}
	field.Max = 3000
	if got := petModFieldPresets(field); len(got) != 2 || got[0] != 1000 || got[1] != 3000 {
		t.Fatalf("超出范围的预设应被过滤：%v", got)
	}
	textField := petModField{Key: "note", Type: "text", MaxLength: 3}
	if got := normalizeModText("  abcdef\r\n", textField); got != "abc" {
		t.Fatalf("文本截断=%q", got)
	}
}

// TestPluginConfigLongSelectUsesSearchableDropdown 验证选项超过 10 个的 select 渲染为可搜索滚动下拉框，
// 不再展开成铺满页面的胶囊墙，且搜索筛选与点击写回 ini 正常。
func TestPluginConfigLongSelectUsesSearchableDropdown(t *testing.T) {
	t.Setenv("LOCALAPPDATA", t.TempDir())
	digest := strings.Repeat("75", 32)
	modID := "test.longselect"
	descriptor := `{
		"schema":1,
		"fields":[
			{"key":"kibo_series_1","type":"select","label":"指定击杀系列 1","default":"none","options":[
				{"value":"none","label":"不指定"},
				{"value":"500043","label":"蝴蝶·小浮蝶"},
				{"value":"500132","label":"嘟噜"},
				{"value":"500133","label":"苗鸡、菜鸡"},
				{"value":"500134","label":"椒鸡、辣鸡"},
				{"value":"500135","label":"蒜绒、蒜鸟"},
				{"value":"500136","label":"目绒兔"},
				{"value":"500137","label":"菇噜噜"},
				{"value":"500138","label":"火灵仔"},
				{"value":"500139","label":"风灵仔"},
				{"value":"500201,500202","label":"爆爆鲨、烈猛鲨、猎燃狂鲨"}
			]}
		]
	}`
	dir := writeModConfigFixture(t, digest, modID, descriptor)
	app := newNativeApp(buildInfo{}, false)
	app.settings.PetPluginPackage = digest
	app.settings.PetPluginEnabled = true
	tester := expandModConfig(t, app)

	if tester.HasText("爆爆鲨、烈猛鲨、猎燃狂鲨") {
		t.Fatal("长列表 select 未收起为下拉框，默认已把全部选项铺在页面上")
	}
	if !tester.HasText("不指定") {
		t.Fatal("下拉框触发按钮未显示默认值 不指定")
	}
	if err := tester.Click("下拉选择 指定击杀系列 1"); err != nil {
		t.Fatalf("点击下拉框触发按钮失败: %v", err)
	}
	tester.Frame()
	if _, ok := tester.Find("plugin-select-popover"); !ok {
		t.Fatal("点击下拉框后未弹出 plugin-select-popover")
	}
	// Escape 必须能关闭弹层（回归：防止 open.Get() 重建外层 Dynamic 把信号重置回 true）。
	tester.Key(0, ui.KeyEscape)
	tester.Advance(300 * time.Millisecond)
	if _, ok := tester.Find("plugin-select-popover"); ok {
		t.Fatal("按 Escape 后下拉弹层仍未关闭")
	}
	// 重新打开并模拟轮询 invalidate 后，点击外部空白处也必须能关闭。
	if err := tester.Click("下拉选择 指定击杀系列 1"); err != nil {
		t.Fatalf("Escape 关闭后重新打开下拉框失败: %v", err)
	}
	tester.Advance(300 * time.Millisecond)
	app.invalidate()
	tester.Advance(300 * time.Millisecond)
	tester.ClickAt(ui.Point{X: 100, Y: 100})
	tester.Advance(300 * time.Millisecond)
	if _, ok := tester.Find("plugin-select-popover"); ok {
		t.Fatal("轮询刷新后点击外部空白处未能关闭下拉弹层")
	}
	// 再次打开并验证搜索筛选与选择写回。
	if err := tester.Click("下拉选择 指定击杀系列 1"); err != nil {
		t.Fatalf("空白关闭后重新打开下拉框失败: %v", err)
	}
	tester.Advance(300 * time.Millisecond)
	if err := tester.Focus("搜索选项"); err != nil {
		t.Fatalf("聚焦下拉搜索框失败: %v", err)
	}
	tester.Type("狂鲨")
	tester.Frame()
	if tester.HasText("蝴蝶·小浮蝶") {
		t.Fatal("搜索 狂鲨 后仍显示不匹配的 蝴蝶·小浮蝶")
	}
	if err := tester.Click("指定击杀系列 1 爆爆鲨、烈猛鲨、猎燃狂鲨"); err != nil {
		t.Fatalf("选择筛选后的选项失败: %v", err)
	}
	tester.Advance(300 * time.Millisecond)
	if _, ok := tester.Find("plugin-select-popover"); ok {
		t.Fatal("选中选项后下拉弹层未关闭")
	}
	opts := readModOptions(filepath.Join(dir, "runtime", "config", modID+".ini"))
	if opts["kibo_series_1"] != "500201,500202" {
		t.Fatalf("kibo_series_1=%q，期望 500201,500202", opts["kibo_series_1"])
	}
	if !tester.HasText("爆爆鲨、烈猛鲨、猎燃狂鲨") {
		t.Fatal("选中后触发按钮未显示新选项")
	}
}
