package app

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
)

const (
	seedKeeperModID         = "kogyoku.seedkeeper"
	seedKeeperLivePollEvery = 2 * time.Second
)

// seedKeeperRuntime 对应 kogyoku.seedkeeper 写入的 runtime.json (schema >= 2)。
// 托管模组在游戏内每 0.5 秒读取一次种子仓、背包种子和在种田地，这里直接作为
// 「烹饪 → 种子」的实时覆盖层，省去高频全量 petbridge 同步。
type seedKeeperRuntime struct {
	Schema         int        `json:"schema"`
	Mode           string     `json:"mode"`
	Warehouse      int        `json:"warehouse"`
	MaxSlots       int        `json:"max_slots"`
	Rewards        int        `json:"rewards"`
	Mature         int        `json:"mature"`
	WarehouseItems [][4]int   `json:"warehouse_items"` // [item_id, num, crop_id, star]
	BagItems       [][4]int   `json:"bag_items"`       // [item_id, num, crop_id, star]
	Crops          [][3]int64 `json:"crops"`           // [build_id, finish_time, state]
	StarPriority   string     `json:"star_priority"`   // "high" | "low"
	AutoClaim      *bool      `json:"auto_claim"`
	TargetCrops    []string   `json:"target_crops"`
	FallbackCrops  []string   `json:"fallback_crops"`
	Status         string     `json:"status"`
	ModTime        time.Time  `json:"-"`
}

func (r seedKeeperRuntime) autoClaimEnabled() bool {
	return r.AutoClaim == nil || *r.AutoClaim
}

func (r seedKeeperRuntime) lowStarFirst() bool {
	return strings.EqualFold(strings.TrimSpace(r.StarPriority), "low")
}

func seedKeeperRuntimePath(digest string) string {
	if strings.TrimSpace(digest) == "" {
		return ""
	}
	dir, err := petPluginPackageDir(configRoot(), digest)
	if err != nil {
		return ""
	}
	return filepath.Join(dir, "runtime", "state", seedKeeperModID, "runtime.json")
}

func seedKeeperStatusPath(digest string) string {
	if strings.TrimSpace(digest) == "" {
		return ""
	}
	dir, err := petPluginPackageDir(configRoot(), digest)
	if err != nil {
		return ""
	}
	return filepath.Join(dir, "runtime", "status.json")
}

func (a *nativeApp) seedLiveHeaderSignal() *ui.Signal[int] {
	if a.homeState.seedLiveHeaderSig == nil {
		a.homeState.seedLiveHeaderSig = ui.NewSignal(0)
	}
	return a.homeState.seedLiveHeaderSig
}

func (a *nativeApp) seedLiveBagSignal() *ui.Signal[int] {
	if a.homeState.seedLiveBagSig == nil {
		a.homeState.seedLiveBagSig = ui.NewSignal(0)
	}
	return a.homeState.seedLiveBagSig
}

func (a *nativeApp) seedLiveModalSignal() *ui.Signal[int] {
	if a.homeState.seedLiveModalSig == nil {
		a.homeState.seedLiveModalSig = ui.NewSignal(0)
	}
	return a.homeState.seedLiveModalSig
}

func (a *nativeApp) seedLiveSlotSignal(idx int) *ui.Signal[int] {
	if idx < 0 || idx >= seedWarehouseSlots {
		return a.seedLiveHeaderSignal()
	}
	if a.homeState.seedLiveSlotSigs[idx] == nil {
		a.homeState.seedLiveSlotSigs[idx] = ui.NewSignal(0)
	}
	return a.homeState.seedLiveSlotSigs[idx]
}

func bumpIntSignal(sig *ui.Signal[int]) {
	if sig == nil {
		return
	}
	sig.Set(sig.Peek() + 1)
}

