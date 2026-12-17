package data

import (
	"os"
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

func TestAnalyzeGachaExtendedMetrics(t *testing.T) {
	cat, err := LoadGachaCatalog()
	if err != nil {
		t.Fatalf("LoadGachaCatalog: %v", err)
	}
	// 构造弦定观测(90保底)：第 10 抽出 5★，第 40 抽（+30）出 5★，再垫 4 抽（其中第 2 抽为 4★）
	var recs []GachaRecord
	for i := 1; i <= 44; i++ {
		itemType, itemID := 9, 10001 // 3★
		if i == 10 || i == 40 {
			itemType, itemID = 1, 104001 // 5★ 源千代
		} else if i == 42 {
			itemType, itemID = 1, 102001 // 4★
		}
		recs = append(recs, GachaRecord{
			RecordID:  int64(i),
			PoolID:    1002,
			GachaType: 1,
			ItemType:  itemType,
			ItemID:    itemID,
			GachaTime: int64(1700000000 + i*60),
		})
	}
	arch := GachaArchive{
		ItemMeta: map[string]GachaCatalogItem{
			"9:10001":  {Name: "测试三星", Stars: 3, Kind: "soul"},
			"1:102001": {Name: "测试四星", Stars: 4, Kind: "hero"},
			"1:104001": {Name: "源千代", Stars: 5, Kind: "hero"},
		},
		Records: recs,
	}
	sum := AnalyzeGacha(arch, cat)
	st1 := sum.ByType[1]
	if st1 == nil {
		t.Fatalf("missing category 1")
	}
	if st1.MinPity5 != 10 || st1.MaxPity5 != 30 {
		t.Fatalf("expected min/max pity5 = 10/30, got %d/%d", st1.MinPity5, st1.MaxPity5)
	}
	if st1.CurrentPity5 != 4 || st1.CurrentPity4 != 2 {
		t.Fatalf("expected current pity 5/4 = 4/2, got %d/%d", st1.CurrentPity5, st1.CurrentPity4)
	}
	if st1.LuckLevel != "欧皇" || st1.LuckTag != "lucky" {
		t.Fatalf("expected lucky grade for 20/90 avg, got %s (%s)", st1.LuckLevel, st1.LuckTag)
	}
	if sum.LimitedPulls != 44 || sum.Limited5 != 2 || sum.LimitedAvgPity5 != 20 {
		t.Fatalf("unexpected limited summary: pulls=%d 5*=%d avg=%.1f", sum.LimitedPulls, sum.Limited5, sum.LimitedAvgPity5)
	}
	if st1.FirstTime != 1700000060 || st1.LastTime != 1700000000+44*60 {
		t.Fatalf("unexpected time span: %d..%d", st1.FirstTime, st1.LastTime)
	}
}

func TestPersistGachaIcons(t *testing.T) {
	t.Setenv("LOCALAPPDATA", t.TempDir())
	// 1x1 合法 PNG
	pngB64 := "iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mNkYAAAAAYAAjCB0C8AAAAASUVORK5CYII="
	arch := GachaArchive{
		PlayerUID: "14682748123",
		ItemMeta: map[string]GachaCatalogItem{
			"9:99999": {Name: "新灵子", Stars: 5, Kind: "soul", IconPNG: pngB64},
		},
		Records: []GachaRecord{{RecordID: 1, GachaType: 2, PoolID: 2002, ItemType: 9, ItemID: 99999}},
	}
	if err := SaveGachaArchive(arch); err != nil {
		t.Fatalf("SaveGachaArchive: %v", err)
	}
	iconPath := GachaIconCachePath("soul", 99999)
	if _, err := os.Stat(iconPath); err != nil {
		t.Fatalf("expected cached icon at %s: %v", iconPath, err)
	}
	loaded, ok, err := LoadGachaArchive("14682748123")
	if err != nil || !ok {
		t.Fatalf("LoadGachaArchive: ok=%v err=%v", ok, err)
	}
	if loaded.ItemMeta["9:99999"].IconPNG != "" {
		t.Fatalf("expected icon_png cleared from json archive")
	}
}

func TestMergeGachaArchiveKeepsNewerPools(t *testing.T) {
	base := GachaArchive{
		PlayerUID: "10001",
		Pools: []GachaPoolStatus{
			{PoolID: 1001, DrawCount: 60, LastGachaTime: 2000},
			{PoolID: 2001, DrawCount: 15, LastGachaTime: 2100},
		},
	}
	olderIncoming := GachaArchive{
		PlayerUID: "10001",
		Pools: []GachaPoolStatus{
			{PoolID: 1001, DrawCount: 25, LastGachaTime: 1500},
			{PoolID: 3001, DrawCount: 10, LastGachaTime: 1400},
		},
	}
	merged, _ := MergeGachaArchive(base, olderIncoming)
	byID := map[int]GachaPoolStatus{}
	for _, p := range merged.Pools {
		byID[p.PoolID] = p
	}
	if len(byID) != 3 {
		t.Fatalf("expected 3 merged pools, got %d", len(byID))
	}
	if byID[1001].DrawCount != 60 || byID[1001].LastGachaTime != 2000 {
		t.Fatalf("older backup should not rollback pool 1001: got %+v", byID[1001])
	}
	if byID[2001].DrawCount != 15 {
		t.Fatalf("pool 2001 from base should be preserved: got %+v", byID[2001])
	}
	if byID[3001].DrawCount != 10 {
		t.Fatalf("pool 3001 from incoming should be added: got %+v", byID[3001])
	}
}
