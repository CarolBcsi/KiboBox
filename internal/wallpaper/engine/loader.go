package engine

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

const (
	Live2DPluginDLLName = "live2d_mocari.dll"
	SpinePluginDLLName  = "spine_42.dll"
	ImagePluginDLLName  = "image_wgpu.dll"
)

// DefaultEnginesDir 返回小玉工具箱托管的渲染引擎 DLL 存储目录（%LOCALAPPDATA%\KogyokuBox\wallpapers\_engines）。
func DefaultEnginesDir() string {
	local := strings.TrimSpace(os.Getenv("LOCALAPPDATA"))
	if local == "" {
		return ""
	}
	return filepath.Join(local, "KogyokuBox", "wallpapers", "_engines")
}

func pluginCandidates(envKey, dllName string) []string {
	candidates := make([]string, 0, 7)
	if env := strings.TrimSpace(os.Getenv(envKey)); env != "" {
		candidates = append(candidates, env)
	}
	if dir := DefaultEnginesDir(); dir != "" {
		candidates = append(candidates, filepath.Join(dir, dllName))
	}
	if exe, err := os.Executable(); err == nil && strings.TrimSpace(exe) != "" {
		exeDir := filepath.Dir(exe)
		candidates = append(candidates,
			filepath.Join(exeDir, dllName),
			filepath.Join(exeDir, "plugins", dllName),
			filepath.Join(exeDir, "_engines", dllName),
		)
	}
	if cwd, err := os.Getwd(); err == nil && strings.TrimSpace(cwd) != "" {
		candidates = append(candidates,
			filepath.Join(cwd, "bin", dllName),
			filepath.Join(cwd, dllName),
		)
	}
	return candidates
}

func findFirstFile(candidates []string) (string, bool) {
	for _, candidate := range candidates {
		candidate = strings.TrimSpace(candidate)
		if candidate == "" {
			continue
		}
		info, err := os.Stat(candidate)
		if err != nil || info.IsDir() {
			continue
		}
		return filepath.Clean(candidate), true
	}
	return "", false
}

// FindLive2DPluginDLL 按优先级查找 live2d_mocari.dll。
func FindLive2DPluginDLL() (string, bool) {
	return findFirstFile(pluginCandidates("LIVE2D_MOCARI_DLL", Live2DPluginDLLName))
}

// OpenLive2DPlugin 查找并打开 live2d_mocari.dll。
func OpenLive2DPlugin() (*EngineDLL, string, error) {
	path, ok := FindLive2DPluginDLL()
	if !ok {
		return nil, "", fmt.Errorf("未找到 %s，请在「壁纸包管理」中下载渲染引擎组件", Live2DPluginDLLName)
	}
	e, err := OpenDLL(path)
	if err != nil {
		return nil, path, err
	}
	return e, path, nil
}

// FindSpinePluginDLL 按优先级查找 spine_42.dll。
func FindSpinePluginDLL() (string, bool) {
	return findFirstFile(pluginCandidates("SPINE_42_DLL", SpinePluginDLLName))
}

// OpenSpinePlugin 查找并打开 spine_42.dll。
func OpenSpinePlugin() (*EngineDLL, string, error) {
	path, ok := FindSpinePluginDLL()
	if !ok {
		return nil, "", fmt.Errorf("未找到 %s，请在「壁纸包管理」中下载渲染引擎组件", SpinePluginDLLName)
	}
	e, err := OpenDLL(path)
	if err != nil {
		return nil, path, err
	}
	return e, path, nil
}

// FindImagePluginDLL 按优先级查找 image_wgpu.dll。
func FindImagePluginDLL() (string, bool) {
	return findFirstFile(pluginCandidates("IMAGE_WGPU_DLL", ImagePluginDLLName))
}

// OpenImagePlugin 查找并打开 image_wgpu.dll。
func OpenImagePlugin() (*EngineDLL, string, error) {
	path, ok := FindImagePluginDLL()
	if !ok {
		return nil, "", fmt.Errorf("未找到 %s", ImagePluginDLLName)
	}
	e, err := OpenDLL(path)
	if err != nil {
		return nil, path, err
	}
	return e, path, nil
}
