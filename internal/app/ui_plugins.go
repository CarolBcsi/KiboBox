package app

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"sync/atomic"
	"time"
	"unicode/utf8"

	"kogyokubox/internal/netproxy"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func (a *nativeApp) settingsPluginsPage() {
	a.settingsPageTitle("插件")
	digest := a.settings.PetPluginPackage
	manifest, _, err := installedPetPlugin(configRoot(), digest)
	taken := a.settings.PetPluginEnabled && a.settings.PetPluginGameInstalled &&
		petGameSideState(a.petGameInstalledDir(), a.settings.PetPluginPackage) != petGameSideOurs

	status := "未安装"
	statusColor := a.pal.muted
	liveReadStatus := false
	if digest != "" {
		status = "安装不完整"
		statusColor = s.Hex("#c0492f")
	}
	if err == nil {
		status = "未启用"
		if a.settings.PetPluginEnabled {
			// 插件是一次一进程，没有长连接可探活：这里展示"上次同步成功"，
			// 而不是假装知道当前是否连上游戏。
			if taken {
				status = "注入被接管"
				statusColor = s.Hex("#c0492f")
			} else {
				liveReadStatus = true
			}
		}
	}

	versionSub := "包含游戏侧运行时与内置模组，需先安装此包才能使用插件或导入外部模组"
	if err == nil {
		build := digest
		if len(build) > 8 {
			build = build[:8]
		}
		versionSub = "版本 " + manifest.Version + " (" + build + ") · 已提供运行时底座与内置模组"
	}

	// 1. 顶部：内置插件与运行时总控 & 环境卡片
	a.settingsCard(func() {
		a.settingsRow(true, func() {
			ui.Column().Style(s.Grow(1), s.Gap(2)).Children(func() {
				ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
					ui.Text("内置插件与运行时").Style(s.FontSize(13), s.FontWeight(s.Bold), s.TextColor(a.pal.ink))
					if liveReadStatus {
						lastSig := a.petPluginLastReadSignal()
						ui.Dynamic(func() {
							label := "已启用 · 待刷新同步"
							if ts := lastSig.Get(); ts != "" {
								label = "已启用 · 上次同步 " + ts
							}
							ui.Text(label).Style(s.FontSize(11.5), s.TextColor(statusColor))
						})
					} else {
						ui.Text(status).Style(s.FontSize(11.5), s.TextColor(statusColor))
					}
				})
				ui.Text(versionSub).Style(s.FontSize(11.5), s.TextColor(a.pal.muted))
			})
			switch {
			case a.petPluginBusy:
				a.settingsValue("正在处理…", false)
			case a.petPluginRefreshing:
				a.settingsValue("正在读取…", false)
			case digest == "":
				a.settingsAction("安装", a.installPetPlugin)
				a.settingsAction("本地安装…", a.installPetPluginFromFile)
			default:
				a.pluginSwitch("pet-plugin-enabled", a.settings.PetPluginEnabled, err == nil, func(on bool) {
					a.savePetPlugin(digest, on)
				})
			}
		})
		if digest != "" && !a.petPluginBusy && !a.petPluginRefreshing {
			a.settingsRow(false, func() {
				ui.Text("安装包管理").Style(s.FontSize(12.5), s.TextColor(a.pal.muted))
				ui.Box().Style(s.Grow(1))
				a.settingsIconAction(iconFolder, "打开插件目录", func() { a.openPetPluginDir(digest) })
				if a.petPluginUpdateAvail {
					a.settingsAction("更新", a.installPetPlugin)
				} else {
					a.settingsIconAction(iconRefresh, "检查插件更新", func() { a.checkPetPluginUpdate(true) })
				}
				a.settingsAction("本地安装…", a.installPetPluginFromFile)
				a.settingsAction("卸载", func() {
					if a.savePetPlugin("", false) {
						a.removePetPluginPackage(digest)
					}
				})
			})
		}
		a.petGameDirRows(taken)
	})

	// 状态与操作反馈（只保留关键提示，避免多段文字碎片）
	message := a.petPluginMessage
	if taken {
		message = a.petGameTakenHint()
	} else if message == "" && strings.TrimSpace(a.settings.PetPluginGameDir) == "" {
		message = "请先选择游戏目录（AzurPromilia.exe 或 AzurPromiliaJP.exe 所在文件夹），启用插件时将自动写入游戏侧组件。"
	} else if message == "" && petPluginReleaseURL == "" {
		message = "插件尚未发布，发布后可在这里下载安装。"
	}
	if hint := a.petBridgeHint(); hint != "" && !taken {
		if message == "" {
			message = hint
		} else {
			message = hint + " " + message
		}
	}
	if message != "" {
		msgColor := a.pal.muted
		if taken {
			msgColor = s.Hex("#c0492f")
		}
		ui.Text(message).Style(s.FontSize(12), s.TextColor(msgColor), s.Width(s.Fill), s.Margin(6, 4, 10, 4))
	} else {
		ui.Box().Style(s.Height(10))
	}

	// 2. 中部：模组管理已迁移至顶部「插件」工作台，此处仅提供摘要与快捷入口
	if digest != "" {
		mods := a.loadPetPluginMods(digest)
		builtinCount, externalCount, enabledCount := 0, 0, 0
		for _, m := range mods {
			if m.External {
				externalCount++
			} else {
				builtinCount++
			}
			if m.Enabled {
				enabledCount++
			}
		}
		summary := fmt.Sprintf("内置 %d 个 · 外部 %d 个 · 已启用 %d 个（可在顶部「插件」页直接开关与配置）", builtinCount, externalCount, enabledCount)
		if !a.settings.PetPluginEnabled {
			summary = fmt.Sprintf("内置 %d 个 · 外部 %d 个 · 开启上方总开关后即可在顶部「插件」页管理", builtinCount, externalCount)
		}
		a.settingsCard(func() {
			a.settingsRow(true, func() {
				ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
					ui.Text("模组管理与配置").Style(s.FontSize(13), s.FontWeight(s.Bold), s.TextColor(a.pal.ink))
					ui.Text(summary).Style(s.FontSize(11.5), s.TextColor(a.pal.muted), s.Width(s.Fill))
				})
				goBtn := motionButton().Label("前往插件工作台").Style(
					s.Height(30), s.Padding(0, 12), s.Radius(15), s.NoShrink(true),
					s.Background(a.pal.accentSoft), s.Hover(s.Background(a.pal.hover)),
					s.Align(s.Center), s.Justify(s.Center),
				).Children(func() {
					ui.Text("前往插件页 →").Style(s.FontSize(12), s.FontWeight(s.Semibold), s.TextColor(a.pal.accent), s.NoWrap(true))
				})
				goBtn.OnClick(a.openPluginsWorkbench)
			})
		})
		ui.Box().Style(s.Height(10))
		// 游戏 HUD 是通用能力，保留在底层设置页。
		a.settingsCard(func() {
			a.hudSettingsRows()
		})
	}
}

func (a *nativeApp) pluginModSectionHeader(title string, count int, collapsed bool, onToggle, right func()) {
	caret := "▾"
	if collapsed {
		caret = "▸"
	}
	a.settingsRow(true, func() {
		btn := motionButton().Style(s.Height(28), s.Padding(4, 0), s.Radius(8), s.NoShrink(true),
			s.Background(s.Transparent), s.Hover(s.Background(a.pal.hover)), s.Gap(6), s.Align(s.Center)).
			Children(func() {
				ui.Text(title).Style(s.FontSize(13), s.FontWeight(s.Bold), s.TextColor(a.pal.ink))
				if count > 0 {
					ui.Text(fmt.Sprintf("%d 个", count)).Style(s.FontSize(11.5), s.TextColor(a.pal.muted))
				}
				ui.Text(caret).Style(s.FontSize(11), s.TextColor(a.pal.muted))
			})
		btn.Label("展开或收起" + title)
		btn.OnClick(onToggle)
		ui.Box().Style(s.Grow(1))
		if right != nil {
			right()
		}
	})
}

func (a *nativeApp) hudSettingsRows() {
	a.settingsRow(true, func() {
		ui.Text("通用配置").Style(s.FontSize(13), s.FontWeight(s.Bold), s.TextColor(a.pal.ink), s.Padding(4, 0))
	})
	a.settingsRow(false, func() {
		ui.Column().Style(s.Grow(1), s.Gap(2)).Children(func() {
			ui.Text("游戏 HUD").Style(s.FontSize(12.5), s.TextColor(a.pal.ink))
			ui.Text("贴在游戏画面顶部正中，仅在 AzurPromilia 运行时显示（默认 F8 显隐）").Style(s.FontSize(11.5), s.TextColor(a.pal.muted))
		})
		a.pluginSwitch("hud-enabled", a.hudEnabled(), true, func(on bool) {
			a.setHUDEnabled(on)
		})
	})
	a.settingsRow(false, func() {
		ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
			ui.Text("显示内容").Style(s.FontSize(12.5), s.TextColor(a.pal.ink))
			ui.Text("自动：雷达扫描或发现时优先显示雷达，空闲时显示其他模组的消息").Style(s.FontSize(11.5), s.TextColor(a.pal.muted))
		})
		mode := a.hudMode()
		a.settingsSegmented([]string{"雷达", "模组消息", "自动"}, []string{hudModeRadar, hudModeMessages, hudModeAuto}, &mode, func(val string) {
			a.setHUDMode(val)
		})
	})
	a.settingsRow(false, func() {
		ui.Column().Style(s.Grow(1), s.Gap(2)).Children(func() {
			ui.Text("HUD 热键").Style(s.FontSize(12.5), s.TextColor(a.pal.ink))
			ui.Text("游戏内也能用，默认 F8").Style(s.FontSize(11.5), s.TextColor(a.pal.muted))
		})
		if a.hud != nil && a.hud.hotkeySig != nil {
			sig := a.hud.hotkeySig
			rec := ui.ShortcutRecorder(sig)
			rec.Label("HUD 热键")
			rec.Placeholder("F8")
			rec.Style(s.Width(132), s.Height(28))
			rec.OnRecording(func(recording bool) { a.pauseHUDHotkey(recording) })
			ui.Effect(func() {
				key := sig.Get()
				acc := key.Accelerator()
				if acc == "" {
					if old, err := ui.ParseKeyShortcut(a.hudHotkey()); err == nil {
						sig.Set(old)
					}
					return
				}
				if acc != a.hud.hotkey {
					if !a.setHUDHotkey(acc) {
						if old, err := ui.ParseKeyShortcut(a.hud.hotkey); err == nil {
							sig.Set(old)
						}
					}
				}
			})
		}
	})
}