func seedBoardFingerprints(board seedBoardData) (headerFP string, bagFP string, slotFPs [seedWarehouseSlots]string) {
	var whTotal float64
	for _, e := range board.warehouse {
		whTotal += e.Count
	}
	var hb strings.Builder
	fmt.Fprintf(&hb, "%t|%t|%d|%v|%d|%v", board.hasSync, board.liveManaged, len(board.warehouse), whTotal, len(board.bag), board.bagTotalCount)
	if board.liveManaged && board.seedKeeper != nil {
		sk := board.seedKeeper
		var minFin, maxFin int64
		for _, c := range sk.Crops {
			if c[1] > 0 {
				if minFin == 0 || c[1] < minFin {
					minFin = c[1]
				}
				if c[1] > maxFin {
					maxFin = c[1]
				}
			}
		}
		fmt.Fprintf(&hb, "|%t|%t|%s|%s|%d|%d|%d",
			sk.lowStarFirst(), sk.autoClaimEnabled(),
			strings.Join(sk.TargetCrops, ","), strings.Join(sk.FallbackCrops, ","),
			len(sk.Crops), minFin, maxFin)
	}
	headerFP = hb.String()

	for i := 0; i < seedWarehouseSlots; i++ {
		if i < len(board.warehouse) {
			e := board.warehouse[i]
			slotFPs[i] = fmt.Sprintf("%s#%d#%v", e.Name, e.Star, e.Count)
		} else {
			slotFPs[i] = "-"
		}
	}

	var bb strings.Builder
	fmt.Fprintf(&bb, "%t|%d|", board.hasSync, len(board.upgrades))
	for _, e := range board.bag {
		fmt.Fprintf(&bb, "%s#%d#%v#%t;", e.Name, e.Star, e.Count, board.isHigherThanWarehouse(e))
	}
	bagFP = bb.String()
	return headerFP, bagFP, slotFPs
}

func (a *nativeApp) recordSeedLiveFingerprints(board seedBoardData) {
	headerFP, bagFP, slotFPs := seedBoardFingerprints(board)
	a.homeState.seedLiveLastHeaderFP = headerFP
	a.homeState.seedLiveLastBagFP = bagFP
	a.homeState.seedLiveLastSlotFPs = slotFPs
	a.homeState.seedLiveFPsInitialized = true
}

// syncSeedLiveSignals 按区块比对内容指纹，只刷新真正发生变化的按钮、槽位或背包区域。
func (a *nativeApp) syncSeedLiveSignals() {
	board := a.buildSeedBoardData()
	headerFP, bagFP, slotFPs := seedBoardFingerprints(board)
	if !a.homeState.seedLiveFPsInitialized {
		a.homeState.seedLiveLastHeaderFP = headerFP
		a.homeState.seedLiveLastBagFP = bagFP
		a.homeState.seedLiveLastSlotFPs = slotFPs
		a.homeState.seedLiveFPsInitialized = true
		return
	}
	anyChanged := false
	if headerFP != a.homeState.seedLiveLastHeaderFP {
		a.homeState.seedLiveLastHeaderFP = headerFP
		bumpIntSignal(a.seedLiveHeaderSignal())
		anyChanged = true
	}
	for i := 0; i < seedWarehouseSlots; i++ {
		if slotFPs[i] != a.homeState.seedLiveLastSlotFPs[i] {
			a.homeState.seedLiveLastSlotFPs[i] = slotFPs[i]
			bumpIntSignal(a.seedLiveSlotSignal(i))
			anyChanged = true
		}
	}
	if bagFP != a.homeState.seedLiveLastBagFP {
		a.homeState.seedLiveLastBagFP = bagFP
		bumpIntSignal(a.seedLiveBagSignal())
		anyChanged = true
	}
	if anyChanged {
		bumpIntSignal(a.seedLiveModalSignal())
	}
}

func isSeedKeeperActiveInRuntime(rt petPluginRuntime) bool {
	if !rt.GameLive {
		return false
	}
	m, ok := rt.Mods[seedKeeperModID]
	return ok && (m.State == "active" || m.State == "running")
}

