package data

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"

	"kogyokubox/assets"
)

// HeroSkill 表示角色的一项核心技能描述。
type HeroSkill struct {
	Index int    `json:"index"`
	Name  string `json:"name"`
	Desc  string `json:"desc"`
}

// HeroConstellation 表示角色 1~6 命（定弦）的单阶效果。
type HeroConstellation struct {
	Rank int    `json:"rank"`
	Name string `json:"name"`
	Desc string `json:"desc"`
}

// HeroDetail 是单个角色的完整档案、技能与命座详情。
type HeroDetail struct {
	ID             int                 `json:"id"`
	Name           string              `json:"name"`
	Stars          int                 `json:"stars"`
	Profession     string              `json:"profession,omitempty"`
	Element        string              `json:"element,omitempty"`
	Weapon         string              `json:"weapon,omitempty"`
	Faction        string              `json:"faction,omitempty"`
	Race           string              `json:"race,omitempty"`
	Birthday       string              `json:"birthday,omitempty"`
	RoleTags       string              `json:"role_tags,omitempty"`
	Quote          string              `json:"quote,omitempty"`
	Intro          string              `json:"intro,omitempty"`
	Skills         []HeroSkill         `json:"skills,omitempty"`
	Constellations []HeroConstellation `json:"constellations,omitempty"`
}

// SoulDetail 是单个 4★/5★ 灵子的属性面板、技能与密语详情。
type SoulDetail struct {
	ID           int      `json:"id"`
	Name         string   `json:"name"`
	Stars        int      `json:"stars"`
	Profession   string   `json:"profession,omitempty"`
	SubStatName  string   `json:"sub_stat_name,omitempty"`
	BaseHP       int      `json:"base_hp,omitempty"`
	MaxHP        int      `json:"max_hp,omitempty"`
	BaseATK      int      `json:"base_atk,omitempty"`
	MaxATK       int      `json:"max_atk,omitempty"`
	BaseDEF      int      `json:"base_def,omitempty"`
	MaxDEF       int      `json:"max_def,omitempty"`
	BaseSub      int      `json:"base_sub,omitempty"`
	MaxSub       int      `json:"max_sub,omitempty"`
	SubStatFmt   string   `json:"sub_stat_fmt,omitempty"`
	SkillName    string   `json:"skill_name,omitempty"`
	SkillDescMin string   `json:"skill_desc_min,omitempty"`
	SkillDescMax string   `json:"skill_desc_max,omitempty"`
	SkillDescs   []string `json:"skill_descs,omitempty"`
	RelatedHero  string   `json:"related_hero,omitempty"`
	Desc         string   `json:"desc,omitempty"`
}

// CodexData 汇总全部角色与灵子详情。
type CodexData struct {
	Heroes map[int]HeroDetail
	Souls  map[int]SoulDetail
}

var (
	codexMu   sync.RWMutex
	codexVal  *CodexData
	codexOnce bool
)

type codexCacheFile struct {
	Schema int                   `json:"schema"`
	Heroes map[string]HeroDetail `json:"heroes,omitempty"`
	Souls  map[string]SoulDetail `json:"souls,omitempty"`
}

// CodexCachePath 返回从游戏内实时补充的图鉴缓存文件路径。
func CodexCachePath() string {
	root := strings.TrimSpace(os.Getenv("LOCALAPPDATA"))
	if root == "" {
		return ""
	}
	return filepath.Join(root, "KogyokuBox", "codex-cache.json")
}

// LoadCodex 加载内置静态角色/灵子详情库，并与本地运行时缓存合并。
func LoadCodex() *CodexData {
	codexMu.RLock()
	if codexOnce && codexVal != nil {
		v := codexVal
		codexMu.RUnlock()
		return v
	}
	codexMu.RUnlock()
	return ReloadCodex()
}

