package app

import (
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	hudwin "kogyokubox/internal/hud"
)

func (a *nativeApp) initPluginHUD() {
	if a.hud != nil {
		return
	}
	hud := &pluginHUD{
		app:      a,
		rev:      ui.NewSignal(0),
		morphSig: ui.NewSignal(0),
		hotkey:   a.hudHotkey(),
		visible:  a.hudEnabled(),
	}
	hud.initSprings(hud.model)
	if key, err := ui.ParseKeyShortcut(hud.hotkey); err == nil {
		hud.hotkeySig = ui.NewSignal(key)
	} else {
		hud.hotkeySig = ui.NewSignal(ui.KeyShortcut{Key: ui.KeyF8})
	}
	a.hud = hud
	a.registerHUDHotkey(hud.hotkey)
	if hud.visible {
		a.startHUDWatch()
	}
}

func (a *nativeApp) hudEnabled() bool {
	if a.settings.HUDEnabled == nil {
		return false
	}
	return *a.settings.HUDEnabled
}

func (a *nativeApp) hudHotkey() string {
	if strings.TrimSpace(a.settings.HUDHotkey) != "" {
		return strings.TrimSpace(a.settings.HUDHotkey)
	}
	return hudDefaultKey
}

func normalizeHUDMode(mode string) string {
	switch strings.TrimSpace(mode) {
	case hudModeMessages, hudModeAuto:
		return strings.TrimSpace(mode)
	default:
		return hudModeRadar
	}
}

func (a *nativeApp) hudMode() string {
	return normalizeHUDMode(a.settings.HUDMode)
}

func (a *nativeApp) setHUDMode(mode string) {
	mode = normalizeHUDMode(mode)
	next := a.settings
	next.HUDMode = mode
	a.settings = next
	_ = (SettingsService{}).Save(next)
	if a.hud != nil && a.hud.visible && a.hudEnabled() {
		a.startHUDWatch()
		a.refreshHUDNow()
	}
	// 不整页重建：分段控件靠自身局部信号驱动选中胶囊滑动，重建会打断动画。
}

func (a *nativeApp) setHUDEnabled(on bool) {
	next := a.settings
	value := on
	next.HUDEnabled = &value
	a.settings = next
	_ = (SettingsService{}).Save(next)
	if a.hud == nil {
		return
	}
	a.hud.visible = on
	if on {
		a.startHUDWatch()
		a.refreshHUDNow()
	} else {
		a.stopHUDWatch()
		a.hideHUDWindow()
	}
	a.invalidate()
}

func (a *nativeApp) togglePluginHUD() {
	run := func() {
		hud := a.hud
		if hud == nil || !a.hudEnabled() {
			return
		}
		hud.visible = !hud.visible
		if hud.visible {
			a.startHUDWatch()
			a.pollHUD()
		} else {
			a.stopHUDWatch()
			a.hideHUDWindow()
		}
	}
	if a.win != nil {
		a.win.Update(run)
		return
	}
	run()
}

func (a *nativeApp) startHUDWatch() {
	hud := a.hud
	if hud == nil || hud.watching {
		return
	}
	hud.watching = true
	hud.watchGen++
	gen := hud.watchGen
	var tick func()
	tick = func() {
		time.AfterFunc(hudPollEvery, func() {
			if a.win == nil {
				if a.hud != nil && a.hud.watchGen == gen {
					a.hud.watching = false
				}
				return
			}
			a.win.Update(func() {
				if a.hud == nil || !a.hud.watching || a.hud.watchGen != gen {
					return
				}
				if a.pollHUD() {
					tick()
				}
			})
		})
	}
	tick()
}

func (a *nativeApp) stopHUDWatch() {
	if a.hud == nil {
		return
	}
	a.hud.watching = false
	a.hud.watchGen++
}

func (a *nativeApp) startHUDBackdropLoop() {
	hud := a.hud
	if hud == nil || hud.win == nil {
		return
	}
	hud.backdropGen++
	gen := hud.backdropGen
	if hud.backdropTimer != nil {
		hud.backdropTimer.Stop()
	}
	var step func()
	step = func() {
		hud.backdropTimer = time.AfterFunc(hudBackdropEvery, func() {
			if a.win == nil {
				return
			}
			a.win.Update(func() {
				if a.hud == nil || !a.hud.shown || a.hud.win == nil || a.hud.backdropGen != gen {
					return
				}
				a.refreshHUDBackdrop()
				step()
			})
		})
	}
	a.refreshHUDBackdrop()
	step()
}

