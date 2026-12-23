package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// TestPluginsTopTabAndSettingsJump 验证顶栏可切入「插件」双栏页，
// 且「设置 → 插件」点击「前往插件工作台」会自动关闭设置弹窗并跳转到顶部「插件」页。
func TestPluginsTopTabAndSettingsJump(t *testing.T) {
	t.Setenv("LOCALAPPDATA", t.TempDir())
	digest := strings.Repeat("88", 32)
	installFakePluginWithMods(t, digest)

	app := newNativeApp(buildInfo{Version: "0.4.0", Display: "0.4.0"}, false)
	app.settings.DataSyncNoticeShown = true
	app.settings.PetPluginPackage = digest
	app.settings.PetPluginEnabled = true

	tt := ui.NewTester(func() { app.view() }, 1200, 760)
	tt.Frame()

	// 1. 顶栏点击「插件」切换到独立工作台
	if err := tt.Click("插件"); err != nil {
		t.Fatalf("click top tab 插件: %v", err)
	}
	tt.Frame()
	if app.page.Peek() != nativePagePlugins {
		t.Fatalf("page=%v, want nativePagePlugins", app.page.Peek())
	}
	if !tt.HasText("游戏运行时已连接") || !tt.HasText("等待小玉请求") {
		t.Fatalf("插件工作台未展示运行时连接状态与实时消息")
	}

	// 2. 切回首页，再打开设置 → 插件，点击「前往插件工作台」跳转回顶部插件页并关闭设置弹窗
	app.setPage(nativePagePets)
	app.settingsTab = settingsPagePlugins
	app.openSettings()
	tt.Frame()
	tt.Advance(450 * time.Millisecond)
	if !app.settingsOpen.Peek() {
		t.Fatal("settings dialog did not open")
	}
	if err := tt.Click("前往插件工作台"); err != nil {
		t.Fatalf("click 前往插件工作台: %v", err)
	}
	tt.Frame()
	if app.settingsOpen.Peek() {
		t.Fatal("clicking 前往插件工作台 should close settings dialog")
	}
	if app.page.Peek() != nativePagePlugins {
		t.Fatalf("page=%v, want nativePagePlugins after jump", app.page.Peek())
	}
}

