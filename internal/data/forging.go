package data

import "math"

// nativeForging 是家园装备锻造（锻造铺 / 防具铺）的静态数据：
// 装备条目、随机产物池（配方）以及官方公示的品阶权重调整表。
type nativeForging struct {
	Source      string                   `json:"source"`
	DataVersion string                   `json:"dataVersion"`
	Count       int                      `json:"count"`
	Items       []nativeForgeItem        `json:"items"`
	Pools       []nativeForgePool        `json:"pools"`
	GradeAdjust []nativeForgeGradeAdjust `json:"gradeAdjust"`
}

type nativeForgeItem struct {
	ID            string               `json:"id"`
	Name          string               `json:"name"`
	Image         string               `json:"image"`
	Rarity        int                  `json:"rarity"`
	Tier          string               `json:"tier"`
	Slot          int                  `json:"slot"`
	SlotName      string               `json:"slotName"`
	SetName       string               `json:"setName"`
	Facility      string               `json:"facility"`
	Desc          string               `json:"desc"`
	PrimaryPoolID int                  `json:"primaryPoolId"`
	Pools         []nativeForgePoolRef `json:"pools"`
}

type nativeForgePoolRef struct {
	PoolID     int     `json:"poolId"`
	PoolName   string  `json:"poolName"`
	Difficulty int     `json:"difficulty"`
	Chance     float64 `json:"chance"`
}

type nativeForgePool struct {
	ID             int                        `json:"id"`
	Name           string                     `json:"name"`
	Difficulty     int                        `json:"difficulty"`
	TimeMinutes    float64                    `json:"timeMinutes"`
	Materials      []nativeMaterial           `json:"materials"`
	MaterialGroups []nativeForgeMaterialGroup `json:"materialGroups"`
	Locate         *nativeMaterial            `json:"locate"`
	RarityRates    map[string]float64         `json:"rarityRates"`
	Items          []nativeForgePoolItem      `json:"items"`
}

type nativeForgeMaterialGroup struct {
	Materials []nativeMaterial `json:"materials"`
}

type nativeForgePoolItem struct {
	ID       string  `json:"id"`
	Name     string  `json:"name"`
	Image    string  `json:"image"`
	Rarity   int     `json:"rarity"`
	Slot     int     `json:"slot"`
	SlotName string  `json:"slotName"`
	SetName  string  `json:"setName"`
	Weight   int     `json:"weight"`
	Chance   float64 `json:"chance"`
}

type nativeForgeGradeAdjust struct {
	Score int `json:"score"`
	A1    int `json:"a1"`
	A2    int `json:"a2"`
	A3    int `json:"a3"`
	A4    int `json:"a4"`
	A5    int `json:"a5"`
}

func loadNativeForging() (*nativeForging, error) {
	var out nativeForging
	if err := loadNativeJSON("data/forging.json", &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// GradeNames 返回某个稀有度装备的品阶名称：金装（5星）五品阶，蓝/紫装四品阶。
func (f *nativeForging) GradeNames(rarity int) []string {
	if forgeIsGold(rarity) {
		return []string{"新手", "进阶", "精良", "史诗", "传奇"}
	}
	return []string{"新手", "进阶", "精良", "史诗"}
}

// GradeRates 按官方公示公式计算指定评分下的品阶概率（百分比）。
// score=0 表示不派驻奇波；1~100 使用 accessory_pet_product 的权重调整值。
// 新手权重 = max(1, b1 + a1 - a2 - a3 - a4 - a5)，其余品阶 = max(1, bi + ai)，
// 最后按权重总和归一化；蓝/紫装只有四品阶，但仍减去第 5 个调整权重。
func (f *nativeForging) GradeRates(rarity, score int) []float64 {
	base := []float64{15, 20, 30, 20}
	if forgeIsGold(rarity) {
		base = []float64{250, 325, 300, 100, 25}
	}
	weights := make([]float64, len(base))
	copy(weights, base)
	if score > 0 && f != nil {
		for _, row := range f.GradeAdjust {
			if row.Score != score {
				continue
			}
			a := [5]float64{float64(row.A1), float64(row.A2), float64(row.A3), float64(row.A4), float64(row.A5)}
			first := base[0] + a[0] - a[1] - a[2] - a[3] - a[4]
			if first < 1 {
				first = 1
			}
			weights[0] = first
			for i := 1; i < len(weights); i++ {
				v := base[i] + a[i]
				if v < 1 {
					v = 1
				}
				weights[i] = v
			}
			break
		}
	}
	total := 0.0
	for _, w := range weights {
		total += w
	}
	out := make([]float64, len(weights))
	if total <= 0 {
		return out
	}
	for i, w := range weights {
		out[i] = w / total * 100
		// 去掉浮点尾差，便于展示与测试比较。
		out[i] = math.Round(out[i]*1e6) / 1e6
	}
	return out
}

func forgeIsGold(rarity int) bool {
	return rarity >= 4
}
