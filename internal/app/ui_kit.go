package app

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// main 的按钮按下是 scale .96，240ms ease-out。
// 这里只做位移动画，不接颜色过渡：一级页切换会重建顶栏和页面里的按钮，
// 新节点若带颜色过渡会从默认白底淡入，切页时闪一下白。
var buttonPressMotion = &ui.Transition{
	Animation: ui.Animation{Duration: 240 * time.Millisecond, Ease: ui.EaseOut},
	Pose:      true,
}

func motionButton() ui.Element {
	return ui.ButtonBase().Style(ui.Animate(buttonPressMotion), s.Pressed(s.Scale(0.96)))
}

// main 的关闭按钮按下是 .88，比普通按钮压得更深。
func closeButton() ui.Element {
	return ui.ButtonBase().Style(ui.Animate(buttonPressMotion), s.Pressed(s.Scale(0.88)))
}

// pillSizeMotion 用于会随实时数值/状态变化而伸缩或变色的非交互胶囊（如「5 / 12」「12 种」「托管实时」）：
// 复用与详情面板一致的低回弹物理弹簧（280ms, Bounce 0.04），宽度与状态色平滑过渡，相邻元素自然同步让位。
var pillSizeMotion = &ui.Transition{
	Animation: ui.Animation{Spring: ui.SpringOptions{Duration: 280 * time.Millisecond, Bounce: 0.04}},
	Width:     true,
	Colors:    true,
}

// pillButtonMotion 用于会随实时文案/状态伸缩或变色的可点击胶囊按钮（如断档预测、托管规则、筛选芯片）：
// 宽度与背景/边框/文字色走低回弹物理弹簧平滑过渡，同时保留按下缩放（Pose）。
var pillButtonMotion = &ui.Transition{
	Animation: ui.Animation{Spring: ui.SpringOptions{Duration: 280 * time.Millisecond, Bounce: 0.04}},
	Pose:      true,
	Width:     true,
	Colors:    true,
}

// pillNumericMotion 用于纯计数/数字胶囊文案（如「5 / 12」「12 种」「可升星 2」）：
// 相同字符原位保留，变化的数字按增减方向平滑滚动。
var pillNumericMotion = ui.ContentTransition{
	Numeric:   true,
	Animation: ui.Animation{Spring: ui.SpringOptions{Duration: 260 * time.Millisecond, Bounce: 0.04}},
}

// pillTextMorphMotion 用于结构或时长会变化的胶囊文案（如「目标撑 <1m · 含兜底 14h 45m」）：
// 共用字符平滑滑移至新位置，变化片段柔和交叉淡入淡出，配合 pillButtonMotion 消除宽度与位置跳变。
var pillTextMorphMotion = ui.ContentTransition{
	Morph:     true,
	Animation: ui.Animation{Spring: ui.SpringOptions{Duration: 280 * time.Millisecond, Bounce: 0.04}},
}

func motionPillButton() ui.Element {
	return ui.ButtonBase().Style(
		ui.Animate(pillButtonMotion),
		s.Pressed(s.Scale(0.96)),
		s.Overflow(s.Clip),
	)
}

// 选中块照 main 的 tab-indicator / seg-indicator：240ms
// cubic-bezier(.22, 1, .36, 1)，位置和尺寸一起滑动。
// 选中药丸走 Apple 原生高阻尼无回弹流体曲线（240ms），起停顺滑不抖动。
var selectionPillMotion = ui.Animation{
	Duration: 240 * time.Millisecond,
	Ease:     ui.CubicBezier(.2, 0, 0, 1),
}

// 设置里的分段块是 280ms pane-ease。
var settingsSegmentMotion = ui.Animation{
	Duration: 280 * time.Millisecond,
	Ease:     ui.CubicBezier(.22, .8, .24, 1),
}

// 下拉弹层动效（参考 Cloudy 账户卡片）：
// 外层玻璃框走带轻微弹性的物理弹簧曲线（340ms, Bounce 0.12），不挂 Blur 以免开离屏层导致
// Liquid Glass 采样到透明黑底闪暗；Blur 只挂在玻璃内部的菜单内容层上，实现真正的「玻璃长出 + 内容渐清」。
// 参照体力胶囊的「液态玻璃气泡从按钮长出/缩回」：外层玻璃壳走纯 Pose 物理弹簧，
// 内层菜单内容用 .Cache() 错峰淡入/先退场，避免缩放过程内容模糊或掉帧。
var popoverMotion = &ui.Transition{
	Animation:    ui.Animation{Spring: ui.SpringOptions{Duration: 360 * time.Millisecond, Bounce: 0.10}},
	Pose:         true,
	ExitDuration: 260 * time.Millisecond,
	ExitEase:     ui.CubicBezier(.32, 0, .2, 1),
}

