package app

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func TestStorageSortToggle(t *testing.T) {
	t.Setenv("LOCALAPPDATA", t.TempDir())
	app := newNativeApp(buildInfo{}, false)
	app.loadLocalData()
	app.inventory = &nativeInventory{
		Items: []nativeInventoryItem{
			{ID: 1400501, Name: "普通玉米粉", Count: 1847, ItemType: 317, Rarity: 0},
			{ID: 1400101, Name: "普通金麦面粉", Count: 273, ItemType: 317, Rarity: 0},
			{ID: 1400102, Name: "优质金麦面粉", Count: 926, ItemType: 317, Rarity: 0},
			{ID: 353005, Name: "空铁锭", Count: 158, ItemType: 350, Rarity: 3},
			{ID: 350006, Name: "木炭", Count: 53034, ItemType: 350, Rarity: 0},
		},
	}
	app.buildStorageRows()
	app.buildStorageGroups()

	// 默认应为游戏顺序：ItemType 升序 -> Rarity 降序 -> ID 升序
	wantGame := []int64{1400101, 1400102, 1400501, 353005, 350006}
	for i, id := range wantGame {
		if app.storageRows[i].Item.ID != id {
			t.Fatalf("game sort[%d] = %d, want %d", i, app.storageRows[i].Item.ID, id)
		}
	}

	app.page.Set(nativePageStorage)
	tt := ui.NewTester(app.view, 1280, 720)
	tt.Frame()
	if !tt.HasText("游戏顺序") || !tt.HasText("按数量") {
		t.Fatal("storage toolbar missing sort toggle labels")
	}

	tt.Click("按数量")
	tt.Frame()
	tt.Advance(400 * time.Millisecond)
	tt.Frame()

	wantCount := []int64{350006, 1400501, 1400102, 1400101, 353005}
	for i, id := range wantCount {
		if app.storageRows[i].Item.ID != id {
			t.Fatalf("count sort[%d] = %d, want %d", i, app.storageRows[i].Item.ID, id)
		}
	}

	// 验证持久化恢复
	app2 := newNativeApp(buildInfo{}, false)
	app2.loadLocalData()
	if app2.storage.sortMode != 1 {
		t.Fatalf("reloaded sortMode = %d, want 1", app2.storage.sortMode)
	}
}

func TestStorageDetailCopyName(t *testing.T) {
	t.Setenv("LOCALAPPDATA", t.TempDir())
	app := newNativeApp(buildInfo{}, false)
	app.loadLocalData()
	var copied string
	app.copyTextFn = func(text string) { copied = text }
	app.inventory = &nativeInventory{
		Items: []nativeInventoryItem{
			{ID: 1400501, Name: "普通玉米粉", Count: 1847, ItemType: 317, Rarity: 0},
		},
	}
	app.buildStorageRows()
	app.buildStorageGroups()
	app.storage.selected = "普通玉米粉"
	app.storage.detailOpen.Set(true)
	app.page.Set(nativePageStorage)

	tt := ui.NewTester(app.view, 1280, 720)
	tt.Frame()
	tt.Click("storage-detail-name")
	tt.Frame()
	if copied != "普通玉米粉" {
		t.Fatalf("copied = %q, want 普通玉米粉", copied)
	}
	if !tt.HasText("已复制：普通玉米粉") {
		t.Fatal("missing copy toast")
	}
}
