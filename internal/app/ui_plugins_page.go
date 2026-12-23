package app

import (
	"fmt"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const pluginSidebarWidth = 272

func (a *nativeApp) playPluginDetailSlide() {
	if a.pluginDetailSlide == nil {
		a.pluginDetailSlide = ui.NewAnimated(1, ui.Animation{
			Duration: 190 * time.Millisecond,
			Ease:     ui.CubicBezier(.22, 1, .36, 1),
		})
	}
	a.pluginDetailSlide.Jump(0)
	a.pluginDetailSlide.Play([]ui.Keyframe{
		{At: 0, Value: 0},
		{At: 190 * time.Millisecond, Value: 1, Ease: ui.CubicBezier(.22, 1, .36, 1)},
	})
}

func (a *nativeApp) pluginDetailSlideStyle() s.Attr {
	return s.Dynamic(func() s.Attr {
		if a.pluginDetailSlide == nil {
			return s.Opacity(1)
		}
		out := 1 - a.pluginDetailSlide.Get()
		if out <= 0 {
			return s.Of()
		}
		return s.Of(
			s.Translate(0, 8*out),
			s.Opacity(1-0.55*out),
		)
	})
}

func (a *nativeApp) openPluginSettings() {
	a.settingsTab = settingsPagePlugins
	a.openSettings()
}

func (a *nativeApp) openPluginsWorkbench() {
	if a.settingsOpen != nil && a.settingsOpen.Peek() {
		a.settingsOpen.Set(false)
	}
	a.setPage(nativePagePlugins)
	a.invalidate()
}

func (a *nativeApp) openPluginModWorkbench(modID string) {
	if id := strings.TrimSpace(modID); id != "" {
		a.pluginSelectedModID = id
	}
	a.openPluginsWorkbench()
}

func (a *nativeApp) openHomeSeedsWarehouse() {
	if a.settingsOpen != nil && a.settingsOpen.Peek() {
		a.settingsOpen.Set(false)
	}
	a.homeState.tab = 2
	a.homeState.seedView = 0
	if a.homeState.seedViewSig != nil {
		a.homeState.seedViewSig.Set(0)
	}
	a.setPage(nativePageHome)
	a.invalidate()
}

func (a *nativeApp) modStateColor(state string, enabled bool) s.Color {
	switch state {
	case "active", "running", "hidden", "idle":
		if enabled {
			return s.Hex("#22a06b")
		}
		return a.pal.muted
	case "starting", "loading", "retrying", "waiting_world", "waiting_bridge", "paused":
		if enabled {
			return s.Hex("#c57d18")
		}
		return a.pal.muted
	case "failed", "stop_failed", "blocked", "error":
		if enabled {
			return s.Hex("#c0492f")
		}
		return a.pal.muted
	case "disabled":
		if enabled {
			return s.Hex("#c57d18")
		}
		return a.pal.muted
	}
	if enabled {
		return s.Hex("#c57d18")
	}
	return a.pal.muted
}

func (a *nativeApp) resolveModLiveState(digest string, item petModInfo, info petPluginRuntime) (petModRuntime, bool, string) {
	rt := info.Mods[item.ID]
	if !info.GameLive {
		// 游戏未运行时 status.json 是上次退出前留下的过期快照，不拿它覆盖 enabled.ini 开关意图。
		rt = petModRuntime{}
	}
	key := digest + "|" + item.ID
	if a.pluginReloadingMod[key] {
		rt.State = "loading"
		return rt, true, "重载中…"
	}
	running := modActuallyOn(rt.State, item.Enabled)
	if pending, ok := a.pluginModPending[key]; ok {
		if running == pending.on || time.Now().After(pending.until) {
			delete(a.pluginModPending, key)
		} else {
			running = pending.on
		}
	}
	return rt, running, effectiveModStateLabel(rt.State, running)
}

// pluginsPage 渲染顶部一级「插件」工作台：左栏模组列表 + 右栏全宽配置与实时控制面板。
func (a *nativeApp) pluginsPage() {
	digest := a.settings.PetPluginPackage
	manifest, _, pkgErr := installedPetPlugin(configRoot(), digest)
	taken := a.settings.PetPluginEnabled && a.settings.PetPluginGameInstalled &&
		petGameSideState(a.petGameInstalledDir(), a.settings.PetPluginPackage) != petGameSideOurs

	if digest != "" && pkgErr == nil && a.settings.PetPluginEnabled {
		a.ensurePluginModPoll()
	}

	var mods []petModInfo
	var info petPluginRuntime
	if digest != "" && pkgErr == nil {
		mods = a.loadPetPluginMods(digest)
		info = a.pluginRuntimeInfo(digest)
	}

	ui.Column().Style(
		s.Width(s.Fill), s.Height(s.Fill),
		s.Padding(18, 28, 22, 28), s.Gap(14),
		s.Overflow(s.Clip),
	).Children(func() {
		// 1. 顶部精简状态与动作栏
		a.pluginsPageHeader(digest, manifest, pkgErr, taken, mods, info)

		// 2. 关键异常/反馈提示条
		a.pluginsPageBanner(digest, pkgErr, taken)

		// 3. 未安装底座或安装包损坏时，展示清爽引导卡片
		if digest == "" || pkgErr != nil {
			a.pluginsPageInstallGuide(digest)
			return
		}

		// 4. 左右双栏主工作台
		a.pluginsPageWorkbench(digest, taken, mods, info)
	})
}

func (a *nativeApp) pluginsPageHeader(digest string, manifest petPluginManifest, pkgErr error, taken bool, mods []petModInfo, info petPluginRuntime) {
	dotColor := a.pal.muted
	statusText := "未安装插件底座"
	subParts := []string{}

	switch {
	case digest == "":
		dotColor = a.pal.muted
		statusText = "未安装插件底座"
	case pkgErr != nil:
		dotColor = s.Hex("#c0492f")
		statusText = "插件安装包不完整"
	case !a.settings.PetPluginEnabled:
		dotColor = s.Hex("#c57d18")
		statusText = "插件总开关已关闭"
	case taken:
		dotColor = s.Hex("#c0492f")
		statusText = "游戏注入被其他加载器接管"
	case info.GameLive:
		dotColor = s.Hex("#22a06b")
		statusText = "游戏运行时已连接"
	default:
		dotColor = s.Hex("#c57d18")
		statusText = "等待游戏启动"
	}

	if pkgErr == nil && digest != "" {
		enabledCount := 0
		if a.settings.PetPluginEnabled {
			for _, m := range mods {
				_, running, _ := a.resolveModLiveState(digest, m, info)
				if running {
					enabledCount++
				}
			}
		}
		if manifest.Version != "" {
			subParts = append(subParts, "v"+manifest.Version)
		}
		if len(mods) > 0 {
			subParts = append(subParts, fmt.Sprintf("已启用 %d / %d 个模组", enabledCount, len(mods)))
		}
		if ts := a.petPluginLastReadSignal().Get(); ts != "" {
			subParts = append(subParts, "上次同步 "+ts)
		}
	}

	// 收集已探寻/配置有效的区服，用于顶栏展示当前指向与一键互斥切服。
	gameDirs, activeRegion := a.petGameDirs()
	var availRegions []petGameRegion
	for _, r := range petGameRegionOrder {
		if d := strings.TrimSpace(gameDirs[r]); d != "" && resolvePetGameExecutable(d) != "" {
			availRegions = append(availRegions, r)
		}
	}

	ui.Row().Style(
		s.Width(s.Fill), s.NoShrink(true),
		s.Padding(12, 16), s.Radius(14),
		s.Background(a.pal.paper), s.BorderWidth(1), s.BorderColor(a.pal.line),
		s.Align(s.Center), s.Gap(12),
	).Children(func() {
		// 左侧状态灯 + 摘要 + 内联操作提示（固定单行高度，启停模组不引起下方双栏抖动）
		ui.Row().Style(s.Grow(1), s.MinWidth(0), s.Align(s.Center), s.Gap(10)).Children(func() {
			ui.Box().Style(s.Width(9), s.Height(9), s.Radius(999), s.NoShrink(true), s.Background(dotColor))
			if len(availRegions) == 1 {
				ui.Box().Style(
					s.Padding(2, 8), s.Radius(999), s.Background(a.pal.accentSoft), s.NoShrink(true),
				).Children(func() {
					ui.Text(petGameRegionLabel(availRegions[0])).Style(
						s.FontSize(11.5), s.FontWeight(s.Semibold), s.TextColor(a.pal.accent), s.NoWrap(true),
					)
				})
			}
			ui.Text(statusText).Style(s.FontSize(13.5), s.FontWeight(s.Bold), s.TextColor(a.pal.ink), s.NoWrap(true))
			if len(subParts) > 0 {
				ui.Text("·  "+strings.Join(subParts, "  ·  ")).Style(
					s.FontSize(12), s.TextColor(a.pal.muted), s.SingleLine(true), s.Ellipsis("…"), s.Shrink(1), s.MinWidth(0),
				)
			}
		})

		// 右侧快捷操作（含多区服互斥切换下拉）
		ui.Row().Style(s.Gap(8), s.Align(s.Center), s.NoShrink(true)).Children(func() {
			if len(availRegions) >= 2 && !a.petPluginBusy && !a.petPluginRefreshing {
				labels := make([]string, 0, len(availRegions))
				regionByLabel := make(map[string]petGameRegion, len(availRegions))
				for _, r := range availRegions {
					label := petGameRegionLabel(r)
					labels = append(labels, label)
					regionByLabel[label] = r
				}
				current := petGameRegionLabel(activeRegion)
				if _, ok := regionByLabel[current]; !ok && len(labels) > 0 {
					current = labels[0]
				}
				// 复用「我的奇波」同款通用单选下拉（玻璃弹层 / 弹簧进出场 / 选中圆点与浅红底），
				// 弹层由 rev 之外的 host 持有，轮询刷新时不会重播动画。
				a.pluginsRegionSelect(current, labels, petSelectConfig{
					Width:    petSelectButtonWidth(current, 12, 10, 62, 108),
					Height:   30,
					FontSize: 12,
					PadX:     10,
					Label:    "切换区服",
					Key:      "plugins-region-switch",
				}, func(picked string) {
					if region, ok := regionByLabel[picked]; ok && region != activeRegion {
						a.switchPetGameRegion(region)
					}
				})
			}
			if digest != "" && pkgErr == nil && !a.settings.PetPluginEnabled && !a.petPluginBusy && !a.petPluginRefreshing {
				a.uiButton("立即启用", uiBtnPrimary, uiBtnSM, func() { a.savePetPlugin(digest, true) }).Label("立即启用插件")
			}
			if digest != "" && pkgErr == nil && !a.petPluginBusy && !a.petPluginRefreshing {
				importBtn := motionButton().Label("导入外部模组").Style(
					s.Height(28), s.Padding(0, 10), s.Radius(7), s.NoShrink(true),
					s.Background(a.pal.accentSoft), s.Hover(s.Background(a.pal.hover)),
					s.Align(s.Center), s.Justify(s.Center),
				).Children(func() {
					ui.Text("导入模组…").Style(s.FontSize(12), s.FontWeight(s.Semibold), s.TextColor(a.pal.accent), s.NoWrap(true))
				})
				importBtn.OnClick(a.installPetPluginFromFile)

				a.uiButton("导出日志", uiBtnSecondary, uiBtnSM, func() { a.exportPetPluginLogs(digest) }).Label("一键导出日志 ZIP")
				a.uiButton("日志目录", uiBtnSecondary, uiBtnSM, func() { a.openPetPluginLogs(digest) }).Label("打开插件日志目录")
			}
			a.uiButton("底座与环境设置", uiBtnSecondary, uiBtnSM, a.openPluginSettings).Label("底座与环境设置")
		})
	})
}

func isPluginErrorMessage(msg string) bool {
	if msg == "" {
		return false
	}
	for _, kw := range []string{"失败", "无法", "不可用", "缺失", "退出", "无效", "请输入", "找不到", "没有 AzurPromilia", "请先关闭", "尚未配置", "未自动探寻到", "占用", "冲突"} {
		if strings.Contains(msg, kw) {
			return true
		}
	}
	return false
}

func (a *nativeApp) pluginsPageBanner(digest string, pkgErr error, taken bool) {
	msg := ""
	canDismiss := false
	if taken {
		msg = a.petGameTakenHint()
	} else if digest != "" && pkgErr == nil && strings.TrimSpace(a.settings.PetPluginGameDir) == "" {
		msg = "尚未设置游戏目录，请点击右上角「底座与环境设置」选择 AzurPromilia.exe 所在文件夹。"
	} else if errMsg := strings.TrimSpace(a.petPluginMessage); errMsg != "" && isPluginErrorMessage(errMsg) {
		msg = errMsg
		canDismiss = true
	}
	if msg == "" {
		return
	}
	ui.Row().Style(
		s.Width(s.Fill), s.NoShrink(true),
		s.Padding(10, 14), s.Radius(12),
		s.Background(a.pal.warnSoft), s.BorderWidth(1), s.BorderColor(a.pal.warn),
		s.Align(s.Center), s.Gap(12),
	).Children(func() {
		ui.Text(msg).Style(s.FontSize(12), s.TextColor(a.pal.warn), s.Grow(1), s.MinWidth(0), s.LineHeight(1.5))
		if taken {
			a.uiButton("重新写入", uiBtnPrimary, uiBtnSM, a.reinstallPetGameSide).Label("重新写入注入")
		}
		if canDismiss {
			dismissBtn := motionButton().Label("关闭提示").Style(
				s.Width(22), s.Height(22), s.Radius(999), s.NoShrink(true),
				s.Background(s.Transparent), s.Hover(s.Background(a.pal.hover)),
				s.Align(s.Center), s.Justify(s.Center),
			).Children(func() {
				ui.Text("×").Style(s.FontSize(13), s.TextColor(a.pal.warn), s.NoWrap(true))
			})
			dismissBtn.OnClick(func() {
				a.petPluginMessage = ""
				a.invalidate()
			})
		}
	})
}

func (a *nativeApp) pluginsPageInstallGuide(digest string) {
	title := "尚未安装插件底座"
	desc := "插件底座包含游戏侧运行时与数据同步、雷达、商店自动购买等内置模组，安装后也可自由导入外部 .zip 模组。"
	if digest != "" {
		title = "插件安装包不完整"
		desc = "本地插件文件可能已被移动或损坏，请重新安装或通过本地安装包修复。"
	}
	ui.Column().Style(
		s.Width(s.Fill), s.Grow(1), s.MinHeight(0),
		s.Background(a.pal.paper), s.BorderWidth(1), s.BorderColor(a.pal.line), s.Radius(16),
		s.Padding(36), s.Align(s.Center), s.Justify(s.Center), s.Gap(12),
	).Children(func() {
		ui.Text(title).Style(s.FontSize(17), s.FontWeight(s.Bold), s.TextColor(a.pal.ink))
		ui.Text(desc).Style(s.FontSize(13), s.TextColor(a.pal.muted), s.MaxWidth(480), s.LineHeight(1.6))
		ui.Row().Style(s.Gap(10), s.Margin(8, 0, 0, 0), s.Align(s.Center)).Children(func() {
			if a.petPluginBusy || a.petPluginRefreshing {
				ui.Text("正在处理插件包…").Style(s.FontSize(12.5), s.TextColor(a.pal.muted))
				return
			}
			if petPluginReleaseURL != "" {
				a.uiButton("在线安装", uiBtnPrimary, uiBtnMD, a.installPetPlugin).Label("在线安装插件底座")
			}
			localBtn := motionButton().Label("本地安装插件包").Style(
				s.Height(32), s.Padding(0, 14), s.Radius(radiusControl),
				s.Background(a.pal.accentSoft), s.Hover(s.Background(a.pal.hover)),
				s.Align(s.Center), s.Justify(s.Center),
			).Children(func() {
				ui.Text("本地安装…").Style(s.FontSize(12.5), s.FontWeight(s.Semibold), s.TextColor(a.pal.accent))
			})
			localBtn.OnClick(a.installPetPluginFromFile)

			a.uiButton("前往设置", uiBtnSecondary, uiBtnMD, a.openPluginSettings).Label("前往设置配置底座")
		})
	})
}

func (a *nativeApp) pluginsPageWorkbench(digest string, taken bool, mods []petModInfo, info petPluginRuntime) {
	var builtinMods, externalMods []petModInfo
	for _, m := range mods {
		if m.External {
			externalMods = append(externalMods, m)
		} else {
			builtinMods = append(builtinMods, m)
		}
	}
	ordered := make([]petModInfo, 0, len(mods))
	ordered = append(ordered, builtinMods...)
	ordered = append(ordered, externalMods...)

	if len(ordered) == 0 {
		ui.Column().Style(
			s.Width(s.Fill), s.Grow(1), s.MinHeight(0),
			s.Background(a.pal.paper), s.BorderWidth(1), s.BorderColor(a.pal.line), s.Radius(16),
			s.Padding(32), s.Align(s.Center), s.Justify(s.Center), s.Gap(8),
		).Children(func() {
			ui.Text("当前插件包里没有可管理的模组").Style(s.FontSize(14), s.FontWeight(s.Bold), s.TextColor(a.pal.ink))
			ui.Text("可点击右上角「导入模组…」导入外部 .zip 模组。").Style(s.FontSize(12.5), s.TextColor(a.pal.muted))
		})
		return
	}

	// 确保当前选中的模组有效
	selectedMod := ordered[0]
	matched := false
	for _, m := range ordered {
		if m.ID == a.pluginSelectedModID {
			selectedMod = m
			matched = true
			break
		}
	}
	if !matched {
		a.pluginSelectedModID = selectedMod.ID
	}

	ui.Row().Style(
		s.Width(s.Fill), s.Grow(1), s.MinHeight(0),
		s.Gap(16), s.Align(s.Stretch),
	).Children(func() {
		// 左栏：模组导航列表
		a.pluginsSidebar(digest, builtinMods, externalMods, selectedMod.ID, info)

		// 右栏：选中模组主工作台
		a.pluginsDetailPanel(digest, taken, selectedMod, info)
	})
}

func (a *nativeApp) pluginsSidebar(digest string, builtinMods, externalMods []petModInfo, selectedID string, info petPluginRuntime) {
	pillKey := fmt.Sprintf("plugins-sidebar#%d", a.pluginListSeq)
	ui.Column().Style(
		s.Width(pluginSidebarWidth), s.Height(s.Fill), s.NoShrink(true),
		s.Background(a.pal.paper), s.BorderWidth(1), s.BorderColor(a.pal.line), s.Radius(16),
		s.Overflow(s.Clip),
	).Children(func() {
		ui.ScrollView().TrackScroll(a.scrollState("plugins-sidebar")).Style(
			s.Width(s.Fill), s.Grow(1), s.MinHeight(0), s.Padding(12, 10, 14, 10),
		).Children(func() {
			ui.Column().Style(s.Width(s.Fill), s.Gap(4)).Children(func() {
				a.pluginsSidebarSectionLabel("内置模组", len(builtinMods), true)
				if len(builtinMods) == 0 {
					ui.Text("暂无内置模组").Style(s.FontSize(12), s.TextColor(a.pal.muted), s.Padding(4, 10))
				} else {
					for _, mod := range builtinMods {
						a.pluginsSidebarItem(digest, mod, mod.ID == selectedID, pillKey, info)
					}
				}

				a.pluginsSidebarSectionLabel("外部模组", len(externalMods), false)
				if len(externalMods) == 0 {
					ui.Text("暂无外部模组，可点右上角「导入模组…」").Style(
						s.FontSize(11.5), s.TextColor(a.pal.muted), s.Padding(4, 10), s.LineHeight(1.5),
					)
				} else {
					for _, mod := range externalMods {
						a.pluginsSidebarItem(digest, mod, mod.ID == selectedID, pillKey, info)
					}
				}
			})
		})
	})
}

func (a *nativeApp) pluginsSidebarSectionLabel(title string, count int, first bool) {
	topPad := float32(12)
	if first {
		topPad = 2
	}
	ui.Row().Style(
		s.Width(s.Fill), s.Padding(topPad, 10, 4, 10), s.Align(s.Center), s.Justify(s.SpaceBetween),
	).Children(func() {
		ui.Text(title).Style(s.FontSize(11.5), s.FontWeight(s.Bold), s.TextColor(a.pal.muted))
		ui.Text(fmt.Sprintf("%d", count)).Style(s.FontSize(11), s.TextColor(a.pal.muted))
	})
}

func (a *nativeApp) pluginsSidebarItem(digest string, mod petModInfo, selected bool, pillKey string, info petPluginRuntime) {
	item := mod
	rt, running, stateText := a.resolveModLiveState(digest, item, info)
	if !a.settings.PetPluginEnabled {
		running = false
		stateText = "未启用"
	}
	key := digest + "|" + item.ID
	stateSig := ui.NewSignal(stateText)
	dotColor := a.modStateColor(rt.State, running)
	if !a.settings.PetPluginEnabled {
		dotColor = a.pal.muted
	}

	rowAttrs := []s.Attr{
		s.Position(s.Relative), s.Width(s.Fill), s.Radius(11),
		s.Padding(8, 10, 8, 10), s.Gap(8), s.Align(s.Center),
		s.Background(s.Transparent),
	}
	if selected {
		rowAttrs = append(rowAttrs, s.ZIndex(1))
	} else {
		rowAttrs = append(rowAttrs, s.Hover(s.Background(a.pal.surface)))
	}

	ui.Row().Style(rowAttrs...).Children(func() {
		if selected {
			a.selectionPill(pillKey, 11, a.pal.accentSoft, selectionPillMotion, s.ZIndex(0))
		}
		// 左侧可选中主体
		selBtn := ui.ButtonBase().Label("选择模组 "+item.Name).Style(
			s.Position(s.Relative), s.ZIndex(1),
			s.Grow(1), s.MinWidth(0),
			s.Background(s.Transparent), s.Padding(0),
			s.Align(s.Start), s.Justify(s.Center),
		).Children(func() {
			ui.Column().Style(s.Width(s.Fill), s.Gap(3)).Children(func() {
				nameColor := a.pal.ink
				nameAttrs := []s.Attr{
					s.FontSize(13),
					s.Width(s.Fill), s.SingleLine(true), s.Ellipsis("…"),
				}
				if selected {
					nameColor = a.pal.accent
					nameAttrs = append(nameAttrs, s.FontWeight(s.Bold))
				} else if !a.settings.PetPluginEnabled {
					nameColor = a.pal.muted
				}
				nameAttrs = append(nameAttrs, s.TextColor(nameColor))
				ui.Text(item.Name).Style(nameAttrs...)
				ui.Row().Style(s.Width(s.Fill), s.Gap(5), s.Align(s.Center)).Children(func() {
					ui.Box().Style(s.Width(6), s.Height(6), s.Radius(999), s.NoShrink(true), s.Background(dotColor))
					ui.Dynamic(func() {
						ui.Text(stateSig.Get()).Style(s.FontSize(11), s.TextColor(a.pal.muted), s.NoWrap(true))
					})
					if item.Version != "" {
						ui.Text("· "+item.Version).Style(s.FontSize(10.5), s.TextColor(a.pal.muted), s.SingleLine(true), s.Ellipsis("…"), s.Shrink(1))
					}
				})
			})
		})
		selBtn.OnClick(func() {
			if a.pluginSelectedModID == item.ID {
				return
			}
			a.pluginSelectedModID = item.ID
			a.scrollState("plugin-workbench-detail").ScrollTo(0, 0)
			a.playPluginDetailSlide()
			a.invalidate()
		})

		// 右侧独立开关（仅总开关开启时可切换）
		if a.settings.PetPluginEnabled {
			ui.Box().Style(s.Position(s.Relative), s.ZIndex(2), s.NoShrink(true)).Children(func() {
				a.pluginSwitchSized(key, running, true, func(on bool) {
					if on {
						stateSig.Set("启动中")
					} else {
						stateSig.Set("已停用")
					}
					a.setPetPluginModEnabled(digest, item.ID, on)
				}, 38, 22)
			})
		}
	})
}

func (a *nativeApp) pluginsDetailPanel(digest string, taken bool, item petModInfo, info petPluginRuntime) {
	rt, running, stateText := a.resolveModLiveState(digest, item, info)
	if !a.settings.PetPluginEnabled {
		running = false
		stateText = "未启用"
	}
	cfg, hasCfg := readPetModConfig(digest, item.ID)
	actionsTop := hasCfg && strings.EqualFold(strings.TrimSpace(cfg.ActionsPosition), "top") && len(cfg.Actions) > 0

	ui.Column().Style(
		s.Grow(1), s.MinWidth(0), s.Height(s.Fill),
		s.Background(a.pal.paper), s.BorderWidth(1), s.BorderColor(a.pal.line), s.Radius(16),
		s.Overflow(s.Clip),
	).Children(func() {
		// 顶部固定头栏（标题 + 轻量状态胶囊 + 移除/重新加载 + 置顶主操作按钮）
		a.pluginsDetailHeader(digest, item, info, rt, running, stateText, cfg, hasCfg, actionsTop)

		// 下方可滚动配置工作区
		ui.ScrollView().TrackScroll(a.scrollState("plugin-workbench-detail")).Style(
			s.Width(s.Fill), s.Grow(1), s.MinHeight(0),
			s.Padding(18, 22, 24, 22),
		).Children(func() {
			ui.Column().Style(
				s.Width(s.Fill), s.Gap(12),
				a.pluginDetailSlideStyle(),
			).Children(func() {
				if item.ID == captureResultsModID {
					a.pluginCaptureResults(digest, info.GameLive, a.settings.PetPluginEnabled && running, rt)
				}
				if !a.settings.PetPluginEnabled {
					a.pluginsDetailDisabledState(
						"插件总开关未开启",
						"开启插件总开关后，即可单独启停并配置此模组。",
						"立即启用插件",
						func() { a.savePetPlugin(digest, true) },
					)
					return
				}
				if !running {
					a.pluginsDetailDisabledState(
						"该模组当前已停用",
						"停用状态下不会在游戏内加载，也不会占用资源。开启后可查看和调整全部配置项。",
						"启用此模组",
						func() { a.setPetPluginModEnabled(digest, item.ID, true) },
					)
					return
				}
				if item.ID != captureResultsModID {
					a.pluginModRuntimeInfoCard(rt)
				}

				hasContent := false
				if item.ID == "kogyoku.petbridge" {
					hasContent = true
					a.pluginWorkbenchGroupCard("数据同步设置", func() {
						a.petAutoSyncRows(digest, taken)
					})
				}
				if item.ID == autoShopModID {
					hasContent = true
					a.pluginWorkbenchGroupCard("商店清单与余额", func() {
						a.autoShopInlineRows(digest, cfg)
					})
				}
				if hasCfg {
					hasContent = true
					a.pluginsDetailConfigBody(digest, item, cfg, actionsTop, rt)
				}
				if !hasContent {
					a.settingsCard(func() {
						a.settingsRow(true, func() {
							ui.Text("该模组无需额外配置，开启后进入游戏大世界即可自动生效。").Style(
								s.FontSize(12.5), s.TextColor(a.pal.muted), s.Padding(8, 2),
							)
						})
					})
				}
			})
		})
	})
}

func (a *nativeApp) modStateTextColor(state string, enabled bool) s.Color {
	switch state {
	case "active", "running", "hidden", "idle":
		if enabled {
			return s.Hex("#1f7a4c")
		}
		return a.pal.muted
	case "starting", "loading", "retrying", "waiting_world", "waiting_bridge", "paused":
		if enabled {
			return s.Hex("#9a6212")
		}
		return a.pal.muted
	case "failed", "stop_failed", "blocked", "error":
		if enabled {
			return s.Hex("#c0492f")
		}
		return a.pal.muted
	case "disabled":
		if enabled {
			return s.Hex("#9a6212")
		}
		return a.pal.muted
	}
	if enabled {
		return s.Hex("#9a6212")
	}
	return a.pal.muted
}

func (a *nativeApp) pluginModStatePill(state, label string, enabled bool) {
	if strings.TrimSpace(label) == "" {
		return
	}
	dotColor := a.modStateColor(state, enabled)
	textColor := a.modStateTextColor(state, enabled)
	bg := mixColor(dotColor, a.pal.paper, 0.11)
	border := mixColor(dotColor, a.pal.line, 0.35)
	if !enabled {
		bg = a.pal.surface
		border = a.pal.line
	}
	ui.Row().Style(
		s.Height(22), s.Padding(0, 9), s.Radius(999), s.NoShrink(true),
		s.Background(bg), s.BorderWidth(1), s.BorderColor(border),
		s.Align(s.Center), s.Gap(5),
	).Children(func() {
		ui.Box().Style(s.Width(6), s.Height(6), s.Radius(999), s.NoShrink(true), s.Background(dotColor))
		ui.Text(label).Style(s.FontSize(11.5), s.FontWeight(s.Semibold), s.TextColor(textColor), s.NoWrap(true))
	})
}

func (a *nativeApp) seedWarehouseJumpButton() {
	jumpBtn := motionButton().Label("前往烹饪-种子").Style(
		s.Height(26), s.Padding(0, 11), s.Radius(999), s.NoShrink(true),
		s.Background(a.pal.accentSoft), s.BorderWidth(1), s.BorderColor(mixColor(a.pal.accent, a.pal.line, 0.35)),
		s.Hover(s.Background(mixColor(a.pal.accent, a.pal.paper, 0.16)), s.BorderColor(mixColor(a.pal.accent, a.pal.line, 0.55))),
		s.Align(s.Center), s.Justify(s.Center), s.Cursor(s.CursorPointer),
	).Children(func() {
		ui.Row().Style(s.Align(s.Center), s.Gap(3)).Children(func() {
			ui.Text("查看种子库").Style(s.FontSize(11.5), s.FontWeight(s.Semibold), s.TextColor(a.pal.accent), s.NoWrap(true))
			ui.Text("›").Style(s.FontSize(13), s.FontWeight(s.Bold), s.TextColor(a.pal.accent), s.Margin(0, 0, 1, 0), s.NoWrap(true))
		})
	})
	jumpBtn.OnClick(a.openHomeSeedsWarehouse)
}

func (a *nativeApp) pluginsDetailHeader(digest string, item petModInfo, info petPluginRuntime, rt petModRuntime, running bool, stateText string, cfg petModConfig, hasCfg, actionsTop bool) {
	sourceLabel := "内置"
	if item.External {
		sourceLabel = "外部"
	}
	liveMsg := modHeaderStatusDetail(item.ID, running, rt)
	reloading := a.pluginReloadingMod[digest+"|"+item.ID]

	ui.Column().Style(
		s.Width(s.Fill), s.NoShrink(true),
		s.Padding(18, 22, 16, 22), s.Gap(10),
		s.BorderWidth(0, 0, 1, 0), s.BorderColor(a.pal.line),
	).Children(func() {
		// 第一行：模组名 + 版本 + 来源 + 轻量状态胶囊 + 移除 + 重新加载
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
			ui.Text(item.Name).Style(
				s.FontSize(18), s.FontWeight(s.Bold), s.TextColor(a.pal.ink),
				s.SingleLine(true), s.Ellipsis("…"), s.Shrink(1),
			)
			if item.Version != "" {
				ui.Text("v"+item.Version).Style(s.FontSize(12), s.TextColor(a.pal.muted), s.NoWrap(true))
			}
			a.tag(sourceLabel, !item.External)
			if a.settings.PetPluginEnabled && (running || liveMsg != "") {
				a.pluginModStatePill(rt.State, stateText, running || liveMsg != "")
			}
			ui.Box().Style(s.Grow(1))
			if item.External {
				rmBtn := motionButton().Label("移除 "+item.Name).Style(
					s.Height(28), s.Padding(0, 10), s.Radius(8), s.NoShrink(true),
					s.Background(s.Transparent), s.Hover(s.Background(a.pal.hover)),
					s.Align(s.Center), s.Justify(s.Center),
				).Children(func() {
					ui.Text("移除").Style(s.FontSize(12.5), s.TextColor(s.Hex("#c0492f")), s.NoWrap(true))
				})
				rmBtn.OnClick(func() { a.removeExternalMod(digest, item) })
			}
			if a.settings.PetPluginEnabled && running {
				reloadText := "重新加载"
				textColor := a.pal.ink
				bg := a.pal.surface
				attrs := []s.Attr{
					s.Height(28), s.Padding(0, 12), s.Radius(8), s.NoShrink(true),
					s.Background(bg), s.BorderWidth(1), s.BorderColor(a.pal.line),
					s.Align(s.Center), s.Justify(s.Center),
				}
				if reloading {
					reloadText = "重载中…"
					textColor = a.pal.muted
				} else {
					attrs = append(attrs, s.Hover(s.Background(a.pal.hover)), s.Cursor(s.CursorPointer))
				}
				reloadBtn := motionButton().Label("重新加载 " + item.Name).Style(attrs...).Children(func() {
					ui.Text(reloadText).Style(s.FontSize(12), s.FontWeight(s.Semibold), s.TextColor(textColor), s.NoWrap(true))
				})
				if !reloading {
					reloadBtn.OnClick(func() {
						a.reloadPetPluginMod(digest, item, info)
					})
				}
			}
		})

		// 第二行：模组简介
		if desc := strings.TrimSpace(item.Desc); desc != "" {
			ui.Text(desc).Style(s.FontSize(12.5), s.TextColor(a.pal.muted), s.Width(s.Fill), s.LineHeight(1.55))
		}

		// 仅在存在异常或非运行态附加提示说明时按需展示轻提示条；正常待命/运行时不再占一行空灰框
		if a.settings.PetPluginEnabled && liveMsg != "" && liveMsg != stateText {
			dotColor := a.modStateColor(rt.State, running || liveMsg != "")
			ui.Row().Style(
				s.Width(s.Fill), s.Padding(7, 11), s.Radius(9),
				s.Background(a.pal.surface), s.BorderWidth(1), s.BorderColor(a.pal.line),
				s.Align(s.Center), s.Gap(8),
			).Children(func() {
				ui.Box().Style(s.Width(6), s.Height(6), s.Radius(999), s.NoShrink(true), s.Background(dotColor))
				ui.Text(liveMsg).Style(s.FontSize(12), s.TextColor(a.pal.muted), s.Grow(1), s.MinWidth(0), s.LineHeight(1.4))
			})
		}

		// 第三行：actions_position=="top" 时，把操作按钮直接固定在顶栏
		if a.settings.PetPluginEnabled && running && actionsTop {
			a.pluginWorkbenchActionsBar(digest, item.ID, cfg, true, rt)
		}
	})
}