var popoverContentMotion = &ui.Transition{
	Animation:    ui.Animation{Duration: 180 * time.Millisecond, Delay: 45 * time.Millisecond, Ease: ui.EaseOut},
	Opacity:      true,
	ExitDuration: 180 * time.Millisecond,
	ExitEase:     ui.CubicBezier(.4, 0, 1, 1),
}

func popoverEnter(up bool) []s.Attr {
	return popoverMotionAttrs(up, true)
}

func popoverMotionAttrs(up, enter bool) []s.Attr {
	travel := float32(-24)
	origin := float32(0)
	if up {
		travel = 24
		origin = 1
	}
	attrs := []s.Attr{
		ui.Animate(popoverMotion),
		s.Origin(0.5, origin),
		s.Exit(s.Translate(0, travel), s.Scale(0.06)),
	}
	if enter {
		attrs = append(attrs, s.Enter(s.Translate(0, travel), s.Scale(0.06)))
	}
	return attrs
}

type anchoredPopoverLayout struct {
	px, py, shiftX, shiftY, scale float32
	alignStart                    bool
	ready                         bool
}

func (a *nativeApp) popoverLayout(key string) *anchoredPopoverLayout {
	if a.popoverLayouts == nil {
		a.popoverLayouts = map[string]*anchoredPopoverLayout{}
	}
	l := a.popoverLayouts[key]
	if l == nil {
		l = &anchoredPopoverLayout{}
		a.popoverLayouts[key] = l
	}
	return l
}

func (a *nativeApp) prepareAnchoredPopover(l *anchoredPopoverLayout, anchor ui.Element, panelW, panelH float32) {
	if l == nil {
		return
	}
	var width, height float32
	if a.win != nil {
		w, h := a.win.ContentSize()
		width, height = float32(w), float32(h)
	}
	originBounds := anchor.Bounds()
	if originBounds.W <= 0 || originBounds.H <= 0 {
		if l.ready {
			return
		}
		l.px, l.py, l.shiftX, l.shiftY, l.scale = 8, 8, 0, 0, 0.06
		l.ready = true
		return
	}
	px := originBounds.X + originBounds.W/2 - panelW/2
	if l.alignStart {
		px = originBounds.X
	}
	if width > 0 && px+panelW > width-8 {
		px = width - panelW - 8
	}
	if px < 8 {
		px = 8
	}
	py := originBounds.Y + originBounds.H + 5
	if height > 0 && py+panelH > height-8 && originBounds.Y-panelH-5 >= 8 {
		py = originBounds.Y - panelH - 5
	}
	l.px = px
	l.py = py
	if l.alignStart {
		l.shiftX = (originBounds.X + min32(originBounds.W, panelW)/2) - (px + panelW/2)
	} else {
		l.shiftX = (originBounds.X + originBounds.W/2) - (px + panelW/2)
	}
	l.shiftY = (originBounds.Y + originBounds.H/2) - (py + panelH/2)
	rawScale := min32(originBounds.W/panelW, originBounds.H/panelH)
	l.scale = min32(max32(rawScale, 0.06), 1)
	l.ready = true
}

func (a *nativeApp) anchoredPopoverDialog(anchor ui.Element, open *ui.Signal[bool], layout *anchoredPopoverLayout, label string, panelW, panelH float32, shouldEnter func() bool, content func()) {
	ui.DialogBase(open, func(backdrop, panel ui.Element) {
		if layout != nil && !layout.ready {
			a.prepareAnchoredPopover(layout, anchor, panelW, panelH)
		}
		var px, py, shiftX, shiftY float32
		scale := float32(0.06)
		if layout != nil {
			px, py, shiftX, shiftY, scale = layout.px, layout.py, layout.shiftX, layout.shiftY, layout.scale
		}
		backdrop.Style(s.Background(s.Transparent), s.Padding(0), s.Align(s.Start), s.Justify(s.Start))
		attrs := []s.Attr{
			s.Position(s.Absolute), s.Left(px), s.Top(py),
			s.Width(panelW), s.MaxWidth(panelW),
			s.Padding(0), s.Background(s.Transparent), s.BorderWidth(0),
			ui.Animate(settingsGrowMotion),
			s.Exit(s.Translate(shiftX, shiftY), s.Scale(scale)),
		}
		if shouldEnter == nil || shouldEnter() {
			attrs = append(attrs, s.Enter(s.Translate(shiftX, shiftY), s.Scale(scale)))
		}
		panel.Style(attrs...).Label(label).Children(content)
	})
}

// glassPopoverCard 是下拉菜单共用的 Liquid Glass 卡片外壳：
// 外层玻璃壳由调用方通过 popoverEnter / popoverMotionAttrs 做物理弹簧缩放，内层内容缓存子树错峰淡入。
func (a *nativeApp) glassPopoverCard(width, gap float32, body func()) {
	a.glassPopoverCardAnimated(width, gap, true, body)
}

