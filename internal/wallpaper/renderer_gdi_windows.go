//go:build windows

package wallpaper

import (
	"errors"
	"fmt"
	"math"
	"runtime"
	"syscall"
	"unsafe"
)

const (
	maxSoftWidth  = 480
	maxSoftHeight = 270

	srcCopy      = 0x00CC0020
	colorOnColor = 3
	dibRGBColors = 0
	biRGB        = 0

	transparentBk = 1

	dtLeft      = 0x00000000
	dtTop       = 0x00000000
	dtWordBreak = 0x00000010
	dtNoPrefix  = 0x00000800

	fwSemibold       = 600
	defaultCharset   = 1
	clearTypeQuality = 5

	glowRadius = 1.25
)

var strHudFontFace = mustUTF16("Microsoft YaHei UI")

type bitmapInfoHeader struct {
	biSize          uint32
	biWidth         int32
	biHeight        int32
	biPlanes        uint16
	biBitCount      uint16
	biCompression   uint32
	biSizeImage     uint32
	biXPelsPerMeter int32
	biYPelsPerMeter int32
	biClrUsed       uint32
	biClrImportant  uint32
}

type bitmapInfo struct {
	bmiHeader bitmapInfoHeader
	bmiColors [3]uint32
}

// renderHUD 是传给内置测试渲染器的一帧状态信息。
type renderHUD struct {
	SceneID     string
	AccentTheme string
	FPS         float64
	Topology    WorkerTopology
	Monitor     MonitorInfo
	PointerX    float32
	PointerY    float32
	Pressed     bool
}

// gdiRenderer 是纯 Go + Win32 GDI 的低分辨率软渲染 + 高清 HUD 文本双缓冲渲染器。
type gdiRenderer struct {
	hwnd          uintptr
	width, height int32
	softW, softH  int32

	softDC        uintptr
	softBitmap    uintptr
	oldSoftBitmap uintptr
	softPixels    []uint32

	stageDC        uintptr
	stageBitmap    uintptr
	oldStageBitmap uintptr
	hFont          uintptr
	oldFont        uintptr

	elapsed float64
	glowX   float64
	glowY   float64
	glowSet bool

	prevPressed  bool
	holdTime     float64
	rippleActive bool
	rippleAge    float64

	// 复用的每帧预计算缓冲，避免高频分配
	rowV     []float64
	rowR     []float64
	rowG     []float64
	rowB     []float64
	colNormX []float64
	rowNormY []float64
	colC1    []float64
	colInvW1 []float64
	colAmp1  []float64
	colC2    []float64
	colInvW2 []float64
	colAmp2  []float64

	panelW  int
	panelH  int
	panelFX []float64
	panelFY []float64
}

func newGDIRenderer(hwnd uintptr, width, height int32) (*gdiRenderer, error) {
	if hwnd == 0 {
		return nil, errors.New("wallpaper: 新建 GDI 渲染器失败: HWND 为空")
	}
	if width <= 0 || height <= 0 {
		return nil, fmt.Errorf("wallpaper: 新建 GDI 渲染器失败: 无效尺寸 %dx%d", width, height)
	}
	r := &gdiRenderer{hwnd: hwnd, width: width, height: height}
	if err := r.initResources(); err != nil {
		r.releaseResources()
		return nil, err
	}
	return r, nil
}

// Resize 按新尺寸重建 GDI 缓冲，保留动画时间与指针平滑状态。
func (r *gdiRenderer) Resize(width, height int32) error {
	if r == nil {
		return errors.New("wallpaper: nil GDI 渲染器")
	}
	if width <= 0 || height <= 0 {
		return fmt.Errorf("wallpaper: GDI 渲染器无效尺寸 %dx%d", width, height)
	}
	r.releaseResources()
	r.width = width
	r.height = height
	if err := r.initResources(); err != nil {
		r.releaseResources()
		return err
	}
	return nil
}