func (a *nativeApp) stopHUDBackdropLoop() {
	if a.hud == nil {
		return
	}
	a.hud.backdropGen++
	if a.hud.backdropTimer != nil {
		a.hud.backdropTimer.Stop()
		a.hud.backdropTimer = nil
	}
	if a.hud.win != nil {
		hudwin.SetCaptureExcluded(a.hud.win.NativeHandle(), false)
	}
	a.hud.capturing = false
	a.hud.backdrop = nil
}

func (a *nativeApp) refreshHUDBackdrop() {
	hud := a.hud
	if hud == nil || hud.win == nil || !hud.shown || hud.capturing {
		return
	}
	hwnd := hud.win.NativeHandle()
	if hwnd == 0 {
		return
	}
	gen := hud.backdropGen
	hud.capturing = true
	// 仅在抓背景这一帧短暂排除 HUD 自身，抓完立即恢复 WDA_NONE，兼顾真液态玻璃折射与截图可见。
	hudwin.SetCaptureExcluded(hwnd, true)
	go func() {
		hudwin.WaitDWMFrame()
		img := hudwin.CaptureBackdrop(hwnd)
		if a.win == nil {
			return
		}
		a.win.Update(func() {
			hudwin.SetCaptureExcluded(hwnd, false)
			if a.hud == nil {
				return
			}
			a.hud.capturing = false
			if !a.hud.shown || a.hud.win == nil || a.hud.backdropGen != gen || img == nil {
				return
			}
			if a.hud.backdrop == nil {
				a.hud.backdrop = ui.NewBitmap(img)
			} else {
				a.hud.backdrop.Update(img)
			}
			a.hud.rev.Update(func(v int) int { return v + 1 })
		})
	}()
}

// refreshHUDNow 用于开关/热键后立即出结果，不必等下一次轮询。
func (a *nativeApp) refreshHUDNow() {
	if a.win == nil {
		return
	}
	a.win.Update(func() { a.pollHUD() })
}

// refreshHUDTheme 在应用切换浅色/深色主题后同步重绘 Liquid Glass HUD。
func (a *nativeApp) refreshHUDTheme() {
	if a.hud == nil {
		return
	}
	a.hud.rev.Update(func(v int) int { return v + 1 })
	if a.hud.win != nil {
		a.hud.win.Invalidate()
	}
}

func (a *nativeApp) hudIsDark() bool {
	switch a.settings.Theme {
	case "dark":
		return true
	case "light":
		return false
	default:
		return a.dark
	}
}

func (a *nativeApp) hudGamePID() uint32 {
	hud := a.hud
	if hud == nil {
		return hudwin.GameProcessID()
	}
	if time.Since(hud.pidCheckedAt) < hudPIDEvery && !hud.pidCheckedAt.IsZero() {
		return hud.cachedPID
	}
	hud.cachedPID = hudwin.GameProcessID()
	hud.pidCheckedAt = time.Now()
	return hud.cachedPID
}

// pollHUD 刷新一次雷达状态并返回是否应继续保持轮询。
func (a *nativeApp) pollHUD() bool {
	hud := a.hud
	if hud == nil {
		return false
	}
	if !a.hudEnabled() {
		hud.visible = false
		a.stopHUDWatch()
		a.hideHUDWindow()
		return false
	}
	if !hud.visible {
		a.stopHUDWatch()
		a.hideHUDWindow()
		return false
	}
	pid := a.hudGamePID()
	next := a.buildHUDModel(pid != 0)
	if pid == 0 {
		a.hideHUDWindow()
		hud.model = next
		return true
	}
	if !hud.shown {
		// 等游戏主窗口真正创建并具备画面区域后再显示 HUD，避免抢在游戏窗口前面显示随后被盖住。
		if _, _, _, cw, ch, hasClient := hudwin.GameWindowMetrics(pid); !hasClient || cw <= 0 || ch <= 0 {
			hud.model = next
			return true
		}
		hud.model = next
		hud.initSprings(next)
		a.showHUDWindow(pid)
		return true
	}
	// 每 500ms 检查一次窗口化游戏是否移动/改大小，同时轻刷一次 HWND_TOPMOST 防止被游戏切屏压下去。
	if time.Since(hud.followCheckedAt) >= hudFollowEvery {
		hud.followCheckedAt = time.Now()
		if hud.win != nil {
			hudwin.RaiseWindow(hud.win.NativeHandle())
		}
		if a.settings.HUDX == nil && a.settings.HUDY == nil {
			x, y := a.hudPosition(pid, hudCanvasW, hudCanvasH)
			if x != hud.lastX || y != hud.lastY {
				a.placeHUDWindow(pid)
				a.refreshHUDBackdrop()
			}
		}
	}
	if !hudModelEqual(next, hud.model) {
		hud.model = next
		a.animateHUDTo(next)
		hud.rev.Update(func(v int) int { return v + 1 })
	}
	return true
}

