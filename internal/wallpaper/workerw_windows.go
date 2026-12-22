//go:build windows

package wallpaper

import (
	"errors"
	"fmt"
	"runtime"
	"strings"
	"sync"
	"syscall"
	"time"
	"unsafe"
)

const (
	wmWallpaperSplitMessage = 0x052C
	smtoNormal              = 0x0000
	smtoTimeoutMS           = 1000

	gwlStyle   = -16
	gwlExStyle = -20

	wsPopup        = 0x80000000
	wsChild        = 0x40000000
	wsVisible      = 0x10000000
	wsClipSiblings = 0x04000000
	wsClipChildren = 0x02000000
	wsCaption      = 0x00C00000
	wsBorder       = 0x00800000
	wsDLGFrame     = 0x00400000
	wsThickFrame   = 0x00040000
	wsSysMenu      = 0x00080000
	wsMinimizeBox  = 0x00020000
	wsMaximizeBox  = 0x00010000
	wsMinimize     = 0x20000000
	wsMaximize     = 0x01000000
	wsVScroll      = 0x00200000
	wsHScroll      = 0x00100000
	wsTabStop      = 0x00010000
	wsGroup        = 0x00020000

	wsExWindowEdge  = 0x00000100
	wsExClientEdge  = 0x00000200
	wsExAppWindow   = 0x00040000
	wsExToolWindow  = 0x00000080
	wsExTransparent = 0x00000020
	wsExNoActivate  = 0x08000000
	wsExLayered     = 0x00080000

	swpNoActivate   = 0x0010
	swpShowWindow   = 0x0040
	swpFrameChanged = 0x0020

	hwndBottom = 1
)

var (
	strProgman         = mustUTF16("Progman")
	strWorkerW         = mustUTF16("WorkerW")
	strSHELLDLLDefView = mustUTF16("SHELLDLL_DefView")
)

func FindWorkerW() (hwnd uintptr, topo WorkerTopology, err error) {
	splitErr := triggerWallpaperSplit()

	var lastErr error
	for attempt := 0; attempt < 3; attempt++ {
		h, t, findErr := findWorkerWOnce()
		if findErr == nil && h != 0 {
			return h, t, nil
		}
		if findErr != nil {
			lastErr = findErr
		} else {
			lastErr = errors.New("未找到可用的 WorkerW 壁纸窗口")
		}
		if attempt < 2 {
			time.Sleep(50 * time.Millisecond)
		}
	}

	if splitErr != nil {
		return 0, TopologyUnknown, fmt.Errorf("wallpaper: %v（触发壁纸层分裂失败: %v）", lastErr, splitErr)
	}
	return 0, TopologyUnknown, fmt.Errorf("wallpaper: %v", lastErr)
}

func triggerWallpaperSplit() error {
	progman, _, _ := procFindWindowW.Call(uintptr(unsafe.Pointer(strProgman)), 0)
	if progman == 0 {
		return errors.New("未找到 Progman 窗口")
	}

	var result uintptr
	r1, _, err1 := procSendMessageTimeoutW.Call(
		progman, wmWallpaperSplitMessage, 0xD, 0x1,
		smtoNormal, smtoTimeoutMS, uintptr(unsafe.Pointer(&result)),
	)
	r2, _, err2 := procSendMessageTimeoutW.Call(
		progman, wmWallpaperSplitMessage, 0, 0,
		smtoNormal, smtoTimeoutMS, uintptr(unsafe.Pointer(&result)),
	)
	runtime.KeepAlive(&result)

	if r1 == 0 && r2 == 0 {
		return fmt.Errorf("%s / %s", winErrString(err1), winErrString(err2))
	}
	return nil
}

func findWorkerWOnce() (uintptr, WorkerTopology, error) {
	progman, _, _ := procFindWindowW.Call(uintptr(unsafe.Pointer(strProgman)), 0)
	if progman == 0 {
		return 0, TopologyUnknown, errors.New("未找到 Progman 窗口")
	}

	defView, _, _ := procFindWindowExW.Call(
		progman, 0, uintptr(unsafe.Pointer(strSHELLDLLDefView)), 0,
	)
	if defView != 0 {
		if worker := findChildWorkerW(progman, defView); worker != 0 {
			return worker, TopologyModernWin11Child, nil
		}
	}

	if worker := findLegacyWorkerW(); worker != 0 {
		return worker, TopologyLegacyWin10Sibling, nil
	}

	return 0, TopologyUnknown, errors.New("未找到可用的 WorkerW 壁纸窗口")
}

