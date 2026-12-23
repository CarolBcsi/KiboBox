package app

import (
	"fmt"
	"math"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func (a *nativeApp) guideHomesteadContent(owned map[int]int, columns int, cardWidth float32) {
	guide := a.guides.Homestead
	hasInventory := a.pets != nil && len(a.pets.Pets) > 0
	paragraph := "载入「我的奇波」数据后，可按工种评分和对口天赋推荐仓库个体。"
	if hasInventory {
		paragraph = "优先用存档配表换算基础效果，缺项用内置参考表。总效率按产出速度相对无派驻时的提升计算，计入该场景适用的天赋（评分缩时与天赋缩时乘算，双倍按期望计入），未计入心得、建筑加成和周期/耗时取整。返料和饱腹单列。"
	}
	paragraphs := []string{paragraph}
	if !hasInventory {
		paragraphs = append(paragraphs, guide.Summary)
	}
	a.guideOverview(guide.Title, paragraphs, nil)

	orderedJobs := guideOrderedItems(guide.Jobs, a.settings.GuideLaborOrder, func(job nativeHomesteadJob) int {
		return job.LaborID
	})
	currentOrder := make([]int, 0, len(orderedJobs))
	for _, job := range orderedJobs {
		currentOrder = append(currentOrder, job.LaborID)
	}
	cards := make([]func(), 0, len(orderedJobs))
	for _, job := range orderedJobs {
		job := job
		cards = append(cards, func() {
			a.guideJobCard(job, owned, hasInventory, currentOrder)
		})
	}
	a.guideGrid(cards, columns, cardWidth)
}

func (a *nativeApp) guideJobCard(job nativeHomesteadJob, owned map[int]int, hasInventory bool, currentOrder []int) {
	key := job.LaborID
	over := a.catalogState.guideDragOverLabor == key
	dragging := a.catalogState.guideDragLabor == key
	card := a.guideCardStyled(fmt.Sprintf("guide-labor-%d", key), false, over, dragging, func() {
		rangeText := a.adjustedLaborRangeText(job.Range)
		rangeTip := a.laborRangeTooltip(job.Range)
		a.guideCardHeadWithTip(job.Job, "", "评分 "+rangeText, rangeTip, false)
		if job.DeploymentNote != "" {
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center)).Children(func() {
				a.guideBadgeWithTip(job.DeploymentNote, job.DeploymentTip, true)
			})
		}
		if hasInventory {
			a.guideCandidates(job)
			a.guideJobReference(job, owned)
			return
		}
		a.guideKibos(job.Kibos, owned)
		a.guideReason(job.Reason)
	})
	guideBindSortableCard(card, key,
		func(k int, active bool) {
			if active {
				if a.catalogState.guideDragLabor == k {
					return
				}
				a.catalogState.guideDragLabor = k
			} else {
				if a.catalogState.guideDragLabor != k && a.catalogState.guideDragOverLabor == 0 {
					return
				}
				if a.catalogState.guideDragLabor == k {
					a.catalogState.guideDragLabor = 0
				}
				a.catalogState.guideDragOverLabor = 0
			}
			a.invalidate()
		},
		func(k int, in bool) {
			if in {
				if a.catalogState.guideDragOverLabor == k {
					return
				}
				a.catalogState.guideDragOverLabor = k
			} else {
				if a.catalogState.guideDragOverLabor != k {
					return
				}
				a.catalogState.guideDragOverLabor = 0
			}
			a.invalidate()
		},
		func(from, to int) {
			a.catalogState.guideDragLabor = 0
			a.catalogState.guideDragOverLabor = 0
			if next := guideSwapKey(currentOrder, from, to); len(next) > 0 {
				a.settings.GuideLaborOrder = next
				_ = (SettingsService{}).Save(a.settings)
			}
			a.invalidate()
		},
	)
}

