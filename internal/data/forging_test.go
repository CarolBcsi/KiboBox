package data

import (
	"math"
	"testing"
)

func TestForgingGradeRatesMatchOfficialTable(t *testing.T) {
	f, err := loadNativeForging()
	if err != nil {
		t.Fatalf("load forging: %v", err)
	}
	if f.Count != 132 || len(f.Items) != 132 {
		t.Fatalf("items = %d/%d, want 132", f.Count, len(f.Items))
	}
	if len(f.Pools) != 22 || len(f.GradeAdjust) != 100 {
		t.Fatalf("pools=%d adjust=%d, want 22/100", len(f.Pools), len(f.GradeAdjust))
	}
	if names := f.GradeNames(4); len(names) != 5 || names[4] != "传奇" {
		t.Fatalf("gold grade names = %v", names)
	}
	if names := f.GradeNames(3); len(names) != 4 {
		t.Fatalf("purple grade names = %v, want 4", names)
	}

	cases := []struct {
		score int
		want  []float64
	}{
		{0, []float64{25, 32.5, 30, 10, 2.5}},
		{50, []float64{8.498584, 36.355052, 34.088763, 14.069877, 6.987724}},
		{60, []float64{5.612722, 36.950421, 34.705332, 14.873714, 7.857811}},
		{70, []float64{2.780352, 37.534754, 35.310473, 15.662651, 8.711770}},
		{80, []float64{0.091743, 38.073394, 35.871560, 16.422018, 9.541284}},
		{87, []float64{0.089445, 37.745975, 35.599284, 16.636852, 9.928444}},
		{88, []float64{0.089127, 37.700535, 35.561497, 16.666667, 9.982175}},
		{100, []float64{0.085470, 37.179487, 35.128205, 17.008547, 10.598291}},
	}
	for _, tc := range cases {
		got := f.GradeRates(4, tc.score)
		if len(got) != len(tc.want) {
			t.Fatalf("score %d len=%d", tc.score, len(got))
		}
		for i := range tc.want {
			if math.Abs(got[i]-tc.want[i]) > 0.0001 {
				t.Errorf("gold score %d grade %d = %.6f, want %.6f", tc.score, i, got[i], tc.want[i])
			}
		}
	}

	purpleCases := []struct {
		score int
		want  []float64
	}{
		{0, []float64{17.647059, 23.529412, 35.294118, 23.529412}},
		{50, []float64{0.414938, 33.195021, 37.759336, 28.630705}},
		{100, []float64{0.255754, 33.248082, 36.061381, 30.434783}},
	}
	for _, tc := range purpleCases {
		got := f.GradeRates(3, tc.score)
		if len(got) != len(tc.want) {
			t.Fatalf("purple score %d len=%d", tc.score, len(got))
		}
		for i := range tc.want {
			if math.Abs(got[i]-tc.want[i]) > 0.0001 {
				t.Errorf("purple score %d grade %d = %.6f, want %.6f", tc.score, i, got[i], tc.want[i])
			}
		}
	}
}

func TestForgingDataSample(t *testing.T) {
	f, err := loadNativeForging()
	if err != nil {
		t.Fatalf("load forging: %v", err)
	}
	var item *nativeForgeItem
	for i := range f.Items {
		if f.Items[i].ID == "1461711" {
			item = &f.Items[i]
			break
		}
	}
	if item == nil {
		t.Fatal("missing 1461711 勇者的锐意")
	}
	if item.Name != "勇者的锐意" || item.Facility != "锻造铺" || item.SlotName != "上衣" || item.SetName != "藏锋破势" {
		t.Fatalf("unexpected item: %+v", item)
	}
	if item.PrimaryPoolID != 4 || forgePoolChance(item, 4) != 4.0 {
		t.Fatalf("primary pool/chance = %d/%.2f, want 4/4.00", item.PrimaryPoolID, forgePoolChance(item, 4))
	}
	var pool *nativeForgePool
	for i := range f.Pools {
		if f.Pools[i].ID == 4 {
			pool = &f.Pools[i]
			break
		}
	}
	if pool == nil {
		t.Fatal("missing pool 4")
	}
	if pool.Name != "苍雷之卫" || pool.Difficulty != 4 {
		t.Fatalf("unexpected pool: %+v", pool)
	}
	if pool.RarityRates["3"] != 84 || pool.RarityRates["4"] != 16 {
		t.Fatalf("rarity rates = %v, want 紫84/金16", pool.RarityRates)
	}
	if pool.TimeMinutes != 1 || len(pool.Materials) != 3 || len(pool.MaterialGroups) != 1 || len(pool.Items) != 16 {
		t.Fatalf("unexpected pool data: time=%v mats=%d groups=%d items=%d", pool.TimeMinutes, len(pool.Materials), len(pool.MaterialGroups), len(pool.Items))
	}
}

func forgePoolChance(item *nativeForgeItem, poolID int) float64 {
	for _, ref := range item.Pools {
		if ref.PoolID == poolID {
			return ref.Chance
		}
	}
	return 0
}
