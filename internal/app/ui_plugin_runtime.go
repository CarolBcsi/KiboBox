package app

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// 插件运行时信息：来自包内 runtime\status.json、logs 与采集桥配置，
// 用来在设置页把“现在到底跑没跑起来”讲清楚。

type pluginModIntent struct {
	on    bool
	until time.Time
}

type petModRuntime struct {
	State   string `json:"state"`
	Message string `json:"message"`
}

type petRuntimeFile struct {
	Runtime string `json:"runtime"`
	PID     int    `json:"pid"`
	Mods    []struct {
		ID      string `json:"id"`
		State   string `json:"state"`
		Message string `json:"message"`
	} `json:"mods"`
}

type petPluginRuntime struct {
	Active    bool   // status.json 是否在（宿主写过）
	State     string // ready / failed / 空
	PID       int
	Mods      map[string]petModRuntime
	UpdatedAt time.Time
	LogName   string
	LogAt     time.Time
	GameLive  bool // status.json 十秒内更新过，视为游戏仍在跑
}

func readPetPluginRuntime(digest string) petPluginRuntime {
	info := petPluginRuntime{Mods: map[string]petModRuntime{}}
	dir, err := petPluginPackageDir(configRoot(), digest)
	if err != nil {
		return info
	}
	runtimeDir := filepath.Join(dir, "runtime")
	if raw, err := os.ReadFile(filepath.Join(runtimeDir, "status.json")); err == nil && len(raw) < 64<<10 {
		var file petRuntimeFile
		if json.Unmarshal(raw, &file) == nil {
			info.Active = true
			info.State = file.Runtime
			info.PID = file.PID
			for _, mod := range file.Mods {
				info.Mods[mod.ID] = petModRuntime{State: mod.State, Message: mod.Message}
			}
			if stat, err := os.Stat(filepath.Join(runtimeDir, "status.json")); err == nil {
				info.UpdatedAt = stat.ModTime()
				info.GameLive = time.Since(stat.ModTime()) < 10*time.Second
			}
		}
	}
	if entries, err := os.ReadDir(filepath.Join(runtimeDir, "logs")); err == nil {
		for _, entry := range entries {
			if entry.IsDir() {
				continue
			}
			if stat, err := entry.Info(); err == nil && stat.ModTime().After(info.LogAt) {
				info.LogName, info.LogAt = entry.Name(), stat.ModTime()
			}
		}
	}
	return info
}

// readActivePetBridgeGamePID 轻量检查游戏宿主是否在跑且同步模组处于 active。
// 游戏未运行时仅做一次 os.Stat，不读文件内容，也不扫 logs 目录。
func readActivePetBridgeGamePID(digest string) (int, bool) {
	dir, err := petPluginPackageDir(configRoot(), digest)
	if err != nil {
		return 0, false
	}
	statusPath := filepath.Join(dir, "runtime", "status.json")
	stat, err := os.Stat(statusPath)
	if err != nil || time.Since(stat.ModTime()) >= 10*time.Second {
		return 0, false
	}
	raw, err := os.ReadFile(statusPath)
	if err != nil || len(raw) >= 64<<10 {
		return 0, false
	}
	var file petRuntimeFile
	if json.Unmarshal(raw, &file) != nil || file.PID <= 0 {
		return 0, false
	}
	for _, mod := range file.Mods {
		if mod.ID == "kogyoku.petbridge" && mod.State == "active" && strings.Contains(mod.Message, "大世界已就绪") {
			return file.PID, true
		}
	}
	return 0, false
}

// modStateLabel 把宿主上报的状态翻成中文；没有上报过时按开关状态兜底。
// 模组可以用自己的状态名（如 qibo.farm 的 idle / waiting_world / error），
// 已启动的模组不应再被误显示成「等待游戏」。
func modStateLabel(state string, enabled bool) string {
	switch state {
	case "active", "running", "hidden":
		if !enabled {
			return "已停用"
		}
		return "运行中"
	case "idle":
		if !enabled {
			return "已停用"
		}
		return "待命"
	case "starting":
		return "启动中"
	case "loading":
		return "加载中"
	case "retrying":
		return "重试中"
	case "waiting_world":
		if !enabled {
			return "已停用"
		}
		return "等待进入大世界"
	case "waiting_bridge":
		if !enabled {
			return "已停用"
		}
		return "等待同步桥"
	case "paused":
		if !enabled {
			return "已停用"
		}
		return "已暂停"
	case "error":
		if !enabled {
			return "已停用"
		}
		return "运行异常"
	case "disabled":
		return "已停用"
	case "failed":
		return "失败"
	case "blocked":
		return "依赖缺失"
	case "stop_failed":
		return "停止失败"
	}
	if enabled {
		return "等待游戏"
	}
	return "已停用"
}

func modStatusDetail(rt petModRuntime) string {
	message := strings.TrimSpace(rt.Message)
	switch rt.State {
	case "error", "failed", "blocked", "stop_failed":
		if message == "" {
			return "请点击顶部「日志目录」查看详情"
		}
		return message
	case "starting", "loading", "retrying", "waiting_world", "waiting_bridge", "paused", "idle":
		return message
	case "running", "active", "hidden":
		// 放行加载/异常提示，以及星结助手等明确上报的任务实时进度。
		for _, prefix := range []string{"巡回中", "星结中", "待命中", "等待", "加载", "正在加载", "运行异常", "加载失败", "初始化失败"} {
			if strings.HasPrefix(message, prefix) {
				return message
			}
		}
	}
	return ""
}

// pluginRuntimeInfo 缓存运行时状态一秒，避免每帧读 status.json。
func (a *nativeApp) pluginRuntimeInfo(digest string) petPluginRuntime {
	if a.pluginRuntimeDigest == digest && time.Since(a.pluginRuntimeAt) < time.Second {
		return a.pluginRuntime
	}
	a.pluginRuntime = readPetPluginRuntime(digest)
	a.pluginRuntimeDigest = digest
	a.pluginRuntimeAt = time.Now()
	return a.pluginRuntime
}

// effectiveModStateLabel 让开关状态先于宿主 status.json 更新：刚关掉时立刻显示
// 已停用（而不是等宿主下一次上报），刚打开时显示启动中，随后由定时刷新校正。
func effectiveModStateLabel(state string, enabled bool) string {
	switch state {
	case "active", "running":
		if !enabled {
			return "已停用"
		}
	case "disabled":
		if enabled {
			return "启动中"
		}
	}
	return modStateLabel(state, enabled)
}

// modActuallyOn 判断模组在游戏里是否真的在跑：状态以宿主 status.json 为准，
// 宿主还没上报时才回落到 enabled.ini 里的开关意图。
func modActuallyOn(state string, enabled bool) bool {
	switch state {
	case "active", "running", "starting":
		return true
	case "disabled", "failed", "blocked", "stop_failed":
		return false
	}
	return enabled
}

// petModPinnedState 从宿主上报的提示判断「常驻」是否开着；提示不认识时
// 返回 ok=false，由配置里的 always_on 兜底。
func petModPinnedState(rt petModRuntime) (pinned bool, ok bool) {
	switch {
	case strings.HasPrefix(rt.Message, "常驻"):
		return true, true
	case strings.HasPrefix(rt.Message, "待机"), strings.HasPrefix(rt.Message, "脉冲扫描中"):
		return false, true
	}
	return false, false
}

// pluginSwitch 和选项页同一套 44×26 胶囊开关。value 是游戏内的实际启停状态，
// 圆点位置放在 App 级 Signal 里由 OnFrame 推进：宿主状态变化（含外部改
// enabled.ini）时也会滑过去，自己点击时不重建页面，动画不会被打断。
func (a *nativeApp) pluginSwitch(key string, value bool, animateOnClick bool, apply func(bool)) ui.Element {
	return a.pluginSwitchSized(key, value, animateOnClick, apply, 44, 26)
}

// pluginSwitchSized 是同一套开关的尺寸变体：浮窗里用 40×23，和设置页的
// 44×26 共用位置信号，所以两边看到的是同一个滑动进度。
func (a *nativeApp) pluginSwitchSized(key string, value bool, animateOnClick bool, apply func(bool), width, height float32) ui.Element {
	if a.pluginSwitchPos == nil {
		a.pluginSwitchPos = map[string]*ui.Signal[float32]{}
		a.pluginSwitchLoops = map[string]*ui.FrameLoop{}
		a.pluginSwitchTargets = map[string]float32{}
		a.pluginSwitchLoopRev = map[string]int{}
	}
	if a.pluginSwitchLoopRev == nil {
		a.pluginSwitchLoopRev = map[string]int{}
	}
	pos := a.pluginSwitchPos[key]
	if pos == nil {
		initial := float32(0)
		if value {
			initial = 1
		}
		pos = ui.NewSignal(initial)
		a.pluginSwitchPos[key] = pos
	}
	curRev := 0
	if a.rev != nil {
		curRev = a.rev.Peek()
	}
	animateTo := func(target float32, fromBuild bool) {
		if loop := a.pluginSwitchLoops[key]; loop != nil && loop.Running() {
			sameTarget := math.Abs(float64(a.pluginSwitchTargets[key]-target)) < 0.01
			// 仅当同一次构建里（左栏/右栏共用同一 key）或点击事件触发且目标未变时复用；
			// 跨次整页重建时旧 loop 绑定在即将销毁的旧 Dynamic 作用域上，必须由新作用域接管，否则旧作用域 OnCleanup 会把动画杀停卡死。
			if sameTarget && (!fromBuild || a.pluginSwitchLoopRev[key] == curRev) {
				return
			}
			loop.Stop()
		}
		a.pluginSwitchTargets[key] = target
		if fromBuild {
			a.pluginSwitchLoopRev[key] = curRev
		} else {
			a.pluginSwitchLoopRev[key] = -1
		}
		start := pos.Peek()
		dur := math.Max(0.04, 0.18*math.Abs(float64(target-start)))
		elapsed := 0.0
		a.pluginSwitchLoops[key] = ui.OnFrame(func(f ui.Frame) bool {
			elapsed += f.Delta.Seconds()
			t := elapsed / dur
			if t >= 1 {
				pos.Set(target)
				return false
			}
			eased := 1 - math.Pow(1-t, 3)
			pos.Set(start + (target-start)*float32(eased))
			return true
		})
	}
	// 页面因轮询重建时，开关跟着宿主真实状态走；跨次重建由当前作用域平滑接管，避免旧作用域清理打断动画。
	want := float32(0)
	if value {
		want = 1
	}
	if math.Abs(float64(pos.Peek()-want)) > 0.01 {
		animateTo(want, true)
	}
	accent := a.pal.accentFill
	knob := height - 4
	travel := width - height
	track := ui.ButtonBase().Label("选项开关 "+key).Style(
		s.Width(width), s.Height(height), s.Radius(height/2), s.NoShrink(true),
		s.Dynamic(func() s.Attr {
			p := pos.Get()
			return s.Background(s.RGBA(
				uint8(120*(1-p)+float32(accent.R)*p),
				uint8(120*(1-p)+float32(accent.G)*p),
				uint8(120*(1-p)+float32(accent.B)*p),
				0.30*(1-p)+p,
			))
		}),
	)
	track.Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Height(s.Fill), s.Padding(2), s.Align(s.Center), s.Justify(s.Start)).Children(func() {
			ui.Box().Style(
				s.Width(knob), s.Height(knob), s.Radius(knob/2),
				s.Background(a.pal.paper),
				s.Shadow(s.BoxShadow{X: 0, Y: 1.5, Blur: 4, Spread: 0, Color: s.RGBA(0, 0, 0, 0.28)}),
				s.Dynamic(func() s.Attr { return s.Translate(travel*pos.Get(), 0) }),
			)
		})
	})
	track.OnClick(func() {
		next := !value
		if animateOnClick {
			target := float32(0)
			if next {
				target = 1
			}
			animateTo(target, false)
		}
		apply(next)
	})
	return track
}

