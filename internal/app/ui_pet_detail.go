package app

import (
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// 本文件按 main renderPetDetail（app.js:3978-4170）的区块顺序重写奇波详情：
// hero → flags → 放生评估 → 个体资料 → 技能 → 六维 → 词条 → 天赋 →
// 家园工种 → 进化路线 → 图鉴资料 → 查看物种图鉴。

func (a *nativeApp) petDetailPane(pet *nativePet) {
	item := a.catalogItemByID(fmt.Sprint(pet.PetID))

	a.petDetailHero(pet, item)
	a.petDetailFlags(pet)
	a.petReleaseSection(pet)
	a.petIndividualInfo(pet, item)
	a.petSkillsSection(pet)
	a.petSixSection(pet)
	a.petGenesSection(pet)
	a.petTalentsSection(pet)
	a.petLaborSection(pet, item)
	a.petEvolutionSection(item)
	a.petSpeciesSection(item)
	a.petDetailActions(item)
}

func (a *nativeApp) petDetailHero(pet *nativePet, item *nativeCatalogItem) {
	elements := []string{}
	if item != nil {
		elements = item.Facets["元素"]
	}
	firstElement := ""
	if len(elements) > 0 {
		firstElement = elements[0]
	}
	tones := elementPalette(firstElement, a.dark)
	number := fmt.Sprintf("数据 ID %d", pet.PetID)
	if item != nil {
		number = "No. " + item.Number
	}
	subtitle := petSubtitle(pet, item)

	ui.Box().Style(s.Width(s.Fill), s.MinHeight(118), s.Padding(13), s.Background(tones.tint), s.Radius(11)).Label("pet-hero").Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Gap(10), s.Align(s.Center)).Children(func() {
			ui.Column().Style(s.Grow(1), s.MinWidth(0)).Children(func() {
				ui.Text(number).Style(s.FontSize(11), s.FontWeight(s.Bold), s.TextColor(tones.tone), s.LetterSpacing(0.55))
				ui.Text(pet.Name).Style(s.FontSize(19), s.FontWeight(s.Bold), s.Margin(3, 0, 4, 0), s.MaxLines(2))
				if subtitle != "" {
					ui.Text(subtitle).Style(s.FontSize(12), s.TextColor(a.pal.muted), s.Margin(0, 0, 7, 0), s.LineHeight(1.35))
				}
				if len(elements) > 0 {
					ui.Row().Style(s.Width(s.Fill), s.Gap(4), s.Wrap(true)).Children(func() {
						for _, element := range elements {
							a.petElementBadge(element)
						}
					})
				}
			})
			ui.Box().Style(s.Width(92), s.Height(92)).Children(func() {
				a.petArtElement(pet, 92, true)
			})
		})
	})
}

func petSubtitle(pet *nativePet, item *nativeCatalogItem) string {
	if item == nil {
		return "图鉴未收录"
	}
	parts := []string{}
	if strings.TrimSpace(item.Name) != "" && item.Name != pet.Name {
		parts = append(parts, item.Name)
	}
	parts = append(parts, item.Facets["战斗定位"]...)
	return strings.Join(parts, " · ")
}

// petDetailFlags 照 main 的 petFlags + 详情里的锁定标记。
func (a *nativeApp) petDetailFlags(pet *nativePet) {
	flags := petFlags(pet)
	if pet.IsLock {
		flags = append(flags, "锁定")
	}
	if len(flags) == 0 {
		return
	}
	ui.Row().Style(s.Width(s.Fill), s.Gap(5), s.Wrap(true), s.Margin(9, 0, 0, 0)).Children(func() {
		for _, flag := range flags {
			a.petFlagBadge(flag, flag == "星彩")
		}
	})
}

