package app

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
)

var nativeCatalogFacetOrder = []string{
	"元素", "对决标签", "阶段", "奇波类型", "家园工种", "战斗定位", "获得印记",
	"消耗印记", "捕捉地图", "骑乘类型", "种族", "体型", "异色", "特殊", "牧场产物", "击杀掉落",
}

var nativeCatalogScopes = []string{"全部", "已开", "未开"}

const catalogDefaultStrength = "仅按所选排序"

var nativeCatalogStrengthModes = []string{"强度优先", "协战优先", "奇波对决优先", catalogDefaultStrength}

var nativeCatalogSortKeys = []string{
	"图鉴编号", "工种评分下限", "工种评分上限", "牧场每日期望", "骑乘速度下限", "骑乘速度上限",
}

// nativeCatalogSort 描述一种排序字段：取哪一组数值、按哪个 facet 限定范围。
type nativeCatalogSort struct {
	Kind  string
	Key   string
	Facet string
}

func nativeCatalogSortSpec(name string) *nativeCatalogSort {
	switch name {
	case "工种评分下限":
		return &nativeCatalogSort{Kind: "labor", Key: "min", Facet: "家园工种"}
	case "工种评分上限":
		return &nativeCatalogSort{Kind: "labor", Key: "max", Facet: "家园工种"}
	case "牧场每日期望":
		return &nativeCatalogSort{Kind: "ranch", Key: "expected", Facet: "牧场产物"}
	case "骑乘速度下限":
		return &nativeCatalogSort{Kind: "mount", Key: "min", Facet: "骑乘类型"}
	case "骑乘速度上限":
		return &nativeCatalogSort{Kind: "mount", Key: "max", Facet: "骑乘类型"}
	}
	return nil
}

// nativeCatalogMeasureText 给没有 wrap 布局的筛选按钮估个宽度：中文按字号、西文按 0.55 字号。
func nativeCatalogMeasureText(text string, size float32) float32 {
	var w float32
	for _, r := range text {
		if r > 0x2E80 {
			w += size
		} else {
			w += size * 0.55
		}
	}
	return w
}

// ---- 状态初始化与持久化 ----

func defaultCatalogLayout() []nativeCatalogFacet {
	out := make([]nativeCatalogFacet, 0, len(nativeCatalogFacetOrder))
	for _, name := range nativeCatalogFacetOrder {
		out = append(out, nativeCatalogFacet{Name: name, Visible: true})
	}
	return out
}

func catalogLayoutPath() string {
	root := configRoot()
	if root == "" {
		return ""
	}
	return filepath.Join(root, "catalog-layout.json")
}

func loadCatalogLayout() []nativeCatalogFacet {
	fallback := defaultCatalogLayout()
	path := catalogLayoutPath()
	if path == "" {
		return fallback
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return fallback
	}
	var saved []nativeCatalogFacet
	if err := json.Unmarshal(raw, &saved); err != nil || len(saved) == 0 {
		return fallback
	}
	// 只认已知 facet，补上文件里缺的项，顺序按文件走。
	known := map[string]nativeCatalogFacet{}
	for _, facet := range fallback {
		known[facet.Name] = facet
	}
	out := make([]nativeCatalogFacet, 0, len(fallback))
	seen := map[string]bool{}
	for _, facet := range saved {
		def, ok := known[facet.Name]
		if !ok || seen[facet.Name] {
			continue
		}
		seen[facet.Name] = true
		def.Visible = facet.Visible
		out = append(out, def)
	}
	for _, facet := range fallback {
		if !seen[facet.Name] {
			out = append(out, facet)
		}
	}
	return out
}

func saveCatalogLayout(layout []nativeCatalogFacet) {
	path := catalogLayoutPath()
	if path == "" {
		return
	}
	raw, err := json.MarshalIndent(layout, "", "  ")
	if err != nil {
		return
	}
	_ = os.WriteFile(path, raw, 0o644)
}