func (a *nativeApp) buildHUDModel(game bool) hudModel {
	radar := a.buildHUDRadarModel(game)
	switch a.hudMode() {
	case hudModeMessages:
		return a.buildHUDMessageModel(game)
	case hudModeAuto:
		msg := a.buildHUDMessageModel(game)
		// 自动模式：雷达正在扫描或发现特殊奇波时让雷达优先，其余时间展示模组消息。
		if !radar.pulsing && !radar.found && len(msg.lines) > 0 {
			return msg
		}
		return radar
	default:
		return radar
	}
}

func (a *nativeApp) buildHUDRadarModel(game bool) hudModel {
	m := hudModel{kind: hudKindRadar, game: game, plugin: a.settings.PetPluginEnabled && a.settings.PetPluginPackage != ""}
	m.main = "雷达待机"
	if !m.plugin {
		m.main = "插件未启用"
		return m
	}
	info := readPetPluginRuntime(a.settings.PetPluginPackage)
	rt, ok := info.Mods[hudRadarModKey]
	if !ok {
		m.main = "雷达未安装"
		return m
	}
	enabled := false
	for _, mod := range a.loadPetPluginMods(a.settings.PetPluginPackage) {
		if mod.ID == hudRadarModKey {
			enabled = mod.Enabled
			break
		}
	}
	if !modActuallyOn(rt.State, enabled) {
		m.main = "雷达已关闭"
		return m
	}
	m.radar = true
	msg := strings.TrimSpace(rt.Message)
	if match := hudCountRE.FindStringSubmatch(msg); len(match) == 2 {
		if n, err := parseHUDCount(match[1]); err == nil {
			m.count, m.countKnown = n, true
		}
	}
	targetHint := ""
	if match := hudTargetRE.FindStringSubmatch(msg); len(match) == 2 {
		targetHint = strings.TrimSpace(match[1])
	}
	if match := hudPulseRE.FindStringSubmatch(msg); len(match) == 2 {
		m.countdown = match[1] + "s"
	}

	detectBadge := "探查中"
	if m.countKnown {
		if m.count > 0 {
			m.found = true
			detectBadge = "已发现特殊奇波 ×" + formatHUDInt(m.count)
		} else {
			detectBadge = "未发现特殊奇波"
		}
	}

	foundSub := func(tip string) string {
		if targetHint != "" {
			return targetHint + " · " + tip
		}
		return tip
	}

	switch {
	case strings.HasPrefix(msg, "脉冲扫描中"):
		m.pulsing = true
		if m.countdown != "" {
			m.main = "脉冲扫描中 · 剩余 " + m.countdown
		} else {
			m.main = "脉冲扫描中"
		}
		m.badge = detectBadge
		if m.found {
			if targetHint != "" {
				m.sub = targetHint + " · F9 可切常驻"
			} else {
				m.sub = "已发现特殊奇波 ×" + formatHUDInt(m.count) + " · F9 可切常驻"
			}
		}
	case strings.HasPrefix(msg, "常驻"):
		m.pinned = true
		if m.found {
			m.main = "已发现特殊奇波 ×" + formatHUDInt(m.count)
			m.badge = "常驻雷达"
			m.sub = foundSub("F9 开关常驻")
		} else {
			m.main = "雷达常驻中"
			m.badge = detectBadge
		}
	case strings.HasPrefix(msg, "待机"):
		if m.found {
			m.main = "已发现特殊奇波 ×" + formatHUDInt(m.count)
			m.badge = "待机"
			m.sub = foundSub("F9 开关常驻")
		} else {
			m.main = "雷达待机"
		}
	default:
		if rt.State == "failed" || rt.State == "blocked" {
			m.main = "雷达异常"
		} else if m.found {
			m.main = "已发现特殊奇波 ×" + formatHUDInt(m.count)
			m.sub = foundSub("F9 开关常驻")
		}
	}
	return m
}