func (a *nativeApp) petReleaseSection(pet *nativePet) {
	tier, label, reasons := a.petRelease(*pet)
	if tier == "" {
		return
	}
	a.petDetailHeading("放生评估")

	ui.Column().Style(s.Width(s.Fill)).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Wrap(true), s.Align(s.Center)).Children(func() {
			a.petReleaseChip(label, tier)
			if len(reasons) == 0 {
				ui.Text("无亮点冗余，可直接放生").Style(s.FontSize(12), s.TextColor(a.pal.muted), s.LineHeight(1.4))
			}
		})
		if len(reasons) > 0 {
			ui.Row().Style(s.Width(s.Fill), s.Gap(5), s.Wrap(true), s.Margin(9, 0, 0, 0)).Children(func() {
				for _, reason := range reasons {
					a.petReleaseReason(reason)
				}
			})
		}
		listed := false
		for _, id := range a.releaseConfig.WhitelistSpeciesIDs {
			if id == pet.PetID {
				listed = true
				break
			}
		}
		buttonLabel := "本物种加入保护白名单"
		if listed {
			buttonLabel = "移出物种保护白名单"
		}
		ui.Row().Style(s.Width(s.Fill), s.Margin(10, 0, 0, 0), s.Align(s.Start)).Children(func() {
			b := motionButton().Style(s.Padding(6, 12), s.Radius(8), s.Background(a.pal.paper), s.BorderWidth(1), s.BorderColor(a.pal.line), s.Align(s.Center), s.Justify(s.Center), s.Hover(s.Background(a.pal.hover))).Children(func() {
				ui.Text(buttonLabel).Style(s.FontSize(12.5), s.TextColor(a.pal.ink), s.NoWrap(true))
			})
			b.OnClick(func() {
				a.toggleSpeciesWhitelist(pet.PetID)
				if a.petReleaseActive() {
					if verdict, ok := a.releaseVerdicts[pet.GUID]; !ok || !a.petsState.release[verdict.Tier] {
						a.clearPetReleaseFilter()
					}
				}
				a.invalidate()
			})
		})
	})
}

func (a *nativeApp) petReleaseChip(label, tier string) {
	bg := a.pal.surface
	fg := a.pal.muted
	switch tier {
	case "safe_release":
		bg = s.Hex("#e8f6ec")
		fg = s.Hex("#2c7a4b")
		if a.dark {
			bg = s.Hex("#1e3327")
			fg = s.Hex("#8fd6aa")
		}
	case "fodder_optional":
		bg = s.Hex("#fdf1da")
		fg = s.Hex("#8a5a14")
		if a.dark {
			bg = s.Hex("#3a2f1c")
			fg = s.Hex("#e9c07a")
		}
	case "value_protect":
		bg = s.Hex("#e9eefb")
		fg = s.Hex("#3a5a9c")
		if a.dark {
			bg = s.Hex("#222a3b")
			fg = s.Hex("#9fb8e8")
		}
	}
	ui.Row().Style(s.Padding(3, 10), s.Radius(999), s.Background(bg), s.Align(s.Center), s.Gap(6), s.NoShrink(true)).Children(func() {
		a.petReleaseDot(tier)
		ui.Text(label).Style(s.FontSize(12), s.FontWeight(s.Bold), s.NoWrap(true), s.TextColor(fg))
	})
}

// petReleaseReason 是 main .release-reason；weak 条件走虚线边框和 62% 透明度。
func (a *nativeApp) petReleaseReason(reason releaseReason) {
	text := reason.Text
	box := ui.Box().Style(s.Padding(2, 8), s.Radius(999), s.Background(a.pal.surface)).Children(func() {
		ui.Text(text).Style(s.FontSize(11), s.NoWrap(true), s.TextColor(a.pal.muted))
	})
	if reason.Weak {
		box.Style(s.Opacity(0.62))
		box.Draw(func(p *ui.Painter, r ui.Rect) {
			p.StrokeDashed(ui.Rect{X: r.X + 1, Y: r.Y + 1, W: r.W - 2, H: r.H - 2}, a.pal.line, r.H/2, 1)
		})
	}
}

