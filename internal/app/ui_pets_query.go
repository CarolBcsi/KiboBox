package app

import (
	"fmt"
	"sort"
	"strings"
)

func (a *nativeApp) filteredPets() []nativePet {
	if a.pets == nil {
		return nil
	}
	query := strings.ToLower(strings.TrimSpace(a.petsState.query))
	out := make([]nativePet, 0, len(a.pets.Pets))
	for _, pet := range a.pets.Pets {
		if a.petsState.box != "" && pet.BoxName != a.petsState.box {
			continue
		}
		if query != "" {
			if !a.petMatchesQuery(pet, query) {
				continue
			}
		}
		if !a.petMatchesFilter(pet) {
			continue
		}
		out = append(out, pet)
	}
	sortMode := a.petsState.sort
	if a.petCardsShowEmptySlots() {
		sortMode = "slot"
	}
	sort.SliceStable(out, func(i, j int) bool {
		left, right := out[i], out[j]
		switch sortMode {
		case "slot":
			if left.BoxSlot != right.BoxSlot {
				return right.BoxSlot <= 0 || (left.BoxSlot > 0 && left.BoxSlot < right.BoxSlot)
			}
		case "grade":
			if left.Grade != right.Grade {
				return left.Grade > right.Grade
			}
			if left.Lv != right.Lv {
				return left.Lv > right.Lv
			}
		case "level":
			if left.Lv != right.Lv {
				return left.Lv > right.Lv
			}
			if left.Grade != right.Grade {
				return left.Grade > right.Grade
			}
		case "favor":
			if left.FavorLV != right.FavorLV {
				return left.FavorLV > right.FavorLV
			}
			if left.FavorVal != right.FavorVal {
				return left.FavorVal > right.FavorVal
			}
		case "speed":
			if left.MountSpeed != right.MountSpeed {
				return left.MountSpeed > right.MountSpeed
			}
		case "labor":
			labor := a.petSingleLabor()
			leftScore := a.petLaborScoreFor(left, labor)
			rightScore := a.petLaborScoreFor(right, labor)
			if leftScore != rightScore {
				return leftScore > rightScore
			}
		case "number":
			leftNo, rightNo := "", ""
			if item := a.catalogItemByID(fmt.Sprint(left.PetID)); item != nil {
				leftNo = item.Number
			}
			if item := a.catalogItemByID(fmt.Sprint(right.PetID)); item != nil {
				rightNo = item.Number
			}
			if leftNo != rightNo {
				return leftNo < rightNo
			}
		default:
			if left.BoxIndex != right.BoxIndex {
				return left.BoxIndex < right.BoxIndex
			}
			if left.BoxSlot != right.BoxSlot {
				return left.BoxSlot < right.BoxSlot
			}
		}
		return left.Name < right.Name
	})
	return out
}

func (a *nativeApp) petMatchesFilter(pet nativePet) bool {
	filter := a.petsState.filter
	if len(filter.Values["元素"]) > 0 {
		item := a.catalogItemByID(fmt.Sprint(pet.PetID))
		if item == nil {
			return false
		}
		matched := false
		for _, element := range item.Facets["元素"] {
			if filter.has("元素", element) {
				matched = true
				break
			}
		}
		if !matched {
			return false
		}
	}
	if len(filter.Values["评级"]) > 0 && !filter.has("评级", fmt.Sprint(pet.GradeRank)) {
		return false
	}
	if len(filter.Values["状态"]) > 0 {
		status := "unlocked"
		if pet.IsLock {
			status = "locked"
		}
		if !filter.has("状态", status) {
			return false
		}
	}
	if !a.petMatchesAdvancedFilter(pet) {
		return false
	}
	if a.petReleaseActive() {
		tier, _, _ := a.petRelease(pet)
		if !a.petsState.release[tier] {
			return false
		}
	}
	if len(a.petsState.assignments) > 0 {
		if !a.petMatchesAssignment(pet) {
			return false
		}
	}
	return true
}

func (a *nativeApp) petReleaseActive() bool {
	return len(a.petsState.release) > 0
}

// petReleasePrimary 返回第一个选中的档位，用于小圆点/小屋计数着色。
// 多选时按菜单顺序取第一个，保持颜色稳定。
func (a *nativeApp) petReleasePrimary() string {
	for _, choice := range petReleaseChoices {
		if choice.Value != "" && a.petsState.release[choice.Value] {
			return choice.Value
		}
	}
	return ""
}

// petReleaseScope 返回小屋计数前缀：只选“放心放生”时用“可放”，
// 其余（含多选）用“含”，避免把保护档位也说成可放。
func (a *nativeApp) petReleaseScope() string {
	if len(a.petsState.release) == 1 && a.petsState.release["safe_release"] {
		return "可放"
	}
	return "含"
}

func (a *nativeApp) clearPetReleaseFilter() {
	if len(a.petsState.release) > 0 {
		a.petsState.release = map[string]bool{}
	}
}

// petAssignmentKind 对齐 main 的 petAssignment：牧场优先，其次劳作建筑/家园。
func (a *nativeApp) petAssignmentKind(pet nativePet) string {
	if pet.RanchBlockID > 0 {
		return "ranch"
	}
	if pet.WorkBuildID <= 0 && pet.WorkBuildGUID <= 0 && !pet.InHomeHub {
		return "unassigned"
	}
	if strings.Contains(a.petBuildingName(pet.WorkBuildID), "牧场") {
		return "ranch"
	}
	return "home"
}