func (a *nativeApp) savePetPlugin(digest string, enabled bool) bool {
	next := a.settings
	next.PetPluginPackage = digest
	next.PetPluginEnabled = enabled
	if err := (SettingsService{}).Save(next); err != nil {
		a.petPluginMessage = "无法保存插件设置：" + err.Error()
		a.invalidate()
		return false
	}
	previous := a.settings
	previousDigest := previous.PetPluginPackage
	a.settings = next
	a.petPluginMessage = ""
	a.pluginModsReady = false
	a.pluginRuntimeAt = time.Time{}
	if digest == "" {
		a.pluginModsDigest = ""
		a.pluginModsCache = nil
		a.petPluginUpdateAvail = false
	}
	if !enabled || previousDigest != digest {
		a.petSyncedGamePID = 0
		a.stopPetBridge()
		a.startLiveWatcher()
	}
	a.syncPetBridge()
	a.syncPetAutoSyncTimer()
	a.syncPetGameConnectWatcher()
	a.applyPetGameSide(enabled, digest, previousDigest)
	a.petBridgeSyncSignal()
	a.invalidate()
	return true
}

func (a *nativeApp) petPluginLastReadSignal() *ui.Signal[string] {
	if a.petPluginLastReadSig == nil {
		a.petPluginLastReadSig = ui.NewSignal(a.settings.PetPluginLastRead)
	} else if a.petPluginLastReadSig.Peek() != a.settings.PetPluginLastRead {
		a.petPluginLastReadSig.Set(a.settings.PetPluginLastRead)
	}
	return a.petPluginLastReadSig
}

// recordPetPluginRead 记下本次插件同步成功的时间，供设置页与顶栏实时展示。
func (a *nativeApp) recordPetPluginRead() {
	now := time.Now()
	stamp := now.Format("01-02 15:04")
	a.petPluginCachedAt = stamp
	a.petPluginSavedAt = now
	next := a.settings
	next.PetPluginLastRead = stamp
	if err := (SettingsService{}).Save(next); err == nil {
		a.settings = next
	} else {
		a.settings.PetPluginLastRead = stamp
	}
	a.petPluginLastReadSignal().Set(stamp)
}

// petModInfo 是包内可单独启停的模组。
type petModInfo struct {
	ID       string
	DirName  string
	Name     string
	Version  string
	Desc     string
	Enabled  bool
	External bool
}

// loadPetPluginMods 读取包内模组与各自的启停状态（带缓存，切换或 enabled.ini 磁盘变更时自动失效）。
func (a *nativeApp) loadPetPluginMods(digest string) []petModInfo {
	// reloadPetPluginMods 会临时把 enabled.ini 全写 0 再恢复，期间保留内存缓存避免所有开关闪烁成关闭态。
	if a.pluginReloadingMods.Load() && a.pluginModsDigest == digest && len(a.pluginModsCache) > 0 {
		return a.pluginModsCache
	}
	var iniMod time.Time
	var iniSize int64
	if dir, err := petPluginPackageDir(configRoot(), digest); err == nil {
		if st, err := os.Stat(filepath.Join(dir, "runtime", "enabled.ini")); err == nil {
			iniMod = st.ModTime()
			iniSize = st.Size()
		}
	}
	if a.pluginModsDigest == digest && a.pluginModsReady &&
		a.pluginModsIniMod.Equal(iniMod) && a.pluginModsIniSize == iniSize {
		return a.pluginModsCache
	}
	a.pluginModsCache = readPetPluginMods(digest)
	a.pluginModsDigest = digest
	a.pluginModsIniMod = iniMod
	a.pluginModsIniSize = iniSize
	a.pluginModsReady = true
	if len(a.pluginReloadingMod) > 0 {
		for i := range a.pluginModsCache {
			if a.pluginReloadingMod[digest+"|"+a.pluginModsCache[i].ID] {
				a.pluginModsCache[i].Enabled = true
			}
		}
	}
	return a.pluginModsCache
}

func readPetPluginMods(digest string) []petModInfo {
	dir, err := petPluginPackageDir(configRoot(), digest)
	if err != nil {
		return nil
	}
	runtimeDir := filepath.Join(dir, "runtime")
	enabled := readEnabledMods(filepath.Join(runtimeDir, "enabled.ini"))
	entries, err := os.ReadDir(filepath.Join(runtimeDir, "mods"))
	if err != nil {
		return nil
	}
	var mods []petModInfo
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		ini := readModIni(filepath.Join(runtimeDir, "mods", entry.Name(), "mod.ini"))
		id := ini["id"]
		if id == "" {
			id = entry.Name()
		}
		on, ok := enabled[id]
		if !ok {
			on = ini["enabled"] == "true" || ini["enabled"] == "1"
		}
		_, markerErr := os.Stat(filepath.Join(runtimeDir, "mods", entry.Name(), petPluginExternalMarker))
		name := ini["name"]
		if name == "" {
			name = id
		}
		mods = append(mods, petModInfo{
			ID:       id,
			DirName:  entry.Name(),
			Name:     name,
			Version:  ini["version"],
			Desc:     ini["description"],
			Enabled:  on,
			External: markerErr == nil,
		})
	}
	// 顺序跟 manifest 的声明一致（采集在前、雷达在后），manifest 没写才按 id 排。
	order := map[string]int{}
	if raw, err := os.ReadFile(filepath.Join(dir, "manifest.json")); err == nil {
		var manifest struct {
			Mods []string `json:"mods"`
		}
		if json.Unmarshal(raw, &manifest) == nil {
			for i, id := range manifest.Mods {
				order[id] = i
			}
		}
	}
	sort.SliceStable(mods, func(i, j int) bool {
		ai, aok := order[mods[i].ID]
		bi, bok := order[mods[j].ID]
		if aok && bok {
			return ai < bi
		}
		if aok != bok {
			return aok
		}
		return mods[i].ID < mods[j].ID
	})
	return mods
}

// setPetPluginModEnabled 改写 enabled.ini；运行时每 0.5 秒重读，游戏内即时启停。
func (a *nativeApp) setPetPluginModEnabled(digest, id string, on bool) {
	if !on {
		key := digest + "|" + id
		if a.pluginReloadingMod != nil {
			delete(a.pluginReloadingMod, key)
		}
		if c := a.pluginReloadCancel[key]; c != nil {
			c.Store(true)
			delete(a.pluginReloadCancel, key)
		}
	}
	dir, err := petPluginPackageDir(configRoot(), digest)
	if err != nil {
		a.petPluginMessage = "无法定位插件目录：" + err.Error()
		a.invalidate()
		return
	}
	path := filepath.Join(dir, "runtime", "enabled.ini")
	wasFailed := on && a.pluginRuntimeInfo(digest).Mods[id].State == "failed"

	states := readEnabledMods(path)
	if states == nil {
		states = map[string]bool{}
	}
	// 若宿主中该模组处于 failed 状态，必须先写 0 再写 1 才能触发宿主重新加载。
	states[id] = on && !wasFailed
	// 未出现过的模组保持默认开，显式写全，避免宿主回落到 mod.ini。
	for _, mod := range a.pluginModsCache {
		if _, ok := states[mod.ID]; !ok {
			states[mod.ID] = mod.Enabled
		}
	}
	if err := writeEnabledMods(path, states); err != nil {
		a.petPluginMessage = "写入模组开关失败：" + err.Error()
		a.invalidate()
		return
	}
	a.pluginModsReady = false
	a.loadPetPluginMods(digest)
	if a.pluginModPending == nil {
		a.pluginModPending = map[string]pluginModIntent{}
	}
	modName := id
	for _, mod := range a.pluginModsCache {
		if mod.ID == id && strings.TrimSpace(mod.Name) != "" {
			modName = strings.TrimSpace(mod.Name)
			break
		}
	}
	hold := 900 * time.Millisecond
	if wasFailed {
		hold = 1800 * time.Millisecond
		a.petPluginMessage = ""
		a.pushToast(ToastItem{
			Key:      "plugin-mod-toggle",
			Level:    ToastInfo,
			Title:    modName + " 正在从失败状态重启",
			Subtitle: "约 1.2 秒内生效",
		})
		go func() {
			time.Sleep(650 * time.Millisecond)
			next := readEnabledMods(path)
			if next == nil {
				next = map[string]bool{}
			}
			next[id] = true
			writeErr := writeEnabledMods(path, next)
			if a.win == nil {
				return
			}
			a.win.Update(func() {
				if writeErr != nil {
					a.petPluginMessage = "重启模组失败：" + writeErr.Error()
				} else {
					a.pluginModsReady = false
					a.pluginRuntimeAt = time.Time{}
					a.loadPetPluginMods(digest)
				}
				a.petBridgeSyncSignal()
				a.syncPetAutoSyncTimer()
				a.syncPetGameConnectWatcher()
				a.invalidate()
			})
		}()
	} else {
		label := "已关闭"
		if on {
			label = "已启用"
		}
		// 运行时每 0.5 秒重读 enabled.ini 并做差量启停，不用重启游戏。
		a.petPluginMessage = ""
		a.pushToast(ToastItem{
			Key:      "plugin-mod-toggle",
			Level:    ToastInfo,
			Title:    modName + " " + label,
			Subtitle: "约 0.5 秒内生效",
		})
	}
	a.pluginModPending[digest+"|"+id] = pluginModIntent{on: on, until: time.Now().Add(hold)}
	if id == "kibo.hudrange" {
		if on && !a.hudEnabled() {
			a.setHUDEnabled(true)
		} else if !on && a.hudEnabled() && a.hudMode() == hudModeRadar {
			// 仅雷达模式下才把 HUD 与雷达模组绑定；模组消息/自动模式关闭雷达后仍保留 HUD。
			a.setHUDEnabled(false)
		}
	}
	if id == "kogyoku.petbridge" && !on {
		a.petSyncedGamePID = 0
	}
	// 这里不整页重建：开关的滑动动画正靠组件自己的帧循环推进，重建会打断它；
	// 状态文案由 Signal 立即更新，随后 refreshPluginRuntimeSoon 再校正一次。
	a.petBridgeSyncSignal()
	a.syncPetAutoSyncTimer()
	a.syncPetGameConnectWatcher()
	a.refreshPluginRuntimeSoon()
}