func (a *nativeApp) glassPopoverCardAnimated(width, gap float32, animate bool, body func()) {
	spec := a.glassPopoverSpec()
	ui.Column().Style(
		s.Width(width), s.Padding(5), s.Margin(4, 0, 0, 0), s.Radius(16),
		s.BorderWidth(0.5), s.BorderColor(spec.border), s.Overflow(s.Clip), s.Shadow(spec.shadow),
	).Material(spec.material).Children(func() {
		attrs := []s.Attr{s.Width(s.Fill), s.Gap(gap)}
		if animate {
			attrs = append(attrs,
				ui.Animate(popoverContentMotion),
				s.Enter(s.Opacity(0)),
				s.Exit(s.Opacity(0)),
			)
		}
		ui.Column().Style(attrs...).Cache().Children(body)
	})
}

var (
	primaryButtonHover  = s.Hex("#922437")
	pillIndicatorShadow = s.BoxShadow{X: 0, Y: 1, Blur: 3, Spread: 0, Color: s.RGBA(21, 21, 34, 0.08)}

	dialogBackdropMotion = &ui.Transition{
		Animation:    ui.Animation{Duration: 160 * time.Millisecond, Ease: ui.EaseOut},
		Opacity:      true,
		ExitDuration: 150 * time.Millisecond,
		ExitEase:     ui.CubicBezier(.4, 0, 1, 1),
	}
	dialogPanelMotion = &ui.Transition{
		Animation:    ui.Animation{Duration: 200 * time.Millisecond, Ease: ui.CubicBezier(.22, 1, .36, 1)},
		Pose:         true,
		Opacity:      true,
		ExitDuration: 160 * time.Millisecond,
		ExitEase:     ui.CubicBezier(.4, 0, 1, 1),
	}
	switchTrackMotion = &ui.Transition{
		Animation: ui.Animation{Duration: 200 * time.Millisecond, Ease: ui.EaseOut},
		Pose:      true,
	}
)

func styleDialogBackdrop(backdrop ui.Element) {
	backdrop.Style(
		s.Background(s.RGBA(15, 18, 28, 0.18)),
		ui.Animate(dialogBackdropMotion),
		s.Enter(s.Opacity(0)),
		s.Exit(s.Opacity(0)),
	)
}

func (a *nativeApp) styleGlassDialogBackdrop(backdrop ui.Element) {
	bg := s.RGBA(15, 18, 28, 0.18)
	if a.dark {
		bg = s.RGBA(0, 0, 0, 0.36)
	}
	backdrop.Style(
		s.Background(bg),
		ui.Animate(dialogBackdropMotion),
		s.Enter(s.Opacity(0)),
		s.Exit(s.Opacity(0)),
	)
}

// applyGlassDialogSurface 给弹窗主体套上统一的 Liquid Glass 外壳。
func (a *nativeApp) applyGlassDialogSurface(el ui.Element, radius float32) ui.Element {
	spec := a.glassModalSpec()
	return el.Style(
		s.BorderWidth(1), s.BorderColor(spec.border),
		s.Radius(radius), s.Overflow(s.Clip),
		s.Shadow(spec.shadow),
	).Material(spec.material)
}

func styleDialogPanelMotion(panel ui.Element) {
	panel.Style(
		ui.Animate(dialogPanelMotion),
		s.Enter(s.Opacity(0), s.Translate(0, 6), s.Scale(0.98)),
		s.Exit(s.Opacity(0), s.Translate(0, 6), s.Scale(0.98)),
	)
}

// dialogGrowAnchor 记录 iOS 风格「从按钮真实形状形变展开/缩回按钮」的锚点几何参数。
type dialogGrowAnchor struct {
	shiftX  float32
	shiftY  float32
	scale   float32
	originW float32
	originH float32
	originR float32
	hasRect bool
	morph   *ui.Animated
}

var (
	iosDialogGrowMotion = &ui.Transition{
		Animation:    ui.Animation{Duration: 460 * time.Millisecond, Ease: ui.CubicBezier(.28, .82, .22, 1)},
		Pose:         true,
		ExitDuration: 300 * time.Millisecond,
		ExitEase:     ui.CubicBezier(.42, 0, .2, 1),
	}
	iosDialogBodyFadeMotion = &ui.Transition{
		Animation:    ui.Animation{Duration: 220 * time.Millisecond, Delay: 120 * time.Millisecond, Ease: ui.EaseOut},
		Opacity:      true,
		ExitDuration: 90 * time.Millisecond,
		ExitEase:     ui.CubicBezier(.4, 0, 1, 1),
	}
)