func readSeedKeeperRuntime(path string) (seedKeeperRuntime, os.FileInfo, bool) {
	if path == "" {
		return seedKeeperRuntime{}, nil, false
	}
	info, err := os.Stat(path)
	if err != nil || info.IsDir() || info.Size() == 0 || info.Size() > 256<<10 {
		return seedKeeperRuntime{}, nil, false
	}
	raw, err := os.ReadFile(path)
	if err != nil || len(raw) == 0 {
		return seedKeeperRuntime{}, nil, false
	}
	var rt seedKeeperRuntime
	if json.Unmarshal(raw, &rt) != nil || rt.Schema < 2 {
		return seedKeeperRuntime{}, nil, false
	}
	rt.ModTime = info.ModTime()
	return rt, info, true
}

// activeSeedKeeperRuntime 在游戏在线且 kogyoku.seedkeeper 处于 active 时返回实时状态；
// 通过文件 stat 缓存解析结果，避免每帧重复读盘。
func (a *nativeApp) activeSeedKeeperRuntime() (seedKeeperRuntime, bool) {
	if a.homeState.seedKeeperLiveOverride != nil {
		return *a.homeState.seedKeeperLiveOverride, true
	}
	digest := strings.TrimSpace(a.settings.PetPluginPackage)
	if digest == "" {
		return seedKeeperRuntime{}, false
	}
	rt := a.pluginRuntimeInfo(digest)
	if !rt.GameLive {
		return seedKeeperRuntime{}, false
	}
	modActive := false
	if m, ok := rt.Mods[seedKeeperModID]; ok {
		modActive = m.State == "active" || m.State == "running"
	}
	if !modActive {
		return seedKeeperRuntime{}, false
	}
	path := seedKeeperRuntimePath(digest)
	if path == "" {
		return seedKeeperRuntime{}, false
	}
	info, err := os.Stat(path)
	if err != nil || info.IsDir() || info.Size() == 0 {
		return seedKeeperRuntime{}, false
	}
	if a.homeState.seedKeeperCacheValid &&
		a.homeState.seedKeeperCachePath == path &&
		a.homeState.seedKeeperCacheSize == info.Size() &&
		a.homeState.seedKeeperCacheMod.Equal(info.ModTime()) {
		return a.homeState.seedKeeperCache, true
	}
	parsed, _, ok := readSeedKeeperRuntime(path)
	if !ok {
		a.homeState.seedKeeperCacheValid = false
		return seedKeeperRuntime{}, false
	}
	a.homeState.seedKeeperCache = parsed
	a.homeState.seedKeeperCachePath = path
	a.homeState.seedKeeperCacheSize = info.Size()
	a.homeState.seedKeeperCacheMod = info.ModTime()
	a.homeState.seedKeeperCacheValid = true
	return parsed, true
}

