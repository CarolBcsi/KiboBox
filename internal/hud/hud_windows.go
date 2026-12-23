//go:build windows

package hud

import (
	"image"
	"strings"
	"sync"
	"unsafe"

	"golang.org/x/sys/windows"
)

var hudUser32 = windows.NewLazySystemDLL("user32.dll")
var hudEnumWindows = hudUser32.NewProc("EnumWindows")
var hudGetWindowThreadProcessID = hudUser32.NewProc("GetWindowThreadProcessId")
var hudIsWindowVisible = hudUser32.NewProc("IsWindowVisible")
var hudGetWindowTextW = hudUser32.NewProc("GetWindowTextW")
var hudMonitorFromWindow = hudUser32.NewProc("MonitorFromWindow")
var hudGetMonitorInfoW = hudUser32.NewProc("GetMonitorInfoW")
var hudGetWindowRect = hudUser32.NewProc("GetWindowRect")
var hudGetClientRect = hudUser32.NewProc("GetClientRect")
var hudClientToScreen = hudUser32.NewProc("ClientToScreen")
var hudGetDpiForWindow = hudUser32.NewProc("GetDpiForWindow")
var hudGetWindowLongPtrW = hudUser32.NewProc("GetWindowLongPtrW")
var hudSetWindowLongPtrW = hudUser32.NewProc("SetWindowLongPtrW")
var hudSetWindowPos = hudUser32.NewProc("SetWindowPos")
var hudGetDC = hudUser32.NewProc("GetDC")
var hudReleaseDC = hudUser32.NewProc("ReleaseDC")
var hudSetWindowDisplayAffinity = hudUser32.NewProc("SetWindowDisplayAffinity")

var hudGdi32 = windows.NewLazySystemDLL("gdi32.dll")
var hudCreateCompatibleDC = hudGdi32.NewProc("CreateCompatibleDC")
var hudDeleteDC = hudGdi32.NewProc("DeleteDC")
var hudCreateDIBSection = hudGdi32.NewProc("CreateDIBSection")
var hudSelectObject = hudGdi32.NewProc("SelectObject")
var hudDeleteObject = hudGdi32.NewProc("DeleteObject")
var hudBitBlt = hudGdi32.NewProc("BitBlt")

var hudDwmapi = windows.NewLazySystemDLL("dwmapi.dll")
var hudDwmSetWindowAttribute = hudDwmapi.NewProc("DwmSetWindowAttribute")
var hudDwmGetWindowAttribute = hudDwmapi.NewProc("DwmGetWindowAttribute")
var hudDwmFlush = hudDwmapi.NewProc("DwmFlush")

type hudWindowSearch struct {
	pid        uint32
	fallback   uintptr
	titleMatch uintptr
}

var (
	hudSearchMu sync.Mutex
	hudSearch   hudWindowSearch
)