func (a *nativeApp) catalogInit() {
	state := &a.catalogState
	if state.selection == nil {
		state.selection = map[string]map[string]bool{}
	}
	if state.allOf == nil {
		state.allOf = map[string]bool{}
	}
	if state.layout == nil {
		state.layout = loadCatalogLayout()
	}
	if state.scope == "" {
		state.scope = "全部"
	}
	if !nativeContains(nativeCatalogStrengthModes, state.strength) {
		state.strength = catalogDefaultStrength
	}
	if state.sortKey == "" {
		state.sortKey = "图鉴编号"
	}
	if state.sortScope == "" {
		state.sortScope = "自动"
	}
}

// ---- 数据与筛选 ----

func (a *nativeApp) catalogAllItems() []nativeCatalogItem {
	if a.catalog == nil {
		return nil
	}
	return a.catalog.Items
}

// catalogSearchText 对齐旧版：名称、编号、No.编号、种族、家园工种。
func catalogSearchText(item *nativeCatalogItem) string {
	return catalogSearchTextForField(item, "")
}

func catalogSearchTextForField(item *nativeCatalogItem, field string) string {
	var parts []string
	switch field {
	case "name":
		parts = append(parts, item.Name)
		parts = append(parts, item.Facets["种族"]...)
	case "number":
		parts = append(parts, item.ID, item.Number, "No."+item.Number)
	case "labor":
		parts = append(parts, item.Facets["家园工种"]...)
	default:
		parts = []string{item.Name, item.ID, item.Number, "No." + item.Number}
		parts = append(parts, item.Facets["种族"]...)
		parts = append(parts, item.Facets["家园工种"]...)
	}
	return strings.ToLower(strings.Join(parts, " "))
}

func catalogTerms(query string) []string {
	return strings.Fields(strings.ToLower(query))
}

// catalogMatches 判断一只奇波是否命中搜索词和全部 facet 条件；exclude 用于算选项计数。
func catalogMatches(item *nativeCatalogItem, terms []string, selection map[string]map[string]bool, allOf map[string]bool, exclude string) bool {
	return catalogMatchesField(item, terms, selection, allOf, exclude, "")
}

func catalogMatchesField(item *nativeCatalogItem, terms []string, selection map[string]map[string]bool, allOf map[string]bool, exclude, field string) bool {
	if len(terms) > 0 {
		text := catalogSearchTextForField(item, field)
		for _, term := range terms {
			if !strings.Contains(text, term) {
				return false
			}
		}
	}
	for name, values := range selection {
		if name == exclude || len(values) == 0 {
			continue
		}
		facets := item.Facets[name]
		hit := 0
		for value := range values {
			for _, facet := range facets {
				if facet == value {
					hit++
					break
				}
			}
		}
		if allOf[name] {
			if hit < len(values) {
				return false
			}
		} else if hit == 0 {
			return false
		}
	}
	return true
}

// catalogStatus 读奇波存档里的图鉴状态：3 已开、0 未开、4 未知，没有记录按未开算。
func (a *nativeApp) catalogStatus() (map[string]string, bool) {
	status := map[string]string{}
	if a.pets == nil || len(a.pets.PetCatalog) == 0 {
		return status, false
	}
	for _, record := range a.pets.PetCatalog {
		id := strconv.Itoa(record.PetID)
		if id == "0" {
			continue
		}
		switch record.Status {
		case 3:
			status[id] = "unlocked"
		case 4:
			status[id] = "unknown"
		default:
			status[id] = "locked"
		}
	}
	return status, true
}

func (a *nativeApp) catalogScopeCounts() (all, unlocked, locked int, available bool) {
	items := a.catalogAllItems()
	status, available := a.catalogStatus()
	all = len(items)
	if !available {
		return all, 0, 0, false
	}
	unknown := 0
	for i := range items {
		switch status[items[i].ID] {
		case "unlocked":
			unlocked++
		case "unknown":
			unknown++
		}
	}
	if all-unlocked-unknown > 0 {
		locked = all - unlocked - unknown
	}
	return all, unlocked, locked, true
}

