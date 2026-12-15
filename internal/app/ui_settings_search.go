package app

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

type settingsSearchItem struct {
	page, group, label, aliases string
}

var settingsSearchItems = []settingsSearchItem{
	{settingsPagePlugins, "", "数据同步插件", "插件 安装 启用 更新 卸载 自动同步 实时同步 同步间隔 采集"},
	{settingsPageCloudSync, "", "云同步（实验性）", "云同步 实验性 cloud sync ios 手机 口令 密码 加密 配对 worker kv r2 同步 服务器"},
	{settingsPagePets, "", "紧凑视图", "6×5 6*5 放生 卡片显示 布局 缩小"},
	{settingsPagePets, "", "跳过空白位", "空白格子 空格 空位 槽位 卡片显示 仓库选项"},
	{settingsPagePets, "", "卡片默认状态", "详情卡片 默认展开 收起"},
	{settingsPagePets, "", "默认展开的区块", "详情卡片 技能 六维 词条 天赋 家园工种 进化路线 图鉴资料"},
	{settingsPageRelease, "protection", "总评保护门槛", "评级 放生"},
	{settingsPageRelease, "protection", "工种保护前 N", "工种排名"},
	{settingsPageRelease, "protection", "对口天赋前 N", "对口 家园天赋"},
	{settingsPageRelease, "protection", "坐骑移速系数（%）", "坐骑 骑乘速度"},
	{settingsPageRelease, "protection", "御四家全进化链保护", "御四家"},
	{settingsPageRelease, "protection", "SS/SSS 资质保护", "资质"},
	{settingsPageRelease, "protection", "双 S 资质保护", "双S"},
	{settingsPageRelease, "protection", "同种最快坐骑保护", "移速"},
	{settingsPageRelease, "protection", "物种独苗保底", "唯一 物种"},
	{settingsPageRelease, "protection", "当前生效规则", "规则摘要"},
	{settingsPageRelease, "boxes", "免检小屋", "小屋豁免"},
	{settingsPageRelease, "whitelist", "物种保护白名单", "添加保护物种 物种名称或编号"},
	{settingsPageAppearance, "", "主题", "跟随系统 浅色 深色"},
	{settingsPageAppearance, "", "奇波图标风格", "高清风 像素风"},
	{settingsPageAppearance, "", "程序图标", "青华幼狐 绮华灵狐 梦华九尾 应用图标"},
	{settingsPageDesktopWidget, "", "开启桌面小组件", "桌面小组件 小组件 widget 挂件"},
	{settingsPageDesktopWidget, "", "关闭到系统托盘", "系统托盘 托盘 关闭到托盘 关闭软件 后台运行"},
	{settingsPageDesktopWidget, "", "显示层级", "贴在桌面 置底 置顶悬浮"},
	{settingsPageDesktopWidget, "", "锁定位置", "解锁 防误拖 拖动 重置到默认位置"},
	{settingsPageDesktopWidget, "", "卡片不透明度", "透明度 透明"},
	{settingsPageDesktopWidget, "", "原初之流（体力）", "体力 回满"},
	{settingsPageDesktopWidget, "", "临期水滴倒计时", "凝萃原初水滴 过期提醒"},
	{settingsPageDesktopWidget, "", "周常速览", "星云伊欧 绒心布里尼 周本挑战 家园出售 危机讨伐钥石 轮换深渊"},
	{settingsPageDesktopWidget, "", "持有资产", "货币 秘虹晶 星虹 尤尼 家园币"},
	{settingsPageShortcuts, "", "聚焦搜索框", "快捷键 热键 键盘 Ctrl+K 搜索"},
	{settingsPageShortcuts, "", "刷新数据", "快捷键 热键 键盘 Ctrl+R 同步"},
	{settingsPageShortcuts, "", "关闭浮层 / 详情", "快捷键 热键 键盘 Esc 关闭"},
	{settingsPageShortcuts, "", "切换游戏内 HUD", "快捷键 热键 键盘 F8 全局 雷达"},
	{settingsPageAbout, "", "当前版本", "工具箱版本"},
	{settingsPageAbout, "", "游戏版本", "蓝色星原"},
	{settingsPageAbout, "", "检查更新", "软件更新"},
	{settingsPageAbout, "", "GitHub Releases", "GitHub 发布 下载"},
	{settingsPageAbout, "", "数据与素材来源", "星原档案室 BWiki 图鉴 弗利斯 行情"},
	{settingsPageAbout, "", "技术栈", "MyGo Windows"},
}

