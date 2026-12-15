package app

import (
	"fmt"
	"slices"

	"kogyokubox/internal/config"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func (a *nativeApp) desktopWidgetOpacity() int {
	return config.DesktopWidgetOpacity(a.settings.DesktopWidgetOpacity)
}

func (a *nativeApp) desktopWidgetShowDroplet() bool {
	v := a.settings.DesktopWidgetShowDroplet
	return v == nil || *v
}

func (a *nativeApp) desktopWidgetShowWeekly() bool {
	v := a.settings.DesktopWidgetShowWeekly
	return v == nil || *v
}

func (a *nativeApp) desktopWidgetShowCurrencies() bool {
	v := a.settings.DesktopWidgetShowCurrencies
	return v != nil && *v
}

func (a *nativeApp) desktopWidgetWeeklyItems() []string {
	return config.DesktopWidgetItems(a.settings.DesktopWidgetWeeklyItems, config.DesktopWidgetWeeklyOptions())
}

func (a *nativeApp) desktopWidgetCurrencyItems() []string {
	return config.DesktopWidgetItems(a.settings.DesktopWidgetCurrencyItems, config.DesktopWidgetCurrencyOptions())
}

func desktopWidgetItemName(key string) string {
	switch key {
	case "nebula":
		return "星云伊欧"
	case "velvet":
		return "绒心布里尼"
	case "weekly_boss":
		return "周本挑战"
	case "home_sell":
		return "家园出售"
	case "crisis_key":
		return "危机讨伐钥石"
	case "abyss":
		return "轮换深渊"
	case "rainbow_crystal":
		return "秘虹晶"
	case "star_rainbow":
		return "星虹"
	case "yuni":
		return "尤尼"
	case "home_coin":
		return "家园币"
	}
	return key
}

func (a *nativeApp) saveDesktopWidgetSettings() {
	if err := (SettingsService{}).Save(a.settings); err != nil {
		a.pushToast(ToastItem{Key: "desktop-widget-save", Level: ToastError, Title: "桌面小组件设置未能保存", Subtitle: err.Error()})
	}
}

func (a *nativeApp) desktopWidgetSettingsChanged() {
	a.saveDesktopWidgetSettings()
	a.invalidateDesktopWidget()
	a.invalidate()
}

func (a *nativeApp) desktopWidgetSwitch(label string, value bool, set func(bool)) {
	a.pluginSwitch("desktop-widget:"+label, value, true, func(on bool) {
		set(on)
		a.desktopWidgetSettingsChanged()
	}).Label("切换" + label)
}

func (a *nativeApp) settingsDesktopWidgetPage(spotlight string) {
	a.settingsPageTitle("桌面小组件")
	basic := []petOptRow{
		{label: "开启桌面小组件", build: func(first bool) {
			a.optRowFrame(first, "开启桌面小组件", func() {
				a.desktopWidgetSwitch("桌面小组件", a.settings.DesktopWidgetEnabled, func(on bool) { a.settings.DesktopWidgetEnabled = on })
			})
		}},
		{label: "关闭到系统托盘", tip: "关闭主窗口时隐藏到系统托盘，桌面小组件和后台同步继续运行", build: func(first bool) {
			a.settingsRow(first, func() {
				ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
					a.settingsLabel("关闭到系统托盘")
					ui.Text("关闭主窗口后隐藏到系统托盘，桌面小组件和后台同步继续运行").Style(s.FontSize(11.5), s.TextColor(a.pal.muted))
				})
				a.desktopWidgetSwitch("关闭到系统托盘", a.settings.CloseToTrayOnClose, func(on bool) { a.settings.CloseToTrayOnClose = on })
			})
		}},
		{label: "显示层级", build: func(first bool) {
			a.optRowFrame(first, "显示层级", func() {
				layer := "desktop"
				if a.settings.DesktopWidgetPinTop {
					layer = "top"
				}
				a.settingsSegmented([]string{"贴在桌面", "置顶悬浮"}, []string{"desktop", "top"}, &layer, func(value string) {
					a.settings.DesktopWidgetPinTop = value == "top"
					a.desktopWidgetSettingsChanged()
				})
			})
		}},
		{label: "锁定位置", build: func(first bool) {
			a.settingsRow(first, func() {
				a.settingsLabel("锁定位置")
				ui.Box().Style(s.Grow(1))
				a.settingsAction("重置到默认位置", a.resetDesktopWidgetPosition)
				a.desktopWidgetSwitch("锁定位置", a.settings.DesktopWidgetLocked, func(on bool) { a.settings.DesktopWidgetLocked = on })
			})
		}},
		{label: "卡片不透明度", build: a.desktopWidgetOpacityRow},
	}
	content := []petOptRow{
		{label: "原初之流（体力）", build: func(first bool) {
			a.optRowFrame(first, "原初之流（体力）", func() { a.settingsValue("必选", false) })
		}},
		{label: "临期水滴倒计时", build: func(first bool) {
			a.settingsRow(first, func() {
				ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
					a.settingsLabel("临期水滴倒计时")
					ui.Text("仅当背包中有临期的「凝萃原初水滴」时显示").Style(s.FontSize(11.5), s.TextColor(a.pal.muted))
				})
				a.desktopWidgetSwitch("临期水滴倒计时", a.desktopWidgetShowDroplet(), func(on bool) { a.settings.DesktopWidgetShowDroplet = &on })
			})
		}},
		{label: "周常速览", build: func(first bool) {
			a.desktopWidgetChoices(first, "周常速览", a.desktopWidgetShowWeekly(), func(on bool) { a.settings.DesktopWidgetShowWeekly = &on },
				config.DesktopWidgetWeeklyOptions(), &a.settings.DesktopWidgetWeeklyItems)
		}},
		{label: "持有资产", build: func(first bool) {
			a.desktopWidgetChoices(first, "持有资产", a.desktopWidgetShowCurrencies(), func(on bool) { a.settings.DesktopWidgetShowCurrencies = &on },
				config.DesktopWidgetCurrencyOptions(), &a.settings.DesktopWidgetCurrencyItems)
		}},
	}
	for _, group := range []struct {
		title string
		rows  []petOptRow
	}{{"基础设置", basic}, {"展示内容", content}} {
		if rows := optRowsVisible(group.rows, spotlight, false); len(rows) > 0 {
			a.settingsSubheading(group.title)
			a.optCard(rows, "", true, 0)
		}
	}
}

