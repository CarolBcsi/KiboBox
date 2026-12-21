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
	seedReplantDelaySec  = 15.0  // 耕作奇波成熟收获→补种→浇水的平均换茬耗时（秒）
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
	Calibrated      bool    // true 表示综合成长系数已由在种作物实测耗时自动校准
	ReplantDelaySec float64 // 奇波收获→播种→浇水的单块平均换茬秒数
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
	TargetNoHarvestSec   float64 // 不计收获回流时目标种子预计耗尽秒数
	AllNoHarvestSec      float64 // 不计收获回流时全部停摆参考秒数
	MainIncludesHarvest  bool    // true 表示主预测已计入收获获种回流（托管开启自动领暂存时）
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
	freeAt      float64
	isFertile   bool
	hasCrop     bool // true 表示该田在 freeAt 成熟并需要收获
	plantedSlot int  // -1 表示开局已在种的田；>=0 表示模拟中新播下的槽位下标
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
		waterFactor := math.Max(0.25, 1-buffs.WaterTimeReduct)
		pioneerFactor := math.Max(0.4, 1-buffs.PlantPioneer-buffs.WaterPioneer)
		techFactor := math.Max(0.5, 1-buffs.TechReduct)
		farmDiv := 1 + buffs.FarmSpeedPct/100
		buffs.GrowFactor = math.Max(0.2, (waterFactor*pioneerFactor*techFactor)/farmDiv)
		buffs.ReplantDelaySec = seedReplantDelaySec
		if cal, ok := a.calibrateSeedGrowFactor(buffs.GrowFactor); ok {
			buffs.GrowFactor = cal
			buffs.Calibrated = true
		}
		return buffs
	}

	// 回退到设置页的手动参数
	buffs.PlantPioneer = math.Max(0, a.settings.PlantPioneerPct/100)
	buffs.WaterPioneer = math.Max(0, a.settings.WaterPioneerPct/100)
	buffs.SeedRecycle = math.Min(0.8, math.Max(0, a.settings.SeedSavePct/100))
	buffs.GrowFactor = a.growTimeFactor()
	if cal, ok := a.calibrateSeedGrowFactor(buffs.GrowFactor); ok {
		buffs.GrowFactor = cal
		buffs.Calibrated = true
	}
	return buffs
}

func (a *nativeApp) seedByNumericID(seedID int64) *nativeSeed {
	if seedID <= 0 || a.homestead == nil {
		return nil
	}
	keyPrefixed := fmt.Sprintf("seed-%d", seedID)
	keyPlain := strconv.FormatInt(seedID, 10)
	for i := range a.homestead.Seeds {
		id := strings.TrimSpace(a.homestead.Seeds[i].ID)
		if id == keyPrefixed || id == keyPlain {
			return &a.homestead.Seeds[i]
		}
	}
	return nil
}

// calibrateSeedGrowFactor 用已同步的在种作物实测生长周期自动校准综合成长系数：
// 游戏内 state=2（GROW1）的 finish-start 即完整成熟耗时，state=3（GROW2）为后 2/3 耗时（×1.5 还原）。
// 可自动吸收农具科技、奇波实际数值与隐藏加成，避免手动开关遗漏导致误差。
func (a *nativeApp) calibrateSeedGrowFactor(theoretical float64) (float64, bool) {
	if a.inventory == nil || a.homestead == nil || len(a.inventory.Crops) == 0 {
		return theoretical, false
	}
	var stage2Ratios, stage3Ratios []float64
	for _, crop := range a.inventory.Crops {
		if crop.SeedID <= 0 || crop.StateStartTime <= 0 || crop.StateFinishTime <= crop.StateStartTime {
			continue
		}
		seed := a.seedByNumericID(crop.SeedID)
		if seed == nil || seed.GrowMinutes <= 0 {
			continue
		}
		durSec := float64(crop.StateFinishTime - crop.StateStartTime)
		baseSec := seed.GrowMinutes * 60
		switch crop.State {
		case 2:
			ratio := durSec / baseSec
			if ratio >= 0.15 && ratio <= 1.25 {
				stage2Ratios = append(stage2Ratios, ratio)
			}
		case 3:
			ratio := (durSec * 1.5) / baseSec
			if ratio >= 0.15 && ratio <= 1.25 {
				stage3Ratios = append(stage3Ratios, ratio)
			}
		}
	}
	samples := stage2Ratios
	if len(samples) < 2 {
		samples = append(samples, stage3Ratios...)
	}
	if len(samples) < 2 {
		return theoretical, false
	}
	sort.Float64s(samples)
	mid := len(samples) / 2
	median := samples[mid]
	if len(samples)%2 == 0 {
		median = (samples[mid-1] + samples[mid]) / 2
	}
	if math.Abs(median-theoretical) < 0.005 {
		return theoretical, false
	}
	return math.Max(0.15, median), true
}

