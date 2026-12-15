package config

import "slices"

const (
	DesktopWidgetMinOpacity = 65
	DesktopWidgetMaxOpacity = 100
	DesktopWidgetItemLimit  = 4
)

// 每组前三项是默认选择。返回独立切片，避免勾选调整时改写后续的默认值。
func DesktopWidgetWeeklyOptions() []string {
	return []string{"nebula", "velvet", "weekly_boss", "home_sell", "crisis_key", "abyss"}
}

func DesktopWidgetCurrencyOptions() []string {
	return []string{"rainbow_crystal", "star_rainbow", "yuni", "home_coin"}
}

func DesktopWidgetOpacity(value int) int {
	if value == 0 {
		return 86
	}
	return max(DesktopWidgetMinOpacity, min(value, DesktopWidgetMaxOpacity))
}

// DesktopWidgetItems 保留用户勾选顺序；忽略未知项、跨组项和重复项。
func DesktopWidgetItems(items, options []string) []string {
	valid := make([]string, 0, DesktopWidgetItemLimit)
	for _, key := range items {
		if slices.Contains(options, key) && !slices.Contains(valid, key) {
			valid = append(valid, key)
			if len(valid) == DesktopWidgetItemLimit {
				break
			}
		}
	}
	if len(valid) == 0 {
		return slices.Clone(options[:min(3, len(options))])
	}
	return valid
}

// 保留零值，旧设置即便因其他字段变更而重存，也不必补写小组件默认项。
func (cfg *UserSettings) normalizeDesktopWidget() {
	if cfg.DesktopWidgetOpacity != 0 {
		cfg.DesktopWidgetOpacity = DesktopWidgetOpacity(cfg.DesktopWidgetOpacity)
	}
	if len(cfg.DesktopWidgetWeeklyItems) > 0 {
		cfg.DesktopWidgetWeeklyItems = DesktopWidgetItems(cfg.DesktopWidgetWeeklyItems, DesktopWidgetWeeklyOptions())
	}
	if len(cfg.DesktopWidgetCurrencyItems) > 0 {
		cfg.DesktopWidgetCurrencyItems = DesktopWidgetItems(cfg.DesktopWidgetCurrencyItems, DesktopWidgetCurrencyOptions())
	}
}