// ensurePluginModPoll 只在模组列表展开、设置页打开时每秒看一眼宿主状态。
// 它不做整页刷新，只有状态/提示真的变了才重绘，让游戏内 F9 的变化能反映
// 到「默认开启常驻」开关上；开关点击本身是直接写配置，不依赖轮询。
func (a *nativeApp) ensurePluginModPoll() {
	if a.pluginPollScheduled {
		return
	}
	a.pluginPollScheduled = true
	var tick func()
	tick = func() {
		time.AfterFunc(time.Second, func() {
			if a.win == nil {
				a.pluginPollScheduled = false
				return
			}
			a.win.Update(func() {
				onPluginsPage := a.page != nil && a.page.Peek() == nativePagePlugins
				inSettings := a.settingsOpen != nil && a.settingsOpen.Peek()
				if !onPluginsPage && !inSettings {
					a.pluginPollScheduled = false
					return
				}
				a.pluginRuntimeAt = time.Time{}
				info := a.pluginRuntimeInfo(a.settings.PetPluginPackage)
				ids := make([]string, 0, len(info.Mods))
				for id := range info.Mods {
					ids = append(ids, id)
				}
				sort.Strings(ids)
				var b strings.Builder
				if info.GameLive {
					b.WriteString("live|")
				} else {
					b.WriteString("idle|")
				}
				for _, id := range ids {
					mod := info.Mods[id]
					detail := modStatusDetail(mod)
					// 其他模组的运行信息单独成栏展示，轮询指纹需包含完整消息才能实时刷新。
					if onPluginsPage && a.pluginSelectedModID == id && id != captureResultsModID {
						detail = strings.TrimSpace(mod.Message)
					}
					b.WriteString(id + "=" + mod.State + "|" + detail + ";")
					if pinned, ok := petModPinnedState(mod); ok {
						fmt.Fprintf(&b, "pinned=%t;", pinned)
					}
				}
				if onPluginsPage && a.pluginSelectedModID != "" {
					if a.pluginSelectedModID == captureResultsModID {
						b.WriteString(captureResultsStamp(a.settings.PetPluginPackage))
						b.WriteString(captureScoreRecommendationStamp(a.settings.PetPluginPackage))
						b.WriteString(captureWorkProtectStamp(a.settings.PetPluginPackage))
					}
					if stamp := pluginChecklistSourceStamp(a.settings.PetPluginPackage, a.pluginSelectedModID); stamp != "" {
						b.WriteString("cl=" + stamp + ";")
					}
				}
				if sig := b.String(); sig != a.pluginStatusSig {
					a.pluginStatusSig = sig
					a.invalidate()
				}
			})
			tick()
		})
	}
	tick()
}

// refreshPluginRuntimeSoon 在开关写入后补两次刷新：宿主每 0.5 秒重读模组状态，
// 等它把 status.json 写新，避免页面一直停在旧状态直到重开设置。
func (a *nativeApp) refreshPluginRuntimeSoon() {
	if a.win == nil {
		return
	}
	// 260ms 时滑动动画已结束，重建一次让状态文案按新的开关与宿主状态重算；
	// 700/1600ms 再清缓存，等宿主重读 enabled.ini 后把真实状态补上。
	time.AfterFunc(260*time.Millisecond, func() {
		if a.win == nil {
			return
		}
		a.win.Update(func() {
			if a.page != nil && a.page.Peek() == nativePageHome && a.homeState.tab == 2 && (a.settingsOpen == nil || !a.settingsOpen.Peek()) {
				a.syncSeedLiveSignals()
				return
			}
			a.invalidate()
		})
	})
	for _, delay := range []time.Duration{700 * time.Millisecond, 1600 * time.Millisecond} {
		time.AfterFunc(delay, func() {
			if a.win == nil {
				return
			}
			a.win.Update(func() {
				a.pluginRuntimeAt = time.Time{}
				if a.page != nil && a.page.Peek() == nativePageHome && a.homeState.tab == 2 && (a.settingsOpen == nil || !a.settingsOpen.Peek()) {
					a.syncSeedLiveSignals()
					return
				}
				a.invalidate()
			})
		})
	}
}

func (a *nativeApp) pluginModMutedRows(mods []petModInfo, emptyHint string) {
	if len(mods) == 0 {
		if emptyHint != "" {
			a.settingsRow(false, func() {
				ui.Text(emptyHint).Style(s.FontSize(12), s.TextColor(a.pal.muted))
			})
		}
		return
	}
	for _, item := range mods {
		a.settingsRow(false, func() {
			ui.Text(item.Name).Style(s.FontSize(13), s.TextColor(a.pal.muted), s.Padding(4, 0))
			if item.Version != "" {
				ui.Text(item.Version).Style(s.FontSize(11.5), s.TextColor(a.pal.muted))
			}
			ui.Box().Style(s.Grow(1))
			ui.Text("未启用").Style(s.FontSize(11.5), s.TextColor(a.pal.muted))
		})
	}
}

func (a *nativeApp) pluginModRows(digest string) {
	a.pluginModRowsFor(digest, a.loadPetPluginMods(digest), false)
}

func (a *nativeApp) pluginModRowsFor(digest string, mods []petModInfo, allowRemove bool) {
	a.ensurePluginModPoll()
	info := a.pluginRuntimeInfo(digest)
	if len(mods) == 0 {
		a.settingsRow(false, func() {
			ui.Text("这个包里没有可单独启停的模组").Style(s.FontSize(12.5), s.TextColor(a.pal.muted))
		})
		return
	}
	for _, mod := range mods {
		item := mod
		rt := info.Mods[item.ID]
		if !info.GameLive {
			// 游戏未运行时 status.json 是上次退出前留下的过期快照，不拿它覆盖 enabled.ini 开关意图。
			rt = petModRuntime{}
		}
		key := digest + "|" + item.ID
		// 开关展示游戏内实际启停；刚点击切换的 900ms 内先以用户意图为准，
		// 避免宿主（每 0.5s 重读）尚未更新 status.json 时把开关弹回去抖动一下。
		running := modActuallyOn(rt.State, item.Enabled)
		if pending, ok := a.pluginModPending[key]; ok {
			if running == pending.on || time.Now().After(pending.until) {
				delete(a.pluginModPending, key)
			} else {
				running = pending.on
			}
		}
		label := ui.NewSignal(effectiveModStateLabel(rt.State, running))
		badgeColor := a.pal.muted
		if rt.State == "failed" || rt.State == "stop_failed" {
			badgeColor = s.Hex("#c0492f")
		}
		cfg, hasCfg := readPetModConfig(digest, item.ID)
		hasDetails := item.Enabled && (item.Desc != "" || hasCfg)
		expanded := hasDetails && a.pluginModExpanded[key]
		a.settingsRow(false, func() {
			if hasDetails {
				caret := "▸"
				if expanded {
					caret = "▾"
				}
				btn := motionButton().Label("展开或收起 "+item.Name).Style(
					s.Height(28), s.Padding(4, 0), s.Radius(8), s.NoShrink(true),
					s.Background(s.Transparent), s.Hover(s.Background(a.pal.hover)), s.Gap(6), s.Align(s.Center),
				).Children(func() {
					ui.Text(item.Name).Style(s.FontSize(13), s.TextColor(a.pal.ink))
					if item.Version != "" {
						ui.Text(item.Version).Style(s.FontSize(11.5), s.TextColor(a.pal.muted))
					}
					ui.Dynamic(func() {
						ui.Text(label.Get()).Style(s.FontSize(11.5), s.TextColor(badgeColor))
					})
					ui.Text(caret).Style(s.FontSize(11), s.TextColor(a.pal.muted))
				})
				btn.OnClick(func() {
					if a.pluginModExpanded == nil {
						a.pluginModExpanded = map[string]bool{}
					}
					a.pluginModExpanded[key] = !expanded
					a.invalidate()
				})
			} else {
				ui.Text(item.Name).Style(s.FontSize(13), s.TextColor(a.pal.ink), s.Padding(4, 0))
				if item.Version != "" {
					ui.Text(item.Version).Style(s.FontSize(11.5), s.TextColor(a.pal.muted))
				}
				ui.Dynamic(func() {
					ui.Text(label.Get()).Style(s.FontSize(11.5), s.TextColor(badgeColor))
				})
			}
			ui.Box().Style(s.Grow(1))
			if allowRemove {
				a.settingsAction("移除", func() { a.removeExternalMod(digest, item) })
			}
			a.pluginSwitch(key, running, true, func(on bool) {
				if on {
					label.Set("启动中")
				} else {
					label.Set("已停用")
				}
				a.setPetPluginModEnabled(digest, item.ID, on)
			})
		})
		if expanded {
			if item.Desc != "" {
				a.settingsRow(false, func() {
					ui.Text(item.Desc).Style(s.FontSize(11.5), s.TextColor(a.pal.muted), s.Width(s.Fill), s.Padding(4, 14))
				})
			}
			if item.ID == "kogyoku.petbridge" {
				taken := a.settings.PetPluginEnabled && a.settings.PetPluginGameInstalled &&
					petGameSideState(a.petGameInstalledDir(), a.settings.PetPluginPackage) != petGameSideOurs
				a.petAutoSyncRows(digest, taken)
			}
			if item.ID == autoShopModID {
				a.autoShopInlineRows(digest, cfg)
			}
			if hasCfg {
				actionsTop := strings.EqualFold(strings.TrimSpace(cfg.ActionsPosition), "top")
				if actionsTop && len(cfg.Actions) > 0 {
					a.pluginConfigActionsRow(digest, item.ID, cfg)
				}
				a.pluginConfigHeader(item.Name, item.Desc, cfg)
				var advFields []petModField
				lastGroup := ""
				for _, field := range cfg.Fields {
					if !petModFieldVisible(field, cfg) {
						continue
					}
					if field.Advanced {
						advFields = append(advFields, field)
						continue
					}
					if field.Group != lastGroup {
						lastGroup = field.Group
						if lastGroup != "" {
							a.pluginConfigGroupRow(lastGroup)
						}
					}
					a.pluginConfigRowWithFields(digest, item.ID, cfg.Fields, field, cfg.Values, false)
				}
				if len(advFields) > 0 {
					advKey := digest + "|" + item.ID
					advOpen := a.pluginConfigAdvOpen[advKey]
					arrow := "▸"
					hint := "点击展开"
					if advOpen {
						arrow = "▾"
						hint = "点击收起"
					}
					a.settingsRow(false, func() {
						btn := motionButton().Label("切换高级设置").Style(
							s.Grow(1), s.MinWidth(0), s.Padding(8, 12), s.Radius(10),
							s.Background(a.pal.paper), s.BorderWidth(1), s.BorderColor(a.pal.line),
							s.Hover(s.Background(a.pal.hover)), s.Align(s.Center), s.Justify(s.SpaceBetween),
						).Children(func() {
							ui.Text(fmt.Sprintf("%s 高级设置与快捷键（%d 项）", arrow, len(advFields))).Style(
								s.FontSize(12), s.FontWeight(s.Semibold), s.TextColor(a.pal.ink),
							)
							ui.Text(hint).Style(s.FontSize(11.5), s.TextColor(a.pal.muted))
						})
						btn.OnClick(func() {
							if a.pluginConfigAdvOpen == nil {
								a.pluginConfigAdvOpen = map[string]bool{}
							}
							a.pluginConfigAdvOpen[advKey] = !advOpen
							a.invalidate()
						})
					})
					if advOpen {
						advGroup := ""
						for _, field := range advFields {
							if field.Group != advGroup {
								advGroup = field.Group
								if advGroup != "" {
									a.pluginConfigGroupRow(advGroup)
								}
							}
							a.pluginConfigRowWithFields(digest, item.ID, cfg.Fields, field, cfg.Values, false)
						}
					}
				}
				if !actionsTop && len(cfg.Actions) > 0 {
					a.pluginConfigActionsRow(digest, item.ID, cfg)
				}
			}
		}
	}
}