// syncSeedKeeperLiveWatcher 在用户停留在「烹饪 → 种子」页时以低开销监听
// kogyoku.seedkeeper/runtime.json 与托管启停状态变化；忽略 status.json 心跳本身，仅在真实变化时做差量局部刷新。
func (a *nativeApp) syncSeedKeeperLiveWatcher() {
	if a.win == nil {
		return
	}
	if a.homeState.seedKeeperWatchStop != nil {
		return
	}
	stop := make(chan struct{})
	a.homeState.seedKeeperWatchStop = stop
	go func() {
		ticker := time.NewTicker(seedKeeperLivePollEvery)
		defer ticker.Stop()
		var lastPath string
		var lastSize int64
		var lastMod time.Time
		var lastExists bool
		var lastStatusPath string
		var lastStatusSize int64
		var lastStatusMod time.Time
		var lastStatusExists bool
		var lastStatusLive bool
		var lastActive bool
		var initialized bool
		for {
			select {
			case <-stop:
				return
			case <-ticker.C:
			}
			if a.win == nil {
				return
			}
			if a.page.Peek() != nativePageHome || a.homeState.tab != 2 {
				continue
			}
			digest := strings.TrimSpace(a.settings.PetPluginPackage)
			path := seedKeeperRuntimePath(digest)
			statusPath := seedKeeperStatusPath(digest)
			if path == "" && statusPath == "" {
				continue
			}
			var exists bool
			var size int64
			var mod time.Time
			if path != "" {
				if info, err := os.Stat(path); err == nil && !info.IsDir() {
					exists = true
					size = info.Size()
					mod = info.ModTime()
				}
			}
			var statusExists bool
			var statusSize int64
			var statusMod time.Time
			var statusLive bool
			if statusPath != "" {
				if info, err := os.Stat(statusPath); err == nil && !info.IsDir() {
					statusExists = true
					statusSize = info.Size()
					statusMod = info.ModTime()
					statusLive = time.Since(statusMod) < 10*time.Second
				}
			}
			statusFileChanged := !initialized || statusPath != lastStatusPath || statusExists != lastStatusExists || statusSize != lastStatusSize || !statusMod.Equal(lastStatusMod) || statusLive != lastStatusLive
			active := lastActive
			if statusFileChanged {
				lastStatusPath, lastStatusExists, lastStatusSize, lastStatusMod, lastStatusLive = statusPath, statusExists, statusSize, statusMod, statusLive
				if statusLive {
					active = isSeedKeeperActiveInRuntime(readPetPluginRuntime(digest))
				} else {
					active = false
				}
			}
			runtimeChanged := path != lastPath || exists != lastExists || size != lastSize || !mod.Equal(lastMod)
			activeChanged := active != lastActive
			if !initialized {
				initialized = true
				lastPath, lastExists, lastSize, lastMod = path, exists, size, mod
				lastActive = active
				continue
			}
			if !runtimeChanged && !activeChanged {
				continue
			}
			lastPath, lastExists, lastSize, lastMod = path, exists, size, mod
			lastActive = active
			needResetRuntimeCache := activeChanged
			a.win.Update(func() {
				select {
				case <-stop:
					return
				default:
				}
				if a.page.Peek() == nativePageHome && a.homeState.tab == 2 {
					if needResetRuntimeCache {
						a.pluginRuntimeAt = time.Time{}
					}
					a.syncSeedLiveSignals()
				}
			})
		}
	}()
}

// resolveSeedKeeperRank 严格对齐 kogyoku.seedkeeper/main.lua 的 token_matches / resolve_rank：
// 纯数字 token 按 crop_id 匹配，文字 token 按作物简称匹配，返回 1-based 优先级序号（0 表示未命中）。
func resolveSeedKeeperRank(tokens []string, cropID int, shortName string) int {
	shortLower := strings.ToLower(strings.TrimSpace(shortName))
	for i, raw := range tokens {
		tok := strings.TrimSpace(raw)
		if tok == "" {
			continue
		}
		if n, err := strconv.Atoi(tok); err == nil && n > 0 {
			if cropID > 0 && cropID == n {
				return i + 1
			}
			continue
		}
		if shortLower != "" && strings.ToLower(tok) == shortLower {
			return i + 1
		}
	}
	return 0
}

var seedKeeperFallbackCropNames = map[int]string{
	1:  "金麦",
	2:  "丰盈玉米",
	3:  "脆心红萝",
	4:  "新月薯",
	5:  "狼椒",
	6:  "红茄",
	7:  "糖心包菜",
	8:  "派派",
	9:  "水灵瓜",
	10: "金沙南瓜",
	11: "月麻",
	12: "云棉",
}

func seedKeeperCropNameByID(cropID int) string {
	return seedKeeperFallbackCropNames[cropID]
}

func (a *nativeApp) stopSeedKeeperLiveWatcher() {
	if a.homeState.seedKeeperWatchStop != nil {
		close(a.homeState.seedKeeperWatchStop)
		a.homeState.seedKeeperWatchStop = nil
	}
}