func (r *gdiRenderer) initResources() error {
	scale := 1.0
	if s := float64(maxSoftWidth) / float64(r.width); s < scale {
		scale = s
	}
	if s := float64(maxSoftHeight) / float64(r.height); s < scale {
		scale = s
	}
	if scale <= 0 {
		scale = 1
	}
	sw := int32(math.Round(float64(r.width) * scale))
	sh := int32(math.Round(float64(r.height) * scale))
	if sw < 1 {
		sw = 1
	}
	if sh < 1 {
		sh = 1
	}
	r.softW = sw
	r.softH = sh

	hdcWindow, _, _ := procGetDC.Call(r.hwnd)
	if hdcWindow == 0 {
		return errors.New("wallpaper: GetDC 失败")
	}
	defer func() {
		_, _, _ = procReleaseDC.Call(r.hwnd, hdcWindow)
	}()

	softDC, _, _ := procCreateCompatibleDC.Call(hdcWindow)
	if softDC == 0 {
		return errors.New("wallpaper: CreateCompatibleDC(soft) 失败")
	}
	r.softDC = softDC

	var bmi bitmapInfo
	bmi.bmiHeader.biSize = uint32(unsafe.Sizeof(bitmapInfoHeader{}))
	bmi.bmiHeader.biWidth = sw
	bmi.bmiHeader.biHeight = -sh // top-down DIB
	bmi.bmiHeader.biPlanes = 1
	bmi.bmiHeader.biBitCount = 32
	bmi.bmiHeader.biCompression = biRGB

	var bits unsafe.Pointer
	softBitmap, _, callErr := procCreateDIBSection.Call(
		hdcWindow,
		uintptr(unsafe.Pointer(&bmi)),
		dibRGBColors,
		uintptr(unsafe.Pointer(&bits)),
		0,
		0,
	)
	runtime.KeepAlive(&bmi)
	if softBitmap == 0 || bits == nil {
		return fmt.Errorf("wallpaper: CreateDIBSection 失败: %s", winErrString(callErr))
	}
	r.softBitmap = softBitmap
	r.softPixels = unsafe.Slice((*uint32)(bits), int(sw*sh))

	oldSoft, _, _ := procSelectObject.Call(softDC, softBitmap)
	r.oldSoftBitmap = oldSoft

	stageDC, _, _ := procCreateCompatibleDC.Call(hdcWindow)
	if stageDC == 0 {
		return errors.New("wallpaper: CreateCompatibleDC(stage) 失败")
	}
	r.stageDC = stageDC

	stageBitmap, _, _ := procCreateCompatibleBitmap.Call(hdcWindow, uintptr(r.width), uintptr(r.height))
	if stageBitmap == 0 {
		return errors.New("wallpaper: CreateCompatibleBitmap 失败")
	}
	r.stageBitmap = stageBitmap

	oldStage, _, _ := procSelectObject.Call(stageDC, stageBitmap)
	r.oldStageBitmap = oldStage

	_, _, _ = procSetStretchBltMode.Call(stageDC, colorOnColor)
	_, _, _ = procSetBrushOrgEx.Call(stageDC, 0, 0, 0)
	_, _, _ = procSetBkMode.Call(stageDC, transparentBk)

	fontPx := r.height / 38
	if fontPx < 14 {
		fontPx = 14
	}
	if fontPx > 34 {
		fontPx = 34
	}
	font, _, _ := procCreateFontW.Call(
		uintptr(-int32(fontPx)),
		0, 0, 0,
		fwSemibold,
		0, 0, 0,
		defaultCharset,
		0, 0,
		clearTypeQuality,
		0,
		uintptr(unsafe.Pointer(strHudFontFace)),
	)
	if font == 0 {
		return errors.New("wallpaper: CreateFontW 失败")
	}
	r.hFont = font
	oldFont, _, _ := procSelectObject.Call(stageDC, font)
	r.oldFont = oldFont

	r.ensureScratch()
	return nil
}

func (r *gdiRenderer) ensureScratch() {
	sw := int(r.softW)
	sh := int(r.softH)

	r.rowV = make([]float64, sh)
	r.rowR = make([]float64, sh)
	r.rowG = make([]float64, sh)
	r.rowB = make([]float64, sh)
	r.rowNormY = make([]float64, sh)

	r.colNormX = make([]float64, sw)
	r.colC1 = make([]float64, sw)
	r.colInvW1 = make([]float64, sw)
	r.colAmp1 = make([]float64, sw)
	r.colC2 = make([]float64, sw)
	r.colInvW2 = make([]float64, sw)
	r.colAmp2 = make([]float64, sw)

	r.panelW = int(float64(sw) * 0.72)
	if r.panelW < 1 {
		r.panelW = 1
	}
	if r.panelW > sw {
		r.panelW = sw
	}
	r.panelH = int(float64(sh) * 0.38)
	if r.panelH < 1 {
		r.panelH = 1
	}
	if r.panelH > sh {
		r.panelH = sh
	}
	r.panelFX = make([]float64, r.panelW)
	r.panelFY = make([]float64, r.panelH)

	fadeStartX := float64(r.panelW) * 0.76
	for x := 0; x < r.panelW; x++ {
		r.panelFX[x] = 1
		if float64(x) > fadeStartX && fadeStartX < float64(r.panelW) {
			r.panelFX[x] = Clamp01((float64(r.panelW) - float64(x)) / (float64(r.panelW) - fadeStartX))
		}
	}
	fadeStartY := float64(r.panelH) * 0.74
	for y := 0; y < r.panelH; y++ {
		r.panelFY[y] = 1
		if float64(y) > fadeStartY && fadeStartY < float64(r.panelH) {
			r.panelFY[y] = Clamp01((float64(r.panelH) - float64(y)) / (float64(r.panelH) - fadeStartY))
		}
	}
}

