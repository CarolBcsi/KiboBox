package app

import (
	"os"
	"testing"
)

// TestMain 强制把所有 internal/app 单测的 LOCALAPPDATA / APPDATA 隔离到临时目录，
// 防止任何测试误写入用户真实的 %LOCALAPPDATA%\KogyokuBox\settings.json。
func TestMain(m *testing.M) {
	tmp, err := os.MkdirTemp("", "kogyokubox-app-test-*")
	if err != nil {
		os.Exit(1)
	}
	_ = os.Setenv("LOCALAPPDATA", tmp)
	_ = os.Setenv("APPDATA", tmp)
	code := m.Run()
	_ = os.RemoveAll(tmp)
	os.Exit(code)
}
