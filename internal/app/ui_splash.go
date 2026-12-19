package app

import (
	"runtime"
	"sync"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// 开屏动画（参考 Cloudy brand.go 的仪式感节奏，专为小玉工具箱定制）：
// 整窗覆盖但不挡点击（PassThrough），仅在自绘层按时间推进，不重建 UI 树。
// 0~240ms 狐狸图标弹性弹出 + 标题浮现；停留 920ms；随后 135° 斜向扫光 → 柔光扩散揭幕。
const (
	splashTotal    = 2200 * time.Millisecond
	splashCurveEnd = 1280 * time.Millisecond
	splashHoldAt   = 240 * time.Millisecond
	splashHold     = splashTotal - splashCurveEnd
	splashTileSize = float32(180)
)

func splashCurveTime(gone time.Duration) time.Duration {
	switch {
	case gone <= splashHoldAt:
		return gone
	case gone <= splashHoldAt+splashHold:
		return splashHoldAt
	default:
		return gone - splashHold
	}
}

func (a *nativeApp) splashOverlay() {
	if !a.animateLaunch || a.splashDone == nil {
		return
	}
	ui.Dynamic(func() {
		if a.splashDone.Get() {
			return
		}
		// 启动过渡期间顺带以极小透明节点预热 Liquid Glass / Shadow GPU 着色器管线，
		// 避免首次打开设置等大毛玻璃弹窗时因同步编译着色器而掉帧；splash 结束后自动卸载。
		warmup := ui.Box().PassThrough(true).Style(
			s.Position(s.Absolute), s.Top(0), s.Left(0), s.Width(8), s.Height(8),
			s.Opacity(0.01), s.ZIndex(998),
		)
		a.applyGlassDialogSurface(warmup, 4)

		// 预热 Windows 输入法：首次把焦点交给文本输入框时，系统会同步加载 IME 上下文，
		// 在部分机器上要卡 150ms 以上；趁开屏动画期间先聚焦一个不可见的输入框触发一次，
		// 避免首次打开设置弹窗时搜索框自动聚焦导致弹出动画掉帧。
		ui.Box().PassThrough(true).Style(
			s.Position(s.Absolute), s.Top(0), s.Left(0), s.Width(1), s.Height(1),
			s.Opacity(0.01), s.ZIndex(997),
		).Children(func() {
			ui.TextInput(a.imeWarmText).TabStop(false).AutoFocus().Style(
				s.Width(1), s.Height(1), s.Padding(0), s.BorderWidth(0),
				s.Background(s.Transparent), s.Opacity(0.01),
			)
		})

		ui.Box().PassThrough(true).Style(
			s.Position(s.Absolute),
			s.Top(0), s.Left(0), s.Right(0), s.Bottom(0),
			s.ZIndex(999),
		).Draw(func(p *ui.Painter, r ui.Rect) {
			if p.ReduceMotion() {
				a.splashDone.Set(true)
				return
			}
			now := p.Now()
			if a.splashAt.IsZero() {
				a.splashAt = now
			}
			gone := now.Sub(a.splashAt)
			if gone >= splashTotal {
				a.splashDone.Set(true)
				return
			}
			p.AnimationFrame()
			a.drawSplash(p, r, float32(splashCurveTime(gone).Milliseconds()))
		})
	})
}

func (a *nativeApp) drawSplash(p *ui.Painter, r ui.Rect, t float32) {
	cx := r.X + r.W/2
	cy := r.Y + r.H/2

	clamp01 := func(x float32) float32 {
		if x < 0 {
			return 0
		}
		if x > 1 {
			return 1
		}
		return x
	}
	span := func(from, to float32) float32 {
		return clamp01((t - from) / (to - from))
	}
	lerp := func(a, b, k float32) float32 {
		return a + (b-a)*k
	}
	out3 := func(x float32) float32 {
		y := 1 - x
		return 1 - y*y*y
	}
	inOut3 := func(x float32) float32 {
		if x < 0.5 {
			return 4 * x * x * x
		}
		y := -2*x + 2
		return 1 - y*y*y/2
	}
	back := func(x float32) float32 {
		const k = 1.35
		y := x - 1
		return 1 + (k+1)*y*y*y + k*y*y
	}

	// 1. 全屏主题幕布 + 背后绯红暖光晕
	veil := 1 - out3(span(820, 1220))
	if veil <= 0 {
		return
	}
	p.Fill(r, a.pal.canvas.Alpha(veil), 0)

	glow := out3(span(0, 300)) * (1 - inOut3(span(620, 1020))) * veil
	if glow > 0 {
		gAlpha := float32(0.18)
		if a.dark {
			gAlpha = 0.28
		}
		core := ui.Rect{X: cx - 68, Y: cy - 68, W: 136, H: 136}
		p.Shadow(core, 68, 0, 0, 260, 56, a.pal.accent.Alpha(gAlpha*glow))
	}

	// 2. 圆角图标卡片 + 当前选中的狐狸立绘 + 135° 斜向扫光
	iconIn := span(0, 240)
	iconOut := span(720, 1080)
	iconAlpha := out3(iconIn) * (1 - out3(iconOut))
	if iconAlpha > 0 {
		scale := lerp(0.62, 1.0, back(iconIn)) * lerp(1.0, 1.07, out3(iconOut))
		w := splashTileSize * scale
		rad := w * 0.27
		tile := ui.Rect{X: cx - w/2, Y: cy - w/2, W: w, H: w}

		shadowAlpha := float32(0.20)
		if a.dark {
			shadowAlpha = 0.42
		}
		p.Shadow(tile, rad, 0, 16, 44, 0, a.pal.accent.Mix(s.RGB(20, 16, 22), 0.72).Alpha(shadowAlpha*iconAlpha))
		p.Fill(tile, a.pal.paper.Alpha(iconAlpha), rad)
		p.Border(tile, a.pal.accent.Mix(a.pal.line, 0.72).Alpha(iconAlpha), 1, rad)

		if bmp := a.iconBitmap(a.currentIconVariant(), 256); bmp != nil {
			pad := w * 0.11
			pic := ui.Rect{X: tile.X + pad, Y: tile.Y + pad, W: w - 2*pad, H: w - 2*pad}
			p.ImageRegion(bmp, ui.Rect{}, pic, ui.ImageOptions{
				Tint: s.RGBA(255, 255, 255, iconAlpha),
			})
		}

		// 135° 斜向高光扫过图标卡片
		if g := span(260, 640); g > 0 && g < 1 {
			at := lerp(-0.28, 1.28, inOut3(g))
			peak := float32(0.36)
			if a.dark {
				peak = 0.24
			}
			white := s.RGB(255, 255, 255)
			p.FillGradient(tile, ui.LinearGradient{
				Angle: 135,
				Stops: []ui.GradientStop{
					{Color: white.Alpha(0), At: at - 0.16},
					{Color: white.Alpha(peak * iconAlpha), At: at},
					{Color: white.Alpha(0), At: at + 0.16},
				},
			}, rad)
		}
	}

	// 3. 揭幕柔光扩散环
	if ringP := span(740, 1240); ringP > 0 && ringP < 1 {
		expand := 28 * out3(ringP)
		half := splashTileSize/2 + expand
		rad := splashTileSize*0.27 + expand*0.45
		ringRect := ui.Rect{X: cx - half, Y: cy - half, W: half * 2, H: half * 2}
		p.Border(ringRect, a.pal.accent.Alpha(0.36*(1-out3(ringP))), 2, rad)
	}
}

type splashWarmJob struct {
	path   string
	size   int
	pixel  bool
	shadow bool
}

// collectSplashWarmJobs 在主线程收集图鉴、加工、烹饪、仓库四页的首屏缩略图任务，
// 拷贝成纯值切片供后台 worker 并发解码，避免触碰任何 UI 状态。
func (a *nativeApp) collectSplashWarmJobs() []splashWarmJob {
	seen := map[splashWarmJob]bool{}
	var jobs []splashWarmJob
	add := func(job splashWarmJob) {
		if job.path == "" || seen[job] {
			return
		}
		seen[job] = true
		jobs = append(jobs, job)
	}

	addImage := func(path string, w, h float32) {
		if path == "" {
			return
		}
		size, pixel := imageThumbSpec(path, w, h)
		add(splashWarmJob{path: path, size: size, pixel: pixel})
	}

	addCatalog := func() {
		// 图鉴页（带阴影立绘 126px）
		if a.catalog != nil {
			for i := range a.catalog.Items {
				art, pixel := catalogCardArt(&a.catalog.Items[i], a.settings.PetArtStyle)
				add(splashWarmJob{path: art, size: 126, pixel: pixel, shadow: true})
			}
		}
	}

	addCraftAndForge := func() {
		// 加工页产物图标（与 a.image 的 2x 尺寸及 pixel 判定严格一致）
		if a.crafting != nil {
			var craftSize float32 = 38
			if a.craft.mode == 1 {
				craftSize = 26
			}
			for i := range a.crafting.Items {
				addImage(nativeDataImagePath(a.crafting.Items[i].Image), craftSize, craftSize)
			}
		}
		// 锻造铺培养目标套装图、首套可能掉落圆标与首套消耗材料，避免首次切到锻造铺时触发异步解码与二次刷新。
		if a.forging != nil && len(a.forging.Pools) > 0 {
			maxByName := map[string]*nativeForgePool{}
			var order []string
			for i := range a.forging.Pools {
				p := &a.forging.Pools[i]
				prev, ok := maxByName[p.Name]
				if !ok {
					order = append(order, p.Name)
					maxByName[p.Name] = p
				} else if p.Difficulty > prev.Difficulty {
					maxByName[p.Name] = p
				}
			}
			cardMain, cardRight, cardLeft := forgeHeroSizes(160, 114)
			for idx, name := range order {
				p := maxByName[name]
				mainItem, subRight, subLeft := forgeHeroItems(p)
				if mainItem != nil {
					addImage(nativeDataImagePath(mainItem.Image), cardMain, cardMain)
				}
				if subRight != nil {
					addImage(nativeDataImagePath(subRight.Image), cardRight, cardRight)
				}
				if subLeft != nil {
					addImage(nativeDataImagePath(subLeft.Image), cardLeft, cardLeft)
				}
				if idx == 0 {
					heroMain, heroRight, heroLeft := forgeHeroSizes(108, 86)
					if mainItem != nil {
						addImage(nativeDataImagePath(mainItem.Image), heroMain, heroMain)
					}
					if subRight != nil {
						addImage(nativeDataImagePath(subRight.Image), heroRight, heroRight)
					}
					if subLeft != nil {
						addImage(nativeDataImagePath(subLeft.Image), heroLeft, heroLeft)
					}
					for _, di := range p.Items {
						addImage(nativeDataImagePath(di.Image), 42, 42)
					}
					for _, m := range p.Materials {
						addImage(a.storageImageByName(m.Name), 38, 38)
					}
					for _, g := range p.MaterialGroups {
						for _, m := range g.Materials {
							addImage(a.storageImageByName(m.Name), 38, 38)
						}
					}
				}
			}
		}
	}

	// 若启动初始页就是加工页，优先预热加工页与锻造铺资源，确保开屏结束点进锻造铺即全量命中缓存。
	if a.page != nil && a.page.Peek() == nativePageCraft {
		addCraftAndForge()
		addCatalog()
	} else {
		addCatalog()
		addCraftAndForge()
	}

	// 3. 烹饪页料理图标（列表 38px 缩略图 + 首道料理详情 92px 大图）
	if a.homestead != nil {
		for i := range a.homestead.Foods {
			imgPath := nativeDataImagePath(a.homestead.Foods[i].Image)
			addImage(imgPath, 38, 38)
		}
		if rows := a.filteredCookingFoods(); len(rows) > 0 {
			addImage(nativeDataImagePath(rows[0].Food.Image), 92, 92)
		}
	}

	// 4. 仓库页物品图标
	if len(a.storageRows) > 0 {
		var storageSize float32 = 38
		if a.storage.mode == 1 {
			storageSize = 26
		}
		for i := range a.storageRows {
			addImage(a.storageIcon(&a.storageRows[i]), storageSize, storageSize)
		}
	}
	return jobs
}

// startSplashWarmup 利用开屏动画的 2.2s 窗口期预热烹饪计算缓存与各页缩略图，
// 切去图鉴、烹饪、加工、仓库时直接命中缓存，避免首次切换卡顿。
func (a *nativeApp) startSplashWarmup() <-chan struct{} {
	done := make(chan struct{})
	if a.assets == nil {
		close(done)
		return done
	}
	// 先把烹饪收益与种子分析算好写进缓存（纯内存计算，耗时数毫秒），同时后台预热捕捉点位与地标表。
	preloadStaticCaptureData()
	if a.homestead != nil {
		_ = a.analyzeCook()
	}
	jobs := a.collectSplashWarmJobs()
	if len(jobs) == 0 {
		close(done)
		return done
	}
	cache := a.assets
	workers := runtime.NumCPU() / 2
	if workers < 2 {
		workers = 2
	}
	if workers > 4 {
		workers = 4
	}
	ch := make(chan splashWarmJob, len(jobs))
	for _, job := range jobs {
		ch <- job
	}
	close(ch)

	go func() {
		var wg sync.WaitGroup
		wg.Add(workers)
		for i := 0; i < workers; i++ {
			go func() {
				defer wg.Done()
				for job := range ch {
					switch {
					case job.shadow:
						cache.warmCardArtBitmap(job.path, job.size, job.pixel)
					case job.pixel:
						cache.warmPixelBitmap(job.path, job.size)
					default:
						cache.warmBitmap(job.path, job.size)
					}
				}
			}()
		}
		wg.Wait()
		close(done)
	}()
	return done
}