// ReloadCodex 重新加载静态库与本地缓存（同步新版本详情后调用）。
func ReloadCodex() *CodexData {
	d := &CodexData{
		Heroes: make(map[int]HeroDetail),
		Souls:  make(map[int]SoulDetail),
	}
	if raw, err := assets.ReadFile("data/hero-details.json"); err == nil {
		var wrap struct {
			Heroes map[string]HeroDetail `json:"heroes"`
		}
		if json.Unmarshal(raw, &wrap) == nil {
			for k, v := range wrap.Heroes {
				id := v.ID
				if id <= 0 {
					id, _ = strconv.Atoi(k)
					v.ID = id
				}
				if id > 0 {
					d.Heroes[id] = v
				}
			}
		}
	}
	if raw, err := assets.ReadFile("data/soul-details.json"); err == nil {
		var wrap struct {
			Souls map[string]SoulDetail `json:"souls"`
		}
		if json.Unmarshal(raw, &wrap) == nil {
			for k, v := range wrap.Souls {
				id := v.ID
				if id <= 0 {
					id, _ = strconv.Atoi(k)
					v.ID = id
				}
				if id > 0 {
					d.Souls[id] = v
				}
			}
		}
	}
	if cachePath := CodexCachePath(); cachePath != "" {
		if raw, err := os.ReadFile(cachePath); err == nil {
			var cache codexCacheFile
			if json.Unmarshal(raw, &cache) == nil {
				for k, v := range cache.Heroes {
					id := v.ID
					if id <= 0 {
						id, _ = strconv.Atoi(k)
						v.ID = id
					}
					if id > 0 {
						d.Heroes[id] = mergeHeroDetail(d.Heroes[id], v)
					}
				}
				for k, v := range cache.Souls {
					id := v.ID
					if id <= 0 {
						id, _ = strconv.Atoi(k)
						v.ID = id
					}
					if id > 0 {
						d.Souls[id] = mergeSoulDetail(d.Souls[id], v)
					}
				}
			}
		}
	}

	codexMu.Lock()
	codexVal = d
	codexOnce = true
	codexMu.Unlock()
	return d
}

func mergeHeroDetail(base, inc HeroDetail) HeroDetail {
	out := base
	if inc.ID > 0 {
		out.ID = inc.ID
	}
	if inc.Name != "" {
		out.Name = inc.Name
	}
	if inc.Stars > 0 {
		out.Stars = inc.Stars
	}
	if inc.Profession != "" {
		out.Profession = inc.Profession
	}
	if inc.Element != "" {
		out.Element = inc.Element
	}
	if inc.Weapon != "" {
		out.Weapon = inc.Weapon
	}
	if inc.Faction != "" {
		out.Faction = inc.Faction
	}
	if inc.Race != "" {
		out.Race = inc.Race
	}
	if inc.Birthday != "" {
		out.Birthday = inc.Birthday
	}
	if inc.RoleTags != "" {
		out.RoleTags = inc.RoleTags
	}
	if inc.Quote != "" {
		out.Quote = inc.Quote
	}
	if inc.Intro != "" {
		out.Intro = inc.Intro
	}
	if len(inc.Skills) > 0 {
		out.Skills = inc.Skills
	}
	if len(inc.Constellations) > 0 {
		out.Constellations = inc.Constellations
	}
	return out
}

func mergeSoulDetail(base, inc SoulDetail) SoulDetail {
	out := base
	if inc.ID > 0 {
		out.ID = inc.ID
	}
	if inc.Name != "" {
		out.Name = inc.Name
	}
	if inc.Stars > 0 {
		out.Stars = inc.Stars
	}
	if inc.Profession != "" {
		out.Profession = inc.Profession
	}
	if inc.SubStatName != "" {
		out.SubStatName = inc.SubStatName
	}
	if inc.BaseHP > 0 {
		out.BaseHP = inc.BaseHP
	}
	if inc.MaxHP > 0 {
		out.MaxHP = inc.MaxHP
	}
	if inc.BaseATK > 0 {
		out.BaseATK = inc.BaseATK
	}
	if inc.MaxATK > 0 {
		out.MaxATK = inc.MaxATK
	}
	if inc.BaseDEF > 0 {
		out.BaseDEF = inc.BaseDEF
	}
	if inc.MaxDEF > 0 {
		out.MaxDEF = inc.MaxDEF
	}
	if inc.BaseSub > 0 {
		out.BaseSub = inc.BaseSub
	}
	if inc.MaxSub > 0 {
		out.MaxSub = inc.MaxSub
	}
	if inc.SubStatFmt != "" {
		out.SubStatFmt = inc.SubStatFmt
	}
	if inc.SkillName != "" {
		out.SkillName = inc.SkillName
	}
	if inc.SkillDescMin != "" {
		out.SkillDescMin = inc.SkillDescMin
	}
	if inc.SkillDescMax != "" {
		out.SkillDescMax = inc.SkillDescMax
	}
	if len(inc.SkillDescs) > 0 {
		out.SkillDescs = inc.SkillDescs
	}
	if inc.RelatedHero != "" {
		out.RelatedHero = inc.RelatedHero
	}
	if inc.Desc != "" {
		out.Desc = inc.Desc
	}
	return out
}

// Hero 查询单个角色详情。
func (c *CodexData) Hero(id int) (HeroDetail, bool) {
	if c == nil || id <= 0 {
		return HeroDetail{}, false
	}
	v, ok := c.Heroes[id]
	return v, ok
}

// Soul 查询单个灵子详情。
func (c *CodexData) Soul(id int) (SoulDetail, bool) {
	if c == nil || id <= 0 {
		return SoulDetail{}, false
	}
	v, ok := c.Souls[id]
	return v, ok
}
