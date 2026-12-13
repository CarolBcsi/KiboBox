package data

import (
	"encoding/json"
	"fmt"
	"sort"
	"sync"

	"kogyokubox/assets"
)

// EquipWeight 是掉落品质权重的一项：id 越大品质越高（1 新手 … 5 传奇）。
type EquipWeight struct {
	ID     int `json:"id"`
	Weight int `json:"weight"`
}

// EquipPiece 是一个部位上的推荐装备。
type EquipPiece struct {
	Slot         string          `json:"slot"`
	ID           int             `json:"id"`
	Name         string          `json:"name"`
	Rarity       int             `json:"rarity"`
	SetID        int             `json:"setId"`
	SetName      string          `json:"setName"`
	Dungeons     []string        `json:"dungeons"`
	QualityPools [][]EquipWeight `json:"qualityPools"`
	// 掉落测算：一局（1 倍）3 次判定，legendPerRun = 1-(1-掉率×传奇权重)^3。
	Dungeon      string  `json:"dungeon"`
	DropRate     float64 `json:"dropRate"`
	LegendOnce   float64 `json:"legendOnce"`
	LegendPerRun float64 `json:"legendPerRun"`
}

// HeroBuild 是某个星识档位下的一整套推荐。
type HeroBuild struct {
	Level    int          `json:"level"`
	SetID    int          `json:"setId"`
	SetName  string       `json:"setName"`
	Dungeons []string     `json:"dungeons"`
	Pieces   []EquipPiece `json:"pieces"`
}

// HeroEquip 是单个角色的全部推荐档位。
type HeroEquip struct {
	ID         int                  `json:"id"`
	Name       string               `json:"name"`
	English    string               `json:"english"`
	Rarity     int                  `json:"rarity"`
	Element    string               `json:"element"`
	SubElement string               `json:"subElement"`
	Profession string               `json:"profession"`
	Builds     map[string]HeroBuild `json:"builds"`
}

// EquipSet 是套装的定义与 2/4 件效果文本。
type EquipSet struct {
	ID      int               `json:"id"`
	Name    string            `json:"name"`
	Effects map[string]string `json:"effects"`
}

// EquipQuality 是品质档位与它对应的属性比例。
type EquipQuality struct {
	Name  string  `json:"name"`
	Ratio float64 `json:"ratio"`
}

// EquipmentData 是随包发布的静态配装数据，来自解包表，不含玩家进度。
type EquipmentData struct {
	Quality map[string]EquipQuality `json:"quality"`
	Sets    map[string]EquipSet     `json:"sets"`
	Heroes  map[string]HeroEquip    `json:"heroes"`
}

// OwnedHero 是玩家已拥有的角色，来自 heroStore 采集。
type OwnedHero struct {
	ID    string `json:"id"`
	Level int    `json:"level"`
	Star  int    `json:"star"`
	Rank  int    `json:"rank"`
	Grade int    `json:"grade"`
}

type ownedHeroFile struct {
	Updated string      `json:"updated"`
	Source  string      `json:"source"`
	Heroes  []OwnedHero `json:"heroes"`
}

var (
	equipOnce sync.Once
	equipData *EquipmentData
	equipErr  error

	ownedOnce sync.Once
	ownedList []OwnedHero
	ownedErr  error
)

// LoadEquipment 读取内嵌的配装数据，进程内只解析一次。
func LoadEquipment() (*EquipmentData, error) {
	equipOnce.Do(func() {
		raw, err := assets.ReadFile("data/equipment-recommend.json")
		if err != nil {
			equipErr = fmt.Errorf("配装数据未随包: %w", err)
			return
		}
		var out EquipmentData
		if err := json.Unmarshal(raw, &out); err != nil {
			equipErr = fmt.Errorf("配装数据解析失败: %w", err)
			return
		}
		if len(out.Heroes) == 0 {
			equipErr = fmt.Errorf("配装数据为空")
			return
		}
		equipData = &out
	})
	return equipData, equipErr
}

