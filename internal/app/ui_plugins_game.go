package app

import (
	"context"
	"fmt"
	"strings"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func (a *nativeApp) petGameDirText() string {
	if dir := strings.TrimSpace(a.settings.PetPluginGameDir); dir != "" {
		return dir
	}
	return "未设置"
}

// petGameHint 说明游戏目录的用途与游戏侧是否已经写入。
func (a *nativeApp) petGameHint() string {
	if strings.TrimSpace(a.settings.PetPluginGameDir) == "" {
		return "点击「自动探寻」自动识别本机的国服 / 台服 / 日服客户端，或手动选择主程序所在目录。"
	}
	regionLabel := petGameRegionLabel(a.activePetGameRegion())
	if !a.settings.PetPluginEnabled {
		return fmt.Sprintf("当前指向%s目录，启用插件后将自动写入游戏侧组件。", regionLabel)
	}
	if !a.settings.PetPluginGameInstalled {
		return fmt.Sprintf("当前指向%s，游戏侧尚未写入，可点「指向%s」或重新启用插件写入。", regionLabel, regionLabel)
	}
	return fmt.Sprintf("当前仅指向%s并已写入游戏侧组件；切换区服时会自动清理旧服代理，保持其他区服目录纯净。", regionLabel)
}

// petGameTakenHint 在检测到游戏目录的注入被别的加载器接管时给出恢复说明。
func (a *nativeApp) petGameTakenHint() string {
	return "当前激活区服游戏目录里的 xinput 代理和 azurlua-bootstrap.ini 已被其他加载器（多为 AzurLua 的「修复注入」）改写，小玉的同步模组不会再被加载。点「重新写入」覆盖回去（或把插件停用再启用一次），重启游戏后同步恢复。"
}

func (a *nativeApp) petGameDirRows(taken bool) {
	dirs, active := a.petGameDirs()
	digest := a.settings.PetPluginPackage
	installedRegion := a.installedPetGameRegion()

	// 标题与一键自动探寻行
	a.settingsRow(false, func() {
		ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
			ui.Text("游戏客户端（单服互斥指向）").Style(s.FontSize(13), s.FontWeight(s.Bold), s.TextColor(a.pal.ink))
			ui.Text("分别记录国服 / 台服 / 日服路径，同一时间仅写入 1 个激活区服，切服时自动清理旧服代理。").Style(
				s.FontSize(11.5), s.TextColor(a.pal.muted), s.LineHeight(1.4),
			)
		})
		a.settingsAction("自动探寻", func() {
			a.discoverPetGameClientsAsync(true)
		})
	})

	// 分区服行：国服 / 台服 / 日服
	for _, r := range petGameRegionOrder {
		region := r
		label := petGameRegionLabel(region)
		dir := strings.TrimSpace(dirs[region])
		valid := dir != "" && resolvePetGameExecutable(dir) != ""
		isActive := region == active && dir != ""
		isInstalled := a.settings.PetPluginEnabled && a.settings.PetPluginGameInstalled &&
			installedRegion == region && isActive && !taken

		badgeText := "未检测到"
		badgeBg := a.pal.surface
		badgeFg := a.pal.muted
		switch {
		case isActive && taken:
			badgeText = "当前指向 · 被接管"
			badgeBg = a.pal.warnSoft
			badgeFg = s.Hex("#c0492f")
		case isInstalled:
			badgeText = "当前指向 · 已写入"
			badgeBg = s.RGBA(34, 160, 107, 0.12)
			badgeFg = s.Hex("#1e8a5c")
		case isActive && valid:
			badgeText = "当前指向"
			badgeBg = a.pal.accentSoft
			badgeFg = a.pal.accent
		case valid:
			badgeText = "已发现 · 未写入"
			badgeBg = a.pal.surface
			badgeFg = a.pal.muted
		case dir != "" && !valid:
			badgeText = "目录已失效"
			badgeBg = a.pal.warnSoft
			badgeFg = a.pal.warn
		}

		pathText := dir
		if pathText == "" {
			pathText = fmt.Sprintf("未检测到%s客户端（可点「自动探寻」或右侧手动选择）", label)
		}

		a.settingsRow(false, func() {
			ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(3)).Children(func() {
				ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
					ui.Text(label).Style(s.FontSize(13), s.FontWeight(s.Semibold), s.TextColor(a.pal.ink), s.NoWrap(true))
					ui.Box().Style(
						s.Padding(2, 8), s.Radius(999), s.Background(badgeBg), s.NoShrink(true),
					).Children(func() {
						ui.Text(badgeText).Style(s.FontSize(11), s.FontWeight(s.Semibold), s.TextColor(badgeFg), s.NoWrap(true))
					})
				})
				ui.Text(pathText).Style(
					s.FontSize(11.5), s.TextColor(a.pal.muted),
					s.SingleLine(true), s.Ellipsis("…"), s.Width(s.Fill),
				)
			})
			ui.Row().Style(s.Align(s.Center), s.Gap(6), s.NoShrink(true)).Children(func() {
				if valid && (!isActive || (a.settings.PetPluginEnabled && digest != "" && !isInstalled && !taken)) {
					btnText := "指向" + label
					if isActive {
						btnText = "立即写入"
					}
					actBtn := motionButton().Label("切换指向 " + label).Style(
						s.Height(28), s.Padding(0, 10), s.Radius(8), s.NoShrink(true),
						s.Background(a.pal.accentSoft), s.Hover(s.Background(a.pal.hover)),
						s.Align(s.Center), s.Justify(s.Center),
					).Children(func() {
						ui.Text(btnText).Style(s.FontSize(12), s.FontWeight(s.Semibold), s.TextColor(a.pal.accent), s.NoWrap(true))
					})
					actBtn.OnClick(func() {
						a.switchPetGameRegion(region)
					})
				}
				pickBtn := motionButton().Label("选择" + label + "目录").Style(
					s.Height(28), s.Padding(0, 10), s.Radius(8), s.NoShrink(true),
					s.Background(a.pal.surface), s.BorderWidth(1), s.BorderColor(a.pal.line),
					s.Hover(s.Background(a.pal.hover)),
					s.Align(s.Center), s.Justify(s.Center),
				).Children(func() {
					ui.Text("选择…").Style(s.FontSize(12), s.TextColor(a.pal.ink), s.NoWrap(true))
				})
				pickBtn.OnClick(func() {
					a.choosePetGameDirForRegion(region)
				})
			})
		})
	}

	if taken {
		a.settingsRow(false, func() {
			ui.Text("当前区服注入已被其他加载器接管").Style(s.FontSize(12.5), s.FontWeight(s.Bold), s.TextColor(s.Hex("#c0492f")))
			ui.Box().Style(s.Grow(1))
			a.settingsAction("重新写入", a.reinstallPetGameSide)
		})
	}
}

