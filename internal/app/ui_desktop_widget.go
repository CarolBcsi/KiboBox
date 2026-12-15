package app

import (
	"time"

	"kogyokubox/internal/widget"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

type desktopWidgetWindow struct {
	win                    *mygo.Window
	controller             *widget.Controller
	model                  *ui.Signal[desktopWidgetModel]
	pinned, placing, moved bool
}

// 设置、主题、全量和增量快照都走同一个入口。启动读配置和离屏测试时没有主窗口。
func (a *nativeApp) invalidateDesktopWidget() {
	if a.win == nil || a.shuttingDown {
		return
	}
	if !a.settings.DesktopWidgetEnabled {
		a.closeDesktopWidget()
		return
	}
	now := time.Now()
	st, ok := a.currentStaminaState(now)
	if ok {
		a.ensureStaminaTicker()
	}
	if a.desktopWidget == nil {
		a.openDesktopWidget(a.desktopWidgetModelAt(now, st))
		a.wakeStaminaTicker()
		return
	}
	d := a.desktopWidget
	if pin := a.settings.DesktopWidgetPinTop; pin != d.pinned {
		d.setPinned(pin)
	}
	a.updateDesktopWidget(now, st)
}

func (a *nativeApp) openDesktopWidget(m desktopWidgetModel) {
	d := &desktopWidgetWindow{model: ui.NewSignalFunc(m, sameDesktopWidget)}
	a.desktopWidget = d
	x, y := desktopWidgetPosition(mygo.Screen.Displays(), a.settings.DesktopWidgetX, a.settings.DesktopWidgetY, m.height())
	d.win = mygo.NewWindow(mygo.WindowOptions{
		Title: "小玉桌面小组件", Panel: true, Hidden: true,
		Width: desktopWidgetW, Height: m.height(), Position: &mygo.Point{X: x, Y: y},
		Frameless: true, Transparent: true, DisableShadow: true,
		DisableResize: true, DisableFocus: true, DisableMinimize: true, DisableMaximize: true,
		AlwaysOnTop: a.settings.DesktopWidgetPinTop, BackgroundColor: "transparent",
		Content: ui.View(a.desktopWidgetView),
	})
	d.controller = widget.Attach(d.win.NativeHandle(), func() {
		if a.desktopWidget == d {
			a.placeDesktopWidget()
		}
	})
	// Windows 上 Panel 自带置顶样式，首次显示前即使选择的是置底也要显式应用。
	d.setPinned(a.settings.DesktopWidgetPinTop)
	d.win.OnMove(func() {
		// 只记录用户拖动，真正的夹紧和持久化由原生窗口的 WM_EXITSIZEMOVE 统一处理。
		// 这样拖动过程中不会逐帧写 settings.json。
		if a.desktopWidget == d && !d.placing && !d.win.IsMinimized() {
			d.moved = true
		}
	})
	d.win.OnClosed(func() {
		if a.desktopWidget == d {
			a.desktopWidget = nil
		}
	})
	d.win.ShowInactive()
}

func (d *desktopWidgetWindow) setPinned(pin bool) {
	d.pinned = pin
	d.controller.SetPinned(pin)
	d.win.SetAlwaysOnTop(pin)
}

func (a *nativeApp) updateDesktopWidget(now time.Time, st staminaViewState) {
	d := a.desktopWidget
	if d == nil {
		return
	}
	next := a.desktopWidgetModelAt(now, st)
	previous := d.model.Peek()
	if sameDesktopWidget(previous, next) {
		return
	}
	d.model.Set(next)
	if next.height() != previous.height() {
		d.placing = true
		d.win.SetSize(desktopWidgetW, next.height())
		d.placing = false
		a.placeDesktopWidget()
	}
	d.win.Invalidate()
}

func desktopWidgetPosition(displays []mygo.Display, savedX, savedY *int, height int) (int, int) {
	x, y, w, h, _ := primaryHUDWorkAreaFrom(displays)
	primary := mygo.Rectangle{X: x, Y: y, Width: w, Height: h}
	areas := make([]mygo.Rectangle, 0, len(displays))
	for _, display := range displays {
		if r := display.WorkArea; r.Width > 0 && r.Height > 0 {
			areas = append(areas, r)
		}
	}
	if savedX != nil && savedY != nil {
		x, y = *savedX, *savedY
	} else if w > 0 && h > 0 {
		const inset = 18
		x, y = x+w-desktopWidgetW-inset, y+inset
	}
	return clampHUDPosition(x, y, desktopWidgetW, height, areas, primary)
}

// 拖动中不挪窗也不写文件。收到拖动结束或显示器变化通知时再按工作区修正。
func (a *nativeApp) placeDesktopWidget() {
	d := a.desktopWidget
	if d == nil || d.placing || d.win.IsMinimized() {
		return
	}
	cx, cy := d.win.Position()
	px, py := a.settings.DesktopWidgetX, a.settings.DesktopWidgetY
	if d.moved && !a.settings.DesktopWidgetLocked {
		px, py = &cx, &cy
	}
	d.moved = false
	x, y := desktopWidgetPosition(mygo.Screen.Displays(), px, py, d.model.Peek().height())
	if x != cx || y != cy {
		d.placing = true
		d.win.SetPosition(x, y)
		d.placing = false
	}
	// 默认位置始终相对主屏右上角；仅用户自定义的位置才写入绝对坐标。
	if px != nil && py != nil && (a.settings.DesktopWidgetX == nil || a.settings.DesktopWidgetY == nil ||
		*a.settings.DesktopWidgetX != x || *a.settings.DesktopWidgetY != y) {
		a.settings.DesktopWidgetX, a.settings.DesktopWidgetY = &x, &y
		a.saveDesktopWidgetSettings()
	}
}

func (a *nativeApp) resetDesktopWidgetPosition() {
	a.settings.DesktopWidgetX, a.settings.DesktopWidgetY = nil, nil
	if d := a.desktopWidget; d != nil {
		d.moved = false
		a.placeDesktopWidget()
	}
	a.saveDesktopWidgetSettings()
}

func (a *nativeApp) closeDesktopWidget() {
	if d := a.desktopWidget; d != nil {
		a.desktopWidget = nil
		d.controller.Close()
		d.win.Close()
	}
}

func (a *nativeApp) showMainFromWidget() {
	if win := a.win; win != nil && !a.shuttingDown {
		if win.IsMinimized() {
			win.Restore()
		}
		win.Show()
		win.Focus()
	}
}