func (a *nativeApp) petIndividualInfo(pet *nativePet, item *nativeCatalogItem) {
	a.petDetailHeading("个体资料")
	rows := []detailRow{
		{Label: "等级", Value: fmt.Sprintf("%d / 70", pet.Lv)},
		{Label: "总评", Value: fmt.Sprintf("%s · %s", petGradeLetter(pet.GradeRank), a.fmtCount(pet.Grade))},
		{Label: "突破阶段", Value: map[bool]string{true: fmt.Sprintf("%d 阶", pet.Rank), false: "未突破"}[pet.Rank > 0]},
		{Label: "天资皇冠", Value: petCrownName(pet.PetTalentID)},
		{Label: "小屋", Value: fallback(pet.BoxName, "未放入小屋")},
		{Label: "槽位", Value: map[bool]string{true: fmt.Sprintf("%d 号位", pet.BoxSlot), false: "—"}[pet.BoxSlot > 0]},
		{Label: "锁定", Value: map[bool]string{true: "已锁定", false: "否"}[pet.IsLock]},
	}
	if feature := a.petFeatureName(pet.FeatureID); feature != "" {
		rows = append(rows, detailRow{Label: "特性", Value: feature})
	}
	rows = append(rows, detailRow{Label: "好感度", Value: fmt.Sprintf("Lv.%d · 经验 %s", pet.FavorLV, a.fmtCount(pet.FavorVal))})
	if id := petHeroID(pet); id != "" {
		rows = append(rows, detailRow{Label: "出战角色", Value: a.petHeroName(pet)})
	}
	if pet.CatchItem > 0 {
		rows = append(rows, detailRow{Label: "星结卡", Value: a.petCatchName(pet.CatchItem)})
	}
	mountText := "不可骑乘"
	if pet.MountSpeed > 0 {
		mountText = a.fmtCount(pet.MountSpeed)
	} else if item != nil && item.Mount != nil {
		mountText = "导出未提供"
	}
	rows = append(rows, detailRow{Label: "骑乘速度", Value: mountText})
	if pet.RanchBlockID > 0 {
		rows = append(rows, detailRow{Label: "牧场派驻", Value: petRanchLocation(*pet)})
	}
	if pet.WorkBuildID > 0 || pet.WorkBuildGUID > 0 || pet.WorkBlockID > 0 {
		rows = append(rows, detailRow{Label: "驻扎建筑", Value: a.petBuildingLocation(*pet)})
	}
	a.petInfoGrid(rows)
}

func (a *nativeApp) petInfoGrid(rows []detailRow) {
	for i := 0; i < len(rows); i += 2 {
		ui.Row().Style(s.Width(s.Fill), s.Gap(12), s.Align(s.Start)).Children(func() {
			a.petInfoCell(rows[i])
			if i+1 < len(rows) {
				a.petInfoCell(rows[i+1])
			} else {
				ui.Box().Style(s.Grow(1))
			}
		})
	}
}

func (a *nativeApp) petInfoCell(row detailRow) {
	ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2), s.Padding(6, 0), s.BorderColor(a.pal.line), s.BorderWidth(0, 0, 1, 0)).Children(func() {
		ui.Text(row.Label).Style(s.FontSize(12), s.LineHeight(1.35), s.TextColor(a.pal.muted))
		ui.Text(fallback(row.Value, "—")).Style(s.FontSize(14), s.LineHeight(1.5), s.MaxLines(2))
	})
}

func (a *nativeApp) petSkillsSection(pet *nativePet) {
	skills := a.petActiveSkills(pet)
	if len(skills) == 0 {
		return
	}
	if !a.petDetailSection(fmt.Sprintf("技能（%d）", len(skills)), "skills") {
		return
	}
	a.petSectionBody(func() {
		ui.Column().Style(s.Width(s.Fill), s.Gap(5)).Children(func() {
			for _, skill := range skills {
				info := a.petSkillInfo(skill.SkillID)
				a.petSkillRow(info.Name, petElementName(info.Element), skill.SkillLV)
			}
		})
	})
}

