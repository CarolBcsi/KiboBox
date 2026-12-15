package app

import (
	"log"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func (a *nativeApp) pinButton() {
	if a.pinTilt == nil {
		a.pinTilt = ui.NewAnimated(-45, ui.Animation{Duration: 150 * time.Millisecond, Ease: ui.CubicBezier(.22, .8, .24, 1)})
	}
	color := a.pal.muted
	background := s.Transparent
	hover := a.pal.hover
	if a.pinned {
		color = a.pal.accent
		background = a.pal.accentSoft
		hover = a.pal.accentSoft
	}
	b := motionButton().Style(s.Width(36), s.Height(36), s.Radius(8), s.Background(background), s.Hover(s.Background(hover))).Children(func() {
		ui.Icon(iconPin).Style(s.Width(17), s.Height(17), s.TextColor(color), s.Rotate(a.pinTilt.Get()))
	})
	b.Label("窗口置顶")
	b.OnClick(func() {
		next := !a.pinned
		actual := next
		if a.win != nil {
			a.win.SetAlwaysOnTop(next)
			actual = a.win.IsAlwaysOnTop()
		}
		a.pinned = actual
		if actual {
			a.pinTilt.Set(0)
		} else {
			a.pinTilt.Set(-45)
		}
		if err := writeAlwaysOnTop(actual); err != nil {
			log.Printf("无法保存置顶状态：%v", err)
		}
		a.invalidate()
	})
}

// settingsButton 照 main 的 settings-trigger：齿轮旁在 ready/applied 时点一颗
// 7×7 的绿色更新提示点。
func (a *nativeApp) settingsButton() ui.Element {
	showDot := a.updateStatus.State == "ready" || a.updateStatus.State == "applied" || a.petPluginUpdateAvail
	b := motionButton().Style(s.Width(36), s.Height(36), s.Radius(8), s.Background(s.Transparent), s.Hover(s.Background(a.pal.hover))).Children(func() {
		ui.Row().Style(s.Gap(2), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
			ui.Icon(iconGear).Style(s.Width(17), s.Height(17), s.TextColor(a.pal.muted))
			if showDot {
				ui.Box().Style(s.Width(7), s.Height(7), s.Radius(999), s.NoShrink(true), s.Background(s.Hex("#3f8a63")))
			}
		})
	})
	b.Label("设置")
	b.OnClick(func() {
		a.openSettings()
	})
	return b
}

func (a *nativeApp) iconButton(icon *ui.SVG, label string, active bool, action func()) ui.Element {
	color := a.pal.muted
	if active {
		color = a.pal.accent
	}
	b := motionButton().Style(s.Width(36), s.Height(36), s.Radius(8), s.Background(s.Transparent), s.Hover(s.Background(a.pal.hover))).Children(func() {
		ui.Icon(icon).Style(s.Width(17), s.Height(17), s.TextColor(color))
	})
	b.Label(label)
	b.OnClick(func() {
		action()
	})
	return b
}

func (a *nativeApp) image(path string, w, h float32, fallback string) {
	a.imageFiltered(path, w, h, fallback, false)
}

// imageThumbSpec 统一计算 a.image / a.imageFiltered 对应的缩略图缓存尺寸与像素风标志，
// 供渲染与开屏预热共用，避免两处缓存键失配导致预热白跑。
func imageThumbSpec(path string, w, h float32) (int, bool) {
	return int(max32(w, h) * 2), strings.Contains(path, "art-pixel")
}

// imageFiltered 在普通图片基础上支持灰度。筛选不匹配的奇波只留黑白图标，
// 比整张卡片降透明度更容易一眼分辨。
func (a *nativeApp) imageFiltered(path string, w, h float32, fallback string, gray bool) {
	size, pixel := imageThumbSpec(path, w, h)
	var bmp *ui.Bitmap
	if pixel {
		bmp = a.assets.pixelBitmap(path, size)
	} else {
		bmp = a.assets.bitmap(path, size)
	}
	if bmp != nil {
		img := ui.Image(bmp).Fit(ui.Contain)
		if gray {
			img.Grayscale(true)
		}
		img.Style(s.Width(w), s.Height(h))
		return
	}
	ui.Box().Style(s.Width(w), s.Height(h), s.Background(a.pal.surface), s.Radius(10), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
		ui.Text(fallback).Style(s.FontSize(18), s.FontWeight(s.Bold), s.TextColor(a.pal.muted))
	})
}

func max32(a, b float32) float32 {
	if a > b {
		return a
	}
	return b
}

func min32(a, b float32) float32 {
	if a < b {
		return a
	}
	return b
}

func nativeInitial(name string) string {
	name = strings.TrimSpace(name)
	if name == "" {
		return "?"
	}
	r := []rune(name)
	if len(r) == 0 {
		return "?"
	}
	return string(r[0])
}