// pluginConfigHeader 展示配置页自己的标题和整段说明。
func (a *nativeApp) pluginConfigHeader(modName, modDesc string, cfg petModConfig) {
	if title := strings.TrimSpace(cfg.Title); title != "" && title != modName {
		a.settingsRow(false, func() {
			ui.Text(title).Style(s.FontSize(13), s.FontWeight(s.Bold), s.TextColor(a.pal.ink), s.Width(s.Fill), s.Padding(4, 14))
		})
	}
	if desc := strings.TrimSpace(cfg.Desc); desc != "" && desc != strings.TrimSpace(modDesc) {
		a.settingsRow(false, func() {
			ui.Text(desc).Style(s.FontSize(11.5), s.TextColor(a.pal.muted), s.Width(s.Fill), s.LineHeight(1.5), s.Padding(4, 14))
		})
	}
	a.settingsRow(false, func() {
		ui.Text("配置").Style(s.FontSize(12), s.TextColor(a.pal.muted), s.Padding(4, 14))
	})
}

// pluginConfigGroupRow 在分组切换处插入标题。
func (a *nativeApp) pluginConfigGroupRow(group string) {
	a.settingsRow(false, func() {
		ui.Text(group).Style(s.FontSize(12), s.FontWeight(s.Bold), s.TextColor(a.pal.ink), s.Width(s.Fill), s.Padding(4, 14))
	})
}

// pluginConfigActionsRow 渲染 config.ui.json 的动作按钮；点击后写入动作值并生成新的 revision。
func (a *nativeApp) pluginConfigActionsRow(digest, modID string, cfg petModConfig) {
	info := a.pluginRuntimeInfo(digest)
	modState := ""
	if info.GameLive {
		modState = info.Mods[modID].State
	}
	visible := make([]petModAction, 0, len(cfg.Actions))
	for _, act := range cfg.Actions {
		if petModActionVisibleWithConfig(act, cfg, modState) {
			visible = append(visible, act)
		}
	}
	if len(visible) == 0 {
		return
	}
	a.settingsRow(false, func() {
		ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(8), s.Padding(8, 14)).Children(func() {
			ui.Text("操作 · 修改即保存").Style(s.FontSize(12), s.TextColor(a.pal.muted))
			ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Gap(8), s.Align(s.Center)).Children(func() {
				primaryTop := strings.EqualFold(strings.TrimSpace(cfg.ActionsPosition), "top")
				for i, act := range visible {
					action := act
					label := strings.TrimSpace(action.Label)
					if label == "" {
						label = action.ID
					}
					bg := a.pal.paper
					border := a.pal.line
					fg := a.pal.accent
					hoverBg := a.pal.hover
					isDanger := strings.EqualFold(action.Variant, "danger")
					isPrimary := (primaryTop && i == 0) || strings.EqualFold(action.Variant, "primary") || isDanger
					if isDanger {
						bg = s.Hex("#c0492f")
						border = s.Hex("#c0492f")
						fg = s.Hex("#ffffff")
						hoverBg = s.Hex("#a63c25")
					} else if isPrimary {
						bg = a.pal.accent
						border = a.pal.accent
						fg = s.Hex("#ffffff")
						hoverBg = a.pal.accent
					}
					btn := motionButton().Label("执行 "+label).Style(
						s.Height(30), s.Padding(0, 12), s.Radius(8), s.NoShrink(true),
						s.Background(bg), s.BorderWidth(1), s.BorderColor(border),
						s.Hover(s.Background(hoverBg)), s.Align(s.Center), s.Justify(s.Center),
					).Children(func() {
						ui.Text(label).Style(s.FontSize(12.5), s.TextColor(fg), s.NoWrap(true))
					})
					btn.OnClick(func() { a.runModAction(digest, modID, cfg, action) })
				}
			})
		})
	})
}

func (a *nativeApp) runModAction(digest, modID string, cfg petModConfig, action petModAction) {
	info := a.pluginRuntimeInfo(digest)
	a.runModActionWithRuntime(digest, modID, cfg, action, info.Mods[modID])
}

func (a *nativeApp) schedulePluginFeedbackInvalidate(delay time.Duration) {
	time.AfterFunc(delay, func() {
		if a.shuttingDown || a.win == nil {
			return
		}
		a.win.Update(func() { a.invalidate() })
	})
}

func (a *nativeApp) toggleModActionField(digest, modID string, cfg petModConfig, action petModAction, rt petModRuntime) {
	if action.ToggleField == "" {
		a.runModActionWithRuntime(digest, modID, cfg, action, rt)
		return
	}
	nextOn := !petModActionToggleOn(action, cfg)
	fbKey := digest + "|" + modID
	if a.pluginActionFeedback == nil {
		a.pluginActionFeedback = map[string]pluginActionFeedback{}
	}
	label := strings.TrimSpace(action.Label)
	if label == "" {
		label = action.ID
	}
	if err := writeModOption(digest, modID, action.ToggleField, modBoolText(nextOn)); err != nil {
		a.petPluginMessage = "写入模组开关失败：" + err.Error()
		a.pluginActionFeedback[fbKey] = pluginActionFeedback{
			ActionID:  action.ID,
			Label:     label,
			At:        time.Now(),
			ErrorText: err.Error(),
		}
		a.schedulePluginFeedbackInvalidate(12200 * time.Millisecond)
	} else {
		a.petPluginMessage = ""
		val := nextOn
		a.pluginActionFeedback[fbKey] = pluginActionFeedback{
			ActionID:    action.ID,
			Label:       label,
			At:          time.Now(),
			BaseMessage: strings.TrimSpace(rt.Message),
			ToggleOn:    &val,
		}
		a.schedulePluginFeedbackInvalidate(6200 * time.Millisecond)
	}
	a.refreshPluginRuntimeSoon()
	a.invalidate()
}

func (a *nativeApp) runModActionWithRuntime(digest, modID string, cfg petModConfig, action petModAction, rt petModRuntime) {
	a.runModActionWithFeedback(digest, modID, cfg, action, rt, true)
}

func (a *nativeApp) runModActionWithFeedback(digest, modID string, cfg petModConfig, action petModAction, rt petModRuntime, showSuccessFeedback bool) {
	updates := map[string]string{}
	if action.SavesFields() {
		saved := map[string]string{}
		if dir, err := petPluginPackageDir(configRoot(), digest); err == nil {
			saved = readModOptions(filepath.Join(dir, "runtime", "config", modID+".ini"))
		}
		for _, field := range cfg.Fields {
			if value, ok := a.pendingModFieldUpdate(digest, modID, field, saved); ok {
				updates[field.Key] = value
			}
		}
	}
	for k, v := range action.Values {
		// revision 由工具箱统一生成，描述符不允许动作自带。
		if k == "revision" {
			continue
		}
		updates[k] = v
	}
	updates["revision"] = newModRevision()
	fbKey := digest + "|" + modID
	if a.pluginActionFeedback == nil {
		a.pluginActionFeedback = map[string]pluginActionFeedback{}
	}
	label := action.ResolveLabel(cfg)
	if err := writeModOptions(digest, modID, updates); err != nil {
		a.petPluginMessage = "写入模组操作失败：" + err.Error()
		a.pluginActionFeedback[fbKey] = pluginActionFeedback{
			ActionID:  action.ID,
			Label:     label,
			At:        time.Now(),
			ErrorText: err.Error(),
		}
		a.schedulePluginFeedbackInvalidate(12200 * time.Millisecond)
	} else {
		if a.pluginConfigNumEdit != nil || a.pluginConfigNumEditSigs != nil {
			prefix := digest + "|" + modID + "|"
			for k := range a.pluginConfigNumEdit {
				if strings.HasPrefix(k, prefix) {
					delete(a.pluginConfigNumEdit, k)
				}
			}
			for k, sig := range a.pluginConfigNumEditSigs {
				if strings.HasPrefix(k, prefix) && sig != nil && sig.Peek() {
					sig.Set(false)
				}
			}
		}
		a.petPluginMessage = ""
		if showSuccessFeedback {
			a.pluginActionFeedback[fbKey] = pluginActionFeedback{
				ActionID:    action.ID,
				Label:       label,
				At:          time.Now(),
				BaseMessage: strings.TrimSpace(rt.Message),
			}
			a.schedulePluginFeedbackInvalidate(1250 * time.Millisecond)
			a.schedulePluginFeedbackInvalidate(6200 * time.Millisecond)
		} else {
			delete(a.pluginActionFeedback, fbKey)
		}
	}
	a.refreshPluginRuntimeSoon()
	a.invalidate()
}