// guideJobReference 是旧版的「物种参考」details，默认收起。
func (a *nativeApp) guideJobReference(job nativeHomesteadJob, owned map[int]int) {
	key := job.Job + "|reference"
	open := a.catalogState.guideOpen != nil && a.catalogState.guideOpen[key]
	angle := float32(-45)
	if open {
		angle = 45
	}
	head := ui.ButtonBase().Style(s.Padding(2, 6, 2, 2), s.Radius(6), s.Background(s.Transparent), s.Justify(s.Start), s.Align(s.Center), s.Hover(s.Background(a.pal.hover))).Children(func() {
		ui.Row().Style(s.Align(s.Center), s.Gap(6)).Children(func() {
			ui.Box().Style(s.Width(8), s.Height(8), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
				ui.Box().Style(ui.Animate(switchTrackMotion), s.Width(5), s.Height(5), s.BorderWidth(0, 1.5, 1.5, 0), s.BorderColor(a.pal.muted), s.Rotate(angle))
			})
			ui.Text("物种参考").Style(s.FontSize(12.5), s.TextColor(a.pal.muted))
		})
	})
	head.OnClick(func() {
		if a.catalogState.guideOpen == nil {
			a.catalogState.guideOpen = map[string]bool{}
		}
		a.catalogState.guideOpen[key] = !open
		a.invalidate()
	})
	if open {
		ui.Column().Style(s.Width(s.Fill), s.Gap(7), s.Margin(7, 0, 0, 0)).Children(func() {
			a.guideKibos(job.Kibos, owned)
			a.guideReason(job.Reason)
		})
	}
}

// guideCandidates ranks pets for the selected production target.
func (a *nativeApp) guideCandidates(job nativeHomesteadJob) {
	candidates := a.guideJobCandidates(job)
	if len(candidates) == 0 {
		a.guideReason("仓库暂无该工种的个体。")
		return
	}
	targets := job.OutputTargets
	if len(targets) == 0 {
		a.guideReason("暂无产出场景。")
		return
	}
	target := targets[0]
	targetID := job.DefaultOutputTarget
	if picked, ok := a.catalogState.guideTarget[job.LaborID]; ok {
		targetID = picked
	}
	for _, candidate := range targets {
		if candidate.ID == targetID {
			target = candidate
			break
		}
	}
	isKindling := job.LaborID == 1
	kindlingMode := a.guideKindlingMode()
	render := func(active nativeOutputTarget) {
		ranked := make([]guideCandidateOutput, 0, len(candidates))
		for _, candidate := range candidates {
			candidate.Talents = candidate.talentsForTarget(active.ID)
			output := a.guideOutput(candidate, active.ID, active.Field)
			refundLevel := 0
			if isKindling {
				for _, talent := range candidate.Talents {
					if talent.Effect != nil && talent.Effect.Kind == "refund" && talent.Level > refundLevel {
						refundLevel = talent.Level
					}
				}
			}
			ranked = append(ranked, guideCandidateOutput{Candidate: candidate, Output: output, RefundLevel: refundLevel})
		}
		sort.SliceStable(ranked, func(i, j int) bool {
			left, right := ranked[i], ranked[j]
			if isKindling && kindlingMode == guideKindlingSortRefund {
				// 返料优先：先按返料天赋等级分层（Lv.3 > Lv.2 > Lv.1 > 无），
				// 同层再按工种评分从高到低；总效率仍按当前算法展示，不参与此模式排序。
				if left.RefundLevel != right.RefundLevel {
					return left.RefundLevel > right.RefundLevel
				}
				if left.Candidate.Grade != right.Candidate.Grade {
					return left.Candidate.Grade > right.Candidate.Grade
				}
				return false
			}
			leftOutput, rightOutput := left.Output, right.Output
			if leftOutput.HasTotal != rightOutput.HasTotal {
				return leftOutput.HasTotal
			}
			return leftOutput.Total > rightOutput.Total
		})
		limit := job.RecommendationCount
		if limit <= 0 {
			limit = 3
		}
		limit = min(limit, len(ranked))
		ui.Column().Style(s.Width(s.Fill), s.Gap(5)).Children(func() {
			for _, row := range ranked[:limit] {
				a.guideCandidateRow(row)
			}
		})
	}

	if len(targets) == 1 {
		ui.Column().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
			if isKindling {
				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(8)).Children(func() {
					ui.Text(targets[0].Label).Style(s.FontSize(12.5), s.TextColor(a.pal.muted))
					a.guideKindlingSortMenu(kindlingMode)
				})
			} else {
				ui.Text(targets[0].Label).Style(s.FontSize(12.5), s.TextColor(a.pal.muted))
			}
			render(targets[0])
		})
		return
	}

	labels := make([]string, 0, len(targets))
	for _, target := range targets {
		labels = append(labels, target.Label)
	}
	ui.Column().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
		ui.Row().Style(s.Width(s.Fill)).Children(func() {
			a.petSelectMenu(target.Label, labels, petSelectConfig{
				Width: petSelectButtonWidth(target.Label, 13, 11, 62, 0),
				Label: job.Job + "产出场景",
				Key:   "catalog:guide:target:" + strconv.Itoa(job.LaborID),
			}, func(picked string) {
				for _, candidate := range targets {
					if candidate.Label != picked {
						continue
					}
					if a.catalogState.guideTarget == nil {
						a.catalogState.guideTarget = map[int]int{}
					}
					a.catalogState.guideTarget[job.LaborID] = candidate.ID
					a.invalidate()
					break
				}
			})
		})
		render(target)
	})
}