// petIsHomeIdle 判断奇波是否驻扎在家园中枢、但尚未绑定任何具体建筑。
func (a *nativeApp) petIsHomeIdle(pet nativePet) bool {
	return a.petAssignmentKind(pet) == "home" && pet.InHomeHub &&
		pet.WorkBuildID <= 0 && pet.WorkBuildGUID <= 0 && pet.WorkBlockID <= 0 && pet.ShowBuildGUID <= 0
}

func (a *nativeApp) petMatchesAssignment(pet nativePet) bool {
	kind := a.petAssignmentKind(pet)
	if a.petsState.assignments[kind] {
		return true
	}
	// main 的「劳作·无业」是 kind=home 且在家园、没有任何建筑绑定的子集。
	return a.petsState.assignments["home-idle"] && a.petIsHomeIdle(pet)
}

// petMatchesQuery 按当前选择的搜索维度（种族/名称/编号/词条）进行空格多词 AND 搜索。
func (a *nativeApp) petMatchesQuery(pet nativePet, query string) bool {
	terms := strings.Fields(query)
	if len(terms) == 0 {
		return true
	}
	var b strings.Builder
	write := func(part string) {
		if part != "" {
			b.WriteString(strings.ToLower(part))
			b.WriteByte(' ')
		}
	}
	switch petQueryFieldValue(a.petsState.queryField) {
	case "race":
		if item := a.catalogItemByID(fmt.Sprint(pet.PetID)); item != nil {
			write(item.Name)
			for _, race := range item.Facets["种族"] {
				write(race)
			}
		}
	case "name":
		write(pet.Name)
		if item := a.catalogItemByID(fmt.Sprint(pet.PetID)); item != nil {
			write(item.Name)
		}
	case "number":
		write(fmt.Sprint(pet.PetID))
		if item := a.catalogItemByID(fmt.Sprint(pet.PetID)); item != nil {
			write(item.Number)
			if item.Number != "" {
				write("no." + item.Number)
			}
		}
	case "gene":
		for _, g := range pet.Genes {
			write(a.petGeneName(g.GeneID))
		}
	}
	hay := b.String()
	for _, term := range terms {
		if !strings.Contains(hay, term) {
			return false
		}
	}
	return true
}

func (a *nativeApp) petFilterGroups() []filterGroup {
	if a.pets == nil {
		return nil
	}
	elementCounts := map[string]int{}
	gradeCounts := map[string]int{}
	locked, unlocked := 0, 0
	for _, pet := range a.pets.Pets {
		gradeCounts[fmt.Sprint(pet.GradeRank)]++
		if pet.IsLock {
			locked++
		} else {
			unlocked++
		}
		if item := a.catalogItemByID(fmt.Sprint(pet.PetID)); item != nil {
			seen := map[string]bool{}
			for _, element := range item.Facets["元素"] {
				if !seen[element] {
					seen[element] = true
					elementCounts[element]++
				}
			}
		}
	}
	elementOptions := make([]filterOption, 0, len(elementCounts))
	for value, count := range elementCounts {
		elementOptions = append(elementOptions, filterOption{Value: value, Label: value, Count: count})
	}
	gradeOptions := make([]filterOption, 0, len(gradeCounts))
	for value, count := range gradeCounts {
		gradeOptions = append(gradeOptions, filterOption{
			Value: value,
			Label: petGradeLetter(atoiSafe(value)),
			Count: count,
		})
	}
	return []filterGroup{
		{Key: "元素", Label: "元素", Options: elementOptions},
		{Key: "评级", Label: "评级", Options: gradeOptions, Single: true},
		{Key: "状态", Label: "状态", Options: []filterOption{
			{Value: "locked", Label: "已锁定", Count: locked},
			{Value: "unlocked", Label: "未锁定", Count: unlocked},
		}, Single: true},
	}
}

func (a *nativeApp) petSingleLabor() string {
	labor := ""
	for name := range a.petsState.filter.Values["工种"] {
		if labor != "" {
			return ""
		}
		labor = name
	}
	return labor
}

func (a *nativeApp) petLaborScoreFor(pet nativePet, labor string) int {
	if labor == "" {
		return -1
	}
	for _, item := range pet.Labor {
		if a.petLaborName(item.LaborID) == labor {
			return item.LaborGrade
		}
	}
	return -1
}

func (a *nativeApp) petNonReleaseFilterActive() bool {
	return strings.TrimSpace(a.petsState.query) != "" ||
		len(a.petsState.assignments) > 0 ||
		a.petsState.filter.activeCount() > 0
}

func (a *nativeApp) petFilterIsActive() bool {
	return a.petNonReleaseFilterActive() || a.petReleaseActive()
}

func (a *nativeApp) petCountText(pets []nativePet) string {
	unique := map[int]bool{}
	for _, pet := range pets {
		unique[pet.PetID] = true
	}
	text := fmt.Sprintf("%d 只 · %d 种", len(pets), len(unique))
	if a.petFilterIsActive() {
		return "筛选结果共 " + text
	}
	return text
}
