//go:build windows

// Package widget 管理桌面小组件的原生窗口行为。
package widget

import (
	"sync"
	"sync/atomic"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	user32               = windows.NewLazySystemDLL("user32.dll")
	getWindowLong        = user32.NewProc("GetWindowLongW")
	setWindowLong        = user32.NewProc("SetWindowLongW")
	setWindowPos         = user32.NewProc("SetWindowPos")
	showWindow           = user32.NewProc("ShowWindow")
	isIconic             = user32.NewProc("IsIconic")
	isWindowVisible      = user32.NewProc("IsWindowVisible")
	getForegroundWindow  = user32.NewProc("GetForegroundWindow")
	getShellWindow       = user32.NewProc("GetShellWindow")
	getWindow            = user32.NewProc("GetWindow")
	findWindowEx         = user32.NewProc("FindWindowExW")
	setWinEventHook      = user32.NewProc("SetWinEventHook")
	unhookWinEvent       = user32.NewProc("UnhookWinEvent")
	postMessage          = user32.NewProc("PostMessageW")
	comctl32             = windows.NewLazySystemDLL("comctl32.dll")
	setWindowSubclass    = comctl32.NewProc("SetWindowSubclass")
	removeWindowSubclass = comctl32.NewProc("RemoveWindowSubclass")
	defSubclassProc      = comctl32.NewProc("DefSubclassProc")
	defView, _           = windows.UTF16PtrFromString("SHELLDLL_DefView")
)

const (
	wmSize              = 0x0005
	wmShowWindow        = 0x0018
	wmSettingChange     = 0x001a
	wmMouseActivate     = 0x0021
	wmWindowPosChanging = 0x0046
	wmDisplayChange     = 0x007e
	wmNCDestroy         = 0x0082
	wmSysCommand        = 0x0112
	wmEnterSizeMove     = 0x0231
	wmExitSizeMove      = 0x0232
	wmDPIChanged        = 0x02e0
	wmRefreshWidget     = 0x8000 + 0x479 // 本窗口的 WM_APP 私有消息
	scMinimize          = 0xf020
	sizeMinimized       = 1
	spiSetWorkArea      = 0x002f
	maNoActivate        = 3
	swShowNoActivate    = 4
	eventForeground     = 3
	gwHwndPrev          = 3
	gwlExStyle          = 0xffffffec
	wsExTopmost         = 0x00000008
	wsExToolWindow      = 0x00000080
	wsExAppWindow       = 0x00040000
	wsExNoActivate      = 0x08000000
	hwndBottom          = 1
	swpNoSize           = 0x0001
	swpNoMove           = 0x0002
	swpNoZOrder         = 0x0004
	swpNoActivate       = 0x0010
	swpNoOwnerZOrder    = 0x0200
	positionFlags       = swpNoSize | swpNoMove | swpNoActivate | swpNoOwnerZOrder
	swpFrameChanged     = 0x0020
)

type windowPos struct {
	hwnd, after uintptr
	x, y, w, h  int32
	flags       uint32
}

// 每种原生回调只注册一次。Windows 仅保存整数标识；所有状态均留在 Go 侧，
// 映射的锁不会跨越可能同步重入的 Win32 调用。
var (
	controllers sync.Map // HWND -> *Controller
	hooks       sync.Map // HWINEVENTHOOK -> *Controller
	serial      atomic.Uintptr
	subclass    uintptr
	foreground  uintptr
)

func init() {
	subclass = windows.NewCallback(windowProc)
	foreground = windows.NewCallback(foregroundProc)
}

// Controller 的所有操作和回调均在创建窗口的 MyGo 主线程上执行。
type Controller struct {
	hwnd, id, hook        uintptr
	thread                uint32
	onDisplayChange       func()
	pinned, shown, moving bool
	refreshing, raised    bool
	pending               uint8
}