func (r *gdiRenderer) releaseResources() {
	if r.stageDC != 0 {
		if r.oldFont != 0 {
			_, _, _ = procSelectObject.Call(r.stageDC, r.oldFont)
			r.oldFont = 0
		}
		if r.oldStageBitmap != 0 {
			_, _, _ = procSelectObject.Call(r.stageDC, r.oldStageBitmap)
			r.oldStageBitmap = 0
		}
	}
	if r.softDC != 0 && r.oldSoftBitmap != 0 {
		_, _, _ = procSelectObject.Call(r.softDC, r.oldSoftBitmap)
		r.oldSoftBitmap = 0
	}
	if r.stageDC != 0 {
		_, _, _ = procDeleteDC.Call(r.stageDC)
		r.stageDC = 0
	}
	if r.softDC != 0 {
		_, _, _ = procDeleteDC.Call(r.softDC)
		r.softDC = 0
	}
	if r.hFont != 0 {
		_, _, _ = procDeleteObject.Call(r.hFont)
		r.hFont = 0
	}
	if r.stageBitmap != 0 {
		_, _, _ = procDeleteObject.Call(r.stageBitmap)
		r.stageBitmap = 0
	}
	if r.softBitmap != 0 {
		_, _, _ = procDeleteObject.Call(r.softBitmap)
		r.softBitmap = 0
	}
	r.softPixels = nil
	r.rowV = nil
	r.rowR = nil
	r.rowG = nil
	r.rowB = nil
	r.rowNormY = nil
	r.colNormX = nil
	r.colC1 = nil
	r.colInvW1 = nil
	r.colAmp1 = nil
	r.colC2 = nil
	r.colInvW2 = nil
	r.colAmp2 = nil
	r.panelFX = nil
	r.panelFY = nil
}

// Destroy 严格按配对顺序释放全部 GDI/DC 资源，可重复调用。
func (r *gdiRenderer) Destroy() {
	if r == nil {
		return
	}
	r.releaseResources()
	r.hwnd = 0
}

// Render 渲染一帧：软缓冲极光背景 -> StretchBlt 到高清舞台 -> 绘制 HUD 文字 -> BitBlt 上屏。
func (r *gdiRenderer) Render(dt float64, hud renderHUD) {
	if r == nil || r.softDC == 0 || r.stageDC == 0 || len(r.softPixels) == 0 {
		return
	}
	if dt <= 0 || math.IsNaN(dt) || math.IsInf(dt, 0) {
		dt = 1.0 / 60.0
	}
	if dt > 0.1 {
		dt = 0.1
	}
	r.elapsed += dt

	if !r.glowSet {
		r.glowX = float64(hud.PointerX)
		r.glowY = float64(hud.PointerY)
		r.glowSet = true
	}
	k := SmoothFollow(dt, 9.0)
	r.glowX += (float64(hud.PointerX) - r.glowX) * k
	r.glowY += (float64(hud.PointerY) - r.glowY) * k

	if hud.Pressed && !r.prevPressed {
		r.rippleActive = true
		r.rippleAge = 0
	}
	if r.rippleActive {
		r.rippleAge += dt
		if r.rippleAge > 1.4 {
			r.rippleActive = false
		}
	}
	if hud.Pressed {
		r.holdTime += dt
	} else {
		r.holdTime = 0
	}
	r.prevPressed = hud.Pressed

	palette := ThemePaletteFor(hud.AccentTheme)
	r.renderSoftBuffer(dt, palette, hud)
	r.renderStage(hud, palette)
}