// hudEnumWindowProc 复用单个全局回调，避免每次轮询调用 windows.NewCallback
// 耗尽 Go 运行时固定回调表导致长时间运行后崩溃。
var hudEnumWindowProc = windows.NewCallback(func(hwnd uintptr, _ uintptr) uintptr {
	var windowPID uint32
	hudGetWindowThreadProcessID.Call(hwnd, uintptr(unsafe.Pointer(&windowPID)))
	if windowPID != hudSearch.pid {
		return 1
	}
	visible, _, _ := hudIsWindowVisible.Call(hwnd)
	if visible == 0 {
		return 1
	}
	var buf [256]uint16
	hudGetWindowTextW.Call(hwnd, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
	title := windows.UTF16ToString(buf[:])
	if title == "" {
		return 1
	}
	if hudSearch.fallback == 0 {
		hudSearch.fallback = hwnd
	}
	if strings.Contains(title, "AzurPromilia") {
		hudSearch.titleMatch = hwnd
		return 0
	}
	return 1
})

type hudRect struct {
	left, top, right, bottom int32
}

// StyleWindow 清理无边框窗口可能残留的 WS_DLGFRAME / WS_EX_WINDOWEDGE 与
// Windows 11 系统灰边、保留圆角，并将 HUD 标记为 WDA_EXCLUDEFROMCAPTURE，
// 使 BitBlt 截取背后游戏画面时自动排除 HUD 自身。
func StyleWindow(hwnd uintptr) {
	if hwnd == 0 {
		return
	}
	const (
		gwlStyle               = 0xFFFFFFF0
		gwlExStyle             = 0xFFFFFFEC
		wsBorder               = 0x00800000
		wsDlgFrame             = 0x00400000
		wsCaption              = 0x00C00000
		wsThickFrame           = 0x00040000
		wsExWindowEdge         = 0x00000100
		wsExClientEdge         = 0x00000200
		swpNoSize              = 0x0001
		swpNoMove              = 0x0002
		swpNoZOrder            = 0x0004
		swpNoActivate          = 0x0010
		swpFrameChanged        = 0x0020
		dwmwaNCRenderingPolicy = 2
		dwmNCRPDisabled        = 1 // DWMNCRP_DISABLED=1（2 是 DWMNCRP_ENABLED，会强行画出一块系统透明框）
		dwmwaBorderColor       = 34
		dwmwaColorNone         = 0xFFFFFFFE
		wdaExcludeFromCapture  = 0x00000011
	)
	if style, _, _ := hudGetWindowLongPtrW.Call(hwnd, gwlStyle); style != 0 {
		style &^= wsBorder | wsDlgFrame | wsCaption | wsThickFrame
		_, _, _ = hudSetWindowLongPtrW.Call(hwnd, gwlStyle, style)
	}
	if ex, _, _ := hudGetWindowLongPtrW.Call(hwnd, gwlExStyle); ex != 0 {
		ex &^= wsExWindowEdge | wsExClientEdge
		_, _, _ = hudSetWindowLongPtrW.Call(hwnd, gwlExStyle, ex)
	}
	_, _, _ = hudSetWindowPos.Call(hwnd, 0, 0, 0, 0, 0, swpNoSize|swpNoMove|swpNoZOrder|swpNoActivate|swpFrameChanged)

	// 我们自己绘制半透明灵动岛胶囊，不需要 DWM 非客户区渲染；
	// 关掉它可以彻底消除透明画布外圈的任何系统阴影或浅色长方块轮廓。
	// 不再设置 WDA_EXCLUDEFROMCAPTURE，以便系统截图/第三方截图工具能正常截到 HUD。
	policy := int32(dwmNCRPDisabled)
	_, _, _ = hudDwmSetWindowAttribute.Call(hwnd, dwmwaNCRenderingPolicy, uintptr(unsafe.Pointer(&policy)), unsafe.Sizeof(policy))
	color := uint32(dwmwaColorNone)
	_, _, _ = hudDwmSetWindowAttribute.Call(hwnd, dwmwaBorderColor, uintptr(unsafe.Pointer(&color)), unsafe.Sizeof(color))
	RaiseWindow(hwnd)
}

// SetCaptureExcluded 临时切换 WDA_EXCLUDEFROMCAPTURE：
// 平时保持 WDA_NONE（截图工具可正常拍到 HUD），仅在截取背后液态玻璃画面的一帧内排除自身。
func SetCaptureExcluded(hwnd uintptr, excluded bool) {
	if hwnd == 0 {
		return
	}
	const (
		wdaNone               = 0x00000000
		wdaExcludeFromCapture = 0x00000011
	)
	var affinity uintptr = wdaNone
	if excluded {
		affinity = wdaExcludeFromCapture
	}
	_, _, _ = hudSetWindowDisplayAffinity.Call(hwnd, affinity)
}

func WaitDWMFrame() {
	_, _, _ = hudDwmFlush.Call()
}

// RaiseWindow 将 HUD 保持在 HWND_TOPMOST 最顶层且不抢焦点，
// 防止先开小玉、后开游戏或游戏切全屏/切屏时把 HUD 压到游戏窗口底下。
func RaiseWindow(hwnd uintptr) {
	if hwnd == 0 {
		return
	}
	const (
		hwndTopmost   = ^uintptr(0) // (HWND)-1
		swpNoSize     = 0x0001
		swpNoMove     = 0x0002
		swpNoActivate = 0x0010
	)
	_, _, _ = hudSetWindowPos.Call(hwnd, hwndTopmost, 0, 0, 0, 0, swpNoSize|swpNoMove|swpNoActivate)
}

// CaptureBackdrop 截取 HUD 窗口正背后的屏幕像素，供 Liquid Glass 着色器
// 做实时折射、模糊与边缘高光。因为窗口已设 WDA_EXCLUDEFROMCAPTURE，不会拍到自己。
func CaptureBackdrop(hwnd uintptr) *image.RGBA {
	if hwnd == 0 {
		return nil
	}
	var r hudRect
	if ok, _, _ := hudGetWindowRect.Call(hwnd, uintptr(unsafe.Pointer(&r))); ok == 0 {
		return nil
	}
	w, h := int(r.right-r.left), int(r.bottom-r.top)
	if w <= 0 || h <= 0 || w > 4096 || h > 2048 {
		return nil
	}
	screen, _, _ := hudGetDC.Call(0)
	if screen == 0 {
		return nil
	}
	defer hudReleaseDC.Call(0, screen)

	dc, _, _ := hudCreateCompatibleDC.Call(screen)
	if dc == 0 {
		return nil
	}
	defer hudDeleteDC.Call(dc)

	var bi struct {
		size                 uint32
		width, height        int32
		planes, bitCount     uint16
		compression, sizeImg uint32
		xppm, yppm           int32
		clrUsed, clrImp      uint32
	}
	bi.size = uint32(unsafe.Sizeof(bi))
	bi.width, bi.height, bi.planes, bi.bitCount = int32(w), int32(-h), 1, 32 // top-down BGRA
	var bits unsafe.Pointer
	bmp, _, _ := hudCreateDIBSection.Call(dc, uintptr(unsafe.Pointer(&bi)), 0, uintptr(unsafe.Pointer(&bits)), 0, 0)
	if bmp == 0 || bits == nil {
		return nil
	}
	defer hudDeleteObject.Call(bmp)

	old, _, _ := hudSelectObject.Call(dc, bmp)
	defer hudSelectObject.Call(dc, old)

	const srcCopyCaptureBlt = 0x00CC0020 | 0x40000000
	if ok, _, _ := hudBitBlt.Call(dc, 0, 0, uintptr(w), uintptr(h), screen, uintptr(r.left), uintptr(r.top), srcCopyCaptureBlt); ok == 0 {
		return nil
	}

	src := unsafe.Slice((*byte)(bits), w*h*4)
	out := image.NewRGBA(image.Rect(0, 0, w, h))
	dst := out.Pix
	for i := 0; i < len(src); i += 4 {
		dst[i] = src[i+2]
		dst[i+1] = src[i+1]
		dst[i+2] = src[i]
		dst[i+3] = 255
	}
	return out
}

// GameProcessID 找 AzurPromilia 的主进程；游戏没开返回 0。
func GameProcessID() uint32 {
	snapshot, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return 0
	}
	defer windows.CloseHandle(snapshot)
	var entry windows.ProcessEntry32
	entry.Size = uint32(unsafe.Sizeof(entry))
	for err = windows.Process32First(snapshot, &entry); err == nil; err = windows.Process32Next(snapshot, &entry) {
		name := windows.UTF16ToString(entry.ExeFile[:])
		if strings.EqualFold(name, "AzurPromilia.exe") || strings.EqualFold(name, "AzurPromiliaJP.exe") {
			return entry.ProcessID
		}
	}
	return 0
}

