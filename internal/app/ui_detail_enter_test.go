package app

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func TestPanelEnterAnimation(t *testing.T) {
	app := newNativeApp(buildInfo{Version: "0.4.21", Display: "0.4.21"}, false)
	app.loadLocalData()
	tt := ui.NewTester(app.view, 1260, 900)
	tt.Frame()
	if app.panelIn == nil {
		t.Fatal("panel animation was not initialized")
	}
	if got := app.panelIn.Get(); got != 1 {
		t.Fatalf("panel starts at %v, want 1", got)
	}
	app.playPanelEnter()
	if got := app.panelIn.Get(); got != 0 {
		t.Fatalf("panel entrance starts at %v, want 0", got)
	}
	tt.Advance(100 * time.Millisecond)
	if got := app.panelIn.Get(); got <= 0 || got >= 1 {
		t.Fatalf("panel entrance is not in flight halfway, value=%v", got)
	}
	tt.Advance(200 * time.Millisecond)
	if got := app.panelIn.Get(); got != 1 {
		t.Fatalf("panel entrance did not settle, value=%v", got)
	}
}

func TestLaunchEntranceAnimation(t *testing.T) {
	app := newNativeApp(buildInfo{Version: "0.4.21", Display: "0.4.21"}, false)
	app.animateLaunch = true
	app.loadLocalData()
	tt := ui.NewTester(app.view, 1260, 900)
	tt.Frame()
	if app.splashAt.IsZero() {
		t.Fatal("splash animation did not start on first frame")
	}
	if app.splashDone.Peek() {
		t.Fatal("splash finished immediately on first frame")
	}
	// 推进到中段（停留和扫光区间）验证渲染不报错且尚未结束
	tt.Advance(1400 * time.Millisecond)
	tt.Frame()
	if app.splashDone.Peek() {
		t.Fatal("splash finished too early at 1400ms")
	}
	// 推进过总时长，验证开屏自动收尾并卸载
	tt.Advance(900 * time.Millisecond)
	tt.Frame()
	if !app.splashDone.Peek() {
		t.Fatal("splash did not finish after splashTotal")
	}
}

func TestSplashWarmupPopulatesCaches(t *testing.T) {
	t.Setenv("LOCALAPPDATA", t.TempDir())
	app := newNativeApp(buildInfo{Version: "0.4.21", Display: "0.4.21"}, false)
	app.loadLocalData()

	start := time.Now()
	<-app.startSplashWarmup()
	elapsed := time.Since(start)
	t.Logf("splash warmup finished in %v", elapsed)

	if app.cookCache == nil {
		t.Fatal("splash warmup did not populate cookCache")
	}
	if app.catalog != nil && len(app.catalog.Items) > 0 {
		art, pixel := catalogCardArt(&app.catalog.Items[0], app.settings.PetArtStyle)
		if art != "" {
			if _, hit := app.assets.lookup(thumbKey{Path: art, Size: 126, Pixel: pixel, Shadow: true}); !hit {
				t.Fatalf("catalog first card art %q was not warmed", art)
			}
		}
	}
	if app.crafting != nil && len(app.crafting.Items) > 0 {
		path := nativeDataImagePath(app.crafting.Items[0].Image)
		if path != "" {
			size, pixel := imageThumbSpec(path, 38, 38)
			if _, hit := app.assets.lookup(thumbKey{Path: path, Size: size, Pixel: pixel}); !hit {
				t.Fatalf("craft first icon %q (size=%d pixel=%v) was not warmed", path, size, pixel)
			}
		}
	}
	if app.homestead != nil && len(app.homestead.Foods) > 0 {
		for i := range app.homestead.Foods {
			path := nativeDataImagePath(app.homestead.Foods[i].Image)
			if path == "" {
				continue
			}
			size, pixel := imageThumbSpec(path, 38, 38)
			if _, hit := app.assets.lookup(thumbKey{Path: path, Size: size, Pixel: pixel}); !hit {
				t.Fatalf("home dish icon %q (size=%d pixel=%v) was not warmed", path, size, pixel)
			}
			break
		}
	}
}