func (r *gdiRenderer) renderSoftBuffer(dt float64, p ThemePalette, hud renderHUD) {
	sw := int(r.softW)
	sh := int(r.softH)
	t := r.elapsed

	for y := 0; y < sh; y++ {
		v := 0.0
		if sh > 1 {
			v = float64(y) / float64(sh-1)
		}
		r.rowV[y] = v
		r.rowNormY[y] = v*2 - 1
		tv := v * v * (3 - 2*v)
		r.rowR[y] = Lerp(float64(p.BaseTop.R), float64(p.BaseBottom.R), tv)
		r.rowG[y] = Lerp(float64(p.BaseTop.G), float64(p.BaseBottom.G), tv)
		r.rowB[y] = Lerp(float64(p.BaseTop.B), float64(p.BaseBottom.B), tv)
	}

	for x := 0; x < sw; x++ {
		u := 0.0
		if sw > 1 {
			u = float64(x) / float64(sw-1)
		}
		r.colNormX[x] = u*2 - 1

		c1 := 0.34 + 0.14*math.Sin(u*3.9+t*0.55) + 0.05*math.Sin(u*7.1-t*0.37+1.2)
		w1 := 0.30 + 0.08*math.Sin(u*2.4+t*0.40+0.6)
		a1 := 0.34 + 0.20*(0.5+0.5*math.Sin(u*2.8+t*0.70+0.5))
		r.colC1[x] = c1
		r.colInvW1[x] = 1.0 / (w1 * w1)
		r.colAmp1[x] = a1

		c2 := 0.66 + 0.12*math.Sin(u*3.1-t*0.42+2.0)
		w2 := 0.26 + 0.07*math.Sin(u*4.7+t*0.33+2.4)
		a2 := 0.26 + 0.18*(0.5+0.5*math.Sin(u*5.3-t*0.52+2.1))
		r.colC2[x] = c2
		r.colInvW2[x] = 1.0 / (w2 * w2)
		r.colAmp2[x] = a2
	}

	aurAR, aurAG, aurAB := float64(p.AuroraA.R), float64(p.AuroraA.G), float64(p.AuroraA.B)
	aurBR, aurBG, aurBB := float64(p.AuroraB.R), float64(p.AuroraB.G), float64(p.AuroraB.B)
	glowR, glowG, glowB := float64(p.Glow.R), float64(p.Glow.G), float64(p.Glow.B)
	accR, accG, accB := float64(p.Accent.R), float64(p.Accent.G), float64(p.Accent.B)

	aspect := float64(r.width) / float64(r.height)
	if aspect <= 0 {
		aspect = 16.0 / 9.0
	}
	invGlowR2 := 1.0 / (glowRadius * glowRadius)
	glowX := r.glowX
	glowY := r.glowY

	pulse := 0.50 + 0.08*math.Sin(t*2.1)
	if hud.Pressed {
		pulse = 0.74 + 0.10*math.Sin(r.holdTime*9.0)
	}

	rippleActive := r.rippleActive
	ringRadius := 0.15 + r.rippleAge*1.25
	ringR2 := ringRadius * ringRadius
	ringBand := 2*ringRadius*(0.13+r.rippleAge*0.10) + 0.04
	invRingBand := 1.0 / ringBand
	ringFade := 0.0
	if rippleActive {
		ringFade = Clamp01(1.0-r.rippleAge/1.4) * 0.85
	}

	pixels := r.softPixels
	idx := 0
	for y := 0; y < sh; y++ {
		v := r.rowV[y]
		ny := r.rowNormY[y]
		baseR := r.rowR[y]
		baseG := r.rowG[y]
		baseB := r.rowB[y]
		for x := 0; x < sw; x++ {
			cr := baseR
			cg := baseG
			cb := baseB

			d1 := v - r.colC1[x]
			q1 := 1 - d1*d1*r.colInvW1[x]
			if q1 > 0 {
				a := q1 * q1 * r.colAmp1[x]
				cr += aurAR * a
				cg += aurAG * a
				cb += aurAB * a
			}

			d2 := v - r.colC2[x]
			q2 := 1 - d2*d2*r.colInvW2[x]
			if q2 > 0 {
				a := q2 * q2 * r.colAmp2[x]
				cr += aurBR * a
				cg += aurBG * a
				cb += aurBB * a
			}

			dx := (r.colNormX[x] - glowX) * aspect
			dy := ny - glowY
			r2 := dx*dx + dy*dy

			qg := 1 - r2*invGlowR2
			if qg > 0 {
				inten := qg * qg * pulse
				cr += glowR * inten
				cg += glowG * inten
				cb += glowB * inten
			}

			if rippleActive {
				diff := r2 - ringR2
				if diff < 0 {
					diff = -diff
				}
				qr := 1 - diff*invRingBand
				if qr > 0 {
					ri := qr * qr * ringFade
					cr += accR * ri
					cg += accG * ri
					cb += accB * ri
				}
			}

			pixels[idx] = 0xFF000000 |
				uint32(clampByte(cr))<<16 |
				uint32(clampByte(cg))<<8 |
				uint32(clampByte(cb))
			idx++
		}
	}

	for y := 0; y < r.panelH && y < sh; y++ {
		fy := r.panelFY[y]
		rowBase := y * sw
		for x := 0; x < r.panelW && x < sw; x++ {
			f := r.panelFX[x] * fy
			if f <= 0 {
				continue
			}
			dark := 1.0 - 0.52*f
			px := pixels[rowBase+x]
			b := float64(px&0xFF) * dark
			g := float64((px>>8)&0xFF) * dark
			rr := float64((px>>16)&0xFF) * dark
			pixels[rowBase+x] = 0xFF000000 |
				uint32(clampByte(rr))<<16 |
				uint32(clampByte(g))<<8 |
				uint32(clampByte(b))
		}
	}
}

