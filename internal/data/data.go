package data

import (
	"bytes"
	"encoding/json"
	"fmt"
)

// nativeInventory is the part of the game export the native pages need.
// New exports wrap it in an "inventory" field, old exports are flat.
type nativeInventory struct {
	PlayerUID          string                      `json:"player_uid,omitempty"`
	PlayerName         string                      `json:"player_name"`
	PlayerLV           int                         `json:"player_lv"`
	HomeLV             int                         `json:"home_lv"`
	Stamina            *nativeStamina              `json:"stamina"`
	Weekly             *nativeWeekly               `json:"weekly"`
	Currencies         *nativeCurrencies           `json:"currencies"`
	ItemCount          int                         `json:"item_count"`
	SeedWarehouseCount int                         `json:"seed_warehouse_count"`
	Items              []nativeInventoryItem       `json:"items"`
	SeedWarehouse      []nativeInventoryItem       `json:"seed_warehouse"`
	ItemDetails        map[string]nativeItemDetail `json:"item_details"`
	Farmlands          *nativeFarmlands            `json:"farmlands"`
	Market             *nativeMarket               `json:"market,omitempty"`
	Trees              []nativeFruitTree           `json:"trees"`
	CropCount          int                         `json:"crop_count"`
	Crops              []nativeFruitTree           `json:"crops"`
	AccessoryCount     int                         `json:"accessory_count"`
	Accessories        []nativeAccessory           `json:"accessories"`
	Heroes             []OwnedHero                 `json:"heroes"`
}

// nativeStamina 是玩家当前的原初之流（体力）快照与恢复计时。
type nativeStamina struct {
	Current         int     `json:"current"`
	Max             int     `json:"max"`
	RecoverElapsed  float64 `json:"recover_elapsed"`
	RecoverInterval int     `json:"recover_interval"`
	CollectedAt     int64   `json:"collected_at"`
	DropletExpireAt int64   `json:"droplet_expire_at"`
}

// nativeWeekly 是周常与周期进度快照（出售硬币上限、周本次数、危机讨伐钥石、轮换深渊周期）。
type nativeWeekly struct {
	HomeSellIncome  int64 `json:"home_sell_income"`
	HomeSellLimit   int64 `json:"home_sell_limit"`
	HomeSellValid   bool  `json:"home_sell_valid"`
	WeeklyBossRemain int  `json:"weekly_boss_remain"`
	WeeklyBossMax   int   `json:"weekly_boss_max"`
	ResonanceCrystal int  `json:"resonance_crystal"`
	CrisisKey         int   `json:"crisis_key"`
	CrisisKeyMax      int   `json:"crisis_key_max"`
	CrisisBrightKey   int   `json:"crisis_bright_key"`
	CrisisBrightKeyMax int  `json:"crisis_bright_key_max"`
	AbyssStartAt      int64 `json:"abyss_start_at"`
	AbyssEndAt        int64 `json:"abyss_end_at"`
	AbyssStar         int   `json:"abyss_star"`
	AbyssStarMax      int   `json:"abyss_star_max"`
	NebulaObtainCount      *int   `json:"nebula_obtain_count,omitempty"`
	VelvetObtainCount      *int   `json:"velvet_obtain_count,omitempty"`
	MythicalReady          bool   `json:"mythical_ready,omitempty"`
	NebulaMythicalUnlocked bool   `json:"nebula_mythical_unlocked,omitempty"`
	NebulaMythicalCycle    string `json:"nebula_mythical_cycle,omitempty"`
	NebulaMythicalCanShow  bool   `json:"nebula_mythical_can_show,omitempty"`
	VelvetMythicalUnlocked bool   `json:"velvet_mythical_unlocked,omitempty"`
	VelvetMythicalCycle    string `json:"velvet_mythical_cycle,omitempty"`
	VelvetMythicalCanShow  bool   `json:"velvet_mythical_can_show,omitempty"`
	CollectedAt            int64  `json:"collected_at"`
}

// nativeCurrencies 是玩家长期持有的货币资产快照（家园币、尤尼、秘虹晶、星虹）。
type nativeCurrencies struct {
	HomeCoin       int64 `json:"home_coin"`
	Yuni           int64 `json:"yuni"`
	RainbowCrystal int64 `json:"rainbow_crystal"`
	StarRainbow    int64 `json:"star_rainbow"`
	CollectedAt    int64 `json:"collected_at"`
}

