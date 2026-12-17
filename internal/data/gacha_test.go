package data

import (
	"testing"
)

func TestGachaCatalogAndAnalyze(t *testing.T) {
	cat, err := LoadGachaCatalog()
	if err != nil {
		t.Fatalf("LoadGachaCatalog failed: %v", err)
	}
	chiyo := cat.LookupItem(1, 104001)
	if chiyo.Name != "源千代" || chiyo.Stars != 5 || chiyo.Kind != "hero" {
		t.Fatalf("unexpected chiyo item: %+v", chiyo)
	}

	// 模拟 1002 卡池 10 连：第 5 抽（sub_index=4）出源千代，后 5 抽未出金
	var recs []GachaRecord
	for i := 0; i < 10; i++ {
		r := GachaRecord{
			RecordID:  459538438,
			SubIndex:  i,
			PoolID:    1002,
			GachaType: 1,
			ItemType:  9,
			ItemID:    10057,
			ItemNum:   1,
			GachaTime: 1797475515,
		}
		if i == 4 {
			r.ItemType = 1
			r.ItemID = 104001
		}
		recs = append(recs, r)
	}
	// 新手池负数 record_id 也应正常合并
	recs = append(recs, GachaRecord{
		RecordID:  -1790180681,
		SubIndex:  0,
		PoolID:    8001,
		GachaType: 8,
		ItemType:  9,
		ItemID:    10014,
		ItemNum:   1,
		GachaTime: 1795662894,
	})

	base := GachaArchive{PlayerUID: "14682748123", PlayerName: "夏川真凉", Records: recs[:5]}
	merged, added := MergeGachaArchive(base, GachaArchive{
		PlayerUID: "14682748123",
		Records:   recs,
		Pools: []GachaPoolStatus{
			{PoolID: 1002, DrawCount: 10, Pities: []GachaPity{{PityID: 101, PityCount: 5}}},
		},
	})
	if added != 6 || len(merged.Records) != 11 {
		t.Fatalf("merge added=%d total=%d, want added=6 total=11", added, len(merged.Records))
	}

	// 再次合并完全相同数据，应新增 0 条
	merged2, added2 := MergeGachaArchive(merged, merged)
	if added2 != 0 || len(merged2.Records) != 11 {
		t.Fatalf("idempotent merge added=%d total=%d, want 0/11", added2, len(merged2.Records))
	}

	sum := AnalyzeGacha(merged, cat)
	if sum.TotalPulls != 11 || sum.Total5 != 1 {
		t.Fatalf("summary total=%d total5=%d, want 11/1", sum.TotalPulls, sum.Total5)
	}
	st1 := sum.ByType[1]
	if st1 == nil || st1.CurrentPity5 != 5 || st1.ServerPity5 != 5 || len(st1.FiveStars) != 1 {
		t.Fatalf("unexpected category 1 stats: %+v", st1)
	}
	if st1.FiveStars[0].PityUsed != 5 || !st1.FiveStars[0].UPKnown || !st1.FiveStars[0].IsUP {
		t.Fatalf("unexpected five star entry: %+v", st1.FiveStars[0])
	}
}

func TestGachaArchiveSaveLoad(t *testing.T) {
	t.Setenv("LOCALAPPDATA", t.TempDir())
	a := GachaArchive{
		Schema:     1,
		PlayerUID:  "14682748123",
		PlayerName: "夏川真凉",
		Records: []GachaRecord{
			{RecordID: 1, SubIndex: 0, PoolID: 1002, GachaType: 1, ItemType: 1, ItemID: 104001, ItemNum: 1, GachaTime: 1797475515},
		},
	}
	if err := SaveGachaArchive(a); err != nil {
		t.Fatalf("SaveGachaArchive failed: %v", err)
	}
	loaded, ok, err := LoadGachaArchive("14682748123")
	if err != nil || !ok || len(loaded.Records) != 1 || loaded.Records[0].ItemID != 104001 {
		t.Fatalf("LoadGachaArchive got ok=%v err=%v loaded=%+v", ok, err, loaded)
	}
	latest, ok, err := LoadGachaArchive("")
	if err != nil || !ok || latest.PlayerUID != "14682748123" {
		t.Fatalf("LoadGachaArchive('') got ok=%v err=%v latest=%+v", ok, err, latest)
	}
}

func TestGachaRuntimeItemMetaOverridesUnknownFutureItem(t *testing.T) {
	cat, err := LoadGachaCatalog()
	if err != nil {
		t.Fatalf("LoadGachaCatalog failed: %v", err)
	}
	// 模拟未来 2.0 新 5★ 灵子（9:99999），静态目录中不存在，但插件随存档附带了 item_meta
	incoming := GachaArchive{
		PlayerUID: "10001",
		Records: []GachaRecord{
			{RecordID: 10, SubIndex: 0, PoolID: 2099, GachaType: 2, ItemType: 9, ItemID: 10014, ItemNum: 1, GachaTime: 1800000001},
			{RecordID: 10, SubIndex: 1, PoolID: 2099, GachaType: 2, ItemType: 9, ItemID: 99999, ItemNum: 1, GachaTime: 1800000001},
			{RecordID: 10, SubIndex: 2, PoolID: 2099, GachaType: 2, ItemType: 9, ItemID: 10014, ItemNum: 1, GachaTime: 1800000001},
		},
		ItemMeta: map[string]GachaCatalogItem{
			"9:99999": {Name: "星穹回响", Stars: 5, Kind: "soul"},
		},
	}
	merged, added := MergeGachaArchive(GachaArchive{PlayerUID: "10001"}, incoming)
	if added != 3 || merged.ItemMeta["9:99999"].Name != "星穹回响" {
		t.Fatalf("unexpected merged item_meta: added=%d meta=%+v", added, merged.ItemMeta)
	}
	sum := AnalyzeGacha(merged, cat)
	st2 := sum.ByType[2]
	if st2 == nil || st2.Count5 != 1 || st2.CurrentPity5 != 1 || len(st2.FiveStars) != 1 {
		t.Fatalf("future 5* item should be recognized via item_meta: %+v", st2)
	}
	if st2.FiveStars[0].Name != "星穹回响" || st2.FiveStars[0].PityUsed != 2 {
		t.Fatalf("unexpected five star: %+v", st2.FiveStars[0])
	}
}