func (a *nativeApp) pluginsDetailDisabledState(title, desc, btnLabel string, onAction func()) {
	ui.Column().Style(
		s.Width(s.Fill), s.Padding(28, 24), s.Radius(14),
		s.Background(a.pal.surface), s.BorderWidth(1), s.BorderColor(a.pal.line),
		s.Align(s.Start), s.Gap(8),
	).Children(func() {
		ui.Text(title).Style(s.FontSize(14), s.FontWeight(s.Bold), s.TextColor(a.pal.ink))
		ui.Text(desc).Style(s.FontSize(12.5), s.TextColor(a.pal.muted), s.Width(s.Fill), s.LineHeight(1.55))
		if btnLabel != "" && onAction != nil {
			btn := motionButton().Label(btnLabel).Style(
				s.Height(32), s.Padding(0, 14), s.Radius(9), s.Margin(4, 0, 0, 0),
				s.Background(a.pal.accentFill), s.Hover(s.Background(primaryButtonHover)),
				s.Align(s.Center), s.Justify(s.Center),
			).Children(func() {
				ui.Text(btnLabel).Style(s.FontSize(12.5), s.FontWeight(s.Bold), s.TextColor(s.Hex("#ffffff")), s.NoWrap(true))
			})
			btn.OnClick(onAction)
		}
	})
}

