package app

import (
	"math"
	"time"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	hudwin "kogyokubox/internal/hud"
)

func (a *nativeApp) ensureHUDWindow() *mygo.Window {
	hud := a.hud
	if hud == nil {
		a.initPluginHUD()
		hud = a.hud
	}
	if hud.win != nil {
		return hud.win
	}
	win := mygo.NewWindow(mygo.WindowOptions{
		Title:             "小玉 HUD",
		Panel:             true,
		Width:             hudCanvasW,
		Height:            hudCanvasH,
		Frameless:         true,
		Transparent:       true,
		DisableShadow:     true,
		DisableResize:     true,
		DisableFocus:      true,
		IgnoreMouseEvents: false,
		AlwaysOnTop:       true,
		Hidden:            true,
		BackgroundColor:   "transparent",
		Content:           ui.View(a.hudView),
	})
	hud.win = win
	hud.winW, hud.winH = hudCanvasW, hudCanvasH
	win.SetAlwaysOnTop(true)
	a.syncHUDInputRegion()
	win.OnMove(func() {
		a.onHUDMoved()
	})
	return win
}

func hudPillLeft(width float64) float64 {
	left := (float64(hudCanvasW) - width) / 2
	if left < 0 {
		return 0
	}
	return left
}

func hudDragInputRect(pillLeft, height int) mygo.Rectangle {
	return mygo.Rectangle{X: pillLeft, Y: hudPillTop, Width: hudDragHitW, Height: height}
}

func (a *nativeApp) syncHUDInputRegion() {
	hud := a.hud
	if hud == nil || hud.win == nil {
		return
	}
	w, h := hud.wSpring.pos, hud.hSpring.pos
	if w <= 0 || h <= 0 {
		w, h, _ = hudTargetGeometry(hud.model)
	}
	left := int(math.Round(hudPillLeft(w)))
	hud.win.SetInputRegion([]mygo.Rectangle{hudDragInputRect(left, int(math.Round(h)))})
}

func (a *nativeApp) onHUDMoved() {
	hud := a.hud
	if hud == nil || hud.win == nil || !hud.shown || hud.placing {
		return
	}
	x, y := hud.win.Position()
	a.settings.HUDX = &x
	a.settings.HUDY = &y
	a.refreshHUDBackdrop()
	if hud.savePos != nil {
		hud.savePos.Stop()
	}
	hud.savePos = time.AfterFunc(300*time.Millisecond, func() {
		if a.win == nil {
			return
		}
		a.win.Update(func() {
			_ = (SettingsService{}).Save(a.settings)
		})
	})
}

func (a *nativeApp) resetHUDPosition() {
	hud := a.hud
	if hud != nil && hud.savePos != nil {
		hud.savePos.Stop()
		hud.savePos = nil
	}
	a.settings.HUDX = nil
	a.settings.HUDY = nil
	_ = (SettingsService{}).Save(a.settings)
	if hud == nil || hud.win == nil {
		return
	}
	a.placeHUDWindow(a.hudGamePID())
	a.refreshHUDBackdrop()
}

func (a *nativeApp) showHUDWindow(pid uint32) {
	win := a.ensureHUDWindow()
	if win == nil {
		return
	}
	a.placeHUDWindow(pid)
	if !a.hud.shown {
		win.ShowInactive()
		hudwin.StyleWindow(win.NativeHandle())
		a.hud.shown = true
		a.startHUDBackdropLoop()
	}
	a.hud.rev.Update(func(v int) int { return v + 1 })
}

// placeHUDWindow 保持固定透明画布尺寸（窗口已启用 DisableResize 走纯 WS_POPUP
// 无边框全透明 DirectComposition 通道），仅同步位置与拖拽把手的输入区域。
func (a *nativeApp) placeHUDWindow(pid uint32) {
	win := a.hud.win
	if win == nil {
		return
	}
	x, y := a.hudPosition(pid, hudCanvasW, hudCanvasH)
	a.hud.placing = true
	win.SetSize(hudCanvasW, hudCanvasH)
	a.hud.winW, a.hud.winH = hudCanvasW, hudCanvasH
	win.SetPosition(x, y)
	a.hud.lastX, a.hud.lastY = x, y
	a.syncHUDInputRegion()
	a.hud.placing = false
}