// clearModLocalCaches 清理指定模组的本地表单与展示缓存，便于重新加载时立刻读到最新 config.ui.json 与 ini。
func (a *nativeApp) clearModLocalCaches(digest, modID string) {
	prefix := digest + "|" + modID + "|"
	for k := range a.pluginConfigTextSigs {
		if strings.HasPrefix(k, prefix) {
			delete(a.pluginConfigTextSigs, k)
		}
	}
	for k := range a.pluginConfigNumSigs {
		if strings.HasPrefix(k, prefix) {
			delete(a.pluginConfigNumSigs, k)
		}
	}
	for k := range a.pluginConfigNumValSigs {
		if strings.HasPrefix(k, prefix) {
			delete(a.pluginConfigNumValSigs, k)
		}
	}
	for k := range a.pluginConfigNumEdit {
		if strings.HasPrefix(k, prefix) {
			delete(a.pluginConfigNumEdit, k)
		}
	}
	for k := range a.pluginConfigNumEditSigs {
		if strings.HasPrefix(k, prefix) {
			delete(a.pluginConfigNumEditSigs, k)
		}
	}
	if a.pluginActionFeedback != nil {
		delete(a.pluginActionFeedback, digest+"|"+modID)
	}
	a.pluginModsReady = false
	a.pluginRuntimeAt = time.Time{}
	a.pluginStatusSig = ""
}

// reloadPetPluginMod 热重载单个模组：
// - 游戏未运行时仅刷新本地配置与元数据缓存并轻提示，不改写 enabled.ini；
// - 游戏在线时把该模组在 enabled.ini 置 0 等宿主完成 on_stop（约 700ms）再恢复 1，
//   期间锁定该模组启用态避免左侧开关闪烁，且不影响其他正在运行的模组。
func (a *nativeApp) reloadPetPluginMod(digest string, item petModInfo, info petPluginRuntime) {
	if digest == "" || item.ID == "" {
		return
	}
	key := digest + "|" + item.ID
	if a.pluginReloadingMod[key] {
		return
	}
	modName := strings.TrimSpace(item.Name)
	if modName == "" {
		modName = item.ID
	}

	a.clearModLocalCaches(digest, item.ID)

	if !info.GameLive {
		a.loadPetPluginMods(digest)
		a.petPluginMessage = ""
		a.pushToast(ToastItem{
			Key:      "plugin-mod-reload",
			Level:    ToastInfo,
			Title:    modName + " 已刷新本地配置",
			Subtitle: "游戏未运行，启动游戏后自动加载",
		})
		a.invalidate()
		return
	}

	dir, err := petPluginPackageDir(configRoot(), digest)
	if err != nil {
		a.petPluginMessage = "无法定位插件目录：" + err.Error()
		a.invalidate()
		return
	}
	path := filepath.Join(dir, "runtime", "enabled.ini")
	states := readEnabledMods(path)
	if states == nil {
		states = map[string]bool{}
	}
	for _, mod := range a.pluginModsCache {
		if _, ok := states[mod.ID]; !ok {
			states[mod.ID] = mod.Enabled
		}
	}
	states[item.ID] = false
	if err := writeEnabledMods(path, states); err != nil {
		a.petPluginMessage = "重新加载模组失败：" + err.Error()
		a.invalidate()
		return
	}

	if a.pluginReloadingMod == nil {
		a.pluginReloadingMod = map[string]bool{}
	}
	if a.pluginReloadCancel == nil {
		a.pluginReloadCancel = map[string]*atomic.Bool{}
	}
	if a.pluginModPending == nil {
		a.pluginModPending = map[string]pluginModIntent{}
	}
	cancelFlag := &atomic.Bool{}
	a.pluginReloadingMod[key] = true
	a.pluginReloadCancel[key] = cancelFlag
	a.pluginModPending[key] = pluginModIntent{on: true, until: time.Now().Add(2500 * time.Millisecond)}
	a.loadPetPluginMods(digest)
	a.petPluginMessage = ""
	a.invalidate()

	delay := a.pluginReloadDelay
	if delay <= 0 {
		delay = 700 * time.Millisecond
	}
	go func() {
		time.Sleep(delay)
		if cancelFlag.Load() {
			return
		}
		next := readEnabledMods(path)
		if next == nil {
			next = map[string]bool{}
		}
		next[item.ID] = true
		writeErr := writeEnabledMods(path, next)

		finish := func() {
			if cancelFlag.Load() {
				return
			}
			delete(a.pluginReloadingMod, key)
			if a.pluginReloadCancel[key] == cancelFlag {
				delete(a.pluginReloadCancel, key)
			}
			if writeErr != nil {
				a.petPluginMessage = "重新加载模组失败：" + writeErr.Error()
				a.pushToast(ToastItem{
					Key:      "plugin-mod-reload",
					Level:    ToastError,
					Title:    modName + " 重新加载失败",
					Subtitle: writeErr.Error(),
				})
			} else {
				a.pluginModsReady = false
				a.pluginRuntimeAt = time.Time{}
				a.pluginStatusSig = ""
				a.loadPetPluginMods(digest)
				a.petPluginMessage = ""
				a.pushToast(ToastItem{
					Key:      "plugin-mod-reload",
					Level:    ToastInfo,
					Title:    modName + " 已重新加载",
					Subtitle: "游戏内约 0.5 秒内恢复运行",
				})
			}
			a.petBridgeSyncSignal()
			a.syncPetAutoSyncTimer()
			a.syncPetGameConnectWatcher()
			a.refreshPluginRuntimeSoon()
			a.invalidate()
		}
		if a.win != nil {
			a.win.Update(finish)
		} else {
			finish()
		}
	}()
}

func writeEnabledMods(path string, states map[string]bool) error {
	var ids []string
	for key := range states {
		ids = append(ids, key)
	}
	sort.Strings(ids)
	var b strings.Builder
	b.WriteString("[mods]\r\n")
	for _, key := range ids {
		value := "0"
		if states[key] {
			value = "1"
		}
		b.WriteString(key + "=" + value + "\r\n")
	}
	return os.WriteFile(path, []byte(b.String()), 0600)
}

// readEnabledMods 解析 [mods] 段，没有文件时返回 nil。
func readEnabledMods(path string) map[string]bool {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	states := map[string]bool{}
	for _, line := range strings.Split(string(raw), "\n") {
		line = strings.TrimSpace(strings.TrimPrefix(line, "\ufeff"))
		if line == "" || strings.HasPrefix(line, "[") || strings.HasPrefix(line, ";") || strings.HasPrefix(line, "#") {
			continue
		}
		key, value, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		states[strings.TrimSpace(key)] = strings.TrimSpace(value) == "1"
	}
	return states
}

