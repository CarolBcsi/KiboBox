package wallpaper

import (
	"math"
	"strings"
)

// Rect 是以屏幕像素为单位的矩形（与 Win32 RECT 内存布局一致）。
type Rect struct {
	Left   int32
	Top    int32
	Right  int32
	Bottom int32
}

// Width 返回矩形宽度（负值归零）。
func (r Rect) Width() int32 {
	w := r.Right - r.Left
	if w < 0 {
		return 0
	}
	return w
}

// Height 返回矩形高度（负值归零）。
func (r Rect) Height() int32 {
	h := r.Bottom - r.Top
	if h < 0 {
		return 0
	}
	return h
}

// Area 返回矩形面积（像素平方）。
func (r Rect) Area() int64 {
	return int64(r.Width()) * int64(r.Height())
}

// Empty 报告矩形是否为空。
func (r Rect) Empty() bool {
	return r.Width() <= 0 || r.Height() <= 0
}

// MonitorRect 返回显示器对应的屏幕矩形；若 Right/Bottom 未填充则用 Left/Width 推算。
func MonitorRect(mon MonitorInfo) Rect {
	r := Rect{Left: mon.Left, Top: mon.Top, Right: mon.Right, Bottom: mon.Bottom}
	if r.Right <= r.Left && mon.Width > 0 {
		r.Right = mon.Left + mon.Width
	}
	if r.Bottom <= r.Top && mon.Height > 0 {
		r.Bottom = mon.Top + mon.Height
	}
	return r
}

// RectIntersection 返回两个矩形的交集；不相交时返回空矩形。
func RectIntersection(a, b Rect) Rect {
	left := a.Left
	if b.Left > left {
		left = b.Left
	}
	top := a.Top
	if b.Top > top {
		top = b.Top
	}
	right := a.Right
	if b.Right < right {
		right = b.Right
	}
	bottom := a.Bottom
	if b.Bottom < bottom {
		bottom = b.Bottom
	}
	if right <= left || bottom <= top {
		return Rect{}
	}
	return Rect{Left: left, Top: top, Right: right, Bottom: bottom}
}

// Clamp 将 v 限制在 [lo, hi]。
func Clamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

// Clamp01 将 v 限制在 [0, 1]。
func Clamp01(v float64) float64 {
	return Clamp(v, 0, 1)
}

// Lerp 在 a 与 b 之间按 t 线性插值。
func Lerp(a, b, t float64) float64 {
	return a + (b-a)*t
}

// Smoothstep 返回 edge0 到 edge1 之间的 Hermite 平滑插值。
func Smoothstep(edge0, edge1, x float64) float64 {
	if edge0 == edge1 {
		if x < edge0 {
			return 0
		}
		return 1
	}
	t := Clamp01((x - edge0) / (edge1 - edge0))
	return t * t * (3 - 2*t)
}

// NormalizeCursorPos 将屏幕像素坐标按目标显示器边界换算为 [-1, 1] 归一化坐标。
// 显示器中心为 (0, 0)，左上角为 (-1, -1)，右下角为 (1, 1)，超出范围时夹紧到边界。
func NormalizeCursorPos(cursorX, cursorY int32, mon MonitorInfo) (float32, float32) {
	w := mon.Width
	if w <= 0 {
		w = mon.Right - mon.Left
	}
	h := mon.Height
	if h <= 0 {
		h = mon.Bottom - mon.Top
	}
	if w <= 0 || h <= 0 {
		return 0, 0
	}

	nx := 2*float64(cursorX-mon.Left)/float64(w) - 1
	ny := 2*float64(cursorY-mon.Top)/float64(h) - 1
	return float32(Clamp(nx, -1, 1)), float32(Clamp(ny, -1, 1))
}

// ColorRGB 是 8 位 sRGB 颜色。
type ColorRGB struct {
	R uint8
	G uint8
	B uint8
}

// ThemePalette 是一套主题配色。
type ThemePalette struct {
	BaseTop    ColorRGB
	BaseBottom ColorRGB
	AuroraA    ColorRGB
	AuroraB    ColorRGB
	Glow       ColorRGB
	Accent     ColorRGB
}

// BlendColor 在 a 与 b 之间按 t（自动夹紧到 [0,1]）线性插值。
func BlendColor(a, b ColorRGB, t float64) ColorRGB {
	t = Clamp01(t)
	return ColorRGB{
		R: lerpByte(a.R, b.R, t),
		G: lerpByte(a.G, b.G, t),
		B: lerpByte(a.B, b.B, t),
	}
}