// modHeaderStatusDetail 决定顶部状态条在状态名后是否拼接详细消息：
// 所有模组在运行态且存在宿主消息时，完整消息均已展示在下方「运行信息」或「本轮结果」栏，
// 顶部状态条统一只保留状态标签，避免切图或长进度文案重复塞进顶栏。
func modHeaderStatusDetail(modID string, running bool, rt petModRuntime) string {
	_ = modID
	if running && strings.TrimSpace(rt.Message) != "" {
		return ""
	}
	return modStatusDetail(rt)
}

// pluginModRuntimeInfoCard 把宿主上报的模组运行结果单独展示为一栏，
// 避免挤在顶部「运行中」状态条里，也与星结助手的「本轮结果」分区保持一致。
func (a *nativeApp) pluginModRuntimeInfoCard(rt petModRuntime) {
	message := strings.TrimSpace(rt.Message)
	if message == "" {
		return
	}
	a.pluginWorkbenchGroupCard("运行信息", func() {
		a.settingsRow(true, func() {
			ui.Text(message).Style(
				s.Grow(1), s.MinWidth(0),
				s.FontSize(12), s.TextColor(a.pal.ink), s.LineHeight(1.5),
			)
		})
	})
}

func (a *nativeApp) pluginWorkbenchGroupCard(title string, body func()) {
	a.pluginWorkbenchGroupCardWithAction(title, nil, body)
}

