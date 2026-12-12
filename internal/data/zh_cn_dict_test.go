package data

import (
	"testing"
)

func TestLocalizeJPPetExportToCN(t *testing.T) {
	raw := []byte(`{
		"pets_export": {
			"six_dim_names": {"1": "攻撃", "5": "HP", "229": "EX強度", "230": "ブレイク値"},
			"labor_names": {"1": "点火", "5": "畑仕事", "11": "鍛造"},
			"gene_names": {"531019": "トラウマ"},
			"gene_desc": {"531019": {"rarity": 1, "score": 0, "desc": "jp desc"}},
			"home_talents": {"10010310": {"name": "jp talent", "level": 1, "desc": "jp desc"}},
			"skill_info": {"50000202": {"name": "水精の波紋", "element": [6]}, "505101": {"name": "2169392276178176", "element": [4]}},
			"feature_names": {"1": {"name": "頑丈"}},
			"build_names": {"10000": "作業台"},
			"catch_item_names": {"1000091": "幻彩のステラカード"},
			"hero_names": {"72057596104950611": {"config_id": 199001, "name": "星臨者"}},
			"boxes": [{"index": 1, "name": "キボ小屋 1号", "count": 1, "limit": 30}],
			"species_counts": [{"pet_id": 500026, "name": "アズドラーン", "count": 1}],
			"pets": [{
				"guid": "1",
				"pet_id": 500026,
				"name": "星彩のアズドラーン",
				"box_index": 1,
				"box_name": "キボ小屋 1号",
				"is_color": true,
				"is_special": true,
				"special": 4
			}]
		}
	}`)

	got, err := ParseNativePetsRaw(raw)
	if err != nil {
		t.Fatalf("ParseNativePetsRaw failed: %v", err)
	}
	if got.Pets[0].Name != "星彩碧羽灵龙" {
		t.Fatalf("pet name = %q, want 星彩碧羽灵龙", got.Pets[0].Name)
	}
	if got.Pets[0].BoxName != "奇波小屋 1号" || got.Boxes[0].Name != "奇波小屋 1号" {
		t.Fatalf("box name = %q / %q", got.Pets[0].BoxName, got.Boxes[0].Name)
	}
	if got.SixDimNames["1"] != "攻击" || got.SixDimNames["229"] != "超限强度" {
		t.Fatalf("six dim names = %#v", got.SixDimNames)
	}
	if got.LaborNames["1"] != "燃火" || got.LaborNames["5"] != "耕作" {
		t.Fatalf("labor names = %#v", got.LaborNames)
	}
	if got.GeneNames["531019"] != "心理阴影" {
		t.Fatalf("gene name = %q", got.GeneNames["531019"])
	}
	if got.HomeTalents["10010310"].Name != "种植先锋" {
		t.Fatalf("home talent = %#v", got.HomeTalents["10010310"])
	}
	if got.FeatureNames["1"].Name != "强壮" {
		t.Fatalf("feature = %#v", got.FeatureNames["1"])
	}
	if got.BuildNames["10000"] != "工作台" {
		t.Fatalf("build = %q", got.BuildNames["10000"])
	}
	if got.CatchItemNames["1000091"] != "幻彩的星结卡" {
		t.Fatalf("catch item = %q", got.CatchItemNames["1000091"])
	}
	if got.HeroNames["72057596104950611"].Name != "星临者" {
		t.Fatalf("hero = %#v", got.HeroNames["72057596104950611"])
	}
	if got.SkillInfo["50000202"].Name != "水灵涟漪" {
		t.Fatalf("skill 50000202 = %q", got.SkillInfo["50000202"].Name)
	}
	if got.SkillInfo["505101"].Name != "" {
		t.Fatalf("internal numeric skill should be cleared, got %q", got.SkillInfo["505101"].Name)
	}
	if got.SpeciesCounts[0].Name != "碧羽灵龙" {
		t.Fatalf("species count name = %q", got.SpeciesCounts[0].Name)
	}
}

func TestLocalizeJPInventoryToCN(t *testing.T) {
	raw := []byte(`{
		"inventory": {
			"items": [{"id": 100010, "name": "凝結した原初の雫", "count": 1}],
			"seed_warehouse": [{"id": 310002, "name": "上質な金麦の種", "count": 27}],
			"item_details": {"1000003": {"name": "希少なステラカード", "desc": "キボとスターリンクするための証。"}},
			"trees": [{"guid": 1, "build_id": 20331, "name": "源脈の果樹", "harvest": [{"id": 1720001, "name": "未熟な源脈の実", "count": 6}]}]
		}
	}`)

	inv, err := ParseNativeInventoryRaw(raw)
	if err != nil {
		t.Fatalf("ParseNativeInventoryRaw failed: %v", err)
	}
	if inv.Items[0].Name != "凝萃原初水滴" {
		t.Fatalf("item name = %q", inv.Items[0].Name)
	}
	if inv.SeedWarehouse[0].Name != "优质金麦种子" {
		t.Fatalf("seed name = %q", inv.SeedWarehouse[0].Name)
	}
	if inv.ItemDetails["1000003"].Name != "珍贵的星结卡" {
		t.Fatalf("detail name = %q", inv.ItemDetails["1000003"].Name)
	}
	if inv.ItemDetails["1000003"].Desc == "" || containsJapaneseKana(inv.ItemDetails["1000003"].Desc) {
		t.Fatalf("detail desc not localized: %q", inv.ItemDetails["1000003"].Desc)
	}
	if inv.Trees[0].Name != "源脉果树" {
		t.Fatalf("tree name = %q", inv.Trees[0].Name)
	}
}