func (a *nativeApp) settingsSearchResults(query string) {
	items := a.settingsSearchEntries()
	found := false
	for _, tab := range settingsTabs {
		group := []settingsSearchItem{}
		for _, item := range items {
			if item.page == tab.key && settingsQueryHit(query, tab.label, item.label, item.aliases) {
				group = append(group, item)
			}
		}
		if len(group) == 0 {
			continue
		}
		found = true
		a.settingsSubheading(tab.label)
		a.settingsCard(func() {
			for i, item := range group {
				a.settingsRow(i == 0, func() {
					b := motionButton().Style(s.Width(s.Fill), s.MinHeight(40), s.Padding(6), s.Radius(8),
						s.Align(s.Center), s.Hover(s.Background(a.pal.hover))).
						Label("定位 " + item.label).Children(func() {
						ui.Text(item.label).Style(s.FontSize(13), s.Grow(1))
						if section := item.section(); section != "" {
							ui.Text(section).Style(s.FontSize(11), s.TextColor(a.pal.muted), s.Margin(0, 8, 0, 0))
						}
						ui.Text("›").Style(s.FontSize(17), s.TextColor(a.pal.muted))
					})
					b.OnClick(func() { a.selectSettingsPage(item.page, item.group, item.label) })
				})
			}
		})
	}
	if !found {
		ui.Text("没有匹配的设置").Style(s.FontSize(13), s.TextColor(a.pal.muted))
	}
}

func (item settingsSearchItem) section() string {
	switch item.group {
	case "protection":
		return "保护规则"
	case "boxes":
		return "免检小屋"
	case "whitelist":
		return "物种保护白名单"
	}
	if item.page == settingsPagePets {
		if item.label == "跳过空白位" {
			return "卡片显示"
		}
		return "详情卡片"
	}
	return ""
}

func (a *nativeApp) settingsSearchEntries() []settingsSearchItem {
	items := append([]settingsSearchItem{}, settingsSearchItems...)
	for _, box := range a.petBoxNames() {
		items = append(items, settingsSearchItem{settingsPageRelease, "boxes", box, ""})
	}
	return items
}

func (a *nativeApp) settingsRulesPage(query string) {
	group := a.settingsReleaseTab
	if group == "" {
		group = "protection"
	}
	ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(10)).Children(func() {
		a.settingsPageTitle("放生助手")
		ui.Box().Style(s.Grow(1))
		a.settingsAction("恢复默认规则", func() {
			a.loadReleaseDraft(defaultReleaseConfig())
			a.petsOptions.resetExempt = true
			a.invalidate()
		})
	})
	ui.Row().Style(s.Width(s.Fill)).Children(func() {
		a.settingsSegmented([]string{"保护规则", "免检小屋", "物种保护白名单"},
			[]string{"protection", "boxes", "whitelist"}, &group, func(value string) {
				a.selectSettingsPage(settingsPageRelease, value, "")
			})
	})
	switch group {
	case "boxes":
		a.petOptionsBoxesPage(query, true)
	case "whitelist":
		a.petOptionsWhitelistPage(query, true)
	default:
		a.petOptionsProtectionPage(query, true)
	}
}

func (a *nativeApp) settingsReleaseFooter() {
	ui.Row().Style(s.Width(s.Fill), s.MinHeight(54), s.NoShrink(true), s.Padding(8, 20), s.Align(s.Center), s.Gap(12),
		s.Background(a.pal.paper), s.BorderColor(a.pal.line), s.BorderWidth(1, 0, 0, 0)).Children(func() {
		message := "放生规则有未保存的修改"
		if a.settingsError != "" {
			message = a.settingsError
		}
		ui.Text(message).Style(s.FontSize(12), s.TextColor(a.pal.muted), s.Grow(1), s.NoWrap(true), s.Ellipsis("…"))
		a.settingsAction("取消修改", func() {
			a.loadReleaseDraft(a.releaseConfig)
			a.settingsError = ""
			a.invalidate()
		})
		save := motionButton().Style(s.Height(34), s.Padding(0, 14), s.Radius(8), s.Background(a.pal.accentFill),
			s.Hover(s.Background(primaryButtonHover))).Children(func() {
			ui.Text("保存规则").Style(s.FontSize(13), s.FontWeight(s.Bold), s.TextColor(s.Hex("#ffffff")))
		})
		save.OnClick(func() {
			a.petOptionsSave()
			a.invalidate()
		})
	})
}