type guideCandidate struct {
	Pet     nativePet
	Grade   int
	Talents []guideTalent
}

type guideTalent struct {
	Name     string
	Desc     string
	Level    int
	TargetID int
	Effect   *guideTalentEffect
}

type guideTalentEffect struct {
	Kind    string
	Label   string
	Percent float64
	Seconds int
}

type guideOutput struct {
	Base     float64
	Total    float64
	Label    string
	RateInfo string
	TotalTip string
	HasBase  bool
	HasTotal bool
}

type guideCandidateOutput struct {
	Candidate   guideCandidate
	Output      guideOutput
	RefundLevel int
}

const (
	guideKindlingSortRefund     = "refund"
	guideKindlingSortEfficiency = "efficiency"
)

func (a *nativeApp) guideKindlingMode() string {
	if a.catalogState.guideKindlingMode == guideKindlingSortEfficiency {
		return guideKindlingSortEfficiency
	}
	return guideKindlingSortRefund
}

func (a *nativeApp) guideKindlingSortMenu(mode string) {
	current := "返料"
	if mode == guideKindlingSortEfficiency {
		current = "效率"
	}
	a.petSelectMenu(current, []string{"返料", "效率"}, petSelectConfig{
		Width: petSelectButtonWidth(current, 13, 11, 62, 0),
		Label: "燃火排序",
		Key:   "catalog:guide:kindling-sort:1",
	}, func(picked string) {
		if picked == "效率" {
			a.catalogState.guideKindlingMode = guideKindlingSortEfficiency
		} else {
			a.catalogState.guideKindlingMode = guideKindlingSortRefund
		}
		a.invalidate()
	})
}

var (
	guidePercentPattern      = regexp.MustCompile(`(\d+(?:\.\d+)?)\s*[%％]`)
	guideHatchSecondsPattern = regexp.MustCompile(`孵化时间\s*[-−－]\s*(\d+)\s*秒`)
)

const (
	guidePastureTarget       = 3001
	guideHatchingTarget      = 4002
	guideHatchingBaseSeconds = 5 * 60 * 60
)

func parseGuideTalentEffect(desc string) *guideTalentEffect {
	if match := guideHatchSecondsPattern.FindStringSubmatch(desc); match != nil {
		if seconds, err := strconv.Atoi(match[1]); err == nil && seconds > 0 {
			return &guideTalentEffect{Kind: "hatchSeconds", Label: "孵化 −", Seconds: seconds}
		}
	}
	match := guidePercentPattern.FindStringSubmatch(desc)
	if match == nil {
		return nil
	}
	percent, err := strconv.ParseFloat(match[1], 64)
	if err != nil {
		return nil
	}
	kind := ""
	label := ""
	switch {
	case strings.Contains(desc, "返还"):
		kind, label = "refund", "返料"
	case strings.Contains(desc, "双倍产物") || (strings.Contains(desc, "产物") && strings.Contains(desc, "翻倍")):
		kind, label = "double", "双倍"
	case strings.Contains(desc, "饱腹值消耗"):
		kind, label = "satiety", "饱腹消耗 −"
	case strings.Contains(desc, "所需时间") || strings.Contains(desc, "间隔时间"):
		kind, label = "time", "耗时 −"
	}
	if kind == "" {
		return nil
	}
	return &guideTalentEffect{Kind: kind, Label: label, Percent: percent}
}