// nativeAccessory 是装备仓库里的一件实例：同 id 可以有多件，品质随机。
type nativeAccessory struct {
	GUID      int64  `json:"guid"`
	ID        int    `json:"id"`
	Quality   int    `json:"quality"`
	Level     int    `json:"level"`
	Grade     int    `json:"grade"`
	Rarity    int    `json:"rarity"`
	Locked    int    `json:"locked"`
	EquipHero string `json:"equip_hero"`
}

// nativeFruitTree 是插件采到的已种植果树；旧快照没有这个字段时为空。
type nativeFruitTree struct {
	GUID            int64             `json:"guid"`
	BuildID         int64             `json:"build_id"`
	SeedID          int64             `json:"seed_id"`
	Name            string            `json:"name"`
	Star            int               `json:"star"`
	StarExp         int               `json:"star_exp"`
	PlotCount       int               `json:"plot_count"`
	State           int               `json:"state"`
	StateStartTime  int64             `json:"state_start_time"`
	StateFinishTime int64             `json:"state_finish_time"`
	WaterNum        int               `json:"water_num"`
	WaterMax        int               `json:"water_max"`
	Harvest         []nativeFruitItem `json:"harvest"`
	HarvestCount    int               `json:"harvest_count"`
}

type nativeFruitItem struct {
	ID    int64  `json:"id"`
	Name  string `json:"name"`
	Count int    `json:"count"`
}

type nativeFarmlands struct {
	Normal          int   `json:"normal"`
	Fertile         int   `json:"fertile"`
	FertileTotal    int   `json:"fertile_total"`
	TreePlots       int   `json:"tree_plots"`
	CropSettingMask int   `json:"crop_setting_mask,omitempty"`
	PreferHighStar  *bool `json:"prefer_high_star,omitempty"`
}

type nativeMarket struct {
	Date         string         `json:"date,omitempty"`
	NowEventID   int            `json:"now_event_id,omitempty"`
	NextEventID  int            `json:"next_event_id,omitempty"`
	TodayTags    []string       `json:"today_tags,omitempty"`
	TomorrowTags []string       `json:"tomorrow_tags,omitempty"`
	DefaultMult  float64        `json:"default_mult,omitempty"`
	ItemPrices   map[string]int `json:"item_prices,omitempty"`
	ItemPercents map[string]int `json:"item_percents,omitempty"`
	CollectedAt  int64          `json:"collected_at,omitempty"`
}

type nativeInventoryItem struct {
	ID                 int64   `json:"id"`
	Slot               int     `json:"slot"`
	Name               string  `json:"name"`
	Count              float64 `json:"count"`
	BagCount           float64 `json:"bag_count"`
	SeedWarehouseCount float64 `json:"seed_warehouse_count"`
	BagType            int     `json:"bag_type"`
	ItemType           int     `json:"item_type"`
	Rarity             int     `json:"rarity"`
}

type nativeItemDetail struct {
	Desc        string `json:"desc"`
	Icon        string `json:"icon"`
	Name        string `json:"name"`
	SpecialDesc string `json:"special_desc"`
	SubType     int    `json:"sub_type"`
}

type nativeStorageRow struct {
	Item     nativeInventoryItem
	FromSeed bool
	Group    string
	Usage    string
	Count    float64
}

type nativeCrafting struct {
	Source           string            `json:"source"`
	DataVersion      string            `json:"dataVersion"`
	FetchedAt        string            `json:"fetchedAt"`
	Count            int               `json:"count"`
	MissingMaterials []string          `json:"missingMaterials"`
	Items            []nativeCraftItem `json:"items"`
}

type nativeCraftItem struct {
	ID              string           `json:"id"`
	Name            string           `json:"name"`
	OutputID        string           `json:"outputId"`
	Tier            string           `json:"tier"`
	Category        string           `json:"category"`
	Tab             string           `json:"tab"`
	Facilities      []string         `json:"facilities"`
	Duration        float64          `json:"duration"`
	CurrentDuration float64          `json:"currentDuration"`
	OutputQty       float64          `json:"outputQty"`
	Materials       []nativeMaterial `json:"materials"`
	// MaterialOptions 是「任选其一」的替代材料（元素微粒转化等），每轮只消耗其中一种。
	MaterialOptions []nativeMaterial `json:"materialOptions"`
	SellPrice       *float64         `json:"sellPrice"`
	Image           string           `json:"image"`
}

