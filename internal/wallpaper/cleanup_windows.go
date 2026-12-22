//go:build windows

package wallpaper

import (
	"runtime"
	"strings"
	"sync"
	"syscall"
	"unsafe"
)

const (
	spiGetDeskWallpaper = 0x0073
	spiSetDeskWallpaper = 0x0014
	spifSendChange      = 0x0002

	rdwInvalidate  = 0x0001
	rdwErase       = 0x0004
	rdwAllChildren = 0x0080
	rdwUpdateNow   = 0x0100
	rdwFrame       = 0x0400
)

var refreshDesktopMu sync.Mutex

var refreshDesktopCallback = syscall.NewCallback(refreshDesktopProc)

func refreshDesktopProc(hwnd, lparam uintptr) uintptr {
	cls := strings.ToLower(windowClassName(hwnd))
	if cls == "progman" || cls == "workerw" {
		redrawDesktopWindow(hwnd)
	}
	return 1
}

func redrawDesktopWindow(hwnd uintptr) {
	if hwnd == 0 {
		return
	}
	_, _, _ = procInvalidateRect.Call(hwnd, 0, 1)
	_, _, _ = procUpdateWindow.Call(hwnd)
	_, _, _ = procRedrawWindow.Call(
		hwnd, 0, 0,
		uintptr(rdwInvalidate|rdwErase|rdwAllChildren|rdwUpdateNow|rdwFrame),
	)
}

func getSystemWallpaperPath() string {
	const bufLen = 4096
	buf := make([]uint16, bufLen)
	r, _, _ := procSystemParametersInfoW.Call(
		spiGetDeskWallpaper,
		uintptr(bufLen),
		uintptr(unsafe.Pointer(&buf[0])),
		0,
	)
	runtime.KeepAlive(buf)
	if r == 0 {
		return ""
	}
	n := 0
	for n < len(buf) && buf[n] != 0 {
		n++
	}
	if n == 0 {
		return ""
	}
	return syscall.UTF16ToString(buf[:n])
}

func RefreshDesktopAfterExit() {
	_, _, _ = procInvalidateRect.Call(0, 0, 1)
	_, _, _ = procUpdateWindow.Call(0)

	refreshDesktopMu.Lock()
	_, _, _ = procEnumWindows.Call(refreshDesktopCallback, 0)
	refreshDesktopMu.Unlock()

	progman, _, _ := procFindWindowW.Call(uintptr(unsafe.Pointer(strProgman)), 0)
	redrawDesktopWindow(progman)

	path := strings.TrimSpace(getSystemWallpaperPath())
	if path != "" {
		pathPtr, err := syscall.UTF16PtrFromString(path)
		if err == nil {
			_, _, _ = procSystemParametersInfoW.Call(
				spiSetDeskWallpaper,
				0,
				uintptr(unsafe.Pointer(pathPtr)),
				spifSendChange,
			)
			runtime.KeepAlive(pathPtr)
		}
	} else {
		redrawDesktopWindow(progman)
	}
}
