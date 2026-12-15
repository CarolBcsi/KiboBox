//go:build windows

package widget

import (
	"runtime"
	"testing"
	"unsafe"

	"golang.org/x/sys/windows"
)

// 用本线程创建的隐藏工具窗验证子类消息，不模拟按键，不操作用户的前台窗口。
func TestDesktopWidgetNativeWindow(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	class, _ := windows.UTF16PtrFromString("STATIC")
	hwnd, _, err := user32.NewProc("CreateWindowExW").Call(wsExAppWindow|wsExTopmost,
		uintptr(unsafe.Pointer(class)), 0, 0x80000000, 0, 0, 344, 180, 0, 0, 0, 0)
	if hwnd == 0 {
		t.Fatalf("创建隐藏测试窗口失败：%v", err)
	}
	defer user32.NewProc("DestroyWindow").Call(hwnd)
	n := 0
	c := Attach(hwnd, func() { n++ })
	if c == nil {
		t.Fatal("未能绑定原生窗口")
	}
	defer c.Close()
	style := func() uintptr {
		ex, _, _ := getWindowLong.Call(hwnd, gwlExStyle)
		return ex
	}
	if ex := style(); ex&(wsExAppWindow|wsExTopmost|wsExToolWindow|wsExNoActivate) != wsExToolWindow|wsExNoActivate {
		t.Fatalf("应为非置顶、非激活的工具窗口：%#x", ex)
	}
	send := user32.NewProc("SendMessageW")
	if result, _, _ := send.Call(hwnd, wmMouseActivate, 0, 0); result != maNoActivate {
		t.Fatal("鼠标点击不应激活窗口")
	}
	for _, pin := range []bool{false, true, false} {
		c.SetPinned(pin)
		// 模拟外部要求抬高窗口；贴桌面模式必须拒绝。
		setWindowPos.Call(hwnd, ^uintptr(0), 0, 0, 0, 0, positionFlags)
		if (style()&wsExTopmost != 0) != pin {
			t.Fatalf("置顶状态不符：pin=%v, ex=%#x", pin, style())
		}
	}
	send.Call(hwnd, wmEnterSizeMove, 0, 0)
	send.Call(hwnd, wmDisplayChange, 0, 0)
	send.Call(hwnd, wmRefreshWidget, c.id, 0)
	if n != 0 {
		t.Fatal("拖动中不应重新摆放窗口")
	}
	send.Call(hwnd, wmExitSizeMove, 0, 0)
	send.Call(hwnd, wmRefreshWidget, c.id, 0)
	if n != 1 {
		t.Fatalf("结束拖动后应夹紧一次，实际 %d 次", n)
	}
	hook := c.hook
	c.Close()
	c.Close()
	if _, ok := controllers.Load(hwnd); ok {
		t.Fatal("解绑后仍保留窗口")
	}
	if _, ok := hooks.Load(hook); ok {
		t.Fatal("解绑后仍保留前台事件监听")
	}
}