// pendingModFieldUpdate 收集尚未提交的文本/数值输入，供 save_fields=true 的动作一并保存。
func (a *nativeApp) pendingModFieldUpdate(digest, modID string, field petModField, saved map[string]string) (string, bool) {
	key := digest + "|" + modID + "|" + field.Key
	switch field.Type {
	case "text":
		sig := a.pluginConfigTextSigs[key]
		if sig == nil {
			return "", false
		}
		normalized := normalizeModText(sig.Peek(), field)
		if normalized == strings.TrimSpace(saved[field.Key]) {
			return "", false
		}
		return normalized, true
	case "integer", "number":
		sig := a.pluginConfigNumSigs[key]
		if sig == nil {
			return "", false
		}
		value, ok := petModFieldNumber(sig.Peek(), field)
		if !ok {
			return "", false
		}
		text := formatModNumber(field, value)
		if current, curOK := petModFieldNumber(saved[field.Key], field); curOK && text == formatModNumber(field, current) {
			return "", false
		}
		return text, true
	}
	return "", false
}

// pluginConfigRow 把 config.ui.json 的项渲染成可改的控件，写入 [options] 段。
func (a *nativeApp) pluginConfigRow(digest, modID string, field petModField, values map[string]string) {
	a.pluginConfigRowWithFields(digest, modID, nil, field, values, false)
}

func (a *nativeApp) pluginConfigRowAt(digest, modID string, field petModField, values map[string]string, first bool) {
	a.pluginConfigRowWithFields(digest, modID, nil, field, values, first)
}

func (a *nativeApp) pluginConfigRowWithFields(digest, modID string, allFields []petModField, field petModField, values map[string]string, first bool) {
	raw, hasRaw := values[field.Key]
	label := strings.TrimSpace(field.Label)
	if label == "" {
		label = field.Key
	}
	notice := ""
	switch field.Type {
	case "integer", "number":
		if hasRaw {
			if _, ok := petModFieldNumber(raw, field); !ok {
				notice = "已保存的值无效，当前显示默认值"
			}
		}
	case "checkbox":
		if hasRaw {
			if _, ok := petModCheckboxValue(raw, field.Default); !ok {
				notice = "已保存的值无效，当前显示默认值"
			}
		}
	case "select":
		if hasRaw && strings.TrimSpace(raw) != "" {
			matched := false
			for _, opt := range field.Options {
				if opt.Value == strings.TrimSpace(raw) {
					matched = true
					break
				}
			}
			if !matched {
				notice = "已保存的值无效，当前显示默认值"
			}
		}
	case "multi_select":
		if hasRaw && strings.TrimSpace(raw) != "" && !(field.AllowsEmpty() && strings.EqualFold(strings.TrimSpace(raw), "none")) {
			if _, ok := pluginMultiSelectParse(raw, field.Options); !ok {
				notice = "已保存的值无效，当前显示默认值"
			}
		}
	case "hotkey":
		if _, _, _, _, ok := petModHotkeyRead(field, values); !ok {
			notice = "已保存的热键无效，当前显示默认值"
		}
	}
	if field.Type == "notice" {
		msg := strings.TrimSpace(field.Desc)
		if msg == "" {
			msg = strings.TrimSpace(field.Label)
		}
		if msg != "" {
			a.settingsRow(first, func() {
				ui.Text(msg).Style(s.Grow(1), s.MinWidth(0), s.FontSize(11.5), s.TextColor(a.pal.muted), s.LineHeight(1.45), s.Padding(4, 2))
			})
		}
		return
	}
	if field.Type == "checklist" {
		a.pluginChecklistRow(digest, modID, field, values, raw, first)
		return
	}
	if field.Type == "ordered_list" {
		a.pluginOrderedListRow(digest, modID, allFields, field, values, raw, hasRaw, first)
		return
	}
	if field.Type == "per_option_int" {
		a.pluginPerOptionIntRow(digest, modID, allFields, field, values, raw, first)
		return
	}
	if field.Type == "multi_select" {
		selectedList := pluginMultiSelectCurrentValuesWithPresence(raw, hasRaw, field)
		selectedSet := make(map[string]bool, len(selectedList))
		for _, v := range selectedList {
			selectedSet[v] = true
		}
		minSel := field.EffectiveMinSelect()
		maxSel := field.MaxSelect
		noticeKey := digest + "|" + modID + "|" + field.Key
		limitNotice := a.pluginMultiSelectNotice[noticeKey]
		a.settingsRow(first, func() {
			ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(8), s.Padding(6, 14, 8, 2)).Children(func() {
				ui.Column().Style(s.Width(s.Fill), s.Gap(2)).Children(func() {
					ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8), s.Wrap(true)).Children(func() {
						ui.Text(label).Style(s.FontSize(12.5), s.TextColor(a.pal.ink), s.NoWrap(true))
						if maxSel > 0 {
							ui.Row().Style(
								s.Height(20), s.Padding(0, 7), s.Radius(999), s.NoShrink(true),
								s.Background(a.pal.accentSoft), s.Align(s.Center), s.Justify(s.Center),
							).Children(func() {
								ui.Text(fmt.Sprintf("已选 %d / %d", len(selectedList), maxSel)).Style(s.FontSize(10.5), s.TextColor(a.pal.accent), s.NoWrap(true))
							})
						} else if len(selectedList) > 1 {
							ui.Row().Style(
								s.Height(20), s.Padding(0, 7), s.Radius(999), s.NoShrink(true),
								s.Background(a.pal.accentSoft), s.Align(s.Center), s.Justify(s.Center),
							).Children(func() {
								ui.Text(fmt.Sprintf("已选 %d 项", len(selectedList))).Style(s.FontSize(10.5), s.TextColor(a.pal.accent), s.NoWrap(true))
							})
						}
					})
					if field.Desc != "" {
						ui.Text(field.Desc).Style(s.FontSize(11.5), s.TextColor(a.pal.muted), s.Width(s.Fill), s.LineHeight(1.5))
					}
					if notice != "" {
						ui.Text(notice).Style(s.FontSize(11), s.TextColor(s.Hex("#c08a2f")), s.Width(s.Fill))
					}
					if limitNotice != "" {
						ui.Text(limitNotice).Style(s.FontSize(11), s.TextColor(s.Hex("#c08a2f")), s.Width(s.Fill))
					}
				})
				ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Gap(6), s.Align(s.Center)).Children(func() {
					atMax := maxSel > 0 && len(selectedList) >= maxSel
					for _, opt := range field.Options {
						option := opt
						selected := selectedSet[option.Value]
						bg := a.pal.paper
						border := a.pal.line
						fg := a.pal.ink
						hoverBg := a.pal.hover
						if selected {
							bg = a.pal.accent
							border = a.pal.accent
							fg = s.Hex("#ffffff")
							hoverBg = a.pal.accent
						} else if atMax {
							fg = a.pal.muted
						}
						btn := motionButton().Label(label+" "+option.Label).Style(
							s.Height(28), s.Padding(0, 12), s.Radius(14), s.NoShrink(true),
							s.Background(bg), s.BorderWidth(1), s.BorderColor(border),
							s.Hover(s.Background(hoverBg)), s.Align(s.Center), s.Justify(s.Center),
						).Children(func() {
							ui.Text(option.Label).Style(s.FontSize(12), s.TextColor(fg), s.NoWrap(true))
						})
						btn.OnClick(func() {
							nextSet := make(map[string]bool, len(selectedSet)+1)
							for k, v := range selectedSet {
								if v {
									nextSet[k] = true
								}
							}
							if nextSet[option.Value] {
								if len(nextSet) <= minSel {
									return
								}
								delete(nextSet, option.Value)
								if a.pluginMultiSelectNotice != nil {
									delete(a.pluginMultiSelectNotice, noticeKey)
								}
							} else {
								if maxSel > 0 && len(nextSet) >= maxSel {
									if a.pluginMultiSelectNotice == nil {
										a.pluginMultiSelectNotice = map[string]string{}
									}
									a.pluginMultiSelectNotice[noticeKey] = fmt.Sprintf("最多可选 %d 项，请先取消一项后再选", maxSel)
									a.invalidate()
									return
								}
								nextSet[option.Value] = true
								if a.pluginMultiSelectNotice != nil {
									delete(a.pluginMultiSelectNotice, noticeKey)
								}
							}
							nextVals := make([]string, 0, len(nextSet))
							for _, item := range field.Options {
								if nextSet[item.Value] {
									nextVals = append(nextVals, item.Value)
								}
							}
							serialized := strings.Join(nextVals, ",")
							if len(nextVals) == 0 && field.AllowsEmpty() {
								serialized = "none"
							}
							if err := writeModOption(digest, modID, field.Key, serialized); err != nil {
								a.petPluginMessage = "写入模组配置失败：" + err.Error()
							} else {
								a.petPluginMessage = ""
							}
							a.invalidate()
						})
					}
				})
			})
		})
		return
	}
	if field.Type == "select" && !pluginSelectUsesDropdown(field.Options) && pluginSelectNeedsWrap(field.Options) {
		curVal := pluginSelectCurrentValue(raw, field)
		a.settingsRow(first, func() {
			ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(8), s.Padding(6, 14, 8, 2)).Children(func() {
				ui.Column().Style(s.Width(s.Fill), s.Gap(2)).Children(func() {
					ui.Text(label).Style(s.FontSize(12.5), s.TextColor(a.pal.ink), s.Width(s.Fill))
					if field.Desc != "" {
						ui.Text(field.Desc).Style(s.FontSize(11.5), s.TextColor(a.pal.muted), s.Width(s.Fill), s.LineHeight(1.5))
					}
					if notice != "" {
						ui.Text(notice).Style(s.FontSize(11), s.TextColor(s.Hex("#c08a2f")), s.Width(s.Fill))
					}
				})
				ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Gap(6), s.Align(s.Center)).Children(func() {
					for _, opt := range field.Options {
						option := opt
						selected := option.Value == curVal
						bg := a.pal.paper
						border := a.pal.line
						fg := a.pal.ink
						hoverBg := a.pal.hover
						if selected {
							bg = a.pal.accent
							border = a.pal.accent
							fg = s.Hex("#ffffff")
							hoverBg = a.pal.accent
						}
						btn := motionButton().Label(label+" "+option.Label).Style(
							s.Height(28), s.Padding(0, 12), s.Radius(14), s.NoShrink(true),
							s.Background(bg), s.BorderWidth(1), s.BorderColor(border),
							s.Hover(s.Background(hoverBg)), s.Align(s.Center), s.Justify(s.Center),
						).Children(func() {
							ui.Text(option.Label).Style(s.FontSize(12), s.TextColor(fg), s.NoWrap(true))
						})
						btn.OnClick(func() {
							if option.Value == curVal {
								return
							}
							if err := writeModOption(digest, modID, field.Key, option.Value); err != nil {
								a.petPluginMessage = "写入模组配置失败：" + err.Error()
							} else {
								a.petPluginMessage = ""
							}
							a.invalidate()
						})
					}
				})
			})
		})
		return
	}
	a.settingsRow(first, func() {
		ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2), s.Padding(4, 14, 4, 2)).Children(func() {
			if field.Key == "work_min_score" && modID == captureResultsModID {
				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8), s.Wrap(true)).Children(func() {
					ui.Text(label).Style(s.FontSize(12.5), s.TextColor(a.pal.ink), s.NoWrap(true))
					a.pluginScoreRecommendation(digest, modID, field, raw)
				})
			} else {
				ui.Text(label).Style(s.FontSize(12.5), s.TextColor(a.pal.ink), s.Width(s.Fill))
			}
			if field.Desc != "" {
				ui.Text(field.Desc).Style(s.FontSize(11.5), s.TextColor(a.pal.muted), s.Width(s.Fill), s.LineHeight(1.5))
			}
			if modID == captureResultsModID && field.Key == "work_score_mode" && pluginSelectCurrentValue(raw, field) == "auto" {
				targetJobs := parseCaptureWorkJobIDs(values["work_job"])
				a.pluginWorkAutoScorePreview(digest, targetJobs)
			}
			if modID == captureResultsModID && field.Key == "protect_other_work_mode" && pluginSelectCurrentValue(raw, field) == "auto" {
				targetJobs := parseCaptureWorkJobIDs(values["work_job"])
				a.pluginWorkProtectPreview(digest, targetJobs)
			}
			if notice != "" {
				ui.Text(notice).Style(s.FontSize(11), s.TextColor(s.Hex("#c08a2f")), s.Width(s.Fill))
			}
		})
		switch field.Type {
		case "integer", "number":
			ui.Column().Style(s.Align(s.End), s.Gap(6)).Children(func() {
				presets := petModFieldPresets(field)
				if len(presets) > 0 {
					current, _ := petModFieldNumber(raw, field)
					labels := make([]string, len(presets))
					values := make([]string, len(presets))
					curVal := ""
					for i, preset := range presets {
						labels[i] = petModFieldPresetLabel(field.Key, preset)
						values[i] = strconv.Itoa(preset)
						if float64(preset) == current {
							curVal = values[i]
						}
					}
					a.settingsSegmented(labels, values, &curVal, func(val string) {
						key := digest + "|" + modID + "|" + field.Key
						a.pluginNumDraftSignal(key, val).Set(val)
						a.pluginNumValSignal(key, val).Set(val)
						a.setPluginNumEditing(key, false)
						prevMsg := a.petPluginMessage
						if err := writeModOption(digest, modID, field.Key, val); err != nil {
							a.petPluginMessage = "写入模组配置失败：" + err.Error()
							a.invalidate()
							return
						}
						a.petPluginMessage = ""
						if prevMsg != "" || pluginConfigFieldHasDependents(allFields, field.Key) {
							a.invalidate()
						}
					})
				}
				a.pluginNumberStepper(digest, modID, allFields, field, raw)
			})
		case "checkbox":
			on, _ := petModCheckboxValue(raw, field.Default)
			// 「默认开启常驻」同时反映游戏内 F9 的实时状态：宿主
			// status.json 的提示以「常驻：」开头就说明现在常驻着。
			if field.Key == "always_on" {
				if pinned, ok := petModPinnedState(a.pluginRuntimeInfo(digest).Mods[modID]); ok {
					on = pinned
				}
			}
			a.pluginSwitch("cfg|"+digest+"|"+modID+"|"+field.Key, on, true, func(value bool) {
				if err := writeModOption(digest, modID, field.Key, modBoolText(value)); err != nil {
					a.petPluginMessage = "写入模组配置失败：" + err.Error()
				}
				if field.Key == "always_on" {
					command := "off:"
					if value {
						command = "on:"
					}
					// always_on 决定下次进图的初始值；command 带序号，运行时模组
					// 每次看到新序号就立即切换常驻，不必重进图。
					command += strconv.FormatInt(time.Now().UnixNano(), 10)
					if err := writeModOption(digest, modID, "command", command); err != nil {
						a.petPluginMessage = "写入模组配置失败：" + err.Error()
					}
				}
				a.invalidate()
			})
		case "select":
			if len(field.Options) > 0 {
				if pluginSelectUsesDropdown(field.Options) {
					a.pluginSelectDropdown(digest, modID, field, raw)
					break
				}
				curVal := pluginSelectCurrentValue(raw, field)
				labels := make([]string, len(field.Options))
				values := make([]string, len(field.Options))
				for i, opt := range field.Options {
					labels[i] = opt.Label
					values[i] = opt.Value
				}
				needRefresh := pluginConfigFieldHasDependents(allFields, field.Key) ||
					(modID == captureResultsModID && (field.Key == "work_score_mode" || field.Key == "protect_other_work_mode"))
				a.settingsSegmented(labels, values, &curVal, func(val string) {
					prevMsg := a.petPluginMessage
					if err := writeModOption(digest, modID, field.Key, val); err != nil {
						a.petPluginMessage = "写入模组配置失败：" + err.Error()
						a.invalidate()
						return
					}
					a.petPluginMessage = ""
					if prevMsg != "" || needRefresh {
						a.invalidate()
					}
				})
			}
		case "hotkey":
			a.pluginHotkeyRecorder(digest, modID, field, values)
		case "text":
			a.pluginTextInput(digest, modID, field, raw)
		}
	})
	if field.Type == "checkbox" && field.Key == "always_on" {
		a.settingsRow(false, func() {
			ui.Text("开关会跟随游戏内 F9 的实时状态；这里改动只决定进图时的初始常驻，重载模组后生效").Style(s.FontSize(11.5), s.TextColor(a.pal.muted), s.Width(s.Fill), s.Padding(4, 14))
		})
	}
}

