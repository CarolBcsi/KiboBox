package app

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestHomeDetailEscapeAndTabCollapse(t *testing.T) {
	t.Setenv("LOCALAPPDATA", t.TempDir())
	app := newNativeApp(buildInfo{Version: "0.4.21", Display: "0.4.21"}, false)
	app.loadLocalData()
	tt := ui.NewTester(app.view, 1260, 900)
	app.setPage(nativePageHome)
	tt.Frame()

	if app.homeState.selected == "" {
		t.Fatal("entering home page should auto-select the top dish")
	}

	// 按 Esc 关闭右侧料理详情卡
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if app.homeState.selected != "" {
		t.Fatalf("Escape did not close dish detail, selected = %q", app.homeState.selected)
	}

	// 重新选中料理，再切去「种子」，详情应自动收起
	rows := app.filteredCookingFoods()
	if len(rows) == 0 {
		t.Fatal("expected at least one cooking food")
	}
	app.homeState.selected = rows[0].Food.ID
	app.invalidate()
	tt.Frame()

	if err := tt.Click("种子"); err != nil {
		t.Fatalf("click 种子: %v", err)
	}
	tt.Frame()
	if app.homeState.selected != "" {
		t.Fatalf("switching away from income tab should close dish detail, selected = %q", app.homeState.selected)
	}
}

func TestHomePlanSettingsPersistence(t *testing.T) {
	t.Setenv("LOCALAPPDATA", t.TempDir())

	cfg, err := (SettingsService{}).Load()
	if err != nil {
		t.Fatalf("load defaults: %v", err)
	}
	cfg.PlanHours = 16
	cfg.RecUseStock = boolPtr(false)
	cfg.RecIncludeDailyShop = boolPtr(false)
	cfg.RecLimitAux = boolPtr(false)
	if err := (SettingsService{}).Save(cfg); err != nil {
		t.Fatalf("save settings: %v", err)
	}

	app := newNativeApp(buildInfo{Version: "0.4.21", Display: "0.4.21"}, false)
	app.loadLocalData()

	if app.homeState.planHours != 16 {
		t.Fatalf("planHours = %v, want 16", app.homeState.planHours)
	}
	if app.homeState.planUseStock {
		t.Fatal("planUseStock = true, want false")
	}
	if app.homeState.planShopSeeds {
		t.Fatal("planShopSeeds = true, want false")
	}
	if !app.homeState.planAllowAux {
		t.Fatal("planAllowAux = false, want true")
	}
}

func TestHomeResponsiveAndEmptyMetrics(t *testing.T) {
	t.Setenv("LOCALAPPDATA", t.TempDir())
	app := newNativeApp(buildInfo{Version: "0.4.21", Display: "0.4.21"}, false)
	app.loadLocalData()

	// 窄屏（<=1180）下收益页指标卡 2x2、推荐页单栏均应正常渲染
	tt := ui.NewTester(app.view, 1000, 800)
	app.setPage(nativePageHome)
	app.homeState.query = "绝无可能匹配的料理名称_xyz"
	app.invalidate()
	tt.Frame()

	if got := len(app.filteredCookingFoods()); got != 0 {
		t.Fatalf("expected 0 foods for unmatched query, got %d", got)
	}

	// 切到推荐页验证窄屏单栏不崩溃
	app.homeState.tab = 2
	app.invalidate()
	tt.Frame()
}

func TestCookMultText(t *testing.T) {
	cases := []struct {
		in   float64
		want string
	}{
		{1.35, "1.35"},
		{2.0, "2"},
		{1.5, "1.5"},
	}
	for _, tc := range cases {
		if got := cookMultText(tc.in); got != tc.want {
			t.Errorf("cookMultText(%v) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestHomeRecipeMaterialAndShortageJump(t *testing.T) {
	t.Setenv("LOCALAPPDATA", t.TempDir())
	app := newNativeApp(buildInfo{Version: "0.4.21", Display: "0.4.21"}, false)
	app.loadLocalData()

	// 1. 加工产物优先跳到加工页
	var craftName string
	for name := range app.craftByName {
		craftName = name
		break
	}
	if craftName == "" {
		t.Fatal("expected crafting items")
	}
	tip, jump := app.dishMaterialJump(craftName)
	if jump == nil || tip == "" {
		t.Fatalf("expected jump for craft material %q", craftName)
	}
	jump()
	if app.page.Peek() != nativePageCraft || app.craft.selected != app.craftByName[craftName].ID {
		t.Fatalf("craft jump failed: page=%v selected=%q", app.page.Peek(), app.craft.selected)
	}

	// 2. 仓库里有但非加工产物的物品跳到仓库页
	app.storageRows = []nativeStorageRow{
		{Item: nativeInventoryItem{ID: 999999, Name: "测试辅料红果", Count: 5}, Count: 5, Group: "食材"},
	}
	tip, jump = app.dishMaterialJump("测试辅料红果")
	if jump == nil || tip == "" {
		t.Fatal("expected jump for storage item")
	}
	jump()
	if app.page.Peek() != nativePageStorage || app.storage.selected != "测试辅料红果" {
		t.Fatalf("storage jump failed: page=%v selected=%q", app.page.Peek(), app.storage.selected)
	}

	// 3. 仓库里没有的可种植作物跳到烹饪「种子」页并带入搜索词
	seeds := app.analyzeCook().Seeds
	var cropName string
	for _, seed := range seeds {
		if seed.Metrics.CropName != "" && app.craftByName[seed.Metrics.CropName] == nil && app.storageRowByName(seed.Metrics.CropName) == nil {
			cropName = seed.Metrics.CropName
			break
		}
	}
	if cropName == "" {
		t.Fatal("expected a non-craft crop seed")
	}
	app.setPage(nativePageHome)
	tip, jump = app.dishMaterialJump(cropName)
	if jump == nil || tip == "" {
		t.Fatalf("expected jump for crop %q", cropName)
	}
	jump()
	if app.homeState.tab != 2 || app.homeState.cropQuery != cropName {
		t.Fatalf("crop jump failed: tab=%d cropQuery=%q", app.homeState.tab, app.homeState.cropQuery)
	}
}

func TestCookStockMatchesFoodIngredients(t *testing.T) {
	t.Setenv("LOCALAPPDATA", t.TempDir())
	app := newNativeApp(buildInfo{Version: "0.4.21", Display: "0.4.21"}, false)
	app.loadLocalData()

	// 红果(306000)、苦阳果(306002)、汁石(306004) 在 homestead_data.json 中位于 foods 而非 items，
	// 但被多道料理作为配方材料引用，库存必须能正确写入 cookStock。
	app.inventory = &nativeInventory{
		Items: []nativeInventoryItem{
			{ID: 306000, Name: "红果", Count: 4176},
			{ID: 306002, Name: "苦阳果", Count: 120},
			{ID: 306004, Name: "汁石", Count: 50},
		},
	}
	app.buildCookIndexes()

	if got := app.cookStock["306000"]; got != 4176 {
		t.Fatalf("cookStock[红果 306000] = %v, want 4176", got)
	}
	if got := app.cookStock["306002"]; got != 120 {
		t.Fatalf("cookStock[苦阳果 306002] = %v, want 120", got)
	}
	if got := app.cookStock["306004"]; got != 50 {
		t.Fatalf("cookStock[汁石 306004] = %v, want 50", got)
	}
}
