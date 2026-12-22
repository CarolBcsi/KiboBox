// Package engine 定义壁纸渲染后端的统一抽象、C-ABI 动态库插件封装与纯 Go 静态图片后端。
package engine

// Backend 是所有渲染后端（EngineDLL / ImageBackend）的统一抽象。
type Backend interface {
	// Create 在 hwnd 上创建指定尺寸的渲染上下文。
	Create(hwnd uintptr, width, height int32) error
	// Destroy 释放渲染上下文；可重复调用。
	Destroy()
	// Resize 调整渲染尺寸。
	Resize(width, height int32)
	// LoadModel 加载模型或图片入口文件（.model3.json / .skel / .json / .png 等）。
	LoadModel(entryPath string) error
	// UpdateAndRender 推进 dtSec 秒并渲染一帧。
	UpdateAndRender(dtSec float32)
	// SetPointer 传入归一化指针坐标与按下状态。
	SetPointer(normX, normY float32, pressed bool)
	// GetMetaJSON 返回后端元信息 JSON。
	GetMetaJSON() (string, error)
	// SetParamJSON 传入控制指令 JSON（参数设置等）。
	SetParamJSON(cmdJSON string) error
}

// 编译期接口实现检查。
var (
	_ Backend = (*EngineDLL)(nil)
	_ Backend = (*ImageBackend)(nil)
)