type petSixItem struct {
	Attr     int
	Name     string
	Grade    string
	Value    float64
	Level    int
	Panel    float64
	HasPanel bool
}

func (a *nativeApp) petSixSection(pet *nativePet) {
	items := a.petSixItems(pet)
	if len(items) == 0 {
		return
	}
	title := "六维资质"
	for _, item := range items {
		if item.HasPanel {
			title = "六维面板"
			break
		}
	}
	if !a.petDetailSection(title, "six") {
		return
	}
	a.petSectionBody(func() {
		ui.Column().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
			for i := 0; i < len(items); i += 2 {
				ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Stretch)).Children(func() {
					a.petSixCard(items[i])
					if i+1 < len(items) {
						a.petSixCard(items[i+1])
					} else {
						ui.Box().Style(s.Grow(1))
					}
				})
			}
		})
	})
}

func (a *nativeApp) petSixItems(pet *nativePet) []petSixItem {
	order := map[string]int{"生命": 0, "攻击": 1, "防御": 2, "暴击率": 3, "破韧值": 4, "超限强度": 5}
	items := []petSixItem{}
	seen := map[int]bool{}
	for _, value := range pet.Comprehension {
		if seen[value.AttrID] {
			continue
		}
		seen[value.AttrID] = true
		panel, hasPanel := pet.Panel[strconv.Itoa(value.AttrID)]
		if panel == 0 {
			hasPanel = false
		}
		items = append(items, petSixItem{
			Attr:     value.AttrID,
			Name:     a.petSixName(value.AttrID),
			Grade:    petSixGradeLabel(value.Level),
			Value:    value.Value,
			Level:    value.Level,
			Panel:    panel,
			HasPanel: hasPanel,
		})
	}
	for attr, panel := range pet.Panel {
		id, err := strconv.Atoi(attr)
		if err != nil || seen[id] || panel == 0 {
			continue
		}
		seen[id] = true
		items = append(items, petSixItem{
			Attr:     id,
			Name:     a.petSixName(id),
			Panel:    panel,
			HasPanel: true,
		})
	}
	sort.SliceStable(items, func(i, j int) bool {
		left, lok := order[items[i].Name]
		right, rok := order[items[j].Name]
		if !lok {
			left = 99
		}
		if !rok {
			right = 99
		}
		if left != right {
			return left < right
		}
		return items[i].Attr < items[j].Attr
	})
	return items
}

func (a *nativeApp) petSixName(attr int) string {
	if a.pets != nil {
		if name := a.pets.SixDimNames[fmt.Sprint(attr)]; name != "" {
			return name
		}
	}
	return fmt.Sprintf("属性 #%d", attr)
}

func petSixGradeLabel(level int) string {
	if level <= 0 {
		return ""
	}
	return petSixGrade(level)
}

func (a *nativeApp) petSixCard(item petSixItem) {
	ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Background(a.pal.surface), s.Radius(9), s.Padding(8, 10), s.Gap(3)).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Baseline), s.Justify(s.SpaceBetween), s.Gap(4)).Children(func() {
			ui.Text(item.Name).Style(s.FontSize(11.5), s.TextColor(a.pal.muted), s.NoWrap(true))
			ui.Row().Style(s.Align(s.Baseline), s.Gap(3), s.NoShrink(true)).Children(func() {
				if item.Grade != "" {
					color := s.Hex("#466481")
					if a.dark {
						color = s.Hex("#a8bed7")
					}
					switch item.Grade {
					case "S", "SS", "SSS":
						color = s.Hex("#815414")
						if a.dark {
							color = s.Hex("#f0c476")
						}
					}
					ui.Text(item.Grade).Style(s.FontSize(13.5), s.FontWeight(s.Bold), s.TextColor(color), s.NoWrap(true))
				}
				value := panelTextFor(item.Name, item.Panel)
				if !item.HasPanel {
					value = statTextFor(item.Value)
				}
				ui.Text(value).Style(s.FontSize(13.5), s.FontWeight(s.Bold), s.TextColor(a.pal.ink), s.NoWrap(true))
			})
		})
		if item.HasPanel {
			ui.Text(fmt.Sprintf("资质 %s · Lv.%d", statTextFor(item.Value), item.Level)).Style(s.FontSize(10.5), s.TextColor(a.pal.muted), s.NoWrap(true))
		} else if item.Level > 0 {
			ui.Textf("Lv.%d", item.Level).Style(s.FontSize(10.5), s.TextColor(a.pal.muted), s.NoWrap(true))
		}
	})
}