// Attach 在首次 ShowInactive 前调用；默认解除 MyGo Panel 隐含的 TOPMOST。
// 回调在显示器、工作区、DPI 变化或结束拖动后触发，适合夹紧和保存位置。
func Attach(hwnd uintptr, onDisplayChange func()) *Controller {
	var pid uint32
	tid, err := windows.GetWindowThreadProcessId(windows.HWND(hwnd), &pid)
	if err != nil || pid != windows.GetCurrentProcessId() || tid != windows.GetCurrentThreadId() {
		return nil
	}
	if old, ok := controllers.Load(hwnd); ok {
		old.(*Controller).Close()
	}
	visible, _, _ := isWindowVisible.Call(hwnd)
	c := &Controller{hwnd: hwnd, thread: tid, id: serial.Add(1), onDisplayChange: onDisplayChange, shown: visible != 0, pinned: true}
	controllers.Store(hwnd, c)
	if ok, _, _ := setWindowSubclass.Call(hwnd, subclass, c.id, 0); ok == 0 {
		controllers.Delete(hwnd)
		return nil
	}
	ex, _, _ := getWindowLong.Call(hwnd, gwlExStyle)
	if want := ex&^wsExAppWindow | wsExToolWindow | wsExNoActivate; ex != want {
		setWindowLong.Call(hwnd, gwlExStyle, want)
		// 动态修改扩展样式后通知窗口管理器重新计算非客户区，确保
		// 任务栏与 Alt+Tab 的归类立即应用到已经创建的窗口。
		setWindowPos.Call(hwnd, 0, 0, 0, 0, 0, positionFlags|swpFrameChanged)
	}
	c.SetPinned(false)
	return c
}

// SetPinned 必须先于 win.SetAlwaysOnTop 调用。置顶时不再干预层级或最小化，
// 但保留窗口子类以继续接收工作区变化和拖动结束通知。
func (c *Controller) SetPinned(pinned bool) {
	if c == nil || c.thread != windows.GetCurrentThreadId() || c.hwnd == 0 || c.pinned == pinned {
		return
	}
	c.pinned = pinned
	c.raised = false
	if pinned {
		c.unhook()
		return
	}
	// WINEVENT_OUTOFCONTEXT：只接收前台窗口变化，在本线程异步投递；
	// 不注入其他进程，不拦截按键，也不要求桌面窗口成为小组件的父窗口。
	c.hook, _, _ = setWinEventHook.Call(eventForeground, eventForeground, 0, foreground, 0, 0, 0)
	if c.hook != 0 {
		hooks.Store(c.hook, c)
	}
	setWindowPos.Call(c.hwnd, hwndBottom, 0, 0, 0, 0, positionFlags)
	c.post(refreshLayer)
}

func (c *Controller) unhook() {
	if hook := c.hook; hook != 0 {
		c.hook = 0
		hooks.Delete(hook)
		unhookWinEvent.Call(hook)
	}
}

// Close 在主动隐藏或销毁前调用，可重复调用。窗口直接销毁时也会自动解绑。
func (c *Controller) Close() {
	if c == nil || c.thread != windows.GetCurrentThreadId() || c.hwnd == 0 {
		return
	}
	hwnd := c.hwnd
	c.hwnd, c.onDisplayChange = 0, nil
	controllers.Delete(hwnd)
	c.unhook()
	removeWindowSubclass.Call(hwnd, subclass, c.id)
}

const (
	refreshLayer = 1 << iota
	refreshBounds
)

// 防止 ShowWindow/SetWindowPos 引发嵌套恢复，并让 MyGo 先完成 DPI 布局。
func (c *Controller) post(flags uint8) {
	if c.hwnd == 0 || c.refreshing {
		return
	}
	queued := c.pending != 0
	c.pending |= flags
	if !queued {
		if ok, _, _ := postMessage.Call(c.hwnd, wmRefreshWidget, c.id, 0); ok == 0 {
			c.pending = 0
		}
	}
}

func foregroundProc(hook, event, hwnd, object, child, thread, at uintptr) uintptr {
	if v, ok := hooks.Load(hook); ok {
		v.(*Controller).post(refreshLayer)
	}
	return 0
}

