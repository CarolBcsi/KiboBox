package app

import (
	"os"
	"path/filepath"
	"testing"
	"testing/synctest"
	"time"
)

func TestLiveWatchDetectsChange(t *testing.T) {
	previous := petsLiveInterval
	petsLiveInterval = 40 * time.Millisecond
	defer func() { petsLiveInterval = previous }()

	dir := t.TempDir()
	path := filepath.Join(dir, "data.json")
	if err := os.WriteFile(path, []byte(`{"pets_export":{"pets":[]}}`), 0o644); err != nil {
		t.Fatalf("写入临时快照：%v", err)
	}

	stop := make(chan struct{})
	defer close(stop)
	type report struct {
		path string
		size int64
	}
	calls := make(chan report, 8)
	go (&nativeApp{}).watchPetsFile(stop, path, func(changed string, size int64, _ time.Time) {
		calls <- report{changed, size}
	})

	// 轮询每轮都会把 stat 报上来，去重是 applyLiveStat 的事。
	select {
	case first := <-calls:
		if first.path != path {
			t.Fatalf("回调路径不对：%q", first.path)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("轮询没有报出 stat")
	}

	want := int64(len(`{"pets_export":{"pets":[],"total_pets":1}}`))
	if err := os.WriteFile(path, []byte(`{"pets_export":{"pets":[],"total_pets":1}}`), 0o644); err != nil {
		t.Fatalf("改写临时快照：%v", err)
	}
	for {
		select {
		case got := <-calls:
			if got.size == want {
				return
			}
		case <-time.After(3 * time.Second):
			t.Fatal("文件变了没有报出新的大小")
		}
	}
}

func TestApplyLiveStatDedupesAndGates(t *testing.T) {
	// 等异步缓存写完再恢复 LOCALAPPDATA、清理临时目录。
	t.Setenv("LOCALAPPDATA", t.TempDir())
	synctest.Test(t, testApplyLiveStatDedupesAndGates)
}

func testApplyLiveStatDedupesAndGates(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "data.json")
	payload := `{"pets_export":{"pets":[{"guid":"a","pet_id":1,"name":"小芽狐","lv":10,"grade_rank":2}],"total_pets":1}}`
	if err := os.WriteFile(path, []byte(payload), 0o644); err != nil {
		t.Fatalf("写入临时快照：%v", err)
	}

	app := newNativeApp(buildInfo{}, false)
	app.petsState.live = true

	// 不在「我的奇波 / 图鉴」页时，统计到变化也不重读。
	app.page.Set(nativePageCraft)
	app.petSourcePath = path
	app.applyLiveStat(path, 10, time.Unix(1, 0))
	if app.pets != nil {
		t.Fatal("离开奇波页时不该重读快照")
	}

	app.page.Set(nativePagePets)
	app.applyLiveStat(path, 10, time.Unix(1, 0))
	if app.pets == nil {
		t.Fatal("回到奇波页后应该重读一次")
	}

	// 同样的 size/mtime 再来一次，应该被去重挡掉。
	app.pets = nil
	app.applyLiveStat(path, 10, time.Unix(1, 0))
	if app.pets != nil {
		t.Fatal("stat 没变却重复重读了")
	}

	// 上次读取失败过，就算 stat 没变也要强制重读。
	app.petsErr = os.ErrNotExist
	app.applyLiveStat(path, 10, time.Unix(1, 0))
	if app.pets == nil || app.petsErr != nil {
		t.Fatal("读取失败之后应该强制重读并恢复正常")
	}
}

func TestSetPetsLiveStopsWatcher(t *testing.T) {
	app := newNativeApp(buildInfo{}, false)
	// 没有窗口就没有轮询，但开关本身要能翻回来。
	app.setPetsLive(true)
	if !app.petsState.live {
		t.Fatal("打开实时同步后开关应该是开的")
	}
	if app.liveStop != nil {
		t.Fatal("没有窗口时不应该启动轮询")
	}
	app.setPetsLive(false)
	if app.petsState.live {
		t.Fatal("关掉实时同步后开关应该是关的")
	}
}

func TestSetPetsLiveKeepsDetailDefaults(t *testing.T) {
	t.Setenv("LOCALAPPDATA", t.TempDir())
	app := newNativeApp(buildInfo{}, false)
	cfg := defaultReleaseConfig()
	cfg.DetailCollapsed = false
	cfg.DetailSections["genes"] = true
	app.releaseConfig = cfg
	app.petsState.live = true
	app.petsState.detailOpen = false
	app.petsState.sections["genes"] = false

	app.setPetsLive(false)

	saved := loadReleaseConfig()
	if saved.DetailCollapsed != false {
		t.Fatal("实时同步开关不该把详情收起状态写成默认值")
	}
	if !saved.DetailSections["genes"] {
		t.Fatal("实时同步开关不该覆盖详情区块默认值")
	}
}

func TestReloadPetsDropsMissingSelection(t *testing.T) {
	// 等异步缓存写完再恢复 LOCALAPPDATA、清理临时目录。
	t.Setenv("LOCALAPPDATA", t.TempDir())
	synctest.Test(t, testReloadPetsDropsMissingSelection)
}

func testReloadPetsDropsMissingSelection(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "data.json")
	payload := `{"pets_export":{"pets":[{"guid":"a","pet_id":1,"name":"小芽狐","lv":10,"grade_rank":2}],"total_pets":1}}`
	if err := os.WriteFile(path, []byte(payload), 0o644); err != nil {
		t.Fatalf("写入临时快照：%v", err)
	}

	app := newNativeApp(buildInfo{}, false)
	app.petsState.selected = "gone"
	app.reloadPets(path)
	if app.pets == nil || len(app.pets.Pets) != 1 {
		t.Fatalf("快照没有读进来：%+v", app.pets)
	}
	if app.petsState.selected != "" {
		t.Fatal("选中项已经不在快照里，应该被清空")
	}
	if len(app.releaseVerdicts) != 1 {
		t.Fatalf("重读之后应该重算判定，得到 %d 条", len(app.releaseVerdicts))
	}
}
