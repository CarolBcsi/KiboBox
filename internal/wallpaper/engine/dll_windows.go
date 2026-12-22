//go:build windows

package engine

import (
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"syscall"
	"unsafe"
)

const maxMetaJSONBytes = 4 << 20

var (
	// ErrEngineNotCreated 表示尚未成功调用 Create 就执行了需要有效 handle 的操作。
	ErrEngineNotCreated = errors.New("engine: backend not created")
	// ErrMetaJSONTooLong 表示元信息字符串超过 maxMetaJSONBytes 或缺少 NUL 结尾。
	ErrMetaJSONTooLong = errors.New("engine: meta json exceeds 4MB limit or is not NUL-terminated")
)

var (
	kernel32DLL       = syscall.NewLazyDLL("kernel32.dll")
	procRtlMoveMemory = kernel32DLL.NewProc("RtlMoveMemory")
)

// EngineDLL 通过 syscall.NewLazyDLL 延迟加载原生渲染插件，零 CGo。
type EngineDLL struct {
	mu      sync.Mutex
	dll     *syscall.LazyDLL
	dllPath string

	procCreate          *syscall.LazyProc
	procDestroy         *syscall.LazyProc
	procResize          *syscall.LazyProc
	procLoadModel       *syscall.LazyProc
	procUpdateAndRender *syscall.LazyProc
	procSetPointer      *syscall.LazyProc
	procGetMetaJSON     *syscall.LazyProc
	procFreeString      *syscall.LazyProc
	procSetParamJSON    *syscall.LazyProc

	handle uintptr
}

// OpenDLL 延迟加载 dllPath 并绑定 9 个导出符号，随后校验导出表。
func OpenDLL(dllPath string) (*EngineDLL, error) {
	if strings.TrimSpace(dllPath) == "" {
		return nil, errors.New("engine: empty DLL path")
	}

	absPath, err := filepath.Abs(dllPath)
	if err != nil {
		return nil, fmt.Errorf("engine: resolve DLL path %q: %w", dllPath, err)
	}
	info, err := os.Stat(absPath)
	if err != nil {
		return nil, fmt.Errorf("engine: stat DLL %q: %w", dllPath, err)
	}
	if info.IsDir() {
		return nil, fmt.Errorf("engine: DLL path %q is a directory", dllPath)
	}

	dll := syscall.NewLazyDLL(absPath)
	e := &EngineDLL{
		dll:                 dll,
		dllPath:             absPath,
		procCreate:          dll.NewProc("engine_create"),
		procDestroy:         dll.NewProc("engine_destroy"),
		procResize:          dll.NewProc("engine_resize"),
		procLoadModel:       dll.NewProc("engine_load_model"),
		procUpdateAndRender: dll.NewProc("engine_update_and_render"),
		procSetPointer:      dll.NewProc("engine_set_pointer"),
		procGetMetaJSON:     dll.NewProc("engine_get_meta_json"),
		procFreeString:      dll.NewProc("engine_free_string"),
		procSetParamJSON:    dll.NewProc("engine_set_param_json"),
	}

	if err := e.ValidateSymbols(); err != nil {
		return nil, err
	}
	return e, nil
}