func (a *nativeApp) prepareDialogGrow(g *dialogGrowAnchor, anchor ui.Element, panelW, panelH float32) {
	if g == nil {
		return
	}
	g.shiftX, g.shiftY, g.scale = 0, 0, 0.94
	g.originW, g.originH, g.originR, g.hasRect = 0, 0, 0, false
	if a.win == nil || panelW <= 0 || panelH <= 0 {
		return
	}
	width, height := a.win.ContentSize()
	bounds := anchor.Bounds()
	if width > 0 && height > 0 && bounds.W > 0 && bounds.H > 0 {
		g.shiftX = bounds.X + bounds.W/2 - float32(width)/2
		g.shiftY = bounds.Y + bounds.H/2 - float32(height)/2
		g.originW = bounds.W
		g.originH = bounds.H
		g.originR = min32(bounds.H/2, 18)
		g.hasRect = true
		scale := min32(bounds.W/panelW, bounds.H/panelH)
		g.scale = min32(max32(scale, 0.08), 1)
	}
}

func (a *nativeApp) anchoredDialog(open *ui.Signal[bool], g *dialogGrowAnchor, radius float32, panelW, panelH func() float32, render func(panel ui.Element)) {
	a.anchoredDialogWithCache(open, g, radius, panelW, panelH, true, render)
}

// anchoredDialogUncached 与 anchoredDialog 相同，但弹窗内容不整体进离屏缓存层：
// 用于高度会随页签/内容伸缩的弹窗——缓存层尺寸每帧变化会触发整层重绘，切页签时掉帧。
func (a *nativeApp) anchoredDialogUncached(open *ui.Signal[bool], g *dialogGrowAnchor, radius float32, panelW, panelH func() float32, render func(panel ui.Element)) {
	a.anchoredDialogWithCache(open, g, radius, panelW, panelH, false, render)
}

func (a *nativeApp) anchoredDialogWithCache(open *ui.Signal[bool], g *dialogGrowAnchor, radius float32, panelW, panelH func() float32, cacheBody bool, render func(panel ui.Element)) {
	if g != nil && g.morph == nil {
		g.morph = ui.NewAnimated(0, ui.Animation{
			Duration: 460 * time.Millisecond,
			Ease:     ui.CubicBezier(.28, .82, .22, 1),
		})
	}
	if g != nil && g.morph != nil {
		wasOpen := false
		ui.Effect(func() {
			isOpen := open.Get()
			if isOpen && !wasOpen {
				// 前段缓动更柔和（460ms），让按钮真实轮廓有清晰可见的舒展过程，末段带极轻弹性收稳。
				g.morph.Jump(0)
				g.morph.Play([]ui.Keyframe{
					{At: 0, Value: 0},
					{At: 340 * time.Millisecond, Value: 1.012, Ease: ui.CubicBezier(.28, .82, .22, 1)},
					{At: 460 * time.Millisecond, Value: 1, Ease: ui.EaseOut},
				})
			} else if !isOpen && wasOpen {
				// 不在 Effect 内读取 g.morph.Get()，避免订阅动画值导致每帧重触发 Play。
				g.morph.Jump(1)
				g.morph.Play([]ui.Keyframe{
					{At: 0, Value: 1},
					{At: 300 * time.Millisecond, Value: 0, Ease: ui.CubicBezier(.42, 0, .2, 1)},
				})
			}
			wasOpen = isOpen
		})
	}

	ui.DialogBase(open, func(backdrop, panel ui.Element) {
		a.styleGlassDialogBackdrop(backdrop)
		canMorph := g != nil && g.hasRect && g.morph != nil && panelW != nil && panelH != nil
		scale := float32(0.94)
		var shiftX, shiftY float32
		if g != nil && g.scale > 0 {
			shiftX, shiftY, scale = g.shiftX, g.shiftY, g.scale
		}

		attrs := []s.Attr{
			s.Padding(0), s.Background(s.Transparent), s.BorderWidth(0),
			ui.Animate(iosDialogGrowMotion),
		}
		if canMorph {
			// iOS 容器形变模式：外层与 morph 使用同步曲线平移中心，真实宽高与圆角由玻璃外壳独立形变。
			attrs = append(attrs,
				s.Align(s.Center), s.Justify(s.Center),
				s.Enter(s.Translate(shiftX, shiftY)),
				s.Exit(s.Translate(shiftX, shiftY)),
			)
		} else {
			attrs = append(attrs,
				s.Enter(s.Translate(shiftX, shiftY), s.Scale(scale)),
				s.Exit(s.Translate(shiftX, shiftY), s.Scale(scale)),
			)
		}
		if panelW != nil {
			attrs = append(attrs, s.Width(panelW))
		}
		if panelH != nil {
			attrs = append(attrs, s.Height(panelH))
		}

		panel.Style(attrs...).Children(func() {
			shellAttrs := []s.Attr{}
			bodyAttrs := []s.Attr{
				ui.Animate(iosDialogBodyFadeMotion),
				s.Enter(s.Opacity(0)),
				s.Exit(s.Opacity(0)),
			}
			if canMorph {
				// 顶边对齐内容，展开时标题栏自然贴顶浮现，不再从中间裁切。
				shellAttrs = append(shellAttrs, s.Align(s.Center), s.Justify(s.Start))
				// 内容层锁定目标尺寸 + NoShrink，避免外壳从按钮形变到卡片期间触发内部文字重排抖动。
				bodyAttrs = append(bodyAttrs, s.Width(panelW), s.Height(panelH), s.NoShrink(true))
			} else {
				if panelW != nil {
					shellAttrs = append(shellAttrs, s.Width(s.Fill))
					bodyAttrs = append(bodyAttrs, s.Width(s.Fill))
				}
				if panelH != nil {
					shellAttrs = append(shellAttrs, s.Height(s.Fill))
					bodyAttrs = append(bodyAttrs, s.Height(s.Fill))
				}
			}

			shell := ui.Column().Style(shellAttrs...)
			shell = a.applyGlassDialogSurface(shell, radius)
			if canMorph {
				originW, originH, originR := g.originW, g.originH, g.originR
				morph := g.morph
				shell = shell.Style(s.Dynamic(func() s.Attr {
					p := morph.Get()
					if p < 0 {
						p = 0
					}
					pc := p
					if pc > 1 {
						pc = 1
					}
					overshoot := p - pc
					// 宽高轻微错峰：宽胶囊按钮先舒展宽度再垂向展开，方钮柔顺绽放，保留按钮轮廓感。
					smooth := pc * pc * (3 - 2*pc)
					lead := pc + 0.14*pc*(1-pc)
					px, py := smooth, smooth
					if originW > originH*1.3 {
						px = lead
						py = smooth
					}
					tw, th := panelW(), panelH()
					w := originW + (tw-originW)*px + tw*overshoot
					h := originH + (th-originH)*py + th*overshoot
					if w < 1 {
						w = 1
					}
					if h < 1 {
						h = 1
					}
					r := originR + (radius-originR)*smooth
					if r < 0 {
						r = 0
					}
					return s.Of(s.Width(w), s.Height(h), s.Radius(r))
				}))
			}

			shell.Children(func() {
				// 玻璃外壳与淡入容器放在 Dynamic 之外，防止弹窗内点击选项触发 invalidate 时重播入场动画。
				body := ui.Column().Style(bodyAttrs...)
				if cacheBody {
					body.Cache()
				}
				body.Children(func() {
					ui.Dynamic(func() {
						_ = a.rev.Get()
						contentAttrs := []s.Attr{}
						if panelW != nil {
							contentAttrs = append(contentAttrs, s.Width(s.Fill))
						}
						if panelH != nil {
							contentAttrs = append(contentAttrs, s.Height(s.Fill))
						}
						content := ui.Column().Style(contentAttrs...)
						render(content)
					})
				})
			})
		})
	})
}