// pluginSelectUsesDropdown 对选项较多的 select 改用可搜索滚动下拉框，避免像 68 项奇波系列把页面铺满。
func pluginSelectUsesDropdown(options []petModOption) bool {
	return len(options) > 10
}

// pluginSelectDropdown 渲染带搜索和滚动的单选下拉框，复用工具箱现有玻璃弹层。
func (a *nativeApp) pluginSelectDropdown(digest, modID string, field petModField, raw string) {
	if a.pluginSelectOpen == nil {
		a.pluginSelectOpen = map[string]*ui.Signal[bool]{}
	}
	curVal := pluginSelectCurrentValue(raw, field)
	curLabel := curVal
	defVal := field.Options[0].Value
	if field.Default != nil {
		defVal = strings.TrimSpace(fmt.Sprint(field.Default))
	}
	for _, opt := range field.Options {
		if opt.Value == curVal {
			curLabel = opt.Label
			break
		}
	}
	active := curVal != defVal
	label := strings.TrimSpace(field.Label)
	if label == "" {
		label = field.Key
	}
	openKey := "modcfg|" + digest + "|" + modID + "|" + field.Key
	open := a.pluginSelectOpen[openKey]
	if open == nil {
		open = ui.NewSignal(false)
		a.pluginSelectOpen[openKey] = open
	}

	triggerW := float32(240)
	bg, border := a.pal.paper, a.pal.line
	textColor := a.pal.ink
	if active {
		bg, border = a.pal.accentSoft, a.pal.accent
		textColor = a.pal.accent
	}
	triggerAttrs := []s.Attr{
		s.Width(triggerW), s.Height(36), s.Padding(0, 11), s.Radius(8), s.NoShrink(true),
		s.Background(bg), s.BorderWidth(1), s.BorderColor(border),
	}
	if !active {
		triggerAttrs = append(triggerAttrs, s.Hover(s.Background(a.pal.hover)))
	}
	trigger := motionButton().Style(triggerAttrs...).Label("下拉选择 " + label).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.MinWidth(0), s.Align(s.Center), s.Gap(8)).Children(func() {
			tAttrs := []s.Attr{s.FontSize(12.5), s.TextColor(textColor), s.Grow(1), s.MinWidth(0), s.Ellipsis(curLabel), s.NoWrap(true)}
			if active {
				tAttrs = append(tAttrs, s.FontWeight(s.Bold))
			}
			ui.Text(curLabel).Style(tAttrs...)
			// 包一层 Dynamic，开关状态变化时只翻转箭头，避免重建整页导致弹层信号被重置而关不掉。
			ui.Dynamic(func() {
				a.petChevron(open.Get())
			})
		})
	})

	optLabels := make([]string, len(field.Options))
	for i, opt := range field.Options {
		optLabels[i] = opt.Label
	}
	panelW := max32(triggerW, min32(360, petSelectPanelWidth(optLabels, 12.5)))
	innerW := panelW - 10
	maxViewH := float32(280)
	fullListH := float32(len(field.Options)*33 + 2)
	estListH := min32(fullListH, maxViewH)
	estPanelH := estListH + 48
	popLayout := a.popoverLayout("select:" + openKey)

	trigger.OnClick(func() {
		next := !open.Peek()
		for k, sig := range a.pluginSelectOpen {
			if k != openKey && sig != nil && sig.Peek() {
				sig.Set(false)
			}
		}
		if next {
			a.scrollState("popover:"+openKey).ScrollTo(0, 0)
			a.prepareAnchoredPopover(popLayout, trigger, panelW, estPanelH)
		}
		open.Set(next)
	})

	a.anchoredPopoverDialog(trigger, open, popLayout, "plugin-select-popover", panelW, estPanelH, nil, func() {
		querySig := ui.NewSignal("")
		a.glassPopoverCard(panelW, 5, func() {
			a.searchField("搜索选项", querySig, s.Width(innerW), s.Height(32), s.Radius(9), s.Padding(0, 6, 0, 9))
			ui.Dynamic(func() {
				q := strings.ToLower(strings.TrimSpace(querySig.Get()))
				filtered := make([]petModOption, 0, len(field.Options))
				for _, opt := range field.Options {
					if q == "" || strings.Contains(strings.ToLower(opt.Label), q) || strings.Contains(strings.ToLower(opt.Value), q) {
						filtered = append(filtered, opt)
					}
				}
				if len(filtered) == 0 {
					ui.Box().Style(s.Width(innerW), s.Height(40), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
						ui.Text("没有匹配的选项").Style(s.FontSize(12), s.TextColor(a.pal.muted))
					})
					return
				}
				listH := float32(len(filtered)*33 + 2)
				viewH := min32(listH, maxViewH)
				ui.ScrollView().TrackScroll(a.scrollState("popover:"+openKey)).Style(s.Width(innerW), s.Height(viewH), s.MinHeight(0)).Children(func() {
					ui.Column().Style(s.Width(innerW), s.Height(listH), s.Gap(1)).Children(func() {
						for _, opt := range filtered {
							option := opt
							selected := option.Value == curVal
							rowBG := s.RGBA(0, 0, 0, 0)
							rowFG := a.pal.ink
							if selected {
								rowBG = a.pal.accentSoft
								rowFG = a.pal.accent
							}
							rowAttrs := []s.Attr{
								s.Width(innerW), s.MinHeight(32), s.Padding(7, 9), s.Radius(9), s.Gap(8),
								s.Align(s.Center), s.Background(rowBG), s.Cursor(s.CursorPointer),
							}
							optTextAttrs := []s.Attr{s.FontSize(12.5), s.TextColor(rowFG), s.Grow(1), s.MinWidth(0), s.Ellipsis(option.Label), s.NoWrap(true)}
							if selected {
								optTextAttrs = append(optTextAttrs, s.FontWeight(s.Bold))
							} else {
								rowAttrs = append(rowAttrs, s.Hover(s.Background(a.pal.hover)))
							}
							row := ui.ButtonBase().Label(label + " " + option.Label).Style(rowAttrs...).Children(func() {
								a.petSelectDot(selected)
								ui.Text(option.Label).Style(optTextAttrs...)
							})
							row.OnClick(func() {
								open.Set(false)
								if option.Value == curVal {
									return
								}
								if err := writeModOption(digest, modID, field.Key, option.Value); err != nil {
									a.petPluginMessage = "写入模组配置失败：" + err.Error()
								} else {
									a.petPluginMessage = ""
								}
								a.invalidate()
							})
						}
					})
				})
			})
		})
	})
}

