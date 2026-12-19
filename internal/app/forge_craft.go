package app

import (
	"fmt"
	"strings"
)

const forgeCraftPrefix = "forge-"

// attachForgeCraftItems 把装备锻造条目并入加工页列表：
// 每件可锻造装备对应一张产出卡，主配方（所属随机池）决定材料、耗时与可做轮数。
// 注意不能修改静态缓存里的 crafting 指针，每次加载都复制一份切片。
func (a *nativeApp) attachForgeCraftItems() {
	a.forgeCraftByID = map[string]*nativeForgeItem{}
	a.forgePoolByID = map[int]*nativeForgePool{}
	if a.forging == nil {
		return
	}
	for i := range a.forging.Pools {
		pool := &a.forging.Pools[i]
		a.forgePoolByID[pool.ID] = pool
	}
	if a.crafting == nil {
		return
	}
	items := make([]nativeCraftItem, 0, len(a.crafting.Items)+len(a.forging.Items))
	items = append(items, a.crafting.Items...)
	for i := range a.forging.Items {
		fi := &a.forging.Items[i]
		pool := a.forgePoolByID[fi.PrimaryPoolID]
		if pool == nil {
			continue
		}
		craftID := forgeCraftPrefix + fi.ID
		materials := make([]nativeMaterial, 0, len(pool.Materials))
		materials = append(materials, pool.Materials...)
		// 可选材料也放进 MaterialOptions：搜索材料、仓库用途统计与原料跳转都会用到。
		var options []nativeMaterial
		seen := map[string]bool{}
		for _, group := range pool.MaterialGroups {
			for _, m := range group.Materials {
				if seen[m.Name] {
					continue
				}
				seen[m.Name] = true
				options = append(options, m)
			}
		}
		items = append(items, nativeCraftItem{
			ID:              craftID,
			Name:            fi.Name,
			OutputID:        fi.ID,
			Tier:            fi.Tier,
			Category:        fi.SlotName,
			Tab:             fi.SlotName,
			Facilities:      []string{fi.Facility},
			Duration:        pool.TimeMinutes * 60,
			OutputQty:       1,
			Materials:       materials,
			MaterialOptions: options,
			Image:           fi.Image,
		})
		a.forgeCraftByID[craftID] = fi
	}
	merged := *a.crafting
	merged.Items = items
	merged.Count = len(items)
	a.crafting = &merged
}

func (a *nativeApp) forgeSearchMatch(item *nativeCraftItem, query string) bool {
	fi := a.forgeCraftByID[item.ID]
	if fi == nil || query == "" {
		return false
	}
	for _, s := range []string{fi.SlotName, fi.SetName, fi.Facility, fi.Desc} {
		if s != "" && strings.Contains(s, query) {
			return true
		}
	}
	for _, ref := range fi.Pools {
		if strings.Contains(ref.PoolName, query) {
			return true
		}
	}
	return false
}

func forgePrimaryChance(fi *nativeForgeItem) float64 {
	for _, ref := range fi.Pools {
		if ref.PoolID == fi.PrimaryPoolID {
			return ref.Chance
		}
	}
	return 0
}

func forgeRarityName(rarity int) string {
	switch rarity {
	case 4:
		return "金装"
	case 3:
		return "紫装"
	case 2:
		return "蓝装"
	case 1:
		return "绿装"
	default:
		return "白装"
	}
}

func forgePoolRarityText(pool *nativeForgePool) string {
	if pool == nil {
		return ""
	}
	parts := make([]string, 0, 3)
	for _, rarity := range []int{2, 3, 4} {
		p, ok := pool.RarityRates[fmt.Sprint(rarity)]
		if !ok || p <= 0 {
			continue
		}
		if p == float64(int(p)) {
			parts = append(parts, fmt.Sprintf("%s %.0f%%", forgeRarityName(rarity), p))
		} else {
			parts = append(parts, fmt.Sprintf("%s %.2f%%", forgeRarityName(rarity), p))
		}
	}
	return strings.Join(parts, " · ")
}
