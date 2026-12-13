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
func modStateLabel(state string, enabled bool) string {
	switch state {
	case "active", "running":
		return "运行中"
	case "starting":
		return "启动中"
	case "disabled":
		return "已停用"
	case "failed":
		return "失败"
	case "blocked":
		return "依赖缺失"
	case "stop_failed":
		return "停止失败"
	case "retrying":
		return "重试中"
	}
	if enabled {
		return "等待游戏"
	}
	return "已停用"
}

type petModOption struct {
	Label string
	Value string
}

func (o *petModOption) UnmarshalJSON(raw []byte) error {
	var str string
	if json.Unmarshal(raw, &str) == nil {
		o.Label = str
		o.Value = str
		return nil
	}
	var obj struct {
		Label string `json:"label"`
		Value any    `json:"value"`
	}
	if err := json.Unmarshal(raw, &obj); err != nil {
		return err
	}
	o.Value = strings.TrimSpace(fmt.Sprint(obj.Value))
	o.Label = obj.Label
	if o.Label == "" {
		o.Label = o.Value
	}
	return nil
}

// petModField 对应模组 config.ui.json 里的一个配置项。
type petModField struct {
	Key     string         `json:"key"`
	Type    string         `json:"type"`
	Label   string         `json:"label"`
	Desc    string         `json:"description"`
	Default any            `json:"default"`
	Min     float64        `json:"min"`
	Max     float64        `json:"max"`
	Step    float64        `json:"step"`
	Options []petModOption `json:"options"`
	Unit    string
}

type petModConfig struct {
	Title  string        `json:"title"`
	Desc   string        `json:"description"`
	Fields []petModField `json:"fields"`
	Values map[string]string
}

func readPetModConfig(digest, id string) (petModConfig, bool) {
	dir, err := petPluginPackageDir(configRoot(), digest)
	if err != nil {
		return petModConfig{}, false
	}
	modDir := filepath.Join(dir, "runtime", "mods", id)
	raw, err := os.ReadFile(filepath.Join(modDir, "config.ui.json"))
	if err != nil || len(raw) > 64<<10 {
		return petModConfig{}, false
	}
	var cfg petModConfig
	if json.Unmarshal(raw, &cfg) != nil || len(cfg.Fields) == 0 {
		return petModConfig{}, false
	}
	cfg.Values = readModOptions(filepath.Join(dir, "runtime", "config", id+".ini"))
	return cfg, true
}

// readModOptions 读取 [options] 段；宿主用 GetPrivateProfileString 读的就是这里。
func readModOptions(path string) map[string]string {
	values := map[string]string{}
	raw, err := os.ReadFile(path)
	if err != nil {
		return values
	}
	for _, line := range strings.Split(string(raw), "\n") {
		line = strings.TrimSpace(strings.TrimPrefix(line, "\ufeff"))
		if line == "" || strings.HasPrefix(line, "[") || strings.HasPrefix(line, ";") || strings.HasPrefix(line, "#") {
			continue
		}
		key, value, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		values[strings.TrimSpace(key)] = strings.TrimSpace(value)
	}
	return values
}

// writeModOption 改写某个键；模组每个采样周期都会读一次配置，所以改完即生效。
func writeModOption(digest, id, key, value string) error {
	dir, err := petPluginPackageDir(configRoot(), digest)
	if err != nil {
		return err
	}
	optionsDir := filepath.Join(dir, "runtime", "config")
	if err := os.MkdirAll(optionsDir, 0700); err != nil {
		return err
	}
	path := filepath.Join(optionsDir, id+".ini")
	values := readModOptions(path)
	values[key] = value
	var b strings.Builder
	b.WriteString("[options]\r\n")
	keys := make([]string, 0, len(values))
	for k := range values {
		keys = append(keys, k)
	}
	sortStrings(keys)
	for _, k := range keys {
		b.WriteString(k + "=" + values[k] + "\r\n")
	}
	return os.WriteFile(path, []byte(b.String()), 0600)
}