func (a *nativeApp) guideJobCandidates(job nativeHomesteadJob) []guideCandidate {
	if a.pets == nil {
		return nil
	}
	out := []guideCandidate{}
	for _, pet := range a.pets.Pets {
		grade := 0
		for _, labor := range pet.Labor {
			if labor.LaborID == job.LaborID {
				grade = labor.LaborGrade
				break
			}
		}
		if grade <= 0 {
			continue
		}
		talents := []guideTalent{}
		for _, raw := range pet.TalentIDs {
			talent, ok := a.pets.HomeTalents[strconv.FormatInt(raw, 10)]
			if !ok || talent.Level <= 0 {
				continue
			}
			family := int(raw / 10000)
			laborID, targetID := petTalentLaborID(raw), family
			switch family {
			case 5001:
				// 促进孵化是全局天赋，在孵化桩比较个体时计入。
				laborID, targetID = 9, guideHatchingTarget
			case 2005:
				targetID = int(raw / 100)
			}
			if laborID != job.LaborID {
				continue
			}
			talents = append(talents, guideTalent{
				Name:     talent.Name,
				Desc:     talent.Desc,
				Level:    talent.Level,
				TargetID: targetID,
				Effect:   parseGuideTalentEffect(talent.Desc),
			})
		}
		sort.SliceStable(talents, func(i, j int) bool { return talents[i].Level > talents[j].Level })
		out = append(out, guideCandidate{Pet: pet, Grade: grade, Talents: talents})
	}
	sort.SliceStable(out, func(i, j int) bool {
		left, right := out[i], out[j]
		if left.Grade != right.Grade {
			return left.Grade > right.Grade
		}
		if left.Pet.Grade != right.Pet.Grade {
			return left.Pet.Grade > right.Pet.Grade
		}
		if left.Pet.BoxIndex != right.Pet.BoxIndex {
			return left.Pet.BoxIndex < right.Pet.BoxIndex
		}
		return left.Pet.BoxSlot < right.Pet.BoxSlot
	})
	return out
}

func (candidate guideCandidate) talentsForTarget(target int) []guideTalent {
	// 牧场采收没有对口天赋，只看照料评分。
	if target == guidePastureTarget {
		return nil
	}
	var talents []guideTalent
	for _, talent := range candidate.Talents {
		if talent.TargetID == target {
			talents = append(talents, talent)
		}
	}
	return talents
}