// readModIni 读取 mod.ini 的键值（只取 id/name/version/enabled）。
func readModIni(path string) map[string]string {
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

// openPetPluginDir 打开已安装的插件包目录（exe、manifest 和 runtime 都在这里）。
func (a *nativeApp) openPetPluginDir(digest string) {
	dir, err := petPluginPackageDir(configRoot(), digest)
	if err != nil {
		a.petPluginMessage = "无法定位插件目录：" + err.Error()
		a.invalidate()
		return
	}
	if err := exec.Command("explorer.exe", dir).Start(); err != nil {
		a.petPluginMessage = "打开插件目录失败：" + err.Error()
		a.invalidate()
	}
}

func formatPetPluginInstallError(err error) string {
	if err == nil {
		return ""
	}
	msg := err.Error()
	if strings.Contains(msg, "timeout awaiting response headers") ||
		strings.Contains(msg, "context deadline exceeded") ||
		strings.Contains(msg, "Client.Timeout") {
		return msg + "（连接 GitHub 超时，请检查代理或使用「本地安装…」导入插件压缩包）"
	}
	return msg
}

func (a *nativeApp) initStartupPluginUpdateCheck() {
	if strings.TrimSpace(a.settings.PetPluginPackage) == "" || petPluginReleaseURL == "" {
		return
	}
	time.AfterFunc(2*time.Second, func() {
		if a.win == nil {
			return
		}
		a.win.Update(func() {
			a.checkPetPluginUpdate(false)
		})
	})
}

func (a *nativeApp) checkPetPluginUpdate(userInitiated bool) {
	if a.win == nil || a.petPluginBusy || a.petPluginCheckingUpdate {
		return
	}
	digest := strings.TrimSpace(a.settings.PetPluginPackage)
	if digest == "" {
		return
	}
	currentVersion := ""
	if manifest, _, err := installedPetPlugin(configRoot(), digest); err == nil {
		currentVersion = strings.TrimSpace(manifest.Version)
	}
	if petPluginReleaseURL == "" {
		if userInitiated {
			a.petPluginMessage = "插件尚未发布，发布后可在这里检查更新。"
			a.invalidate()
		}
		return
	}
	a.petPluginCheckingUpdate = true
	if userInitiated {
		a.petPluginMessage = "正在检查插件更新…"
		a.invalidate()
	}
	go func() {
		hasUpdate, latest, err := checkPetPluginUpdate(netproxy.HTTPClient(20*time.Second), petPluginReleaseURL, currentVersion)
		if a.win == nil {
			return
		}
		a.win.Update(func() {
			a.petPluginCheckingUpdate = false
			if err != nil {
				if userInitiated {
					a.petPluginMessage = "检查插件更新失败：" + formatPetPluginInstallError(err)
					a.invalidate()
				}
				return
			}
			a.petPluginUpdateAvail = hasUpdate
			if hasUpdate {
				ver := strings.TrimSpace(latest.Version)
				if ver != "" {
					a.petPluginMessage = "发现插件新版本（" + ver + "），可点击「更新」升级。"
				} else {
					a.petPluginMessage = "发现插件新版本，可点击「更新」升级。"
				}
				if !userInitiated {
					a.pushToast(ToastItem{
						Key:      "plugin-update",
						Level:    ToastInfo,
						Title:    "发现插件新版本",
						Subtitle: "可在设置 → 插件页更新",
						OnClick: func() {
							if !a.settingsOpen.Peek() {
								a.openSettings()
							}
							a.selectSettingsPage(settingsPagePlugins, "", "")
						},
					})
				}
			} else if userInitiated {
				a.petPluginMessage = "当前插件已是最新版本。"
			}
			a.invalidate()
		})
	}()
}

func (a *nativeApp) installPetPlugin() {
	if petPluginReleaseURL == "" {
		a.petPluginMessage = "插件尚未发布，发布后可在这里下载安装。"
		a.invalidate()
		return
	}
	a.runPetPluginInstall(func(root string) (bool, string, error) {
		digest, err := downloadPetPlugin(netproxy.HTTPClient(time.Minute), petPluginReleaseURL, root)
		return false, digest, err
	})
}

func (a *nativeApp) installPetPluginFromFile() {
	if a.win == nil || a.petPluginBusy || a.petPluginRefreshing {
		return
	}
	go func() {
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
			Parent:      a.win,
			Title:       "选择插件或模组安装包",
			ButtonLabel: "安装",
			Message:     "选择插件运行时压缩包或单个模组压缩包（.zip）",
			Filters:     []mygo.FileFilter{{Name: "插件/模组压缩包", Extensions: []string{"zip"}}},
		})
		a.win.Update(func() {
			if err != nil {
				a.petPluginMessage = "打开文件选择器失败：" + err.Error()
				a.invalidate()
				return
			}
			if len(paths) == 0 || strings.TrimSpace(paths[0]) == "" {
				return
			}
			chosen := paths[0]
			current := a.settings.PetPluginPackage
			a.runPetPluginInstall(func(root string) (bool, string, error) {
				return installPetPluginLocalAuto(chosen, root, current)
			})
		})
	}()
}

func (a *nativeApp) runPetPluginInstall(install func(root string) (isMod bool, result string, err error)) {
	if a.win == nil || a.petPluginBusy || a.petPluginRefreshing {
		return
	}
	a.petPluginBusy = true
	a.petPluginMessage = ""
	a.invalidate()
	root := configRoot()
	digest := a.settings.PetPluginPackage
	gameDir := a.petGameInstalledDir()
	sideState := petGameSideMissing
	if digest != "" && a.settings.PetPluginEnabled && a.settings.PetPluginGameInstalled {
		sideState = petGameSideState(gameDir, digest)
	}
	gameSideWasOurs := sideState == petGameSideOurs
	legacySide := sideState == petGameSideTaken && digest != "" && petGameSideIsLegacyOurs(gameDir, digest)
	// 先停采集桥：它正占用 KogyokuPetPlugin.exe，不停掉新包写不进去。
	a.stopPetBridge()
	go func() {
		isMod, next, err := install(root)
		a.win.Update(func() {
			a.petPluginBusy = false
			if err != nil {
				a.petPluginMessage = formatPetPluginInstallError(err)
				a.syncPetBridge()
				a.invalidate()
				return
			}
			if isMod {
				a.pluginModsReady = false
				a.pluginRuntimeAt = time.Time{}
				a.loadPetPluginMods(digest)
				enabledOn := false
				if dir, dirErr := petPluginPackageDir(root, digest); dirErr == nil {
					if states := readEnabledMods(filepath.Join(dir, "runtime", "enabled.ini")); states != nil {
						if prev, ok := states[next]; ok {
							enabledOn = prev
						}
					}
				}
				a.setPetPluginModEnabled(digest, next, enabledOn)
				a.syncPetBridge()
				a.petPluginMessage = "已导入外部模组 " + next
				if gameSideWasOurs && a.pluginRuntimeInfo(digest).GameLive {
					a.petPluginMessage = "已导入外部模组 " + next + "，游戏内模组正在重载…"
					a.invalidate()
					go func() {
						reloadErr := a.reloadPetPluginMods()
						a.win.Update(func() {
							a.pluginModsReady = false
							a.pluginRuntimeAt = time.Time{}
							if reloadErr != nil {
								a.petPluginMessage = "已导入外部模组 " + next + "，但游戏内模组重载失败：" + reloadErr.Error()
							} else {
								a.petPluginMessage = "已导入外部模组 " + next + "，游戏内模组已重新加载。"
							}
							a.invalidate()
						})
					}()
					return
				}
				a.invalidate()
				return
			}
			if !a.savePetPlugin(next, a.settings.PetPluginEnabled) {
				a.syncPetBridge()
				a.invalidate()
				return
			}
			a.petPluginUpdateAvail = false
			if legacySide {
				a.petPluginMessage = "已更新；游戏侧已改指固定插件目录，重启游戏一次后生效，之后更新同步脚本不用再重启。"
				a.invalidate()
				return
			}
			if !gameSideWasOurs || !a.pluginRuntimeInfo(next).GameLive {
				a.invalidate()
				return
			}
			if a.petPluginMessage == "" {
				a.petPluginMessage = "已更新；游戏内模组正在重载…"
			}
			a.invalidate()
			go func() {
				reloadErr := a.reloadPetPluginMods()
				a.win.Update(func() {
					a.pluginModsReady = false
					a.pluginRuntimeAt = time.Time{}
					if reloadErr != nil {
						a.petPluginMessage = "已更新，但游戏内模组重载失败：" + reloadErr.Error()
					} else {
						a.petPluginMessage = "已更新，游戏内模组已重新加载。"
					}
					a.invalidate()
				})
			}()
		})
	}()
}

func (a *nativeApp) removeExternalMod(digest string, mod petModInfo) {
	dir, err := petPluginPackageDir(configRoot(), digest)
	if err != nil {
		a.petPluginMessage = "无法定位插件目录：" + err.Error()
		a.invalidate()
		return
	}
	modDir := filepath.Join(dir, "runtime", "mods", mod.DirName)
	iniPath := filepath.Join(dir, "runtime", "enabled.ini")

	// 若模组当前处于启用状态，先写 id=0 让 AzurLuaHost.dll 热卸载后再删目录与键。
	if mod.Enabled {
		zero := "0"
		_ = updateEnabledModEntry(iniPath, mod.ID, &zero)
		a.petPluginMessage = "正在停用并移除外部模组 " + mod.ID + "…"
		a.invalidate()
		go func() {
			time.Sleep(700 * time.Millisecond)
			removeErr := os.RemoveAll(modDir)
			if removeErr == nil {
				_ = updateEnabledModEntry(iniPath, mod.ID, nil)
			}
			if a.win == nil {
				return
			}
			a.win.Update(func() {
				if removeErr != nil {
					a.petPluginMessage = "移除外部模组失败：" + removeErr.Error()
				} else {
					a.pluginModsReady = false
					a.pluginRuntimeAt = time.Time{}
					a.loadPetPluginMods(digest)
					a.petPluginMessage = "已移除外部模组 " + mod.ID
				}
				a.invalidate()
			})
		}()
		return
	}

	if err := os.RemoveAll(modDir); err != nil {
		a.petPluginMessage = "移除外部模组失败：" + err.Error()
		a.invalidate()
		return
	}
	_ = updateEnabledModEntry(iniPath, mod.ID, nil)
	a.pluginModsReady = false
	a.pluginRuntimeAt = time.Time{}
	a.loadPetPluginMods(digest)
	a.petPluginMessage = "已移除外部模组 " + mod.ID
	a.invalidate()
}