func panelTextFor(name string, value float64) string {
	if name == "暴击率" {
		number := value
		if number > 100 {
			number /= 100
		}
		return trimDecimal(number, 2) + "%"
	}
	return formatInteger(value)
}

func statTextFor(value float64) string {
	if value == float64(int64(value)) {
		return formatInteger(value)
	}
	return trimDecimal(value, 2)
}

func formatInteger(value float64) string {
	return thousands(strconv.FormatInt(int64(math.Round(value)), 10))
}

func trimDecimal(value float64, digits int) string {
	text := strconv.FormatFloat(value, 'f', digits, 64)
	text = strings.TrimRight(strings.TrimRight(text, "0"), ".")
	if text == "" || text == "-" {
		return "0"
	}
	return text
}

func (a *nativeApp) petGenesSection(pet *nativePet) {
	mutations := a.petMutations(pet)
	if len(pet.Genes) == 0 && pet.MutationTimes <= 0 && len(mutations) == 0 {
		return
	}
	if !a.petDetailSection("词条", "genes") {
		return
	}
	a.petSectionBody(func() {
		if len(pet.Genes) > 0 {
			ui.Row().Style(s.Width(s.Fill), s.Gap(5), s.Wrap(true)).Children(func() {
				for _, gene := range pet.Genes {
					label := a.petGeneName(gene.GeneID)
					if gene.GeneLV > 0 {
						label += fmt.Sprintf(" Lv.%d", gene.GeneLV)
					}
					ui.Text(label).Style(s.FontSize(11), s.Padding(3, 7), s.Radius(6), s.Background(a.pal.surface), s.TextColor(a.pal.ink), s.NoWrap(true))
				}
			})
		}
		if pet.MutationTimes > 0 {
			ui.Textf("待使用异变次数 %d", pet.MutationTimes).Style(s.FontSize(12), s.TextColor(a.pal.muted), s.Margin(12, 0, 0, 0))
		}
		for _, text := range mutations {
			ui.Text(text).Style(s.FontSize(12), s.TextColor(a.pal.muted), s.Margin(8, 0, 0, 0))
		}
	})
}

func (a *nativeApp) petMutations(pet *nativePet) []string {
	records := []any{}
	switch value := pet.MutationInfo.(type) {
	case []any:
		records = value
	case map[string]any:
		records = append(records, value)
	}
	out := []string{}
	for _, raw := range records {
		record, ok := raw.(map[string]any)
		if !ok {
			continue
		}
		geneID := numberFromAny(record["gene_id"])
		if int(geneID) <= 0 {
			continue
		}
		pos := int(numberFromAny(record["pos"]))
		parts := []string{"待确认异变"}
		if pos > 0 {
			parts = append(parts, fmt.Sprintf("%d 号位", pos))
		}
		parts = append(parts, a.petGeneName(int(geneID)))
		out = append(out, strings.Join(parts, " · "))
	}
	return out
}

func numberFromAny(value any) float64 {
	switch number := value.(type) {
	case float64:
		return number
	case float32:
		return float64(number)
	case int:
		return float64(number)
	case int64:
		return float64(number)
	case jsonNumber:
		result, _ := strconv.ParseFloat(string(number), 64)
		return result
	}
	return 0
}

type jsonNumber string