func (a *nativeApp) pluginWorkbenchGroupCardWithAction(title string, rightAction func(), body func()) {
	ui.Column().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
		if strings.TrimSpace(title) != "" || rightAction != nil {
			ui.Row().Style(s.Width(s.Fill), s.Padding(0, 4), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(8)).Children(func() {
				if strings.TrimSpace(title) != "" {
					ui.Text(title).Style(
						s.FontSize(12.5), s.FontWeight(s.Bold), s.TextColor(a.pal.ink),
					)
				}
				if rightAction != nil {
					rightAction()
				}
			})
		}
		a.settingsCard(body)
	})
}

type pluginActionFeedback struct {
	ActionID    string
	Label       string
	At          time.Time
	BaseMessage string
	ToggleOn    *bool
	ErrorText   string
}

func isPluginSectionTabsField(field petModField) bool {
	if field.Type != "select" || len(field.Options) < 2 {
		return false
	}
	return strings.EqualFold(strings.TrimSpace(field.Presentation), "tabs") || field.Key == "ui_section"
}

func (a *nativeApp) pluginSectionTabs(digest, modID string, field petModField, tabSig *ui.Signal[int], pillKey string) {
	ui.Dynamic(func() {
		curIdx := tabSig.Get()
		ui.Row().Key("plugin-tabs-"+modID+"-"+field.Key).Style(
			s.Background(a.pal.paper), s.BorderWidth(1), s.BorderColor(a.pal.line),
			s.Radius(12), s.Padding(3), s.Gap(2), s.Align(s.Center), s.AlignSelf(s.Start), s.Wrap(true),
		).Children(func() {
			for i, opt := range field.Options {
				idx := i
				option := opt
				selected := idx == curIdx
				textColor := a.pal.muted
				bg := s.Transparent
				if selected {
					textColor = a.pal.accent
					bg = s.RGBA(0, 0, 0, 0)
				}
				bAttrs := []s.Attr{
					s.Padding(6, 14), s.Radius(9), s.Background(bg),
					s.Position(s.Relative), s.Cursor(s.CursorPointer),
				}
				if !selected {
					bAttrs = append(bAttrs, s.Hover(s.Background(a.pal.surface), s.TextColor(a.pal.ink)))
				}
				btn := motionButton().Key("plugin-tab-"+modID+"-"+option.Value).Label(option.Label).Style(bAttrs...).Children(func() {
					if selected {
						a.selectionPill(pillKey, 9, a.pal.accentSoft, selectionPillMotion, s.Shadow(pillIndicatorShadow)).Key("pill")
					}
					tAttrs := []s.Attr{s.Position(s.Relative), s.ZIndex(1), s.FontSize(12.5), s.TextColor(textColor), s.NoWrap(true)}
					if selected {
						tAttrs = append(tAttrs, s.FontWeight(s.Bold))
					}
					ui.Text(option.Label).Key("label").Style(tAttrs...)
				})
				btn.OnClick(func() {
					oldIdx := tabSig.Peek()
					if idx == oldIdx {
						return
					}
					if idx > oldIdx {
						a.innerDirection = -1
					} else {
						a.innerDirection = 1
					}
					if err := writeModOption(digest, modID, field.Key, option.Value); err != nil {
						a.petPluginMessage = "切换分页失败：" + err.Error()
						a.invalidate()
						return
					}
					a.petPluginMessage = ""
					tabSig.Set(idx)
				})
			}
		})
	})
}