func findChildWorkerW(progman, defView uintptr) uintptr {
	var after uintptr
	var defSeen bool
	var fallback uintptr
	for i := 0; i < 64; i++ {
		child, _, _ := procFindWindowExW.Call(progman, after, 0, 0)
		if child == 0 {
			break
		}
		after = child
		if child == defView {
			defSeen = true
			continue
		}
		if !isWindowClass(child, "WorkerW") {
			continue
		}
		if defSeen {
			return child
		}
		if fallback == 0 {
			fallback = child
		}
	}
	return fallback
}

var (
	legacyWorkerMu     sync.Mutex
	legacyWorkerResult uintptr
)

var enumWindowsLegacyCallback = syscall.NewCallback(enumWindowsLegacyProc)

func enumWindowsLegacyProc(hwnd, lparam uintptr) uintptr {
	defView, _, _ := procFindWindowExW.Call(
		hwnd, 0, uintptr(unsafe.Pointer(strSHELLDLLDefView)), 0,
	)
	if defView == 0 {
		return 1
	}
	worker, _, _ := procFindWindowExW.Call(
		0, hwnd, uintptr(unsafe.Pointer(strWorkerW)), 0,
	)
	if worker != 0 && worker != hwnd {
		legacyWorkerResult = worker
		return 0
	}
	return 1
}

func findLegacyWorkerW() uintptr {
	legacyWorkerMu.Lock()
	defer legacyWorkerMu.Unlock()

	legacyWorkerResult = 0
	r, _, _ := procEnumWindows.Call(enumWindowsLegacyCallback, 0)
	if r == 0 && legacyWorkerResult == 0 {
		return 0
	}
	return legacyWorkerResult
}

func AttachToDesktop(childHWND, parentHWND uintptr, mon MonitorInfo, topo WorkerTopology) error {
	if childHWND == 0 {
		return errors.New("wallpaper: AttachToDesktop: childHWND 为空")
	}
	if parentHWND == 0 {
		return errors.New("wallpaper: AttachToDesktop: parentHWND 为空")
	}
	if !isWindowHandle(childHWND) {
		return fmt.Errorf("wallpaper: AttachToDesktop: 无效的子窗口句柄 0x%X", childHWND)
	}
	if !isWindowHandle(parentHWND) {
		return fmt.Errorf("wallpaper: AttachToDesktop: 无效的父窗口句柄 0x%X", parentHWND)
	}
	if mon.Width <= 0 || mon.Height <= 0 {
		return fmt.Errorf("wallpaper: AttachToDesktop: 无效的显示器尺寸 %dx%d", mon.Width, mon.Height)
	}

	style := getWindowLong(childHWND, gwlStyle)
	style &^= wsPopup | wsCaption | wsThickFrame | wsBorder | wsDLGFrame |
		wsSysMenu | wsMinimizeBox | wsMaximizeBox | wsMinimize | wsMaximize |
		wsVScroll | wsHScroll | wsTabStop | wsGroup
	style |= wsChild | wsVisible | wsClipSiblings | wsClipChildren
	setWindowLong(childHWND, gwlStyle, style)

	exStyle := getWindowLong(childHWND, gwlExStyle)
	exStyle &^= wsExAppWindow | wsExWindowEdge | wsExClientEdge | wsExLayered
	exStyle |= wsExNoActivate | wsExToolWindow | wsExTransparent
	setWindowLong(childHWND, gwlExStyle, exStyle)

	prevParent, _, _ := procSetParent.Call(childHWND, parentHWND)
	_ = prevParent
	currentParent, _, _ := procGetParent.Call(childHWND)
	if currentParent != parentHWND {
		return fmt.Errorf("wallpaper: SetParent 失败（child=0x%X parent=0x%X topo=%s）",
			childHWND, parentHWND, topo.String())
	}

	pt := point{X: mon.Left, Y: mon.Top}
	ok, _, callErr := procScreenToClient.Call(parentHWND, uintptr(unsafe.Pointer(&pt)))
	runtime.KeepAlive(&pt)
	if ok == 0 {
		return fmt.Errorf("wallpaper: ScreenToClient 失败: %s", winErrString(callErr))
	}

	r, _, callErr := procSetWindowPos.Call(
		childHWND,
		hwndBottom,
		uintptr(pt.X),
		uintptr(pt.Y),
		uintptr(mon.Width),
		uintptr(mon.Height),
		uintptr(swpNoActivate|swpShowWindow|swpFrameChanged),
	)
	if r == 0 {
		return fmt.Errorf("wallpaper: SetWindowPos 失败: %s", winErrString(callErr))
	}
	return nil
}

func isDesktopWindowClass(hwnd uintptr) bool {
	switch strings.ToLower(windowClassName(hwnd)) {
	case "progman", "workerw", "shelldll_defview", "shell_traywnd", "shell_secondarytraywnd":
		return true
	default:
		return false
	}
}