// updateEnabledModEntry 更新或移除 enabled.ini 中指定 modID 的开关行，保留原有注释与换行格式。
func updateEnabledModEntry(iniPath, modID string, value *string) error {
	raw, err := os.ReadFile(iniPath)
	if err != nil {
		return err
	}
	eol := "\r\n"
	if !bytes.Contains(raw, []byte("\r\n")) && bytes.Contains(raw, []byte("\n")) {
		eol = "\n"
	}
	text := strings.ReplaceAll(string(raw), "\r\n", "\n")
	lines := strings.Split(text, "\n")
	out := make([]string, 0, len(lines))
	inMods := false
	changed := false
	for _, line := range lines {
		trimmed := strings.TrimSpace(strings.TrimPrefix(line, "\ufeff"))
		if strings.HasPrefix(trimmed, "[") && strings.HasSuffix(trimmed, "]") {
			inMods = strings.EqualFold(trimmed, "[mods]")
			out = append(out, line)
			continue
		}
		if inMods && trimmed != "" && !strings.HasPrefix(trimmed, ";") && !strings.HasPrefix(trimmed, "#") {
			if k, _, ok := strings.Cut(trimmed, "="); ok && strings.EqualFold(strings.TrimSpace(k), modID) {
				changed = true
				if value == nil {
					continue
				}
				out = append(out, strings.TrimSpace(k)+"="+*value)
				continue
			}
		}
		out = append(out, line)
	}
	if !changed {
		return nil
	}
	return os.WriteFile(iniPath, []byte(strings.Join(out, eol)), 0600)
}

func (a *nativeApp) removePetPluginPackage(digest string) {
	a.pluginModsReady = false
	a.pluginModsDigest = ""
	a.pluginModsCache = nil
	a.pluginRuntimeAt = time.Time{}
	dir, err := petPluginPackageDir(configRoot(), digest)
	if err == nil {
		err = os.RemoveAll(dir)
	}
	if err != nil {
		a.petPluginMessage = "无法移除插件文件：" + err.Error()
		a.invalidate()
	}
}

func (a *nativeApp) refreshMyPets() {
	if !a.petBridgeSyncEnabled() {
		a.loadLocalData()
		a.startLiveWatcher()
		a.finishRefresh(false, nil)
		return
	}
	a.syncPetBridge()
	_, entry, err := installedPetPlugin(configRoot(), a.settings.PetPluginPackage)
	if err != nil {
		a.loadLocalData()
		a.startLiveWatcher()
		a.finishRefresh(true, func() {
			a.petPluginMessage = err.Error()
			a.pushToast(ToastItem{
				Key:      "pet-refresh",
				Level:    ToastError,
				Title:    "插件不可用",
				Subtitle: err.Error(),
			})
		})
		return
	}
	a.petPluginRefreshing = true
	waitBridge := a.petBridge != nil
	go func() {
		if waitBridge {
			a.waitPetBridgeEndpoint(800 * time.Millisecond)
		}
		snapshot, err := readPetPluginSnapshot(entry)
		if errors.Is(err, errPetPluginWaitingRuntime) {
			a.appendPetBridgeLog("app", "MANUAL_REFRESH_WAITING err=%v", err)
			a.finishRefresh(true, func() {
				a.loadLocalData()
				a.startLiveWatcher()
				a.petPluginMessage = err.Error()
				a.pushToast(ToastItem{
					Key:      "pet-refresh",
					Level:    ToastError,
					Title:    "数据同步失败",
					Subtitle: err.Error(),
				})
			})
			return
		}
		if err != nil {
			a.appendPetBridgeLog("app", "MANUAL_REFRESH_FAILED err=%v", err)
			a.finishRefresh(true, func() {
				a.petPluginMessage = err.Error()
				a.pushToast(ToastItem{
					Key:      "pet-refresh",
					Level:    ToastError,
					Title:    "数据同步失败",
					Subtitle: err.Error(),
				})
			})
			return
		}
		if snapshot.Unchanged {
			a.finishRefresh(false, func() {
				a.homeState.marketCleared = false
				a.syncMarketFromInventory(false)
				a.markPetPluginUnchanged("", true)
			})
			return
		}
		a.finishRefresh(false, func() {
			a.homeState.marketCleared = false
			a.applyPetPluginSnapshot(snapshot)
		})
	}()
}

var petSyncIntervalOptions = []struct {
	Label   string
	Value   string
	Seconds int
}{
	{Label: "1分钟", Value: "60", Seconds: 60},
	{Label: "3分钟", Value: "180", Seconds: 180},
	{Label: "5分钟", Value: "300", Seconds: 300},
	{Label: "10分钟", Value: "600", Seconds: 600},
}

func (a *nativeApp) petPluginSyncIntervalSec() int {
	for _, opt := range petSyncIntervalOptions {
		if a.settings.PetPluginSyncInterval == opt.Seconds {
			return opt.Seconds
		}
	}
	return 180
}

func (a *nativeApp) petAutoSyncRows(digest string, taken bool) {
	canEnable := digest != "" && a.settings.PetPluginEnabled && !taken
	a.settingsRow(true, func() {
		ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2), s.Padding(4, 14, 4, 2)).Children(func() {
			ui.Text("后台实时同步").Style(s.FontSize(12.5), s.TextColor(a.pal.ink))
			ui.Text("按固定间隔静默同步游戏数据，未进大世界或手动刷新时自动跳过").Style(s.FontSize(11.5), s.TextColor(a.pal.muted))
		})
		a.pluginSwitch("pet-plugin-auto-sync", a.settings.PetPluginAutoSync, canEnable, func(on bool) {
			a.savePetAutoSync(on)
		})
	})
	if a.settings.PetPluginAutoSync {
		a.settingsRow(false, func() {
			ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2), s.Padding(4, 14, 4, 2)).Children(func() {
				ui.Text("同步间隔").Style(s.FontSize(12.5), s.TextColor(a.pal.ink))
				ui.Text("默认 3 分钟，间隔过短会增加游戏主线程同步卡顿").Style(s.FontSize(11.5), s.TextColor(a.pal.muted))
			})
			labels := make([]string, len(petSyncIntervalOptions))
			values := make([]string, len(petSyncIntervalOptions))
			for i, opt := range petSyncIntervalOptions {
				labels[i] = opt.Label
				values[i] = opt.Value
			}
			cur := fmt.Sprintf("%d", a.petPluginSyncIntervalSec())
			a.settingsSegmented(labels, values, &cur, func(v string) {
				for _, opt := range petSyncIntervalOptions {
					if opt.Value == v {
						a.savePetSyncInterval(opt.Seconds)
						return
					}
				}
			})
		})
	}
}

func (a *nativeApp) savePetAutoSync(enabled bool) {
	next := a.settings
	next.PetPluginAutoSync = enabled
	if enabled {
		next.PetPluginSyncInterval = a.petPluginSyncIntervalSec()
	}
	if err := (SettingsService{}).Save(next); err != nil {
		a.petPluginMessage = "无法保存同步设置：" + err.Error()
		a.invalidate()
		return
	}
	a.settings = next
	a.syncPetAutoSyncTimer()
	a.invalidate()
}

func (a *nativeApp) savePetSyncInterval(seconds int) {
	next := a.settings
	next.PetPluginSyncInterval = seconds
	if err := (SettingsService{}).Save(next); err != nil {
		a.petPluginMessage = "无法保存同步间隔：" + err.Error()
		a.invalidate()
		return
	}
	a.settings = next
	a.syncPetAutoSyncTimer()
}

func (a *nativeApp) stopPetAutoSyncTimer() {
	if a.petAutoSyncStop != nil {
		close(a.petAutoSyncStop)
		a.petAutoSyncStop = nil
	}
	a.petAutoSyncInterval = 0
}

func (a *nativeApp) resetPetAutoSyncTimer() {
	a.stopPetAutoSyncTimer()
	a.syncPetAutoSyncTimer()
}

const (
	petAutoFullSyncInterval = 10 * time.Minute
	petAutoFullSyncSlack    = 15 * time.Second
	petAutoSyncMinGapSlack  = 2 * time.Second
)

func (a *nativeApp) petAutoSyncDue(now time.Time) bool {
	if a.petAutoSyncLastAt.IsZero() {
		return true
	}
	interval := time.Duration(a.petPluginSyncIntervalSec()) * time.Second
	return now.Sub(a.petAutoSyncLastAt) >= interval-petAutoSyncMinGapSlack
}

func (a *nativeApp) nextPetAutoSyncScope(now time.Time) string {
	if a.pets == nil || a.inventory == nil || a.petAutoSyncLastFull.IsZero() {
		return "full"
	}
	interval := time.Duration(a.petPluginSyncIntervalSec()) * time.Second
	if interval >= petAutoFullSyncInterval {
		return "full"
	}
	if now.Sub(a.petAutoSyncLastFull) >= petAutoFullSyncInterval-petAutoFullSyncSlack {
		return "full"
	}
	return "pets"
}

func (a *nativeApp) markPetPluginUnchanged(mode string, fullChecked bool) {
	now := time.Now()
	a.petAutoSyncLastAt = now
	if fullChecked {
		a.petAutoSyncLastFull = now
	}
	if mode != "" {
		a.petAutoSyncLastMode = mode
	}
	a.recordPetPluginRead()
	a.resetPetAutoSyncTimer()
}

func (a *nativeApp) syncPetAutoSyncTimer() {
	if !a.petBridgeSyncEnabled() || !a.settings.PetPluginAutoSync || a.win == nil {
		a.stopPetAutoSyncTimer()
		return
	}
	interval := time.Duration(a.petPluginSyncIntervalSec()) * time.Second
	if a.petAutoSyncStop != nil && a.petAutoSyncInterval == interval {
		return
	}
	a.stopPetAutoSyncTimer()
	stop := make(chan struct{})
	a.petAutoSyncStop = stop
	a.petAutoSyncInterval = interval
	go func() {
		ticker := time.NewTicker(interval)
		defer ticker.Stop()
		for {
			select {
			case <-stop:
				return
			case <-ticker.C:
				if a.win == nil {
					return
				}
				a.win.Update(func() {
					select {
					case <-stop:
						return
					default:
					}
					a.triggerPetAutoSync()
				})
			}
		}
	}()
}

const (
	petStartupSyncDelay        = 2500 * time.Millisecond
	petStartupSyncRetryDelay   = 3 * time.Second
	petGameConnectInitialDelay = 800 * time.Millisecond
	petGameConnectPollEvery    = 4 * time.Second
)