// TestPluginsWorkbenchConditionalAndAdvancedFields 验证双栏工作台中
// actions_position=top、when 条件显隐、advanced 高级折叠及外部模组分组。
func TestPluginsWorkbenchConditionalAndAdvancedFields(t *testing.T) {
	t.Setenv("LOCALAPPDATA", t.TempDir())
	digest := strings.Repeat("99", 32)
	modID := captureResultsModID
	descriptor := `{
		"schema":1,
		"actions_position":"top",
		"fields":[
			{"key":"mode","type":"select","label":"运行模式","group":"第一步 · 选择玩法","default":"nearby","options":[
				{"value":"nearby","label":"附近星结"},
				{"value":"boss","label":"首领巡回"},
				{"value":"work","label":"工作奇波"},
				{"value":"route","label":"全图巡回"}
			]},
			{"key":"kill_normal","type":"checkbox","label":"击杀普通首领刷新","group":"第一步 · 选择玩法","default":true,"when":{"mode":["boss"]}},
			{"key":"debug_mode","type":"checkbox","label":"调试日志","group":"高级","default":false,"advanced":true}
		],
		"actions":[
			{"id":"start","label":"开始星结 / 巡回","save_fields":true,"values":{"action":"start"}},
			{"id":"stop","label":"停止","save_fields":false,"values":{"action":"stop"}}
		]
	}`
	dir := writeModConfigFixture(t, digest, modID, descriptor)
	// 标记为外部模组，并写入一条实机运行消息
	marker := filepath.Join(dir, "runtime", "mods", modID, petPluginExternalMarker)
	if err := os.WriteFile(marker, []byte("1"), 0o600); err != nil {
		t.Fatal(err)
	}
	statusPath := filepath.Join(dir, "runtime", "status.json")
	if err := os.WriteFile(statusPath, []byte(`{"schema":1,"pid":4242,"runtime":"ready","mods":[{"id":"`+modID+`","state":"active","message":"首领巡回中 3/12"}]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	resultDir := filepath.Join(dir, "runtime", "state", modID)
	if err := os.MkdirAll(resultDir, 0o700); err != nil {
		t.Fatal(err)
	}
	for name, data := range map[string]string{
		"result-1797933600-000001-000001.json": `{"schema":1,"id":"1797933600-000001-000001","mode":"work","job":11,"threshold":80,"state":"stopped","rows":[{"name":"嘻哈蝠","card":1000004,"score":79,"state":"released","detail":"已确认离库"}],"events":[{"detail":"服务器确认出卡"}]}`,
		"result-1797933500-000001-000001.json": `{"schema":1,"id":"1797933500-000001-000001","mode":"nearby","state":"completed","rows":[]}`,
	} {
		if err := os.WriteFile(filepath.Join(resultDir, name), []byte(data), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	app := newNativeApp(buildInfo{}, false)
	app.settings.PetPluginPackage = digest
	app.settings.PetPluginEnabled = true

	tt := ui.NewTester(func() {
		ui.Dynamic(func() {
			_ = app.rev.Get()
			app.pluginsPage()
		})
	}, 1180, 900)
	tt.Frame()

	for _, want := range []string{"外部模组", "运行中", "开始星结 / 巡回", "停止", "第一步 · 选择玩法"} {
		if !tt.HasText(want) {
			t.Fatalf("缺少工作台内容：%s", want)
		}
	}
	if !tt.HasText("首领巡回中 3/12") {
		t.Fatal("星结助手的实时状态应展示在「本轮结果」栏内")
	}
	const resultRow = "嘻哈蝠 · 闪耀 · 79 分 · 已放生 · 已确认离库"
	if !tt.HasText("锻造 ≥80 · 已停止 · 已抓 1 · 达标 0 · 保护保留 0 · 已放生 1") || tt.HasText(resultRow) {
		t.Fatal("收起时只应显示本轮汇总")
	}
	if err := tt.Click("查看详情 ▸"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText(resultRow) {
		t.Fatal("展开后应显示已停止轮次的逐只结果")
	}
	for _, step := range []struct{ button, want string }{
		{"过程记录", "服务器确认出卡"},
		{"查看上一轮", "附近星结 · 已完成 · 已抓 0 · 保护保留 0 · 已放生 0"},
		{"返回本轮", "服务器确认出卡"},
	} {
		if err := tt.Click(step.button); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
		if !tt.HasText(step.want) {
			t.Fatalf("点击 %s 后没有显示 %s", step.button, step.want)
		}
	}
	if err := tt.Click("收起详情 ▾"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	// 默认 mode=nearby 时，boss 专属选项与高级项均应隐藏
	if tt.HasText("击杀普通首领刷新") {
		t.Fatal("nearby 模式下不应展示 boss 专属字段")
	}
	if tt.HasText("调试日志") {
		t.Fatal("默认折叠态不应展示高级字段")
	}

	// 切换到「首领巡回」后应立刻显示 boss 专属项
	if err := tt.Click("运行模式 首领巡回"); err != nil {
		t.Fatalf("切换首领巡回失败: %v", err)
	}
	tt.Frame()
	if !tt.HasText("击杀普通首领刷新") {
		t.Fatal("切到首领巡回后未显示击杀普通首领刷新")
	}

	// 展开高级设置
	if err := tt.Click("切换高级设置"); err != nil {
		t.Fatalf("展开高级设置失败: %v", err)
	}
	tt.Frame()
	if !tt.HasText("调试日志") {
		t.Fatal("展开高级设置后未显示调试日志")
	}
}

// TestPluginsPageRestoresEnabledModsWithoutStaleCache 回归：启动首帧先读到退出前被写 0 的 enabled.ini，
// 随后 restorePetPluginModsOnLaunch 恢复配置，以及 status.json 已运行但 enabled.ini 尚滞后时，
// 顶栏计数与右侧工作台不得出现“左侧运行中、右侧却显示已停用”的分裂状态。
func TestPluginsPageRestoresEnabledModsWithoutStaleCache(t *testing.T) {
	t.Setenv("LOCALAPPDATA", t.TempDir())
	digest := strings.Repeat("aa", 32)
	installFakePluginWithMods(t, digest)
	dir, err := petPluginPackageDir(configRoot(), digest)
	if err != nil {
		t.Fatal(err)
	}
	runtimeDir := filepath.Join(dir, "runtime")
	// 模拟退出时写全 0，但备份了 enabled.saved.ini
	if err := os.WriteFile(filepath.Join(runtimeDir, "enabled.ini"), []byte("[mods]\r\nkogyoku.petbridge=0\r\nkibo.hudrange=0\r\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(runtimeDir, petSavedEnabledModsName), []byte("[mods]\r\nkogyoku.petbridge=1\r\nkibo.hudrange=0\r\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	app := newNativeApp(buildInfo{}, false)
	app.settings.PetPluginPackage = digest
	app.settings.PetPluginEnabled = true

	tt := ui.NewTester(func() {
		ui.Dynamic(func() {
			_ = app.rev.Get()
			app.pluginsPage()
		})
	}, 1180, 760)
	// 首帧：即使 enabled.ini 还没恢复，status.json 里 kogyoku.petbridge 是 active，右侧应直接显示数据同步设置而非“已停用”
	tt.Frame()
	if tt.HasText("该模组当前已停用") {
		t.Fatal("左侧运行中时，右侧不应显示已停用")
	}
	if !tt.HasText("已启用 1 / 2 个模组") || !tt.HasText("后台实时同步") {
		t.Fatal("右侧未按真实运行态展示数据同步设置与已启用计数")
	}

	// 启动恢复 enabled.saved.ini 后，loadPetPluginMods 缓存必须自动失效拿到最新 Enabled=true
	app.restorePetPluginModsOnLaunch()
	mods := app.loadPetPluginMods(digest)
	foundEnabled := false
	for _, m := range mods {
		if m.ID == "kogyoku.petbridge" && m.Enabled {
			foundEnabled = true
		}
	}
	if !foundEnabled {
		t.Fatalf("restorePetPluginModsOnLaunch 后模组缓存未刷新: %+v", mods)
	}
}

// TestPluginsWorkbenchChecklistField 验证通用 checklist 分组多选清单控件：
// 读取 state/<modID>/catalog.json、单选具体项、全选本类与清空已选。
func TestPluginsWorkbenchChecklistField(t *testing.T) {
	t.Setenv("LOCALAPPDATA", t.TempDir())
	digest := strings.Repeat("bb", 32)
	modID := "ext.gather"
	descriptor := `{
		"schema":1,
		"fields":[
			{"key":"selected_items","type":"checklist","label":"物资精准清单","source":"catalog.json","description":"按大类或具体物资勾选"}
		]
	}`
	dir := writeModConfigFixture(t, digest, modID, descriptor)
	stateDir := filepath.Join(dir, "runtime", "state", modID)
	if err := os.MkdirAll(stateDir, 0o700); err != nil {
		t.Fatal(err)
	}
	catalogJSON := `{
		"schema":1,
		"map_name":"新芽山谷",
		"groups":[
			{"id":"ores","name":"矿石与石材","items":[
				{"id":"风铜矿","label":"风铜矿","meta":"剩余 12 处"},
				{"id":"尘石","label":"尘石","meta":"剩余 25 处"}
			]},
			{"id":"wood","name":"树木与灌木","items":[
				{"id":"软木","label":"软木","meta":"剩余 18 处"}
			]}
		]
	}`
	if err := os.WriteFile(filepath.Join(stateDir, "catalog.json"), []byte(catalogJSON), 0o600); err != nil {
		t.Fatal(err)
	}

	app := newNativeApp(buildInfo{}, false)
	app.settings.PetPluginPackage = digest
	app.settings.PetPluginEnabled = true

	tt := ui.NewTester(func() {
		ui.Dynamic(func() {
			_ = app.rev.Get()
			app.pluginsPage()
		})
	}, 1180, 960)
	tt.Frame()

	for _, want := range []string{"物资精准清单", "新芽山谷", "矿石与石材", "风铜矿", "剩余 12 处", "树木与灌木", "软木"} {
		if !tt.HasText(want) {
			t.Fatalf("checklist 缺少渲染内容：%s", want)
		}
	}

	// 单选风铜矿
	if err := tt.Click("勾选 风铜矿"); err != nil {
		t.Fatalf("click 风铜矿: %v", err)
	}
	tt.Frame()
	opts := readModOptions(filepath.Join(dir, "runtime", "config", modID+".ini"))
	if opts["selected_items"] != "风铜矿" {
		t.Fatalf("selected_items=%q, want 风铜矿", opts["selected_items"])
	}

	// 全选「矿石与石材」大类
	if err := tt.Click("全选本类 矿石与石材"); err != nil {
		t.Fatalf("click 全选本类: %v", err)
	}
	tt.Frame()
	opts = readModOptions(filepath.Join(dir, "runtime", "config", modID+".ini"))
	if opts["selected_items"] != "尘石,风铜矿" {
		t.Fatalf("selected_items=%q, want 尘石,风铜矿", opts["selected_items"])
	}

	// 清空已选
	if err := tt.Click("清空 物资精准清单"); err != nil {
		t.Fatalf("click 清空已选: %v", err)
	}
	tt.Frame()
	opts = readModOptions(filepath.Join(dir, "runtime", "config", modID+".ini"))
	if opts["selected_items"] != "" {
		t.Fatalf("selected_items=%q, want empty", opts["selected_items"])
	}

	// 路径穿越校验
	if p := resolveModChecklistPath(digest, modID, "../secret.json"); p != "" {
		t.Fatalf("path traversal should be rejected, got %q", p)
	}
}

func TestPluginsPageToastNoVerticalShift(t *testing.T) {
	t.Setenv("LOCALAPPDATA", t.TempDir())
	digest := strings.Repeat("aa", 32)
	installFakePluginWithMods(t, digest)

	app := newNativeApp(buildInfo{}, false)
	app.settings.PetPluginPackage = digest
	app.settings.PetPluginEnabled = true
	app.settings.PetPluginGameDir = t.TempDir()

	tt := ui.NewTester(func() {
		ui.Dynamic(func() {
			_ = app.rev.Get()
			app.pluginsPage()
		})
		app.toastOverlay()
	}, 1180, 960)
	tt.Frame()

	before, ok := tt.Find("选择模组 奇波/家园数据采集")
	if !ok {
		t.Fatal("未找到左侧模组按钮")
	}
	yBefore := before.Y

	// 插件页操作提示已改为全局 Toast 覆盖层（见 setPetPluginModEnabled /
	// switchPetGameRegion）。Toast 走 Overlay 不占页面布局，提示出现不应挤动按钮。
	app.pushToast(ToastItem{
		Key:      "plugin-mod-toggle",
		Level:    ToastInfo,
		Title:    "kogyoku.petbridge 已启用",
		Subtitle: "约 0.5 秒内生效",
	})
	app.invalidate()
	tt.Frame()

	if len(app.toasts) == 0 || app.toasts[0].item.Title != "kogyoku.petbridge 已启用" {
		t.Fatalf("应以 Toast 显示操作提示, toasts=%+v", app.toasts)
	}
	if !tt.HasText("kogyoku.petbridge 已启用") {
		t.Fatal("Toast 应渲染在覆盖层")
	}
	after, ok := tt.Find("选择模组 奇波/家园数据采集")
	if !ok {
		t.Fatal("显示提示后未找到左侧模组按钮")
	}
	if after.Y != yBefore {
		t.Fatalf("显示操作提示后左侧模组 Y 坐标抖动：before=%.1f after=%.1f", yBefore, after.Y)
	}
}

// TestPluginsWorkbenchChecklistCollapsibleToggleGroups 验证带大类开关与默认折叠的 checklist 一体化交互：
// 默认折叠大类 -> 点击展开下拉具体项 -> 全类态取消单项转精准筛选 -> 拨动大类开关一键启停。
func TestPluginsWorkbenchChecklistCollapsibleToggleGroups(t *testing.T) {
	t.Setenv("LOCALAPPDATA", t.TempDir())
	digest := strings.Repeat("cc", 32)
	modID := "ext.gather2"
	descriptor := `{
		"schema":1,
		"fields":[
			{
				"key":"selected_items",
				"type":"checklist",
				"label":"按大类或具体物资勾选",
				"source":"catalog.json",
				"default_collapsed":true,
				"groups":[
					{"id":"plants","label":"花草与果蔬","description":"野外花草与果实","toggle_key":"cat_plants","default":true},
					{"id":"wood","label":"树木与灌木","description":"灌木与原木","toggle_key":"cat_wood","default":false}
				]
			}
		]
	}`
	dir := writeModConfigFixture(t, digest, modID, descriptor)
	stateDir := filepath.Join(dir, "runtime", "state", modID)
	if err := os.MkdirAll(stateDir, 0o700); err != nil {
		t.Fatal(err)
	}
	catalogJSON := `{
		"schema":1,
		"map_name":"弗利斯城邦",
		"groups":[
			{"id":"plants","name":"花草与果蔬","items":[
				{"id":"清月果","label":"清月果","meta":"剩余 12 处"},
				{"id":"金露花","label":"金露花","meta":"剩余 8 处"}
			]},
			{"id":"wood","name":"树木与灌木","items":[
				{"id":"软木","label":"软木","meta":"剩余 18 处"},
				{"id":"薰风树","label":"薰风树","meta":"剩余 6 处"}
			]}
		]
	}`
	if err := os.WriteFile(filepath.Join(stateDir, "catalog.json"), []byte(catalogJSON), 0o600); err != nil {
		t.Fatal(err)
	}

	app := newNativeApp(buildInfo{}, false)
	app.settings.PetPluginPackage = digest
	app.settings.PetPluginEnabled = true

	tt := ui.NewTester(func() {
		ui.Dynamic(func() {
			_ = app.rev.Get()
			app.pluginsPage()
		})
	}, 1180, 960)
	tt.Frame()

	// 默认折叠：只展示大类行，不展示具体条目
	for _, want := range []string{"花草与果蔬", "全部 · 2 种", "树木与灌木", "未开启 · 2 种"} {
		if !tt.HasText(want) {
			t.Fatalf("默认折叠态缺少文本：%s", want)
		}
	}
	if tt.HasText("清月果") {
		t.Fatal("default_collapsed=true 时默认不应展开具体条目「清月果」")
	}

	// 点击展开花草与果蔬
	if err := tt.Click("展开或收起 花草与果蔬"); err != nil {
		t.Fatalf("展开花草与果蔬失败: %v", err)
	}
	tt.Frame()
	if !tt.HasText("清月果") || !tt.HasText("金露花") {
		t.Fatal("展开花草与果蔬后应展示具体花草条目")
	}

	// 全类态点掉「清月果」：自动转为精准筛选，cat_plants=false 且 selected_items 保留「金露花」
	if err := tt.Click("勾选 清月果"); err != nil {
		t.Fatalf("取消勾选清月果失败: %v", err)
	}
	tt.Frame()
	opts := readModOptions(filepath.Join(dir, "runtime", "config", modID+".ini"))
	if opts["cat_plants"] != "false" || opts["selected_items"] != "金露花" {
		t.Fatalf("全类态取消单项后选项错误: cat_plants=%q selected_items=%q", opts["cat_plants"], opts["selected_items"])
	}
	if !tt.HasText("已选 1 / 2 种") {
		t.Fatal("精准筛选态应显示「已选 1 / 2 种」")
	}

	// 再把「清月果」勾回：满选自动归并为整类模式（cat_plants=true，selected_items 清空本类）
	if err := tt.Click("勾选 清月果"); err != nil {
		t.Fatalf("重新勾选清月果失败: %v", err)
	}
	tt.Frame()
	opts = readModOptions(filepath.Join(dir, "runtime", "config", modID+".ini"))
	if opts["cat_plants"] != "true" || opts["selected_items"] != "" {
		t.Fatalf("勾满后应自动归并为整类开启: cat_plants=%q selected_items=%q", opts["cat_plants"], opts["selected_items"])
	}

	// 点右侧开关关闭「花草与果蔬」
	if err := tt.Click("切换 花草与果蔬"); err != nil {
		t.Fatalf("关闭花草与果蔬开关失败: %v", err)
	}
	tt.Frame()
	opts = readModOptions(filepath.Join(dir, "runtime", "config", modID+".ini"))
	if opts["cat_plants"] != "false" || opts["selected_items"] != "" {
		t.Fatalf("关闭大类开关后选项错误: cat_plants=%q selected_items=%q", opts["cat_plants"], opts["selected_items"])
	}
}

// TestPluginsDetailHeaderReloadButton 验证详情页右上角冗余开关改为单模组「重新加载」：
// 1. 启用模组显示「重新加载」且无冗余 workbench| 开关；停用模组隐藏「重新加载」；
// 2. 游戏在线点击「重新加载」：仅停启当前模组（不影响其他模组）、期间不闪烁为已停用、完成后恢复=1 并提示；
// 3. 游戏未运行时点击「重新加载」：仅刷新本地配置并提示，不改写 enabled.ini。
func TestPluginsDetailHeaderReloadButton(t *testing.T) {
	t.Setenv("LOCALAPPDATA", t.TempDir())
	digest := strings.Repeat("dd", 32)
	installFakePluginWithMods(t, digest)
	dir, err := petPluginPackageDir(configRoot(), digest)
	if err != nil {
		t.Fatal(err)
	}
	iniPath := filepath.Join(dir, "runtime", "enabled.ini")
	if err := os.WriteFile(iniPath, []byte("[mods]\r\nkogyoku.petbridge=1\r\nkibo.hudrange=1\r\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	statusPath := filepath.Join(dir, "runtime", "status.json")
	if err := os.WriteFile(statusPath, []byte(`{"schema":1,"pid":4242,"runtime":"ready","mods":[{"id":"kogyoku.petbridge","state":"active","message":"大世界已就绪"},{"id":"kibo.hudrange","state":"active","message":"运行中"}]}`), 0o600); err != nil {
		t.Fatal(err)
	}

	app := newNativeApp(buildInfo{}, false)
	app.settings.PetPluginPackage = digest
	app.settings.PetPluginEnabled = true
	app.pluginReloadDelay = 60 * time.Millisecond

	tt := ui.NewTester(func() {
		ui.Dynamic(func() {
			_ = app.rev.Get()
			app.pluginsPage()
		})
	}, 1180, 760)
	tt.Frame()

	// 1. 启用态：右侧头栏应显示「重新加载」，不再出现冗余 workbench| 开关
	if _, ok := tt.Find("选项开关 workbench|" + digest + "|kogyoku.petbridge"); ok {
		t.Fatal("详情页右上角不应再保留冗余开关")
	}
	if _, ok := tt.Find("重新加载 奇波/家园数据采集"); !ok {
		t.Fatal("启用态详情页右上角缺少「重新加载」按钮")
	}

	// 2. 游戏在线点击「重新加载」：只将 kogyoku.petbridge 置 0，不影响 kibo.hudrange，且不闪烁为已停用
	if err := tt.Click("重新加载 奇波/家园数据采集"); err != nil {
		t.Fatalf("点击重新加载失败: %v", err)
	}
	tt.Frame()
	midStates := readEnabledMods(iniPath)
	if midStates["kogyoku.petbridge"] {
		t.Fatalf("重载瞬间当前模组应先写 0 触发 on_stop: %+v", midStates)
	}
	if !midStates["kibo.hudrange"] {
		t.Fatalf("单模组重载不应影响其他已启用模组: %+v", midStates)
	}
	if tt.HasText("该模组当前已停用") {
		t.Fatal("重载期间右侧面板不应闪烁跳回已停用态")
	}
	if !tt.HasText("重载中…") {
		t.Fatal("重载期间应显示「重载中…」状态")
	}

	// 等待后台恢复完成
	deadline := time.Now().Add(time.Second)
	for time.Now().Before(deadline) {
		if !app.pluginReloadingMod[digest+"|kogyoku.petbridge"] && readEnabledMods(iniPath)["kogyoku.petbridge"] {
			break
		}
		time.Sleep(15 * time.Millisecond)
	}
	afterStates := readEnabledMods(iniPath)
	if !afterStates["kogyoku.petbridge"] || !afterStates["kibo.hudrange"] {
		t.Fatalf("重载完成后两模组均应保持启用: %+v", afterStates)
	}
	if len(app.toasts) == 0 || !strings.Contains(app.toasts[len(app.toasts)-1].item.Title, "已重新加载") {
		t.Fatalf("重载完成后应弹出「已重新加载」Toast: %+v", app.toasts)
	}

	// 3. 游戏未运行时点击「重新加载」：仅刷新本地配置，不改写 enabled.ini
	oldTime := time.Now().Add(-time.Minute)
	if err := os.Chtimes(statusPath, oldTime, oldTime); err != nil {
		t.Fatal(err)
	}
	app.pluginRuntimeAt = time.Time{}
	app.invalidate()
	tt.Frame()

	iniStatBefore, err := os.Stat(iniPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("重新加载 奇波/家园数据采集"); err != nil {
		t.Fatalf("游戏离线点击重新加载失败: %v", err)
	}
	tt.Frame()
	iniStatAfter, err := os.Stat(iniPath)
	if err != nil {
		t.Fatal(err)
	}
	if !iniStatBefore.ModTime().Equal(iniStatAfter.ModTime()) {
		t.Fatal("游戏未运行时点击重新加载不应改写 enabled.ini")
	}
	if len(app.toasts) == 0 || !strings.Contains(app.toasts[len(app.toasts)-1].item.Title, "已刷新本地配置") {
		t.Fatalf("游戏离线重载应弹出「已刷新本地配置」Toast: %+v", app.toasts)
	}

	// 4. 停用模组后，右上角应隐藏「重新加载」按钮
	app.setPetPluginModEnabled(digest, "kogyoku.petbridge", false)
	app.invalidate()
	tt.Frame()
	if _, ok := tt.Find("重新加载 奇波/家园数据采集"); ok {
		t.Fatal("停用态详情页右上角应隐藏「重新加载」按钮")
	}
}

func TestFormatCaptureRowCards(t *testing.T) {
	cases := []struct {
		name string
		row  captureResultRow
		want string
	}{
		{
			name: "单种卡带次数",
			row:  captureResultRow{Card: 1000008, CardsUsed: 3, CardsDetail: "1000008:3"},
			want: "出众卡 ×3",
		},
		{
			name: "混用多种卡按顺序展示明细",
			row:  captureResultRow{Card: 1000008, CardsUsed: 3, CardsDetail: "1000003:2,1000008:1"},
			want: "共 3 张（珍贵×2 + 出众×1）",
		},
		{
			name: "仅提供总张数与最终卡ID",
			row:  captureResultRow{Card: 1000004, CardsUsed: 2},
			want: "闪耀卡 ×2",
		},
		{
			name: "兼容历史旧记录无用卡张数",
			row:  captureResultRow{Card: 1000004},
			want: "闪耀",
		},
	}
	for _, tc := range cases {
		if got := formatCaptureRowCards(tc.row); got != tc.want {
			t.Fatalf("%s: got %q, want %q", tc.name, got, tc.want)
		}
	}
}
