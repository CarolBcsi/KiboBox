package app

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func TestComputeStaminaStateProjectionAndDroplets(t *testing.T) {
	baseAt := time.Date(2026, 12, 12, 21, 50, 0, 0, time.Local)
	now := baseAt.Add(10*time.Minute + 30*time.Second) // +630s

	st := &nativeStamina{
		Current:         85,
		Max:             300,
		RecoverElapsed:  150, // 150 + 630 = 780s = 2*360 + 60s -> +2 点, 剩 300s (05:00)
		RecoverInterval: 360,
		CollectedAt:     baseAt.Unix(),
		DropletExpireAt: now.Add(8*24*time.Hour + 5*time.Hour + 12*time.Minute).Unix(),
	}
	inv := &nativeInventory{
		Stamina: st,
		Items: []nativeInventoryItem{
			{ID: 100010, Count: 1},
			{ID: 100011, Count: 2},
			{ID: 100000, Count: 16},
		},
	}

	got, ok := computeStaminaState(st, inv, time.Time{}, now)
	if !ok {
		t.Fatal("expected stamina state to be valid")
	}
	if got.Current != 87 {
		t.Fatalf("Current = %d, want 87", got.Current)
	}
	if got.NextRecoverIn != 300*time.Second {
		t.Fatalf("NextRecoverIn = %v, want 5m0s", got.NextRecoverIn)
	}
	wantFull := 300*time.Second + time.Duration((300-87-1)*360)*time.Second
	if got.FullRecoverIn != wantFull {
		t.Fatalf("FullRecoverIn = %v, want %v", got.FullRecoverIn, wantFull)
	}
	if got.IsNearFull || got.IsFull {
		t.Fatalf("unexpected full flags: near=%v full=%v", got.IsNearFull, got.IsFull)
	}
	if got.TimedDroplets != 3 || got.NormalDroplets != 16 || got.DropletStamina != 19*60 {
		t.Fatalf("droplets mismatch: %+v", got)
	}
	if badge := formatDropletRemain(got.TimedDropletRemain); badge != "8天5小时后过期" {
		t.Fatalf("droplet remain = %q, want 8d5h", badge)
	}
}

func TestComputeStaminaStateNearFullAndFull(t *testing.T) {
	now := time.Date(2026, 12, 12, 22, 0, 0, 0, time.Local)
	near, _ := computeStaminaState(&nativeStamina{
		Current:         270,
		Max:             300,
		RecoverInterval: 360,
		CollectedAt:     now.Unix(),
	}, nil, time.Time{}, now)
	if !near.IsNearFull || near.IsFull {
		t.Fatalf("270/300 should be near full only: %+v", near)
	}

	full, _ := computeStaminaState(&nativeStamina{
		Current:         299,
		Max:             300,
		RecoverElapsed:  0,
		RecoverInterval: 360,
		CollectedAt:     now.Add(-10 * time.Minute).Unix(),
	}, nil, time.Time{}, now)
	if !full.IsFull || full.IsNearFull || full.Current != 300 {
		t.Fatalf("expected capped 300/300 full state: %+v", full)
	}
}

