package app

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"kogyokubox/assets"
	"kogyokubox/internal/config"
	"kogyokubox/internal/netproxy"

	"github.com/egoist/mygo"
)

func (a *nativeApp) syncCookPlotsFromInventory() {
	if a.inventoryErr == nil && a.inventory != nil && a.inventory.Farmlands != nil {
		farm := a.inventory.Farmlands
		settingsDirty := false
		if farm.Normal > 0 || farm.Fertile > 0 || farm.FertileTotal > 0 {
			a.plotsFromSave = true
			normal, fertile, _, _ := a.resolveInventoryPlots()
			a.homeState.normal = float64(normal)
			a.homeState.fertile = float64(fertile)
			if normal != a.settings.NormalPlots || fertile != a.settings.FertilePlots {
				a.settings.NormalPlots = normal
				a.settings.FertilePlots = fertile
				a.settings.PlotsSet = true
				settingsDirty = true
			}
		}
		if farm.PreferHighStar != nil {
			val := *farm.PreferHighStar
			a.homeState.seedPreferHighStar = val
			if a.homeState.seedPreferHighStarSig != nil && a.homeState.seedPreferHighStarSig.Peek() != val {
				a.homeState.seedPreferHighStarSig.Set(val)
			}
			if a.settings.SeedPreferHighStar != val {
				a.settings.SeedPreferHighStar = val
				settingsDirty = true
			}
		}
		if settingsDirty {
			_ = (SettingsService{}).Save(a.settings)
		}
	}
	a.syncMarketFromInventory(false)
}

// currentGameMarketDate 按游戏凌晨 04:00 跨日规则返回当前行情日期（YYYY-MM-DD）。
func currentGameMarketDate(now time.Time) string {
	return now.Add(-4 * time.Hour).Format("2006-01-02")
}

func cloneStringSlice(src []string) []string {
	if len(src) == 0 {
		return nil
	}
	out := make([]string, len(src))
	copy(out, src)
	return out
}

func cloneIntMap(src map[string]int) map[string]int {
	if len(src) == 0 {
		return nil
	}
	out := make(map[string]int, len(src))
	for k, v := range src {
		out[k] = v
	}
	return out
}