type nativeMaterial struct {
	Name     string  `json:"name"`
	Quantity float64 `json:"quantity"`
}

type nativeCraftInfo struct {
	Rounds  float64
	HasInfo bool
}

type nativeCatalog struct {
	Version string              `json:"version"`
	Source  string              `json:"source"`
	Items   []nativeCatalogItem `json:"items"`
}

type nativeCatalogLabor struct {
	ID   string  `json:"id"`
	Name string  `json:"name"`
	Min  float64 `json:"min"`
	Max  float64 `json:"max"`
}

type nativeCatalogRanch struct {
	ID             string  `json:"id"`
	Name           string  `json:"name"`
	ExpectedPerDay float64 `json:"expectedPerDay"`
}

type nativeCatalogMount struct {
	Min float64 `json:"min"`
	Max float64 `json:"max"`
}

type nativeCatalogItem struct {
	ID             string                `json:"id"`
	Name           string                `json:"name"`
	Number         string                `json:"number"`
	Art            string                `json:"art"`
	Facets         map[string][]string   `json:"facets"`
	Labor          []nativeCatalogLabor  `json:"labor"`
	Ranch          []nativeCatalogRanch  `json:"ranch"`
	Mount          *nativeCatalogMount   `json:"mount"`
	WildLevel      string                `json:"wildLevel"`
	CaptureRegions []nativeCatalogRegion `json:"captureRegions"`
}

// nativeCatalogRegion 是图鉴里的捕捉地区（截图在本地数据里通常为空）。
type nativeCatalogRegion struct {
	Name       string             `json:"name"`
	MapURL     string             `json:"mapUrl"`
	Locations  []string           `json:"locations"`
	Screenshot *nativeRegionImage `json:"screenshot"`
}

type nativeRegionImage struct {
	File    string `json:"file"`
	Caption string `json:"caption"`
}

// nativeEvolutionStep 是 evolutions.json 里的一环：进化后的 id 与达成条件。
type nativeEvolutionStep struct {
	ID       string `json:"id"`
	Level    int    `json:"level"`
	Material string `json:"material"`
}

type nativeEvolutions struct {
	Source string                  `json:"source"`
	Chains [][]nativeEvolutionStep `json:"chains"`
}

// nativeTeamSlot 是推荐队伍里的一个位置：角色 + 奇波 id + 可替换奇波。
type nativeTeamSlot struct {
	Character    string   `json:"character"`
	Position     string   `json:"position"`
	Kibo         string   `json:"kibo"`
	Alternatives []string `json:"alternatives"`
}

type nativeTeam struct {
	Name   string           `json:"name"`
	Mode   string           `json:"mode"`
	Scope  string           `json:"scope"`
	Source string           `json:"source"`
	Slots  []nativeTeamSlot `json:"slots"`
}

// nativeCapturePoint 是 capture-points.json 里的一个候选点位，map 是地图像素坐标。
type nativeCapturePoint struct {
	ID         string    `json:"id"`
	Position   []float64 `json:"position"`
	Type       string    `json:"type"`
	Appearance string    `json:"appearance"`
	Map        []float64 `json:"map"`
}

// nativeCaptureGroup 是一张地图上的点位集合，同一只奇波会按地区分成多组。
type nativeCaptureGroup struct {
	Name   string               `json:"name"`
	MapID  string               `json:"mapId"`
	Points []nativeCapturePoint `json:"points"`
}

// nativeCaptureGroups 保留 JSON 里的分组顺序，旧版是按文件顺序逐个渲染的。
type nativeCaptureGroups []nativeCaptureGroup

