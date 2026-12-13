package app

import (
	"context"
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
		return "先选择游戏目录（AzurPromilia.exe 或 AzurPromiliaJP.exe 所在文件夹）；启用插件时才会往该目录写入游戏侧组件。"
	}
	if !a.settings.PetPluginEnabled {
		return "游戏目录已设置，启用插件后写入游戏侧组件。"
	}
	if !a.settings.PetPluginGameInstalled {
		return "游戏侧尚未写入，可点「启用」重新安装，或检查插件是否完整。"
	}
	return "游戏侧已写入游戏目录，启动游戏并进入大世界后点「刷新」即可同步；若点过 AzurLua 的「修复注入」，回来点「停用」再「启用」就能把注入拿回来。"
}

// petGameTakenHint 在检测到游戏目录的注入被别的加载器接管时给出恢复说明。
func (a *nativeApp) petGameTakenHint() string {
	return "游戏目录里的 xinput 代理和 azurlua-bootstrap.ini 已被其他加载器（多为 AzurLua 的「修复注入」）改写，小玉的同步模组不会再被加载。点上面「重新写入」覆盖回去（或把插件停用再启用一次），重启游戏后同步恢复。"
}

func (a *nativeApp) petGameDirRows(taken bool) {
	a.settingsRow(false, func() {
		ui.Column().Style(s.Grow(1), s.Gap(2)).Children(func() {
			ui.Text("游戏目录").Style(s.FontSize(13), s.TextColor(a.pal.ink))
			ui.Text(a.petGameDirText()).Style(s.FontSize(11.5), s.TextColor(a.pal.muted))
		})
		a.settingsAction("选择…", a.choosePetGameDir)
	})
	if taken {
		a.settingsRow(false, func() {
			ui.Text("注入已被其他加载器接管").Style(s.FontSize(12.5), s.FontWeight(s.Bold), s.TextColor(s.Hex("#c0492f")))
			ui.Box().Style(s.Grow(1))
			a.settingsAction("重新写入", a.reinstallPetGameSide)
		})
	}
}

func (a *nativeApp) petGameSettingsCard() {
	taken := a.settings.PetPluginEnabled && a.settings.PetPluginGameInstalled &&
		petGameSideState(a.petGameInstalledDir(), a.settings.PetPluginPackage) != petGameSideOurs
	a.settingsCard(func() {
		a.settingsRow(true, func() {
			a.settingsLabel("游戏目录")
			ui.Box().Style(s.Grow(1))
			a.settingsValue(a.petGameDirText(), false)
			a.settingsAction("选择…", a.choosePetGameDir)
		})
		if taken {
			a.settingsRow(true, func() {
				ui.Text("注入已被接管").Style(s.FontSize(12.5), s.FontWeight(s.Bold), s.TextColor(s.Hex("#c0492f")))
				ui.Box().Style(s.Grow(1))
				a.settingsAction("重新写入", a.reinstallPetGameSide)
			})
		}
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
	paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
		Parent:      mygo.CallerWindow(context.Background()),
		Title:       "选择游戏目录",
		ButtonLabel: "选择",
		Message:     "选择 AzurPromilia.exe / AzurPromiliaJP.exe 所在的文件夹",
		DefaultPath: a.settings.PetPluginGameDir,
		Directory:   true,
	})
	if err != nil || len(paths) == 0 {
		return
	}
	dir := paths[0]
	if resolvePetGameExecutable(dir) == "" {
		a.petPluginMessage = "该目录里没有 AzurPromilia.exe 或 AzurPromiliaJP.exe，请选择游戏主程序所在目录"
		a.invalidate()
		return
	}
	a.savePetGameDir(dir)
}