// LoadOwnedHeroes 读取已拥有角色清单。
func LoadOwnedHeroes() ([]OwnedHero, error) {
	ownedOnce.Do(func() {
		raw, err := assets.ReadFile("data/heroes-owned.json")
		if err != nil {
			ownedErr = fmt.Errorf("角色清单未随包: %w", err)
			return
		}
		var f ownedHeroFile
		if err := json.Unmarshal(raw, &f); err != nil {
			ownedErr = fmt.Errorf("角色清单解析失败: %w", err)
			return
		}
		ownedList = f.Heroes
	})
	return ownedList, ownedErr
}

// AccessoryOwned 是玩家手上某个装备 id 的汇总：件数、最高品质、最高等级。
type AccessoryOwned struct {
	Count       int
	BestQuality int
	MaxLevel    int
	Equipped    int
}

// OwnedAccessoryIndex 按装备 id 汇总装备仓库；没有背包数据时返回空表。
func OwnedAccessoryIndex(inv *NativeInventory) map[int]AccessoryOwned {
	out := make(map[int]AccessoryOwned)
	if inv == nil {
		return out
	}
	for _, a := range inv.Accessories {
		if a.ID <= 0 {
			continue
		}
		cur := out[a.ID]
		cur.Count++
		if a.Quality > cur.BestQuality {
			cur.BestQuality = a.Quality
		}
		if a.Level > cur.MaxLevel {
			cur.MaxLevel = a.Level
		}
		if a.EquipHero != "" && a.EquipHero != "0" {
			cur.Equipped++
		}
		out[a.ID] = cur
	}
	return out
}

// QualityName 把品质 id 翻成中文名；配表缺项时返回空串。
func (d *EquipmentData) QualityName(id int) string {
	if q, ok := d.Quality[fmt.Sprint(id)]; ok {
		return q.Name
	}
	return ""
}

// OwnedPieceCount 数一套配装里已经拥有的件数。
func (b HeroBuild) OwnedPieceCount(index map[int]AccessoryOwned) int {
	n := 0
	for _, p := range b.Pieces {
		if _, ok := index[p.ID]; ok {
			n++
		}
	}
	return n
}

// HeroIDs 返回全部角色 id，按职业→属性→名字排序，保证每次渲染顺序一致。
func (d *EquipmentData) HeroIDs() []string {
	ids := make([]string, 0, len(d.Heroes))
	for id := range d.Heroes {
		ids = append(ids, id)
	}
	sort.Slice(ids, func(i, j int) bool {
		a, b := d.Heroes[ids[i]], d.Heroes[ids[j]]
		if a.Profession != b.Profession {
			return a.Profession < b.Profession
		}
		if a.Element != b.Element {
			return a.Element < b.Element
		}
		return a.Name < b.Name
	})
	return ids
}

// FinalBuild 取终局（最高档）配装；没有档位时返回 false。
func (h HeroEquip) FinalBuild() (HeroBuild, bool) {
	best := HeroBuild{}
	found := false
	for _, b := range h.Builds {
		if !found || b.Level > best.Level {
			best = b
			found = true
		}
	}
	return best, found
}

// ElementLabel 返回角色的属性描述（含副属性时为「主/副系」，如「风/光系」）。
func (h HeroEquip) ElementLabel() string {
	if h.SubElement != "" && h.SubElement != h.Element {
		return h.Element + "/" + h.SubElement + "系"
	}
	return h.Element + "系"
}

// RecommendedBuildLevel 根据角色拥有状态与当前等级匹配推荐配装档位（15 / 30 / 45）。
func RecommendedBuildLevel(owned bool, heroLv int) int {
	if !owned || heroLv >= 45 || heroLv <= 0 {
		return 45
	}
	if heroLv >= 30 {
		return 30
	}
	return 15
}

// BuildForLevel 返回指定档位的配装；若精确档位不存在，回退到最高档。
func (h HeroEquip) BuildForLevel(lv int) (HeroBuild, bool) {
	if b, ok := h.Builds[fmt.Sprint(lv)]; ok {
		return b, true
	}
	return h.FinalBuild()
}

// BuildLevels 返回角色拥有的档位，升序。
func (h HeroEquip) BuildLevels() []int {
	levels := make([]int, 0, len(h.Builds))
	for k := range h.Builds {
		var lv int
		if _, err := fmt.Sscanf(k, "%d", &lv); err == nil {
			levels = append(levels, lv)
		}
	}
	sort.Ints(levels)
	return levels
}