// ValidateSymbols 检查 DLL 导出表是否包含全部 9 个约定符号。
func (e *EngineDLL) ValidateSymbols() error {
	if e == nil || e.dll == nil {
		return errors.New("engine: DLL not opened")
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.validateSymbolsLocked()
}

func (e *EngineDLL) validateSymbolsLocked() error {
	procs := []struct {
		name string
		proc *syscall.LazyProc
	}{
		{"engine_create", e.procCreate},
		{"engine_destroy", e.procDestroy},
		{"engine_resize", e.procResize},
		{"engine_load_model", e.procLoadModel},
		{"engine_update_and_render", e.procUpdateAndRender},
		{"engine_set_pointer", e.procSetPointer},
		{"engine_get_meta_json", e.procGetMetaJSON},
		{"engine_free_string", e.procFreeString},
		{"engine_set_param_json", e.procSetParamJSON},
	}
	for _, p := range procs {
		if p.proc == nil {
			return fmt.Errorf("engine: symbol %s not bound", p.name)
		}
		if err := p.proc.Find(); err != nil {
			return fmt.Errorf("engine: DLL %q missing export %s: %w", e.dllPath, p.name, err)
		}
	}
	return nil
}

// Create 调用 engine_create 创建原生渲染上下文。
func (e *EngineDLL) Create(hwnd uintptr, width, height int32) error {
	if e == nil {
		return errors.New("engine: nil EngineDLL")
	}
	e.mu.Lock()
	defer e.mu.Unlock()

	if e.procCreate == nil {
		return errors.New("engine: DLL not opened")
	}
	if e.handle != 0 {
		return errors.New("engine: backend already created")
	}
	if width <= 0 || height <= 0 {
		return fmt.Errorf("engine: invalid size %dx%d", width, height)
	}

	r, _, callErr := e.procCreate.Call(hwnd, uintptr(width), uintptr(height))
	if r == 0 {
		return fmt.Errorf("engine: engine_create returned null handle%s", callErrSuffix(callErr))
	}
	e.handle = r
	return nil
}

// Destroy 调用 engine_destroy 并清空内部 handle；可重复调用。
func (e *EngineDLL) Destroy() {
	if e == nil {
		return
	}
	e.mu.Lock()
	defer e.mu.Unlock()

	if e.handle != 0 && e.procDestroy != nil {
		e.procDestroy.Call(e.handle)
	}
	e.handle = 0
}

// Resize 调用 engine_resize 调整原生渲染尺寸。
func (e *EngineDLL) Resize(width, height int32) {
	if e == nil {
		return
	}
	e.mu.Lock()
	defer e.mu.Unlock()

	if e.handle == 0 || e.procResize == nil {
		return
	}
	e.procResize.Call(e.handle, uintptr(width), uintptr(height))
}

// LoadModel 调用 engine_load_model 加载模型入口文件。
func (e *EngineDLL) LoadModel(entryPath string) error {
	if e == nil {
		return errors.New("engine: nil EngineDLL")
	}
	e.mu.Lock()
	defer e.mu.Unlock()

	if e.handle == 0 {
		return ErrEngineNotCreated
	}
	if e.procLoadModel == nil {
		return errors.New("engine: DLL not opened")
	}

	entryPtr, err := syscall.BytePtrFromString(entryPath)
	if err != nil {
		return fmt.Errorf("engine: encode entry path: %w", err)
	}
	r, _, callErr := e.procLoadModel.Call(e.handle, uintptr(unsafe.Pointer(entryPtr)))
	runtime.KeepAlive(entryPtr)
	if int32(r) != 0 {
		return fmt.Errorf("engine: engine_load_model failed with code %d%s", int32(r), callErrSuffix(callErr))
	}
	return nil
}

// UpdateAndRender 调用 engine_update_and_render 推进 dtSec 秒并渲染一帧。
func (e *EngineDLL) UpdateAndRender(dtSec float32) {
	if e == nil {
		return
	}
	e.mu.Lock()
	defer e.mu.Unlock()

	if e.handle == 0 || e.procUpdateAndRender == nil {
		return
	}
	e.procUpdateAndRender.Call(e.handle, uintptr(math.Float32bits(dtSec)))
}

// SetPointer 调用 engine_set_pointer 传入归一化指针坐标与按下状态。
func (e *EngineDLL) SetPointer(normX, normY float32, pressed bool) {
	if e == nil {
		return
	}
	e.mu.Lock()
	defer e.mu.Unlock()

	if e.handle == 0 || e.procSetPointer == nil {
		return
	}
	pressedInt := uintptr(0)
	if pressed {
		pressedInt = 1
	}
	e.procSetPointer.Call(
		e.handle,
		uintptr(math.Float32bits(normX)),
		uintptr(math.Float32bits(normY)),
		pressedInt,
	)
}

// GetMetaJSON 调用 engine_get_meta_json 读取 NUL 结尾的 UTF-8 元信息 JSON。
func (e *EngineDLL) GetMetaJSON() (string, error) {
	if e == nil {
		return "", errors.New("engine: nil EngineDLL")
	}
	e.mu.Lock()
	defer e.mu.Unlock()

	if e.handle == 0 {
		return "", ErrEngineNotCreated
	}
	if e.procGetMetaJSON == nil || e.procFreeString == nil {
		return "", errors.New("engine: DLL not opened")
	}

	ptr, _, callErr := e.procGetMetaJSON.Call(e.handle)
	if ptr == 0 {
		return "", fmt.Errorf("engine: engine_get_meta_json returned null%s", callErrSuffix(callErr))
	}
	defer e.procFreeString.Call(ptr)

	meta, err := readCStringFromPtr(ptr, maxMetaJSONBytes)
	if err != nil {
		return "", err
	}
	return meta, nil
}

// SetParamJSON 调用 engine_set_param_json 发送控制指令 JSON。
func (e *EngineDLL) SetParamJSON(cmdJSON string) error {
	if e == nil {
		return errors.New("engine: nil EngineDLL")
	}
	e.mu.Lock()
	defer e.mu.Unlock()

	if e.handle == 0 {
		return ErrEngineNotCreated
	}
	if e.procSetParamJSON == nil {
		return errors.New("engine: DLL not opened")
	}

	cmdPtr, err := syscall.BytePtrFromString(cmdJSON)
	if err != nil {
		return fmt.Errorf("engine: encode param json: %w", err)
	}
	r, _, callErr := e.procSetParamJSON.Call(e.handle, uintptr(unsafe.Pointer(cmdPtr)))
	runtime.KeepAlive(cmdPtr)
	if int32(r) != 0 {
		return fmt.Errorf("engine: engine_set_param_json failed with code %d%s", int32(r), callErrSuffix(callErr))
	}
	return nil
}

func readCStringFromPtr(ptr uintptr, maxLen int) (string, error) {
	if ptr == 0 {
		return "", errors.New("engine: null string pointer")
	}
	if maxLen <= 0 {
		return "", ErrMetaJSONTooLong
	}

	buf := make([]byte, 0, 256)
	var b byte
	for i := 0; i < maxLen; i++ {
		procRtlMoveMemory.Call(uintptr(unsafe.Pointer(&b)), ptr+uintptr(i), 1)
		runtime.KeepAlive(&b)
		if b == 0 {
			return string(buf), nil
		}
		buf = append(buf, b)
	}
	return "", ErrMetaJSONTooLong
}

func callErrSuffix(err error) string {
	if err == nil {
		return ""
	}
	if errno, ok := err.(syscall.Errno); ok {
		if errno == 0 {
			return ""
		}
		return fmt.Sprintf(" (last error: %v)", errno)
	}
	return fmt.Sprintf(" (last error: %v)", err)
}