func (a *nativeApp) desktopWidgetOpacityRow(first bool) {
	a.settingsRow(first, func() {
		a.settingsLabel("卡片不透明度")
		ui.Box().Style(s.Grow(1))
		value := ui.NewSignal(float64(a.desktopWidgetOpacity()))
		dragging, dirty := false, false
		// 拖动只改内存和小组件，不重建整页，也不逐像素写配置。键盘修改立即保存。
		flush := func() {
			if dirty {
				dirty = false
				a.saveDesktopWidgetSettings()
			}
		}
		ui.OnCleanup(flush)
		ui.StepSlider(value, config.DesktopWidgetMinOpacity, config.DesktopWidgetMaxOpacity, 1).
			Style(s.Width(240), s.Shrink(1)).Label("调整卡片不透明度").OnPointer(func(ev ui.PointerEvent) {
			switch ev.Kind {
			case ui.PointerPress:
				dragging = true
			case ui.PointerRelease, ui.PointerCancel:
				dragging = false
				flush()
			}
		}).OnChange(func() {
			a.settings.DesktopWidgetOpacity = int(value.Peek())
			dirty = true
			a.invalidateDesktopWidget()
			if !dragging {
				flush()
			}
		})
		ui.Dynamic(func() {
			ui.Textf("%.0f%%", value.Get()).Style(s.Width(40), s.TextAlign(s.End), s.NoShrink(true), s.FontSize(13), s.TextColor(a.pal.accent))
		})
	})
}

func (a *nativeApp) desktopWidgetChoices(first bool, title string, enabled bool, setEnabled func(bool), options []string, target *[]string) {
	selected := config.DesktopWidgetItems(*target, options)
	a.settingsRow(first, func() {
		a.settingsLabel(title)
		a.settingsValue(fmt.Sprintf("已选 %d / %d 项", len(selected), config.DesktopWidgetItemLimit), false)
		ui.Box().Style(s.Grow(1))
		a.desktopWidgetSwitch(title, enabled, setEnabled)
	})
	ui.Row().Style(s.Width(s.Fill), s.Gap(6), s.Wrap(true), s.Padding(0, 2, 12, 2)).Children(func() {
		for _, key := range options {
			name := desktopWidgetItemName(key)
			index := slices.Index(selected, key)
			active := index >= 0
			// 留一项，避免取消最后一项时被「空列表回落前三项」反选；可用整组开关隐藏。
			limited := active && len(selected) == 1 || !active && len(selected) >= config.DesktopWidgetItemLimit
			id := "desktop-widget:" + key
			a.craftChip(id, id, name, active, func() {
				if active {
					*target = slices.Delete(selected, index, index+1)
				} else {
					*target = append(selected, key)
				}
				a.desktopWidgetSettingsChanged()
			}).Label("切换" + name).Selected(active).Disabled(limited)
		}
	})
}