func (a *nativeApp) stopPetGameConnectWatcher() {
	if a.petGameConnectStop != nil {
		close(a.petGameConnectStop)
		a.petGameConnectStop = nil
	}
	a.petGameConnectDigest = ""
}

// syncPetGameConnectWatcher 在插件启用期间以极低开销监听游戏首次上线（或重启后新进程上线），
// 首次连上同步模组并进入大世界时主动静默全量同步一次（不做开关、不给关）。
func (a *nativeApp) syncPetGameConnectWatcher() {
	if !a.petBridgeSyncEnabled() || a.win == nil {
		a.stopPetGameConnectWatcher()
		return
	}
	digest := a.settings.PetPluginPackage
	if a.petGameConnectStop != nil && a.petGameConnectDigest == digest {
		return
	}
	a.stopPetGameConnectWatcher()
	stop := make(chan struct{})
	a.petGameConnectStop = stop
	a.petGameConnectDigest = digest
	go func(pkgDigest string) {
		probe := func() bool {
			if a.win == nil {
				return false
			}
			pid, active := readActivePetBridgeGamePID(pkgDigest)
			if !active || pid <= 0 {
				return true
			}
			a.win.Update(func() {
				select {
				case <-stop:
					return
				default:
				}
				a.triggerPetGameConnectSync(pid)
			})
			return true
		}
		initial := time.NewTimer(petGameConnectInitialDelay)
		select {
		case <-stop:
			initial.Stop()
			return
		case <-initial.C:
			if !probe() {
				return
			}
		}
		ticker := time.NewTicker(petGameConnectPollEvery)
		defer ticker.Stop()
		for {
			select {
			case <-stop:
				return
			case <-ticker.C:
				if !probe() {
					return
				}
			}
		}
	}(digest)
}

func (a *nativeApp) triggerPetGameConnectSync(pid int) {
	if a.win == nil || !a.petBridgeSyncEnabled() || pid <= 0 || pid == a.petSyncedGamePID {
		return
	}
	if a.refreshBusy || a.petPluginRefreshing || a.petAutoSyncBusy || a.petPluginBusy {
		return
	}
	if !a.petBridgeAvailable() {
		return
	}
	_, entry, err := installedPetPlugin(configRoot(), a.settings.PetPluginPackage)
	if err != nil {
		return
	}
	a.refreshStarted = time.Now()
	a.petAutoSyncBusy = true
	a.beginRefreshPhase("loading")
	go func() {
		snapshot, err := readPetPluginSnapshotWithScope(entry, "full")
		if a.win == nil {
			return
		}
		if err != nil {
			// 游戏可能还在标题/登录页尚未进大世界，静默结束并等待下个轮询周期重试。
			a.win.Update(func() {
				a.petAutoSyncBusy = false
				a.refreshPhase = ""
				a.refreshT = 0
				a.refreshFade = 0
				a.invalidateRefresh()
			})
			return
		}
		if snapshot.Unchanged {
			a.finishRefreshQuiet(false, func() {
				a.petAutoSyncBusy = false
				if !a.petBridgeSyncEnabled() {
					return
				}
				a.petSyncedGamePID = pid
				a.markPetPluginUnchanged("连线同步", true)
			})
			return
		}
		a.finishRefresh(false, func() {
			a.petAutoSyncBusy = false
			if !a.petBridgeSyncEnabled() {
				return
			}
			a.petSyncedGamePID = pid
			a.applyPetPluginSnapshot(snapshot)
		})
	}()
}

// schedulePetStartupSync 在同步桥首次就绪后延迟触发一次静默全量同步：
// 避开 2.2s 开屏动画与游戏侧 0.5s 重读 enabled.ini 的窗口，不做开关、单次启动只排程一次。
func (a *nativeApp) schedulePetStartupSync() {
	if a.petStartupSyncFired || !a.petBridgeSyncEnabled() || a.win == nil {
		return
	}
	a.petStartupSyncFired = true
	time.AfterFunc(petStartupSyncDelay, func() {
		if a.win == nil {
			return
		}
		a.win.Update(func() {
			a.runPetStartupSync(1)
		})
	})
}

func (a *nativeApp) runPetStartupSync(retryLeft int) {
	if a.win == nil || !a.petBridgeSyncEnabled() {
		return
	}
	if a.refreshBusy || a.petPluginRefreshing || a.petAutoSyncBusy || a.petPluginBusy {
		return
	}
	if !a.petAutoSyncLastFull.IsZero() {
		// 启动等待期间用户已手动完成过全量刷新，直接跳过不重复同步。
		return
	}
	if !a.petBridgeAvailable() {
		return
	}
	_, entry, err := installedPetPlugin(configRoot(), a.settings.PetPluginPackage)
	if err != nil {
		return
	}
	a.refreshStarted = time.Now()
	a.petAutoSyncBusy = true
	a.beginRefreshPhase("loading")
	go func() {
		snapshot, err := readPetPluginSnapshotWithScope(entry, "full")
		if a.win == nil {
			return
		}
		if err != nil {
			a.win.Update(func() {
				a.petAutoSyncBusy = false
				a.refreshPhase = ""
				a.refreshT = 0
				a.refreshFade = 0
				a.invalidateRefresh()
			})
			if retryLeft > 0 && errors.Is(err, errPetPluginWaitingRuntime) {
				time.AfterFunc(petStartupSyncRetryDelay, func() {
					if a.win == nil {
						return
					}
					a.win.Update(func() {
						a.runPetStartupSync(retryLeft - 1)
					})
				})
			}
			return
		}
		if snapshot.Unchanged {
			a.finishRefreshQuiet(false, func() {
				a.petAutoSyncBusy = false
				if !a.petBridgeSyncEnabled() {
					return
				}
				if pid, ok := readActivePetBridgeGamePID(a.settings.PetPluginPackage); ok && pid > 0 {
					a.petSyncedGamePID = pid
				}
				a.markPetPluginUnchanged("启动同步", true)
			})
			return
		}
		a.finishRefresh(false, func() {
			a.petAutoSyncBusy = false
			if !a.petBridgeSyncEnabled() {
				return
			}
			if pid, ok := readActivePetBridgeGamePID(a.settings.PetPluginPackage); ok && pid > 0 {
				a.petSyncedGamePID = pid
			}
			a.applyPetPluginSnapshot(snapshot)
		})
	}()
}

func (a *nativeApp) triggerPetAutoSync() {
	if !a.petBridgeSyncEnabled() || !a.settings.PetPluginAutoSync {
		return
	}
	if a.refreshBusy || a.petPluginRefreshing || a.petAutoSyncBusy || a.petPluginBusy {
		return
	}
	if !a.petBridgeAvailable() {
		return
	}
	now := time.Now()
	if !a.petAutoSyncDue(now) {
		return
	}
	_, entry, err := installedPetPlugin(configRoot(), a.settings.PetPluginPackage)
	if err != nil {
		return
	}
	scope := a.nextPetAutoSyncScope(now)
	a.refreshStarted = time.Now()
	a.petAutoSyncBusy = true
	a.beginRefreshPhase("loading")
	go func() {
		snapshot, err := readPetPluginSnapshotWithScope(entry, scope)
		if a.win == nil {
			return
		}
		if err != nil {
			a.win.Update(func() {
				a.petAutoSyncBusy = false
				a.refreshPhase = ""
				a.refreshT = 0
				a.refreshFade = 0
				a.invalidateRefresh()
			})
			return
		}
		if snapshot.Unchanged {
			a.finishRefreshQuiet(false, func() {
				a.petAutoSyncBusy = false
				if !a.petBridgeSyncEnabled() || !a.settings.PetPluginAutoSync {
					return
				}
				a.markPetPluginUnchanged("轻量无变化", scope == "full")
			})
			return
		}
		a.finishRefresh(false, func() {
			a.petAutoSyncBusy = false
			if !a.petBridgeSyncEnabled() || !a.settings.PetPluginAutoSync {
				return
			}
			a.applyPetPluginSnapshot(snapshot)
		})
	}()
}

func (a *nativeApp) applyPetPluginSnapshot(snapshot *petPluginSnapshot) {
	a.petPluginMessage = ""
	if pid, ok := readActivePetBridgeGamePID(a.settings.PetPluginPackage); ok && pid > 0 {
		a.petSyncedGamePID = pid
	}
	now := time.Now()
	if snapshot.Pets != nil {
		a.pets, a.petsErr = snapshot.Pets, nil
	}
	if snapshot.Inventory != nil {
		if snapshot.PartialInventory {
			if a.inventory != nil {
				mergePartialInventory(a.inventory, snapshot.Inventory)
				a.syncRareKiboBaselines(now)
			}
		} else {
			a.inventory, a.inventoryErr = snapshot.Inventory, nil
			a.petAutoSyncLastFull = now
			a.syncCookPlotsFromInventory()
			a.syncRareKiboBaselines(now)
			a.buildCookIndexes()
			a.buildStorageRows()
			a.buildStorageGroups()
		}
		if snapshot.Inventory.Stamina != nil {
			a.wakeStaminaTicker()
		}
	}
	a.petPluginSnapshot = true
	a.petPluginCachedAt = now.Format("01-02 15:04")
	a.petPluginSavedAt = now
	a.petAutoSyncLastAt = now
	a.invalidateDesktopWidget()
	switch {
	case snapshot.Inventory != nil && !snapshot.PartialInventory:
		a.petAutoSyncLastMode = "全量同步"
	case snapshot.Pets != nil:
		a.petAutoSyncLastMode = "奇波增量"
	case snapshot.Inventory != nil && snapshot.PartialInventory:
		a.petAutoSyncLastMode = "状态更新"
	}
	if err := writePetPluginCache(snapshot, now); err == nil {
		a.cloudSyncCachedUID = ""
		a.cloudSyncUIDLoaded = false
		a.scheduleCloudSync()
	}
	a.recordPetPluginRead()
	a.resetPetAutoSyncTimer()
	a.stopLiveWatcher()
	if snapshot.Pets != nil {
		a.refreshPetSnapshot()
	} else {
		a.invalidate()
	}
}

