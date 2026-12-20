package app

import (
	"os"
	"path/filepath"
	"testing"
)

func TestAutoShopCatalogFallbackAndLiveOverride(t *testing.T) {
	// 1. 无实机缓存时回落到内置静态表 assets/data/shops.json
	cat := loadAutoShopCatalog("")
	if cat.FromLive {
		t.Fatalf("expected fallback catalog, got FromLive=true")
	}
	if len(cat.Shops) == 0 {
		t.Fatalf("expected non-empty fallback shops catalog")
	}
	_, homeTot, _, uniTot := autoShopCounts(cat, nil)
	if homeTot == 0 || uniTot == 0 {
		t.Fatalf("expected both home and uni goods in fallback, got home=%d uni=%d", homeTot, uniTot)
	}

	// 2. 存在实机 catalog.json 时优先使用实机目录
	tmp := t.TempDir()
	origAppData := os.Getenv("LOCALAPPDATA")
	t.Setenv("LOCALAPPDATA", tmp)
	defer os.Setenv("LOCALAPPDATA", origAppData)

	digest := "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	dir, err := petPluginPackageDir(configRoot(), digest)
	if err != nil {
		t.Fatalf("petPluginPackageDir: %v", err)
	}
	stateDir := filepath.Join(dir, "runtime", "state", autoShopModID)
	if err := os.MkdirAll(stateDir, 0700); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	liveJSON := `{"schema":1,"currencies":{"home":"闪亮的硬币","uni":"尤尼"},"shops":[{"id":999,"tab":"home","name":"实机测试铺","goods":[{"id":99901,"name":"测试种子","price":10,"currency":103,"limit":5}]}]}`
	if err := os.WriteFile(filepath.Join(stateDir, "catalog.json"), []byte(liveJSON), 0600); err != nil {
		t.Fatalf("write live catalog: %v", err)
	}

	live := loadAutoShopCatalog(digest)
	if !live.FromLive {
		t.Fatalf("expected FromLive=true")
	}
	if len(live.Shops) != 1 || live.Shops[0].Name != "实机测试铺" {
		t.Fatalf("unexpected live catalog: %+v", live.Shops)
	}
}

func TestAutoShopGoodsCodec(t *testing.T) {
	got := parseAutoShopGoods(" 2001, 1002 , 1002, abc, -1, 1001 ")
	if len(got) != 3 || !got[1001] || !got[1002] || !got[2001] {
		t.Fatalf("unexpected parsed map: %+v", got)
	}
	if formatted := formatAutoShopGoods(got); formatted != "1001,1002,2001" {
		t.Fatalf("unexpected formatted goods: %q", formatted)
	}
}

func TestAutoShopSplitsRecurringAndOneTime(t *testing.T) {
	cat := loadAutoShopCatalog("")
	rec, once := splitAutoShopByRefresh(cat.Shops)
	var recSeed, onceSeed *autoShopGroup
	for i := range rec {
		if rec[i].ID == 200001 {
			recSeed = &rec[i]
		}
	}
	for i := range once {
		if once[i].ID == 200001 {
			onceSeed = &once[i]
		}
	}
	if recSeed == nil || onceSeed == nil {
		t.Fatalf("expected seed shop in both recurring and oneTime groups")
	}
	for _, g := range recSeed.Goods {
		if isOneTimeGoods(g) {
			t.Fatalf("one-time goods %q leaked into recurring group", g.Name)
		}
	}
	for _, g := range onceSeed.Goods {
		if !isOneTimeGoods(g) {
			t.Fatalf("recurring goods %q leaked into one-time group", g.Name)
		}
	}
}
