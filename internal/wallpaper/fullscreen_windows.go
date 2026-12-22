//go:build windows

package wallpaper

import (
	"runtime"
	"strings"
	"unsafe"
)

const (
	qunsBusy                 = 2
	qunsRunningD3DFullScreen = 3
	qunsPresentationMode     = 4
	dwmwaExtendedFrameBounds = 9
)

func queryUserNotificationObscured() bool {
	var state uint32
	hr, _, _ := procSHQueryUserNotificationState.Call(uintptr(unsafe.Pointer(&state)))
	runtime.KeepAlive(&state)
	if int32(hr) != 0 {
		return false
	}
	return state == qunsBusy || state == qunsRunningD3DFullScreen || state == qunsPresentationMode
}

func foregroundWindowRect(hwnd uintptr) (Rect, bool) {
	var rc Rect
	hr, _, _ := procDwmGetWindowAttribute.Call(
		hwnd,
		dwmwaExtendedFrameBounds,
		uintptr(unsafe.Pointer(&rc)),
		unsafe.Sizeof(rc),
	)
	runtime.KeepAlive(&rc)
	if int32(hr) == 0 && rc.Width() > 0 && rc.Height() > 0 {
		return rc, true
	}

	r, _, _ := procGetWindowRect.Call(hwnd, uintptr(unsafe.Pointer(&rc)))
	runtime.KeepAlive(&rc)
	if r != 0 && rc.Width() > 0 && rc.Height() > 0 {
		return rc, true
	}
	return Rect{}, false
}

func isExcludedForegroundClass(hwnd uintptr) bool {
	cls := strings.ToLower(windowClassName(hwnd))
	switch cls {
	case "progman", "workerw", "shelldll_defview", "shell_traywnd", "shell_secondarytraywnd":
		return true
	default:
		return false
	}
}

func isFullscreenObscuring(mon MonitorInfo, wallpaperHWND uintptr) bool {
	if queryUserNotificationObscured() {
		return true
	}

	fg, _, _ := procGetForegroundWindow.Call()
	if fg == 0 {
		return false
	}
	if wallpaperHWND != 0 && fg == wallpaperHWND {
		return false
	}

	visible, _, _ := procIsWindowVisible.Call(fg)
	if visible == 0 {
		return false
	}
	iconic, _, _ := procIsIconic.Call(fg)
	if iconic != 0 {
		return false
	}
	if isExcludedForegroundClass(fg) {
		return false
	}

	winRect, ok := foregroundWindowRect(fg)
	if !ok {
		return false
	}
	zoom, _, _ := procIsZoomed.Call(fg)
	return IsRectCoveringMonitor(winRect, MonitorRect(mon), zoom != 0)
}
