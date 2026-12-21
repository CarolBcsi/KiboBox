package app

import (
	"container/heap"
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const (
	seedFarmHouseBuildID = 20171 // 耕作小屋
	seedNormalPlotBuild  = 20161 // 旱田
	seedFertilePlotBuild = 20331 // 良田
	seedCapPlant         = 1001  // 播种位
	seedCapWater         = 1002  // 浇水位
	seedCapHarvest       = 1003  // 收获位
)

type seedFarmPetStat struct {
	Name        string
	Role        string // "耕作" / "浇水"
	Grade       int
	TimeReduct  float64 // 0~1（评分减时，浇水用）
	PioneerPct  float64 // 0~1（先锋天赋减时）
	SeedRecycle float64 // 0~1（播种省种率）
	SeedHarvest float64 // 0~1（收获获种率，仅供参考不回补仓库）
}

type seedFarmBuffs struct {
	Source          string
	Pets            []seedFarmPetStat
	PlantPioneer    float64 // 0~1
	WaterTimeReduct float64 // 0~1
	WaterPioneer    float64 // 0~1
	SeedRecycle     float64 // 0~1（播种省种率）
	SeedHarvest     float64 // 0~1（收获获种率：未满仓或同星可堆叠回仓库）
	TechReduct      float64 // 0~1（农具科技）
	FarmSpeedPct    float64 // 额外成熟提速 %
	GrowFactor      float64 // 综合成长时间系数
}

type seedSlotForecast struct {
	Name           string
	Short          string
	Star           int
	SlotNo         int
	Phase          string // 托管模式下标记 "目标" / "兜底"；非托管为空
	WarehouseCount float64
	BagCount       float64
	InitialCount   float64
	PlantedCount   int
	GrowMin        float64
	OnlyFertile    bool
	DepletedSec    float64
	HasPlanted     bool
}

type seedWarehouseForecast struct {
	Now                  time.Time
	NormalPlots          int
	FertilePlots         int
	TotalFertilePlots    int // 已摆放的良田总数（含果树占用）
	TreePlots            int // 果树实际占用的田地总数（因子果树 4 块，常规果树 1 块）
	ActiveCrops          int
	LiveCrops            bool // true 表示在种田地剩余时间来自种子仓托管实时上报
	PreferHighStar       bool
	ManagedLive          bool // true 表示按种子仓托管规则（仓库+背包目标→兜底）实时预测
	LowStarFirst         bool
	AutoClaim            bool
	HasTargetSeeds       bool
	HasFallbackSeeds     bool
	TargetDepletedSec    float64 // 托管模式下全部目标种子耗尽（切入兜底）的相对秒数
	TargetWithHarvestSec float64 // 计入收获回流后目标种子预计耗尽秒数
	Buffs                seedFarmBuffs
	TotalPlants          int
	FirstIdleSec         float64 // 第一块田无种可播（开始空地）的相对秒数
	FirstIdleField       string  // "旱田" / "良田"
	AllIdleSec           float64 // 全部田地彻底停摆的相对秒数
	SafeIdleSec          float64 // 不计播种省种时的保底开始空地秒数
	WithHarvestIdleSec   float64 // 计入收获获种回补的参考秒数
	HasWarehouse         bool
	HasPlots             bool
	Slots                []seedSlotForecast
}

type seedPlotEvent struct {
	freeAt    float64
	isFertile bool
}

type seedPlotHeap []seedPlotEvent

func (h seedPlotHeap) Len() int { return len(h) }
func (h seedPlotHeap) Less(i, j int) bool {
	if h[i].freeAt != h[j].freeAt {
		return h[i].freeAt < h[j].freeAt
	}
	// 同一时刻优先处理旱田（更受限），确保不低估旱田断档
	return !h[i].isFertile && h[j].isFertile
}
func (h seedPlotHeap) Swap(i, j int)       { h[i], h[j] = h[j], h[i] }
func (h *seedPlotHeap) Push(x any)         { *h = append(*h, x.(seedPlotEvent)) }
func (h *seedPlotHeap) Pop() any           { old := *h; n := len(old); it := old[n-1]; *h = old[:n-1]; return it }

func (a *nativeApp) lookupLaborBasisPoints(grade int, field string) float64 {
	if grade <= 0 {
		return 0
	}
	if a.pets != nil {
		if byField, ok := a.pets.LaborEfficiency[strconv.Itoa(grade)]; ok {
			if raw, ok := byField[field]; ok && raw >= 0 && raw < 10000 {
				return float64(raw) / 10000
			}
		}
	}
	if a.outputRates != nil {
		if values, ok := a.outputRates.BasisPointsByScore[field]; ok && grade <= len(values) {
			raw := values[grade-1]
			if raw >= 0 && raw < 10000 {
				return float64(raw) / 10000
			}
		}
	}
	return 0
}

func (a *nativeApp) isFarmHousePet(pet nativePet) bool {
	if pet.WorkBuildID == seedFarmHouseBuildID {
		return true
	}
	if a.pets != nil && pet.WorkBuildID > 0 {
		bname := a.pets.BuildNames[strconv.FormatInt(pet.WorkBuildID, 10)]
		if strings.Contains(bname, "耕作") || strings.Contains(bname, "农田") {
			return true
		}
	}
	return false
}

// resolveSeedFarmBuffs 自动从耕作小屋在岗奇波提取种田/浇水评分与先锋天赋；
// 若未同步奇波或耕作小屋无人值守，则平滑回退到手动设置参数。
func (a *nativeApp) resolveSeedFarmBuffs() seedFarmBuffs {
	buffs := seedFarmBuffs{
		Source:       "手动设置参数",
		FarmSpeedPct: math.Max(0, a.settings.FarmSpeedPct),
	}
	if a.settings.TechTool1 {
		buffs.TechReduct += 0.05
	}
	if a.settings.TechTool2 {
		buffs.TechReduct += 0.05
	}

	var plantPets, waterPets, harvestPets []seedFarmPetStat
	if a.pets != nil {
		for _, pet := range a.pets.Pets {
			if !a.isFarmHousePet(pet) {
				continue
			}
			var plantGrade, waterGrade int
			for _, lb := range pet.Labor {
				switch lb.LaborID {
				case 5:
					if lb.LaborGrade > plantGrade {
						plantGrade = lb.LaborGrade
					}
				case 6:
					if lb.LaborGrade > waterGrade {
						waterGrade = lb.LaborGrade
					}
				}
			}
			var plantPioneer, waterPioneer float64
			for _, tid := range pet.TalentIDs {
				talent, ok := a.pets.HomeTalents[strconv.FormatInt(tid, 10)]
				if !ok || talent.Level <= 0 {
					continue
				}
				eff := parseGuideTalentEffect(talent.Desc)
				if eff == nil || eff.Kind != "time" {
					continue
				}
				family := int(tid / 10000)
				switch family {
				case 1001: // 种植先锋
					plantPioneer = math.Max(plantPioneer, eff.Percent/100)
				case 1002: // 浇水先锋
					waterPioneer = math.Max(waterPioneer, eff.Percent/100)
				}
			}
			name := strings.TrimSpace(pet.Name)
			if name == "" {
				name = fmt.Sprintf("奇波#%d", pet.PetID)
			}
			// 优先按游戏内精确岗位 capacity_id 分工：1001=播种、1002=浇水、1003=收获；
			// 若旧数据无 capacity_id 则按工种 laborId 兜底。
			switch pet.CapacityID {
			case seedCapPlant:
				if plantGrade > 0 {
					plantPets = append(plantPets, seedFarmPetStat{
						Name:        name,
						Role:        "播种",
						Grade:       plantGrade,
						PioneerPct:  plantPioneer,
						SeedRecycle: a.lookupLaborBasisPoints(plantGrade, "SeedRecycle"),
					})
				}
			case seedCapWater:
				if waterGrade > 0 {
					waterPets = append(waterPets, seedFarmPetStat{
						Name:       name,
						Role:       "浇水",
						Grade:      waterGrade,
						TimeReduct: a.lookupLaborBasisPoints(waterGrade, "WaterTimeReduct"),
						PioneerPct: waterPioneer,
					})
				}
			case seedCapHarvest:
				if plantGrade > 0 {
					harvestPets = append(harvestPets, seedFarmPetStat{
						Name:        name,
						Role:        "收获",
						Grade:       plantGrade,
						SeedHarvest: a.lookupLaborBasisPoints(plantGrade, "SeedHarvest"),
					})
				}
			default:
				if plantGrade > 0 {
					stat := seedFarmPetStat{
						Name:        name,
						Role:        "耕作",
						Grade:       plantGrade,
						PioneerPct:  plantPioneer,
						SeedRecycle: a.lookupLaborBasisPoints(plantGrade, "SeedRecycle"),
						SeedHarvest: a.lookupLaborBasisPoints(plantGrade, "SeedHarvest"),
					}
					plantPets = append(plantPets, stat)
					harvestPets = append(harvestPets, stat)
				}
				if waterGrade > 0 {
					waterPets = append(waterPets, seedFarmPetStat{
						Name:       name,
						Role:       "浇水",
						Grade:      waterGrade,
						TimeReduct: a.lookupLaborBasisPoints(waterGrade, "WaterTimeReduct"),
						PioneerPct: waterPioneer,
					})
				}
			}
		}
	}

	if len(plantPets) > 0 || len(waterPets) > 0 || len(harvestPets) > 0 {
		buffs.Source = "耕作小屋在岗奇波"
		buffs.Pets = append(buffs.Pets, plantPets...)
		buffs.Pets = append(buffs.Pets, waterPets...)
		for _, hp := range harvestPets {
			if hp.Role == "收获" {
				buffs.Pets = append(buffs.Pets, hp)
			}
		}
		if len(plantPets) > 0 {
			var sumPioneer, sumRecycle float64
			for _, p := range plantPets {
				sumPioneer += p.PioneerPct
				sumRecycle += p.SeedRecycle
			}
			buffs.PlantPioneer = sumPioneer / float64(len(plantPets))
			buffs.SeedRecycle = math.Min(0.8, sumRecycle/float64(len(plantPets)))
		}
		if len(harvestPets) > 0 {
			var sumHarvest float64
			for _, p := range harvestPets {
				sumHarvest += p.SeedHarvest
			}
			buffs.SeedHarvest = math.Min(0.8, sumHarvest/float64(len(harvestPets)))
		}
		if len(waterPets) > 0 {
			var sumReduct, sumPioneer float64
			for _, p := range waterPets {
				sumReduct += p.TimeReduct
				sumPioneer += p.PioneerPct
			}
			buffs.WaterTimeReduct = sumReduct / float64(len(waterPets))
			buffs.WaterPioneer = sumPioneer / float64(len(waterPets))
		}
		waterFactor := math.Max(0.25, 1-buffs.WaterTimeReduct-buffs.WaterPioneer)
		plantFactor := math.Max(0.4, 1-buffs.PlantPioneer)
		techFactor := math.Max(0.5, 1-buffs.TechReduct)
		farmDiv := 1 + buffs.FarmSpeedPct/100
		buffs.GrowFactor = math.Max(0.2, (waterFactor*plantFactor*techFactor)/farmDiv)
		return buffs
	}

	// 回退到设置页的手动参数
	buffs.PlantPioneer = math.Max(0, a.settings.PlantPioneerPct/100)
	buffs.WaterPioneer = math.Max(0, a.settings.WaterPioneerPct/100)
	buffs.SeedRecycle = math.Min(0.8, math.Max(0, a.settings.SeedSavePct/100))
	buffs.GrowFactor = a.growTimeFactor()
	return buffs
}

func seedTreeFootprint(tr nativeFruitTree) int {
	if tr.PlotCount > 0 {
		return tr.PlotCount
	}
	// 旧快照无 plot_count 时按名称兜底：因子果树为 2×2（4 块），常规果树 1 块。
	if strings.Contains(tr.Name, "因子") {
		return 4
	}
	return 1
}

// resolveInventoryPlots 统一计算可用于播种的旱田/良田数、已摆放总良田数与果树总占地数。
// 兼容新版插件（已输出 fertile_total / tree_plots 且 fertile 已扣果树副格）与旧版快照。
func (a *nativeApp) resolveInventoryPlots() (normalPlots, fertilePlots, totalFertile, treePlots int) {
	normalPlots = a.settings.NormalPlots
	fertilePlots = a.settings.FertilePlots
	fromSyncFarmlands := false
	hasNewFormat := false
	if a.inventory != nil && a.inventory.Farmlands != nil {
		farm := a.inventory.Farmlands
		if farm.Normal > 0 || farm.Fertile > 0 || farm.FertileTotal > 0 {
			normalPlots = farm.Normal
			fertilePlots = farm.Fertile
			fromSyncFarmlands = true
			if farm.FertileTotal > 0 {
				hasNewFormat = true
				totalFertile = farm.FertileTotal
				treePlots = farm.TreePlots
			}
		}
	}
	if normalPlots < 0 {
		normalPlots = 0
	}
	if fertilePlots < 0 {
		fertilePlots = 0
	}
	if hasNewFormat {
		return normalPlots, fertilePlots, totalFertile, treePlots
	}

	treeOccupiedFertile, treeExtraFertile, treePrimaryFertile := 0, 0, 0
	treeOccupiedNormal, treeExtraNormal := 0, 0
	if a.inventory != nil {
		for _, tr := range a.inventory.Trees {
			fp := seedTreeFootprint(tr)
			isFertile := tr.BuildID == seedFertilePlotBuild || tr.BuildID == 0
			if !isFertile && a.pets != nil && tr.BuildID > 0 {
				if strings.Contains(a.pets.BuildNames[strconv.FormatInt(tr.BuildID, 10)], "良田") {
					isFertile = true
				}
			}
			if isFertile {
				treePrimaryFertile++
				treeOccupiedFertile += fp
				if fp > 1 {
					treeExtraFertile += fp - 1
				}
			} else {
				treeOccupiedNormal += fp
				if fp > 1 {
					treeExtraNormal += fp - 1
				}
			}
		}
	}
	totalFertile = fertilePlots
	if fromSyncFarmlands {
		totalFertile = fertilePlots + treePrimaryFertile
		fertilePlots -= treeExtraFertile
		normalPlots -= treeExtraNormal
	} else {
		fertilePlots -= treeOccupiedFertile
		normalPlots -= treeOccupiedNormal
	}
	if fertilePlots < 0 {
		fertilePlots = 0
	}
	if normalPlots < 0 {
		normalPlots = 0
	}
	treePlots = treeOccupiedFertile + treeOccupiedNormal
	return normalPlots, fertilePlots, totalFertile, treePlots
}

func (a *nativeApp) buildSeedWarehouseForecast(board seedBoardData, preferHighStar bool, now time.Time) seedWarehouseForecast {
	buffs := a.resolveSeedFarmBuffs()
	normalPlots, fertilePlots, totalFertile, treePlots := a.resolveInventoryPlots()

	// 提取当前田地里正在生长的作物剩余成熟秒数；开启种子仓托管且上报了实时田地时优先使用。
	var normalRem, fertileRem []float64
	activeCrops := 0
	liveCrops := false
	nowUnix := now.Unix()
	if board.liveManaged && board.seedKeeper != nil && len(board.seedKeeper.Crops) > 0 {
		liveCrops = true
		for _, c := range board.seedKeeper.Crops {
			activeCrops++
			rem := float64(c[1] - nowUnix)
			if rem < 0 || c[2] == 4 {
				rem = 0
			}
			if c[0] == seedFertilePlotBuild {
				fertileRem = append(fertileRem, rem)
			} else {
				normalRem = append(normalRem, rem)
			}
		}
	} else if a.inventory != nil {
		for _, crop := range a.inventory.Crops {
			activeCrops++
			rem := float64(crop.StateFinishTime - nowUnix)
			if rem < 0 || fruitTreeReady(crop, nowUnix) {
				rem = 0
			}
			isFertile := crop.BuildID == seedFertilePlotBuild
			if !isFertile && a.pets != nil && crop.BuildID > 0 {
				if strings.Contains(a.pets.BuildNames[strconv.FormatInt(crop.BuildID, 10)], "良田") {
					isFertile = true
				}
			}
			if isFertile {
				fertileRem = append(fertileRem, rem)
			} else {
				normalRem = append(normalRem, rem)
			}
		}
	}
	sort.Float64s(normalRem)
	sort.Float64s(fertileRem)

	if board.liveManaged && board.seedKeeper != nil {
		fc := simulateSeedKeeperForecast(board, *board.seedKeeper, normalPlots, fertilePlots, normalRem, fertileRem, activeCrops, buffs, now)
		fc.LiveCrops = liveCrops
		fc.TotalFertilePlots = totalFertile
		fc.TreePlots = treePlots
		return fc
	}

	fc := simulateSeedWarehouse(board.warehouse, normalPlots, fertilePlots, normalRem, fertileRem, activeCrops, buffs, preferHighStar, now)
	fc.TotalFertilePlots = totalFertile
	fc.TreePlots = treePlots
	return fc
}

func simulateSeedWarehouse(
	warehouse []seedSlotEntry,
	normalPlots, fertilePlots int,
	normalRem, fertileRem []float64,
	activeCrops int,
	buffs seedFarmBuffs,
	preferHighStar bool,
	now time.Time,
) seedWarehouseForecast {
	out := seedWarehouseForecast{
		Now:            now,
		NormalPlots:    normalPlots,
		FertilePlots:   fertilePlots,
		ActiveCrops:    activeCrops,
		PreferHighStar: preferHighStar,
		Buffs:          buffs,
		HasWarehouse:   len(warehouse) > 0,
		HasPlots:       normalPlots+fertilePlots > 0,
	}
	if !out.HasPlots {
		return out
	}

	runSim := func(seedRecycle float64) (firstIdle float64, firstField string, allIdle float64, totalPlants int, slots []seedSlotForecast) {
		type simSlot struct {
			idx          int
			star         int
			slotNo       int
			onlyFertile  bool
			growSec      float64
			remainSeeds  float64
			plantedCount int
			depletedSec  float64
			hasPlanted   bool
		}
		simSlots := make([]simSlot, 0, len(warehouse))
		slots = make([]seedSlotForecast, 0, len(warehouse))
		for i, entry := range warehouse {
			baseMin := 60.0
			if entry.Row != nil && entry.Row.Seed != nil && entry.Row.Seed.GrowMinutes > 0 {
				baseMin = entry.Row.Seed.GrowMinutes
			}
			effMin := baseMin * buffs.GrowFactor
			if effMin < 1 {
				effMin = 1
			}
			onlyF := seedOnlyFertile(entry.Row)
			simSlots = append(simSlots, simSlot{
				idx:         i,
				star:        entry.Star,
				slotNo:      entry.SlotNo,
				onlyFertile: onlyF,
				growSec:     effMin * 60,
				remainSeeds: entry.Count,
			})
			slots = append(slots, seedSlotForecast{
				Name:         entry.Name,
				Short:        entry.Short,
				Star:         entry.Star,
				SlotNo:       entry.SlotNo,
				InitialCount: entry.Count,
				GrowMin:      effMin,
				OnlyFertile:  onlyF,
			})
		}

		// 构建取种优先顺序索引
		order := make([]int, len(simSlots))
		for i := range simSlots {
			order[i] = i
		}
		if preferHighStar {
			sort.SliceStable(order, func(i, j int) bool {
				a, b := simSlots[order[i]], simSlots[order[j]]
				if a.star != b.star {
					return a.star > b.star
				}
				return a.slotNo < b.slotNo
			})
		} else {
			sort.SliceStable(order, func(i, j int) bool {
				return simSlots[order[i]].slotNo < simSlots[order[j]].slotNo
			})
		}

		// 初始化田地空闲时间最小堆
		h := &seedPlotHeap{}
		heap.Init(h)
		for i := 0; i < normalPlots; i++ {
			t := 0.0
			if i < len(normalRem) {
				t = normalRem[i]
			}
			heap.Push(h, seedPlotEvent{freeAt: t, isFertile: false})
		}
		for i := 0; i < fertilePlots; i++ {
			t := 0.0
			if i < len(fertileRem) {
				t = fertileRem[i]
			}
			heap.Push(h, seedPlotEvent{freeAt: t, isFertile: true})
		}

		costPerPlant := math.Max(0.2, 1-seedRecycle)
		hasFirstIdle := false
		const maxSteps = 500000
		for steps := 0; h.Len() > 0 && steps < maxSteps; steps++ {
			ev := heap.Pop(h).(seedPlotEvent)
			picked := -1
			for _, idx := range order {
				sl := &simSlots[idx]
				if sl.remainSeeds < 1-1e-6 {
					continue
				}
				if sl.onlyFertile && !ev.isFertile {
					continue
				}
				picked = idx
				break
			}
			if picked < 0 {
				if !hasFirstIdle {
					hasFirstIdle = true
					firstIdle = ev.freeAt
					if ev.isFertile {
						firstField = "良田"
					} else {
						firstField = "旱田"
					}
				}
				if ev.freeAt > allIdle {
					allIdle = ev.freeAt
				}
				continue
			}
			sl := &simSlots[picked]
			sl.remainSeeds -= costPerPlant
			sl.plantedCount++
			sl.hasPlanted = true
			sl.depletedSec = ev.freeAt
			totalPlants++
			heap.Push(h, seedPlotEvent{freeAt: ev.freeAt + sl.growSec, isFertile: ev.isFertile})
		}

		orderedSlots := make([]seedSlotForecast, 0, len(order))
		for _, idx := range order {
			sl := simSlots[idx]
			sf := slots[idx]
			sf.PlantedCount = sl.plantedCount
			sf.DepletedSec = sl.depletedSec
			sf.HasPlanted = sl.hasPlanted
			orderedSlots = append(orderedSlots, sf)
		}
		return firstIdle, firstField, allIdle, totalPlants, orderedSlots
	}

	out.FirstIdleSec, out.FirstIdleField, out.AllIdleSec, out.TotalPlants, out.Slots = runSim(buffs.SeedRecycle)
	if buffs.SeedRecycle > 0.001 {
		out.SafeIdleSec, _, _, _, _ = runSim(0)
	} else {
		out.SafeIdleSec = out.FirstIdleSec
	}
	if buffs.SeedHarvest > 0.001 {
		// 未满仓或收获同星级种子可堆叠回仓库时的乐观参考（折算播种省种 + 收获回补）
		combined := math.Min(0.8, buffs.SeedRecycle+buffs.SeedHarvest)
		out.WithHarvestIdleSec, _, _, _, _ = runSim(combined)
	} else {
		out.WithHarvestIdleSec = out.FirstIdleSec
	}
	return out
}

// simulateSeedKeeperForecast 按 kogyoku.seedkeeper 的真实托管规则分两阶段模拟消耗：
// 1) 目标阶段：合并仓库 + 背包中命中 target_crops 的全部种子，按 star_priority + 作物顺序消耗；
// 2) 兜底阶段：全部目标种子耗尽后自动解锁背包/仓库中命中 fallback_crops 的种子继续播种。
func simulateSeedKeeperForecast(
	board seedBoardData,
	sk seedKeeperRuntime,
	normalPlots, fertilePlots int,
	normalRem, fertileRem []float64,
	activeCrops int,
	buffs seedFarmBuffs,
	now time.Time,
) seedWarehouseForecast {
	lowFirst := sk.lowStarFirst()
	out := seedWarehouseForecast{
		Now:            now,
		NormalPlots:    normalPlots,
		FertilePlots:   fertilePlots,
		ActiveCrops:    activeCrops,
		PreferHighStar: !lowFirst,
		ManagedLive:    true,
		LowStarFirst:   lowFirst,
		AutoClaim:      sk.autoClaimEnabled(),
		Buffs:          buffs,
		HasPlots:       normalPlots+fertilePlots > 0,
	}

	type pooledSeed struct {
		key     string
		itemID  int
		cropID  int
		name    string
		short   string
		star    int
		row     *cookSeedRow
		whCount float64
		bagCnt  float64
		rank    int
		phase   string // "目标" | "兜底"
	}
	pool := map[string]*pooledSeed{}
	orderKeys := make([]string, 0, len(board.warehouse)+len(board.bag))
	addPool := func(e seedSlotEntry, fromWh bool) {
		if e.Count <= 0 {
			return
		}
		k := e.Name
		if e.ItemID > 0 {
			k = fmt.Sprintf("id:%d", e.ItemID)
		}
		p, ok := pool[k]
		if !ok {
			p = &pooledSeed{
				key:    k,
				itemID: e.ItemID,
				cropID: e.CropID,
				name:   e.Name,
				short:  e.Short,
				star:   e.Star,
				row:    e.Row,
			}
			pool[k] = p
			orderKeys = append(orderKeys, k)
		}
		if p.row == nil && e.Row != nil {
			p.row = e.Row
		}
		if p.cropID <= 0 && e.CropID > 0 {
			p.cropID = e.CropID
		}
		if fromWh {
			p.whCount += e.Count
		} else {
			p.bagCnt += e.Count
		}
	}
	for _, e := range board.warehouse {
		addPool(e, true)
	}
	for _, e := range board.bag {
		addPool(e, false)
	}

	var targetList, fallbackList []*pooledSeed
	for _, k := range orderKeys {
		p := pool[k]
		if r := resolveSeedKeeperRank(sk.TargetCrops, p.cropID, p.short); r > 0 {
			p.rank = r
			p.phase = "目标"
			targetList = append(targetList, p)
			continue
		}
		if r := resolveSeedKeeperRank(sk.FallbackCrops, p.cropID, p.short); r > 0 {
			p.rank = r
			p.phase = "兜底"
			fallbackList = append(fallbackList, p)
		}
	}
	sortPhase := func(list []*pooledSeed) {
		sort.SliceStable(list, func(i, j int) bool {
			a, b := list[i], list[j]
			if a.star != b.star {
				if a.star <= 0 || b.star <= 0 {
					return a.star > b.star
				}
				if lowFirst {
					return a.star < b.star
				}
				return a.star > b.star
			}
			if a.rank != b.rank {
				return a.rank < b.rank
			}
			if a.itemID != b.itemID {
				return a.itemID < b.itemID
			}
			return a.name < b.name
		})
	}
	sortPhase(targetList)
	sortPhase(fallbackList)

	out.HasTargetSeeds = len(targetList) > 0
	out.HasFallbackSeeds = len(fallbackList) > 0
	out.HasWarehouse = out.HasTargetSeeds || out.HasFallbackSeeds
	if !out.HasPlots || !out.HasWarehouse {
		return out
	}

	allPooled := make([]*pooledSeed, 0, len(targetList)+len(fallbackList))
	allPooled = append(allPooled, targetList...)
	allPooled = append(allPooled, fallbackList...)
	targetEnd := len(targetList)

	runSim := func(seedRecycle float64) (firstIdle float64, firstField string, targetDepleted float64, allIdle float64, totalPlants int, slots []seedSlotForecast) {
		type simSlot struct {
			onlyFertile  bool
			growSec      float64
			remainSeeds  float64
			plantedCount int
			depletedSec  float64
			hasPlanted   bool
		}
		simSlots := make([]simSlot, 0, len(allPooled))
		slots = make([]seedSlotForecast, 0, len(allPooled))
		for i, p := range allPooled {
			baseMin := 60.0
			if p.row != nil && p.row.Seed != nil && p.row.Seed.GrowMinutes > 0 {
				baseMin = p.row.Seed.GrowMinutes
			}
			effMin := baseMin * buffs.GrowFactor
			if effMin < 1 {
				effMin = 1
			}
			onlyF := seedOnlyFertile(p.row)
			totalCnt := p.whCount + p.bagCnt
			simSlots = append(simSlots, simSlot{
				onlyFertile: onlyF,
				growSec:     effMin * 60,
				remainSeeds: totalCnt,
			})
			slots = append(slots, seedSlotForecast{
				Name:           p.name,
				Short:          p.short,
				Star:           p.star,
				SlotNo:         i + 1,
				Phase:          p.phase,
				WarehouseCount: p.whCount,
				BagCount:       p.bagCnt,
				InitialCount:   totalCnt,
				GrowMin:        effMin,
				OnlyFertile:    onlyF,
			})
		}

		h := &seedPlotHeap{}
		heap.Init(h)
		for i := 0; i < normalPlots; i++ {
			t := 0.0
			if i < len(normalRem) {
				t = normalRem[i]
			}
			heap.Push(h, seedPlotEvent{freeAt: t, isFertile: false})
		}
		for i := 0; i < fertilePlots; i++ {
			t := 0.0
			if i < len(fertileRem) {
				t = fertileRem[i]
			}
			heap.Push(h, seedPlotEvent{freeAt: t, isFertile: true})
		}

		hasRemainingTarget := func() bool {
			for i := 0; i < targetEnd; i++ {
				if simSlots[i].remainSeeds >= 1-1e-6 {
					return true
				}
			}
			return false
		}

		costPerPlant := math.Max(0.2, 1-seedRecycle)
		fallbackUnlocked := targetEnd == 0
		var parked []seedPlotEvent
		hasFirstIdle := false
		const maxSteps = 500000

		for steps := 0; h.Len() > 0 && steps < maxSteps; steps++ {
			ev := heap.Pop(h).(seedPlotEvent)
			if !fallbackUnlocked && !hasRemainingTarget() {
				fallbackUnlocked = true
				for _, p := range parked {
					wake := p.freeAt
					if wake < targetDepleted {
						wake = targetDepleted
					}
					heap.Push(h, seedPlotEvent{freeAt: wake, isFertile: p.isFertile})
				}
				parked = parked[:0]
			}

			lo, hi := 0, targetEnd
			if fallbackUnlocked {
				lo, hi = targetEnd, len(simSlots)
			}
			picked := -1
			for idx := lo; idx < hi; idx++ {
				sl := &simSlots[idx]
				if sl.remainSeeds < 1-1e-6 {
					continue
				}
				if sl.onlyFertile && !ev.isFertile {
					continue
				}
				picked = idx
				break
			}
			if picked < 0 {
				if !hasFirstIdle {
					hasFirstIdle = true
					firstIdle = ev.freeAt
					if ev.isFertile {
						firstField = "良田"
					} else {
						firstField = "旱田"
					}
				}
				if !fallbackUnlocked && len(fallbackList) > 0 {
					// 目标阶段尚未结束（如仅剩良田专属目标种子），旱田先待机，等目标耗尽切入兜底后唤醒。
					parked = append(parked, ev)
					continue
				}
				if ev.freeAt > allIdle {
					allIdle = ev.freeAt
				}
				continue
			}

			sl := &simSlots[picked]
			sl.remainSeeds -= costPerPlant
			sl.plantedCount++
			sl.hasPlanted = true
			sl.depletedSec = ev.freeAt
			totalPlants++
			if picked < targetEnd {
				targetDepleted = ev.freeAt
			}
			heap.Push(h, seedPlotEvent{freeAt: ev.freeAt + sl.growSec, isFertile: ev.isFertile})

			if !fallbackUnlocked && !hasRemainingTarget() {
				fallbackUnlocked = true
				for _, p := range parked {
					wake := p.freeAt
					if wake < ev.freeAt {
						wake = ev.freeAt
					}
					heap.Push(h, seedPlotEvent{freeAt: wake, isFertile: p.isFertile})
				}
				parked = parked[:0]
			}
		}
		// 若目标种子因田地类型不适配（如全为良田专属但无良田）导致无法播完，则兜底不会触发。
		for _, p := range parked {
			if p.freeAt > allIdle {
				allIdle = p.freeAt
			}
		}

		for i := range slots {
			slots[i].PlantedCount = simSlots[i].plantedCount
			slots[i].DepletedSec = simSlots[i].depletedSec
			slots[i].HasPlanted = simSlots[i].hasPlanted
		}
		return firstIdle, firstField, targetDepleted, allIdle, totalPlants, slots
	}

	out.FirstIdleSec, out.FirstIdleField, out.TargetDepletedSec, out.AllIdleSec, out.TotalPlants, out.Slots = runSim(buffs.SeedRecycle)
	if buffs.SeedRecycle > 0.001 {
		out.SafeIdleSec, _, _, _, _, _ = runSim(0)
	} else {
		out.SafeIdleSec = out.FirstIdleSec
	}
	if buffs.SeedHarvest > 0.001 {
		combined := math.Min(0.8, buffs.SeedRecycle+buffs.SeedHarvest)
		_, _, out.TargetWithHarvestSec, out.WithHarvestIdleSec, _, _ = runSim(combined)
	} else {
		out.WithHarvestIdleSec = out.AllIdleSec
		out.TargetWithHarvestSec = out.TargetDepletedSec
	}
	return out
}

func formatSeedDurationShort(sec float64) string {
	if sec <= 0 {
		return "0m"
	}
	totalMin := int(math.Round(sec / 60))
	if totalMin < 1 {
		return "<1m"
	}
	d := totalMin / (24 * 60)
	h := (totalMin % (24 * 60)) / 60
	m := totalMin % 60
	if d > 0 {
		return fmt.Sprintf("%dd %dh", d, h)
	}
	if h > 0 {
		return fmt.Sprintf("%dh %02dm", h, m)
	}
	return fmt.Sprintf("%dm", m)
}

func formatSeedClockTime(now time.Time, offsetSec float64) string {
	target := now.Add(time.Duration(math.Round(offsetSec)) * time.Second)
	ny, nm, nd := now.Date()
	ty, tm, td := target.Date()
	if ny == ty && nm == tm && nd == td {
		return target.Format("15:04")
	}
	tomorrow := now.AddDate(0, 0, 1)
	if tomorrow.Year() == ty && tomorrow.Month() == tm && tomorrow.Day() == td {
		return "明日 " + target.Format("15:04")
	}
	return target.Format("01-02 15:04")
}

func (a *nativeApp) seedForecastOpenSignal() *ui.Signal[bool] {
	if a.homeState.seedForecastOpen == nil {
		a.homeState.seedForecastOpen = ui.NewSignal(false)
	}
	return a.homeState.seedForecastOpen
}

func (a *nativeApp) openSeedForecastModal(anchor ui.Element, fc seedWarehouseForecast) {
	a.ensureSeedSignals()
	w, h := float32(460), float32(480)
	if a.win != nil {
		ww, wh := a.win.ContentSize()
		if ww > 0 {
			w = min32(w, max32(float32(ww)-48, 340))
		}
		if wh > 0 {
			h = min32(h, max32(float32(wh)-64, 320))
		}
	}
	snap := fc
	a.homeState.seedForecastSnap = &snap
	a.prepareDialogGrow(&a.homeState.seedForecastGrow, anchor, w, h)
	a.seedForecastOpenSignal().Set(true)
}

func (a *nativeApp) seedForecastHeaderControls(board seedBoardData) {
	ui.Dynamic(func() {
		preferHigh := a.homeState.seedPreferHighStarSig.Get()
		fc := a.buildSeedWarehouseForecast(board, preferHigh, time.Now())

		ui.Row().Style(s.Align(s.Center), s.Gap(8), s.Wrap(true)).Children(func() {
			if fc.ManagedLive {
				ruleLabel := "托管 · 高星优先"
				if fc.LowStarFirst {
					ruleLabel = "托管 · 低星优先"
				}
				green := s.Hex("#1f7a4c")
				motionButton().Key("seed-managed-rule-jump").Label("前往种子仓托管设置").Style(
					s.Padding(4, 10), s.Radius(999), s.Cursor(s.CursorPointer),
					s.Background(mixColor(green, a.pal.paper, 0.10)),
					s.BorderWidth(1), s.BorderColor(mixColor(green, a.pal.line, 0.30)),
					s.Hover(s.Background(mixColor(green, a.pal.paper, 0.18)), s.BorderColor(mixColor(green, a.pal.line, 0.48))),
				).OnClick(func() {
					a.openPluginModWorkbench(seedKeeperModID)
				}).Children(func() {
					ui.Row().Style(s.Align(s.Center), s.Gap(4)).Children(func() {
						ui.Text(ruleLabel).Style(s.FontSize(11.5), s.FontWeight(s.Bold), s.TextColor(green), s.NoWrap(true))
						ui.Text("›").Style(s.FontSize(13), s.FontWeight(s.Bold), s.TextColor(green), s.Margin(0, 0, 1, 0), s.NoWrap(true))
					})
				})
			} else {
				// 「优先播种高星」紧凑开关（还原游戏右下角选项）
				checkBg := a.pal.paper
				checkBorder := a.pal.line
				checkText := a.pal.muted
				if preferHigh {
					checkBg = a.pal.accentSoft
					checkBorder = mixColor(a.pal.accent, a.pal.line, 0.4)
					checkText = a.pal.accent
				}
				motionButton().Key("seed-prefer-high-star").Style(
					s.Padding(4, 10), s.Radius(999), s.Gap(5), s.Align(s.Center),
					s.Background(checkBg), s.BorderWidth(1), s.BorderColor(checkBorder),
				).OnClick(func() {
					next := !a.homeState.seedPreferHighStar
					a.homeState.seedPreferHighStar = next
					a.homeState.seedPreferHighStarSig.Set(next)
					a.settings.SeedPreferHighStar = next
					_ = (SettingsService{}).Save(a.settings)
				}).Children(func() {
					ui.Row().Style(s.Align(s.Center), s.Gap(5)).Children(func() {
						boxBg := s.RGBA(0, 0, 0, 0)
						boxBorder := a.pal.muted
						if preferHigh {
							boxBg = a.pal.accent
							boxBorder = a.pal.accent
						}
						ui.Box().Style(
							s.Width(13), s.Height(13), s.Radius(4),
							s.Align(s.Center), s.Justify(s.Center),
							s.Background(boxBg), s.BorderWidth(1.5), s.BorderColor(boxBorder),
						).Children(func() {
							if preferHigh {
								ui.Icon(iconCheck).Style(s.Width(9), s.Height(9), s.TextColor(a.pal.paper))
							}
						})
						ui.Text("优先高星").Style(s.FontSize(11.5), s.FontWeight(s.Bold), s.TextColor(checkText), s.NoWrap(true))
					})
				})
			}

			// 断档预测胶囊（点击展开完整奇波天赋与槽位明细弹窗）
			if !fc.HasPlots {
				return
			}
			var pillText string
			pillBg := mixColor(a.pal.ink, a.pal.paper, 0.06)
			pillBorder := a.pal.line
			pillTextColor := a.pal.ink
			if fc.ManagedLive {
				switch {
				case !fc.HasWarehouse || fc.AllIdleSec <= 0:
					pillText = "托管池无可用种子"
					pillBg = a.pal.accentSoft
					pillBorder = mixColor(a.pal.accent, a.pal.line, 0.45)
					pillTextColor = a.pal.accent
				case fc.HasTargetSeeds && fc.HasFallbackSeeds && fc.TargetDepletedSec > 0:
					pillText = fmt.Sprintf("目标撑 %s · 含兜底 %s",
						formatSeedDurationShort(fc.TargetDepletedSec),
						formatSeedDurationShort(fc.AllIdleSec))
					if fc.AllIdleSec < 3600 {
						pillBg = a.pal.accentSoft
						pillBorder = mixColor(a.pal.accent, a.pal.line, 0.45)
						pillTextColor = a.pal.accent
					}
				default:
					pillText = fmt.Sprintf("托管可撑 %s · 约 %s 空地",
						formatSeedDurationShort(fc.FirstIdleSec),
						formatSeedClockTime(fc.Now, fc.FirstIdleSec))
					if fc.FirstIdleSec < 3600 {
						pillBg = a.pal.accentSoft
						pillBorder = mixColor(a.pal.accent, a.pal.line, 0.45)
						pillTextColor = a.pal.accent
					}
				}
			} else if !fc.HasWarehouse || fc.FirstIdleSec <= 0 {
				pillText = "已有空地待补仓"
				pillBg = a.pal.accentSoft
				pillBorder = mixColor(a.pal.accent, a.pal.line, 0.45)
				pillTextColor = a.pal.accent
			} else {
				pillText = fmt.Sprintf("还可撑 %s · 约 %s 开始空地",
					formatSeedDurationShort(fc.FirstIdleSec),
					formatSeedClockTime(fc.Now, fc.FirstIdleSec))
				if fc.FirstIdleSec < 3600 {
					pillBg = a.pal.accentSoft
					pillBorder = mixColor(a.pal.accent, a.pal.line, 0.45)
					pillTextColor = a.pal.accent
				}
			}
			var pillEl ui.Element
			motionButton().Key("seed-forecast-pill").Ref(&pillEl).Style(
				s.Padding(4, 11), s.Radius(999),
				s.Background(pillBg), s.BorderWidth(1), s.BorderColor(pillBorder),
				s.Hover(s.BorderColor(a.pal.accent)),
			).OnClick(func() {
				a.openSeedForecastModal(pillEl, fc)
			}).Children(func() {
				ui.Row().Style(s.Align(s.Center), s.Gap(5)).Children(func() {
					ui.Icon(iconSeedClock).Style(s.Width(13), s.Height(13), s.TextColor(pillTextColor))
					ui.Text(pillText).Style(s.FontSize(11.5), s.FontWeight(s.Bold), s.TextColor(pillTextColor), s.NoWrap(true))
				})
			})
		})
	})
}

func (a *nativeApp) seedForecastModal() {
	winSize := ui.Current().Size()
	panelW := func() float32 {
		target := float32(460)
		if w := winSize.Get().Width; w > 0 {
			return min32(target, max32(w-48, 340))
		}
		return target
	}
	a.anchoredDialog(a.seedForecastOpenSignal(), &a.homeState.seedForecastGrow, 18, panelW, nil, func(content ui.Element) {
		a.ensureSeedSignals()
		_ = a.seedLiveModalSignal().Get()
		preferHigh := a.homeState.seedPreferHighStarSig.Get()
		board := a.buildSeedBoardData()
		var fc seedWarehouseForecast
		if !board.liveManaged && a.homeState.seedForecastSnap != nil && !a.homeState.seedForecastSnap.ManagedLive && a.homeState.seedForecastSnap.PreferHighStar == preferHigh {
			fc = *a.homeState.seedForecastSnap
		} else {
			fc = a.buildSeedWarehouseForecast(board, preferHigh, time.Now())
		}
		content.Style(s.Width(s.Fill), s.Padding(18, 20), s.Gap(14)).Children(func() {
			// 标题行
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
				ui.Text("播种耗时与断档预测").Style(s.FontSize(16), s.FontWeight(s.Bold), s.TextColor(a.pal.ink))
				modeTag := "按槽位顺序"
				tagBG := a.pal.accentSoft
				tagFG := a.pal.accent
				if fc.ManagedLive {
					if fc.LowStarFirst {
						modeTag = "托管实时 · 低星优先"
					} else {
						modeTag = "托管实时 · 高星优先"
					}
					tagBG = mixColor(s.Hex("#1f7a4c"), a.pal.paper, 0.10)
					tagFG = s.Hex("#1f7a4c")
				} else if fc.PreferHighStar {
					modeTag = "优先高星"
				}
				ui.Box().Style(s.Padding(2, 8), s.Radius(999), s.Background(tagBG)).Children(func() {
					ui.Text(modeTag).Style(s.FontSize(11), s.FontWeight(s.Bold), s.TextColor(tagFG), s.NoWrap(true))
				})
				ui.Box().Style(s.Grow(1))
				a.modalCloseButton(func() {
					a.seedForecastOpenSignal().Set(false)
				})
			})

			// 核心时间卡片
			ui.Row().Style(s.Width(s.Fill), s.Gap(10)).Children(func() {
				if fc.ManagedLive && fc.HasTargetSeeds && fc.HasFallbackSeeds {
					targetVal := "已耗尽"
					targetSub := "即将切入兜底作物"
					if fc.TargetDepletedSec > 0 {
						targetVal = formatSeedClockTime(fc.Now, fc.TargetDepletedSec)
						targetSub = fmt.Sprintf("目标撑 %s · 后自动切兜底", formatSeedDurationShort(fc.TargetDepletedSec))
					}
					a.seedForecastStatBox("目标耗尽（切兜底）", targetVal, targetSub, true)

					allVal := "—"
					allSub := "含兜底全部停摆"
					if fc.AllIdleSec > 0 {
						allVal = formatSeedClockTime(fc.Now, fc.AllIdleSec)
						allSub = fmt.Sprintf("共撑 %s · 播 %d 轮次", formatSeedDurationShort(fc.AllIdleSec), fc.TotalPlants)
					}
					a.seedForecastStatBox("全部停摆（含兜底）", allVal, allSub, false)
				} else {
					firstVal := "已空地"
					firstSub := "需要补充种子"
					if fc.HasWarehouse && fc.FirstIdleSec > 0 {
						firstVal = formatSeedClockTime(fc.Now, fc.FirstIdleSec)
						firstSub = fmt.Sprintf("还可撑 %s · %s先空", formatSeedDurationShort(fc.FirstIdleSec), fallback(fc.FirstIdleField, "农田"))
					}
					a.seedForecastStatBox("开始空地", firstVal, firstSub, true)

					allVal := "—"
					allSub := "全部田地停摆"
					if fc.HasWarehouse && fc.AllIdleSec > 0 {
						allVal = formatSeedClockTime(fc.Now, fc.AllIdleSec)
						allSub = fmt.Sprintf("共撑 %s · 播 %d 轮次", formatSeedDurationShort(fc.AllIdleSec), fc.TotalPlants)
					}
					a.seedForecastStatBox("全部停摆", allVal, allSub, false)
				}
			})

			// 奇波与田地加成明细
			ui.Column().Style(
				s.Width(s.Fill), s.Padding(12, 14), s.Gap(8), s.Radius(12),
				s.Background(mixColor(a.pal.paper, a.pal.canvas, 0.35)),
				s.BorderWidth(1), s.BorderColor(a.pal.line),
			).Children(func() {
				cropLiveSuffix := ""
				if fc.ManagedLive && fc.LiveCrops {
					cropLiveSuffix = " · 实时"
				}
				plotDesc := fmt.Sprintf("旱田 %d / 良田 %d（在种 %d 块%s）", fc.NormalPlots, fc.FertilePlots, fc.ActiveCrops, cropLiveSuffix)
				if fc.TreePlots > 0 {
					plotDesc = fmt.Sprintf("旱田 %d / 良田 %d（总 %d，果树占 %d · 在种 %d%s）", fc.NormalPlots, fc.FertilePlots, fc.TotalFertilePlots, fc.TreePlots, fc.ActiveCrops, cropLiveSuffix)
				}
				a.seedDetailRow("可用田地", plotDesc)
				a.seedDetailRow("天赋来源", fc.Buffs.Source)
				a.seedDetailRow("综合成长系数", fmt.Sprintf("×%.2f（成熟耗时 %.0f%%）", fc.Buffs.GrowFactor, fc.Buffs.GrowFactor*100))
				if fc.Buffs.SeedRecycle > 0.001 {
					a.seedDetailRow("播种省种率", fmt.Sprintf("%.1f%%（不计省种保底 %s）", fc.Buffs.SeedRecycle*100, formatSeedDurationShort(fc.SafeIdleSec)))
				} else {
					a.seedDetailRow("播种省种率", "0%（纯消耗扣减）")
				}
				if fc.Buffs.SeedHarvest > 0.001 {
					if fc.ManagedLive && fc.AutoClaim {
						a.seedDetailRow("收获获种率", fmt.Sprintf("%.1f%%（自动领暂存回流，预计共撑 %s）", fc.Buffs.SeedHarvest*100, formatSeedDurationShort(fc.WithHarvestIdleSec)))
					} else {
						a.seedDetailRow("收获获种率", fmt.Sprintf("%.1f%%（若同星/未满仓回补约 %s）", fc.Buffs.SeedHarvest*100, formatSeedDurationShort(fc.WithHarvestIdleSec)))
					}
				}
				if len(fc.Buffs.Pets) > 0 {
					petBits := make([]string, 0, len(fc.Buffs.Pets))
					for _, p := range fc.Buffs.Pets {
						desc := fmt.Sprintf("%s(%s%d", p.Name, p.Role, p.Grade)
						if p.PioneerPct > 0 {
							desc += fmt.Sprintf("·先锋-%.0f%%", p.PioneerPct*100)
						}
						desc += ")"
						petBits = append(petBits, desc)
					}
					ui.Text("在岗奇波：" + strings.Join(petBits, "、")).
						Style(s.FontSize(11.5), s.TextColor(a.pal.muted), s.LineHeight(1.45))
				}
			})

			// 各槽位预计耗尽顺序（固定列宽表格式对齐：星级 | 作物 | 库存 | 预计耗尽 | 播种）
			if len(fc.Slots) > 0 {
				ui.Column().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
					tableHint := "仓库各槽位消耗预估（未满仓或同星收获会堆叠入仓，满仓新星级进待选；主预测按稳妥口径未计收获回补）"
					if fc.ManagedLive {
						tableHint = "按种子仓托管规则预估（合并仓库 + 背包种子，目标耗尽后自动切兜底；主预测按稳妥口径未计收获回补）"
					}
					ui.Text(tableHint).
						Style(s.FontSize(11.5), s.TextColor(a.pal.muted), s.LineHeight(1.4))
					ui.Column().Style(
						s.Width(s.Fill), s.Padding(10, 12), s.Gap(7), s.Radius(12),
						s.Background(mixColor(a.pal.paper, a.pal.canvas, 0.25)),
						s.BorderWidth(1), s.BorderColor(a.pal.line),
					).Children(func() {
						// 表头
						colGap := float32(8)
						starColW := float32(64)
						stockColW := float32(52)
						depColW := float32(76)
						plantColW := float32(56)
						if fc.ManagedLive {
							colGap = 6
							starColW = 62
							stockColW = 50
							depColW = 74
							plantColW = 54
						}
						ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(colGap)).Children(func() {
							ui.Box().Style(s.Width(starColW)).Children(func() {
								ui.Text("星级").Style(s.FontSize(11), s.TextColor(a.pal.muted), s.NoWrap(true))
							})
							ui.Box().Style(s.Grow(1), s.MinWidth(0)).Children(func() {
								ui.Text("作物").Style(s.FontSize(11), s.TextColor(a.pal.muted), s.NoWrap(true))
							})
							if fc.ManagedLive {
								ui.Row().Style(s.Width(40), s.Justify(s.Center), s.NoShrink(true)).Children(func() {
									ui.Text("阶段").Style(s.FontSize(11), s.TextColor(a.pal.muted), s.NoWrap(true))
								})
							}
							ui.Row().Style(s.Width(stockColW), s.Justify(s.End), s.NoShrink(true)).Children(func() {
								ui.Text("库存").Style(s.FontSize(11), s.TextColor(a.pal.muted), s.NoWrap(true))
							})
							ui.Row().Style(s.Width(depColW), s.Justify(s.End), s.NoShrink(true)).Children(func() {
								ui.Text("预计耗尽").Style(s.FontSize(11), s.TextColor(a.pal.muted), s.NoWrap(true))
							})
							ui.Row().Style(s.Width(plantColW), s.Justify(s.End), s.NoShrink(true)).Children(func() {
								ui.Text("播种").Style(s.FontSize(11), s.TextColor(a.pal.muted), s.NoWrap(true))
							})
						})
						ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(a.pal.line))

						for _, sl := range fc.Slots {
							ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(colGap)).Children(func() {
								ui.Box().Style(s.Width(starColW), s.Align(s.Start), s.NoShrink(true)).Children(func() {
									a.seedStarIcons(sl.Star, 11, seedStarColor(sl.Star))
								})
								ui.Box().Style(s.Grow(1), s.MinWidth(0)).Children(func() {
									ui.Text(sl.Short).Style(s.FontSize(12.5), s.FontWeight(s.Bold), s.TextColor(a.pal.ink), s.NoWrap(true), s.Ellipsis(sl.Short))
								})
								if fc.ManagedLive {
									ui.Row().Style(s.Width(40), s.Justify(s.Center), s.NoShrink(true)).Children(func() {
										if sl.Phase != "" {
											pBG, pFG := a.pal.accentSoft, a.pal.accent
											if sl.Phase == "兜底" {
												pBG, pFG = a.pal.hover, a.pal.muted
											}
											ui.Box().Style(s.Padding(1, 6), s.Radius(4), s.Background(pBG)).Children(func() {
												ui.Text(sl.Phase).Style(s.FontSize(10), s.FontWeight(s.Bold), s.TextColor(pFG), s.NoWrap(true))
											})
										}
									})
								}
								ui.Row().Style(s.Width(stockColW), s.Justify(s.End), s.NoShrink(true)).Children(func() {
									ui.Textf("×%s", a.fmtCount(sl.InitialCount)).Style(s.FontSize(12), s.TextColor(a.pal.muted), s.NoWrap(true))
								})
								if sl.HasPlanted {
									ui.Row().Style(s.Width(depColW), s.Justify(s.End), s.NoShrink(true)).Children(func() {
										ui.Text(formatSeedClockTime(fc.Now, sl.DepletedSec)).Style(s.FontSize(12), s.FontWeight(s.Bold), s.TextColor(a.pal.ink), s.NoWrap(true))
									})
									ui.Row().Style(s.Width(plantColW), s.Justify(s.End), s.NoShrink(true)).Children(func() {
										ui.Textf("%d 次", sl.PlantedCount).Style(s.FontSize(11.5), s.TextColor(a.pal.muted), s.NoWrap(true))
									})
								} else {
									ui.Row().Style(s.Width(depColW+plantColW+colGap), s.Justify(s.End), s.NoShrink(true)).Children(func() {
										ui.Text("暂无适配田地").Style(s.FontSize(11.5), s.TextColor(a.pal.muted), s.NoWrap(true))
									})
								}
							})
						}
					})
				})
			}
		})
	})
}

func (a *nativeApp) seedForecastStatBox(title, value, sub string, accent bool) {
	bg := mixColor(a.pal.paper, a.pal.canvas, 0.35)
	border := a.pal.line
	valColor := a.pal.ink
	if accent {
		bg = mixColor(a.pal.accentSoft, a.pal.paper, 0.45)
		border = mixColor(a.pal.accent, a.pal.line, 0.5)
		valColor = a.pal.accent
	}
	ui.Column().Style(
		s.Grow(1), s.Padding(11, 13), s.Gap(3), s.Radius(12),
		s.Background(bg), s.BorderWidth(1), s.BorderColor(border),
	).Children(func() {
		ui.Text(title).Style(s.FontSize(11.5), s.TextColor(a.pal.muted))
		ui.Text(value).Style(s.FontSize(18), s.FontWeight(s.Bold), s.TextColor(valColor), s.NoWrap(true))
		ui.Text(sub).Style(s.FontSize(11), s.TextColor(a.pal.muted), s.NoWrap(true))
	})
}
