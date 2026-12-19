package app

import (
	"fmt"
	"sort"
	"strings"
)

const forgeCraftPrefix = "forge-pool-"

// attachForgeCraftItems 把装备锻造副本并入加工页列表：
// 游戏里锻造铺按「培养目标/副本」展示（池名 + 难度 I~IV），每个副本随机产出多件装备，
// 因此这里一条配方对应一个副本池，而不是把 132 件装备平铺成一长串卡片。
// 注意不能修改静态缓存里的 crafting 指针，每次加载都复制一份切片。
func (a *nativeApp) attachForgeCraftItems() {
	a.forgePoolByCraftID = map[string]*nativeForgePool{}
	a.forgeItemByID = map[string]*nativeForgeItem{}
	a.forgePoolByID = map[int]*nativeForgePool{}
	if a.forging == nil {
		return
	}
	for i := range a.forging.Pools {
		pool := &a.forging.Pools[i]
		a.forgePoolByID[pool.ID] = pool
		a.forgePoolByCraftID[forgePoolCraftID(pool.ID)] = pool
	}
	for i := range a.forging.Items {
		fi := &a.forging.Items[i]
		a.forgeItemByID[fi.ID] = fi
	}
	if a.crafting == nil {
		return
	}
	items := make([]nativeCraftItem, 0, len(a.crafting.Items)+len(a.forging.Pools))
	items = append(items, a.crafting.Items...)
	for i := range a.forging.Pools {
		pool := &a.forging.Pools[i]
		preview := forgePreviewPoolItem(pool)
		image := ""
		if preview != nil {
			image = preview.Image
		}
		materials := make([]nativeMaterial, 0, len(pool.Materials))
		materials = append(materials, pool.Materials...)
		// 可选材料放进 MaterialOptions：搜索材料、仓库用途统计与原料跳转都会用到。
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
			ID:              forgePoolCraftID(pool.ID),
			Name:            pool.Name,
			OutputID:        fmt.Sprintf("forge-pool-%d", pool.ID),
			Category:        "装备锻造",
			Facilities:      []string{"锻造铺"},
			Duration:        pool.TimeMinutes * 60,
			OutputQty:       1,
			Materials:       materials,
			MaterialOptions: options,
			Image:           image,
		})
	}
	merged := *a.crafting
	merged.Items = items
	merged.Count = len(items)
	a.crafting = &merged
}

func forgePoolCraftID(poolID int) string {
	return fmt.Sprintf("%s%d", forgeCraftPrefix, poolID)
}

func forgeRoman(n int) string {
	switch n {
	case 1:
		return "I"
	case 2:
		return "II"
	case 3:
		return "III"
	case 4:
		return "IV"
	default:
		return fmt.Sprintf("%d", n)
	}
}

// forgePoolItemsSorted 把池内掉落按品质（金→紫→蓝）和概率从高到低排序。
func forgePoolItemsSorted(pool *nativeForgePool) []nativeForgePoolItem {
	if pool == nil {
		return nil
	}
	out := make([]nativeForgePoolItem, len(pool.Items))
	copy(out, pool.Items)
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Rarity != out[j].Rarity {
			return out[i].Rarity > out[j].Rarity
		}
		if out[i].Chance != out[j].Chance {
			return out[i].Chance > out[j].Chance
		}
		return out[i].Name < out[j].Name
	})
	return out
}

func forgePreviewPoolItem(pool *nativeForgePool) *nativeForgePoolItem {
	sorted := forgePoolItemsSorted(pool)
	if len(sorted) == 0 {
		return nil
	}
	return &sorted[0]
}

func forgePoolItemByID(pool *nativeForgePool, itemID string) *nativeForgePoolItem {
	if pool == nil || itemID == "" {
		return nil
	}
	for i := range pool.Items {
		if pool.Items[i].ID == itemID {
			return &pool.Items[i]
		}
	}
	return nil
}

func forgePoolItemChance(pool *nativeForgePool, itemID string) float64 {
	if pi := forgePoolItemByID(pool, itemID); pi != nil {
		return pi.Chance
	}
	return 0
}

func forgeItemInPool(fi *nativeForgeItem, poolID int) bool {
	if fi == nil {
		return false
	}
	for _, ref := range fi.Pools {
		if ref.PoolID == poolID {
			return true
		}
	}
	return false
}

func forgePoolsByName(forging *nativeForging, name string) []*nativeForgePool {
	if forging == nil || name == "" {
		return nil
	}
	var out []*nativeForgePool
	for i := range forging.Pools {
		pool := &forging.Pools[i]
		if pool.Name == name {
			out = append(out, pool)
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Difficulty < out[j].Difficulty })
	return out
}

