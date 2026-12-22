package app

import (
	"log"
	"runtime"

	"github.com/egoist/mygo"
)

// shouldCloseToTray 判断主窗口关闭事件是否应改为隐藏到系统托盘。
// 应用已经进入退出流程时必须放行窗口关闭，避免退出被重新拦截。
func shouldCloseToTray(enabled, quitting bool) bool {
	return enabled && !quitting
}

func (a *nativeApp) ensureSystemTray() bool {
	if a.tray != nil {
		return true
	}

	icon, err := a.currentIconPNG()
	if err != nil {
		log.Printf("系统托盘图标失败：%v", err)
	}
	menu := a.buildTrayMenu()
	tray, err := mygo.NewTray(mygo.TrayOptions{
		ID:      "kogyokubox",
		Icon:    icon,
		ToolTip: "小玉工具箱",
	})
	if err != nil {
		log.Printf("创建系统托盘失败：%v", err)
		return false
	}
	a.tray = tray
	a.tray.OnClick(a.showMainFromTray)
	if runtime.GOOS == "linux" {
		// Linux 的托盘实现需要保留菜单，面板会用激活事件触发 OnClick。
		a.tray.SetMenu(menu)
	} else {
		// Windows 和 macOS 左键由 OnClick 唤出主窗口，右键动态生成菜单以反映壁纸状态。
		a.tray.OnRightClick(func() {
			a.tray.SetMenu(a.buildTrayMenu())
			defer a.tray.SetMenu(nil)
			a.tray.PopUpMenu()
		})
	}
	return true
}

func (a *nativeApp) buildTrayMenu() *mygo.Menu {
	items := []*mygo.MenuItem{
		{Label: "打开小玉工具箱", Click: func(*mygo.MenuItem, *mygo.Window) {
			a.showMainFromTray()
		}},
	}
	if wallpaperFeatureEnabled && a.wallpaperIsActive() {
		pauseLabel := "暂停壁纸"
		if a.wallpaperIsManualPaused() {
			pauseLabel = "恢复壁纸"
		}
		items = append(items,
			mygo.Separator(),
			&mygo.MenuItem{Label: pauseLabel, Click: func(*mygo.MenuItem, *mygo.Window) {
				a.toggleWallpaperManualPause()
			}},
		)
	}
	items = append(items,
		mygo.Separator(),
		&mygo.MenuItem{Label: "关闭软件", Click: func(*mygo.MenuItem, *mygo.Window) {
			a.quitting = true
			mygo.App.Quit()
		}},
	)
	return mygo.NewMenu(items)
}

func (a *nativeApp) showMainFromTray() {
	if a.shuttingDown {
		return
	}
	if a.win != nil {
		if a.win.IsMinimized() {
			a.win.Restore()
		}
		a.win.Show()
		a.win.Focus()
	}
	a.destroySystemTray()
}

func (a *nativeApp) destroySystemTray() {
	if a.tray != nil {
		a.tray.Destroy()
		a.tray = nil
	}
}