func TestTopStaminaBadgeAndPopover(t *testing.T) {
	t.Setenv("LOCALAPPDATA", t.TempDir())
	app := newNativeApp(buildInfo{}, false)
	now := time.Now()
	app.loadLocalData()
	app.inventory = &nativeInventory{
		PlayerName: "夏川真凉",
		Stamina: &nativeStamina{
			Current:         87,
			Max:             300,
			RecoverElapsed:  146,
			RecoverInterval: 360,
			CollectedAt:     now.Unix(),
			DropletExpireAt: now.Add(8*24*time.Hour + 5*time.Hour + 10*time.Minute).Unix(),
		},
		Items: []nativeInventoryItem{
			{ID: 100010, Count: 1},
			{ID: 100000, Count: 16},
		},
	}

	tt := ui.NewTester(app.view, 1280, 720)
	tt.Frame()

	if !tt.HasExactText("87/300") {
		t.Fatal("topBar should display stamina 87/300")
	}
	if _, ok := tt.Find("stamina-popover"); ok {
		t.Fatal("stamina popover should be closed initially")
	}

	if _, ok := tt.Find("原初之流"); !ok {
		t.Fatal("stamina badge button not found")
	}
	tt.Click("原初之流")
	tt.Frame()

	if _, ok := tt.Find("stamina-popover"); !ok {
		t.Fatal("stamina popover did not open after click")
	}
	for _, want := range []string{"原初之流", "恢复中", "下次恢复", "全部回满", "预计回满", "凝萃原初水滴", "8天5小时后过期", "原初水滴", "可恢复 +1020"} {
		if !tt.HasText(want) {
			t.Fatalf("stamina popover missing text %q", want)
		}
	}
	for _, icon := range []string{staminaIconPath, dropletTimedIconPath, dropletNormalIconPath} {
		if bmp, hit := app.assets.lookup(thumbKey{Path: icon, Size: 32}); !hit || bmp == nil {
			t.Fatalf("expected icon %q warmed in cache on first open", icon)
		}
	}

	tt.Advance(900 * time.Millisecond)
	tt.Frame()
	if tt.Animating() {
		t.Fatal("stamina popover still animating after 900ms")
	}

	app.staminaTick.Set(now.Unix() + 1)
	tt.Frame()
	if tt.Animating() {
		t.Fatal("staminaTick triggered enter animation again!")
	}

	// 模拟后台触发 a.invalidate()（如刷新图标淡出、Toast 消失、更新检查返回）重建 topBar 时，
	// 挂在 rev 之外的 staminaModal 不应消失或重播缩放/位移入场动画。
	beforeRect, ok := tt.Find("stamina-popover")
	if !ok {
		t.Fatal("stamina popover missing before invalidate")
	}
	app.invalidate()
	tt.Frame()
	afterRect, ok := tt.Find("stamina-popover")
	if !ok {
		t.Fatal("stamina popover disappeared after invalidate")
	}
	if beforeRect != afterRect {
		t.Fatalf("stamina popover rect changed after invalidate: before=%+v after=%+v", beforeRect, afterRect)
	}

	// 点击外部空白处应正常收起浮层。
	tt.ClickAt(ui.Point{X: 20, Y: 20})
	tt.Frame()
	if app.staminaOpen.Peek() {
		t.Fatal("clicking outside should close stamina popover")
	}

	// 验证浮层水平居中于「用户名胶囊 + 体力胶囊」联合区域，并在用户名与体力变化后重新居中。
	measureGroup := func(hasPlayer bool) (float32, float32) {
		t.Helper()
		staminaRect, ok := tt.Find("原初之流")
		if !ok {
			t.Fatal("stamina badge not found")
		}
		groupLeft := staminaRect.X
		groupRight := staminaRect.X + staminaRect.W
		if hasPlayer {
			playerRect, ok := tt.Find("player-name-badge")
			if !ok {
				t.Fatal("player-name-badge not found")
			}
			if playerRect.X < groupLeft {
				groupLeft = playerRect.X
			}
			if playerRect.X+playerRect.W > groupRight {
				groupRight = playerRect.X + playerRect.W
			}
		}
		return groupLeft, groupRight
	}

	assertCenteredOnGroup := func(groupLeft, groupRight float32) {
		t.Helper()
		popRect, ok := tt.Find("stamina-popover")
		if !ok {
			t.Fatal("stamina-popover not found")
		}
		gotCenter := popRect.X + popRect.W/2
		wantCenter := (groupLeft + groupRight) / 2
		diff := gotCenter - wantCenter
		if diff < 0 {
			diff = -diff
		}
		if diff > 1.5 {
			t.Fatalf("popover center = %.2f, want %.2f (group=[%.2f, %.2f], pop=%+v)", gotCenter, wantCenter, groupLeft, groupRight, popRect)
		}
	}

	groupLeft, groupRight := measureGroup(true)
	tt.Click("原初之流")
	tt.Frame()
	tt.Advance(900 * time.Millisecond)
	tt.Frame()
	assertCenteredOnGroup(groupLeft, groupRight)

	// 关闭后变更用户名长度与体力位数，再次打开应按最新联合位置居中。
	tt.ClickAt(ui.Point{X: 20, Y: 20})
	tt.Frame()
	app.inventory.PlayerName = "超级无敌非常长的账户名测试"
	app.inventory.Stamina.Current = 300
	app.invalidate()
	tt.Frame()
	groupLeft, groupRight = measureGroup(true)
	tt.Click("原初之流")
	tt.Frame()
	tt.Advance(900 * time.Millisecond)
	tt.Frame()
	assertCenteredOnGroup(groupLeft, groupRight)

	// 无用户名时，居中于体力胶囊本身。
	tt.ClickAt(ui.Point{X: 20, Y: 20})
	tt.Frame()
	app.inventory.PlayerName = ""
	app.invalidate()
	tt.Frame()
	groupLeft, groupRight = measureGroup(false)
	tt.Click("原初之流")
	tt.Frame()
	tt.Advance(900 * time.Millisecond)
	tt.Frame()
	assertCenteredOnGroup(groupLeft, groupRight)
}
