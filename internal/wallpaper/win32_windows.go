//go:build windows

package wallpaper

import (
	"fmt"
	"strings"
	"syscall"
	"unsafe"
)

var (
	user32DLL   = syscall.NewLazyDLL("user32.dll")
	gdi32DLL    = syscall.NewLazyDLL("gdi32.dll")
	kernel32DLL = syscall.NewLazyDLL("kernel32.dll")
	shell32DLL  = syscall.NewLazyDLL("shell32.dll")
	dwmapiDLL   = syscall.NewLazyDLL("dwmapi.dll")
)

var (
	procFindWindowW            = user32DLL.NewProc("FindWindowW")
	procFindWindowExW          = user32DLL.NewProc("FindWindowExW")
	procEnumWindows            = user32DLL.NewProc("EnumWindows")
	procSendMessageTimeoutW    = user32DLL.NewProc("SendMessageTimeoutW")
	procGetWindowLongW         = user32DLL.NewProc("GetWindowLongW")
	procSetWindowLongW         = user32DLL.NewProc("SetWindowLongW")
	procGetWindowLongPtrW      = user32DLL.NewProc("GetWindowLongPtrW")
	procSetWindowLongPtrW      = user32DLL.NewProc("SetWindowLongPtrW")
	procGetParent              = user32DLL.NewProc("GetParent")
	procSetParent              = user32DLL.NewProc("SetParent")
	procScreenToClient         = user32DLL.NewProc("ScreenToClient")
	procSetWindowPos           = user32DLL.NewProc("SetWindowPos")
	procIsWindow               = user32DLL.NewProc("IsWindow")
	procIsWindowVisible        = user32DLL.NewProc("IsWindowVisible")
	procIsIconic               = user32DLL.NewProc("IsIconic")
	procIsZoomed               = user32DLL.NewProc("IsZoomed")
	procGetForegroundWindow    = user32DLL.NewProc("GetForegroundWindow")
	procGetWindowRect          = user32DLL.NewProc("GetWindowRect")
	procGetClassNameW          = user32DLL.NewProc("GetClassNameW")
	procGetCursorPos           = user32DLL.NewProc("GetCursorPos")
	procGetAsyncKeyState       = user32DLL.NewProc("GetAsyncKeyState")
	procGetDC                  = user32DLL.NewProc("GetDC")
	procReleaseDC              = user32DLL.NewProc("ReleaseDC")
	procInvalidateRect         = user32DLL.NewProc("InvalidateRect")
	procUpdateWindow           = user32DLL.NewProc("UpdateWindow")
	procRedrawWindow           = user32DLL.NewProc("RedrawWindow")
	procDrawTextW              = user32DLL.NewProc("DrawTextW")
	procPeekMessageW           = user32DLL.NewProc("PeekMessageW")
	procTranslateMessage       = user32DLL.NewProc("TranslateMessage")
	procDispatchMessageW       = user32DLL.NewProc("DispatchMessageW")
	procRegisterClassExW       = user32DLL.NewProc("RegisterClassExW")
	procCreateWindowExW        = user32DLL.NewProc("CreateWindowExW")
	procDestroyWindow          = user32DLL.NewProc("DestroyWindow")
	procDefWindowProcW         = user32DLL.NewProc("DefWindowProcW")
	procBeginPaint             = user32DLL.NewProc("BeginPaint")
	procEndPaint               = user32DLL.NewProc("EndPaint")
	procValidateRect           = user32DLL.NewProc("ValidateRect")
	procRegisterWindowMessageW = user32DLL.NewProc("RegisterWindowMessageW")
	procSystemParametersInfoW  = user32DLL.NewProc("SystemParametersInfoW")
	procEnumDisplayMonitors    = user32DLL.NewProc("EnumDisplayMonitors")
	procGetMonitorInfoW        = user32DLL.NewProc("GetMonitorInfoW")

	procCreateCompatibleDC     = gdi32DLL.NewProc("CreateCompatibleDC")
	procCreateCompatibleBitmap = gdi32DLL.NewProc("CreateCompatibleBitmap")
	procCreateDIBSection       = gdi32DLL.NewProc("CreateDIBSection")
	procSelectObject           = gdi32DLL.NewProc("SelectObject")
	procDeleteObject           = gdi32DLL.NewProc("DeleteObject")
	procDeleteDC               = gdi32DLL.NewProc("DeleteDC")
	procBitBlt                 = gdi32DLL.NewProc("BitBlt")
	procStretchBlt             = gdi32DLL.NewProc("StretchBlt")
	procSetStretchBltMode      = gdi32DLL.NewProc("SetStretchBltMode")
	procSetBrushOrgEx          = gdi32DLL.NewProc("SetBrushOrgEx")
	procGdiFlush               = gdi32DLL.NewProc("GdiFlush")
	procCreateFontW            = gdi32DLL.NewProc("CreateFontW")
	procSetBkMode              = gdi32DLL.NewProc("SetBkMode")
	procSetTextColor           = gdi32DLL.NewProc("SetTextColor")

	procGetModuleHandleW             = kernel32DLL.NewProc("GetModuleHandleW")
	procSHQueryUserNotificationState = shell32DLL.NewProc("SHQueryUserNotificationState")
	procDwmGetWindowAttribute        = dwmapiDLL.NewProc("DwmGetWindowAttribute")
)

type point struct {
	X int32
	Y int32
}

func mustUTF16(s string) *uint16 {
	p, err := syscall.UTF16PtrFromString(s)
	if err != nil {
		panic(err)
	}
	return p
}

func winErrString(err error) string {
	if err == nil {
		return "unknown error"
	}
	if errno, ok := err.(syscall.Errno); ok {
		if errno == 0 {
			return "unknown error"
		}
		return fmt.Sprintf("windows error %d: %v", uint32(errno), errno)
	}
	return err.Error()
}

func getWindowLong(hwnd uintptr, index int) uintptr {
	if unsafe.Sizeof(uintptr(0)) == 8 {
		r, _, _ := procGetWindowLongPtrW.Call(hwnd, uintptr(index))
		return r
	}
	r, _, _ := procGetWindowLongW.Call(hwnd, uintptr(index))
	return uintptr(int32(r))
}

func setWindowLong(hwnd uintptr, index int, value uintptr) uintptr {
	if unsafe.Sizeof(uintptr(0)) == 8 {
		r, _, _ := procSetWindowLongPtrW.Call(hwnd, uintptr(index), value)
		return r
	}
	r, _, _ := procSetWindowLongW.Call(hwnd, uintptr(index), uintptr(uint32(value)))
	return r
}

func isWindowHandle(hwnd uintptr) bool {
	if hwnd == 0 {
		return false
	}
	r, _, _ := procIsWindow.Call(hwnd)
	return r != 0
}

func windowClassName(hwnd uintptr) string {
	if hwnd == 0 {
		return ""
	}
	var buf [256]uint16
	r, _, _ := procGetClassNameW.Call(hwnd, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
	if r == 0 {
		return ""
	}
	if int(r) >= len(buf) {
		r = uintptr(len(buf) - 1)
	}
	return syscall.UTF16ToString(buf[:r])
}

func isWindowClass(hwnd uintptr, class string) bool {
	return strings.EqualFold(windowClassName(hwnd), class)
}