func (a *nativeApp) catalogScopeRows() []nativeCatalogItem {
	items := a.catalogAllItems()
	status, available := a.catalogStatus()
	if !available || a.catalogState.scope == "全部" {
		return items
	}
	out := make([]nativeCatalogItem, 0, len(items))
	for i := range items {
		state := status[items[i].ID]
		if a.catalogState.scope == "已开" && state == "unlocked" {
			out = append(out, items[i])
			continue
		}
		if a.catalogState.scope == "未开" && (state == "locked" || state == "") {
			out = append(out, items[i])
		}
	}
	return out
}

func catalogNumberKey(item *nativeCatalogItem) (int, string) {
	var n int
	fmt.Sscanf(item.Number, "%d", &n)
	return n, item.Number
}

// catalogNumber 保留旧签名给星结补漏等页面用。
func catalogNumber(item nativeCatalogItem) int {
	n, _ := catalogNumberKey(&item)
	return n
}

func (a *nativeApp) catalogStrengthRank(item *nativeCatalogItem) int {
	if a.catalogState.strength == catalogDefaultStrength {
		return 2
	}
	rating := a.ratings[item.ID]
	if len(rating) == 0 {
		return 2
	}
	tier := func(mode string) int {
		switch rating[mode].Tier {
		case "T0":
			return 0
		case "T1":
			return 1
		}
		return 2
	}
	switch a.catalogState.strength {
	case "协战优先":
		return tier("coop")
	case "奇波对决优先":
		return tier("duel")
	}
	best := tier("coop")
	if duel := tier("duel"); duel < best {
		best = duel
	}
	return best
}

// catalogScore 取一只奇波在某个排序口径下的数值；第二个返回值表示有没有值。
func (a *nativeApp) catalogScore(item *nativeCatalogItem) (float64, bool) {
	spec := nativeCatalogSortSpec(a.catalogState.sortKey)
	if spec == nil {
		return 0, false
	}
	scope := strings.TrimSpace(a.catalogState.sortScope)
	explicitScope := scope != "" && scope != "自动"
	facetSelected := a.catalogState.selection[spec.Facet]
	inScope := func(name string) bool {
		if explicitScope {
			return scope == name
		}
		if len(facetSelected) > 0 {
			return facetSelected[name]
		}
		return true
	}
	switch spec.Kind {
	case "mount":
		if item.Mount == nil {
			return 0, false
		}
		if (explicitScope || len(facetSelected) > 0) && !slices.ContainsFunc(item.Facets[spec.Facet], inScope) {
			return 0, false
		}
		if spec.Key == "max" {
			return item.Mount.Max, true
		}
		return item.Mount.Min, true
	case "labor":
		best, has := 0.0, false
		for _, labor := range item.Labor {
			if !inScope(labor.Name) {
				continue
			}
			minVal, maxVal := a.adjustedLaborRange(labor.Min, labor.Max)
			value := minVal
			if spec.Key == "max" {
				value = maxVal
			}
			if !has || value > best {
				best, has = value, true
			}
		}
		return best, has
	case "ranch":
		best, has := 0.0, false
		for _, ranch := range item.Ranch {
			if !inScope(ranch.Name) {
				continue
			}
			if !has || ranch.ExpectedPerDay > best {
				best, has = ranch.ExpectedPerDay, true
			}
		}
		return best, has
	}
	return 0, false
}