func (a *nativeApp) hideHUDWindow() {
	hud := a.hud
	if hud == nil || hud.win == nil {
		return
	}
	a.stopHUDBackdropLoop()
	hud.animating = false
	hud.animGen++
	if hud.shown {
		hud.win.Hide()
		hud.shown = false
	}
}

// closeHUDWindow 在退出小玉主窗口时彻底销毁 HUD 浮窗、停掉轮询与热键。
func (a *nativeApp) closeHUDWindow() {
	hud := a.hud
	if hud == nil {
		return
	}
	a.stopHUDWatch()
	a.stopHUDBackdropLoop()
	hud.visible = false
	hud.animating = false
	hud.animGen++
	if hud.savePos != nil {
		hud.savePos.Stop()
		hud.savePos = nil
	}
	if hud.hotkey != "" {
		mygo.GlobalShortcut.Unregister(hud.hotkey)
	}
	if hud.win != nil {
		win := hud.win
		hud.win = nil
		hud.shown = false
		win.Hide()
		win.Close()
	}
}

func (a *nativeApp) hudPosition(pid uint32, width, height int) (int, int) {
	displays := mygo.Screen.Displays()
	areas := make([]mygo.Rectangle, 0, len(displays))
	var targetArea mygo.Rectangle
	var targetBounds mygo.Rectangle
	foundTarget := false
	monitor, relX, relY, clientW, clientH, hasClient := hudwin.GameWindowMetrics(pid)
	for _, d := range displays {
		if d.WorkArea.Width > 0 && d.WorkArea.Height > 0 {
			areas = append(areas, d.WorkArea)
		}
		if monitor != 0 && d.ID == int64(monitor) {
			targetArea = d.WorkArea
			targetBounds = d.Bounds
			foundTarget = true
		}
	}
	if !foundTarget {
		x, y, w, h, ok := primaryHUDWorkAreaFrom(displays)
		if ok {
			targetArea = mygo.Rectangle{X: x, Y: y, Width: w, Height: h}
			targetBounds = targetArea
			foundTarget = true
		}
	}
	if a.settings.HUDX != nil && a.settings.HUDY != nil {
		if len(areas) == 0 {
			return *a.settings.HUDX, *a.settings.HUDY
		}
		return clampHUDPosition(*a.settings.HUDX, *a.settings.HUDY, width, height, areas, targetArea)
	}
	if !foundTarget || targetArea.Width <= 0 || targetArea.Height <= 0 {
		return targetArea.X, targetArea.Y
	}
	// 默认优先贴在游戏主窗口纯画面客户区的顶部正中间（多屏异构 DPI 下按显示器原点换算），
	// 扣除画布内 hudPillTop 偏移后，胶囊视觉顶边仍精确停在距游戏顶边 14px 处。
	const hudTopMargin = 14 - hudPillTop
	anchor := targetArea
	if hasClient && clientW > 0 && clientH > 0 {
		anchor = mygo.Rectangle{
			X:      targetBounds.X + relX,
			Y:      targetBounds.Y + relY,
			Width:  clientW,
			Height: clientH,
		}
	}
	if anchor.Width <= 0 || anchor.Height <= 0 {
		return anchor.X, anchor.Y
	}
	left := anchor.X + (anchor.Width-width)/2
	top := anchor.Y + hudTopMargin
	if foundTarget && targetArea.Width > 0 && targetArea.Height > 0 {
		return clampHUDPosition(left, top, width, height, areas, targetArea)
	}
	return left, top
}

// clampHUDPosition 将持久化坐标限制在当前可见显示器工作区内，避免换屏或降分辨率后 HUD 掉出屏幕外。
func clampHUDPosition(x, y, width, height int, areas []mygo.Rectangle, fallback mygo.Rectangle) (int, int) {
	target := fallback
	for _, area := range areas {
		if area.Width <= 0 || area.Height <= 0 {
			continue
		}
		cx := x + width/2
		cy := y + height/2
		if cx >= area.X && cx < area.X+area.Width && cy >= area.Y && cy < area.Y+area.Height {
			target = area
			break
		}
	}
	if target.Width <= 0 || target.Height <= 0 {
		if len(areas) == 0 {
			return x, y
		}
		target = areas[0]
	}
	maxX := target.X + target.Width - width
	if maxX < target.X {
		maxX = target.X
	}
	maxY := target.Y + target.Height - height
	if maxY < target.Y {
		maxY = target.Y
	}
	if x < target.X {
		x = target.X
	} else if x > maxX {
		x = maxX
	}
	if y < target.Y {
		y = target.Y
	} else if y > maxY {
		y = maxY
	}
	return x, y
}