func (a *nativeApp) petTalentsSection(pet *nativePet) {
	talents := make([]nativePetTalent, 0, len(pet.TalentIDs))
	for _, id := range pet.TalentIDs {
		if id <= 0 {
			continue
		}
		talents = append(talents, a.petTalent(id))
	}
	if len(talents) == 0 {
		return
	}
	if !a.petDetailSection("天赋", "talents") {
		return
	}
	a.petSectionBody(func() {
		ui.Column().Style(s.Width(s.Fill), s.Gap(7)).Children(func() {
			for _, talent := range talents {
				title := talent.Name
				if talent.Level > 0 {
					title += fmt.Sprintf(" Lv.%d", talent.Level)
				}
				ui.Column().Style(s.Width(s.Fill), s.Gap(2), s.BorderWidth(0, 0, 0, 2), s.BorderColor(a.pal.line), s.Padding(0, 0, 0, 8)).Children(func() {
					ui.Text(title).Style(s.FontSize(12), s.FontWeight(s.Bold))
					if talent.Desc != "" {
						ui.Text(talent.Desc).Style(s.FontSize(11), s.LineHeight(1.45), s.TextColor(a.pal.muted))
					}
				})
			}
		})
	})
}

func (a *nativeApp) petLaborSection(pet *nativePet, item *nativeCatalogItem) {
	if len(pet.Labor) == 0 {
		return
	}
	if !a.petDetailSection("家园工种", "labor") {
		return
	}
	a.petSectionBody(func() {
		ui.Column().Style(s.Width(s.Fill), s.Gap(7)).Children(func() {
			for _, labor := range pet.Labor {
				name := a.petLaborName(labor.LaborID)
				ui.Column().Style(s.Width(s.Fill), s.Gap(2)).Children(func() {
					ui.Row().Style(s.Width(s.Fill), s.Align(s.Baseline), s.Gap(8)).Children(func() {
						ui.Text(name).Style(s.FontSize(12), s.TextColor(a.pal.muted), s.Grow(1), s.NoWrap(true), s.Ellipsis(name))
						ui.Text(strconv.Itoa(labor.LaborGrade)).Style(s.FontSize(14), s.FontWeight(s.Bold))
					})
					parts := []string{}
					if item != nil {
						for _, entry := range item.Labor {
							if entry.Name == name {
								minVal, maxVal := a.adjustedLaborRange(entry.Min, entry.Max)
								parts = append(parts, fmt.Sprintf("图鉴 %s–%s", trimNumber(minVal), trimNumber(maxVal)))
								break
							}
						}
					}
					if satiety, ok := petLaborSatiety(labor); ok {
						parts = append(parts, fmt.Sprintf("饱食 %s/100", trimDecimal(satiety, 1)))
					}
					if len(parts) > 0 {
						ui.Text(strings.Join(parts, " · ")).Style(s.FontSize(11), s.TextColor(a.pal.muted))
					}
				})
			}
		})
	})
}

func petLaborSatiety(labor nativePetLabor) (float64, bool) {
	if labor.SatietyVal != 0 {
		return labor.SatietyVal, true
	}
	if labor.SatietyValue != 0 {
		return labor.SatietyValue, true
	}
	return 0, false
}