func compactModFeedbackSummary(msg string) string {
	msg = strings.TrimSpace(msg)
	if msg == "" {
		return ""
	}
	lines := strings.Split(msg, "\n")
	picked := ""
	for i := len(lines) - 1; i >= 0; i-- {
		line := strings.TrimSpace(lines[i])
		if line != "" {
			picked = line
			break
		}
	}
	if picked == "" {
		return ""
	}
	// 持续巡回/运行进度已在下方「本轮结果 / 运行信息」栏实时展示，不再抄一遍到顶栏回执里
	for _, livePrefix := range []string{"巡回中", "首领清次中", "星结中"} {
		if strings.HasPrefix(picked, livePrefix) {
			return ""
		}
	}
	// 若消息以「待命 · 」开头，只保留真正有意义的后半段回执
	for _, prefix := range []string{"待命 · ", "运行中 · "} {
		if strings.HasPrefix(picked, prefix) {
			picked = strings.TrimSpace(strings.TrimPrefix(picked, prefix))
		}
	}
	return picked
}

func (a *nativeApp) activePluginActionFeedback(digest, modID string) (pluginActionFeedback, bool) {
	fb, hasFB := a.pluginActionFeedback[digest+"|"+modID]
	if !hasFB {
		return pluginActionFeedback{}, false
	}
	ttl := 6 * time.Second
	if fb.ErrorText != "" {
		ttl = 12 * time.Second
	}
	if time.Since(fb.At) > ttl {
		return pluginActionFeedback{}, false
	}
	return fb, true
}

