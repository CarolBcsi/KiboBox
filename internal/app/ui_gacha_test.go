package app

import (
	"testing"

	"kogyokubox/internal/data"
)

func TestResolveGachaMergeBaseCrossAccountIsolation(t *testing.T) {
	t.Setenv("LOCALAPPDATA", t.TempDir())

	// 预先为账号 B 写入一条本地记录
	archB := data.GachaArchive{
		PlayerUID:  "20002",
		PlayerName: "账号B",
		Records:    []data.GachaRecord{{RecordID: 1, GachaType: 1, PoolID: 1001, ItemType: 8, ItemID: 104001, GachaTime: 100}},
	}
	if err := data.SaveGachaArchive(archB); err != nil {
		t.Fatalf("SaveGachaArchive B: %v", err)
	}

	// 当前界面处于账号 A
	app := &nativeApp{
		gachaState: nativeGachaState{
			archive: data.GachaArchive{
				PlayerUID:  "10001",
				PlayerName: "账号A",
				Records:    []data.GachaRecord{{RecordID: 99, GachaType: 1, PoolID: 1001, ItemType: 8, ItemID: 101010, GachaTime: 50}},
			},
		},
	}

	// 导入账号 B 的备份时，base 应自动切换为账号 B 的存档，绝不混入账号 A 的记录
	incomingB := data.GachaArchive{
		PlayerUID:  "20002",
		PlayerName: "账号B",
		Records:    []data.GachaRecord{{RecordID: 2, GachaType: 1, PoolID: 1001, ItemType: 8, ItemID: 101008, GachaTime: 200}},
	}
	base := app.resolveGachaMergeBase(incomingB)
	merged, added := data.MergeGachaArchive(base, incomingB)
	if merged.PlayerUID != "20002" {
		t.Fatalf("expected UID 20002, got %q", merged.PlayerUID)
	}
	if added != 1 || len(merged.Records) != 2 {
		t.Fatalf("expected 2 records for account B (1 existing + 1 added), got len=%d added=%d", len(merged.Records), added)
	}
	for _, r := range merged.Records {
		if r.RecordID == 99 {
			t.Fatalf("account A record leaked into account B archive")
		}
	}

	// 导入从未落盘的新账号 C 时，应返回空 base 而非账号 A
	incomingC := data.GachaArchive{
		PlayerUID:  "30003",
		PlayerName: "账号C",
		Records:    []data.GachaRecord{{RecordID: 3, GachaType: 1, PoolID: 1001, ItemType: 8, ItemID: 101007, GachaTime: 300}},
	}
	baseC := app.resolveGachaMergeBase(incomingC)
	if baseC.PlayerUID != "30003" || len(baseC.Records) != 0 {
		t.Fatalf("expected clean base for new account C, got %+v", baseC)
	}
}