// guideOutput 将场景对应的评分和天赋换算为单位时间的预计产出。
func (a *nativeApp) guideOutput(candidate guideCandidate, target int, field string) guideOutput {
	out := guideOutput{}
	raw := -1
	source := ""
	if a.pets != nil {
		if byField, ok := a.pets.LaborEfficiency[strconv.Itoa(candidate.Grade)]; ok {
			if value, ok := byField[field]; ok && value >= 0 && value < 10000 {
				raw = value
				source = "存档配表"
			}
		}
	}
	if raw < 0 && a.outputRates != nil {
		if values, ok := a.outputRates.BasisPointsByScore[field]; ok && candidate.Grade > 0 && candidate.Grade <= len(values) {
			raw = values[candidate.Grade-1]
			source = "内置参考表"
		}
	}
	hasRate := raw >= 0 && raw < 10000
	if hasRate {
		out.RateInfo = fmt.Sprintf("%s = %d · %.2f%%（%s）", field, raw, float64(raw)/100, source)
	}
	if field != "maturity" && !hasRate {
		return out
	}
	scoreEffect := float64(raw) / 10000
	if field == "SeedRecycle" || field == "SeedHarvest" {
		out.Total = scoreEffect
		out.HasTotal = true
		if field == "SeedRecycle" {
			out.Label = "省种概率 +"
		} else {
			out.Label = "获种概率 +"
		}
		return out
	}

	baseTime := 1 - scoreEffect
	if field == "maturity" {
		baseTime = 1
	} else {
		out.Base = 1/baseTime - 1
		out.HasBase = true
	}

	out.Label = "总效率 +"
	if field == "PastureTimeReduct" {
		// 牧场采收没有天赋加成，总效率直接等于照料评分换算结果。
		if baseTime > 0 {
			out.Total = out.Base
			out.HasTotal = true
			out.TotalTip = "牧场采收无天赋加成，总效率仅按照料评分换算"
		}
		return out
	}

	timeReduction := 0.0
	doubleChance := 0.0
	hatchSeconds := 0
	for _, talent := range candidate.Talents {
		if talent.Effect == nil || target != talent.TargetID {
			continue
		}
		rate := talent.Effect.Percent / 100
		switch talent.Effect.Kind {
		case "time":
			if rate < 1 {
				timeReduction = max(timeReduction, rate)
			}
		case "double":
			if rate <= 1 {
				doubleChance = max(doubleChance, rate)
			}
		case "hatchSeconds":
			hatchSeconds = max(hatchSeconds, talent.Effect.Seconds)
		}
	}

	remaining := baseTime * (1 - timeReduction)
	switch field {
	case "EggTimeReduct":
		seconds := float64(guideHatchingBaseSeconds)*baseTime - float64(hatchSeconds)
		remaining = seconds / guideHatchingBaseSeconds
		if seconds > 0 {
			rounded := int(math.Round(seconds))
			out.TotalTip = fmt.Sprintf("5 小时基准 · 预计孵化 %d 小时 %02d 分 %02d 秒 · 按本个体天赋计算",
				rounded/3600, rounded/60%60, rounded%60)
		}
	case "WaterTimeReduct":
		// 浇水评分和浇水先锋都是对成熟时间的直接减免。
		remaining = baseTime - timeReduction
	case "AccessoryTimeReduct":
		if timeReduction > 0 {
			out.TotalTip = "锻造先锋按生产耗时乘算估算：在评分缩短后的剩余时间上应用；未计入心得、建筑加成和 1 秒保底"
		}
	case "maturity":
		out.Label = "成熟效率 +"
	}
	if out.TotalTip == "" {
		scale := "(1+双倍)"
		if doubleChance <= 0 {
			scale = "1"
		}
		formula := scale + "÷((1-评分缩时)×(1-天赋缩时))−1"
		rounding := "采集周期取整"
		switch field {
		case "TimeReduct":
			formula = scale + "÷((1-评分缩时)×(1-天赋缩时))−1"
			rounding = "制作耗时取整（最低 1 秒）"
		case "WaterTimeReduct":
			formula = scale + "÷(1-评分缩时−天赋缩时)−1"
			rounding = "作物成熟时间取整"
		case "maturity":
			rounding = "成熟时间取整"
		}
		detail := fmt.Sprintf("评分缩时 %.2f%%", scoreEffect*100)
		if timeReduction > 0 {
			detail += fmt.Sprintf("，天赋缩时 %g%%", timeReduction*100)
		}
		if doubleChance > 0 {
			detail += fmt.Sprintf("，双倍产出 %g%%", doubleChance*100)
		}
		out.TotalTip = fmt.Sprintf("总效率 = %s；%s；未计入心得、建筑加成和%s", formula, detail, rounding)
	}
	if remaining > 0 {
		out.Total = (1+doubleChance)/remaining - 1
		out.HasTotal = true
	}
	return out
}