// pluginSelectNeedsWrap 判断 select 选项是否过多或过长，避免横向分段控件挤扁左侧标题或向右裁切。
func pluginSelectNeedsWrap(options []petModOption) bool {
	if len(options) == 0 {
		return false
	}
	if len(options) > 3 {
		return true
	}
	totalRunes := 0
	for _, opt := range options {
		totalRunes += len([]rune(strings.TrimSpace(opt.Label)))
	}
	return totalRunes > 12
}

func pluginSelectCurrentValue(raw string, field petModField) string {
	if len(field.Options) == 0 {
		return ""
	}
	hasOption := func(v string) bool {
		for _, opt := range field.Options {
			if opt.Value == v {
				return true
			}
		}
		return false
	}
	rawVal := strings.TrimSpace(raw)
	defVal := ""
	if field.Default != nil {
		defVal = strings.TrimSpace(fmt.Sprint(field.Default))
	}
	switch {
	case hasOption(rawVal):
		return rawVal
	case hasOption(defVal):
		return defVal
	default:
		return field.Options[0].Value
	}
}

func pluginMultiSelectParse(raw string, options []petModOption) ([]string, bool) {
	raw = strings.TrimSpace(raw)
	if raw == "" || len(options) == 0 {
		return nil, false
	}
	allowed := make(map[string]bool, len(options))
	for _, opt := range options {
		allowed[opt.Value] = true
	}
	found := map[string]bool{}
	tokens := strings.FieldsFunc(raw, func(r rune) bool {
		return r == ',' || r == '，' || r == '、' || r == ';' || r == ' ' || r == '\t'
	})
	for _, tok := range tokens {
		v := strings.TrimSpace(tok)
		if v != "" && allowed[v] {
			found[v] = true
		}
	}
	if len(found) == 0 {
		return nil, false
	}
	out := make([]string, 0, len(found))
	for _, opt := range options {
		if found[opt.Value] {
			out = append(out, opt.Value)
		}
	}
	return out, true
}

func pluginMultiSelectCurrentValuesWithPresence(raw string, hasRaw bool, field petModField) []string {
	if len(field.Options) == 0 {
		return nil
	}
	trimmed := strings.TrimSpace(raw)
	if field.AllowsEmpty() && hasRaw && (trimmed == "" || strings.EqualFold(trimmed, "none")) {
		return []string{}
	}
	if vals, ok := pluginMultiSelectParse(raw, field.Options); ok {
		if field.MaxSelect > 0 && len(vals) > field.MaxSelect {
			return vals[:field.MaxSelect]
		}
		return vals
	}
	if field.Default != nil {
		defStr := strings.TrimSpace(fmt.Sprint(field.Default))
		if field.AllowsEmpty() && (defStr == "" || strings.EqualFold(defStr, "none")) {
			return []string{}
		}
		if vals, ok := pluginMultiSelectParse(defStr, field.Options); ok {
			if field.MaxSelect > 0 && len(vals) > field.MaxSelect {
				return vals[:field.MaxSelect]
			}
			return vals
		}
	}
	if field.AllowsEmpty() {
		return []string{}
	}
	return []string{field.Options[0].Value}
}

func pluginMultiSelectCurrentValues(raw string, field petModField) []string {
	return pluginMultiSelectCurrentValuesWithPresence(raw, strings.TrimSpace(raw) != "", field)
}

func parseCaptureWorkJobIDs(raw string) []int {
	valid := map[int]bool{}
	for _, jid := range captureWorkJobOrder {
		valid[jid] = true
	}
	found := map[int]bool{}
	tokens := strings.FieldsFunc(strings.TrimSpace(raw), func(r rune) bool {
		return r == ',' || r == '，' || r == '、' || r == ';' || r == ' ' || r == '\t'
	})
	for _, tok := range tokens {
		if n, err := strconv.Atoi(strings.TrimSpace(tok)); err == nil && valid[n] {
			found[n] = true
		}
	}
	if len(found) == 0 {
		return []int{1}
	}
	out := make([]int, 0, len(found))
	for _, jid := range captureWorkJobOrder {
		if found[jid] {
			out = append(out, jid)
		}
	}
	return out
}

func (a *nativeApp) pluginTextInput(digest, modID string, field petModField, raw string) {
	key := digest + "|" + modID + "|" + field.Key
	if a.pluginConfigTextSigs == nil {
		a.pluginConfigTextSigs = map[string]*ui.Signal[string]{}
	}
	sig := a.pluginConfigTextSigs[key]
	if sig == nil {
		initial := raw
		if initial == "" {
			initial = field.defaultText()
		}
		sig = ui.NewSignal(initial)
		a.pluginConfigTextSigs[key] = sig
	}
	label := strings.TrimSpace(field.Label)
	if label == "" {
		label = field.Key
	}
	inp := ui.TextInput(sig)
	inp.Label("配置文本 " + label)
	inp.Placeholder("输入" + label)
	inp.Style(
		s.Width(200), s.Height(30), s.Padding(0, 10), s.FontSize(12.5), s.TextColor(a.pal.ink),
		s.Background(a.pal.canvas), s.BorderWidth(1), s.BorderColor(a.pal.line), s.Radius(7),
	)
	commit := func() {
		normalized := normalizeModText(sig.Peek(), field)
		if sig.Peek() != normalized {
			sig.Set(normalized)
		}
		dir, err := petPluginPackageDir(configRoot(), digest)
		if err != nil {
			a.petPluginMessage = "写入模组配置失败：" + err.Error()
			a.invalidate()
			return
		}
		current := readModOptions(filepath.Join(dir, "runtime", "config", modID+".ini"))[field.Key]
		if normalized == current {
			return
		}
		if err := writeModOption(digest, modID, field.Key, normalized); err != nil {
			a.petPluginMessage = "写入模组配置失败：" + err.Error()
			a.invalidate()
		}
	}
	inp.OnSubmit(commit)
	inp.OnFocus(func(in bool) {
		if !in {
			commit()
		}
	})
}

func (a *nativeApp) pluginNumDraftSignal(key, initial string) *ui.Signal[string] {
	if a.pluginConfigNumSigs == nil {
		a.pluginConfigNumSigs = map[string]*ui.Signal[string]{}
	}
	sig := a.pluginConfigNumSigs[key]
	if sig == nil {
		sig = ui.NewSignal(initial)
		a.pluginConfigNumSigs[key] = sig
	}
	return sig
}

func (a *nativeApp) pluginNumValSignal(key, initial string) *ui.Signal[string] {
	if a.pluginConfigNumValSigs == nil {
		a.pluginConfigNumValSigs = map[string]*ui.Signal[string]{}
	}
	sig := a.pluginConfigNumValSigs[key]
	if sig == nil {
		sig = ui.NewSignal(initial)
		a.pluginConfigNumValSigs[key] = sig
	}
	return sig
}

func (a *nativeApp) pluginNumEditSignal(key string) *ui.Signal[bool] {
	if a.pluginConfigNumEditSigs == nil {
		a.pluginConfigNumEditSigs = map[string]*ui.Signal[bool]{}
	}
	sig := a.pluginConfigNumEditSigs[key]
	if sig == nil {
		initial := a.pluginConfigNumEdit != nil && a.pluginConfigNumEdit[key]
		sig = ui.NewSignal(initial)
		a.pluginConfigNumEditSigs[key] = sig
	}
	return sig
}