func (a *nativeApp) pluginWorkbenchActionFeedbackRow(fb pluginActionFeedback, rt petModRuntime) {
	now := time.Now()
	ts := fb.At.Format("15:04:05")
	if fb.ErrorText != "" {
		ui.Text(fmt.Sprintf("操作失败（%s）· %s", ts, fb.ErrorText)).Style(
			s.FontSize(11), s.TextColor(s.Hex("#c0492f")), s.Width(s.Fill), s.LineHeight(1.4),
		)
		return
	}
	if fb.ToggleOn != nil {
		verb := "已关闭"
		color := a.pal.muted
		if *fb.ToggleOn {
			verb = "已开启"
			color = s.Hex("#1f7a4c")
		}
		ui.Text(fmt.Sprintf("✓ %s「%s」· %s", verb, fb.Label, ts)).Style(
			s.FontSize(11), s.TextColor(color), s.Width(s.Fill), s.LineHeight(1.4),
		)
		return
	}
	curMsg := strings.TrimSpace(rt.Message)
	summary := ""
	if curMsg != "" && (curMsg != fb.BaseMessage || (now.Sub(fb.At) >= 450*time.Millisecond && strings.ToLower(strings.TrimSpace(rt.State)) != "running")) {
		summary = compactModFeedbackSummary(curMsg)
	}
	text := fmt.Sprintf("✓ 已触发「%s」· %s", fb.Label, ts)
	if summary != "" {
		text = fmt.Sprintf("✓ 已触发「%s」· %s · %s", fb.Label, ts, summary)
	}
	ui.Text(text).Style(
		s.FontSize(11), s.TextColor(s.Hex("#1f7a4c")), s.Width(s.Fill), s.LineHeight(1.4),
	)
}