func (a *nativeApp) guideCandidateRow(row guideCandidateOutput) {
	candidate := row.Candidate
	pet := candidate.Pet
	name := strings.TrimSpace(pet.Name)
	item := a.catalogItemByID(strconv.Itoa(pet.PetID))
	if name == "" && item != nil {
		name = item.Name
	}
	if name == "" {
		name = fmt.Sprintf("物种 %d", pet.PetID)
	}
	house := strings.TrimSpace(pet.BoxName)
	if house == "" && pet.BoxIndex > 0 {
		house = fmt.Sprintf("奇波小屋%d号", pet.BoxIndex)
	}
	location := house
	if location == "" {
		location = "未放入小屋"
	}
	if pet.BoxSlot > 0 {
		location += fmt.Sprintf(" · %d 号位", pet.BoxSlot)
	}
	building := ""
	if a.pets != nil {
		building = a.pets.BuildNames[strconv.FormatInt(pet.WorkBuildID, 10)]
	}
	if building == "" {
		if pet.RanchBlockID > 0 {
			building = "牧场"
		} else if pet.WorkBuildID > 0 || pet.InHomeHub {
			building = "劳作"
		}
	}
	if building != "" {
		location += " · " + building
	}
	species := ""
	if item != nil && item.Name != name {
		species = item.Name
	}
	if species != "" {
		location = species + " · " + location
	}

	totalText := "效果待核"
	if row.Output.HasTotal {
		totalText = row.Output.Label + trimNumber(row.Output.Total*100) + "%"
	}
	scoreText := fmt.Sprintf("评分 %d", candidate.Grade)
	scoreTip := row.Output.RateInfo
	if row.Output.HasBase {
		// 基础百分比与总效率一样保留实际精度，避免截成整数后与总效率
		// 反算结果对不上（例如 32.56% 截成 32% 后乘 0.9 得不到 47.28%）。
		scoreText += fmt.Sprintf(" · 基础 +%s%%", trimNumber(row.Output.Base*100))
		if scoreTip != "" {
			scoreTip += " · "
		}
		scoreTip += fmt.Sprintf("基础效率 +%.2f%%", row.Output.Base*100)
	}

	button := ui.ButtonBase().Style(s.Width(s.Fill), s.Padding(7, 9), s.Radius(9), s.Background(a.pal.surface), s.BorderWidth(1), s.BorderColor(s.Transparent), s.Align(s.Start), s.Gap(7), s.Hover(s.BorderColor(a.pal.accent), s.Background(a.pal.accentSoft))).Children(func() {
		ui.Box().Style(s.Width(32), s.Height(34)).Children(func() {
			a.petArtElement(&pet, 32, false)
		})
		ui.Column().Style(s.Grow(1), s.Gap(3)).Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.Align(s.End), s.Justify(s.SpaceBetween), s.Gap(7)).Children(func() {
				ui.Text(name).Style(s.FontSize(13), s.FontWeight(s.Bold), s.Grow(1), s.Ellipsis(name))
				ui.Column().Style(s.Gap(0), s.Align(s.End)).Children(func() {
					ui.Text(totalText).Style(s.FontSize(13), s.FontWeight(s.Bold), s.NoWrap(true)).Tooltip(row.Output.TotalTip)
					ui.Text(scoreText).Style(s.FontSize(11), s.TextColor(a.pal.muted), s.NoWrap(true)).Tooltip(scoreTip)
				})
			})
			ui.Text(location).Style(s.FontSize(11.5), s.TextColor(a.pal.muted), s.NoWrap(true), s.Ellipsis(location))
			if len(candidate.Talents) > 0 {
				ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Gap(4)).Children(func() {
					for _, talent := range candidate.Talents {
						text := fmt.Sprintf("%s Lv.%d", talent.Name, talent.Level)
						if talent.Effect != nil && talent.Effect.Seconds > 0 {
							text += fmt.Sprintf(" · %s %d 秒", talent.Effect.Label, talent.Effect.Seconds)
						} else if talent.Effect != nil {
							text += fmt.Sprintf(" · %s %g%%", talent.Effect.Label, talent.Effect.Percent)
						}
						ui.Text(text).Style(s.FontSize(10.5), s.FontWeight(s.Bold), s.TextColor(a.pal.success), s.NoWrap(true), s.Padding(1, 5), s.Radius(5), s.Background(a.pal.successSoft)).Tooltip(talent.Desc)
					}
				})
			}
		})
	})
	button.OnClick(func() {
		a.jumpToPetGUID(pet.GUID)
	})
}

// jumpToPetGUID keeps compatible filters when opening a recommendation.
func (a *nativeApp) jumpToPetGUID(guid string) {
	if guid == "" || a.pets == nil {
		return
	}
	index := slices.IndexFunc(a.pets.Pets, func(pet nativePet) bool { return pet.GUID == guid })
	if index < 0 {
		return
	}

	pet := a.pets.Pets[index]
	state := &a.petsState
	state.tab = 0
	state.query = ""
	state.assignments = map[string]bool{}
	delete(state.filter.Values, "元素")
	if len(state.release) > 0 {
		if tier, _, _ := a.petRelease(pet); !state.release[tier] {
			state.release = map[string]bool{}
		}
	}
	if !a.petMatchesFilter(pet) {
		state.filter = newFilterState()
	}
	state.box = ""
	state.boxReady = true
	if box, ok := a.petBoxInfoByName(pet.BoxName); ok {
		state.box = box.Name
		if a.petCardsShowEmptySlots() {
			slots, _ := a.petSlotLayout(box)
			if pet.BoxSlot < 1 || pet.BoxSlot > len(slots) || slots[pet.BoxSlot-1] == nil || slots[pet.BoxSlot-1].GUID != guid {
				// The export can't place this pet in the slot grid. Show all
				// houses in card view so the pet card and details remain visible.
				state.box = ""
			}
		}
	}
	state.detailOpen = true
	state.revealGUID = guid
	a.setPetSelection(guid)
	a.scrollState("page:pets").ScrollTo(0, 0)
	a.setPage(nativePagePets)
	a.invalidate()
}
