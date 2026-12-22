// Package wallpaper 实现纯 Go 的 Windows 桌面壁纸引擎核心：
// WorkerW 双拓扑挂载、多显示器枚举、全屏遮挡检测、桌面退出清理、
// 壁纸素材扫描与云端壁纸包/渲染引擎按需下载管理。
package wallpaper

import (
	"errors"
	"fmt"
	"strings"

	"kogyokubox/internal/wallpaper/engine"
)

const (
	DefaultTargetFPS   = 60
	DefaultAccentTheme = "crimson"
	DefaultSceneID     = "builtin-aurora"

	FullscreenCoverageThreshold = 0.98
	MaximizedCoverageThreshold  = 0.92
)

var (
	ErrNoMonitors          = errors.New("wallpaper: no monitors available")
	ErrNotRunning          = errors.New("wallpaper: manager is not running")
	ErrUnsupportedPlatform = errors.New("wallpaper: desktop wallpaper engine is only supported on Windows")
	ErrNoBackend           = errors.New("wallpaper: no external rendering backend active")
)

type RunState int

const (
	StateStopped RunState = iota
	StateRunning
	StatePausedFullscreen
	StatePausedManual
)

func (s RunState) String() string {
	switch s {
	case StateStopped:
		return "已停止"
	case StateRunning:
		return "运行中"
	case StatePausedFullscreen:
		return "全屏暂停中"
	case StatePausedManual:
		return "已手动暂停"
	default:
		return fmt.Sprintf("未知状态(%d)", int(s))
	}
}

type WorkerTopology int

const (
	TopologyUnknown WorkerTopology = iota
	TopologyLegacyWin10Sibling
	TopologyModernWin11Child
)

func (t WorkerTopology) String() string {
	switch t {
	case TopologyLegacyWin10Sibling:
		return "Win10 经典兄弟层 (WorkerW Sibling)"
	case TopologyModernWin11Child:
		return "Win11 24H2+ 子层 (Progman WorkerW Child)"
	case TopologyUnknown:
		return "未知拓扑"
	default:
		return fmt.Sprintf("未知拓扑(%d)", int(t))
	}
}

type MonitorInfo struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Left      int32  `json:"left"`
	Top       int32  `json:"top"`
	Right     int32  `json:"right"`
	Bottom    int32  `json:"bottom"`
	Width     int32  `json:"width"`
	Height    int32  `json:"height"`
	IsPrimary bool   `json:"is_primary"`
}

type StartOptions struct {
	MonitorID         string
	TargetFPS         int
	PauseOnFullscreen bool
	AccentTheme       string
	SceneID           string
	ModelEntryPath    string
	BackendName       string
	Backend           engine.Backend
}

func (o StartOptions) Normalize() StartOptions {
	o.MonitorID = strings.TrimSpace(o.MonitorID)

	switch o.TargetFPS {
	case 30, 60, 120:
	default:
		o.TargetFPS = DefaultTargetFPS
	}

	o.AccentTheme = strings.ToLower(strings.TrimSpace(o.AccentTheme))
	switch o.AccentTheme {
	case "crimson", "ocean", "violet", "emerald":
	default:
		o.AccentTheme = DefaultAccentTheme
	}

	o.SceneID = strings.TrimSpace(o.SceneID)
	if o.SceneID == "" {
		o.SceneID = DefaultSceneID
	}

	o.ModelEntryPath = strings.TrimSpace(o.ModelEntryPath)
	o.BackendName = strings.TrimSpace(o.BackendName)
	if o.BackendName == "" {
		if o.Backend == nil {
			o.BackendName = "Built-in GDI"
		} else {
			o.BackendName = "External Engine"
		}
	}
	return o
}

type Status struct {
	State       RunState
	FPS         float64
	Topology    WorkerTopology
	Monitor     MonitorInfo
	AccentTheme string
	SceneID     string
	BackendName string
	PointerX    float32
	PointerY    float32
	LastError   string
}

func SelectMonitor(monitors []MonitorInfo, id string) (MonitorInfo, error) {
	if len(monitors) == 0 {
		return MonitorInfo{}, ErrNoMonitors
	}

	id = strings.TrimSpace(id)
	if id != "" {
		for _, m := range monitors {
			if strings.EqualFold(strings.TrimSpace(m.ID), id) {
				return m, nil
			}
		}
	}

	for _, m := range monitors {
		if m.IsPrimary {
			return m, nil
		}
	}
	return monitors[0], nil
}
