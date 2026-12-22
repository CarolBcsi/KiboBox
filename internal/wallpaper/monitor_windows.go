//go:build windows

package wallpaper

import (
	"fmt"
	"runtime"
	"sort"
	"sync"
	"syscall"
	"unsafe"
)

const monitorInfoFPrimary = 0x00000001

type monitorInfoExW struct {
	cbSize    uint32
	rcMonitor Rect
	rcWork    Rect
	dwFlags   uint32
	szDevice  [32]uint16
}

var (
	monitorEnumMu    sync.Mutex
	monitorEnumItems []MonitorInfo
)

var enumMonitorsCallback = syscall.NewCallback(enumMonitorsProc)

func enumMonitorsProc(hmon, hdc, lprc, lparam uintptr) uintptr {
	var mi monitorInfoExW
	mi.cbSize = uint32(unsafe.Sizeof(mi))
	r, _, _ := procGetMonitorInfoW.Call(hmon, uintptr(unsafe.Pointer(&mi)))
	runtime.KeepAlive(&mi)
	if r == 0 {
		return 1
	}

	left := mi.rcMonitor.Left
	top := mi.rcMonitor.Top
	right := mi.rcMonitor.Right
	bottom := mi.rcMonitor.Bottom
	width := right - left
	height := bottom - top
	if width <= 0 || height <= 0 {
		return 1
	}

	id := syscall.UTF16ToString(mi.szDevice[:])
	monitorEnumItems = append(monitorEnumItems, MonitorInfo{
		ID:        id,
		Left:      left,
		Top:       top,
		Right:     right,
		Bottom:    bottom,
		Width:     width,
		Height:    height,
		IsPrimary: mi.dwFlags&monitorInfoFPrimary != 0,
	})
	return 1
}

func ListMonitors() ([]MonitorInfo, error) {
	monitorEnumMu.Lock()
	defer monitorEnumMu.Unlock()

	monitorEnumItems = nil
	r, _, callErr := procEnumDisplayMonitors.Call(0, 0, enumMonitorsCallback, 0)
	if r == 0 {
		return nil, fmt.Errorf("wallpaper: EnumDisplayMonitors 失败: %s", winErrString(callErr))
	}
	if len(monitorEnumItems) == 0 {
		return nil, fmt.Errorf("wallpaper: 未枚举到任何显示器")
	}

	items := append([]MonitorInfo(nil), monitorEnumItems...)
	monitorEnumItems = nil

	sort.SliceStable(items, func(i, j int) bool {
		if items[i].IsPrimary != items[j].IsPrimary {
			return items[i].IsPrimary
		}
		if items[i].Left != items[j].Left {
			return items[i].Left < items[j].Left
		}
		if items[i].Top != items[j].Top {
			return items[i].Top < items[j].Top
		}
		return items[i].ID < items[j].ID
	})

	for i := range items {
		if items[i].IsPrimary {
			items[i].Name = fmt.Sprintf("显示器 %d (主屏)", i+1)
		} else {
			items[i].Name = fmt.Sprintf("显示器 %d", i+1)
		}
	}
	return items, nil
}
