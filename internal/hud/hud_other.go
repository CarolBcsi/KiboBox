//go:build !windows

package hud

import "image"

func StyleWindow(hwnd uintptr) {}

func SetCaptureExcluded(hwnd uintptr, excluded bool) {}

func WaitDWMFrame() {}

func RaiseWindow(hwnd uintptr) {}

func CaptureBackdrop(hwnd uintptr) *image.RGBA { return nil }

func CaptureGameBackdrop(hudHWND uintptr, gamePID uint32) *image.RGBA { return nil }

func StopBackdropCapture() {}

func GameProcessID() uint32 { return 0 }

func GameWindowMetrics(pid uint32) (monitor uintptr, relX, relY, w, h int, hasClient bool) {
	return 0, 0, 0, 0, 0, false
}
