package app

import (
	"image"
	"math"
	"regexp"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

func (sp *hudSpring) snap(v float64) {
	sp.pos, sp.target, sp.vel = v, v, 0
}

func (sp *hudSpring) step(dt float64) bool {
	if dt <= 0 {
		return false
	}
	if dt > 0.05 {
		dt = 0.05
	}
	const sub = 2
	h := dt / sub
	for i := 0; i < sub; i++ {
		acc := -sp.stiffness*(sp.pos-sp.target) - sp.damping*sp.vel
		sp.vel += acc * h
		sp.pos += sp.vel * h
	}
	if math.Abs(sp.pos-sp.target) < 0.25 && math.Abs(sp.vel) < 1.2 {
		sp.pos = sp.target
		sp.vel = 0
		return false
	}
	return true
}

// 游戏 HUD：灵动岛风格 Liquid Glass 雷达胶囊。
// 静止时窗口严丝合缝紧贴胶囊尺寸（零多余透明长方块轮廓）；
// 状态切换播放 Q 弹弹簧变形时临时使用无边框画布跑 60fps 欠阻尼弹簧，落定后立刻收紧。
type pluginHUD struct {
	app       *nativeApp
	win       *mygo.Window
	rev       *ui.Signal[int]
	morphSig  *ui.Signal[int]
	hotkey    string
	hotkeySig *ui.Signal[ui.KeyShortcut]

	visible         bool // 用户想要的显隐（F8 只改这个，不改设置里的总开关）
	shown           bool // 窗口当前是否真的显示
	placing         bool // 程序主动定位中，忽略本次 OnMove 避免误保存
	watching        bool
	watchGen        uint64
	cachedPID       uint32
	pidCheckedAt    time.Time
	followCheckedAt time.Time
	backdropGen      uint64
	backdropTimer    *time.Timer
	backdrop         *ui.Bitmap
	backdropLuma     float64 // 平滑后的背后画面相对亮度 [0, 1]
	backdropLumaInit bool
	adaptiveDark     bool // 随游戏画面亮度自适应的明暗态（带迟滞防闪烁）
	capturing        bool
	winW, winH       int // 当前窗口实际尺寸
	lastX, lastY    int // 上次由程序放置的窗口坐标，用于检测游戏窗口是否移动
	savePos         *time.Timer
	model           hudModel

	// 灵动岛三轴欠阻尼弹簧：宽略快于高，产生果冻拉伸/挤压肉感。
	springInit bool
	animating  bool
	animGen    uint64
	wSpring    hudSpring
	hSpring    hudSpring
	rSpring    hudSpring
}

// hudViewKind 区分 HUD 正在展示雷达状态还是其他模组上报的消息。
type hudViewKind uint8

const (
	hudKindRadar hudViewKind = iota
	hudKindMessages
)

const (
	hudModeRadar    = "radar"
	hudModeMessages = "messages"
	hudModeAuto     = "auto"
)

type hudModel struct {
	kind       hudViewKind
	game       bool
	plugin     bool
	radar      bool
	pulsing    bool
	pinned     bool
	found      bool
	count      int
	countKnown bool
	countdown  string
	main       string
	badge      string
	sub        string
	// lines 为模组消息模式的逐行文本，首行作为标题显示，最多 hudMsgMaxLines 行。
	lines []string
}

const (
	hudCanvasW       = 496 // 画布宽，为 424px 展开态预留左右 Q 弹过冲与悬浮阴影余量
	hudCanvasH       = 184 // 画布高，为多行模组消息卡片、顶部受光与底部柔散阴影预留高度
	hudPillTop       = 12  // 胶囊距透明画布顶边的偏移，避免顶部环境阴影被窗口边缘裁切
	hudIdleW         = 172 // 待机紧凑小药丸
	hudIdleH         = 36
	hudScanW         = 424 // 脉冲扫描 / 常驻展开横条
	hudScanH         = 38
	hudFoundW        = 424 // 发现特殊奇波大卡（与扫描同宽，避免常驻→发现二次横向弹跳）
	hudFoundH        = 58
	hudMsgW          = 424 // 模组消息卡片宽度
	hudMsgPadY       = 8
	hudMsgTitleH     = 20
	hudMsgLineH      = 17
	hudMsgMaxLines   = 6
	hudMsgMaxLineLen = 120 // 单行最多保留的字符数，超出由界面省略号截断
	hudDragHitW      = 34  // 仅最左侧拖拽把手区域接收鼠标，右侧主体全部穿透给游戏
	hudPollEvery     = 120 * time.Millisecond
	hudPIDEvery      = 1500 * time.Millisecond
	hudFollowEvery   = 500 * time.Millisecond
	hudBackdropEvery = time.Second / 60
	hudDefaultKey    = "F8"
	hudRadarModKey   = "kibo.hudrange"
)

var (
	hudCountRE  = regexp.MustCompile(`发现\s*=\s*(\d+)`)
	hudTargetRE = regexp.MustCompile(`目标\s*=\s*([^）]+)`)
	hudPulseRE  = regexp.MustCompile(`(\d+(?:\.\d+)?)s\s*后还原`)
)

func hudTargetGeometry(m hudModel) (w, h, r float64) {
	if m.kind == hudKindMessages {
		n := len(m.lines)
		if n == 0 {
			return hudIdleW, hudIdleH, hudIdleH / 2
		}
		if n > hudMsgMaxLines {
			n = hudMsgMaxLines
		}
		height := float64(hudMsgPadY*2 + hudMsgTitleH + (n-1)*hudMsgLineH)
		return hudMsgW, height, 16
	}
	switch {
	case m.found:
		return hudFoundW, hudFoundH, 20
	case m.pulsing || m.pinned:
		return hudScanW, hudScanH, hudScanH / 2
	default:
		return hudIdleW, hudIdleH, hudIdleH / 2
	}
}

func hudModelEqual(a, b hudModel) bool {
	if a.kind != b.kind || a.game != b.game || a.plugin != b.plugin || a.radar != b.radar ||
		a.pulsing != b.pulsing || a.pinned != b.pinned || a.found != b.found ||
		a.count != b.count || a.countKnown != b.countKnown || a.countdown != b.countdown ||
		a.main != b.main || a.badge != b.badge || a.sub != b.sub {
		return false
	}
	if len(a.lines) != len(b.lines) {
		return false
	}
	for i := range a.lines {
		if a.lines[i] != b.lines[i] {
			return false
		}
	}
	return true
}

func (h *pluginHUD) initSprings(m hudModel) {
	w, hh, r := hudTargetGeometry(m)
	h.wSpring = hudSpring{stiffness: 280, damping: 16}
	h.hSpring = hudSpring{stiffness: 210, damping: 14.5}
	h.rSpring = hudSpring{stiffness: 250, damping: 19}
	h.wSpring.snap(w)
	h.hSpring.snap(hh)
	h.rSpring.snap(r)
	h.springInit = true
}

func (a *nativeApp) animateHUDTo(m hudModel) {
	hud := a.hud
	if hud == nil {
		return
	}
	if !hud.springInit {
		hud.initSprings(m)
		return
	}
	w, hh, r := hudTargetGeometry(m)
	changed := math.Abs(hud.wSpring.target-w) > 0.5 ||
		math.Abs(hud.hSpring.target-hh) > 0.5 ||
		math.Abs(hud.rSpring.target-r) > 0.5
	hud.wSpring.target = w
	hud.hSpring.target = hh
	hud.rSpring.target = r
	if !changed {
		return
	}
	// 没有活跃渲染窗（如单元测试）时直接一步落定。
	if hud.win == nil {
		hud.wSpring.snap(w)
		hud.hSpring.snap(hh)
		hud.rSpring.snap(r)
		return
	}
	// 动画已在跑时直接无缝改目标值，不重复开第二个动画循环。
	if hud.animating {
		return
	}

	hud.animating = true
	hud.animGen++
	gen := hud.animGen
	win := hud.win
	go func() {
		ticker := time.NewTicker(16 * time.Millisecond)
		defer ticker.Stop()
		last := time.Now()
		for now := range ticker.C {
			dt := now.Sub(last).Seconds()
			last = now
			done := make(chan bool, 1)
			win.Update(func() {
				if a.hud == nil || !a.hud.shown || a.hud.animGen != gen {
					if a.hud != nil && a.hud.animGen == gen {
						a.hud.animating = false
					}
					done <- true
					return
				}
				mw := a.hud.wSpring.step(dt)
				mh := a.hud.hSpring.step(dt)
				mr := a.hud.rSpring.step(dt)
				if a.hud.morphSig != nil {
					a.hud.morphSig.Update(func(v int) int { return v + 1 })
				}
				if mw || mh || mr {
					done <- false
					return
				}
				a.hud.animating = false
				a.syncHUDInputRegion()
				done <- true
			})
			if <-done {
				return
			}
		}
	}()
}

// sampleHUDBackdropLuma 按 8×4 网格采样胶囊正背后的游戏画面平均相对亮度（Rec.709），
// 兼容任意 DPI 缩放比（将 DIP 胶囊坐标按画布比例映射到物理截图坐标）。
func sampleHUDBackdropLuma(img *image.RGBA, pillLeft, pillTop, pillW, pillH float64, canvasW, canvasH int) (float64, bool) {
	if img == nil || canvasW <= 0 || canvasH <= 0 || pillW <= 0 || pillH <= 0 {
		return 0, false
	}
	b := img.Bounds()
	imgW, imgH := b.Dx(), b.Dy()
	if imgW <= 0 || imgH <= 0 {
		return 0, false
	}
	scaleX := float64(imgW) / float64(canvasW)
	scaleY := float64(imgH) / float64(canvasH)
	x0 := pillLeft * scaleX
	y0 := pillTop * scaleY
	x1 := (pillLeft + pillW) * scaleX
	y1 := (pillTop + pillH) * scaleY

	const cols, rows = 8, 4
	var sum float64
	count := 0
	for r := 0; r < rows; r++ {
		fy := (float64(r) + 0.5) / float64(rows)
		py := b.Min.Y + int(y0+(y1-y0)*fy)
		if py < b.Min.Y {
			py = b.Min.Y
		} else if py >= b.Max.Y {
			py = b.Max.Y - 1
		}
		for c := 0; c < cols; c++ {
			fx := (float64(c) + 0.5) / float64(cols)
			px := b.Min.X + int(x0+(x1-x0)*fx)
			if px < b.Min.X {
				px = b.Min.X
			} else if px >= b.Max.X {
				px = b.Max.X - 1
			}
			off := img.PixOffset(px, py)
			if off < 0 || off+2 >= len(img.Pix) {
				continue
			}
			rr := float64(img.Pix[off])
			gg := float64(img.Pix[off+1])
			bb := float64(img.Pix[off+2])
			sum += (0.2126*rr + 0.7152*gg + 0.0722*bb) / 255.0
			count++
		}
	}
	if count == 0 {
		return 0, false
	}
	return sum / float64(count), true
}

// updateBackdropLuma 对背后画面亮度做指数平滑并用迟滞阈值切换亮/暗玻璃，避免画面晃动时闪烁。
func (h *pluginHUD) updateBackdropLuma(luma float64) {
	if h == nil {
		return
	}
	if !h.backdropLumaInit {
		h.backdropLuma = luma
		h.backdropLumaInit = true
		h.adaptiveDark = luma < 0.54
		return
	}
	h.backdropLuma = h.backdropLuma*0.82 + luma*0.18
	if h.adaptiveDark {
		if h.backdropLuma > 0.62 {
			h.adaptiveDark = false
		}
	} else {
		if h.backdropLuma < 0.46 {
			h.adaptiveDark = true
		}
	}
}