// forgePoolMatchesTier 让「品阶」筛选按池内是否包含对应星级的装备来匹配：
// 锻造产物 rarity 4=金装=5星、3=紫装=4星、2=蓝装=3星，与装备条目的 Tier 保持一致。
func forgePoolMatchesTier(pool *nativeForgePool, filter string) bool {
	if filter == "" || filter == "全部" || filter == "all" {
		return true
	}
	if pool == nil {
		return false
	}
	for _, pi := range pool.Items {
		if nativeTierMatches(fmt.Sprintf("%d星", pi.Rarity+1), filter) {
			return true
		}
	}
	return false
}

func (a *nativeApp) forgeSearchMatch(item *nativeCraftItem, query string) bool {
	pool := a.forgePoolByCraftID[item.ID]
	if pool == nil || query == "" {
		return false
	}
	if strings.Contains(pool.Name, query) || query == forgeRoman(pool.Difficulty) || strings.Contains("锻造铺", query) {
		return true
	}
	for _, pi := range pool.Items {
		if strings.Contains(pi.Name, query) || strings.Contains(pi.SetName, query) || strings.Contains(pi.SlotName, query) {
			return true
		}
	}
	for _, fi := range a.forging.Items {
		if strings.Contains(fi.Desc, query) && forgeItemInPool(&fi, pool.ID) {
			return true
		}
	}
	return false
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
	for _, rarity := range []int{4, 3, 2} {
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

type forgeTargetGroup struct {
	Name        string
	Pools       []*nativeForgePool
	Items       []*nativeCraftItem
	DefaultPool *nativeForgePool
	DefaultItem *nativeCraftItem
}

// forgeGroupTargets 将过滤后的锻造池按培养目标（套装/副本名）聚合成组，
// 对齐游戏里左侧「培养目标」每套一张大卡、右侧切 I~IV 难度的布局。
func (a *nativeApp) forgeGroupTargets(items []*nativeCraftItem) []forgeTargetGroup {
	indexByName := map[string]int{}
	out := make([]forgeTargetGroup, 0, 12)
	for _, item := range items {
		pool := a.forgePoolByCraftID[item.ID]
		if pool == nil {
			continue
		}
		idx, ok := indexByName[pool.Name]
		if !ok {
			idx = len(out)
			indexByName[pool.Name] = idx
			out = append(out, forgeTargetGroup{Name: pool.Name})
		}
		g := &out[idx]
		g.Pools = append(g.Pools, pool)
		g.Items = append(g.Items, item)
	}
	for i := range out {
		g := &out[i]
		// 按难度升序排列，默认展示最高可用难度（如 IV）。
		order := make([]int, len(g.Pools))
		for j := range order {
			order[j] = j
		}
		sort.SliceStable(order, func(x, y int) bool {
			return g.Pools[order[x]].Difficulty < g.Pools[order[y]].Difficulty
		})
		pools := make([]*nativeForgePool, len(g.Pools))
		craftItems := make([]*nativeCraftItem, len(g.Items))
		for j, o := range order {
			pools[j] = g.Pools[o]
			craftItems[j] = g.Items[o]
		}
		g.Pools = pools
		g.Items = craftItems
		g.DefaultPool = pools[len(pools)-1]
		g.DefaultItem = craftItems[len(craftItems)-1]
	}
	return out
}

// forgeHeroItems 为培养目标挑选最具代表性的 3 件装备（上衣主件 + 裤子/靴子 + 饰品），
// 用于合成游戏同款的“套装组合陈列”视觉。
func forgeHeroItems(pool *nativeForgePool) (mainItem, subRight, subLeft *nativeForgePoolItem) {
	sorted := forgePoolItemsSorted(pool)
	if len(sorted) == 0 {
		return nil, nil, nil
	}
	pickSlot := func(slots ...int) *nativeForgePoolItem {
		for _, slot := range slots {
			for i := range sorted {
				if sorted[i].Slot == slot {
					it := sorted[i]
					return &it
				}
			}
		}
		return nil
	}
	mainItem = pickSlot(2, 1, 3, 4, 5)
	subRight = pickSlot(3, 1)
	if subRight != nil && mainItem != nil && subRight.ID == mainItem.ID {
		subRight = nil
	}
	subLeft = pickSlot(5, 4)
	if subLeft != nil && ((mainItem != nil && subLeft.ID == mainItem.ID) || (subRight != nil && subLeft.ID == subRight.ID)) {
		subLeft = nil
	}
	return mainItem, subRight, subLeft
}

func forgeCompactCount(v float64) string {
	if v >= 10000 {
		return fmt.Sprintf("%.1f万", v/10000)
	}
	if v == float64(int64(v)) {
		return fmt.Sprintf("%d", int64(v))
	}
	return fmt.Sprintf("%.1f", v)
}

func forgeFormatClock(sec float64) string {
	total := int(sec + 0.5)
	if total < 0 {
		total = 0
	}
	h := total / 3600
	m := (total % 3600) / 60
	ss := total % 60
	if h > 0 {
		return fmt.Sprintf("%02d时%02d分%02d秒", h, m, ss)
	}
	return fmt.Sprintf("%02d分%02d秒", m, ss)
}