func (a *nativeApp) petEvolutionSection(item *nativeCatalogItem) {
	if item == nil {
		return
	}
	if !a.petDetailSection("进化路线", "evolution") {
		return
	}
	a.petSectionBody(func() {
		chain := a.evolutions[item.ID]
		if len(chain) < 2 {
			ui.Text("无进化路线（独立形态）").Style(s.FontSize(12), s.TextColor(a.pal.muted))
			return
		}
		ui.Column().Style(s.Width(s.Fill), s.Padding(8), s.Radius(11), s.Background(a.pal.surface), s.Gap(4)).Children(func() {
			for index, step := range chain {
				current := step.ID == item.ID
				target := a.catalogItemByID(step.ID)
				name := "未收录"
				stage := ""
				bg := a.pal.paper
				border := a.pal.line
				if current {
					bg = a.pal.accentSoft
					border = a.pal.accent
				}
				if target != nil {
					name = target.Name
					stage = firstFacet(target, "阶段")
				}
				node := ui.ButtonBase().Style(s.Width(s.Fill), s.Padding(6, 10), s.Radius(11), s.Background(bg), s.BorderWidth(1), s.BorderColor(border), s.Align(s.Stretch)).Children(func() {
					ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Center)).Children(func() {
						if target != nil {
							a.image(nativeCatalogArtPath(*target), 34, 34, nativeInitial(target.Name))
						} else {
							ui.Box().Style(s.Width(34), s.Height(34))
						}
						ui.Text(name).Style(s.FontSize(12), s.FontWeight(s.Bold), s.Grow(1), s.NoWrap(true), s.Ellipsis(name))
						if stage != "" {
							ui.Text(stage).Style(s.FontSize(10.5), s.TextColor(a.pal.muted), s.NoWrap(true))
						}
					})
				})
				if !current && target != nil {
					node.Style(ui.Animate(cardHoverMotion), s.Cursor(s.CursorPointer), s.Hover(s.Background(a.pal.hover), s.Translate(0, -1)))
					target := target
					node.OnClick(func() {
						a.setPage(nativePageCatalog)
						a.showCatalogDetails(target.ID)
						a.invalidate()
					})
				} else {
					node.Style(s.Cursor(s.CursorDefault))
				}
				if index == len(chain)-1 {
					continue
				}
				ui.Row().Style(s.Width(s.Fill), s.Justify(s.Center), s.Align(s.Center), s.Gap(6), s.Padding(1, 4)).Children(func() {
					ui.Text("↓").Style(s.FontSize(12), s.TextColor(a.pal.muted))
					if step.Level > 0 {
						ui.Textf("Lv.%d", step.Level).Style(s.FontSize(10), s.FontWeight(s.Bold), s.NoWrap(true), s.Padding(1, 6), s.Radius(999), s.BorderWidth(1), s.BorderColor(a.pal.line), s.Background(a.pal.paper))
					}
					if step.Material != "" {
						ui.Text(step.Material).Style(s.FontSize(10.5), s.TextColor(a.pal.muted), s.MaxLines(2))
					}
				})
			}
		})
	})
}

func (a *nativeApp) petSpeciesSection(item *nativeCatalogItem) {
	if item == nil {
		ui.Text("图鉴里还没有收录这只奇波，只显示导出文件中的字段。").Style(s.FontSize(12), s.TextColor(a.pal.muted), s.Margin(12, 0, 0, 0), s.LineHeight(1.5))
		return
	}
	if !a.petDetailSection("图鉴资料", "species") {
		return
	}
	a.petSectionBody(func() {
		ideal := []detailRow{
			{Label: "阶段", Value: nativeJoin(item.Facets["阶段"], " · ")},
			{Label: "种族", Value: nativeJoin(item.Facets["种族"], " · ")},
			{Label: "体型", Value: nativeJoin(item.Facets["体型"], " · ")},
			{Label: "牧场期望", Value: petRanchExpectation(item)},
		}
		for _, row := range ideal {
			ui.Row().Style(s.Width(s.Fill), s.Padding(6, 0), s.BorderColor(a.pal.line), s.BorderWidth(0, 0, 1, 0), s.Align(s.Start)).Children(func() {
				ui.Text(row.Label).Style(s.Width(75), s.NoShrink(true), s.FontSize(12), s.TextColor(a.pal.muted))
				ui.Text(fallback(row.Value, "—")).Style(s.FontSize(14), s.Grow(1), s.LineHeight(1.5))
			})
		}
	})
}

func petRanchExpectation(item *nativeCatalogItem) string {
	parts := make([]string, 0, len(item.Ranch))
	for _, ranch := range item.Ranch {
		parts = append(parts, fmt.Sprintf("%s %s/日", ranch.Name, trimNumber(ranch.ExpectedPerDay)))
	}
	return strings.Join(parts, " · ")
}