func stringSlicesEqual(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func floatMapsEqual(a, b map[string]float64) bool {
	if len(a) != len(b) {
		return false
	}
	for k, v := range a {
		if bv, ok := b[k]; !ok || bv != v {
			return false
		}
	}
	return true
}

func hasValidInventoryMarket(m *nativeMarket) bool {
	if m == nil {
		return false
	}
	return len(m.TodayTags) > 0 || len(m.TomorrowTags) > 0 || len(m.ItemPrices) > 0
}

// applyMarketData 统一应用来自游戏插件或在线接口的行情数据。
// forceBoosts 为 false 时，若用户主动点过「清空」则只更新底层元数据而不强行恢复加成；
// 处于「手动倍率」模式时同样不覆盖用户的手动倍率设置。
func (a *nativeApp) applyMarketData(source, date string, todayTags, tomorrowTags []string, defaultMult float64, itemPrices map[string]int, updateNotice, forceBoosts bool) bool {
	if defaultMult <= 0 {
		defaultMult = 1.35
	}
	date = strings.TrimSpace(date)
	todayCopy := cloneStringSlice(todayTags)
	tomorrowCopy := cloneStringSlice(tomorrowTags)

	if date != "" && a.settings.MarketDate != "" && date < a.settings.MarketDate {
		// 日期不倒退保护：即使是 force 同步也不允许旧日期快照覆盖更新的行情设置。
		return false
	}
	if date != "" && a.settings.MarketDate != "" && date > a.settings.MarketDate {
		// 仅在真正跨入更新的游戏日时解除上一次的「清空」锁定，允许自动刷新新一天的行情。
		a.homeState.marketCleared = false
	}

	settingsChanged := false
	if a.settings.MarketDate != date {
		a.settings.MarketDate = date
		settingsChanged = true
	}
	if a.settings.MarketSource != source {
		a.settings.MarketSource = source
		settingsChanged = true
	}
	if !stringSlicesEqual(a.settings.TodayMarketTags, todayCopy) {
		a.settings.TodayMarketTags = todayCopy
		settingsChanged = true
	}
	if !stringSlicesEqual(a.settings.TomorrowTags, tomorrowCopy) {
		a.settings.TomorrowTags = tomorrowCopy
		settingsChanged = true
	}
	a.homeState.marketMult = defaultMult
	if forceBoosts || !a.homeState.marketCleared {
		// 手动倍率与明日模式本身不使用 onlinePrices，只要未被用户清空就同步更新精确售价元数据，
		// 保证切回「今日实价」时立刻拿到最新日期的售价。
		a.homeState.onlinePrices = cloneIntMap(itemPrices)
	}

	applyBoosts := a.homeState.marketMode != 2 && (forceBoosts || !a.homeState.marketCleared)
	activeTags := todayCopy
	activeMult := defaultMult
	if a.homeState.marketMode == 1 {
		activeTags = tomorrowCopy
		activeMult = 1.35
	}
	if applyBoosts {
		boosts := map[string]float64{}
		for _, tag := range activeTags {
			boosts[tag] = activeMult
		}
		if !floatMapsEqual(a.settings.MarketBoosts, boosts) {
			a.settings.MarketBoosts = boosts
			settingsChanged = true
		}
		a.homeState.marketCleared = false
	}

	if updateNotice {
		prefix := "已同步"
		if source == "game" {
			prefix = "已从游戏同步"
		}
		dateSuffix := ""
		if date != "" {
			dateSuffix = " " + date
		}
		exact := len(itemPrices)
		if len(activeTags) == 0 {
			if source == "game" {
				a.homeState.noticeText = fmt.Sprintf("%s%s，当前模式暂无加成标签", prefix, dateSuffix)
			} else {
				a.homeState.noticeText = fmt.Sprintf("已同步%s，但接口没有返回加成标签", dateSuffix)
			}
		} else if exact > 0 && a.homeState.marketMode == 0 {
			a.homeState.noticeText = fmt.Sprintf("%s%s：%s（×%s，精确售价 %d 条）", prefix, dateSuffix, strings.Join(activeTags, "、"), cookMultText(activeMult), exact)
		} else {
			a.homeState.noticeText = fmt.Sprintf("%s%s：%s（×%s）", prefix, dateSuffix, strings.Join(activeTags, "、"), cookMultText(activeMult))
		}
	}

	if settingsChanged || updateNotice {
		a.saveCookSettings()
	}
	return true
}

// syncMarketFromInventory 将游戏快照中采集到的集市行情同步到本地设置与计算状态。
func (a *nativeApp) syncMarketFromInventory(force bool) bool {
	if a.inventoryErr != nil || a.inventory == nil || !hasValidInventoryMarket(a.inventory.Market) {
		return false
	}
	m := a.inventory.Market
	date := strings.TrimSpace(m.Date)
	if date == "" {
		if m.CollectedAt > 0 {
			date = currentGameMarketDate(time.Unix(m.CollectedAt, 0))
		} else {
			date = currentGameMarketDate(time.Now())
		}
	}
	return a.applyMarketData("game", date, m.TodayTags, m.TomorrowTags, m.DefaultMult, m.ItemPrices, force, force)
}

func (a *nativeApp) loadLocalData() {
	// 插件快照还在生效时，本地 JSON 只能补空缺，不能把插件刚采集的数据覆盖回去。
	keepPlugin := a.petPluginSnapshot
	keepPets, keepPetsErr := a.pets, a.petsErr
	keepInventory, keepInventoryErr := a.inventory, a.inventoryErr
	a.petPluginSnapshot = false
	a.settings, _ = (SettingsService{}).Load()
	netproxy.SetGitHubMirror(a.settings.GitHubMirrorMode, a.settings.GitHubMirrorCustom)
	if mirrorsPath, err := config.AppDataFile("mirrors.json"); err == nil {
		netproxy.LoadCachedMirrors(mirrorsPath)
	}
	if a.mirrorCustomSig != nil {
		a.mirrorCustomSig.Set(a.settings.GitHubMirrorCustom)
	}
	if a.cloudSyncURLSig != nil {
		a.cloudSyncURLSig.Set(a.settings.CloudSyncEndpoint)
	}
	if a.cloudSyncPassphraseSig != nil {
		a.cloudSyncPassphraseSig.Set(a.settings.CloudSyncPassphrase)
	}
	a.cloudSyncCachedUID = ""
	a.cloudSyncUIDLoaded = false
	// 只要存在上次成功采集的插件快照，即使插件暂时停用或已卸载也优先保留，避免调试重装或退回更旧的本地 JSON 时丢数据。
	// 将快照读取与内置静态核心表并发执行，把静态表解压耗时藏进快照反序列化时间内。
	var pluginCache *petPluginSnapshot
	var pluginCacheAt time.Time
	var cacheDone chan struct{}
	if !keepPlugin {
		cacheDone = make(chan struct{})
		go func() {
			defer close(cacheDone)
			if snapshot, savedAt, ok := readPetPluginCache(); ok {
				pluginCache, pluginCacheAt = snapshot, savedAt
			}
		}()
	}
	core := loadStaticCoreData()
	if cacheDone != nil {
		<-cacheDone
	}
	if page, ok := parseNativePageKey(a.settings.LastPage); ok {
		a.page.Set(page)
	}
	if a.settings.CraftView == "list" {
		a.craft.mode = 1
	}
	if a.settings.StorageView == "list" {
		a.storage.mode = 1
	}
	if a.settings.StorageSort == "count" {
		a.storage.sortMode = 1
	}
	if len(a.settings.HeroPortraitAlt) > 0 {
		alt := make(map[string]bool, len(a.settings.HeroPortraitAlt))
		for k, v := range a.settings.HeroPortraitAlt {
			if v {
				alt[k] = true
			}
		}
		a.heroesState.portraitAlt = alt
	} else {
		a.heroesState.portraitAlt = nil
	}
	if a.heroesState.backdropSig != nil {
		a.heroesState.backdropSig.Set(a.heroBackdropKey())
	}
	if keepPlugin && keepInventory != nil {
		a.inventory, a.inventoryErr = keepInventory, keepInventoryErr
	} else if pluginCache != nil && pluginCache.Inventory != nil {
		a.inventory, a.inventoryErr = pluginCache.Inventory, nil
	} else {
		a.inventory, a.inventoryErr = nil, nil
	}
	a.syncCookPlotsFromInventory()
	a.syncRareKiboBaselines(time.Now())
	a.crafting, a.craftingErr = core.crafting, core.craftingErr
	a.forging, a.forgingErr = core.forging, core.forgingErr
	a.attachForgeCraftItems()
	a.catalog, a.catalogErr = core.catalog, core.catalogErr
	a.homestead, a.homesteadErr = core.homestead, core.homesteadErr
	a.buildCookIndexes()
	a.ratings = core.ratings
	a.teams = core.teams
	a.evolutions = core.evolutions
	a.guides = core.guides
	a.outputRates = core.outputRates
	a.petSourcePath = ""
	a.petSourceUpdated = ""
	if keepPlugin && keepPets != nil {
		a.pets, a.petsErr = keepPets, keepPetsErr
	} else if pluginCache != nil && pluginCache.Pets != nil {
		a.pets, a.petsErr = pluginCache.Pets, nil
		if pluginCacheAt.IsZero() {
			a.petPluginCachedAt = "上次同步"
			a.petPluginSavedAt = time.Time{}
		} else {
			a.petPluginCachedAt = pluginCacheAt.Format("01-02 15:04")
			a.petPluginSavedAt = pluginCacheAt
		}
	} else {
		a.pets, a.petsErr = nil, nil
	}
	a.petPluginSnapshot = keepPlugin || pluginCache != nil
	a.buildCraftLookups()
	a.buildStorageRows()
	a.buildStorageGroups()
	a.applyPetsOptions()
	a.invalidateDesktopWidget()
}

// applyThemeSetting 把设置里的主题偏好交给框架；auto 跟随系统，
// light/dark 由 mygo.Theme 覆盖，窗口和原生调色板下一帧一起切换。
func (a *nativeApp) applyThemeSetting() {
	switch a.settings.Theme {
	case "light":
		mygo.Theme.SetSource(mygo.ThemeLight)
	case "dark":
		mygo.Theme.SetSource(mygo.ThemeDark)
	default:
		mygo.Theme.SetSource(mygo.ThemeSystem)
	}
}

// applyPetsOptions 读回仓库选项；只有用户真的保存过才覆盖详情卡的默认状态，
// 否则沿用界面原来的默认展开。实时开关同理，保存过才恢复。
func (a *nativeApp) applyPetsOptions() {
	a.releaseConfig = loadReleaseConfig()
	if path := petsOptionsPath(); path != "" {
		if _, err := os.Stat(path); err == nil {
			a.petsState.sections = copyBoolMap(a.releaseConfig.DetailSections)
			a.petsState.detailOpen = !a.releaseConfig.DetailCollapsed
			a.petsState.live = a.releaseConfig.LiveSync
			a.livePulseStart = time.Now()
		}
	}
	a.recomputeRelease()
}

func (a *nativeApp) buildStorageRows() {
	a.storageRows = nil
	a.stock = map[string]float64{}
	if a.inventory == nil {
		return
	}
	for _, item := range a.inventory.Items {
		if item.Count > 0 {
			a.addStorageRow(item, false)
		}
	}
	for _, item := range a.inventory.SeedWarehouse {
		if item.Count > 0 {
			a.addStorageRow(item, true)
		}
	}
	a.sortStorageRows()
}

func (a *nativeApp) sortStorageRows() {
	if a.storage.sortMode == 1 {
		sort.SliceStable(a.storageRows, func(i, j int) bool {
			if a.storageRows[i].Count != a.storageRows[j].Count {
				return a.storageRows[i].Count > a.storageRows[j].Count
			}
			return a.storageRows[i].Item.Name < a.storageRows[j].Item.Name
		})
		return
	}
	sort.SliceStable(a.storageRows, func(i, j int) bool {
		li, lj := a.storageRows[i].Item, a.storageRows[j].Item
		if li.ItemType != lj.ItemType {
			return li.ItemType < lj.ItemType
		}
		if li.Rarity != lj.Rarity {
			return li.Rarity > lj.Rarity
		}
		if li.ID != lj.ID {
			return li.ID < lj.ID
		}
		return li.Name < lj.Name
	})
}

func (a *nativeApp) addStorageRow(item nativeInventoryItem, fromSeed bool) {
	row := nativeStorageRow{Item: item, FromSeed: fromSeed, Count: item.Count}
	row.Group = a.storageGroupOf(item, fromSeed)
	row.Usage = a.storageUsageOf(item, row.Group, fromSeed)
	a.storageRows = append(a.storageRows, row)
	a.stock[item.Name] += item.Count
}

func (a *nativeApp) buildCraftLookups() {
	a.craftByName = map[string]*nativeCraftItem{}
	a.craftMaterialUses = map[string]int{}
	if a.crafting != nil {
		byID := make(map[string]*nativeCraftItem, len(a.crafting.Items))
		for i := range a.crafting.Items {
			item := &a.crafting.Items[i]
			byID[item.ID] = item
			a.craftByName[item.Name] = item
			for _, material := range item.Materials {
				a.craftMaterialUses[material.Name]++
			}
			for _, material := range item.MaterialOptions {
				a.craftMaterialUses[material.Name]++
			}
		}
		// 锻造页按副本池展示，但仓库里点到某件锻造装备时仍应能跳到它所属的主副本配方。
		for _, fi := range a.forgeItemByID {
			if fi == nil || a.craftByName[fi.Name] != nil {
				continue
			}
			if poolItem := byID[forgePoolCraftID(fi.PrimaryPoolID)]; poolItem != nil {
				a.craftByName[fi.Name] = poolItem
			}
		}
	}
}

func (a *nativeApp) buildStorageGroups() {
	a.storageGroups = map[string]float64{}
	for _, row := range a.storageRows {
		a.storageGroups[row.Group] += row.Count
	}
}

func (a *nativeApp) storageGroupOf(item nativeInventoryItem, fromSeed bool) string {
	// 1. 种子（含种子仓与背包种子）
	if fromSeed || item.ItemType == 310 {
		return "种子"
	}

	recipe := a.craftByName[item.Name]

	// 2. 料理半成品（磨坊粉/酱/泥）
	if item.ItemType == 317 || (recipe != nil && recipe.Category == "料理半成品") {
		return "料理半成品"
	}

	// 3. 矿产（原矿、石材及挖矿伴生的细碎的星结之辉）
	if item.ItemType == 301 || item.ItemType == 303 || item.ItemType == 312 ||
		(recipe != nil && (recipe.Category == "矿石" || recipe.Category == "星结卡材料")) {
		return "矿产"
	}

	// 4. 木材与皮革（软硬木、纤维、木炭、木板、兽皮、皮革与布）
	switch item.Name {
	case "破损的兽皮", "完整的兽皮", "软木板", "硬木板", "木炭", "软木", "硬木", "纤维":
		return "木材与皮革"
	}
	if item.ItemType == 313 || (recipe != nil && recipe.Category == "皮革和布") {
		return "木材与皮革"
	}

	// 5. 冶炼半成品（砖与锭）
	if item.ItemType == 350 || item.ItemType == 351 || item.ItemType == 353 ||
		(recipe != nil && recipe.Category == "工业半成品") {
		return "冶炼半成品"
	}

	// 6. 奇波产物（奇波掉落素材及牧场/投食点产出）
	switch item.Name {
	case "新鲜的兽肉", "新鲜的禽肉", "新鲜的蛋", "醇厚的奶", "蜜汁":
		return "奇波产物"
	}
	if item.ItemType == 302 || item.ItemType == 357 {
		return "奇波产物"
	}

	// 7. 初级农产品（作物、果蔬、花草、鱼类及盐/糖等基础料理原料）
	switch item.ItemType {
	case 305, 306, 307, 308, 309, 314, 320, 330, 355, 358, 360:
		return "初级农产品"
	}
	if recipe != nil && recipe.Category == "料理材料" {
		return "初级农产品"
	}

	// 8. 任务道具（背包任务页签、450000 段任务道具 ID 与已知任务道具）
	if item.BagType == 5 || item.ItemType == 499 || (item.ID >= 450000 && item.ID < 460000) {
		return "任务道具"
	}
	switch item.Name {
	case "夏露露村祭祀武器", "夏露露村仪式篝火", "世界树圣楔", "家园扩建许可", "地底的宝物":
		return "任务道具"
	}

	// 9. 药剂
	if item.ItemType == 701 {
		return "药剂"
	}

	// 10. 收藏品（对齐游戏道具 subType=31：礼包、水滴、礼物、工艺品、星结卡、图腾罗盘等）
	if strings.Contains(item.Name, "星结卡") {
		return "收藏品"
	}
	switch item.Name {
	case "黏黏球弹", "玻璃镜片", "「孢子快跑解毒瓶」":
		return "收藏品"
	}
	switch item.ItemType {
	case 5, 6, 7, 100, 110, 112, 181, 315, 356, 410, 420, 421, 501, 502:
		return "收藏品"
	}

	// 11. 养成材料（对齐游戏道具 subType=32：经验果、性格果、回响、星赐、星脉结晶、灵粹、突破材料等）
	switch item.ItemType {
	case 10, 311, 321, 322, 400, 401, 402, 403, 404, 411, 424, 430, 431, 440, 441,
		503, 520, 591, 592, 593, 600, 601, 602, 603, 604, 605, 606, 607, 980, 1100:
		return "养成材料"
	}

	return "其他"
}

func (a *nativeApp) storageUsageOf(item nativeInventoryItem, group string, fromSeed bool) string {
	if recipe := a.craftByName[item.Name]; recipe != nil {
		facility := "家园设施"
		if len(recipe.Facilities) > 0 {
			facility = recipe.Facilities[0]
		}
		head := ""
		if len(recipe.Materials) > 0 || len(recipe.MaterialOptions) > 0 {
			head = fmt.Sprintf("在%s加工产出", facility)
		} else {
			head = fmt.Sprintf("在%s产出（无配方）", facility)
		}
		if count := a.craftMaterialUses[item.Name]; count > 0 {
			return fmt.Sprintf("%s，也是 %d 条配方的材料", head, count)
		}
		return head
	}
	if a.craftMaterialUses[item.Name] > 0 {
		return fmt.Sprintf("加工原料 · 用于 %d 条配方", a.craftMaterialUses[item.Name])
	}
	if fromSeed {
		return "种子 · 拿去家园田里播种"
	}
	switch group {
	case "初级农产品":
		return "初级农产品"
	case "料理半成品":
		return "料理半成品"
	case "奇波产物":
		return "奇波产物"
	case "矿产":
		return "矿产原料"
	case "冶炼半成品":
		return "冶炼半成品"
	case "木材与皮革":
		return "木材与皮革"
	case "收藏品":
		return "收藏品道具"
	case "养成材料":
		return "养成材料"
	case "药剂":
		return "药剂消耗品"
	case "任务道具":
		return "任务道具"
	}
	return "—"
}

func (a *nativeApp) craftInfo(item *nativeCraftItem) nativeCraftInfo {
	if len(item.Materials) == 0 && len(item.MaterialOptions) > 0 {
		// 任选其一配方：可做轮数为各结构选项可转化轮数之和。
		rounds := float64(0)
		for _, option := range item.MaterialOptions {
			if option.Quantity > 0 {
				rounds += float64(int(a.stock[option.Name] / option.Quantity))
			}
		}
		return nativeCraftInfo{Rounds: rounds, HasInfo: true}
	}
	if len(item.Materials) == 0 {
		return nativeCraftInfo{}
	}
	rounds := float64(-1)
	for _, material := range item.Materials {
		have := a.stock[material.Name]
		need := material.Quantity
		if need <= 0 {
			continue
		}
		n := float64(int(have / need))
		if rounds < 0 || n < rounds {
			rounds = n
		}
	}
	if rounds < 0 {
		rounds = 0
	}
	return nativeCraftInfo{Rounds: rounds, HasInfo: true}
}

func nativeTierMatches(tier string, filter string) bool {
	if filter == "" || filter == "全部" || filter == "all" {
		return true
	}
	return strings.HasPrefix(tier, filter)
}

func nativeMaskPath(path string) string {
	if path == "" {
		return ""
	}
	lower := strings.ToLower(path)
	marker := `\state\home.inventory\`
	index := strings.Index(lower, marker)
	if index < 0 {
		return path
	}
	tail := path[index+len(marker):]
	parts := strings.FieldsFunc(tail, func(r rune) bool { return r == '\\' || r == '/' })
	if len(parts) > 1 && !strings.EqualFold(parts[0], "data.json") {
		parts[0] = "账号目录"
		return path[:index+len(marker)] + strings.Join(parts, `\`)
	}
	return path
}

func nativeItemIconPath(icon string) string {
	if icon == "" {
		return ""
	}
	base := filepath.Base(strings.ReplaceAll(icon, "\\", "/"))
	for _, ext := range []string{".webp", ".png"} {
		candidate := "data/icons/" + strings.TrimSuffix(base, filepath.Ext(base)) + ext
		if assets.Exists(candidate) {
			return candidate
		}
	}
	return ""
}

func nativeCatalogArtPath(item nativeCatalogItem) string {
	if item.ID != "" {
		for _, ext := range []string{".webp", ".png"} {
			candidate := "data/art/" + item.ID + ext
			if assets.Exists(candidate) {
				return candidate
			}
		}
	}
	return ""
}

func nativeCatalogPixelArtPath(item nativeCatalogItem) string {
	if item.ID != "" {
		for _, ext := range []string{".webp", ".png"} {
			candidate := "data/art-pixel/" + item.ID + ext
			if assets.Exists(candidate) {
				return candidate
			}
		}
	}
	return ""
}

// nativePetPixelFrames returns the eight 100ms frames the legacy page played
// for a pet, trying the pet's colour skin first and falling back to the base
// colour when that skin has no frames.
func nativePetPixelFrames(id, color int) []string {
	stems := []string{}
	if color > 0 {
		stems = append(stems, fmt.Sprintf("%d_s%d", id, color))
	}
	stems = append(stems, fmt.Sprint(id))
	for _, stem := range stems {
		var frames []string
		for i := 1; i <= 8; i++ {
			name := stem
			if i > 1 {
				name = fmt.Sprintf("%s_v%d", stem, i)
			}
			for _, ext := range []string{".webp", ".png"} {
				path := "data/art-pixel/" + name + ext
				if assets.Exists(path) {
					frames = append(frames, path)
					break
				}
			}
		}
		if len(frames) > 0 {
			return frames
		}
	}
	return nil
}

func nativeDataImagePath(raw string) string {
	if raw == "" {
		return ""
	}
	// Existing data tables use /data/ paths. Also accept old web/ paths.
	raw = strings.TrimPrefix(raw, "web/")
	raw = strings.TrimPrefix(raw, "/")
	if assets.Exists(raw) {
		return raw
	}
	return nativeItemIconPath(raw)
}