func settingsSegColors(dark bool, pal nativePalette) (track, thumb s.Color) {
	if dark {
		return s.RGBA(255, 255, 255, 0.07), s.RGBA(255, 255, 255, 0.17)
	}
	return s.RGBA(0, 0, 0, 0.055), pal.paper
}

type selectionPillKey string

var pillMountSeq atomic.Uint64

// nextPillMountKey 为局部信号驱动的分段控件/胶囊栏分配本次挂载专属的 Match Key：
// 1. 外层因 a.invalidate() 重建整棵树（含 ScrollView）时，新挂载的药丸拿不到旧树
//    的 Match 记录，直接静态落位，彻底杜绝后台轮询/状态刷新时药丸从窗口外部飞入；
// 2. 组件存活期间点击切换只更新局部 Signal，Match Key 保持不变，首次点击即能命中
//    上一帧记录的真实坐标，丝滑滑向新选项。
func nextPillMountKey(prefix string) string {
	return fmt.Sprintf("%s#%d", prefix, pillMountSeq.Add(1))
}

func (a *nativeApp) selectionPill(key string, radius float32, color s.Color, motion ui.Animation, extra ...s.Attr) ui.Element {
	if a.sidebarToggleSeq > 0 {
		key = fmt.Sprintf("%s@sb%d", key, a.sidebarToggleSeq)
	}
	attrs := []s.Attr{
		s.Position(s.Absolute), s.Left(0), s.Top(0), s.Right(0), s.Bottom(0),
		s.Background(color), s.Radius(radius),
		ui.Animate(&ui.Transition{Animation: motion, Match: selectionPillKey(key)}),
	}
	attrs = append(attrs, extra...)
	return ui.Box().PassThrough(true).Style(attrs...)
}

// selectionPillStatic 是首次挂载用的静态药丸：不做共享元素过渡，
// 免得后出现的控件从窗口原点缩放「飞进来」。
func (a *nativeApp) selectionPillStatic(radius float32, color s.Color, extra ...s.Attr) ui.Element {
	attrs := []s.Attr{
		s.Position(s.Absolute), s.Left(0), s.Top(0), s.Right(0), s.Bottom(0),
		s.Background(color), s.Radius(radius),
	}
	attrs = append(attrs, extra...)
	return ui.Box().PassThrough(true).Style(attrs...)
}

