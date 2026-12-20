package app

import (
	"github.com/egoist/mygo/plugins/glass"
	s "github.com/egoist/mygo/style"
)

// 全局布局与圆角规范 Token，供侧边栏、精简顶栏与各业务页统一复用。
const (
	topBarHeight      float32 = 50
	sidebarExpandedW  float32 = 196
	sidebarCollapsedW float32 = 60
	contentInsetGap   float32 = 8

	radiusControl float32 = 8
	radiusCard    float32 = 12
	radiusPanel   float32 = 14
	radiusDialog  float32 = 18
	radiusPill    float32 = 999

	pagePadX      float32 = 28
	pagePadTop    float32 = 20
	pagePadBottom float32 = 36
)

type nativePalette struct {
	canvas      s.Color
	sidebar     s.Color
	paper       s.Color
	surface     s.Color
	hover       s.Color
	ink         s.Color
	muted       s.Color
	line        s.Color
	lineSubtle  s.Color
	accent      s.Color
	accentFill  s.Color
	accentSoft  s.Color
	warn        s.Color
	warnSoft    s.Color
	success     s.Color
	successSoft s.Color
	info        s.Color
	infoSoft    s.Color
	danger      s.Color
	dangerSoft  s.Color
	gold        s.Color
	goldSoft    s.Color
}

func nativePaletteFor(dark bool) nativePalette {
	if dark {
		return nativePalette{
			canvas:      s.Hex("#18181b"),
			sidebar:     s.Hex("#111114"),
			paper:       s.Hex("#202024"),
			surface:     s.Hex("#28282e"),
			hover:       s.Hex("#32323a"),
			ink:         s.Hex("#f5f5f7"),
			muted:       s.Hex("#aaaab5"),
			line:        s.Hex("#35353b"),
			lineSubtle:  s.RGBA(255, 255, 255, 0.08),
			accent:      s.Hex("#f27b8e"),
			accentFill:  s.Hex("#ae2e43"),
			accentSoft:  s.Hex("#3b242d"),
			warn:        s.Hex("#e0b072"),
			warnSoft:    s.Hex("#372a19"),
			success:     s.Hex("#5cd69c"),
			successSoft: s.Hex("#193225"),
			info:        s.Hex("#7db4f5"),
			infoSoft:    s.Hex("#1c2a3d"),
			danger:      s.Hex("#f57676"),
			dangerSoft:  s.Hex("#3a1f22"),
			gold:        s.Hex("#ebb85e"),
			goldSoft:    s.Hex("#382c16"),
		}
	}
	return nativePalette{
		canvas:      s.Hex("#f7f7f9"),
		sidebar:     s.Hex("#ececef"),
		paper:       s.Hex("#ffffff"),
		surface:     s.Hex("#f0f0f3"),
		hover:       s.Hex("#e6e6eb"),
		ink:         s.Hex("#1d1d1f"),
		muted:       s.Hex("#595960"),
		line:        s.Hex("#e0e0e5"),
		lineSubtle:  s.RGBA(0, 0, 0, 0.07),
		accent:      s.Hex("#bd354b"),
		accentFill:  s.Hex("#ae2e43"),
		accentSoft:  s.Hex("#fbeaf0"),
		warn:        s.Hex("#a5661b"),
		warnSoft:    s.Hex("#fdf3e3"),
		success:     s.Hex("#1d8a56"),
		successSoft: s.Hex("#e6f5ec"),
		info:        s.Hex("#2d6ab3"),
		infoSoft:    s.Hex("#eaf2fb"),
		danger:      s.Hex("#cf3737"),
		dangerSoft:  s.Hex("#fdecec"),
		gold:        s.Hex("#8a5c12"),
		goldSoft:    s.Hex("#faf0d7"),
	}
}

type glassSurfaceSpec struct {
	material glass.Glass
	border   s.Color
	shadow   s.BoxShadow
}

// glassModalSpec 统一大弹窗的 Liquid Glass 外壳参数。
func (a *nativeApp) glassModalSpec() glassSurfaceSpec {
	if a.dark {
		return glassSurfaceSpec{
			material: glass.Glass{Style: glass.Regular, Tint: s.RGBA(22, 24, 30, 0.76), Clarity: 0.65},
			border:   s.RGBA(255, 255, 255, 0.16),
			shadow:   s.BoxShadow{Y: 20, Blur: 52, Color: s.RGBA(0, 0, 0, 0.48)},
		}
	}
	return glassSurfaceSpec{
		material: glass.Glass{Style: glass.Regular, Tint: s.RGBA(250, 251, 255, 0.74), Clarity: 0.65},
		border:   s.RGBA(255, 255, 255, 0.72),
		shadow:   s.BoxShadow{Y: 18, Blur: 48, Color: s.RGBA(0, 0, 0, 0.22)},
	}
}

// glassPopoverSpec 统一下拉菜单与轻浮层的 Liquid Glass 外壳参数。
func (a *nativeApp) glassPopoverSpec() glassSurfaceSpec {
	if a.dark {
		return glassSurfaceSpec{
			material: glass.Glass{Style: glass.Regular, Tint: s.RGBA(22, 22, 28, 0.74), Clarity: 0.25},
			border:   s.RGBA(255, 255, 255, 0.14),
			shadow:   s.BoxShadow{X: 0, Y: 14, Blur: 32, Spread: 0, Color: s.RGBA(0, 0, 0, 0.36)},
		}
	}
	return glassSurfaceSpec{
		material: glass.Glass{Style: glass.Regular, Tint: s.RGBA(250, 250, 252, 0.72), Clarity: 0.25},
		border:   s.RGBA(0, 0, 0, 0.10),
		shadow:   s.BoxShadow{X: 0, Y: 12, Blur: 28, Spread: 0, Color: s.RGBA(0, 0, 0, 0.16)},
	}
}

// glassFloatingCardSpec 统一顶栏轻浮卡片（体力/周常等）的通透 Liquid Glass 外壳参数。
func (a *nativeApp) glassFloatingCardSpec() glassSurfaceSpec {
	if a.dark {
		return glassSurfaceSpec{
			material: glass.Glass{Style: glass.Regular, Tint: s.RGBA(22, 24, 30, 0.55), Clarity: 0.65},
			border:   s.RGBA(255, 255, 255, 0.18),
			shadow:   s.BoxShadow{X: 0, Y: 18, Blur: 44, Color: s.RGBA(0, 0, 0, 0.45)},
		}
	}
	return glassSurfaceSpec{
		material: glass.Glass{Style: glass.Regular, Tint: s.RGBA(250, 251, 255, 0.42), Clarity: 0.65},
		border:   s.RGBA(255, 255, 255, 0.78),
		shadow:   s.BoxShadow{X: 0, Y: 16, Blur: 40, Color: s.RGBA(0, 0, 0, 0.20)},
	}
}
