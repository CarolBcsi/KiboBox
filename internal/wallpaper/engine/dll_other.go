//go:build !windows

package engine

import (
	"errors"
	"fmt"
)

var errUnsupportedPlatform = errors.New("engine: native DLL backend is only supported on Windows")

// EngineDLL 在非 Windows 平台上提供占位实现，保证跨平台编译通过。
type EngineDLL struct {
	dllPath string
	handle  uintptr
}

func OpenDLL(dllPath string) (*EngineDLL, error) {
	return nil, fmt.Errorf("%w (path %q)", errUnsupportedPlatform, dllPath)
}

func (e *EngineDLL) ValidateSymbols() error                         { return errUnsupportedPlatform }
func (e *EngineDLL) Create(hwnd uintptr, width, height int32) error { return errUnsupportedPlatform }
func (e *EngineDLL) Destroy()                                       {}
func (e *EngineDLL) Resize(width, height int32)                     {}
func (e *EngineDLL) LoadModel(entryPath string) error               { return errUnsupportedPlatform }
func (e *EngineDLL) UpdateAndRender(dtSec float32)                  {}
func (e *EngineDLL) SetPointer(normX, normY float32, pressed bool)  {}
func (e *EngineDLL) GetMetaJSON() (string, error)                   { return "", errUnsupportedPlatform }
func (e *EngineDLL) SetParamJSON(cmdJSON string) error              { return errUnsupportedPlatform }
