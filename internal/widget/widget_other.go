//go:build !windows

// Package widget 管理桌面小组件的原生窗口行为。
package widget

// Controller 在非 Windows 平台不干预窗口。
type Controller struct{}

func Attach(uintptr, func()) *Controller { return &Controller{} }
func (*Controller) SetPinned(bool)       {}
func (*Controller) Close()               {}
