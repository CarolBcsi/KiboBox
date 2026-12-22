package app

import (
	"context"
	"fmt"
	"log"
	"math"
	"strings"
	"sync"

	"kogyokubox/internal/wallpaper"
	"kogyokubox/internal/wallpaper/engine"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// wallpaperFeatureEnabled 控制动态壁纸功能是否对外开放。
// 未完工前暂置为 false：隐藏侧边栏入口与弹窗、跳过后台初始化及托盘菜单；
// 继续开发或正式发布时改为 true 即可一键恢复。
const wallpaperFeatureEnabled = false

type nativeWallpaperState struct {
	mgr *wallpaper.Manager

	backendMu     sync.Mutex
	activeBackend engine.Backend

	statusMu sync.Mutex
	status   wallpaper.Status

	items     []wallpaper.WallpaperItem
	monitors  []wallpaper.MonitorInfo
	engines   []wallpaper.EngineStatus
	installed wallpaper.InstalledState

	category string // all | live2d | spine | dynamic | image | favorites
	query    string
	scanning bool

	packsOpen      *ui.Signal[bool]
	packsAnchor    ui.Element
	packsGrow      dialogGrowAnchor
	settingsOpen   *ui.Signal[bool]
	settingsAnchor ui.Element
	settingsGrow   dialogGrowAnchor
	dirInput       *ui.Signal[string]

	manifest        *wallpaper.Manifest
	manifestLoading bool
	manifestErr     string

	dlMu        sync.Mutex
	downloading map[string]wallpaper.DownloadProgress
	dlCancels   map[string]context.CancelFunc

	thumbs      *wallpaperThumbCache
	initialized bool
}

func newNativeWallpaperState() nativeWallpaperState {
	return nativeWallpaperState{
		category:     "all",
		packsOpen:    ui.NewSignal(false),
		settingsOpen: ui.NewSignal(false),
		dirInput:     ui.NewSignal(""),
		downloading:  make(map[string]wallpaper.DownloadProgress),
		dlCancels:    make(map[string]context.CancelFunc),
		thumbs:       newWallpaperThumbCache(),
	}
}

func (a *nativeApp) initWallpaper() {
	ws := &a.wallpaperState
	if ws.initialized {
		return
	}
	ws.initialized = true

	ws.dirInput.Set(strings.TrimSpace(a.settings.WallpaperDir))
	ws.thumbs.setOnReady(func() {
		a.runOnUI(func() { a.invalidate() })
	})

	ws.mgr = wallpaper.NewManager(func(st wallpaper.Status) {
		ws.statusMu.Lock()
		prev := ws.status
		ws.status = st
		ws.statusMu.Unlock()

		// 避免高频 FPS 微小抖动触发整页重绘；仅在状态/场景/后端/整帧率变化时刷新。
		if prev.State != st.State ||
			prev.SceneID != st.SceneID ||
			prev.BackendName != st.BackendName ||
			prev.Monitor.ID != st.Monitor.ID ||
			prev.LastError != st.LastError ||
			int(math.Round(prev.FPS)) != int(math.Round(st.FPS)) {
			a.runOnUI(func() { a.invalidate() })
		}
	})

	a.refreshWallpaperLibrary(false)

	if a.settings.WallpaperEnabled {
		go func() {
			item, ok := a.findWallpaperItemByID(a.settings.WallpaperSelectedID)
			if !ok {
				return
			}
			if err := a.applyWallpaperItem(item, true); err != nil {
				log.Printf("启动恢复壁纸失败: %v", err)
			}
		}()
	}
}

func (a *nativeApp) shutdownWallpaper() {
	ws := &a.wallpaperState

	// 取消所有正在进行的壁纸包/引擎下载
	ws.dlMu.Lock()
	for id, cancel := range ws.dlCancels {
		if cancel != nil {
			cancel()
		}
		delete(ws.dlCancels, id)
	}
	ws.dlMu.Unlock()

	if ws.mgr != nil {
		ws.mgr.Close()
	}

	ws.backendMu.Lock()
	if ws.activeBackend != nil {
		ws.activeBackend.Destroy()
		ws.activeBackend = nil
	}
	ws.backendMu.Unlock()

	wallpaper.RefreshDesktopAfterExit()
}

func (a *nativeApp) runOnUI(fn func()) {
	if fn == nil {
		return
	}
	if w := a.win; w != nil {
		w.Update(fn)
	}
}

func (a *nativeApp) wallpaperStatus() wallpaper.Status {
	ws := &a.wallpaperState
	ws.statusMu.Lock()
	st := ws.status
	ws.statusMu.Unlock()
	return st
}

func (a *nativeApp) wallpaperIsActive() bool {
	st := a.wallpaperStatus()
	return st.State != wallpaper.StateStopped
}

func (a *nativeApp) wallpaperIsManualPaused() bool {
	return a.wallpaperStatus().State == wallpaper.StatePausedManual
}

func (a *nativeApp) toggleWallpaperManualPause() {
	ws := &a.wallpaperState
	if ws.mgr == nil || !a.wallpaperIsActive() {
		return
	}
	nextPaused := !a.wallpaperIsManualPaused()
	if err := ws.mgr.SetManualPaused(nextPaused); err != nil {
		log.Printf("切换壁纸暂停状态失败: %v", err)
		return
	}
	a.runOnUI(func() { a.invalidate() })
}

func (a *nativeApp) wallpaperPauseOnFullscreen() bool {
	if a.settings.WallpaperPauseOnFullscreen == nil {
		return true
	}
	return *a.settings.WallpaperPauseOnFullscreen
}

func (a *nativeApp) wallpaperTargetFPS() int {
	switch a.settings.WallpaperTargetFPS {
	case 30, 60, 120:
		return a.settings.WallpaperTargetFPS
	default:
		return wallpaper.DefaultTargetFPS
	}
}

func (a *nativeApp) wallpaperIsFavorite(id string) bool {
	for _, fav := range a.settings.WallpaperFavorites {
		if fav == id {
			return true
		}
	}
	return false
}

func (a *nativeApp) toggleWallpaperFavorite(id string) {
	id = strings.TrimSpace(id)
	if id == "" {
		return
	}
	next := make([]string, 0, len(a.settings.WallpaperFavorites)+1)
	removed := false
	for _, fav := range a.settings.WallpaperFavorites {
		if fav == id {
			removed = true
			continue
		}
		next = append(next, fav)
	}
	if !removed {
		next = append(next, id)
	}
	a.settings.WallpaperFavorites = next
	_ = (SettingsService{}).Save(a.settings)
	a.invalidate()
}

func (a *nativeApp) findWallpaperItemByID(id string) (wallpaper.WallpaperItem, bool) {
	id = strings.TrimSpace(id)
	if id == "" {
		return wallpaper.WallpaperItem{}, false
	}
	for _, item := range a.wallpaperState.items {
		if item.ID == id {
			return item, true
		}
	}
	return wallpaper.WallpaperItem{}, false
}

func (a *nativeApp) refreshWallpaperLibrary(clearThumbs bool) {
	ws := &a.wallpaperState
	ws.scanning = true
	a.invalidate()

	if clearThumbs && ws.thumbs != nil {
		ws.thumbs.clear()
	}

	roots := []string{wallpaper.DefaultWallpapersDir()}
	if custom := strings.TrimSpace(a.settings.WallpaperDir); custom != "" {
		roots = append(roots, custom)
	}

	scanned, err := wallpaper.ScanWallpaperDirs(roots...)
	if err != nil {
		log.Printf("扫描壁纸目录提示: %v", err)
	}

	monitors, _ := wallpaper.ListMonitors()
	engines := wallpaper.AllEngineStatuses()
	installed := wallpaper.LoadInstalledPacks(wallpaper.DefaultWallpapersDir())

	ws.items = scanned
	ws.monitors = monitors
	ws.engines = engines
	ws.installed = installed
	ws.scanning = false
	a.invalidate()
}

func (a *nativeApp) applyWallpaperItem(item wallpaper.WallpaperItem, silent bool) error {
	ws := &a.wallpaperState
	if ws.mgr == nil {
		return wallpaper.ErrNotRunning
	}

	var (
		newBackend  engine.Backend
		backendName string
		err         error
	)

	switch item.Kind {
	case wallpaper.KindBuiltin:
		backendName = "内置 GDI 极光"
	case wallpaper.KindLive2D:
		newBackend, _, err = engine.OpenLive2DPlugin()
		if err != nil {
			if !silent {
				a.runOnUI(func() {
					a.pushToast(ToastItem{
						Key:      "wallpaper-engine-missing",
						Level:    ToastWarn,
						Title:    "缺少 Live2D 渲染引擎",
						Subtitle: "请先在「壁纸包管理」中下载 live2d_mocari.dll",
						OnClick:  func() { a.openWallpaperPacksModal() },
					})
					a.openWallpaperPacksModal()
				})
			}
			return err
		}
		backendName = "Live2D Mocari (wgpu)"
	case wallpaper.KindSpine:
		newBackend, _, err = engine.OpenSpinePlugin()
		if err != nil {
			if !silent {
				a.runOnUI(func() {
					a.pushToast(ToastItem{
						Key:      "wallpaper-engine-missing",
						Level:    ToastWarn,
						Title:    "缺少 Spine 4.2 渲染引擎",
						Subtitle: "请先在「壁纸包管理」中下载 spine_42.dll",
						OnClick:  func() { a.openWallpaperPacksModal() },
					})
					a.openWallpaperPacksModal()
				})
			}
			return err
		}
		backendName = "Spine 4.2 (wgpu)"
	case wallpaper.KindImage:
		if gpuBackend, _, gpuErr := engine.OpenImagePlugin(); gpuErr == nil {
			newBackend = gpuBackend
			backendName = "静态图片 (wgpu)"
		} else {
			newBackend = engine.NewImageBackend()
			backendName = "静态图片 (GDI)"
		}
	default:
		backendName = "内置 GDI 极光"
	}

	opts := wallpaper.StartOptions{
		MonitorID:         a.settings.WallpaperMonitorID,
		TargetFPS:         a.wallpaperTargetFPS(),
		PauseOnFullscreen: a.wallpaperPauseOnFullscreen(),
		AccentTheme:       wallpaper.DefaultAccentTheme,
		SceneID:           item.ID,
		ModelEntryPath:    item.EntryPath,
		BackendName:       backendName,
		Backend:           newBackend,
	}

	if err := ws.mgr.Start(opts); err != nil {
		if newBackend != nil {
			newBackend.Destroy()
		}
		if !silent {
			a.runOnUI(func() {
				a.pushToast(ToastItem{
					Key:      "wallpaper-apply-err",
					Level:    ToastError,
					Title:    "应用壁纸失败",
					Subtitle: err.Error(),
				})
			})
		}
		return err
	}

	ws.backendMu.Lock()
	oldBackend := ws.activeBackend
	ws.activeBackend = newBackend
	ws.backendMu.Unlock()
	if oldBackend != nil && oldBackend != newBackend {
		oldBackend.Destroy()
	}

	a.settings.WallpaperEnabled = true
	a.settings.WallpaperSelectedID = item.ID
	_ = (SettingsService{}).Save(a.settings)

	a.runOnUI(func() {
		if !silent {
			a.pushToast(ToastItem{
				Key:      "wallpaper-applied",
				Level:    ToastSuccess,
				Title:    "已应用壁纸：" + item.Name,
				Subtitle: backendName,
			})
		}
		a.invalidate()
	})
	return nil
}

func (a *nativeApp) stopWallpaper() {
	ws := &a.wallpaperState
	if ws.mgr != nil {
		_ = ws.mgr.Stop()
	}
	ws.backendMu.Lock()
	if ws.activeBackend != nil {
		ws.activeBackend.Destroy()
		ws.activeBackend = nil
	}
	ws.backendMu.Unlock()

	wallpaper.RefreshDesktopAfterExit()

	a.settings.WallpaperEnabled = false
	_ = (SettingsService{}).Save(a.settings)
	a.invalidate()
}

func (a *nativeApp) toggleWallpaperPower(on bool) {
	if !on {
		a.stopWallpaper()
		return
	}
	item, ok := a.findWallpaperItemByID(a.settings.WallpaperSelectedID)
	if !ok {
		if len(a.wallpaperState.items) == 0 {
			a.pushToast(ToastItem{
				Key:      "wallpaper-empty",
				Level:    ToastInfo,
				Title:    "暂无可用壁纸",
				Subtitle: "请先下载壁纸包或在设置中指定本地壁纸目录",
				OnClick:  func() { a.openWallpaperPacksModal() },
			})
			a.openWallpaperPacksModal()
			return
		}
		item = a.wallpaperState.items[0]
	}
	go func() {
		_ = a.applyWallpaperItem(item, false)
	}()
}

func (a *nativeApp) setWallpaperFPS(fps int) {
	a.settings.WallpaperTargetFPS = fps
	_ = (SettingsService{}).Save(a.settings)
	if a.wallpaperIsActive() {
		if item, ok := a.findWallpaperItemByID(a.settings.WallpaperSelectedID); ok {
			go func() { _ = a.applyWallpaperItem(item, true) }()
		}
	}
	a.invalidate()
}

func (a *nativeApp) setWallpaperMonitor(monitorID string) {
	a.settings.WallpaperMonitorID = monitorID
	_ = (SettingsService{}).Save(a.settings)
	if a.wallpaperIsActive() {
		if item, ok := a.findWallpaperItemByID(a.settings.WallpaperSelectedID); ok {
			go func() { _ = a.applyWallpaperItem(item, true) }()
		}
	}
	a.invalidate()
}

func (a *nativeApp) setWallpaperPauseOnFullscreen(enabled bool) {
	v := enabled
	a.settings.WallpaperPauseOnFullscreen = &v
	_ = (SettingsService{}).Save(a.settings)
	if a.wallpaperIsActive() {
		if item, ok := a.findWallpaperItemByID(a.settings.WallpaperSelectedID); ok {
			go func() { _ = a.applyWallpaperItem(item, true) }()
		}
	}
	a.invalidate()
}

func isCharacterOrKiboDynamic(item wallpaper.WallpaperItem) bool {
	if item.Kind != wallpaper.KindLive2D && item.Kind != wallpaper.KindSpine {
		return false
	}
	f := strings.ToLower(item.Folder)
	return strings.Contains(f, "角色") || strings.Contains(f, "奇波") || strings.Contains(f, "dynamic")
}

func (a *nativeApp) filteredWallpaperItems() []wallpaper.WallpaperItem {
	ws := &a.wallpaperState
	q := strings.ToLower(strings.TrimSpace(ws.query))
	out := make([]wallpaper.WallpaperItem, 0, len(ws.items))
	for _, item := range ws.items {
		switch ws.category {
		case "live2d":
			if item.Kind != wallpaper.KindLive2D {
				continue
			}
		case "spine":
			if item.Kind != wallpaper.KindSpine {
				continue
			}
		case "dynamic":
			if !isCharacterOrKiboDynamic(item) {
				continue
			}
		case "image":
			if item.Kind != wallpaper.KindImage {
				continue
			}
		case "favorites":
			if !a.wallpaperIsFavorite(item.ID) {
				continue
			}
		}
		if q != "" {
			if !strings.Contains(strings.ToLower(item.Name), q) &&
				!strings.Contains(strings.ToLower(item.Folder), q) &&
				!strings.Contains(strings.ToLower(item.Note), q) {
				continue
			}
		}
		out = append(out, item)
	}
	return out
}

func (a *nativeApp) wallpaperCategoryCounts() map[string]int {
	counts := map[string]int{
		"all":       len(a.wallpaperState.items),
		"live2d":    0,
		"spine":     0,
		"dynamic":   0,
		"image":     0,
		"favorites": 0,
	}
	for _, item := range a.wallpaperState.items {
		if item.Kind == wallpaper.KindLive2D {
			counts["live2d"]++
		}
		if item.Kind == wallpaper.KindSpine {
			counts["spine"]++
		}
		if isCharacterOrKiboDynamic(item) {
			counts["dynamic"]++
		}
		if item.Kind == wallpaper.KindImage {
			counts["image"]++
		}
		if a.wallpaperIsFavorite(item.ID) {
			counts["favorites"]++
		}
	}
	return counts
}

func (a *nativeApp) wallpaperPage() {
	ws := &a.wallpaperState
	st := a.wallpaperStatus()
	active := st.State != wallpaper.StateStopped

	ui.ScrollView().TrackScroll(a.scrollState("page:wallpaper")).Style(
		s.Width(s.Fill), s.Height(s.Fill),
	).Children(func() {
		ui.Column().Style(
			s.Width(s.Fill),
			s.Padding(pagePadTop, pagePadX, pagePadBottom, pagePadX),
			s.Gap(16),
		).Children(func() {
			a.wallpaperTopControlBar(st, active)
			a.wallpaperFilterBar()

			// 尚未下载壁纸包且未配置本地目录时，仅展示引导横幅
			if len(ws.items) == 0 {
				a.wallpaperEmptyGuideBanner()
				return
			}

			filtered := a.filteredWallpaperItems()
			if len(filtered) == 0 {
				a.wallpaperEmptySearchCard()
			} else {
				a.wallpaperCardGrid(filtered, st, active)
			}
		})
	})
}

func (a *nativeApp) wallpaperTopControlBar(st wallpaper.Status, active bool) {
	dotColor := a.pal.muted
	titleText := "动态壁纸未开启"
	subText := "选择下方任意壁纸或打开右侧开关即可挂载到桌面"

	if active {
		switch st.State {
		case wallpaper.StateRunning:
			dotColor = a.pal.success
		case wallpaper.StatePausedFullscreen, wallpaper.StatePausedManual:
			dotColor = a.pal.warn
		}
		sceneName := st.SceneID
		if item, ok := a.findWallpaperItemByID(st.SceneID); ok {
			sceneName = item.Name
		}
		titleText = fmt.Sprintf("%s · %s", st.State.String(), sceneName)
		monLabel := st.Monitor.Name
		if monLabel == "" {
			monLabel = "主显示器"
		}
		subText = fmt.Sprintf("%s  ·  %.0f FPS  ·  %s", monLabel, st.FPS, st.BackendName)
	}

	ui.Row().Style(
		s.Width(s.Fill),
		s.Padding(14, 18),
		s.Radius(radiusPanel),
		s.Background(a.pal.paper),
		s.BorderWidth(1), s.BorderColor(a.pal.line),
		s.Align(s.Center),
		s.Justify(s.SpaceBetween),
		s.Gap(14),
	).Children(func() {
		// 左侧状态指示与摘要
		ui.Row().Style(s.Align(s.Center), s.Gap(12), s.Grow(1), s.MinWidth(0)).Children(func() {
			ui.Box().Style(
				s.Width(10), s.Height(10), s.Radius(radiusPill),
				s.Background(dotColor), s.NoShrink(true),
			)
			ui.Column().Style(s.Gap(2), s.Grow(1), s.MinWidth(0)).Children(func() {
				ui.Text(titleText).Style(
					s.FontSize(14), s.FontWeight(s.Semibold), s.TextColor(a.pal.ink),
					s.NoWrap(true), s.Ellipsis(titleText),
				)
				ui.Text(subText).Style(
					s.FontSize(12), s.TextColor(a.pal.muted),
					s.NoWrap(true), s.Ellipsis(subText),
				)
			})
		})

		// 右侧快捷控制区：FPS 分段 + 壁纸包管理 + 设置 + 总开关
		ui.Row().Style(s.Align(s.Center), s.Gap(10), s.NoShrink(true)).Children(func() {
			// FPS 分段按钮
			curFPS := a.wallpaperTargetFPS()
			ui.Row().Style(
				s.Padding(3),
				s.Radius(radiusControl),
				s.Background(a.pal.surface),
				s.BorderWidth(1), s.BorderColor(a.pal.lineSubtle),
				s.Gap(2),
			).Children(func() {
				for _, fps := range []int{30, 60, 120} {
					f := fps
					selected := curFPS == f
					bg := s.Transparent
					fg := a.pal.muted
					if selected {
						bg = a.pal.paper
						fg = a.pal.ink
					}
					motionButton().Style(
						s.Padding(4, 9),
						s.Radius(6),
						s.Background(bg),
						s.TextColor(fg),
						s.FontSize(12),
						s.FontWeight(s.Medium),
						s.Cursor(s.CursorPointer),
						s.Hover(s.Background(a.pal.hover)),
					).OnClick(func() {
						a.setWallpaperFPS(f)
					}).Children(func() {
						ui.Text(fmt.Sprintf("%d", f)).Style(s.FontSize(12), s.FontWeight(s.Medium), s.TextColor(fg))
					})
				}
			})

			// 壁纸包管理按钮
			var packsBtn ui.Element
			packsBtn = motionButton().Style(
				s.Padding(7, 13),
				s.Radius(radiusControl),
				s.Background(a.pal.accentSoft),
				s.BorderWidth(1), s.BorderColor(a.pal.accent),
				s.Cursor(s.CursorPointer),
				s.Hover(s.Background(a.pal.hover)),
			).Children(func() {
				ui.Text("壁纸包管理").Style(s.FontSize(12.5), s.FontWeight(s.Semibold), s.TextColor(a.pal.accent))
			})
			a.wallpaperState.packsAnchor = packsBtn
			packsBtn.OnClick(func() {
				a.openWallpaperPacksModal(packsBtn)
			})

			// 壁纸设置按钮
			var settingsBtn ui.Element
			settingsBtn = motionButton().Style(
				s.Padding(7, 11),
				s.Radius(radiusControl),
				s.Background(a.pal.surface),
				s.BorderWidth(1), s.BorderColor(a.pal.line),
				s.Cursor(s.CursorPointer),
				s.Hover(s.Background(a.pal.hover)),
			).Children(func() {
				ui.Row().Style(s.Align(s.Center), s.Gap(5)).Children(func() {
					ui.Icon(iconGear).Style(s.Width(14), s.Height(14), s.TextColor(a.pal.muted))
					ui.Text("设置").Style(s.FontSize(12.5), s.TextColor(a.pal.ink))
				})
			})
			a.wallpaperState.settingsAnchor = settingsBtn
			settingsBtn.OnClick(func() {
				a.openWallpaperSettingsModal(settingsBtn)
			})

			// 电源总开关
			a.pluginSwitch("wallpaper-power", active, true, func(v bool) {
				a.toggleWallpaperPower(v)
			})
		})
	})
}

func (a *nativeApp) wallpaperFilterBar() {
	ws := &a.wallpaperState
	counts := a.wallpaperCategoryCounts()
	tabs := []struct {
		key   string
		label string
	}{
		{"all", "全部"},
		{"live2d", "Live2D"},
		{"spine", "Spine"},
		{"dynamic", "角色动态"},
		{"image", "静态"},
		{"favorites", "收藏"},
	}

	ui.Row().Style(
		s.Width(s.Fill),
		s.Align(s.Center),
		s.Justify(s.SpaceBetween),
		s.Gap(12),
	).Children(func() {
		ui.Row().Style(s.Align(s.Center), s.Gap(6), s.Wrap(true)).Children(func() {
			for _, t := range tabs {
				key := t.key
				label := fmt.Sprintf("%s (%d)", t.label, counts[key])
				a.chip(label, ws.category == key, "", func() {
					ws.category = key
					a.invalidate()
				})
			}
		})

		ui.Row().Style(s.Align(s.Center), s.Gap(8), s.NoShrink(true)).Children(func() {
			ui.Box().Style(s.Width(210)).Children(func() {
				a.searchBox("搜索壁纸名称或目录...", &ws.query)
			})

			motionButton().Style(
				s.Width(34), s.Height(34),
				s.Radius(radiusControl),
				s.Background(a.pal.paper),
				s.BorderWidth(1), s.BorderColor(a.pal.line),
				s.Align(s.Center), s.Justify(s.Center),
				s.Cursor(s.CursorPointer),
				s.Hover(s.Background(a.pal.hover)),
			).OnClick(func() {
				a.refreshWallpaperLibrary(true)
				a.pushToast(ToastItem{
					Key:   "wallpaper-rescan",
					Level: ToastInfo,
					Title: fmt.Sprintf("扫描完成，共发现 %d 个壁纸", len(a.wallpaperState.items)),
				})
			}).Children(func() {
				ui.Icon(iconRefresh).Style(s.Width(15), s.Height(15), s.TextColor(a.pal.muted))
			})
		})
	})
}

func (a *nativeApp) wallpaperEmptyGuideBanner() {
	ui.Row().Style(
		s.Width(s.Fill),
		s.Padding(16, 18),
		s.Radius(radiusCard),
		s.Background(a.pal.infoSoft),
		s.BorderWidth(1), s.BorderColor(a.pal.info),
		s.Align(s.Center),
		s.Justify(s.SpaceBetween),
		s.Gap(16),
	).Children(func() {
		ui.Column().Style(s.Gap(4), s.Grow(1)).Children(func() {
			ui.Text("尚未安装壁纸包或配置本地壁纸目录").Style(
				s.FontSize(14), s.FontWeight(s.Semibold), s.TextColor(a.pal.ink),
			)
			ui.Text("可前往「壁纸包管理」一键下载精选 Live2D / Spine / 静态壁纸包与渲染引擎，或在「壁纸设置」中指定已有本地目录。").Style(
				s.FontSize(12.5), s.TextColor(a.pal.muted),
			)
		})
		ui.Row().Style(s.Gap(8), s.NoShrink(true)).Children(func() {
			var dlBtn ui.Element
			dlBtn = motionButton().Style(
				s.Padding(7, 14),
				s.Radius(radiusControl),
				s.Background(a.pal.accentFill),
				s.Cursor(s.CursorPointer),
			).Children(func() {
				ui.Text("下载壁纸包").Style(s.FontSize(12.5), s.FontWeight(s.Semibold), s.TextColor(s.Hex("#ffffff")))
			})
			dlBtn.OnClick(func() {
				a.openWallpaperPacksModal(dlBtn)
			})
			var dirBtn ui.Element
			dirBtn = motionButton().Style(
				s.Padding(7, 12),
				s.Radius(radiusControl),
				s.Background(a.pal.paper),
				s.BorderWidth(1), s.BorderColor(a.pal.line),
				s.Cursor(s.CursorPointer),
			).Children(func() {
				ui.Text("指定本地目录").Style(s.FontSize(12.5), s.TextColor(a.pal.ink))
			})
			dirBtn.OnClick(func() {
				a.openWallpaperSettingsModal(dirBtn)
			})
		})
	})
}

func (a *nativeApp) wallpaperEmptySearchCard() {
	ui.Column().Style(
		s.Width(s.Fill),
		s.Padding(42, 20),
		s.Radius(radiusCard),
		s.Background(a.pal.paper),
		s.BorderWidth(1), s.BorderColor(a.pal.lineSubtle),
		s.Align(s.Center),
		s.Gap(6),
	).Children(func() {
		ui.Text("当前筛选条件下暂无壁纸").Style(s.FontSize(14), s.FontWeight(s.Semibold), s.TextColor(a.pal.ink))
		ui.Text("尝试切换分类、清空搜索词，或在「壁纸包管理」中下载更多壁纸包。").Style(s.FontSize(12.5), s.TextColor(a.pal.muted))
	})
}

func (a *nativeApp) wallpaperCardGrid(items []wallpaper.WallpaperItem, st wallpaper.Status, active bool) {
	avail := a.contentWidth() - pagePadX*2
	cols := 3
	if avail >= 1120 {
		cols = 4
	} else if avail < 720 {
		cols = 2
	}
	const gap float32 = 14
	cardW := (avail - gap*float32(cols-1)) / float32(cols)
	if cardW < 210 {
		cardW = 210
	}
	thumbH := cardW * 9 / 16

	ui.Column().Style(s.Width(s.Fill), s.Gap(gap)).Children(func() {
		for i := 0; i < len(items); i += cols {
			end := i + cols
			if end > len(items) {
				end = len(items)
			}
			rowItems := items[i:end]
			ui.Row().Style(s.Width(s.Fill), s.Gap(gap)).Children(func() {
				for _, item := range rowItems {
					a.wallpaperCard(item, cardW, thumbH, active && st.SceneID == item.ID)
				}
			})
		}
	})
}

func (a *nativeApp) wallpaperCard(item wallpaper.WallpaperItem, cardW, thumbH float32, isCurrent bool) {
	fav := a.wallpaperIsFavorite(item.ID)
	borderColor := a.pal.line
	if isCurrent {
		borderColor = a.pal.accent
	}

	kindLabel, kindBg, kindFg := a.wallpaperKindBadge(item.Kind)

	ui.ButtonBase().Style(
		s.Width(cardW),
		s.Padding(0),
		s.Radius(radiusCard),
		s.Background(a.pal.paper),
		s.BorderWidth(1.5), s.BorderColor(borderColor),
		s.Align(s.Stretch), s.Justify(s.Start),
		s.Overflow(s.Clip),
		s.Cursor(s.CursorPointer),
		s.Hover(s.BorderColor(a.pal.accent)),
	).OnClick(func() {
		it := item
		go func() {
			_ = a.applyWallpaperItem(it, false)
		}()
	}).Children(func() {
		ui.Column().Style(s.Width(s.Fill)).Children(func() {
			// 16:9 缩略图区域
			ui.Box().Style(
				s.Width(s.Fill),
				s.Height(thumbH),
				s.Position(s.Relative),
				s.Background(a.pal.surface),
				s.Overflow(s.Clip),
			).Children(func() {
				if bmp, ok := a.wallpaperState.thumbs.get(item.PreviewPath, int(cardW*1.5)); ok && bmp != nil {
					ui.Image(bmp).Fit(ui.Cover).Style(s.Width(s.Fill), s.Height(s.Fill))
				} else {
					placeholder := kindLabel
					if item.Kind == wallpaper.KindBuiltin {
						placeholder = "AURORA"
					}
					ui.Column().Style(
						s.Width(s.Fill), s.Height(s.Fill),
						s.Align(s.Center), s.Justify(s.Center),
						s.Gap(4),
					).Children(func() {
						ui.Text(placeholder).Style(s.FontSize(13), s.FontWeight(s.Semibold), s.TextColor(a.pal.muted))
						if item.PreviewPath != "" {
							ui.Text("加载预览中...").Style(s.FontSize(11), s.TextColor(a.pal.muted))
						}
					})
				}

				// 左上角类型徽章
				ui.Box().Style(
					s.Position(s.Absolute), s.Top(8), s.Left(8),
					s.Padding(2, 8), s.Radius(radiusPill),
					s.Background(kindBg),
				).Children(func() {
					ui.Text(kindLabel).Style(s.FontSize(11), s.FontWeight(s.Semibold), s.TextColor(kindFg))
				})

				// 右上角收藏按钮
				starText := "☆"
				starColor := a.pal.muted
				starBg := a.pal.paper
				if fav {
					starText = "★"
					starColor = a.pal.gold
					starBg = a.pal.goldSoft
				}
				motionButton().Style(
					s.Position(s.Absolute), s.Top(8), s.Right(8),
					s.Width(26), s.Height(26), s.Radius(radiusPill),
					s.Background(starBg),
					s.Align(s.Center), s.Justify(s.Center),
					s.Cursor(s.CursorPointer),
				).OnClick(func() {
					a.toggleWallpaperFavorite(item.ID)
				}).Children(func() {
					ui.Text(starText).Style(s.FontSize(13), s.TextColor(starColor))
				})

				// 右下角「使用中」角标
				if isCurrent {
					ui.Box().Style(
						s.Position(s.Absolute), s.Bottom(8), s.Right(8),
						s.Padding(2, 8), s.Radius(radiusPill),
						s.Background(a.pal.accentFill),
					).Children(func() {
						ui.Text("使用中").Style(s.FontSize(11), s.FontWeight(s.Semibold), s.TextColor(s.Hex("#ffffff")))
					})
				}
			})

			// 底部标题与分组元信息
			ui.Column().Style(s.Width(s.Fill), s.Padding(10, 12), s.Gap(3)).Children(func() {
				ui.Text(item.Name).Style(
					s.FontSize(13.5), s.FontWeight(s.Semibold), s.TextColor(a.pal.ink),
					s.NoWrap(true), s.Ellipsis(item.Name),
				)
				meta := item.Note
				if item.Folder != "" && item.Folder != "内置" {
					meta = item.Folder + " · " + item.Note
				}
				ui.Text(meta).Style(
					s.FontSize(11.5), s.TextColor(a.pal.muted),
					s.NoWrap(true), s.Ellipsis(meta),
				)
			})
		})
	})
}

func (a *nativeApp) wallpaperKindBadge(kind wallpaper.WallpaperKind) (string, s.Color, s.Color) {
	switch kind {
	case wallpaper.KindLive2D:
		return "Live2D", a.pal.accentSoft, a.pal.accent
	case wallpaper.KindSpine:
		return "Spine", a.pal.infoSoft, a.pal.info
	case wallpaper.KindImage:
		return "静态", a.pal.successSoft, a.pal.success
	default:
		return "内置", a.pal.surface, a.pal.muted
	}
}
