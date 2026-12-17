package app

import (
	"strings"
	"testing"

	"kogyokubox/internal/data"
)

func TestGachaAccountSwitchReloadsArchiveWithoutCrossTalk(t *testing.T) {
	t.Setenv("LOCALAPPDATA", t.TempDir())
	if err := data.SaveGachaArchive(data.GachaArchive{
		Schema:     1,
		PlayerUID:  "111111",
		PlayerName: "账号A",
		Records: []data.GachaRecord{
			{RecordID: 1, SubIndex: 0, PoolID: 1002, GachaType: 1, ItemType: 1, ItemID: 104001, ItemNum: 1, GachaTime: 1797475515},
		},
	}); err != nil {
		t.Fatal(err)
	}
	if err := data.SaveGachaArchive(data.GachaArchive{
		Schema:     1,
		PlayerUID:  "222222",
		PlayerName: "账号B",
		Records: []data.GachaRecord{
			{RecordID: 2, SubIndex: 0, PoolID: 1001, GachaType: 1, ItemType: 1, ItemID: 101010, ItemNum: 1, GachaTime: 1797475600},
			{RecordID: 2, SubIndex: 1, PoolID: 1001, GachaType: 1, ItemType: 9, ItemID: 10014, ItemNum: 1, GachaTime: 1797475600},
		},
	}); err != nil {
		t.Fatal(err)
	}

	app := newNativeApp(buildInfo{}, false)
	app.inventory = &nativeInventory{PlayerUID: "111111", PlayerName: "账号A"}
	app.ensureGachaLoaded()
	if app.gachaState.archive.PlayerUID != "111111" || len(app.gachaState.archive.Records) != 1 {
		t.Fatalf("account A load failed: %+v", app.gachaState.archive)
	}

	// 切换到账号 B，应自动重载账号 B 的本地存档
	app.inventory = &nativeInventory{PlayerUID: "222222", PlayerName: "账号B"}
	app.ensureGachaLoaded()
	if app.gachaState.archive.PlayerUID != "222222" || len(app.gachaState.archive.Records) != 2 {
		t.Fatalf("account B switch failed: %+v", app.gachaState.archive)
	}

	// 切换到没有本地存档的新账号 C，应清空旧账号展示避免串号
	app.inventory = &nativeInventory{PlayerUID: "333333", PlayerName: "账号C"}
	app.ensureGachaLoaded()
	if app.gachaState.archive.PlayerUID != "333333" || len(app.gachaState.archive.Records) != 0 {
		t.Fatalf("account C should not inherit old archive: %+v", app.gachaState.archive)
	}
}

func TestGachaSyncShowsClearErrorWhenPluginDisabled(t *testing.T) {
	t.Setenv("LOCALAPPDATA", t.TempDir())
	app := newNativeApp(buildInfo{}, false)
	app.settings.PetPluginEnabled = false
	app.syncGachaFromPlugin()
	if !app.gachaState.isError || !strings.Contains(app.gachaState.message, "开启") {
		t.Fatalf("expected error guidance when plugin disabled, got isError=%v msg=%q", app.gachaState.isError, app.gachaState.message)
	}
}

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