func windowProc(hwnd, msg, wp, lp, id, data uintptr) uintptr {
	if v, ok := controllers.Load(hwnd); ok && v.(*Controller).id == id {
		c := v.(*Controller)
		switch msg {
		case wmNCDestroy:
			c.Close()
		case wmMouseActivate:
			return maNoActivate
		case wmSysCommand:
			if !c.pinned && wp&0xfff0 == scMinimize {
				return 0
			}
		case wmWindowPosChanging:
			if lp != 0 && !c.pinned {
				// lParam 仅在本次消息中指向系统所有的 WINDOWPOS。
				pos := *(**windowPos)(unsafe.Pointer(&lp))
				pos.flags |= swpNoActivate
				if !c.refreshing && pos.flags&swpNoZOrder == 0 {
					pos.after = hwndBottom
					if c.raised {
						c.post(refreshLayer)
					}
				}
			}
		case wmShowWindow:
			if wp != 0 {
				c.shown = true
			}
			if !c.pinned && c.shown {
				c.post(refreshLayer)
			}
		case wmSize:
			if !c.pinned && wp == sizeMinimized {
				c.post(refreshLayer)
			}
		case wmEnterSizeMove:
			c.moving = true
		case wmExitSizeMove:
			c.moving = false
			c.post(refreshBounds | refreshLayer)
		case wmDPIChanged, wmDisplayChange:
			c.post(refreshBounds | refreshLayer)
		case wmSettingChange:
			if wp == spiSetWorkArea {
				c.post(refreshBounds)
			}
		case wmRefreshWidget:
			if wp == id {
				c.refresh()
				return 0
			}
		}
	}
	r, _, _ := defSubclassProc.Call(hwnd, msg, wp, lp)
	return r
}

// 返回当前正处于前台的桌面宿主。新系统可能直接使用 Progman，旧系统
// 可能把图标视图放在同一进程的另一个顶层窗口；不缓存 Explorer 的 HWND。
func foregroundDesktop() uintptr {
	fg, _, _ := getForegroundWindow.Call()
	shell, _, _ := getShellWindow.Call()
	if fg == 0 || shell == 0 || fg == shell {
		if fg == shell {
			return fg
		}
		return 0
	}
	var fgPID, shellPID uint32
	windows.GetWindowThreadProcessId(windows.HWND(fg), &fgPID)
	windows.GetWindowThreadProcessId(windows.HWND(shell), &shellPID)
	if fgPID == shellPID && shellPID != 0 {
		if view, _, _ := findWindowEx.Call(fg, 0, uintptr(unsafe.Pointer(defView)), 0); view != 0 {
			return fg
		}
	}
	return 0
}

func (c *Controller) refresh() {
	flags := c.pending
	c.pending = 0
	if flags&refreshBounds != 0 && !c.moving && c.onDisplayChange != nil {
		c.onDisplayChange()
	}
	if flags&refreshLayer == 0 || c.hwnd == 0 || c.pinned || !c.shown {
		return
	}
	c.refreshing = true
	defer func() { c.refreshing = false }()
	desktop := foregroundDesktop()
	iconic, _, _ := isIconic.Call(c.hwnd)
	visible, _, _ := isWindowVisible.Call(c.hwnd)
	restore := iconic != 0 || visible == 0 && desktop != 0
	if restore {
		showWindow.Call(c.hwnd, swShowNoActivate)
		if c.hwnd == 0 || c.pinned {
			return
		}
	}
	// 部分 Win+D 路径只把桌面移到普通窗口上方。紧贴在它前一位，
	// 不改动桌面或其他窗口；离开桌面立即回到底层，不进入置顶窗口组。
	after := uintptr(hwndBottom)
	if desktop != 0 {
		c.raised = true
		after, _, _ = getWindow.Call(desktop, gwHwndPrev)
		if after == c.hwnd {
			return
		}
		if ex, _, _ := getWindowLong.Call(after, gwlExStyle); ex&wsExTopmost != 0 {
			after = 0 // HWND_TOP，仅在非置顶组内排到最前
		}
	} else if !c.raised && !restore {
		return
	} else {
		c.raised = false
	}
	setWindowPos.Call(c.hwnd, after, 0, 0, 0, 0, positionFlags)
}