func (a *nativeApp) pluginWorkbenchActionsBar(digest, modID string, cfg petModConfig, primaryFirst bool, rt petModRuntime) {
	visible := make([]petModAction, 0, len(cfg.Actions))
	for _, act := range cfg.Actions {
		if petModActionVisibleWithConfig(act, cfg, rt.State) {
			visible = append(visible, act)
		}
	}
	if len(visible) == 0 {
		return
	}
	fb, hasFB := a.activePluginActionFeedback(digest, modID)
	flashActive := hasFB && fb.ErrorText == "" && time.Since(fb.At) < 1200*time.Millisecond

	renderButtons := func() {
		ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Gap(8), s.Align(s.Center)).Children(func() {
			for i, act := range visible {
				action := act
				label := action.ResolveLabel(cfg)
				isToggle := action.ToggleField != ""
				toggleOn := isToggle && petModActionToggleOn(action, cfg)
				isFlashing := !isToggle && flashActive && fb.ActionID == action.ID

				bg := a.pal.surface
				border := a.pal.line
				fg := a.pal.accent
				hoverBg := a.pal.hover
				isDanger := strings.EqualFold(action.Variant, "danger")
				isPrimary := (primaryFirst && i == 0 && !isToggle) || strings.EqualFold(action.Variant, "primary") || isDanger
				if isDanger {
					bg = s.Hex("#c0492f")
					border = s.Hex("#c0492f")
					fg = s.Hex("#ffffff")
					hoverBg = s.Hex("#a63c25")
				} else if isPrimary {
					bg = a.pal.accentFill
					border = a.pal.accentFill
					fg = s.Hex("#ffffff")
					hoverBg = primaryButtonHover
				} else if toggleOn {
					bg = mixColor(s.Hex("#1f7a4c"), a.pal.paper, 0.12)
					border = mixColor(s.Hex("#1f7a4c"), a.pal.line, 0.55)
					fg = s.Hex("#1f7a4c")
					hoverBg = mixColor(s.Hex("#1f7a4c"), a.pal.paper, 0.18)
				} else if isFlashing {
					bg = a.pal.accentSoft
					border = mixColor(a.pal.accent, a.pal.line, 0.55)
					fg = a.pal.accent
					hoverBg = a.pal.accentSoft
				}

				displayLabel := label
				if isFlashing && !isPrimary && !isDanger {
					displayLabel = "✓ " + label
				}
				btn := motionButton().Label("执行 "+label).Style(
					s.Height(32), s.Padding(0, 14), s.Radius(9), s.NoShrink(true),
					s.Background(bg), s.BorderWidth(1), s.BorderColor(border),
					s.Hover(s.Background(hoverBg)), s.Align(s.Center), s.Justify(s.Center), s.Cursor(s.CursorPointer),
				).Children(func() {
					ui.Row().Style(s.Align(s.Center), s.Gap(6)).Children(func() {
						if isToggle {
							dot := a.pal.muted
							if toggleOn {
								dot = s.Hex("#1f7a4c")
							}
							ui.Box().Style(s.Width(6), s.Height(6), s.Radius(999), s.Background(dot))
						}
						lblAttrs := []s.Attr{s.FontSize(12.5), s.TextColor(fg), s.NoWrap(true)}
						if isPrimary || toggleOn || isFlashing {
							lblAttrs = append(lblAttrs, s.FontWeight(s.Bold))
						}
						ui.Text(displayLabel).Style(lblAttrs...)
					})
				})
				showSuccessFeedback := !isPrimary && !isDanger
				btn.OnClick(func() {
					if isToggle {
						a.toggleModActionField(digest, modID, cfg, action, rt)
					} else {
						a.runModActionWithFeedback(digest, modID, cfg, action, rt, showSuccessFeedback)
					}
				})
			}
		})
	}

	if !hasFB {
		renderButtons()
		return
	}
	ui.Column().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
		renderButtons()
		a.pluginWorkbenchActionFeedbackRow(fb, rt)
	})
}

