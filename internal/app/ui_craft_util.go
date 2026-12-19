package app

import (
	"fmt"
	"sort"
)

func (a *nativeApp) craftTimeInfo(item *nativeCraftItem) craftTime {
	base := item.Duration
	if base < 0 {
		base = 0
	}
	reduction := a.settings.CraftTimeReductPct
	if reduction < 0 {
		reduction = 0
	}
	speed := a.settings.CraftSpeedPct
	if speed < 0 {
		speed = 0
	}
	current := base
	if item.CurrentDuration > 0 {
		current = item.CurrentDuration
	} else if reduction > 0 {
		current = base * (1 - reduction/100)
	} else if speed > 0 {
		current = base / (1 + speed/100)
	}
	return craftTime{Base: base, Current: current, Reduction: reduction, Speed: speed}
}

func (a *nativeApp) craftCurrentDuration(item *nativeCraftItem) float64 {
	return a.craftTimeInfo(item).Current
}

// craftUses 返回把该材料当配方的加工产物，按配方名排序。
func (a *nativeApp) craftUses(name string) []*nativeCraftItem {
	if a.crafting == nil || name == "" {
		return nil
	}
	out := make([]*nativeCraftItem, 0, 2)
	for i := range a.crafting.Items {
		item := &a.crafting.Items[i]
		matched := false
		for _, material := range item.Materials {
			if material.Name == name {
				matched = true
				break
			}
		}
		if !matched {
			for _, material := range item.MaterialOptions {
				if material.Name == name {
					matched = true
					break
				}
			}
		}
		if matched {
			out = append(out, item)
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

func craftStateText(info nativeCraftInfo) string {
	if !info.HasInfo {
		return "无配方"
	}
	if info.Rounds > 0 {
		return "可做"
	}
	return "缺料"
}

func craftRoundsText(info nativeCraftInfo) string {
	if !info.HasInfo {
		return "—"
	}
	return nativeFloat(info.Rounds)
}

func craftFootText(info nativeCraftInfo, duration float64) string {
	if info.HasInfo && info.Rounds > 0 {
		return craftRoundsText(info) + " 轮 · " + fmtDuration(duration)
	}
	return "单轮 " + fmtDuration(duration)
}

func fmtDuration(seconds float64) string {
	if seconds <= 0 {
		return "—"
	}
	if seconds < 1 {
		return "<1 秒"
	}
	if seconds < 60 {
		whole := int(seconds)
		if whole < 1 {
			whole = 1
		}
		return fmt.Sprintf("%d 秒", whole)
	}
	minutes := int(seconds) / 60
	rest := int(seconds) % 60
	if rest == 0 {
		return fmt.Sprintf("%d 分", minutes)
	}
	return fmt.Sprintf("%d 分 %d 秒", minutes, rest)
}

func priceText(price *float64) string {
	if price == nil {
		return "—"
	}
	return nativeFloat(*price) + " 币"
}