func sortStrings(list []string) {
	for i := 1; i < len(list); i++ {
		for j := i; j > 0 && list[j] < list[j-1]; j-- {
			list[j], list[j-1] = list[j-1], list[j]
		}
	}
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
	animateTo := func(target float32) {
		if loop := a.pluginSwitchLoops[key]; loop != nil && loop.Running() {
			if math.Abs(float64(a.pluginSwitchTargets[key]-target)) < 0.01 {
				return
			}
			loop.Stop()
		}
		a.pluginSwitchTargets[key] = target
		start := pos.Peek()
		elapsed := 0.0
		a.pluginSwitchLoops[key] = ui.OnFrame(func(f ui.Frame) bool {
			elapsed += f.Delta.Seconds()
			t := elapsed / 0.18
			if t >= 1 {
				pos.Set(target)
				return false
			}
			eased := 1 - math.Pow(1-t, 3)
			pos.Set(start + (target-start)*float32(eased))
			return true
		})
	}
	// 页面因轮询重建时，开关跟着宿主真实状态走；正在滑动时不打断。
	want := float32(0)
	if value {
		want = 1
	}
	if math.Abs(float64(pos.Peek()-want)) > 0.01 {
		animateTo(want)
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
			animateTo(target)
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
				if a.settingsOpen == nil || !a.settingsOpen.Peek() {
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
				for _, id := range ids {
					mod := info.Mods[id]
					message := mod.Message
					if runes := []rune(message); len(runes) > 6 {
						message = string(runes[:6])
					}
					b.WriteString(id + "=" + mod.State + "|" + message + ";")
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
		a.win.Update(func() { a.invalidate() })
	})
	for _, delay := range []time.Duration{700 * time.Millisecond, 1600 * time.Millisecond} {
		time.AfterFunc(delay, func() {
			if a.win == nil {
				return
			}
			a.win.Update(func() {
				a.pluginRuntimeAt = time.Time{}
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
				btn := motionButton().Label("展开或收起 " + item.Name).Style(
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
			if hasCfg {
				a.settingsRow(false, func() {
					ui.Text("配置").Style(s.FontSize(12), s.TextColor(a.pal.muted), s.Padding(4, 14))
				})
				for _, field := range cfg.Fields {
					a.pluginConfigRow(digest, item.ID, field, cfg.Values)
				}
			}
			if item.ID == "kibo.hudrange" {
				a.hudSettingsRows()
			}
		}
	}
}

// pluginConfigRow 把 config.ui.json 的项渲染成可改的控件，写入 [options] 段。
func (a *nativeApp) pluginConfigRow(digest, modID string, field petModField, values map[string]string) {
	raw := values[field.Key]
	a.settingsRow(false, func() {
		ui.Text(field.Label).Style(s.FontSize(12.5), s.TextColor(a.pal.ink), s.Padding(4, 14))
		ui.Box().Style(s.Grow(1))
		switch field.Type {
		case "integer", "number":
			presets := petModFieldPresets(field.Key)
			if len(presets) > 0 {
				current := petModFieldValue(raw, field.DefaultNumber())
				labels := make([]string, len(presets))
				values := make([]string, len(presets))
				curVal := strconv.Itoa(presets[0])
				for i, preset := range presets {
					labels[i] = petModFieldPresetLabel(field.Key, preset)
					values[i] = strconv.Itoa(preset)
					if float64(preset) == current {
						curVal = values[i]
					}
				}
				a.settingsSegmented(labels, values, &curVal, func(val string) {
					if err := writeModOption(digest, modID, field.Key, val); err != nil {
						a.petPluginMessage = "写入模组配置失败：" + err.Error()
						a.invalidate()
					}
				})
				return
			}
			a.pluginNumberStepper(digest, modID, field, raw)
		case "checkbox":
			on := raw == "1" || raw == "true"
			// 「默认开启常驻」同时反映游戏内 F9 的实时状态：宿主
			// status.json 的提示以「常驻：」开头就说明现在常驻着。
			if field.Key == "always_on" {
				if pinned, ok := petModPinnedState(a.pluginRuntimeInfo(digest).Mods[modID]); ok {
					on = pinned
				}
			}
			a.pluginSwitch("cfg|"+digest+"|"+modID+"|"+field.Key, on, true, func(value bool) {
				text := "0"
				if value {
					text = "1"
				}
				if err := writeModOption(digest, modID, field.Key, text); err != nil {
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
				curVal := strings.TrimSpace(raw)
				if curVal == "" && field.Default != nil {
					curVal = strings.TrimSpace(fmt.Sprint(field.Default))
				}
				labels := make([]string, len(field.Options))
				values := make([]string, len(field.Options))
				matched := false
				for i, opt := range field.Options {
					labels[i] = opt.Label
					values[i] = opt.Value
					if opt.Value == curVal {
						matched = true
					}
				}
				if !matched {
					curVal = values[0]
				}
				a.settingsSegmented(labels, values, &curVal, func(val string) {
					if err := writeModOption(digest, modID, field.Key, val); err != nil {
						a.petPluginMessage = "写入模组配置失败：" + err.Error()
						a.invalidate()
					}
				})
			}
		case "hotkey":
			a.pluginHotkeyRecorder(digest, modID, field, values)
		}
	})
	if field.Type == "checkbox" && field.Key == "always_on" {
		a.settingsRow(false, func() {
			ui.Text("开关会跟随游戏内 F9 的实时状态；这里改动只决定进图时的初始常驻，重载模组后生效").Style(s.FontSize(11.5), s.TextColor(a.pal.muted), s.Width(s.Fill), s.Padding(4, 14))
		})
	}
}

func (a *nativeApp) pluginNumberStepper(digest, modID string, field petModField, raw string) {
	current := petModFieldValue(raw, field.DefaultNumber())
	step := field.Step
	if step <= 0 {
		step = 1
	}
	hasBounds := field.Max > field.Min
	if hasBounds {
		if current < field.Min {
			current = field.Min
		} else if current > field.Max {
			current = field.Max
		}
	}
	formatVal := func(v float64) string {
		if field.Type == "integer" {
			return strconv.Itoa(int(math.Round(v)))
		}
		// 避免浮点精度尾巴
		rounded := math.Round(v*1000) / 1000
		return strconv.FormatFloat(rounded, 'f', -1, 64)
	}
	apply := func(next float64) {
		if hasBounds {
			if next < field.Min {
				next = field.Min
			} else if next > field.Max {
				next = field.Max
			}
		}
		if err := writeModOption(digest, modID, field.Key, formatVal(next)); err != nil {
			a.petPluginMessage = "写入模组配置失败：" + err.Error()
		}
		a.invalidate()
	}
	stepBtn := func(label, a11y string, enabled bool, fn func()) {
		btn := motionButton().Label(a11y).Style(
			s.Width(28), s.Height(26), s.Radius(7), s.NoShrink(true),
			s.Background(a.pal.hover), s.Align(s.Center), s.Justify(s.Center),
		).Children(func() {
			color := a.pal.ink
			if !enabled {
				color = a.pal.muted
			}
			ui.Text(label).Style(s.FontSize(13), s.FontWeight(s.Bold), s.TextColor(color))
		})
		if enabled {
			btn.OnClick(fn)
		}
	}
	ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
		canDec := !hasBounds || current > field.Min+1e-9
		canInc := !hasBounds || current < field.Max-1e-9
		stepBtn("−", "减少 "+field.Label, canDec, func() { apply(current - step) })
		ui.Box().Style(s.MinWidth(28), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
			ui.Text(formatVal(current)).Style(s.FontSize(12.5), s.TextColor(a.pal.ink))
		})
		stepBtn("+", "增加 "+field.Label, canInc, func() { apply(current + step) })
	})
}

func (a *nativeApp) pluginHotkeyRecorder(digest, modID string, field petModField, values map[string]string) {
	vkKey := field.Key + "_vk"
	currentVK := 0
	if rawVK, ok := values[vkKey]; ok {
		if n, err := strconv.Atoi(strings.TrimSpace(rawVK)); err == nil && n > 0 {
			currentVK = n
		}
	}
	if currentVK == 0 {
		if obj, ok := field.Default.(map[string]any); ok {
			if n, ok := obj["key"].(float64); ok && n > 0 {
				currentVK = int(n)
			}
		}
	}
	curName := vkToKeyName(currentVK)
	sigKey := digest + "|" + modID + "|" + field.Key
	if a.pluginHotkeySigs == nil {
		a.pluginHotkeySigs = map[string]*ui.Signal[ui.KeyShortcut]{}
	}
	sig := a.pluginHotkeySigs[sigKey]
	if sig == nil {
		var initial ui.KeyShortcut
		if curName != "" {
			if parsed, err := ui.ParseKeyShortcut(curName); err == nil {
				initial = parsed
			}
		}
		sig = ui.NewSignal(initial)
		a.pluginHotkeySigs[sigKey] = sig
	}
	rec := ui.ShortcutRecorder(sig)
	rec.Label(field.Label)
	if curName != "" {
		rec.Placeholder(curName)
	}
	rec.Style(s.Width(132), s.Height(28))
	rec.OnRecording(func(recording bool) { a.pauseHUDHotkey(recording) })
	ui.Effect(func() {
		key := sig.Get()
		acc := key.Accelerator()
		if acc == "" {
			if curName != "" {
				if old, err := ui.ParseKeyShortcut(curName); err == nil {
					sig.Set(old)
				}
			}
			return
		}
		vk := keyNameToVK(acc)
		if vk == 0 {
			if curName != "" {
				if old, err := ui.ParseKeyShortcut(curName); err == nil {
					sig.Set(old)
				}
			}
			return
		}
		if vk != currentVK {
			if err := writeModOption(digest, modID, vkKey, strconv.Itoa(vk)); err != nil {
				a.petPluginMessage = "写入模组热键失败：" + err.Error()
			} else {
				a.petPluginMessage = ""
			}
			a.invalidate()
		}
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

// DefaultNumber 兼容 default 是数字或布尔（checkbox）两种写法。
func (f petModField) DefaultNumber() float64 {
	switch value := f.Default.(type) {
	case float64:
		return value
	case bool:
		if value {
			return 1
		}
	}
	return f.Min
}

func petModFieldValue(raw string, fallback float64) float64 {
	if value, err := strconv.ParseFloat(strings.TrimSpace(raw), 64); err == nil {
		return value
	}
	return fallback
}

func petModFieldPresets(key string) []int {
	switch key {
	case "range_m":
		return []int{1000, 3000, 5000, 10000}
	case "pulse_sec":
		return []int{3, 5, 10}
	}
	return nil
}

func petModFieldPresetLabel(key string, value int) string {
	if key == "range_m" {
		if value%1000 == 0 {
			return strconv.Itoa(value/1000) + "k"
		}
		return strconv.Itoa(value) + "m"
	}
	return strconv.Itoa(value) + "s"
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