var iconSearch = ui.MustParseSVG([]byte(`<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.75" stroke-linecap="round" stroke-linejoin="round"><circle cx="11" cy="11" r="7"/><path d="M20 20l-3.5-3.5"/></svg>`))

// searchField 是全站统一的桌面搜索框（macOS / Linear 风格）：
// 柔和微灰底 + 极淡描边 + 14px 轻线条淡灰放大镜 + 输入后右侧出现一键清空按钮，
// 并保留整树重建后的焦点恢复。
func (a *nativeApp) searchField(placeholder string, sig *ui.Signal[string], extra ...s.Attr) {
	borderColor := s.RGBA(0, 0, 0, 0.08)
	hoverBorder := s.RGBA(0, 0, 0, 0.16)
	if a.dark {
		borderColor = s.RGBA(255, 255, 255, 0.09)
		hoverBorder = s.RGBA(255, 255, 255, 0.18)
	}
	shellAttrs := []s.Attr{
		s.Height(36), s.Radius(10), s.Padding(0, 8, 0, 11), s.Gap(8),
		s.Align(s.Center), s.Background(a.pal.surface),
		s.BorderWidth(1), s.BorderColor(borderColor),
		s.Hover(s.BorderColor(hoverBorder)),
	}
	shellAttrs = append(shellAttrs, extra...)
	iconColor := s.RGBA(a.pal.muted.R, a.pal.muted.G, a.pal.muted.B, 0.72)
	ui.Row().Style(shellAttrs...).Children(func() {
		ui.Icon(iconSearch).Style(s.Width(14), s.Height(14), s.NoShrink(true), s.TextColor(iconColor))
		el := ui.TextInput(sig).Placeholder(placeholder)
		el.Style(
			s.Grow(1), s.MinWidth(0), s.Height(s.Fill),
			s.Padding(0), s.BorderWidth(0), s.Background(s.Transparent),
			s.FontSize(12.5), s.TextColor(a.pal.ink),
		)
		a.bindSearchInput(placeholder, el)
		ui.Dynamic(func() {
			if sig.Get() != "" {
				clearBtn := closeButton().Label("清空搜索").Style(
					s.Width(20), s.Height(20), s.Radius(10), s.NoShrink(true),
					s.Background(s.Transparent), s.Align(s.Center), s.Justify(s.Center),
					s.Hover(s.Background(a.pal.hover)),
				).Children(func() {
					ui.Icon(iconClose).Style(s.Width(11), s.Height(11), s.TextColor(a.pal.muted))
				})
				clearBtn.OnClick(func() {
					sig.Set("")
				})
			}
		})
	})
}

// searchBox 是加工/仓库工具条里的搜索框：宽度固定，值写回 target。
// 放在工具条而不是单独一行，搜索和设施、品阶这些筛选才在同一个区域里。
func (a *nativeApp) searchBox(placeholder string, target *string) {
	sig := ui.NewSignal(*target)
	a.searchField(placeholder, sig, s.Width(220), s.Height(38))
	ui.Effect(func() {
		if v := sig.Get(); v != *target {
			*target = v
			a.invalidateSearch(placeholder)
		}
	})
}

func (a *nativeApp) fmtCount(v float64) string {
	if v == 0 {
		return "0"
	}
	negative := v < 0
	if negative {
		v = -v
	}
	rounded := math.Round(v)
	var text string
	if math.Abs(v-rounded) < 0.05 {
		text = strconv.FormatInt(int64(rounded), 10)
	} else {
		text = strconv.FormatFloat(v, 'f', 1, 64)
	}
	if dot := strings.IndexByte(text, '.'); dot >= 0 {
		head, tail := text[:dot], text[dot:]
		return sign(negative) + thousands(head) + tail
	}
	return sign(negative) + thousands(text)
}

func sign(negative bool) string {
	if negative {
		return "-"
	}
	return ""
}

func thousands(text string) string {
	if len(text) <= 3 {
		return text
	}
	out := make([]byte, 0, len(text)+len(text)/3)
	first := len(text) % 3
	if first == 0 {
		first = 3
	}
	out = append(out, text[:first]...)
	for i := first; i < len(text); i += 3 {
		out = append(out, ',')
		out = append(out, text[i:i+3]...)
	}
	return string(out)
}

func (a *nativeApp) statCard(label, value, sub string) {
	ui.Column().Style(s.MinWidth(132), s.Padding(10, 14), s.Gap(1), s.Background(a.pal.paper), s.BorderWidth(1), s.BorderColor(a.pal.line), s.Radius(12)).Children(func() {
		ui.Text(label).Style(s.FontSize(11), s.TextColor(a.pal.muted))
		ui.Text(value).Style(s.FontSize(20), s.FontWeight(s.Bold), s.LineHeight(1.15))
		if sub != "" {
			ui.Text(sub).Style(s.FontSize(10), s.TextColor(a.pal.muted))
		}
	})
}