func (a *nativeApp) petDetailActions(item *nativeCatalogItem) {
	if item == nil {
		return
	}
	ui.Row().Style(s.Width(s.Fill), s.Margin(14, 0, 0, 0), s.Align(s.Start)).Children(func() {
		b := motionButton().Style(s.Padding(6, 12), s.Radius(8), s.Background(a.pal.paper), s.BorderWidth(1), s.BorderColor(a.pal.line), s.Align(s.Center), s.Justify(s.Center), s.Hover(s.Background(a.pal.hover))).Children(func() {
			ui.Text("查看物种图鉴").Style(s.FontSize(12.5), s.TextColor(a.pal.ink), s.NoWrap(true))
		})
		b.OnClick(func() {
			a.setPage(nativePageCatalog)
			a.showCatalogDetails(item.ID)
			a.invalidate()
		})
	})
}

// petDetailHeading 是 main .pet-section h4：13px、accent、上 14 下 7。
func (a *nativeApp) petDetailHeading(title string) {
	ui.Text(title).Style(s.FontSize(13), s.FontWeight(s.Bold), s.TextColor(a.pal.accent), s.Margin(14, 0, 7, 0))
}

// petDetailSection 是 main 的 collapsible summary；返回当前是否展开。
func (a *nativeApp) petDetailSection(title, key string) bool {
	open := a.petsState.sections[key]
	b := ui.ButtonBase().Style(s.Width(s.Fill), s.Height(28), s.Margin(14, 0, 0, 0), s.Background(s.Transparent), s.Align(s.Stretch)).Label("pet-section-" + key)
	b.Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center)).Children(func() {
			ui.Text(title).Style(s.FontSize(13), s.FontWeight(s.Bold), s.TextColor(a.pal.accent), s.Grow(1))
			angle := float32(45)
			if open {
				angle = 225
			}
			ui.Box().Style(ui.Animate(switchTrackMotion), s.Width(6), s.Height(6), s.Margin(0, 5, 0, 0), s.BorderWidth(0, 1.5, 1.5, 0), s.BorderColor(a.pal.accent), s.Rotate(angle))
		})
	})
	b.OnClick(func() {
		a.petsState.sections[key] = !open
		a.invalidate()
	})
	return open
}

func (a *nativeApp) petSectionBody(content func()) {
	ui.Column().Style(s.Width(s.Fill), s.Padding(7, 0, 0, 0)).Children(content)
}

func (a *nativeApp) petFeatureName(id int) string {
	if a.pets != nil {
		if feature, ok := a.pets.FeatureNames[fmt.Sprint(id)]; ok {
			return strings.TrimSpace(feature.Name)
		}
	}
	return ""
}

func petHeroID(pet *nativePet) string {
	id := strings.TrimSpace(fmt.Sprint(pet.HeroID))
	if id == "" || id == "0" || id == "<nil>" {
		return ""
	}
	return id
}

func petRanchLocation(pet nativePet) string {
	label := map[string]string{"harvest": "牧场采集", "product": "牧场产出"}[pet.RanchRole]
	if label == "" {
		label = "牧场"
	}
	parts := []string{label, fmt.Sprintf("区块 %d", pet.RanchBlockID)}
	if pet.RanchSlot > 0 {
		parts = append(parts, fmt.Sprintf("%d 号位", pet.RanchSlot))
	}
	return strings.Join(parts, " · ")
}

func (a *nativeApp) petBuildingLocation(pet nativePet) string {
	building := a.petBuildingName(pet.WorkBuildID)
	id := pet.WorkBuildID
	if id == 0 {
		id = pet.WorkBuildGUID
	}
	place := building
	if place == "" {
		if id > 0 {
			place = fmt.Sprintf("#%d", id)
		} else {
			place = "—"
		}
	}
	if building == "" && pet.WorkBlockID > 0 {
		place = fmt.Sprintf("%s · 区块 %d", place, pet.WorkBlockID)
	}
	return place
}