func (r *gdiRenderer) renderStage(hud renderHUD, p ThemePalette) {
	_, _, _ = procGdiFlush.Call()
	_, _, _ = procStretchBlt.Call(
		r.stageDC, 0, 0, uintptr(r.width), uintptr(r.height),
		r.softDC, 0, 0, uintptr(r.softW), uintptr(r.softH),
		srcCopy,
	)

	text := buildHUDText(hud)
	pad := r.height / 48
	if pad < 8 {
		pad = 8
	}
	panelRight := int32(float64(r.width) * 0.74)
	if panelRight <= pad*2 {
		panelRight = r.width - pad
	}
	baseRect := Rect{Left: pad, Top: pad, Right: panelRight, Bottom: r.height - pad}
	shadowRect := Rect{Left: pad + 2, Top: pad + 2, Right: panelRight + 2, Bottom: r.height - pad + 2}

	mainColor := BlendColor(ColorRGB{R: 235, G: 240, B: 250}, p.Glow, 0.35)
	drawHUDText(r.stageDC, text, shadowRect, ColorRGB{R: 0, G: 0, B: 0})
	drawHUDText(r.stageDC, text, baseRect, mainColor)

	hdcWindow, _, _ := procGetDC.Call(r.hwnd)
	if hdcWindow == 0 {
		return
	}
	_, _, _ = procBitBlt.Call(
		hdcWindow, 0, 0, uintptr(r.width), uintptr(r.height),
		r.stageDC, 0, 0, srcCopy,
	)
	_, _, _ = procReleaseDC.Call(r.hwnd, hdcWindow)
}

func drawHUDText(dc uintptr, text string, rc Rect, color ColorRGB) {
	u, err := syscall.UTF16FromString(text)
	if err != nil || len(u) == 0 {
		return
	}
	rect := rc
	colorRef := uintptr(uint32(color.R) | uint32(color.G)<<8 | uint32(color.B)<<16)
	_, _, _ = procSetTextColor.Call(dc, colorRef)
	_, _, _ = procDrawTextW.Call(
		dc,
		uintptr(unsafe.Pointer(&u[0])),
		^uintptr(0),
		uintptr(unsafe.Pointer(&rect)),
		uintptr(dtLeft|dtTop|dtWordBreak|dtNoPrefix),
	)
	runtime.KeepAlive(u)
	runtime.KeepAlive(&rect)
}

func buildHUDText(hud renderHUD) string {
	monName := hud.Monitor.Name
	if monName == "" {
		monName = hud.Monitor.ID
	}
	if monName == "" {
		monName = "显示器"
	}
	pressText := "左键未按下"
	if hud.Pressed {
		pressText = "左键按下"
	}
	return fmt.Sprintf(
		"场景: %s    主题: %s\n实时 FPS: %.1f\n拓扑: %s\n显示器: %s  %dx%d    指针: (%+.3f, %+.3f)  %s",
		hud.SceneID,
		hud.AccentTheme,
		hud.FPS,
		hud.Topology.String(),
		monName,
		hud.Monitor.Width,
		hud.Monitor.Height,
		hud.PointerX,
		hud.PointerY,
		pressText,
	)
}