func seedKeeperCropIDByShort(short string) int {
	short = strings.TrimSpace(short)
	if short == "" {
		return 0
	}
	for id, name := range seedKeeperFallbackCropNames {
		if name == short {
			return id
		}
	}
	return 0
}

// resolveInitialCropPhaseShares 统计当前已在种田地里目标作物与兜底作物的占比，
// 供收获获种回流模型估算开局在种田成熟时给各阶段补回的期望种子数。
func (a *nativeApp) resolveInitialCropPhaseShares(sk seedKeeperRuntime) (targetShare, fallbackShare float64) {
	if a.inventory != nil && a.homestead != nil && len(a.inventory.Crops) > 0 {
		matched, targetCnt, fallbackCnt := 0, 0, 0
		for _, crop := range a.inventory.Crops {
			if crop.SeedID <= 0 {
				continue
			}
			seed := a.seedByNumericID(crop.SeedID)
			if seed == nil {
				continue
			}
			short := seedShortName(seed.Name)
			cropID := seedKeeperCropIDByShort(short)
			matched++
			if resolveSeedKeeperRank(sk.TargetCrops, cropID, short) > 0 {
				targetCnt++
			} else if resolveSeedKeeperRank(sk.FallbackCrops, cropID, short) > 0 {
				fallbackCnt++
			}
		}
		if matched > 0 {
			return float64(targetCnt) / float64(matched), float64(fallbackCnt) / float64(matched)
		}
	}
	if strings.EqualFold(strings.TrimSpace(sk.Mode), "fallback") {
		return 0, 1
	}
	return 1, 0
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
		targetShare, fallbackShare := a.resolveInitialCropPhaseShares(*board.seedKeeper)
		fc := simulateSeedKeeperForecast(board, *board.seedKeeper, normalPlots, fertilePlots, normalRem, fertileRem, activeCrops, targetShare, fallbackShare, buffs, now)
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

	runSim := func(seedRecycle, harvestReturn float64) (firstIdle float64, firstField string, allIdle float64, totalPlants int, slots []seedSlotForecast) {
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
			hasCrop := false
			if i < len(normalRem) {
				t = normalRem[i]
				hasCrop = true
			}
			heap.Push(h, seedPlotEvent{freeAt: t, isFertile: false, hasCrop: hasCrop, plantedSlot: -1})
		}
		for i := 0; i < fertilePlots; i++ {
			t := 0.0
			hasCrop := false
			if i < len(fertileRem) {
				t = fertileRem[i]
				hasCrop = true
			}
			heap.Push(h, seedPlotEvent{freeAt: t, isFertile: true, hasCrop: hasCrop, plantedSlot: -1})
		}

		costPerPlant := math.Max(0.2, 1-seedRecycle)
		effHarvest := math.Min(math.Max(0, harvestReturn), math.Max(0, costPerPlant-0.2))
		replantDelay := math.Max(0, buffs.ReplantDelaySec)
		hasFirstIdle := false
		const maxSteps = 500000
		for steps := 0; h.Len() > 0 && steps < maxSteps; steps++ {
			ev := heap.Pop(h).(seedPlotEvent)
			if ev.hasCrop && effHarvest > 0 {
				if ev.plantedSlot >= 0 && ev.plantedSlot < len(simSlots) {
					simSlots[ev.plantedSlot].remainSeeds += effHarvest
				} else if len(order) > 0 {
					// 开局在种田成熟收获时按顺位给首个可用槽位补回期望种子
					for _, idx := range order {
						if !simSlots[idx].onlyFertile || ev.isFertile {
							simSlots[idx].remainSeeds += effHarvest
							break
						}
					}
				}
			}
			picked := -1
			for _, idx := range order {
				sl := &simSlots[idx]
				if sl.remainSeeds < costPerPlant-1e-6 {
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
			plantAt := ev.freeAt
			if ev.hasCrop {
				plantAt += replantDelay
			}
			sl.depletedSec = plantAt
			totalPlants++
			heap.Push(h, seedPlotEvent{freeAt: plantAt + sl.growSec, isFertile: ev.isFertile, hasCrop: true, plantedSlot: picked})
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

	out.FirstIdleSec, out.FirstIdleField, out.AllIdleSec, out.TotalPlants, out.Slots = runSim(buffs.SeedRecycle, 0)
	if buffs.SeedRecycle > 0.001 {
		out.SafeIdleSec, _, _, _, _ = runSim(0, 0)
	} else {
		out.SafeIdleSec = out.FirstIdleSec
	}
	if buffs.SeedHarvest > 0.001 {
		// 未满仓或收获同星级种子可堆叠回仓库时的乐观参考（事件驱动收获回流）
		out.WithHarvestIdleSec, _, _, _, _ = runSim(buffs.SeedRecycle, buffs.SeedHarvest)
	} else {
		out.WithHarvestIdleSec = out.FirstIdleSec
	}
	return out
}

const seedKeeperBottomCropID = 11 // 月麻固定垫底

// seedKeeperStarTier 把无星云棉（星等 0）归入 1★ 同档：
// 高星优先时排在 2★ 及以上之后，低星优先时与 1★ 同处最低档；同档再按作物列表顺序。
// 月麻（cropID=11）在排序时单独固定到最底，不受星级模式和列表顺序影响。
func seedKeeperStarTier(star int) int {
	if star <= 0 {
		return 1
	}
	return star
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
	initialTargetShare, initialFallbackShare float64,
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
			aBottom := a.cropID == seedKeeperBottomCropID
			bBottom := b.cropID == seedKeeperBottomCropID
			if aBottom != bBottom {
				return bBottom
			}
			at, bt := seedKeeperStarTier(a.star), seedKeeperStarTier(b.star)
			if at != bt {
				if lowFirst {
					return at < bt
				}
				return at > bt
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

	runSim := func(seedRecycle, harvestReturn float64) (firstIdle float64, firstField string, targetDepleted float64, allIdle float64, totalPlants int, slots []seedSlotForecast) {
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
			hasCrop := false
			if i < len(normalRem) {
				t = normalRem[i]
				hasCrop = true
			}
			heap.Push(h, seedPlotEvent{freeAt: t, isFertile: false, hasCrop: hasCrop, plantedSlot: -1})
		}
		for i := 0; i < fertilePlots; i++ {
			t := 0.0
			hasCrop := false
			if i < len(fertileRem) {
				t = fertileRem[i]
				hasCrop = true
			}
			heap.Push(h, seedPlotEvent{freeAt: t, isFertile: true, hasCrop: hasCrop, plantedSlot: -1})
		}

		costPerPlant := math.Max(0.2, 1-seedRecycle)
		effHarvest := math.Min(math.Max(0, harvestReturn), math.Max(0, costPerPlant-0.2))
		replantDelay := math.Max(0, buffs.ReplantDelaySec)

		hasRemainingTarget := func() bool {
			for i := 0; i < targetEnd; i++ {
				if simSlots[i].remainSeeds >= costPerPlant-1e-6 {
					return true
				}
			}
			return false
		}
		creditPhase := func(lo, hi int, amount float64, isFertile bool) {
			if amount <= 0 || lo >= hi {
				return
			}
			// 优先补入当前阶段最后一个兼容田地的槽位（符合收获回流延长该阶段续航的直观预期）
			fallbackIdx := -1
			for idx := hi - 1; idx >= lo; idx-- {
				if simSlots[idx].onlyFertile && !isFertile {
					continue
				}
				if fallbackIdx < 0 {
					fallbackIdx = idx
				}
				if simSlots[idx].remainSeeds >= costPerPlant-1e-6 {
					simSlots[idx].remainSeeds += amount
					return
				}
			}
			if fallbackIdx >= 0 {
				simSlots[fallbackIdx].remainSeeds += amount
			}
		}

		fallbackUnlocked := targetEnd == 0
		var parked []seedPlotEvent
		hasFirstIdle := false
		const maxSteps = 500000

		for steps := 0; h.Len() > 0 && steps < maxSteps; steps++ {
			ev := heap.Pop(h).(seedPlotEvent)
			if ev.hasCrop && effHarvest > 0 {
				if ev.plantedSlot >= 0 && ev.plantedSlot < len(simSlots) {
					if ev.plantedSlot < targetEnd {
						if !fallbackUnlocked {
							simSlots[ev.plantedSlot].remainSeeds += effHarvest
						}
					} else {
						simSlots[ev.plantedSlot].remainSeeds += effHarvest
					}
				} else {
					if !fallbackUnlocked && targetEnd > 0 && initialTargetShare > 0 {
						creditPhase(0, targetEnd, effHarvest*initialTargetShare, ev.isFertile)
					} else if fallbackUnlocked && len(simSlots) > targetEnd && initialFallbackShare > 0 {
						creditPhase(targetEnd, len(simSlots), effHarvest*initialFallbackShare, ev.isFertile)
					}
				}
			}

			if !fallbackUnlocked && !hasRemainingTarget() {
				fallbackUnlocked = true
				for _, p := range parked {
					wake := p.freeAt
					if wake < targetDepleted {
						wake = targetDepleted
					}
					heap.Push(h, seedPlotEvent{freeAt: wake, isFertile: p.isFertile, hasCrop: false, plantedSlot: -1})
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
				if sl.remainSeeds < costPerPlant-1e-6 {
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
			plantAt := ev.freeAt
			if ev.hasCrop {
				plantAt += replantDelay
			}
			sl.depletedSec = plantAt
			totalPlants++
			if picked < targetEnd {
				targetDepleted = plantAt
			}
			heap.Push(h, seedPlotEvent{freeAt: plantAt + sl.growSec, isFertile: ev.isFertile, hasCrop: true, plantedSlot: picked})

			if !fallbackUnlocked && !hasRemainingTarget() {
				fallbackUnlocked = true
				for _, p := range parked {
					wake := p.freeAt
					if wake < plantAt {
						wake = plantAt
					}
					heap.Push(h, seedPlotEvent{freeAt: wake, isFertile: p.isFertile, hasCrop: false, plantedSlot: -1})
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

	if out.AutoClaim && buffs.SeedHarvest > 0.001 {
		out.MainIncludesHarvest = true
		out.FirstIdleSec, out.FirstIdleField, out.TargetDepletedSec, out.AllIdleSec, out.TotalPlants, out.Slots = runSim(buffs.SeedRecycle, buffs.SeedHarvest)
		out.WithHarvestIdleSec = out.AllIdleSec
		out.TargetWithHarvestSec = out.TargetDepletedSec
		_, _, out.TargetNoHarvestSec, out.AllNoHarvestSec, _, _ = runSim(buffs.SeedRecycle, 0)
	} else {
		out.FirstIdleSec, out.FirstIdleField, out.TargetDepletedSec, out.AllIdleSec, out.TotalPlants, out.Slots = runSim(buffs.SeedRecycle, 0)
		out.TargetNoHarvestSec = out.TargetDepletedSec
		out.AllNoHarvestSec = out.AllIdleSec
		if buffs.SeedHarvest > 0.001 {
			_, _, out.TargetWithHarvestSec, out.WithHarvestIdleSec, _, _ = runSim(buffs.SeedRecycle, buffs.SeedHarvest)
		} else {
			out.WithHarvestIdleSec = out.AllIdleSec
			out.TargetWithHarvestSec = out.TargetDepletedSec
		}
	}
	if buffs.SeedRecycle > 0.001 || out.MainIncludesHarvest {
		_, _, _, out.SafeIdleSec, _, _ = runSim(0, 0)
	} else {
		out.SafeIdleSec = out.AllIdleSec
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

// seedWarehouseHeaderState 汇总「种子仓库」标题行及预测胶囊所需的纯值状态（comparable），
// 供 ui.Memo 驱动持久化胶囊节点，避免实时数据刷新时销毁重建节点导致宽度与位置硬跳。
type seedWarehouseHeaderState struct {
	hasSync      bool
	liveManaged  bool
	lowStarFirst bool
	preferHigh   bool
	warehouseCnt int
	hasPlots     bool
	pillText     string
	pillWarn     bool
}

func computeSeedWarehouseHeaderState(board seedBoardData, fc seedWarehouseForecast, preferHigh bool) seedWarehouseHeaderState {
	st := seedWarehouseHeaderState{
		hasSync:      board.hasSync,
		liveManaged:  fc.ManagedLive,
		lowStarFirst: fc.LowStarFirst,
		preferHigh:   preferHigh,
		warehouseCnt: len(board.warehouse),
		hasPlots:     fc.HasPlots,
	}
	if !board.hasSync || !fc.HasPlots {
		return st
	}
	if fc.ManagedLive {
		switch {
		case !fc.HasWarehouse || fc.AllIdleSec <= 0:
			st.pillText = "托管池无可用种子"
			st.pillWarn = true
		case fc.HasTargetSeeds && fc.HasFallbackSeeds && fc.TargetDepletedSec > 0:
			st.pillText = fmt.Sprintf("目标撑 %s · 含兜底 %s",
				formatSeedDurationShort(fc.TargetDepletedSec),
				formatSeedDurationShort(fc.AllIdleSec))
			st.pillWarn = fc.AllIdleSec < 3600
		default:
			st.pillText = fmt.Sprintf("托管可撑 %s · 约 %s 空地",
				formatSeedDurationShort(fc.FirstIdleSec),
				formatSeedClockTime(fc.Now, fc.FirstIdleSec))
			st.pillWarn = fc.FirstIdleSec < 3600
		}
		return st
	}
	if !fc.HasWarehouse || fc.FirstIdleSec <= 0 {
		st.pillText = "已有空地待补仓"
		st.pillWarn = true
		return st
	}
	st.pillText = fmt.Sprintf("还可撑 %s · 约 %s 开始空地",
		formatSeedDurationShort(fc.FirstIdleSec),
		formatSeedClockTime(fc.Now, fc.FirstIdleSec))
	st.pillWarn = fc.FirstIdleSec < 3600
	return st
}

func (a *nativeApp) seedWarehouseHeaderMemo() *ui.Memo[seedWarehouseHeaderState] {
	return ui.NewMemo(func() seedWarehouseHeaderState {
		_ = a.seedLiveHeaderSignal().Get()
		preferHigh := a.homeState.seedPreferHighStarSig.Get()
		board := a.buildSeedBoardData()
		fc := a.buildSeedWarehouseForecast(board, preferHigh, time.Now())
		return computeSeedWarehouseHeaderState(board, fc, preferHigh)
	})
}

func (a *nativeApp) seedForecastHeaderControls(hdr *ui.Memo[seedWarehouseHeaderState]) {
	modeMemo := ui.NewMemo(func() int {
		st := hdr.Get()
		if !st.hasSync {
			return 0
		}
		mode := 1
		if st.liveManaged {
			mode = 2
		}
		if st.hasPlots {
			mode += 10
		}
		return mode
	})
	ui.Dynamic(func() {
		mode := modeMemo.Get()
		if mode == 0 {
			ui.Text("连接插件同步后自动填充").Style(s.FontSize(11.5), s.TextColor(a.pal.muted))
			return
		}
		liveManaged := mode%10 == 2
		hasPlots := mode >= 10

		ui.Row().Style(s.Align(s.Center), s.Gap(8), s.Wrap(true)).Children(func() {
			if liveManaged {
				green := s.Hex("#1f7a4c")
				motionPillButton().Key("seed-managed-rule-jump").Label("前往种子仓托管设置").Style(
					s.Padding(4, 10), s.Radius(999), s.Cursor(s.CursorPointer),
					s.Background(mixColor(green, a.pal.paper, 0.10)),
					s.BorderWidth(1), s.BorderColor(mixColor(green, a.pal.line, 0.30)),
					s.Hover(s.Background(mixColor(green, a.pal.paper, 0.18)), s.BorderColor(mixColor(green, a.pal.line, 0.48))),
				).OnClick(func() {
					a.openPluginModWorkbench(seedKeeperModID)
				}).Children(func() {
					ui.Row().Style(s.Align(s.Center), s.Gap(4)).Children(func() {
						ui.Text(func() string {
							if hdr.Get().lowStarFirst {
								return "托管 · 低星优先"
							}
							return "托管 · 高星优先"
						}).Style(s.FontSize(11.5), s.FontWeight(s.Bold), s.TextColor(green), s.NoWrap(true)).
							ContentTransition(pillTextMorphMotion)
						ui.Text("›").Style(s.FontSize(13), s.FontWeight(s.Bold), s.TextColor(green), s.Margin(0, 0, 1, 0), s.NoWrap(true))
					})
				})
			} else {
				// 「优先播种高星」紧凑开关（还原游戏右下角选项）
				preferActiveStyle := s.Of(
					s.Background(a.pal.accentSoft),
					s.BorderColor(mixColor(a.pal.accent, a.pal.line, 0.4)),
				)
				preferIdleStyle := s.Of(
					s.Background(a.pal.paper),
					s.BorderColor(a.pal.line),
				)
				checkBoxOnStyle := s.Of(s.Background(a.pal.accent), s.BorderColor(a.pal.accent))
				checkBoxOffStyle := s.Of(s.Background(s.RGBA(0, 0, 0, 0)), s.BorderColor(a.pal.muted))
				motionPillButton().Key("seed-prefer-high-star").Style(
					s.Padding(4, 10), s.Radius(999), s.Gap(5), s.Align(s.Center), s.BorderWidth(1),
					s.Dynamic(func() s.Attr {
						if hdr.Get().preferHigh {
							return preferActiveStyle
						}
						return preferIdleStyle
					}),
				).OnClick(func() {
					next := !a.homeState.seedPreferHighStar
					a.homeState.seedPreferHighStar = next
					a.homeState.seedPreferHighStarSig.Set(next)
					a.settings.SeedPreferHighStar = next
					_ = (SettingsService{}).Save(a.settings)
				}).Children(func() {
					ui.Row().Style(s.Align(s.Center), s.Gap(5)).Children(func() {
						ui.Box().Style(
							s.Width(13), s.Height(13), s.Radius(4),
							s.Align(s.Center), s.Justify(s.Center),
							s.BorderWidth(1.5),
							ui.Animate(pillSizeMotion),
							s.Dynamic(func() s.Attr {
								if hdr.Get().preferHigh {
									return checkBoxOnStyle
								}
								return checkBoxOffStyle
							}),
						).Children(func() {
							ui.Dynamic(func() {
								if hdr.Get().preferHigh {
									ui.Icon(iconCheck).Style(s.Width(9), s.Height(9), s.TextColor(a.pal.paper))
								}
							})
						})
						ui.Text("优先高星").Style(
							s.FontSize(11.5), s.FontWeight(s.Bold), s.NoWrap(true),
							ui.Animate(pillSizeMotion),
							s.TextColor(func() s.Color {
								if hdr.Get().preferHigh {
									return a.pal.accent
								}
								return a.pal.muted
							}),
						)
					})
				})
			}

			// 断档预测胶囊（点击展开完整奇波天赋与槽位明细弹窗）
			if !hasPlots {
				return
			}
			normalPillStyle := s.Of(
				s.Background(mixColor(a.pal.ink, a.pal.paper, 0.06)),
				s.BorderColor(a.pal.line),
			)
			warnPillStyle := s.Of(
				s.Background(a.pal.accentSoft),
				s.BorderColor(mixColor(a.pal.accent, a.pal.line, 0.45)),
			)
			pillTextColor := func() s.Color {
				if hdr.Get().pillWarn {
					return a.pal.accent
				}
				return a.pal.ink
			}
			var pillEl ui.Element
			motionPillButton().Key("seed-forecast-pill").Ref(&pillEl).Style(
				s.Padding(4, 11), s.Radius(999), s.BorderWidth(1),
				s.Hover(s.BorderColor(a.pal.accent)),
				s.Dynamic(func() s.Attr {
					if hdr.Get().pillWarn {
						return warnPillStyle
					}
					return normalPillStyle
				}),
			).OnClick(func() {
				curBoard := a.buildSeedBoardData()
				curFC := a.buildSeedWarehouseForecast(curBoard, a.homeState.seedPreferHighStarSig.Peek(), time.Now())
				a.openSeedForecastModal(pillEl, curFC)
			}).Children(func() {
				ui.Row().Style(s.Align(s.Center), s.Gap(5)).Children(func() {
					ui.Icon(iconSeedClock).Style(
						s.Width(13), s.Height(13), s.NoShrink(true),
						ui.Animate(pillSizeMotion),
						s.TextColor(pillTextColor),
					)
					ui.Text(func() string {
						return hdr.Get().pillText
					}).Style(
						s.FontSize(11.5), s.FontWeight(s.Bold), s.NoWrap(true),
						ui.Animate(pillSizeMotion),
						s.TextColor(pillTextColor),
					).ContentTransition(pillTextMorphMotion)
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
				growDesc := fmt.Sprintf("×%.2f（成熟耗时 %.0f%%）", fc.Buffs.GrowFactor, fc.Buffs.GrowFactor*100)
				if fc.Buffs.Calibrated {
					growDesc = fmt.Sprintf("×%.2f（成熟耗时 %.0f%% · 实机作物校准）", fc.Buffs.GrowFactor, fc.Buffs.GrowFactor*100)
				}
				a.seedDetailRow("综合成长系数", growDesc)
				if fc.Buffs.SeedRecycle > 0.001 {
					safeLabel := "不计省种保底"
					if fc.MainIncludesHarvest {
						safeLabel = "无省种/回流保底"
					}
					a.seedDetailRow("播种省种率", fmt.Sprintf("%.1f%%（%s %s）", fc.Buffs.SeedRecycle*100, safeLabel, formatSeedDurationShort(fc.SafeIdleSec)))
				} else {
					a.seedDetailRow("播种省种率", "0%（纯消耗扣减）")
				}
				if fc.Buffs.SeedHarvest > 0.001 {
					if fc.MainIncludesHarvest {
						if fc.HasTargetSeeds && fc.HasFallbackSeeds && fc.TargetNoHarvestSec > 0 {
							a.seedDetailRow("收获获种率", fmt.Sprintf("%.1f%%（已计入主预测 · 无回流目标 %s / 共 %s）",
								fc.Buffs.SeedHarvest*100,
								formatSeedDurationShort(fc.TargetNoHarvestSec),
								formatSeedDurationShort(fc.AllNoHarvestSec)))
						} else {
							a.seedDetailRow("收获获种率", fmt.Sprintf("%.1f%%（已计入主预测 · 无回流共撑 %s）",
								fc.Buffs.SeedHarvest*100,
								formatSeedDurationShort(fc.AllNoHarvestSec)))
						}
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
						if fc.MainIncludesHarvest {
							tableHint = "按种子仓托管规则预估（合并仓库 + 背包，已计入播种省种、收获回流与奇波换茬间隔，目标耗尽后自动切兜底）"
						} else {
							tableHint = "按种子仓托管规则预估（合并仓库 + 背包种子，目标耗尽后自动切兜底；未启用收获回流）"
						}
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
