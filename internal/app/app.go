package app

import (
	"encoding/json"
	"log"
	"time"

	"kogyokubox/assets"
	"kogyokubox/internal/updater"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// buildInfo 由 build.ps1 在编译前写入 assets/data/version.json，包含版本号、构建日期与 UTC 构建时间。
type buildInfo = updater.BuildInfo

func loadBuildInfo() buildInfo {
	fallback := buildInfo{Version: "0.6.12", Display: "0.6.12"}
	raw, err := assets.ReadFile("data/version.json")
	if err != nil {
		return fallback
	}
	var info buildInfo
	if json.Unmarshal(raw, &info) != nil || info.Display == "" {
		return fallback
	}
	return info
}

// Run starts the native desktop application.
func Run() {
	build := loadBuildInfo()
	updater.SetBuildInfo(build)
	updater.WaitForParentExit()
	updater.CleanupStalePartFile()
	updater.ApplyPendingUpdate()

	mygo.App.SetName("小玉工具箱")
	// 置顶是窗口自己的状态，必须在 NewWindow 之前读出来，否则启动那一下要先被别的窗口压住。
	pinned := readAlwaysOnTop()

	application := newNativeApp(build, pinned)
	application.animateLaunch = true
	application.loadLocalData()
	application.applyThemeSetting()
	mygo.App.OnBeforeQuit(func(*mygo.QuitEvent) {
		application.quitting = true
	})
	mygo.App.OnQuitCanceled(func() {
		application.quitting = false
	})
	mygo.App.OnWillQuit(func(*mygo.QuitEvent) {
		application.shutdownWallpaper()
		application.shutdownHUDAndPlugins()
		application.destroySystemTray()
	})

	mygo.App.WhenReady(func() {
		// 新版本能正常跑满 30 秒才删旧 exe，启动即崩时还留有回退余地。
		time.AfterFunc(30*time.Second, updater.CleanupOldExecutable)
		window := mygo.NewWindow(mygo.WindowOptions{
			Title:             "小玉工具箱 " + build.Display,
			Width:             1260,
			Height:            900,
			MinWidth:          1000,
			MinHeight:         680,
			StateKey:          "catalog",
			TitleBarStyle:     mygo.TitleBarHidden,
			TitleBarHeight:    int(topBarHeight),
			HideWindowButtons: true,
			AlwaysOnTop:       pinned,
			BackgroundColor:   "light-dark(#f4f4f6, #141416)",
			Content:           ui.View(application.view),
		})
		application.win = window
		application.assets.enableAsync(func() {
			if w := application.win; w != nil {
				w.Update(func() { application.invalidate() })
			}
		})
		window.OnClose(func(event *mygo.CloseEvent) {
			if shouldCloseToTray(application.settings.CloseToTrayOnClose || (wallpaperFeatureEnabled && application.wallpaperIsActive()), application.quitting) && application.ensureSystemTray() {
				event.PreventDefault()
				window.Hide()
				return
			}
			application.shutdownWallpaper()
			application.shutdownHUDAndPlugins()
		})
		if err := application.applySavedIcon(); err != nil {
			log.Printf("应用程序图标失败: %v", err)
		}
		application.startSplashWarmup()
		// 后台静默探测游戏数据源并写入配置，避免在窗口弹出前重复解析快照或扫描多盘符目录。
		go func() {
			if _, err := probeDataSource(true); err != nil {
				log.Printf("数据源检测失败: %v", err)
			}
		}()
		application.initStartupUpdateCheck()
		application.initStartupPluginUpdateCheck()
		// 旧版按哈希分目录的安装先迁到固定目录，采集桥和游戏注入都跟着换过去。
		application.ensurePetPluginLive()
		// 恢复上次关闭小玉时被动停用的模组配置，再启动采集桥与 HUD。
		application.restorePetPluginModsOnLaunch()
		// 插件已启用时随窗口启动采集桥；停用或退出时再收掉。
		application.syncPetBridge()
		// 若开启了后台自动同步，随窗口启动定时静默同步。
		application.syncPetAutoSyncTimer()
		// 监听游戏首次上线（或重启后新进程进入大世界），自动同步一次。
		application.syncPetGameConnectWatcher()
		// 游戏侧注入只补缺口：已被 AzurLua「修复注入」接管时不抢，设置页会提示恢复。
		application.ensurePetGameSide()
		// 后台静默探寻本机国服 / 台服 / 日服客户端，自动补齐未配置区服，绝不擅自切换当前指向。
		application.discoverPetGameClientsAsync(false)
		// 游戏 HUD：游戏进程在就贴在屏幕右上角，F8 只做临时显隐。
		application.initPluginHUD()
		// 桌面卡片独立于游戏和采集桥，离线时沿用本地快照。
		application.invalidateDesktopWidget()
		// 动态壁纸：扫描托管库与本地目录，若上次已开启则自动恢复。
		if wallpaperFeatureEnabled {
			application.initWallpaper()
		}
	})

	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
	application.shutdownWallpaper()
	application.shutdownHUDAndPlugins()
}