func (a *nativeApp) setPluginNumEditing(key string, editing bool) {
	if editing {
		if a.pluginConfigNumEdit == nil {
			a.pluginConfigNumEdit = map[string]bool{}
		}
		a.pluginConfigNumEdit[key] = true
	} else if a.pluginConfigNumEdit != nil {
		delete(a.pluginConfigNumEdit, key)
	}
	sig := a.pluginNumEditSignal(key)
	if sig.Peek() != editing {
		sig.Set(editing)
	}
}

func pluginNumberDisplayText(field petModField, raw string) string {
	val, ok := petModFieldNumber(raw, field)
	if !ok {
		return raw
	}
	if field.Key == "protect_other_work_score" && val == 0 {
		return "跟随达标线"
	}
	return formatModNumber(field, val)
}

func pluginNumberEditWidth(text string) float32 {
	runes := len([]rune(strings.TrimSpace(text)))
	w := float32(96)
	if runes > 6 {
		w = float32(runes)*8.5 + 36
	}
	if w > 168 {
		w = 168
	}
	return w
}

func pluginConfigFieldHasDependents(fields []petModField, fieldKey string) bool {
	for _, f := range fields {
		if _, ok := f.When[fieldKey]; ok {
			return true
		}
	}
	return false
}

func parsePerOptionIntMap(raw string) map[string]int {
	out := map[string]int{}
	for _, part := range strings.FieldsFunc(strings.TrimSpace(raw), func(r rune) bool {
		return r == ',' || r == '，' || r == ';' || r == ' ' || r == '\t'
	}) {
		k, v, ok := strings.Cut(strings.TrimSpace(part), ":")
		if !ok {
			continue
		}
		k = strings.TrimSpace(k)
		if n, err := strconv.Atoi(strings.TrimSpace(v)); err == nil && k != "" {
			out[k] = n
		}
	}
	return out
}

func formatPerOptionIntMap(values map[string]int, options []petModOption) string {
	seen := map[string]bool{}
	parts := make([]string, 0, len(values))
	for _, opt := range options {
		if n, ok := values[opt.Value]; ok {
			parts = append(parts, fmt.Sprintf("%s:%d", opt.Value, n))
			seen[opt.Value] = true
		}
	}
	// 保留其他未列在 options 中的合法键（按字典序稳定输出）
	var extras []string
	for k := range values {
		if !seen[k] {
			extras = append(extras, k)
		}
	}
	sort.Strings(extras)
	for _, k := range extras {
		parts = append(parts, fmt.Sprintf("%s:%d", k, values[k]))
	}
	return strings.Join(parts, ",")
}

func (a *nativeApp) pluginPerOptionIntRow(digest, modID string, allFields []petModField, field petModField, values map[string]string, raw string, first bool) {
	srcKey := strings.TrimSpace(field.SourceField)
	var srcField *petModField
	for i := range allFields {
		if allFields[i].Key == srcKey {
			srcField = &allFields[i]
			break
		}
	}
	if srcField == nil || len(srcField.Options) == 0 {
		return
	}
	selectedVals := pluginMultiSelectCurrentValues(values[srcKey], *srcField)
	selectedSet := make(map[string]bool, len(selectedVals))
	for _, v := range selectedVals {
		selectedSet[v] = true
	}
	var activeOpts []petModOption
	for _, opt := range srcField.Options {
		if selectedSet[opt.Value] {
			activeOpts = append(activeOpts, opt)
		}
	}
	if len(activeOpts) == 0 {
		return
	}
	savedMap := parsePerOptionIntMap(raw)
	legacyMin, hasLegacyMin := strconv.Atoi(strings.TrimSpace(values["work_min_score"]))
	if hasLegacyMin != nil || legacyMin <= 0 {
		legacyMin = 0
	}
	label := strings.TrimSpace(field.Label)
	if label == "" {
		label = field.Key
	}

	writeEntry := func(optVal, formatted string) error {
		n, err := strconv.Atoi(strings.TrimSpace(formatted))
		if err != nil {
			return fmt.Errorf("无效整数")
		}
		dir, err := petPluginPackageDir(configRoot(), digest)
		if err != nil {
			return err
		}
		latest := readModOptions(filepath.Join(dir, "runtime", "config", modID+".ini"))
		curMap := parsePerOptionIntMap(latest[field.Key])
		curMap[optVal] = n
		return writeModOption(digest, modID, field.Key, formatPerOptionIntMap(curMap, srcField.Options))
	}

	a.settingsRow(first, func() {
		ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(8), s.Padding(4, 0, 4, 2)).Children(func() {
			ui.Column().Style(s.Width(s.Fill), s.Gap(2), s.Padding(0, 14, 0, 0)).Children(func() {
				ui.Text(label).Style(s.FontSize(12.5), s.TextColor(a.pal.ink), s.Width(s.Fill))
				if field.Desc != "" {
					ui.Text(field.Desc).Style(s.FontSize(11.5), s.TextColor(a.pal.muted), s.Width(s.Fill), s.LineHeight(1.5))
				}
			})
			ui.Column().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
				for _, opt := range activeOpts {
					option := opt
					jid, _ := strconv.Atoi(option.Value)
					autoVal, worldMax := 0, 0
					if modID == captureResultsModID && field.Key == "work_job_scores" && jid > 0 {
						autoVal, worldMax, _ = a.resolveCaptureJobScoreGuide(digest, jid)
					}
					itemRaw := ""
					if v, ok := savedMap[option.Value]; ok && v > 0 {
						itemRaw = strconv.Itoa(v)
					} else if autoVal > 0 {
						itemRaw = strconv.Itoa(autoVal)
					} else if legacyMin > 0 {
						itemRaw = strconv.Itoa(legacyMin)
					} else {
						itemRaw = field.defaultText()
					}
					itemField := field
					itemField.Type = "integer"
					itemField.Key = field.Key + ":" + option.Value
					itemField.Label = option.Label + "评分达标线"
					capKey := digest + "|" + modID + "|" + field.Key + "|" + option.Value

					ui.Row().Style(s.Width(s.Fill), s.MinHeight(34), s.Align(s.Center), s.Gap(10)).Children(func() {
						ui.Row().Style(s.Grow(1), s.MinWidth(0), s.Align(s.Center), s.Gap(8), s.Wrap(true)).Children(func() {
							ui.Text(option.Label).Style(s.FontSize(12.5), s.FontWeight(s.Medium), s.TextColor(a.pal.ink), s.NoWrap(true))
							if modID == captureResultsModID && field.Key == "work_job_scores" && autoVal > 0 {
								btnLabel := fmt.Sprintf("当前世界最高值 %d · 点击应用", autoVal)
								tip := fmt.Sprintf("%s当前世界野外可刷最高档为 %d 分", option.Label, autoVal)
								if worldMax > autoVal {
									btnLabel = fmt.Sprintf("推荐 %d（上限 %d）· 应用", autoVal, worldMax)
									tip = fmt.Sprintf("%s理论上限 %d 分物种无足够野外点，推荐设为 %d 分以覆盖野外主力物种", option.Label, worldMax, autoVal)
								}
								applyNum := autoVal
								btn := motionButton().Label(option.Label+" "+btnLabel).Tooltip(tip).Style(
									s.Height(22), s.Padding(0, 8), s.Radius(999), s.NoShrink(true),
									s.Background(a.pal.accentSoft), s.BorderWidth(1), s.BorderColor(mixColor(a.pal.accent, a.pal.line, 0.30)),
									s.Hover(s.Background(mixColor(a.pal.accent, a.pal.accentSoft, 0.10)), s.BorderColor(mixColor(a.pal.accent, a.pal.line, 0.52))),
									s.Align(s.Center), s.Justify(s.Center),
								).Children(func() {
									ui.Text(btnLabel).Style(s.FontSize(11), s.TextColor(a.pal.accent), s.NoWrap(true))
								})
								btn.OnClick(func() {
									text := strconv.Itoa(applyNum)
									prevMsg := a.petPluginMessage
									a.pluginNumDraftSignal(capKey, text).Set(text)
									a.pluginNumValSignal(capKey, text).Set(text)
									a.setPluginNumEditing(capKey, false)
									if err := writeEntry(option.Value, text); err != nil {
										a.petPluginMessage = "写入模组配置失败：" + err.Error()
										a.invalidate()
										return
									}
									a.petPluginMessage = ""
									if prevMsg != "" {
										a.invalidate()
									}
								})
							}
						})
						a.pluginNumberCapsule(capKey, itemField, itemRaw, false, func(formatted string) error {
							return writeEntry(option.Value, formatted)
						})
					})
				}
			})
		})
	})
}

func (a *nativeApp) pluginNumberStepper(digest, modID string, allFields []petModField, field petModField, raw string) {
	key := digest + "|" + modID + "|" + field.Key
	needFullRefreshAfterCommit := len(petModFieldPresets(field)) > 0 || pluginConfigFieldHasDependents(allFields, field.Key)
	a.pluginNumberCapsule(key, field, raw, needFullRefreshAfterCommit, func(formatted string) error {
		return writeModOption(digest, modID, field.Key, formatted)
	})
}

