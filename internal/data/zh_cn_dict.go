package data

import (
	"strconv"
	"strings"
	"sync"
)

type zhCNNameDesc struct {
	Name string `json:"name"`
	Desc string `json:"desc"`
}

type zhCNItemDetail struct {
	Desc        string `json:"desc"`
	SpecialDesc string `json:"specialDesc"`
}

type zhCNDictData struct {
	Pets        map[string]string         `json:"pets"`
	JPPetNames  map[string][]string       `json:"jpPetNames"`
	SixDim      map[string]string         `json:"sixDim"`
	Labor       map[string]string         `json:"labor"`
	Features    map[string]string         `json:"features"`
	Genes       map[string]zhCNNameDesc   `json:"genes"`
	HomeTalents map[string]zhCNNameDesc   `json:"homeTalents"`
	Skills      map[string]string         `json:"skills"`
	Buildings   map[string]string         `json:"buildings"`
	Items       map[string]string         `json:"items"`
	ItemDetails map[string]zhCNItemDetail `json:"itemDetails"`
	Heroes      map[string]string         `json:"heroes"`
}

var (
	zhCNOnce sync.Once
	zhCNDict zhCNDictData
)

func getZHCNDict() *zhCNDictData {
	zhCNOnce.Do(func() {
		_ = loadNativeJSON("data/zh-cn-dict.json", &zhCNDict)
	})
	return &zhCNDict
}

func containsJapaneseKana(s string) bool {
	for _, r := range s {
		if (r >= 0x3041 && r <= 0x3096) || (r >= 0x30A1 && r <= 0x30FA) {
			return true
		}
	}
	return false
}