func lerpByte(a, b uint8, t float64) uint8 {
	v := float64(a) + (float64(b)-float64(a))*t
	if v <= 0 {
		return 0
	}
	if v >= 255 {
		return 255
	}
	return uint8(v + 0.5)
}

// ScaleColor 将颜色各通道乘以 k，并夹紧到 [0, 255]。
func ScaleColor(c ColorRGB, k float64) ColorRGB {
	if k < 0 {
		k = 0
	}
	return ColorRGB{
		R: clampByte(float64(c.R) * k),
		G: clampByte(float64(c.G) * k),
		B: clampByte(float64(c.B) * k),
	}
}

func clampByte(v float64) uint8 {
	if v <= 0 {
		return 0
	}
	if v >= 255 {
		return 255
	}
	return uint8(v + 0.5)
}

// ThemePaletteFor 返回指定主题名称对应的调色板；未知名称回退到 crimson。
func ThemePaletteFor(theme string) ThemePalette {
	switch strings.ToLower(strings.TrimSpace(theme)) {
	case "ocean":
		return ThemePalette{
			BaseTop:    ColorRGB{R: 4, G: 14, B: 28},
			BaseBottom: ColorRGB{R: 6, G: 36, B: 54},
			AuroraA:    ColorRGB{R: 18, G: 118, B: 196},
			AuroraB:    ColorRGB{R: 38, G: 208, B: 198},
			Glow:       ColorRGB{R: 150, G: 235, B: 255},
			Accent:     ColorRGB{R: 64, G: 200, B: 255},
		}
	case "violet":
		return ThemePalette{
			BaseTop:    ColorRGB{R: 14, G: 10, B: 30},
			BaseBottom: ColorRGB{R: 30, G: 16, B: 54},
			AuroraA:    ColorRGB{R: 128, G: 68, B: 228},
			AuroraB:    ColorRGB{R: 218, G: 78, B: 218},
			Glow:       ColorRGB{R: 208, G: 170, B: 255},
			Accent:     ColorRGB{R: 180, G: 130, B: 255},
		}
	case "emerald":
		return ThemePalette{
			BaseTop:    ColorRGB{R: 5, G: 18, B: 16},
			BaseBottom: ColorRGB{R: 8, G: 42, B: 34},
			AuroraA:    ColorRGB{R: 20, G: 168, B: 118},
			AuroraB:    ColorRGB{R: 118, G: 234, B: 158},
			Glow:       ColorRGB{R: 170, G: 255, B: 210},
			Accent:     ColorRGB{R: 70, G: 228, B: 160},
		}
	default: // crimson 绯红深炭
		return ThemePalette{
			BaseTop:    ColorRGB{R: 16, G: 9, B: 13},
			BaseBottom: ColorRGB{R: 40, G: 12, B: 22},
			AuroraA:    ColorRGB{R: 218, G: 36, B: 68},
			AuroraB:    ColorRGB{R: 255, G: 118, B: 88},
			Glow:       ColorRGB{R: 255, G: 172, B: 152},
			Accent:     ColorRGB{R: 255, G: 96, B: 112},
		}
	}
}

// IsRectCoveringMonitor 判断窗口矩形是否遮挡目标显示器。
// maximized 为 true 时覆盖率达到 MaximizedCoverageThreshold (92%) 即判定为遮挡；
// 否则需要接近完整全屏覆盖（>= 98%）。同时窗口至少一半面积需落在目标显示器上。
func IsRectCoveringMonitor(winRect, monRect Rect, maximized bool) bool {
	monArea := monRect.Area()
	winArea := winRect.Area()
	if monArea <= 0 || winArea <= 0 {
		return false
	}
	interArea := RectIntersection(winRect, monRect).Area()
	if interArea <= 0 {
		return false
	}
	if interArea*2 < winArea {
		return false
	}
	coverage := float64(interArea) / float64(monArea)
	if maximized {
		return coverage >= MaximizedCoverageThreshold
	}
	return coverage >= FullscreenCoverageThreshold
}

// ClampFloat32 将 float32 限制在 [lo, hi]。
func ClampFloat32(v, lo, hi float32) float32 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

// SmoothFollow 计算指数平滑跟随系数，保证帧率无关。
func SmoothFollow(dt, speed float64) float64 {
	if dt <= 0 || speed <= 0 {
		return 0
	}
	return 1 - math.Exp(-dt*speed)
}