type hudPoint struct {
	x, y int32
}

type hudMonitorInfo struct {
	size    uint32
	monitor hudRect
	work    hudRect
	flags   uint32
}

// GameWindowMetrics 通过单次窗口查找同时返回游戏主窗口所在显示器的 HMONITOR
// 与纯画面客户区相对该显示器物理原点的 DIP 偏移与尺寸，兼容多屏异构 DPI。
func GameWindowMetrics(pid uint32) (monitor uintptr, relX, relY, w, h int, hasClient bool) {
	if pid == 0 {
		return 0, 0, 0, 0, 0, false
	}
	hwnd := gameWindow(pid)
	if hwnd == 0 {
		return 0, 0, 0, 0, 0, false
	}
	const monitorDefaultToNearest = 2
	monitor, _, _ = hudMonitorFromWindow.Call(hwnd, monitorDefaultToNearest)

	var cr hudRect
	if r, _, _ := hudGetClientRect.Call(hwnd, uintptr(unsafe.Pointer(&cr))); r == 0 {
		return monitor, 0, 0, 0, 0, false
	}
	pw, ph := int(cr.right-cr.left), int(cr.bottom-cr.top)
	if pw <= 0 || ph <= 0 {
		return monitor, 0, 0, 0, 0, false
	}
	pt := hudPoint{x: cr.left, y: cr.top}
	if r, _, _ := hudClientToScreen.Call(hwnd, uintptr(unsafe.Pointer(&pt))); r == 0 {
		return monitor, 0, 0, 0, 0, false
	}
	monLeft, monTop := int32(0), int32(0)
	if monitor != 0 {
		var mi hudMonitorInfo
		mi.size = uint32(unsafe.Sizeof(mi))
		if r, _, _ := hudGetMonitorInfoW.Call(monitor, uintptr(unsafe.Pointer(&mi))); r != 0 {
			monLeft, monTop = mi.monitor.left, mi.monitor.top
		}
	}
	scale := 1.0
	if hudGetDpiForWindow.Find() == nil {
		if dpi, _, _ := hudGetDpiForWindow.Call(hwnd); dpi >= 96 {
			scale = float64(dpi) / 96.0
		}
	}
	return monitor,
		int(float64(pt.x-monLeft)/scale + 0.5),
		int(float64(pt.y-monTop)/scale + 0.5),
		int(float64(pw)/scale + 0.5),
		int(float64(ph)/scale + 0.5),
		true
}

func gameWindow(pid uint32) uintptr {
	hudSearchMu.Lock()
	defer hudSearchMu.Unlock()
	hudSearch = hudWindowSearch{pid: pid}
	hudEnumWindows.Call(hudEnumWindowProc, 0)
	if hudSearch.titleMatch != 0 {
		return hudSearch.titleMatch
	}
	return hudSearch.fallback
}