func (g *nativeCaptureGroups) UnmarshalJSON(data []byte) error {
	dec := json.NewDecoder(bytes.NewReader(data))
	token, err := dec.Token()
	if err != nil {
		return err
	}
	if delim, ok := token.(json.Delim); !ok || delim != '{' {
		return fmt.Errorf("capture groups: expected object")
	}
	for dec.More() {
		key, err := dec.Token()
		if err != nil {
			return err
		}
		var group nativeCaptureGroup
		if err := dec.Decode(&group); err != nil {
			return err
		}
		if group.Name == "" {
			group.Name = key.(string)
		}
		*g = append(*g, group)
	}
	_, err = dec.Token()
	return err
}

type nativeMapLandmark struct {
	ID       string    `json:"id"`
	Type     string    `json:"type"`
	Landmark string    `json:"landmark"`
	Icon     string    `json:"icon"`
	Map      []float64 `json:"map"`
}

type nativeMapLandmarkSet struct {
	Points []nativeMapLandmark `json:"points"`
}

type nativeFlisData struct {
	Landmarks []nativeMapLandmark            `json:"landmarks"`
	Captures  map[string]nativeCaptureGroups `json:"captures"`
}

// nativeOutputTarget 是工种卡里的一个产出场景：[id, 名称, 效率字段]。
type nativeOutputTarget struct {
	ID    int
	Label string
	Field string
}

func (t *nativeOutputTarget) UnmarshalJSON(data []byte) error {
	var raw []any
	if err := json.Unmarshal(data, &raw); err != nil {
		return err
	}
	if len(raw) < 3 {
		return fmt.Errorf("output target: want 3 fields")
	}
	if id, ok := raw[0].(float64); ok {
		t.ID = int(id)
	}
	if label, ok := raw[1].(string); ok {
		t.Label = label
	}
	if field, ok := raw[2].(string); ok {
		t.Field = field
	}
	return nil
}

type nativeHomesteadJob struct {
	Job                 string               `json:"job"`
	LaborID             int                  `json:"laborId"`
	OutputTargets       []nativeOutputTarget `json:"outputTargets"`
	DefaultOutputTarget int                  `json:"defaultOutputTarget"`
	DeploymentNote      string               `json:"deploymentNote"`
	DeploymentTip       string               `json:"deploymentTip"`
	RecommendationCount int                  `json:"recommendationCount"`
	Range               string               `json:"range"`
	Kibos               []string             `json:"kibos"`
	Reason              string               `json:"reason"`
}

type nativeHomesteadGuide struct {
	Title   string               `json:"title"`
	Summary string               `json:"summary"`
	Jobs    []nativeHomesteadJob `json:"jobs"`
}

type nativeRanchGroup struct {
	Name   string   `json:"name"`
	Flex   bool     `json:"flex"`
	Kibos  []string `json:"kibos"`
	Reason string   `json:"reason"`
}

type nativeRanchCollector struct {
	Title  string   `json:"title"`
	Kibos  []string `json:"kibos"`
	Reason string   `json:"reason"`
}

type nativeRanchGuide struct {
	Title     string               `json:"title"`
	Groups    []nativeRanchGroup   `json:"groups"`
	Collector nativeRanchCollector `json:"collector"`
}

type nativeHomesteadGuides struct {
	Ranch     nativeRanchGuide     `json:"ranch"`
	Homestead nativeHomesteadGuide `json:"homestead"`
}

// nativeOutputRates 是内置的工种效率参考表，按评分取基点。
type nativeOutputRates struct {
	Source             string           `json:"source"`
	ResourceVersion    string           `json:"resourceVersion"`
	BasisPointsByScore map[string][]int `json:"basisPointsByScore"`
}

type nativeRanchSlotState struct {
	PetGUID string `json:"pet_guid"`
	Slot    int    `json:"slot"`
}

type nativeRanchState struct {
	BlockID        int                    `json:"block_id"`
	LV             int                    `json:"lv"`
	HarvestPetGUID string                 `json:"harvest_pet_guid"`
	ProductPets    []nativeRanchSlotState `json:"product_pets"`
}

// nativeRating 是 recommendations.json 里的一种强度口径（协战 / 奇波对决）。
type nativeRating struct {
	Tier    string `json:"tier"`
	Variant string `json:"variant"`
	Scope   string `json:"scope"`
	Note    string `json:"note"`
	Source  string `json:"source"`
}

type nativeRecommendations struct {
	Ratings map[string]map[string]nativeRating `json:"ratings"`
	Teams   []nativeTeam                       `json:"teams"`
}
