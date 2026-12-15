package app

import "testing"

func TestShouldCloseToTray(t *testing.T) {
	if !shouldCloseToTray(true, false) {
		t.Fatal("启用托盘设置且未退出时应拦截关闭")
	}
	if shouldCloseToTray(false, false) || shouldCloseToTray(true, true) {
		t.Fatal("关闭到托盘判断条件错误")
	}
}