func (a *nativeApp) buildSeedBoardFromSeedKeeper(
	res seedBoardData,
	sk seedKeeperRuntime,
	byName map[string]*cookSeedRow,
	byID map[int]*cookSeedRow,
	byBaseStar map[string]*cookSeedRow,
	invNameByID map[int]string,
) seedBoardData {
	skCopy := sk
	res.hasSync = true
	res.liveManaged = true
	res.seedKeeper = &skCopy

	resolveEntry := func(raw [4]int, slotNo int) (seedSlotEntry, bool) {
		itemID, count, cropID, star := raw[0], raw[1], raw[2], raw[3]
		if itemID <= 0 || count <= 0 {
			return seedSlotEntry{}, false
		}
		var row *cookSeedRow
		var name string
		if r, ok := byID[itemID]; ok && r != nil {
			row = r
			if r.Seed != nil {
				name = r.Seed.Name
			}
		}
		if row == nil {
			if item, ok := a.cookItems[strconv.Itoa(itemID)]; ok && item != nil && strings.TrimSpace(item.Name) != "" {
				name = strings.TrimSpace(item.Name)
				row = byName[name]
			}
		}
		if row == nil {
			if invName := invNameByID[itemID]; invName != "" {
				name = invName
				row = byName[invName]
			}
		}
		if row == nil && cropID > 0 {
			if base := seedKeeperCropNameByID(cropID); base != "" && star > 0 {
				if r, ok := byBaseStar[fmt.Sprintf("%s#%d", base, star)]; ok && r != nil {
					row = r
					if r.Seed != nil {
						name = r.Seed.Name
					}
				}
			}
		}
		if name == "" {
			base := seedKeeperCropNameByID(cropID)
			if base != "" {
				if star > 0 {
					name = seedStarLabel(star) + base + "种子"
				} else {
					name = base + "种子"
				}
			} else {
				name = fmt.Sprintf("种子 #%d", itemID)
			}
		}
		if star <= 0 {
			star = seedInferStar(row, name)
		}
		image := ""
		if row != nil && row.Seed != nil {
			image = row.Seed.Image
		}
		short := seedShortName(name)
		if short == "" && cropID > 0 {
			short = seedKeeperCropNameByID(cropID)
		}
		return seedSlotEntry{
			ItemID: itemID,
			CropID: cropID,
			Name:   name,
			Count:  float64(count),
			Row:    row,
			Star:   star,
			Image:  image,
			Short:  short,
			SlotNo: slotNo,
		}, true
	}

	whSeen := map[int]bool{}
	for _, raw := range sk.WarehouseItems {
		if raw[0] <= 0 || raw[1] <= 0 || whSeen[raw[0]] {
			continue
		}
		whSeen[raw[0]] = true
		entry, ok := resolveEntry(raw, len(res.warehouse)+1)
		if !ok {
			continue
		}
		res.warehouse = append(res.warehouse, entry)
		res.whByName[entry.Name] = entry
		base := seedCropBaseKey(entry.Row, entry.Name)
		if entry.Star > res.maxWhStar[base] {
			res.maxWhStar[base] = entry.Star
		}
	}

	bagSeen := map[int]bool{}
	for _, raw := range sk.BagItems {
		if raw[0] <= 0 || raw[1] <= 0 || bagSeen[raw[0]] {
			continue
		}
		bagSeen[raw[0]] = true
		entry, ok := resolveEntry(raw, 0)
		if !ok {
			continue
		}
		res.bag = append(res.bag, entry)
		res.bagByName[entry.Name] = entry
		res.bagTotalCount += entry.Count
		base := seedCropBaseKey(entry.Row, entry.Name)
		if whStar := res.maxWhStar[base]; whStar > 0 && entry.Star > whStar {
			res.upgrades = append(res.upgrades, seedUpgradeHint{
				Short:   entry.Short,
				BagStar: entry.Star,
				WhStar:  whStar,
				BagName: entry.Name,
			})
		}
	}

	return res
}