const cloudSyncDebounce = 5 * time.Second

var (
	cloudSyncEyeOutline = new(ui.Path).Cap(ui.RoundCap).Join(ui.RoundJoin).
				MoveTo(-6.5, 0).QuadTo(0, -5.2, 6.5, 0).QuadTo(0, 5.2, -6.5, 0).Close()
	cloudSyncEyePupil = new(ui.Path).Circle(0, 0, 2.0)
	cloudSyncEyeSlash = new(ui.Path).Cap(ui.RoundCap).MoveTo(-5.5, 5.5).LineTo(5.5, -5.5)
)

func (a *nativeApp) stopCloudSyncTimer() {
	if a.cloudSyncTimer != nil {
		a.cloudSyncTimer.Stop()
		a.cloudSyncTimer = nil
	}
	a.cloudSyncPending = false
}

func (a *nativeApp) scheduleCloudSync() {
	if !a.settings.CloudSyncEnabled ||
		utf8.RuneCountInString(strings.TrimSpace(a.settings.CloudSyncPassphrase)) < cloudSyncMinPassphrase {
		return
	}
	if a.cloudSyncTimer != nil {
		a.cloudSyncTimer.Stop()
	}
	a.cloudSyncTimer = time.AfterFunc(cloudSyncDebounce, func() {
		w := a.win
		if w == nil {
			return
		}
		w.Update(func() {
			a.cloudSyncTimer = nil
			a.runCloudSync(false)
		})
	})
}

func (a *nativeApp) runCloudSync(manual bool) {
	// 在 UI 线程按值拷贝配置与去重摘要，严禁在后台 goroutine 读取 a.settings。
	cfg := cloudSyncConfig{
		Enabled:    a.settings.CloudSyncEnabled,
		Endpoint:   strings.TrimSpace(a.settings.CloudSyncEndpoint),
		Passphrase: strings.TrimSpace(a.settings.CloudSyncPassphrase),
		UserAgent:  "KogyokuBox/" + a.build.Version,
	}
	if !manual && (!cfg.Enabled || utf8.RuneCountInString(cfg.Passphrase) < cloudSyncMinPassphrase) {
		a.cloudSyncPending = false
		return
	}
	if a.cloudSyncBusy {
		if !manual {
			a.cloudSyncPending = true
		}
		return
	}
	lastHash := a.cloudSyncLastHash
	if manual {
		lastHash = ""
	}
	w := a.win
	if w == nil {
		return
	}
	a.cloudSyncBusy = true
	a.cloudSyncPending = false
	a.cloudSyncErr = ""
	a.invalidate()

	go func() {
		res, err := uploadPetPluginCache(netproxy.HTTPClient(15*time.Second), cfg, lastHash)
		w.Update(func() {
			a.cloudSyncBusy = false
			if err != nil {
				a.cloudSyncErr = err.Error()
				if manual {
					a.pushToast(ToastItem{
						Key:      "cloud-sync",
						Level:    ToastError,
						Title:    "云同步失败",
						Subtitle: err.Error(),
					})
				}
			} else {
				a.cloudSyncErr = ""
				if res.Hash != "" {
					a.cloudSyncLastHash = res.Hash
				}
				if !res.Skipped {
					a.cloudSyncLastAt = res.SyncedAt
					a.cloudSyncLastSize = res.Bytes
				}
				if manual {
					a.pushToast(ToastItem{
						Key:   "cloud-sync",
						Level: ToastSuccess,
						Title: "云同步成功（" + formatCloudSyncBytes(res.Bytes) + "）",
					})
				}
			}
			a.invalidate()
			if a.cloudSyncPending {
				a.cloudSyncPending = false
				if a.settings.CloudSyncEnabled {
					a.runCloudSync(false)
				}
			}
		})
	}()
}

func (a *nativeApp) cloudSyncPlayerUID() string {
	if a.inventory != nil {
		if uid := strings.TrimSpace(a.inventory.PlayerUID); uid != "" {
			a.cloudSyncCachedUID = uid
			a.cloudSyncUIDLoaded = true
			return uid
		}
	}
	if !a.cloudSyncUIDLoaded {
		a.cloudSyncCachedUID = readCachedPlayerUID()
		a.cloudSyncUIDLoaded = true
	}
	return a.cloudSyncCachedUID
}

func formatCloudSyncBytes(n int) string {
	if n < 1024 {
		return fmt.Sprintf("%d B", n)
	}
	if n < 1024*1024 {
		return fmt.Sprintf("%d KB", (n+512)/1024)
	}
	return fmt.Sprintf("%.1f MB", float64(n)/(1024*1024))
}

func (a *nativeApp) settingsCloudSyncPage() {
	a.settingsPageTitle("云同步（实验性）")
	bannerBg := s.RGBA(a.pal.accent.R, a.pal.accent.G, a.pal.accent.B, 0.08)
	bannerBorder := s.RGBA(a.pal.accent.R, a.pal.accent.G, a.pal.accent.B, 0.22)
	ui.Row().Style(
		s.Width(s.Fill), s.Padding(8, 12), s.Margin(0, 0, 12, 0),
		s.Radius(10), s.Background(bannerBg),
		s.BorderWidth(1), s.BorderColor(bannerBorder),
		s.Align(s.Center),
	).Children(func() {
		ui.Text("该功能正处于开发阶段，暂不可用").Style(s.FontSize(12.5), s.TextColor(a.pal.accent))
	})
	a.cloudSyncSettingsCard()
}