func (a *nativeApp) pluginsDetailConfigBody(digest string, item petModInfo, cfg petModConfig, actionsTop bool, rt petModRuntime) {
	if desc := strings.TrimSpace(cfg.Desc); desc != "" && desc != strings.TrimSpace(item.Desc) {
		a.settingsCard(func() {
			a.settingsRow(true, func() {
				ui.Text(desc).Style(s.FontSize(12), s.TextColor(a.pal.muted), s.Width(s.Fill), s.LineHeight(1.55), s.Padding(6, 2))
			})
		})
	}

	// 检测是否存在顶部分页 Tab（presentation=="tabs" 或 key=="ui_section"）。
	// 用局部 Signal + nextPillMountKey + innerSwap 驱动：
	// 1. 外层重排（如展开/收起「本轮结果」）换代落位，杜绝选中胶囊跨坐标飞入；
	// 2. 点击切换分页时只改局部 Signal，胶囊丝滑滑动且下方卡片沿用全站 innerSwap 转场动画。
	var tabField petModField
	hasTabField := false
	for _, field := range cfg.Fields {
		if !petModFieldVisible(field, cfg) {
			continue
		}
		if isPluginSectionTabsField(field) {
			tabField = field
			hasTabField = true
			break
		}
	}

	if !hasTabField {
		a.pluginsDetailConfigSections(digest, item, cfg, actionsTop, rt)
		return
	}

	curVal := pluginSelectCurrentValue(cfg.Values[tabField.Key], tabField)
	initIdx := 0
	for i, opt := range tabField.Options {
		if opt.Value == curVal {
			initIdx = i
			break
		}
	}
	tabSig := ui.NewSignal(initIdx)
	pillKey := nextPillMountKey(fmt.Sprintf("plugin-tab:%s:%s", item.ID, tabField.Key))

	a.pluginSectionTabs(digest, item.ID, tabField, tabSig, pillKey)
	a.innerSwap(tabSig, false, 12, func(activeIdx int) {
		if activeIdx < 0 || activeIdx >= len(tabField.Options) {
			activeIdx = 0
		}
		activeCfg := cfg
		if fresh, ok := readPetModConfig(digest, item.ID); ok {
			activeCfg = fresh
		}
		clonedValues := make(map[string]string, len(activeCfg.Values)+1)
		for k, v := range activeCfg.Values {
			clonedValues[k] = v
		}
		clonedValues[tabField.Key] = tabField.Options[activeIdx].Value
		activeCfg.Values = clonedValues
		a.pluginsDetailConfigSections(digest, item, activeCfg, actionsTop, rt)
	})
}

func (a *nativeApp) pluginsDetailConfigSections(digest string, item petModInfo, cfg petModConfig, actionsTop bool, rt petModRuntime) {
	type fieldGroup struct {
		name   string
		fields []petModField
	}
	var groups []fieldGroup
	var advFields []petModField

	for _, field := range cfg.Fields {
		if !petModFieldVisible(field, cfg) {
			continue
		}
		if isPluginSectionTabsField(field) {
			continue
		}
		if field.Advanced {
			advFields = append(advFields, field)
			continue
		}
		gName := strings.TrimSpace(field.Group)
		if len(groups) == 0 || groups[len(groups)-1].name != gName {
			groups = append(groups, fieldGroup{name: gName})
		}
		groups[len(groups)-1].fields = append(groups[len(groups)-1].fields, field)
	}

	if item.ID == seedKeeperModID && len(groups) == 0 {
		ui.Row().Style(s.Width(s.Fill), s.Justify(s.End)).Children(func() {
			a.seedWarehouseJumpButton()
		})
	}

	for grpIdx, grp := range groups {
		title := grp.name
		if title == "" {
			title = "配置"
		}
		fields := grp.fields
		var rightAction func()
		if item.ID == seedKeeperModID && grpIdx == 0 {
			rightAction = a.seedWarehouseJumpButton
		}
		a.pluginWorkbenchGroupCardWithAction(title, rightAction, func() {
			wide := a.contentWidth() >= 820
			for idx := 0; idx < len(fields); idx++ {
				if wide && idx+1 < len(fields) && isPairedOrderedList(fields[idx], fields[idx+1]) {
					a.pluginOrderedListPairRow(digest, item.ID, cfg.Fields, fields[idx], fields[idx+1], cfg.Values, idx == 0)
					idx++
					continue
				}
				a.pluginConfigRowWithFields(digest, item.ID, cfg.Fields, fields[idx], cfg.Values, idx == 0)
			}
		})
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
		a.settingsCard(func() {
			a.settingsRow(true, func() {
				btn := motionButton().Label("切换高级设置").Style(
					s.Grow(1), s.MinWidth(0), s.Padding(6, 4), s.Radius(8),
					s.Background(s.Transparent), s.Hover(s.Background(a.pal.hover)),
					s.Align(s.Center), s.Justify(s.SpaceBetween),
				).Children(func() {
					ui.Text(fmt.Sprintf("%s 高级设置与快捷键（%d 项）", arrow, len(advFields))).Style(
						s.FontSize(12.5), s.FontWeight(s.Semibold), s.TextColor(a.pal.ink),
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
					a.pluginConfigRowAt(digest, item.ID, field, cfg.Values, false)
				}
			}
		})
	}

	if !actionsTop && len(cfg.Actions) > 0 {
		a.settingsCard(func() {
			a.settingsRow(true, func() {
				ui.Box().Style(s.Grow(1), s.MinWidth(0), s.Padding(6, 2)).Children(func() {
					a.pluginWorkbenchActionsBar(digest, item.ID, cfg, false, rt)
				})
			})
		})
	}
}