// catalogVisibleItems 是结果列表的唯一数据源：范围 → 搜索与筛选项 → 排序。
func (a *nativeApp) catalogVisibleItems() []nativeCatalogItem {
	rows := append([]nativeCatalogItem(nil), a.catalogScopeRows()...)
	terms := catalogTerms(a.catalogState.query)
	out := make([]nativeCatalogItem, 0, len(rows))
	for i := range rows {
		if catalogMatchesField(&rows[i], terms, a.catalogState.selection, a.catalogState.allOf, "", a.catalogState.queryField) {
			out = append(out, rows[i])
		}
	}
	direction := 1.0
	if a.catalogState.descending {
		direction = -1
	}
	spec := nativeCatalogSortSpec(a.catalogState.sortKey)
	sort.SliceStable(out, func(i, j int) bool {
		left, right := &out[i], &out[j]
		if a, b := a.catalogStrengthRank(left), a.catalogStrengthRank(right); a != b {
			return a < b
		}
		ln, ls := catalogNumberKey(left)
		rn, rs := catalogNumberKey(right)
		numberLess := func() bool {
			if ln != rn {
				return ln < rn
			}
			if ls != rs {
				return ls < rs
			}
			return left.ID < right.ID
		}
		// 旧版口径：没有选排序字段时按编号（响应升降序）；选了就先比数值，数值相同才用编号兜底。
		if spec == nil {
			if direction < 0 {
				ln, ls := catalogNumberKey(left)
				rn, rs := catalogNumberKey(right)
				if ln != rn {
					return ln > rn
				}
				if ls != rs {
					return ls > rs
				}
				return left.ID > right.ID
			}
			return numberLess()
		}
		lv, lhas := a.catalogScore(left)
		rv, rhas := a.catalogScore(right)
		if lhas != rhas {
			return lhas
		}
		if lhas && lv != rv {
			if direction > 0 {
				return lv < rv
			}
			return lv > rv
		}
		return numberLess()
	})
	return out
}

var laborRangePairPattern = regexp.MustCompile(`(\d+)\s*[–\-~]\s*(\d+)`)

func (a *nativeApp) currentPlayerLevel() int {
	if a.pets != nil && a.pets.PlayerLV > 0 {
		return a.pets.PlayerLV
	}
	if a.inventory != nil && a.inventory.PlayerLV > 0 {
		return a.inventory.PlayerLV
	}
	return 0
}

// laborScoreWorldBonus 返回星识等级解锁的世界难度对应的工种评分区间加成（game.json WORLD_LEVEL_LABOR_LIMIT_INCREASE）。
func laborScoreWorldBonus(playerLV int) (minBonus, maxBonus int) {
	switch {
	case playerLV >= 60:
		return 15, 18
	case playerLV >= 50:
		return 6, 8
	case playerLV >= 25:
		return 2, 3
	default:
		return 0, 0
	}
}

func (a *nativeApp) adjustedLaborRange(minScore, maxScore float64) (float64, float64) {
	minBonus, maxBonus := laborScoreWorldBonus(a.currentPlayerLevel())
	if minBonus == 0 && maxBonus == 0 {
		return minScore, maxScore
	}
	return min(100, minScore+float64(minBonus)), min(100, maxScore+float64(maxBonus))
}

func (a *nativeApp) adjustedLaborRangeText(raw string) string {
	minBonus, maxBonus := laborScoreWorldBonus(a.currentPlayerLevel())
	if minBonus == 0 && maxBonus == 0 {
		return raw
	}
	return laborRangePairPattern.ReplaceAllStringFunc(raw, func(token string) string {
		parts := laborRangePairPattern.FindStringSubmatch(token)
		if len(parts) != 3 {
			return token
		}
		lo, errLo := strconv.Atoi(parts[1])
		hi, errHi := strconv.Atoi(parts[2])
		if errLo != nil || errHi != nil {
			return token
		}
		return fmt.Sprintf("%d–%d", min(100, lo+minBonus), min(100, hi+maxBonus))
	})
}

func (a *nativeApp) laborRangeTooltip(baseRange string) string {
	lv := a.currentPlayerLevel()
	minB, maxB := laborScoreWorldBonus(lv)
	if minB == 0 && maxB == 0 {
		return ""
	}
	return fmt.Sprintf("基础 %s · 已按星识 Lv.%d 适配世界加成（下限 +%d / 上限 +%d）", baseRange, lv, minB, maxB)
}

// ---- 页面 ----