func TestCNPetExportKeepsCustomNicknames(t *testing.T) {
	raw := []byte(`{
		"pets_export": {
			"six_dim_names": {"1": "攻击", "3": "防御"},
			"boxes": [{"index": 1, "name": "お気に入り・1", "count": 3, "limit": 30}],
			"species_counts": [{"pet_id": 500357, "name": "啵啵丁", "count": 2}],
			"pets": [
				{"guid": "1", "pet_id": 500026, "name": "小龙宝", "box_name": "お気に入り・1"},
				{"guid": "2", "pet_id": 500357, "name": "啵啵丁", "box_name": "お気に入り・1", "special": 2, "is_flash": true, "is_special": true},
				{"guid": "3", "pet_id": 500357, "name": "ミク", "box_name": "お気に入り・1", "special": 2, "is_flash": true, "is_special": true}
			]
		}
	}`)
	got, err := ParseNativePetsRaw(raw)
	if err != nil {
		t.Fatalf("ParseNativePetsRaw failed: %v", err)
	}
	if got.Pets[0].Name != "小龙宝" {
		t.Fatalf("custom CN nickname overwritten: %q", got.Pets[0].Name)
	}
	if got.Pets[1].Name != "啵啵丁" {
		t.Fatalf("CN pure-flash pet mislabeled as star: %q", got.Pets[1].Name)
	}
	if got.Pets[2].Name != "ミク" {
		t.Fatalf("CN pet with JP nickname overwritten: %q", got.Pets[2].Name)
	}
}

func TestJPPetExportKeepsCustomNicknames(t *testing.T) {
	raw := []byte(`{
		"pets_export": {
			"six_dim_names": {"1": "攻撃"},
			"boxes": [{"index": 1, "name": "キボ小屋 1号", "count": 5, "limit": 30}],
			"species_counts": [{"pet_id": 500026, "name": "アズドラーン", "count": 2}, {"pet_id": 500002, "name": "レイニィ", "count": 3}],
			"pets": [
				{"guid": "1", "pet_id": 500026, "name": "星彩のアズドラーン", "box_index": 1, "box_name": "キボ小屋 1号", "is_special": true, "special": 4},
				{"guid": "2", "pet_id": 500026, "name": "ポチ丸", "box_index": 1, "box_name": "キボ小屋 1号"},
				{"guid": "3", "pet_id": 500002, "name": "異彩のレイニィ", "box_index": 1, "box_name": "キボ小屋 1号", "is_color": true, "is_special": true, "special": 1, "color": 1},
				{"guid": "4", "pet_id": 500002, "name": "レイニィ", "box_index": 1, "box_name": "キボ小屋 1号", "is_flash": true, "is_special": true, "special": 2},
				{"guid": "5", "pet_id": 500002, "name": "星彩のレイニィ", "box_index": 1, "box_name": "キボ小屋 1号", "is_color": true, "is_flash": true, "is_special": true, "special": 5}
			]
		}
	}`)
	got, err := ParseNativePetsRaw(raw)
	if err != nil {
		t.Fatalf("ParseNativePetsRaw failed: %v", err)
	}
	if got.Pets[0].Name != "星彩碧羽灵龙" {
		t.Fatalf("default JP special name = %q, want 星彩碧羽灵龙", got.Pets[0].Name)
	}
	if got.Pets[1].Name != "ポチ丸" {
		t.Fatalf("custom JP nickname overwritten: %q", got.Pets[1].Name)
	}
	if got.Pets[2].Name != "异色水灵仔" {
		t.Fatalf("default JP color name = %q, want 异色水灵仔", got.Pets[2].Name)
	}
	if got.Pets[3].Name != "水灵仔" {
		t.Fatalf("default JP pure-flash name = %q, want 水灵仔", got.Pets[3].Name)
	}
	if got.Pets[4].Name != "星彩水灵仔" {
		t.Fatalf("default JP star+flash name = %q, want 星彩水灵仔", got.Pets[4].Name)
	}
}