func (a *nativeApp) chip(label string, selected bool, extra string, action func()) {
	bg := a.pal.surface
	text := a.pal.muted
	attrs := []s.Attr{s.Padding(6, 11), s.Radius(8)}
	textAttrs := []s.Attr{s.FontSize(12)}
	if selected {
		bg = a.pal.accentSoft
		text = a.pal.accent
		textAttrs = append(textAttrs, s.FontWeight(s.Bold))
	} else {
		attrs = append(attrs, s.Hover(s.Background(a.pal.hover)))
	}
	attrs = append(attrs, s.Background(bg))
	textAttrs = append(textAttrs, s.TextColor(text))
	b := motionButton().Style(attrs...).Children(func() {
		ui.Text(label).Style(textAttrs...)
	})
	b.OnClick(func() {
		action()
	})
	_ = extra
}

func (a *nativeApp) emptyState(message string) {
	ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
		ui.Column().Style(s.Align(s.Center), s.Gap(6)).Children(func() {
			ui.Text("—").Style(s.FontSize(28), s.TextColor(a.pal.muted))
			ui.Text(message).Style(s.FontSize(13), s.TextColor(a.pal.muted))
		})
	})
}

func (a *nativeApp) notice(message string) {
	ui.Text(message).Style(s.FontSize(12), s.TextColor(a.pal.muted), s.Padding(9, 12), s.Background(a.pal.surface), s.Radius(8))
}

func (a *nativeApp) errorSuffix(err error) string {
	if err == nil {
		return ""
	}
	return " " + err.Error()
}

func (a *nativeApp) detailHeader(iconPath, name, sub, fallback string) {
	ui.Row().Style(s.Width(s.Fill), s.Gap(12), s.Align(s.Start)).Children(func() {
		a.image(iconPath, 60, 60, fallback)
		ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
			ui.Text("详情").Style(s.FontSize(10), s.TextColor(a.pal.muted))
			ui.Text(name).Style(s.FontSize(20), s.FontWeight(s.Bold), s.Ellipsis(name))
			if sub != "" {
				ui.Text(sub).Style(s.FontSize(11), s.TextColor(a.pal.muted))
			}
		})
	})
}

func (a *nativeApp) detailStat(label, value string) {
	ui.Column().Style(s.MinWidth(90), s.Padding(8, 10), s.Gap(1), s.Background(a.pal.surface), s.Radius(9)).Children(func() {
		ui.Text(label).Style(s.FontSize(10), s.TextColor(a.pal.muted))
		ui.Text(value).Style(s.FontSize(13), s.FontWeight(s.Bold), s.Ellipsis(value))
	})
}

func (a *nativeApp) sectionTitle(title, note string) {
	ui.Row().Style(s.Width(s.Fill), s.Align(s.End)).Children(func() {
		ui.Text(title).Style(s.FontSize(16), s.FontWeight(s.Bold))
		ui.Box().Style(s.Grow(1))
		if note != "" {
			ui.Text(note).Style(s.FontSize(11), s.TextColor(a.pal.muted))
		}
	})
}

func (a *nativeApp) tag(text string, quiet bool) {
	bg := a.pal.surface
	color := a.pal.muted
	if !quiet {
		bg = a.pal.accentSoft
		color = a.pal.accent
	}
	ui.Box().Style(s.Padding(3, 6), s.Background(bg), s.Radius(5)).Children(func() {
		ui.Text(text).Style(s.FontSize(10), s.TextColor(color))
	})
}

func nativeJoin(values []string, sep string) string {
	if len(values) == 0 {
		return ""
	}
	return strings.Join(values, sep)
}

func nativeFloat(value float64) string {
	if value == math.Trunc(value) {
		return fmt.Sprintf("%.0f", value)
	}
	return fmt.Sprintf("%.1f", value)
}

// --- 统一基础组件库（供全站页面渐进复用） ---

type uiBtnVariant int

const (
	uiBtnSecondary uiBtnVariant = iota
	uiBtnPrimary
	uiBtnGhost
	uiBtnDanger
)

type uiBtnSize int

const (
	uiBtnMD uiBtnSize = iota
	uiBtnSM
	uiBtnLG
)