func (a *nativeApp) buildHUDMessageModel(game bool) hudModel {
	m := hudModel{kind: hudKindMessages, game: game, plugin: a.settings.PetPluginEnabled && a.settings.PetPluginPackage != ""}
	m.main = "暂无模组消息"
	if !m.plugin {
		m.main = "插件未启用"
		return m
	}
	info := readPetPluginRuntime(a.settings.PetPluginPackage)
	if !info.Active || !info.GameLive {
		a.resetHUDMessageRecency()
		return m
	}
	if a.hudMsgSeen == nil {
		a.hudMsgSeen = map[string]string{}
	}
	if a.hudMsgAt == nil {
		a.hudMsgAt = map[string]uint64{}
	}
	// 用每次轮询严格递增的序号记录变更先后，避免 Windows 时钟分辨率导致连续两次调用时间戳相同。
	a.hudMsgSeq++
	seq := a.hudMsgSeq
	eligible := map[string]bool{}
	bestID, bestMsg := "", ""
	var bestAt uint64
	bestLines, bestLen := 0, 0
	for _, mod := range a.loadPetPluginMods(a.settings.PetPluginPackage) {
		// 雷达本身由雷达视图展示，采集桥是工具箱内部模组，不占用消息卡片。
		if mod.ID == hudRadarModKey || mod.ID == "kogyoku.petbridge" {
			continue
		}
		rt, ok := info.Mods[mod.ID]
		if !ok || !modActuallyOn(rt.State, mod.Enabled) {
			continue
		}
		msg := strings.TrimSpace(rt.Message)
		lines := hudMessageLines(msg)
		if len(lines) == 0 {
			continue
		}
		eligible[mod.ID] = true
		if a.hudMsgSeen[mod.ID] != msg {
			a.hudMsgSeen[mod.ID] = msg
			a.hudMsgAt[mod.ID] = seq
		} else if _, ok := a.hudMsgAt[mod.ID]; !ok {
			a.hudMsgAt[mod.ID] = seq
		}
		at := a.hudMsgAt[mod.ID]
		better := bestID == ""
		if !better {
			switch {
			case at != bestAt:
				better = at > bestAt
			case len(lines) != bestLines:
				better = len(lines) > bestLines
			case len(msg) != bestLen:
				better = len(msg) > bestLen
			default:
				better = mod.ID < bestID
			}
		}
		if better {
			bestID, bestMsg, bestAt, bestLines, bestLen = mod.ID, msg, at, len(lines), len(msg)
		}
	}
	for id := range a.hudMsgSeen {
		if !eligible[id] {
			delete(a.hudMsgSeen, id)
			delete(a.hudMsgAt, id)
		}
	}
	if bestMsg == "" {
		return m
	}
	m.lines = hudMessageLines(bestMsg)
	if len(m.lines) == 0 {
		return m
	}
	m.main = m.lines[0]
	return m
}

func (a *nativeApp) resetHUDMessageRecency() {
	if len(a.hudMsgSeen) > 0 {
		clear(a.hudMsgSeen)
	}
	if len(a.hudMsgAt) > 0 {
		clear(a.hudMsgAt)
	}
}

// hudMessageLines 把模组上报的 CRLF 多行消息拆成可展示的行，去空行并限制行数与单行长度。
func hudMessageLines(raw string) []string {
	raw = strings.ReplaceAll(raw, "\r\n", "\n")
	raw = strings.ReplaceAll(raw, "\r", "\n")
	lines := make([]string, 0, hudMsgMaxLines)
	for _, line := range strings.Split(raw, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		if runes := []rune(line); len(runes) > hudMsgMaxLineLen {
			line = string(runes[:hudMsgMaxLineLen-1]) + "…"
		}
		lines = append(lines, line)
		if len(lines) >= hudMsgMaxLines {
			break
		}
	}
	return lines
}

func formatHUDInt(n int) string {
	if n == 0 {
		return "0"
	}
	var buf [12]byte
	i := len(buf)
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	return string(buf[i:])
}

func parseHUDCount(text string) (int, error) {
	n := 0
	for _, r := range text {
		if r < '0' || r > '9' {
			return 0, errInvalidHUDCount
		}
		n = n*10 + int(r-'0')
		if n > 9999 {
			return 0, errInvalidHUDCount
		}
	}
	return n, nil
}

var errInvalidHUDCount = &hudCountError{}

type hudCountError struct{}

func (*hudCountError) Error() string { return "invalid hud count" }