func (a *nativeApp) petGameSettingsCard() {
	taken := a.settings.PetPluginEnabled && a.settings.PetPluginGameInstalled &&
		petGameSideState(a.petGameInstalledDir(), a.settings.PetPluginPackage) != petGameSideOurs
	a.settingsCard(func() {
		a.petGameDirRows(taken)
	})
	if taken {
		ui.Text(a.petGameTakenHint()).Style(s.FontSize(12.5), s.TextColor(s.Hex("#c0492f")), s.Width(s.Fill), s.Margin(6, 0, 0, 0))
		return
	}
	if hint := a.petGameHint(); hint != "" {
		ui.Text(hint).Style(s.FontSize(12.5), s.TextColor(a.pal.muted), s.Width(s.Fill), s.Margin(6, 0, 0, 0))
	}
}

func (a *nativeApp) choosePetGameDir() {
	a.choosePetGameDirForRegion("")
}

func (a *nativeApp) choosePetGameDirForRegion(region petGameRegion) {
	dirs, _ := a.petGameDirs()
	defaultPath := a.settings.PetPluginGameDir
	title := "选择游戏目录"
	msg := "选择 AzurPromilia.exe / AzurPromiliaJP.exe 所在的文件夹"
	if region != "" {
		label := petGameRegionLabel(region)
		title = "选择" + label + "游戏目录"
		msg = fmt.Sprintf("选择%s主程序（%s）所在的文件夹", label, petGameRegionExecutableName(region))
		if d := strings.TrimSpace(dirs[region]); d != "" {
			defaultPath = d
		}
	}
	paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
		Parent:      mygo.CallerWindow(context.Background()),
		Title:       title,
		ButtonLabel: "选择",
		Message:     msg,
		DefaultPath: defaultPath,
		Directory:   true,
	})
	if err != nil || len(paths) == 0 {
		return
	}
	dir := paths[0]
	if region != "" {
		if !isPetGameDirValidForRegion(dir, region) {
			a.petPluginMessage = fmt.Sprintf("该目录里没有%s主程序 %s，请选择正确的游戏目录",
				petGameRegionLabel(region), petGameRegionExecutableName(region))
			a.invalidate()
			return
		}
		a.savePetGameDirForRegion(region, dir)
		return
	}
	if resolvePetGameExecutable(dir) == "" {
		a.petPluginMessage = "该目录里没有 AzurPromilia.exe 或 AzurPromiliaJP.exe，请选择游戏主程序所在目录"
		a.invalidate()
		return
	}
	a.savePetGameDir(dir)
}