func isNumericTextKey(s string) bool {
	s = strings.TrimSpace(s)
	if len(s) < 6 {
		return false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

func isJapanesePetExport(out *nativePetExport) bool {
	if out == nil {
		return false
	}
	// 优先依据玩家不可修改的系统配置表判定语言，避免国服玩家自定义日文昵称/小屋名误判。
	hasCNSystem := false
	for _, v := range out.SixDimNames {
		if containsJapaneseKana(v) || v == "攻撃" || v == "会心率" {
			return true
		}
		if v == "攻击" || v == "暴击率" {
			hasCNSystem = true
		}
	}
	for _, v := range out.LaborNames {
		if containsJapaneseKana(v) || v == "点火" || v == "手作業" || v == "伐採" || v == "採鉱" {
			return true
		}
		if v == "燃火" || v == "耕作" || v == "伐木" || v == "采矿" {
			hasCNSystem = true
		}
	}
	for _, sp := range out.SpeciesCounts {
		if containsJapaneseKana(sp.Name) {
			return true
		}
	}
	if hasCNSystem {
		return false
	}
	for _, b := range out.Boxes {
		if strings.Contains(b.Name, "キボ小屋") || containsJapaneseKana(b.Name) {
			return true
		}
	}
	for _, p := range out.Pets {
		if strings.Contains(p.BoxName, "キボ小屋") || containsJapaneseKana(p.BoxName) {
			return true
		}
	}
	return false
}

func localizeBoxNameToCN(name string) string {
	if strings.Contains(name, "キボ小屋") {
		return strings.ReplaceAll(name, "キボ小屋", "奇波小屋")
	}
	return name
}

func localizePetDisplayName(base string, isStar, isColor bool) string {
	if base == "" {
		return ""
	}
	if isStar && !strings.HasPrefix(base, "星彩") {
		return "星彩" + base
	}
	if isColor && !isStar && !strings.HasPrefix(base, "异色") {
		return "异色" + base
	}
	return base
}

func isDefaultJPPetName(name string, petID int, dict *zhCNDictData, speciesJPNames map[int]string) bool {
	trimmed := strings.TrimSpace(name)
	if trimmed == "" {
		return true
	}
	pid := strconv.Itoa(petID)
	if dict != nil {
		for _, def := range dict.JPPetNames[pid] {
			if trimmed == def {
				return true
			}
		}
	}
	base := strings.TrimSpace(speciesJPNames[petID])
	if base == "" {
		return false
	}
	if trimmed == base {
		return true
	}
	for _, prefix := range []string{"星彩の", "異彩の", "色違いの"} {
		if trimmed == prefix+base {
			return true
		}
	}
	return false
}

func localizePetExportToCN(out *nativePetExport) {
	if out == nil || !isJapanesePetExport(out) {
		return
	}
	dict := getZHCNDict()
	if len(dict.Pets) == 0 {
		return
	}

	for id := range out.SixDimNames {
		if cn := dict.SixDim[id]; cn != "" {
			out.SixDimNames[id] = cn
		}
	}
	for id := range out.LaborNames {
		if cn := dict.Labor[id]; cn != "" {
			out.LaborNames[id] = cn
		}
	}
	for id := range out.GeneNames {
		if g, ok := dict.Genes[id]; ok && g.Name != "" {
			out.GeneNames[id] = g.Name
		}
	}
	for id, info := range out.GeneDesc {
		if g, ok := dict.Genes[id]; ok && g.Desc != "" {
			info.Desc = g.Desc
			out.GeneDesc[id] = info
		}
	}
	for id, talent := range out.HomeTalents {
		if ht, ok := dict.HomeTalents[id]; ok {
			if ht.Name != "" {
				talent.Name = ht.Name
			}
			if ht.Desc != "" {
				talent.Desc = ht.Desc
			}
			out.HomeTalents[id] = talent
		}
	}
	for id, skill := range out.SkillInfo {
		if cn := dict.Skills[id]; cn != "" {
			skill.Name = cn
			out.SkillInfo[id] = skill
		} else if isNumericTextKey(skill.Name) {
			// 日服部分内部技能未配置本地化文本，会透传纯数字 TextID，清空后与国服一致隐藏。
			skill.Name = ""
			out.SkillInfo[id] = skill
		}
	}
	for id, feat := range out.FeatureNames {
		if cn := dict.Features[id]; cn != "" {
			feat.Name = cn
			out.FeatureNames[id] = feat
		}
	}
	for id := range out.BuildNames {
		if cn := dict.Buildings[id]; cn != "" {
			out.BuildNames[id] = cn
		}
	}
	for id := range out.CatchItemNames {
		if cn := dict.Items[id]; cn != "" {
			out.CatchItemNames[id] = cn
		}
	}
	for id, hero := range out.HeroNames {
		if hero.ConfigID > 0 {
			if cn := dict.Heroes[strconv.Itoa(hero.ConfigID)]; cn != "" {
				hero.Name = cn
				out.HeroNames[id] = hero
			}
		}
	}
	for i := range out.Boxes {
		out.Boxes[i].Name = localizeBoxNameToCN(out.Boxes[i].Name)
	}
	speciesJPNames := make(map[int]string, len(out.SpeciesCounts))
	for i := range out.SpeciesCounts {
		speciesJPNames[out.SpeciesCounts[i].PetID] = out.SpeciesCounts[i].Name
		if cn := dict.Pets[strconv.Itoa(out.SpeciesCounts[i].PetID)]; cn != "" {
			out.SpeciesCounts[i].Name = cn
		}
	}
	for i := range out.Pets {
		p := &out.Pets[i]
		p.BoxName = localizeBoxNameToCN(p.BoxName)
		if cn := dict.Pets[strconv.Itoa(p.PetID)]; cn != "" && isDefaultJPPetName(p.Name, p.PetID, dict, speciesJPNames) {
			star := p.Special&4 != 0
			color := p.Color > 0 || (!star && p.IsColor)
			p.Name = localizePetDisplayName(cn, star, color)
		}
	}
}

func isJapaneseInventory(inv *nativeInventory) bool {
	if inv == nil {
		return false
	}
	for _, it := range inv.Items {
		if containsJapaneseKana(it.Name) {
			return true
		}
	}
	for _, it := range inv.SeedWarehouse {
		if containsJapaneseKana(it.Name) {
			return true
		}
	}
	for _, tr := range inv.Trees {
		if containsJapaneseKana(tr.Name) || tr.Name == "源脈の果樹" {
			return true
		}
	}
	for _, cp := range inv.Crops {
		if containsJapaneseKana(cp.Name) {
			return true
		}
	}
	for _, det := range inv.ItemDetails {
		if containsJapaneseKana(det.Name) || containsJapaneseKana(det.Desc) {
			return true
		}
	}
	return false
}

func localizeInventoryToCN(inv *nativeInventory) {
	if inv == nil || !isJapaneseInventory(inv) {
		return
	}
	dict := getZHCNDict()
	if len(dict.Items) == 0 {
		return
	}
	for i := range inv.Items {
		if cn := dict.Items[strconv.FormatInt(inv.Items[i].ID, 10)]; cn != "" {
			inv.Items[i].Name = cn
		}
	}
	for i := range inv.SeedWarehouse {
		if cn := dict.Items[strconv.FormatInt(inv.SeedWarehouse[i].ID, 10)]; cn != "" {
			inv.SeedWarehouse[i].Name = cn
		}
	}
	for id, det := range inv.ItemDetails {
		changed := false
		if cn := dict.Items[id]; cn != "" {
			det.Name = cn
			changed = true
		}
		if dd, ok := dict.ItemDetails[id]; ok {
			if dd.Desc != "" {
				det.Desc = dd.Desc
				changed = true
			}
			if dd.SpecialDesc != "" {
				det.SpecialDesc = dd.SpecialDesc
				changed = true
			}
		}
		if changed {
			inv.ItemDetails[id] = det
		}
	}
	localizePlantedList(inv.Trees, dict)
	localizePlantedList(inv.Crops, dict)
}

func localizePlantedList(list []nativeFruitTree, dict *zhCNDictData) {
	for i := range list {
		tr := &list[i]
		if tr.Name == "源脈の果樹" || strings.Contains(tr.Name, "源脈") {
			tr.Name = "源脉果树"
		} else if cn := dict.Buildings[strconv.FormatInt(tr.BuildID, 10)]; cn != "" && containsJapaneseKana(tr.Name) {
			tr.Name = cn
		}
		for j := range tr.Harvest {
			if cn := dict.Items[strconv.FormatInt(tr.Harvest[j].ID, 10)]; cn != "" {
				tr.Harvest[j].Name = cn
			}
		}
	}
}