func (a *nativeApp) pluginNumberCapsule(key string, field petModField, raw string, needFullRefreshAfterCommit bool, onWrite func(formatted string) error) {
	current, _ := petModFieldNumber(raw, field)
	formattedCurrent := formatModNumber(field, current)
	sig := a.pluginNumDraftSignal(key, formattedCurrent)
	valSig := a.pluginNumValSignal(key, formattedCurrent)
	editSig := a.pluginNumEditSignal(key)
	if !editSig.Peek() && valSig.Peek() != formattedCurrent {
		valSig.Set(formattedCurrent)
	}

	ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
		// 常驻胶囊外壳：复用全站 pillSizeMotion（280ms 低回弹物理弹簧，Width + Colors 平滑过渡），
		// 通过局部 Signal 切换编辑/展示态，避免整页重建打断弹性伸缩，同时保持右侧推荐按钮稳态不乱飞。
		ui.Box().Key("plugin-num-capsule:"+key).Label("数值胶囊 "+field.Label).Style(
			s.Height(30), s.Radius(8), s.NoShrink(true),
			s.Background(a.pal.canvas), s.BorderWidth(1),
			s.Align(s.Center), s.Justify(s.Center),
			s.Overflow(s.Clip),
			ui.Animate(pillSizeMotion),
			s.Dynamic(func() s.Attr {
				if editSig.Get() {
					return s.Of(
						s.Width(pluginNumberEditWidth(sig.Get())),
						s.BorderColor(a.pal.accent),
					)
				}
				return s.Of(
					s.MinWidth(56),
					s.BorderColor(a.pal.line),
				)
			}),
		).Children(func() {
			ui.Dynamic(func() {
				if editSig.Get() {
					done := false
					commit := func() {
						if done {
							return
						}
						done = true
						text := strings.TrimSpace(sig.Peek())
						value, ok := petModFieldNumber(text, field)
						prevMsg := a.petPluginMessage
						shouldInvalidate := false
						if text == "" || !ok {
							a.petPluginMessage = field.Label + " 请输入有效数字"
							shouldInvalidate = true
						} else {
							formatted := formatModNumber(field, value)
							prevVal := valSig.Peek()
							sig.Set(formatted)
							valSig.Set(formatted)
							if err := onWrite(formatted); err != nil {
								a.petPluginMessage = "写入模组配置失败：" + err.Error()
								shouldInvalidate = true
							} else {
								a.petPluginMessage = ""
								if prevMsg != "" || (needFullRefreshAfterCommit && formatted != prevVal) {
									shouldInvalidate = true
								}
							}
						}
						a.setPluginNumEditing(key, false)
						if shouldInvalidate {
							a.invalidate()
						}
					}
					inp := ui.TextInput(sig)
					inp.Label("数值输入 " + field.Label)
					inp.Placeholder(valSig.Peek())
					inp.Style(
						s.Width(s.Fill), s.Height(s.Fill), s.Padding(0, 9),
						s.Background(s.Transparent), s.BorderWidth(0),
						s.FontSize(12.5), s.TextColor(a.pal.ink),
					)
					inp.AutoFocus()
					inp.OnSubmit(commit)
					inp.OnFocus(func(in bool) {
						if !in {
							commit()
						}
					})
					return
				}
				valueBtn := motionButton().Label(func() string {
					return "修改 " + field.Label + "，当前 " + valSig.Get()
				}).Style(
					s.MinWidth(54), s.Height(s.Fill), s.Padding(0, 10), s.Radius(7), s.NoShrink(true),
					s.Background(s.Transparent), s.Hover(s.Background(a.pal.accentSoft)),
					s.Align(s.Center), s.Justify(s.Center),
				).Children(func() {
					ui.Text(func() string {
						return pluginNumberDisplayText(field, valSig.Get())
					}).Style(
						s.FontSize(12.5), s.TextColor(a.pal.accent), s.NoWrap(true),
					).ContentTransition(pillTextMorphMotion)
				})
				valueBtn.OnClick(func() {
					sig.Set(valSig.Peek())
					a.setPluginNumEditing(key, true)
				})
			})
		})
	})
}

func (a *nativeApp) pluginScoreRecommendation(digest, modID string, field petModField, raw string) {
	recommendation := readCaptureScoreRecommendation(digest)
	dir, err := petPluginPackageDir(configRoot(), digest)
	if err != nil {
		return
	}
	values := readModOptions(filepath.Join(dir, "runtime", "config", modID+".ini"))
	selectedJobs := parseCaptureWorkJobIDs(values["work_job"])
	applyVal, minMax, maxMax, tip, ok := resolveCaptureScoreRecommendation(recommendation, selectedJobs)
	if !ok {
		ui.Text("等待世界等级读取后显示当前世界最高值").Style(s.FontSize(11), s.TextColor(a.pal.muted), s.NoWrap(true))
		return
	}
	current, _ := petModFieldNumber(raw, field)
	formattedCurrent := formatModNumber(field, current)
	key := digest + "|" + modID + "|" + field.Key
	sig := a.pluginNumDraftSignal(key, formattedCurrent)
	valSig := a.pluginNumValSignal(key, formattedCurrent)
	label := fmt.Sprintf("当前世界最高值 %d · 点击应用", applyVal)
	if minMax > 0 && maxMax > minMax {
		label = fmt.Sprintf("当前世界最高 %d~%d · 应用 %d", minMax, maxMax, applyVal)
	}
	button := motionButton().Label(label).Style(
		s.Height(22), s.Padding(0, 8), s.Radius(999), s.NoShrink(true),
		s.Background(a.pal.accentSoft), s.BorderWidth(1), s.BorderColor(mixColor(a.pal.accent, a.pal.line, 0.30)),
		s.Hover(s.Background(mixColor(a.pal.accent, a.pal.accentSoft, 0.10)), s.BorderColor(mixColor(a.pal.accent, a.pal.line, 0.52))),
		s.Align(s.Center), s.Justify(s.Center),
	).Children(func() {
		ui.Text(label).Style(s.FontSize(11), s.TextColor(a.pal.accent), s.NoWrap(true))
	})
	if tip != "" {
		button.Tooltip(tip)
	}
	button.OnClick(func() {
		text := strconv.Itoa(applyVal)
		prevMsg := a.petPluginMessage
		sig.Set(text)
		valSig.Set(text)
		a.setPluginNumEditing(key, false)
		if err := writeModOption(digest, modID, field.Key, text); err != nil {
			a.petPluginMessage = "写入模组配置失败：" + err.Error()
			a.invalidate()
			return
		}
		a.petPluginMessage = ""
		if prevMsg != "" {
			a.invalidate()
		}
	})
}

func modHotkeyModifiers(ctrl, alt, shift bool) ui.Modifiers {
	var mods ui.Modifiers
	if ctrl {
		mods |= ui.Ctrl
	}
	if alt {
		mods |= ui.Alt
	}
	if shift {
		mods |= ui.Shift
	}
	return mods
}

func petModHotkeyShortcut(vk int, ctrl, alt, shift bool) ui.KeyShortcut {
	if vk <= 0 {
		return ui.KeyShortcut{}
	}
	return ui.KeyShortcut{Mods: modHotkeyModifiers(ctrl, alt, shift), Key: ui.Key(vk)}
}

func (a *nativeApp) pluginHotkeyRecorder(digest, modID string, field petModField, values map[string]string) {
	currentVK, curCtrl, curAlt, curShift, _ := petModHotkeyRead(field, values)
	old := petModHotkeyShortcut(currentVK, curCtrl, curAlt, curShift)
	sigKey := digest + "|" + modID + "|" + field.Key
	if a.pluginHotkeySigs == nil {
		a.pluginHotkeySigs = map[string]*ui.Signal[ui.KeyShortcut]{}
	}
	sig := a.pluginHotkeySigs[sigKey]
	if sig == nil {
		sig = ui.NewSignal(old)
		a.pluginHotkeySigs[sigKey] = sig
	}
	rec := ui.ShortcutRecorder(sig)
	rec.Label(field.Label)
	if !old.IsZero() {
		rec.Placeholder(old.String())
	}
	rec.Style(s.Width(160), s.Height(28))
	rec.OnRecording(func(recording bool) { a.pauseHUDHotkey(recording) })
	rec.Validate(func(k ui.KeyShortcut) error {
		if k.Mods&ui.Super != 0 {
			return fmt.Errorf("模组热键不支持 Win 键")
		}
		return nil
	})
	ui.Effect(func() {
		key := sig.Get()
		if key.IsZero() {
			if !sig.Peek().IsZero() {
				sig.Set(old)
			}
			return
		}
		vk := int(key.Key)
		ctrl := key.Mods&ui.Ctrl != 0
		alt := key.Mods&ui.Alt != 0
		shift := key.Mods&ui.Shift != 0
		if vk <= 0 || vk > 255 {
			if !sig.Peek().IsZero() {
				sig.Set(old)
			}
			return
		}
		if vk == currentVK && ctrl == curCtrl && alt == curAlt && shift == curShift {
			return
		}
		updates := modHotkeyOptionValues(field.Key, vk, ctrl, alt, shift)
		if err := writeModOptions(digest, modID, updates); err != nil {
			a.petPluginMessage = "写入模组热键失败：" + err.Error()
		} else {
			a.petPluginMessage = ""
		}
		a.invalidate()
	})
}

var vkToNameMap = map[int]string{
	0x08: "Backspace", 0x09: "Tab", 0x0D: "Enter", 0x1B: "Escape",
	0x20: "Space", 0x21: "PageUp", 0x22: "PageDown", 0x23: "End", 0x24: "Home",
	0x25: "Left", 0x26: "Up", 0x27: "Right", 0x28: "Down",
	0x2D: "Insert", 0x2E: "Delete",
	0xBA: ";", 0xBB: "=", 0xBC: ",", 0xBD: "-", 0xBE: ".", 0xBF: "/", 0xC0: "`",
	0xDB: "[", 0xDC: "\\", 0xDD: "]", 0xDE: "'",
}

func vkToKeyName(vk int) string {
	if vk <= 0 {
		return ""
	}
	if name, ok := vkToNameMap[vk]; ok {
		return name
	}
	if vk >= '0' && vk <= '9' {
		return string(rune(vk))
	}
	if vk >= 'A' && vk <= 'Z' {
		return string(rune(vk))
	}
	if vk >= 0x70 && vk <= 0x7B {
		return "F" + strconv.Itoa(vk-0x70+1)
	}
	return ""
}

func keyNameToVK(acc string) int {
	// 模组单键热键去掉修饰前缀，取主按键
	if idx := strings.LastIndexByte(acc, '+'); idx >= 0 {
		acc = acc[idx+1:]
	}
	acc = strings.TrimSpace(acc)
	if len(acc) == 1 {
		c := acc[0]
		if c >= 'a' && c <= 'z' {
			return int(c - 'a' + 'A')
		}
		if (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') {
			return int(c)
		}
	}
	if strings.HasPrefix(acc, "F") || strings.HasPrefix(acc, "f") {
		if n, err := strconv.Atoi(acc[1:]); err == nil && n >= 1 && n <= 12 {
			return 0x70 + n - 1
		}
	}
	for vk, name := range vkToNameMap {
		if strings.EqualFold(name, acc) {
			return vk
		}
	}
	return 0
}

func shortPluginPath(digest string) string {
	if _, err := petPluginPackageDir(configRoot(), digest); err != nil {
		return "—"
	}
	build := digest
	if len(build) > 8 {
		build = build[:8]
	}
	return `…\plugins\pets\` + build + "…"
}

func (a *nativeApp) openPetPluginLogs(digest string) {
	dir, err := petPluginPackageDir(configRoot(), digest)
	if err != nil {
		a.petPluginMessage = "无法定位插件目录：" + err.Error()
		a.invalidate()
		return
	}
	logs := filepath.Join(dir, "runtime", "logs")
	if err := exec.Command("explorer.exe", logs).Start(); err != nil {
		a.petPluginMessage = "打开日志目录失败：" + err.Error()
		a.invalidate()
	}
}