func (a *nativeApp) uiButton(label string, variant uiBtnVariant, size uiBtnSize, onClick func()) ui.Element {
	var h, padX, fontSize, radius float32
	switch size {
	case uiBtnSM:
		h, padX, fontSize, radius = 28, 10, 12, 7
	case uiBtnLG:
		h, padX, fontSize, radius = 38, 16, 13.5, 9
	default:
		h, padX, fontSize, radius = 32, 13, 12.5, radiusControl
	}

	bg, hoverBG, fg := a.pal.surface, a.pal.hover, a.pal.ink
	borderColor := a.pal.line
	borderWidth := float32(1)
	weight := s.Medium
	switch variant {
	case uiBtnPrimary:
		bg, hoverBG, fg = a.pal.accentFill, primaryButtonHover, s.Hex("#ffffff")
		borderWidth = 0
		weight = s.Bold
	case uiBtnGhost:
		bg, hoverBG, fg = s.Transparent, a.pal.hover, a.pal.muted
		borderWidth = 0
	case uiBtnDanger:
		bg, hoverBG, fg = a.pal.dangerSoft, a.pal.dangerSoft, a.pal.danger
		borderColor = s.RGBA(a.pal.danger.R, a.pal.danger.G, a.pal.danger.B, 0.28)
		weight = s.Bold
	}

	attrs := []s.Attr{
		s.Height(h), s.Padding(0, padX), s.Radius(radius),
		s.Background(bg), s.Align(s.Center), s.Justify(s.Center), s.NoShrink(true),
		s.Hover(s.Background(hoverBG)),
	}
	if borderWidth > 0 {
		attrs = append(attrs, s.BorderWidth(borderWidth), s.BorderColor(borderColor))
	}
	b := motionButton().Label(label).Style(attrs...).Children(func() {
		ui.Text(label).Style(s.FontSize(fontSize), s.FontWeight(weight), s.TextColor(fg), s.NoWrap(true))
	})
	if onClick != nil {
		b.OnClick(onClick)
	}
	return b
}

type uiBadgeTone int

const (
	uiBadgeNeutral uiBadgeTone = iota
	uiBadgeAccent
	uiBadgeSuccess
	uiBadgeWarn
	uiBadgeDanger
	uiBadgeInfo
	uiBadgeGold
)

func (a *nativeApp) uiBadge(text string, tone uiBadgeTone) {
	bg, fg := a.pal.surface, a.pal.muted
	switch tone {
	case uiBadgeAccent:
		bg, fg = a.pal.accentSoft, a.pal.accent
	case uiBadgeSuccess:
		bg, fg = a.pal.successSoft, a.pal.success
	case uiBadgeWarn:
		bg, fg = a.pal.warnSoft, a.pal.warn
	case uiBadgeDanger:
		bg, fg = a.pal.dangerSoft, a.pal.danger
	case uiBadgeInfo:
		bg, fg = a.pal.infoSoft, a.pal.info
	case uiBadgeGold:
		bg, fg = a.pal.goldSoft, a.pal.gold
	}
	ui.Box().Style(s.Padding(2.5, 7), s.Radius(6), s.Background(bg), s.NoShrink(true)).Children(func() {
		ui.Text(text).Style(s.FontSize(11), s.FontWeight(s.Bold), s.TextColor(fg), s.NoWrap(true))
	})
}

type uiSegmentItem struct {
	Key   string
	Label string
}

func (a *nativeApp) uiSegmented(pillKey string, items []uiSegmentItem, activeKey string, onSelect func(string)) {
	track, thumb := settingsSegColors(a.dark, a.pal)
	scopedPillKey := fmt.Sprintf("%s@%.0f", pillKey, a.contentWidth())
	ui.Row().Style(s.Background(track), s.Radius(10), s.Padding(3), s.Gap(2), s.Align(s.Center), s.NoShrink(true)).Children(func() {
		for _, item := range items {
			it := item
			selected := it.Key == activeKey
			fg := a.pal.muted
			textAttrs := []s.Attr{s.Position(s.Relative), s.ZIndex(2), s.FontSize(12.5), s.NoWrap(true)}
			if selected {
				fg = a.pal.ink
				textAttrs = append(textAttrs, s.FontWeight(s.Bold))
			} else {
				textAttrs = append(textAttrs, s.FontWeight(s.Medium))
			}
			textAttrs = append(textAttrs, s.TextColor(fg))

			btnStyle := []s.Attr{s.Position(s.Relative), s.Padding(5, 11), s.Radius(7), s.Background(s.Transparent), s.NoShrink(true)}
			if selected {
				btnStyle = append(btnStyle, s.ZIndex(1))
			} else {
				btnStyle = append(btnStyle, s.Hover(s.TextColor(a.pal.ink)))
			}
			b := ui.ButtonBase().Label(it.Label).Style(btnStyle...).Children(func() {
				if selected {
					a.selectionPill(scopedPillKey, 7, thumb, selectionPillMotion, s.ZIndex(0), s.Shadow(pillIndicatorShadow))
				}
				ui.Text(it.Label).Style(textAttrs...)
			})
			if onSelect != nil {
				b.OnClick(func() { onSelect(it.Key) })
			}
		}
	})
}

func (a *nativeApp) uiStatusDot(color s.Color, size float32) {
	ui.Box().Style(s.Width(size), s.Height(size), s.Radius(radiusPill), s.NoShrink(true), s.Background(color))
}
