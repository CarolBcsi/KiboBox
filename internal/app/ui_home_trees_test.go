package app

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func TestNativeInventoryParsesFruitTrees(t *testing.T) {
	raw := []byte(`{"trees":[{"guid":29203,"build_id":20331,"seed_id":58,"name":"红果","star":2,"state":3,` +
		`"state_start_time":1,"state_finish_time":2,"water_num":60,"water_max":60,` +
		`"harvest_count":18,"harvest":[{"id":402001,"name":"红果","count":18}]}]}`)
	inventory, err := parseNativeInventoryRaw(raw)
	if err != nil {
		t.Fatal(err)
	}
	if len(inventory.Trees) != 1 {
		t.Fatalf("trees = %d, want 1", len(inventory.Trees))
	}
	tree := inventory.Trees[0]
	if tree.SeedID != 58 || tree.Star != 2 || tree.HarvestCount != 18 || len(tree.Harvest) != 1 {
		t.Fatalf("unexpected tree: %+v", tree)
	}
	if tree.Harvest[0].Name != "红果" || tree.Harvest[0].Count != 18 {
		t.Fatalf("unexpected harvest: %+v", tree.Harvest[0])
	}
}

func TestHomeTreesTabShowsPluginData(t *testing.T) {
	t.Setenv("LOCALAPPDATA", t.TempDir())
	app := newNativeApp(buildInfo{Version: "0.5.2", Display: "0.5.2"}, false)
	app.loadLocalData()
	finish := time.Now().Add(2 * time.Hour).Unix()
	app.inventory = &nativeInventory{
		Items: []nativeInventoryItem{{ID: 402001, Name: "红果", Count: 6}},
		Trees: []nativeFruitTree{{
			GUID:            29203,
			SeedID:          58,
			Name:            "红果",
			Star:            1,
			State:           3,
			StateFinishTime: finish,
			HarvestCount:    18,
			Harvest:         []nativeFruitItem{{ID: 402001, Name: "红果", Count: 18}},
		}},
	}
	app.homeState.tab = 3
	tt := ui.NewTester(app.view, 1260, 900)
	app.setPage(nativePageHome)
	tt.Frame()

	for _, text := range []string{"已种植 1 棵果树", "1 星", "2 小时 0 分", "红果 ×18（6）", "共 18 个"} {
		if !tt.HasExactText(text) {
			t.Fatalf("missing %q", text)
		}
	}
}

func TestFruitTreesSortByStarDesc(t *testing.T) {
	rows := []nativeFruitTree{
		{GUID: 1, Star: 1, StateFinishTime: 100},
		{GUID: 2, Star: 5, StateFinishTime: 900},
		{GUID: 3, Star: 3, StateFinishTime: 500},
		{GUID: 4, Star: 5, StateFinishTime: 300},
	}
	sortFruitTrees(rows)
	want := []int64{4, 2, 3, 1}
	for i, guid := range want {
		if rows[i].GUID != guid {
			t.Fatalf("order[%d] = %d, want %d", i, rows[i].GUID, guid)
		}
	}
}

func TestHomeTreesTabPlaceholderWithoutData(t *testing.T) {
	t.Setenv("LOCALAPPDATA", t.TempDir())
	app := newNativeApp(buildInfo{Version: "0.5.2", Display: "0.5.2"}, false)
	app.loadLocalData()
	app.inventory = &nativeInventory{}
	app.homeState.tab = 3
	tt := ui.NewTester(app.view, 1260, 900)
	app.setPage(nativePageHome)
	tt.Frame()

	for _, text := range []string{"未读到果树", "1 星", "--"} {
		if !tt.HasExactText(text) {
			t.Fatalf("missing %q", text)
		}
	}
}

func TestHomePlantedCropsTabRendersAndEmpty(t *testing.T) {
	t.Setenv("LOCALAPPDATA", t.TempDir())
	app := newNativeApp(buildInfo{Version: "0.5.2", Display: "0.5.2"}, false)
	app.loadLocalData()
	now := time.Now()
	finish1 := now.Add(15*time.Minute + 20*time.Second).Unix()
	finish2 := now.Add(45*time.Minute + 20*time.Second).Unix()
	app.inventory = &nativeInventory{
		Items: []nativeInventoryItem{{ID: 1001, Name: "红茄", Count: 12}},
		Crops: []nativeFruitTree{
			{
				GUID:            10,
				BuildID:         20161,
				SeedID:          17,
				Name:            "红茄",
				Star:            3,
				State:           3,
				StateFinishTime: finish1,
				HarvestCount:    4,
				Harvest:         []nativeFruitItem{{ID: 1001, Name: "红茄", Count: 4}},
			},
			{
				GUID:            11,
				BuildID:         20331,
				SeedID:          17,
				Name:            "红茄",
				Star:            3,
				State:           3,
				StateFinishTime: finish2,
				HarvestCount:    104,
				Harvest: []nativeFruitItem{
					{ID: 1001, Name: "红茄", Count: 6},
					{ID: 1003, Name: "", Count: 98},
				},
			},
		},
	}
	app.homeState.tab = 1
	tt := ui.NewTester(app.view, 1260, 900)
	app.setPage(nativePageHome)
	tt.Frame()

	for _, text := range []string{"已种植 2 块作物", "3 星", "2 块", "15 分钟 ~ 45 分钟", "红茄 ×10（12）", "共 10 个"} {
		if !tt.HasExactText(text) {
			t.Fatalf("missing %q", text)
		}
	}

	app.inventory.Crops = nil
	app.invalidate()
	tt.Frame()
	for _, text := range []string{"已种植 0 块作物", "未读到作物", "1 星", "--"} {
		if !tt.HasExactText(text) {
			t.Fatalf("missing empty %q", text)
		}
	}
}