func (a *nativeApp) cloudSyncSettingsCard() {
	if a.cloudSyncURLSig == nil {
		a.cloudSyncURLSig = ui.NewSignal(a.settings.CloudSyncEndpoint)
	}
	if a.cloudSyncPassphraseSig == nil {
		a.cloudSyncPassphraseSig = ui.NewSignal(a.settings.CloudSyncPassphrase)
	}
	borderColor := s.RGBA(0, 0, 0, 0.1)
	if a.dark {
		borderColor = s.RGBA(255, 255, 255, 0.12)
	}
	uid := a.cloudSyncPlayerUID()

	a.settingsCard(func() {
		a.settingsRow(true, func() {
			ui.Column().Style(s.Grow(1), s.Gap(2), s.Padding(0, 12, 0, 0)).Children(func() {
				ui.Text("开启云同步").Style(s.FontSize(13.5), s.FontWeight(s.Bold), s.TextColor(a.pal.ink))
				ui.Text("自动加密同步角色数据，供 iOS 端随时查看，配置仅保存在本机。").Style(
					s.FontSize(11.5), s.TextColor(a.pal.muted))
			})
			a.pluginSwitch("cloud-sync-enabled", a.settings.CloudSyncEnabled, true, func(on bool) {
				next := a.settings
				next.CloudSyncEnabled = on
				if err := (SettingsService{}).Save(next); err != nil {
					a.cloudSyncErr = "保存云同步设置失败：" + err.Error()
					a.invalidate()
					return
				}
				a.settings = next
				a.cloudSyncErr = ""
				if !on {
					a.stopCloudSyncTimer()
				} else if a.petPluginSnapshot && utf8.RuneCountInString(strings.TrimSpace(next.CloudSyncPassphrase)) >= cloudSyncMinPassphrase {
					a.scheduleCloudSync()
				}
				a.invalidate()
			})
		})

		a.settingsRow(false, func() {
			a.settingsLabel("当前同步账号")
			if uid != "" {
				displayUID := "***********"
				eyeLabel := "显示 UID"
				if a.cloudSyncUIDVisible {
					displayUID = uid
					eyeLabel = "隐藏 UID"
				}
				ui.Row().Style(s.Grow(1), s.MinWidth(0), s.Align(s.Center), s.Gap(8)).Children(func() {
					ui.Text("UID: "+displayUID).Style(s.Grow(1), s.MinWidth(0), s.FontSize(12.5), s.TextColor(a.pal.ink))
					eyeColor := a.pal.muted
					if a.cloudSyncUIDVisible {
						eyeColor = a.pal.ink
					}
					visible := a.cloudSyncUIDVisible
					motionButton().Style(
						s.Width(28), s.Height(28), s.Radius(8), s.NoShrink(true),
						s.Background(a.pal.paper), s.BorderWidth(1), s.BorderColor(borderColor),
						s.Hover(s.Background(a.pal.hover)), s.Align(s.Center), s.Justify(s.Center),
					).Label(eyeLabel).Children(func() {
						ui.Box().Style(s.Width(16), s.Height(16)).Draw(func(p *ui.Painter, r ui.Rect) {
							p.Transform(ui.Translation(r.X+r.W/2, r.Y+r.H/2), func() {
								p.StrokePath(cloudSyncEyeOutline, 1.35, eyeColor)
								p.StrokePath(cloudSyncEyePupil, 1.35, eyeColor)
								if !visible {
									p.StrokePath(cloudSyncEyeSlash, 1.35, eyeColor)
								}
							})
						})
					}).OnClick(func() {
						a.cloudSyncUIDVisible = !a.cloudSyncUIDVisible
						a.invalidate()
					})
				})
			} else {
				ui.Text("请先完成一次全量游戏同步").Style(s.Grow(1), s.MinWidth(0), s.FontSize(12.5), s.TextColor(a.pal.muted))
			}
		})

		a.settingsRow(false, func() {
			a.settingsLabel("同步口令")
			ui.Row().Style(s.Grow(1), s.MinWidth(0), s.Gap(8), s.Align(s.Center)).Children(func() {
				ui.Row().Style(
					s.Grow(1), s.MinWidth(0), s.Height(30),
					s.Radius(8), s.Padding(0, 10),
					s.Align(s.Center), s.Background(a.pal.paper),
					s.BorderWidth(1), s.BorderColor(borderColor),
				).Children(func() {
					inp := ui.TextInput(a.cloudSyncPassphraseSig).Placeholder("输入至少 6 位同步口令，或点击右侧随机生成").Style(
						s.Grow(1), s.MinWidth(0), s.Height(s.Fill),
						s.Padding(0), s.BorderWidth(0), s.Background(s.Transparent),
						s.FontSize(12.5), s.TextColor(a.pal.ink),
					)
					inp.OnChange(func() {
						val := strings.TrimSpace(a.cloudSyncPassphraseSig.Peek())
						if val == a.settings.CloudSyncPassphrase {
							return
						}
						next := a.settings
						next.CloudSyncPassphrase = val
						if err := (SettingsService{}).Save(next); err != nil {
							a.cloudSyncErr = "保存同步口令失败：" + err.Error()
							a.invalidate()
							return
						}
						a.settings = next
						a.cloudSyncErr = ""
						a.cloudSyncLastHash = ""
					})
				})

				motionButton().Style(
					s.Height(28), s.Padding(0, 10), s.Radius(8), s.NoShrink(true),
					s.Background(a.pal.paper), s.BorderWidth(1), s.BorderColor(borderColor),
					s.Hover(s.Background(a.pal.hover)), s.Align(s.Center), s.Justify(s.Center),
				).Label("随机生成").Children(func() {
					ui.Text("随机生成").Style(s.FontSize(12), s.TextColor(a.pal.ink), s.NoWrap(true))
				}).OnClick(func() {
					pass, err := generateCloudSyncPassphrase()
					if err != nil {
						a.cloudSyncErr = err.Error()
						a.invalidate()
						return
					}
					next := a.settings
					next.CloudSyncPassphrase = pass
					if err := (SettingsService{}).Save(next); err != nil {
						a.cloudSyncErr = "保存同步口令失败：" + err.Error()
						a.invalidate()
						return
					}
					a.settings = next
					a.cloudSyncErr = ""
					a.cloudSyncLastHash = ""
					a.cloudSyncPassphraseSig.Set(pass)
					a.invalidate()
				})

				motionButton().Style(
					s.Height(28), s.Padding(0, 10), s.Radius(8), s.NoShrink(true),
					s.Background(a.pal.paper), s.BorderWidth(1), s.BorderColor(borderColor),
					s.Hover(s.Background(a.pal.hover)), s.Align(s.Center), s.Justify(s.Center),
				).Label("复制配对信息").Children(func() {
					ui.Text("复制配对信息").Style(s.FontSize(12), s.TextColor(a.pal.ink), s.NoWrap(true))
				}).OnClick(func() {
					curUID := a.cloudSyncPlayerUID()
					curPass := strings.TrimSpace(a.settings.CloudSyncPassphrase)
					if sigPass := strings.TrimSpace(a.cloudSyncPassphraseSig.Peek()); sigPass != curPass {
						next := a.settings
						next.CloudSyncPassphrase = sigPass
						if err := (SettingsService{}).Save(next); err != nil {
							a.cloudSyncErr = "保存同步口令失败：" + err.Error()
							a.invalidate()
							a.pushToast(ToastItem{
								Key:      "cloud-sync-copy",
								Level:    ToastError,
								Title:    "保存同步口令失败",
								Subtitle: err.Error(),
							})
							return
						}
						a.settings = next
						a.cloudSyncErr = ""
						a.cloudSyncLastHash = ""
						curPass = sigPass
					}
					if curUID == "" {
						a.pushToast(ToastItem{
							Key:      "cloud-sync-copy",
							Level:    ToastError,
							Title:    "无法复制配对信息",
							Subtitle: "当前快照尚未包含角色 UID，请先完成一次全量游戏同步",
						})
						return
					}
					if utf8.RuneCountInString(curPass) < cloudSyncMinPassphrase {
						a.pushToast(ToastItem{
							Key:      "cloud-sync-copy",
							Level:    ToastError,
							Title:    "无法复制配对信息",
							Subtitle: fmt.Sprintf("请先设置至少 %d 位同步口令", cloudSyncMinPassphrase),
						})
						return
					}
					payload := fmt.Sprintf("UID: %s\n同步口令: %s", curUID, curPass)
					if err := writeClipboardText(payload); err != nil {
						a.pushToast(ToastItem{
							Key:      "cloud-sync-copy",
							Level:    ToastError,
							Title:    "复制失败",
							Subtitle: err.Error(),
						})
						return
					}
					a.pushToast(ToastItem{
						Key:   "cloud-sync-copy",
						Level: ToastSuccess,
						Title: "已复制 UID 与同步口令",
					})
				})
			})
		})

		a.settingsRow(false, func() {
			statusText := "未同步"
			statusColor := a.pal.muted
			switch {
			case a.cloudSyncBusy:
				statusText = "正在加密同步…"
			case a.cloudSyncErr != "":
				statusText = a.cloudSyncErr
				statusColor = s.Hex("#c0492f")
			case !a.cloudSyncLastAt.IsZero():
				statusText = fmt.Sprintf("上次同步 %s（加密体积 %s）", a.cloudSyncLastAt.Format("15:04"), formatCloudSyncBytes(a.cloudSyncLastSize))
			}
			ui.Text(statusText).Style(s.Grow(1), s.MinWidth(0), s.FontSize(12), s.TextColor(statusColor))

			btnLabel := "立即同步"
			if a.cloudSyncBusy {
				btnLabel = "同步中…"
			}
			btnBg := a.pal.paper
			btnFg := a.pal.ink
			if a.cloudSyncBusy {
				btnFg = a.pal.muted
			}
			btn := motionButton().Style(
				s.Height(28), s.Padding(0, 12), s.Radius(8), s.NoShrink(true),
				s.Background(btnBg), s.BorderWidth(1), s.BorderColor(borderColor),
				s.Hover(s.Background(a.pal.hover)), s.Align(s.Center), s.Justify(s.Center),
			).Label("立即同步").Children(func() {
				ui.Text(btnLabel).Style(s.FontSize(12), s.TextColor(btnFg), s.NoWrap(true))
			})
			if !a.cloudSyncBusy {
				btn.OnClick(func() {
					a.runCloudSync(true)
				})
			}
		})

		a.settingsRow(false, func() {
			toggleText := "高级设置 ▸"
			if a.cloudSyncAdvancedOpen {
				toggleText = "高级设置 ▾"
			}
			motionButton().Style(
				s.Height(26), s.Padding(0, 8), s.Margin(0, 0, 0, -8), s.Radius(6),
				s.Hover(s.Background(a.pal.hover)), s.Align(s.Center), s.Justify(s.Center),
			).Label("高级设置").Children(func() {
				ui.Text(toggleText).Style(s.FontSize(12), s.TextColor(a.pal.muted), s.NoWrap(true))
			}).OnClick(func() {
				a.cloudSyncAdvancedOpen = !a.cloudSyncAdvancedOpen
				a.invalidate()
			})
		})

		if a.cloudSyncAdvancedOpen {
			a.settingsRow(false, func() {
				a.settingsLabel("自定义同步服务器")
				ui.Row().Style(s.Grow(1), s.MinWidth(0), s.Gap(8), s.Align(s.Center)).Children(func() {
					ui.Row().Style(
						s.Grow(1), s.MinWidth(0), s.Height(30),
						s.Radius(8), s.Padding(0, 10),
						s.Align(s.Center), s.Background(a.pal.paper),
						s.BorderWidth(1), s.BorderColor(borderColor),
					).Children(func() {
						inp := ui.TextInput(a.cloudSyncURLSig).Placeholder("留空使用默认官方节点").Style(
							s.Grow(1), s.MinWidth(0), s.Height(s.Fill),
							s.Padding(0), s.BorderWidth(0), s.Background(s.Transparent),
							s.FontSize(12.5), s.TextColor(a.pal.ink),
						)
						inp.OnChange(func() {
							val := strings.TrimSpace(a.cloudSyncURLSig.Peek())
							if val == a.settings.CloudSyncEndpoint {
								return
							}
							next := a.settings
							next.CloudSyncEndpoint = val
							if err := (SettingsService{}).Save(next); err != nil {
								a.cloudSyncErr = "保存同步服务器失败：" + err.Error()
								a.invalidate()
								return
							}
							a.settings = next
							a.cloudSyncErr = ""
							a.cloudSyncLastHash = ""
						})
					})

					motionButton().Style(
						s.Height(28), s.Padding(0, 10), s.Radius(8), s.NoShrink(true),
						s.Background(a.pal.paper), s.BorderWidth(1), s.BorderColor(borderColor),
						s.Hover(s.Background(a.pal.hover)), s.Align(s.Center), s.Justify(s.Center),
					).Label("恢复默认").Children(func() {
						ui.Text("恢复默认").Style(s.FontSize(12), s.TextColor(a.pal.ink), s.NoWrap(true))
					}).OnClick(func() {
						next := a.settings
						next.CloudSyncEndpoint = ""
						if err := (SettingsService{}).Save(next); err != nil {
							a.cloudSyncErr = "恢复默认服务器失败：" + err.Error()
							a.invalidate()
							return
						}
						a.settings = next
						a.cloudSyncErr = ""
						a.cloudSyncLastHash = ""
						a.cloudSyncURLSig.Set("")
						a.invalidate()
					})
				})
			})
		}
	})
}
