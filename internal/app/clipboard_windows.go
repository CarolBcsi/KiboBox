//go:build windows

package app

import (
	"fmt"
	"syscall"
	"time"
	"unicode/utf16"
	"unsafe"
)

var (
	user32Clipboard      = syscall.NewLazyDLL("user32.dll")
	kernel32Clipboard    = syscall.NewLazyDLL("kernel32.dll")
	procOpenClipboard    = user32Clipboard.NewProc("OpenClipboard")
	procCloseClipboard   = user32Clipboard.NewProc("CloseClipboard")
	procEmptyClipboard   = user32Clipboard.NewProc("EmptyClipboard")
	procSetClipboardData = user32Clipboard.NewProc("SetClipboardData")
	procGlobalAlloc      = kernel32Clipboard.NewProc("GlobalAlloc")
	procGlobalLock       = kernel32Clipboard.NewProc("GlobalLock")
	procGlobalUnlock     = kernel32Clipboard.NewProc("GlobalUnlock")
	procGlobalFree       = kernel32Clipboard.NewProc("GlobalFree")
	procRtlMoveMemory    = kernel32Clipboard.NewProc("RtlMoveMemory")
)

const (
	cfUnicodeText = 13
	gmemMoveable  = 0x0002
)

// writeClipboardText 将 UTF-8 文本以 CF_UNICODETEXT 写入 Windows 系统剪贴板，避免中文乱码与黑窗闪烁。
func writeClipboardText(text string) error {
	var opened bool
	var openErr error
	for attempt := 0; attempt < 3; attempt++ {
		r1, _, err := procOpenClipboard.Call(0)
		if r1 != 0 {
			opened = true
			break
		}
		openErr = err
		time.Sleep(10 * time.Millisecond)
	}
	if !opened {
		return fmt.Errorf("打开剪贴板失败：%w", openErr)
	}
	defer procCloseClipboard.Call()

	if r1, _, err := procEmptyClipboard.Call(); r1 == 0 {
		return fmt.Errorf("清空剪贴板失败：%w", err)
	}

	encoded := utf16.Encode([]rune(text + "\x00"))
	size := uintptr(len(encoded) * 2)
	hMem, _, err := procGlobalAlloc.Call(gmemMoveable, size)
	if hMem == 0 {
		return fmt.Errorf("分配剪贴板内存失败：%w", err)
	}

	ptr, _, err := procGlobalLock.Call(hMem)
	if ptr == 0 {
		procGlobalFree.Call(hMem)
		return fmt.Errorf("锁定剪贴板内存失败：%w", err)
	}
	procRtlMoveMemory.Call(ptr, uintptr(unsafe.Pointer(&encoded[0])), size)
	procGlobalUnlock.Call(hMem)

	if r1, _, err := procSetClipboardData.Call(cfUnicodeText, hMem); r1 == 0 {
		procGlobalFree.Call(hMem)
		return fmt.Errorf("写入剪贴板失败：%w", err)
	}
	return nil
}