func primaryHUDWorkArea() (int, int, int, int, bool) {
	return primaryHUDWorkAreaFrom(mygo.Screen.Displays())
}

func primaryHUDWorkAreaFrom(displays []mygo.Display) (int, int, int, int, bool) {
	for _, d := range displays {
		if d.Primary {
			return int(d.WorkArea.X), int(d.WorkArea.Y), int(d.WorkArea.Width), int(d.WorkArea.Height), true
		}
	}
	if len(displays) > 0 {
		d := displays[0]
		return int(d.WorkArea.X), int(d.WorkArea.Y), int(d.WorkArea.Width), int(d.WorkArea.Height), true
	}
	return 0, 0, 0, 0, false
}

func (a *nativeApp) registerHUDHotkey(acc string) {
	if a.hud == nil || acc == "" {
		return
	}
	if err := mygo.GlobalShortcut.Register(acc, func() { a.togglePluginHUD() }); err != nil {
		a.petPluginMessage = "HUD 热键 " + acc + " 注册失败（可能被占用）：" + err.Error()
		a.invalidate()
	}
}

func (a *nativeApp) pauseHUDHotkey(paused bool) {
	if a.hud == nil || a.hud.hotkey == "" {
		return
	}
	if paused {
		mygo.GlobalShortcut.Unregister(a.hud.hotkey)
		return
	}
	_ = mygo.GlobalShortcut.Register(a.hud.hotkey, func() { a.togglePluginHUD() })
}

func (a *nativeApp) setHUDHotkey(acc string) bool {
	if a.hud == nil || acc == "" || acc == a.hud.hotkey {
		return acc != ""
	}
	old := a.hud.hotkey
	mygo.GlobalShortcut.Unregister(old)
	if err := mygo.GlobalShortcut.Register(acc, func() { a.togglePluginHUD() }); err != nil {
		a.petPluginMessage = "HUD 热键 " + acc + " 注册失败（可能被占用），已恢复 " + old
		_ = mygo.GlobalShortcut.Register(old, func() { a.togglePluginHUD() })
		a.invalidate()
		return false
	}
	a.hud.hotkey = acc
	next := a.settings
	next.HUDHotkey = acc
	a.settings = next
	_ = (SettingsService{}).Save(next)
	a.invalidate()
	return true
}

// ---- 视图 ----

var heroDiamondOutline = ui.MustParseSVG([]byte(`<svg viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linejoin="round"><path d="M8 2.2 13.8 8 8 13.8 2.2 8z"/></svg>`))
var heroDiamondSolid = ui.MustParseSVG([]byte(`<svg viewBox="0 0 16 16" fill="currentColor"><path d="M8 2.2 13.8 8 8 13.8 2.2 8z"/></svg>`))
var hudGripIcon = ui.MustParseSVG([]byte(`<svg viewBox="0 0 16 16" fill="currentColor"><circle cx="5.5" cy="4" r="1.25"/><circle cx="10.5" cy="4" r="1.25"/><circle cx="5.5" cy="8" r="1.25"/><circle cx="10.5" cy="8" r="1.25"/><circle cx="5.5" cy="12" r="1.25"/><circle cx="10.5" cy="12" r="1.25"/></svg>`))
var hudMessageIcon = ui.MustParseSVG([]byte(`<svg viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.35" stroke-linecap="round" stroke-linejoin="round"><path d="M2.6 3.6h10.8a1 1 0 0 1 1 1v5.4a1 1 0 0 1-1 1H7.2l-3 2.5v-2.5H2.6a1 1 0 0 1-1-1V4.6a1 1 0 0 1 1-1z"/><path d="M4.7 6h6.6M4.7 8.3h4.4"/></svg>`))

type hudGlassPalette struct {
	tint         s.Color
	clarity      float32
	border       s.Color
	topHighlight s.Color
	shadow       s.BoxShadow
	grip         s.Color
	gripHover    s.Color
	iconColor    s.Color
	mainText     s.Color
	subText      s.Color
	badgeBG      s.Color
	badgeBorder  s.Color
	badgeText    s.Color
}
