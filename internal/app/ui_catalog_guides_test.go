package app

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func TestGuideRecommendationLocatesPetInItsHouse(t *testing.T) {
	for _, mode := range []struct {
		name      string
		showEmpty bool
	}{
		{"slots", true},
		{"cards", false},
	} {
		t.Run(mode.name, func(t *testing.T) {
			t.Setenv("LOCALAPPDATA", t.TempDir())
			app := newNativeApp(buildInfo{}, false)
			app.page.Set(nativePageCatalog)
			app.catalogState.subview = 2
			app.releaseConfig.ShowEmptyPetSlots = mode.showEmpty

			guides, err := loadNativeHomesteadGuides()
			if err != nil {
				t.Fatal(err)
			}
			var mining nativeHomesteadJob
			for _, job := range guides.Homestead.Jobs {
				if job.Job == "采矿" {
					mining = job
					break
				}
			}
			app.guides = &nativeHomesteadGuides{Homestead: nativeHomesteadGuide{
				Title: "劳作推荐", Jobs: []nativeHomesteadJob{mining},
			}}
			app.pets = &nativePetExport{
				Boxes: []nativePetBox{
					{Index: 1, Name: "其他小屋", Limit: 30},
					{Index: 2, Name: "采矿小屋", Limit: 30},
				},
				LaborEfficiency: map[string]map[string]int{
					"50": {mining.OutputTargets[0].Field: 1500},
				},
			}
			for slot := 1; slot <= 30; slot++ {
				pet := nativePet{
					GUID: fmt.Sprintf("pet-%02d", slot), Name: fmt.Sprintf("奇波%02d", slot),
					BoxIndex: 2, BoxName: "采矿小屋", BoxSlot: slot,
				}
				if slot >= 25 {
					pet.Labor = []nativePetLabor{{LaborID: mining.LaborID, LaborGrade: 50}}
				}
				app.pets.Pets = append(app.pets.Pets, pet)
			}

			const testW, testH = 1200, 900
			tt := ui.NewTester(app.view, testW, testH)
			tt.Frame()
			if _, ok := tt.Find("奇波30"); ok {
				t.Fatal("mining showed more than five recommendations")
			}
			if _, ok := tt.Find("奇波29"); !ok {
				t.Fatal("fifth mining recommendation is missing")
			}
			score, ok := tt.Find("评分 50 · 基础 +17.65%")
			if !ok {
				t.Fatal("base efficiency score is missing")
			}
			tt.MoveTo(ui.Point{X: score.X + score.W/2, Y: score.Y + score.H/2})
			tt.Advance(time.Second)
			tt.Frame()
			if _, ok := tt.Find(fmt.Sprintf("%s = 1500 · 15.00%%（存档配表） · 基础效率 +17.65%%",
				mining.OutputTargets[0].Field)); !ok {
				t.Fatal("score tooltip did not show source and exact base efficiency")
			}

			if err := tt.Click("奇波29"); err != nil {
				t.Fatal(err)
			}
			tt.Advance(time.Second)
			tt.Frame()
			if app.page.Peek() != nativePagePets || app.petsState.box != "采矿小屋" ||
				app.petsState.selected != "pet-29" || !app.petsState.detailOpen {
				t.Fatalf("jump selected %q in %q", app.petsState.selected, app.petsState.box)
			}
			label := "奇波29"
			if mode.showEmpty {
				label = "29 号位 · 奇波29"
			}
			rect, ok := tt.Find(label)
			if !ok || rect.Y < topBarHeight || rect.Y+rect.H > testH {
				t.Fatalf("target %q not scrolled into view: %+v, found=%v", label, rect, ok)
			}
		})
	}
}

func TestGuideTargetDefaultsAndKeepsScroll(t *testing.T) {
	app := newNativeApp(buildInfo{}, false)
	app.page.Set(nativePageCatalog)
	app.catalogState.subview = 2
	guides, err := loadNativeHomesteadGuides()
	if err != nil {
		t.Fatal(err)
	}
	app.guides = guides

	var labor []nativePetLabor
	for _, job := range guides.Homestead.Jobs {
		labor = append(labor, nativePetLabor{LaborID: job.LaborID, LaborGrade: 50})
	}
	app.pets = &nativePetExport{LaborEfficiency: map[string]map[string]int{
		"50": {"EggTimeReduct": 1500, "GatherTimeReduct": 1000, "SeedRecycle": 2000},
	}}
	for i := range 5 {
		app.pets.Pets = append(app.pets.Pets, nativePet{
			GUID: fmt.Sprintf("worker-%d", i), Name: fmt.Sprintf("工种奇波%d", i), Labor: labor,
		})
	}
	tt := ui.NewTester(app.view, 1300, 730)
	tt.Frame()

	click := func(label string) {
		t.Helper()
		if err := tt.Click(label); err != nil {
			t.Fatalf("click %q: %v", label, err)
		}
		tt.Advance(400 * time.Millisecond)
		tt.Frame()
	}

	if _, ok := tt.Find("孵化桩 · 5 小时基准"); !ok {
		t.Fatal("care did not start on the hatching post")
	}
	click("照料产出场景")
	click("投食点")
	if _, ok := tt.Find("投食点"); !ok {
		t.Fatal("could not override the default care target")
	}

	scroll := app.scrollState("catalog:guide:labor")
	scroll.ScrollTo(0, math.MaxFloat32)
	tt.Frame()
	before := scroll.Y()
	if before <= 0 || before != scroll.MaxY() {
		t.Fatalf("guide did not reach the bottom: %.1f / %.1f", before, scroll.MaxY())
	}
	if _, ok := tt.Find("种植后 · 成熟阶段"); !ok {
		t.Fatal("farming did not start on the maturity stage")
	}
	for _, target := range []struct {
		label string
		id    int
	}{
		{"播种 · 节省种子", 1011},
		{"种植后 · 成熟阶段", 1001},
	} {
		before = scroll.Y()
		click("耕作产出场景")
		if scroll.Y() != before {
			t.Fatalf("opening the target list moved the guide from %.1f to %.1f", before, scroll.Y())
		}
		click(target.label)
		if got := app.catalogState.guideTarget[5]; got != target.id {
			t.Fatalf("selected farming target %d, want %d", got, target.id)
		}
		expected := min(before, scroll.MaxY())
		if scroll.Y() <= 0 || math.Abs(float64(scroll.Y()-expected)) > 1 {
			t.Fatalf("switching farming targets moved the guide from %.1f to %.1f, expected %.1f", before, scroll.Y(), expected)
		}
	}
	if got := app.catalogState.guideTarget[9]; got != 2004 {
		t.Fatalf("farming change replaced the chosen care target: %d", got)
	}
}

func TestGuideOutputUsesMatchingTalentAndWorkRules(t *testing.T) {
	guides, err := loadNativeHomesteadGuides()
	if err != nil {
		t.Fatal(err)
	}
	app := &nativeApp{pets: &nativePetExport{
		LaborEfficiency: map[string]map[string]int{
			"69": {
				"EggTimeReduct": 6247, "GatherTimeReduct": 2208, "PastureTimeReduct": 2208,
				"TimeReduct": 6900, "AccessoryTimeReduct": 6603, "WaterTimeReduct": 1125,
				"SeedRecycle": 1411, "SeedHarvest": 1411,
			},
		},
		HomeTalents: map[string]nativePetTalent{},
	}}
	pet := nativePet{}
	for _, job := range guides.Homestead.Jobs {
		pet.Labor = append(pet.Labor, nativePetLabor{LaborID: job.LaborID, LaborGrade: 69})
	}
	for id, talent := range map[int64]nativePetTalent{
		50010220: {Name: "促进孵化", Level: 2, Desc: "所有奇波蛋孵化时间-1350秒。"},
		20040130: {Level: 3, Desc: "派驻于投食点时，产出间隔时间-10%。"},
		20040210: {Level: 1, Desc: "派驻于投食点时，每次狩猎成功，3%概率获得双倍产物。"},
		20030130: {Level: 3, Desc: "派驻于矿场时，开采间隔时间-10%。"},
		20010230: {Level: 3, Desc: "派驻于林果园时，每次采伐成功，10%概率获得双倍产物。"},
		20050330: {Level: 3, Desc: "元素祭坛水元素产物10%概率翻倍。"},
		30030130: {Level: 3, Desc: "派驻于熔炉、熔炼铺时，加工所需时间-10%。"},
		30030230: {Level: 3, Desc: "加工完成后，2%概率返还一个基础材料。"},
		30040230: {Level: 3, Desc: "派驻于制革台、制革铺时，加工所需时间-10%。"},
		80080130: {Level: 3, Desc: "派驻锻造铺时，加工所需时间-10%。"},
		10020330: {Level: 3, Desc: "浇灌作物后，作物成熟所需时间-10%。"},
		10010330: {Level: 3, Desc: "种植作物时，作物成熟所需时间-10%。"},
	} {
		pet.TalentIDs = append(pet.TalentIDs, id)
		app.pets.HomeTalents[strconv.FormatInt(id, 10)] = talent
	}
	app.pets.Pets = []nativePet{pet}
	candidates := map[int]guideCandidate{}
	for _, job := range guides.Homestead.Jobs {
		candidates[job.LaborID] = app.guideJobCandidates(job)[0]
	}
	if got := candidates[9].talentsForTarget(guideHatchingTarget); len(got) != 1 || got[0].Name != "促进孵化" {
		t.Fatalf("孵化桩天赋 = %+v", got)
	}

	for _, tt := range []struct {
		name   string
		labor  int
		target int
		field  string
		want   float64
	}{
		{"孵化桩", 9, guideHatchingTarget, "EggTimeReduct", 18000.0/5405.4 - 1},
		{"投食点", 9, 2004, "GatherTimeReduct", 1.03/(.7792*.9) - 1},
		{"牧场采收", 9, 3001, "PastureTimeReduct", 1/.7792 - 1},
		{"采矿", 7, 2003, "GatherTimeReduct", 1/(.7792*.9) - 1},
		{"伐木", 3, 2001, "GatherTimeReduct", 1.1/.7792 - 1},
		{"水元素祭坛", 4, 200503, "GatherTimeReduct", 1.1/.7792 - 1},
		{"暗元素祭坛", 4, 200501, "GatherTimeReduct", 1/.7792 - 1},
		{"燃火", 1, 3003, "TimeReduct", 1/(.31*.9) - 1},
		{"制革", 2, 3004, "TimeReduct", 1/(.31*.9) - 1},
		{"纺织", 2, 3007, "TimeReduct", 1/.31 - 1},
		{"锻造", 11, 8008, "AccessoryTimeReduct", 1/(.3397*.9) - 1},
		{"浇水", 6, 1002, "WaterTimeReduct", 1/(.8875-.1) - 1},
		{"成熟阶段", 5, 1001, "maturity", 1/.9 - 1},
		{"节省种子", 5, 1011, "SeedRecycle", .1411},
		{"获得种子", 5, 1037, "SeedHarvest", .1411},
	} {
		t.Run(tt.name, func(t *testing.T) {
			result := app.guideOutput(candidates[tt.labor], tt.target, tt.field)
			if !result.HasTotal || math.Abs(result.Total-tt.want) > 1e-9 {
				t.Fatalf("guideOutput total = %v, want %v", result, tt.want)
			}
		})
	}
	withoutTalent := app.guideOutput(guideCandidate{Grade: 69}, guideHatchingTarget, "EggTimeReduct")
	if !withoutTalent.HasTotal || math.Abs(withoutTalent.Total-(1/.3753-1)) > 1e-9 {
		t.Fatalf("孵化桩无天赋时的效率 = %+v", withoutTalent)
	}
	pastureWithTalent := candidates[9]
	pastureWithTalent.Talents = append(pastureWithTalent.Talents, guideTalent{
		Name: "假设牧场天赋", Level: 3, TargetID: guidePastureTarget,
		Effect: &guideTalentEffect{Kind: "time", Label: "耗时 −", Percent: 10},
	})
	if got := pastureWithTalent.talentsForTarget(guidePastureTarget); len(got) != 0 {
		t.Fatalf("牧场采收不应保留天赋：%v", got)
	}
	pastureResult := app.guideOutput(pastureWithTalent, guidePastureTarget, "PastureTimeReduct")
	if !pastureResult.HasTotal || !pastureResult.HasBase || math.Abs(pastureResult.Total-(1/.7792-1)) > 1e-9 {
		t.Fatalf("牧场采收应忽略天赋并保留总效率：%v", pastureResult)
	}
}

func TestGuideMiningEfficiencyFormula(t *testing.T) {
	app := &nativeApp{pets: &nativePetExport{
		LaborEfficiency: map[string]map[string]int{
			"77": {"GatherTimeReduct": 2456},
		},
	}}
	pioneer := app.guideOutput(guideCandidate{
		Grade: 77,
		Talents: []guideTalent{{
			Name: "采矿先锋", Level: 3, TargetID: 2003,
			Effect: &guideTalentEffect{Kind: "time", Label: "耗时 −", Percent: 10},
		}},
	}, 2003, "GatherTimeReduct")
	// 游戏公式：采集周期 ∝ (1 - 科技与天赋缩时) × (1 - 评分缩时)。
	// 不计心得时，10% 间隔天赋与 24.56% 评分缩时是两个乘区，总效率为 +47.28%。
	wantBase := 1/(1-0.2456) - 1
	wantTotal := 1/((1-0.2456)*(1-0.10)) - 1
	if !pioneer.HasBase || math.Abs(pioneer.Base-wantBase) > 1e-9 {
		t.Fatalf("mining base = %v, want %v", pioneer.Base, wantBase)
	}
	if !pioneer.HasTotal || math.Abs(pioneer.Total-wantTotal) > 1e-9 {
		t.Fatalf("mining total = %v, want %v", pioneer.Total, wantTotal)
	}
	if !strings.Contains(pioneer.TotalTip, "评分缩时 24.56%") || !strings.Contains(pioneer.TotalTip, "天赋缩时 10%") ||
		!strings.Contains(pioneer.TotalTip, "未计入心得") {
		t.Fatalf("mining total tooltip = %q", pioneer.TotalTip)
	}
	intuition := app.guideOutput(guideCandidate{
		Grade: 77,
		Talents: []guideTalent{{
			Name: "采矿直觉", Level: 3, TargetID: 2003,
			Effect: &guideTalentEffect{Kind: "double", Label: "双倍", Percent: 10},
		}},
	}, 2003, "GatherTimeReduct")
	wantIntuition := 1.10/(1-0.2456) - 1
	if !intuition.HasTotal || math.Abs(intuition.Total-wantIntuition) > 1e-9 {
		t.Fatalf("mining intuition total = %v, want %v", intuition.Total, wantIntuition)
	}
}

func TestGuideKindlingEfficiencyFormula(t *testing.T) {
	app := &nativeApp{pets: &nativePetExport{
		LaborEfficiency: map[string]map[string]int{
			"82": {"TimeReduct": 8100},
		},
	}}
	pioneer := app.guideOutput(guideCandidate{
		Grade: 82,
		Talents: []guideTalent{{
			Name: "熔炼先锋", Level: 2, TargetID: 3003,
			Effect: &guideTalentEffect{Kind: "time", Label: "耗时 −", Percent: 5},
		}},
	}, 3003, "TimeReduct")
	// 生产配方耗时 = 基准 × (1 - 非工种缩减) × (1 - 工种评分缩减)。
	// 燃火评分 82 对应 TimeReduct 81%，熔炼先锋 Lv.2 -5%，两者分属独立乘区。
	wantBase := 1/(1-0.81) - 1
	wantTotal := 1/((1-0.81)*(1-0.05)) - 1
	if !pioneer.HasBase || math.Abs(pioneer.Base-wantBase) > 1e-9 {
		t.Fatalf("kindling base = %v, want %v", pioneer.Base, wantBase)
	}
	if !pioneer.HasTotal || math.Abs(pioneer.Total-wantTotal) > 1e-9 {
		t.Fatalf("kindling total = %v, want %v", pioneer.Total, wantTotal)
	}
	if !strings.Contains(pioneer.TotalTip, "评分缩时 81.00%") || !strings.Contains(pioneer.TotalTip, "天赋缩时 5%") ||
		!strings.Contains(pioneer.TotalTip, "制作耗时取整（最低 1 秒）") {
		t.Fatalf("kindling total tooltip = %q", pioneer.TotalTip)
	}
	refine := app.guideOutput(guideCandidate{
		Grade: 82,
		Talents: []guideTalent{{
			Name: "熔炼天性", Level: 3, TargetID: 3003,
			Effect: &guideTalentEffect{Kind: "refund", Label: "返料", Percent: 2},
		}},
	}, 3003, "TimeReduct")
	if !refine.HasTotal || math.Abs(refine.Total-wantBase) > 1e-9 {
		t.Fatalf("kindling refund talent should not change speed total: %v", refine)
	}
}

func TestGuideKindlingSortModes(t *testing.T) {
	guides, err := loadNativeHomesteadGuides()
	if err != nil {
		t.Fatal(err)
	}
	var kindling nativeHomesteadJob
	for _, job := range guides.Homestead.Jobs {
		if job.LaborID == 1 {
			kindling = job
			break
		}
	}
	kindling.RecommendationCount = 5
	app := newNativeApp(buildInfo{}, false)
	app.page.Set(nativePageCatalog)
	app.catalogState.subview = 2
	app.guides = &nativeHomesteadGuides{Homestead: nativeHomesteadGuide{
		Title: guides.Homestead.Title, Jobs: []nativeHomesteadJob{kindling},
	}}
	app.pets = &nativePetExport{
		LaborEfficiency: map[string]map[string]int{
			"60": {"TimeReduct": 6000},
			"70": {"TimeReduct": 7000},
			"80": {"TimeReduct": 8000},
			"85": {"TimeReduct": 8250},
			"90": {"TimeReduct": 8500},
		},
		HomeTalents: map[string]nativePetTalent{
			"30030230": {Name: "熔炼天性", Level: 3, Desc: "派驻于熔炉、熔炼铺时，加工完成后，2%概率返还一个基础材料。"},
			"30030220": {Name: "熔炼天性", Level: 2, Desc: "派驻于熔炉、熔炼铺时，加工完成后，1.5%概率返还一个基础材料。"},
			"30030210": {Name: "熔炼天性", Level: 1, Desc: "派驻于熔炉、熔炼铺时，加工完成后，1%概率返还一个基础材料。"},
			"30030320": {Name: "小胃口的好帮手", Level: 2, Desc: "派驻于熔炉、熔炼铺时，饱腹值消耗降低5%。"},
			"30030120": {Name: "熔炼先锋", Level: 2, Desc: "派驻于熔炉、熔炼铺时，加工所需时间-5%。"},
		},
		Pets: []nativePet{
			{GUID: "refund3", Name: "低分返料3", BoxIndex: 1, BoxSlot: 1, Labor: []nativePetLabor{{LaborID: 1, LaborGrade: 60}}, TalentIDs: []int64{30030230}},
			{GUID: "refund2", Name: "高分返料2", BoxIndex: 1, BoxSlot: 2, Labor: []nativePetLabor{{LaborID: 1, LaborGrade: 80}}, TalentIDs: []int64{30030220}},
			{GUID: "refund1", Name: "中分返料1", BoxIndex: 1, BoxSlot: 3, Labor: []nativePetLabor{{LaborID: 1, LaborGrade: 70}}, TalentIDs: []int64{30030210}},
			{GUID: "satiety", Name: "高分小胃口", BoxIndex: 1, BoxSlot: 4, Labor: []nativePetLabor{{LaborID: 1, LaborGrade: 90}}, TalentIDs: []int64{30030320}},
			{GUID: "pioneer", Name: "先锋高分", BoxIndex: 1, BoxSlot: 5, Labor: []nativePetLabor{{LaborID: 1, LaborGrade: 85}}, TalentIDs: []int64{30030120}},
		},
	}
	tt := ui.NewTester(app.view, 1300, 900)
	tt.Frame()
	assertOrder := func(names []string) {
		t.Helper()
		prevY := float32(-1)
		for _, name := range names {
			rect, ok := tt.Find(name)
			if !ok {
				t.Fatalf("missing candidate %q", name)
			}
			if prevY >= 0 && rect.Y <= prevY {
				t.Fatalf("candidate %q is not below previous row: y=%.1f prev=%.1f", name, rect.Y, prevY)
			}
			prevY = rect.Y
		}
	}
	// 默认返料：熔炼天性 Lv.3 > Lv.2 > Lv.1 > 无返料，同层按评分从高到低。
	if got := app.guideKindlingMode(); got != guideKindlingSortRefund {
		t.Fatalf("default kindling mode = %q, want refund", got)
	}
	assertOrder([]string{"低分返料3", "高分返料2", "中分返料1", "高分小胃口", "先锋高分"})

	click := func(label string) {
		t.Helper()
		if err := tt.Click(label); err != nil {
			t.Fatalf("click %q: %v", label, err)
		}
		tt.Advance(400 * time.Millisecond)
		tt.Frame()
	}
	// 效率模式恢复当前按总效率排序：90分无天赋 > 85分熔炼先锋 Lv.2 > 80分 > 70分 > 60分。
	click("燃火排序")
	click("效率")
	if app.catalogState.guideKindlingMode != guideKindlingSortEfficiency {
		t.Fatalf("kindling mode = %q, want efficiency", app.catalogState.guideKindlingMode)
	}
	assertOrder([]string{"高分小胃口", "先锋高分", "高分返料2", "中分返料1", "低分返料3"})

	click("燃火排序")
	click("返料")
	if app.catalogState.guideKindlingMode != guideKindlingSortRefund {
		t.Fatalf("kindling mode = %q, want refund", app.catalogState.guideKindlingMode)
	}
	assertOrder([]string{"低分返料3", "高分返料2", "中分返料1", "高分小胃口", "先锋高分"})
}

func TestGuideAndCatalogLaborRangeScalesWithPlayerLevel(t *testing.T) {
	t.Setenv("LOCALAPPDATA", t.TempDir())
	app := newNativeApp(buildInfo{}, false)
	app.page.Set(nativePageCatalog)
	app.catalogState.subview = 2
	guides, err := loadNativeHomesteadGuides()
	if err != nil {
		t.Fatal(err)
	}
	app.guides = guides
	app.pets = &nativePetExport{
		PlayerLV:   60,
		HomeLV:     77,
		LaborNames: map[string]string{"4": "元素", "6": "浇水"},
		Boxes:      []nativePetBox{{Index: 1, Name: "主力", Limit: 30}},
		Pets: []nativePet{
			{GUID: "1", PetID: 500097, Name: "水岩灵", BoxIndex: 1, BoxSlot: 1, Labor: []nativePetLabor{{LaborID: 4, LaborGrade: 87}, {LaborID: 6, LaborGrade: 77}}},
		},
	}
	app.catalog = &nativeCatalog{
		Items: []nativeCatalogItem{{
			ID:     "500097",
			Name:   "水岩灵",
			Number: "97",
			Labor:  []nativeCatalogLabor{{ID: "4", Name: "元素", Min: 50, Max: 70}, {ID: "6", Name: "浇水", Min: 50, Max: 70}},
		}},
	}

	tt := ui.NewTester(app.view, 1260, 1600)
	tt.Frame()
	for _, hidden := range []string{"星识 Lv.60", "家园 Lv.77"} {
		if _, ok := tt.Find(hidden); ok {
			t.Fatalf("unexpected level text %q in guide header", hidden)
		}
	}
	for _, want := range []string{"评分 65–93 / 65–88", "评分 65–93", "评分 65–88 / 25–88", "评分 65–88"} {
		if _, ok := tt.Find(want); !ok {
			t.Fatalf("missing adapted labor range %q", want)
		}
	}

	// 图鉴排序分和详情页也应同步按星识等级适配
	app.catalogState.sortKey = "工种评分上限"
	if score, ok := app.catalogScore(&app.catalog.Items[0]); !ok || score != 88 {
		t.Fatalf("catalogScore max = %v (ok=%v), want 88", score, ok)
	}
	app.catalogState.sortKey = "工种评分下限"
	if score, ok := app.catalogScore(&app.catalog.Items[0]); !ok || score != 65 {
		t.Fatalf("catalogScore min = %v (ok=%v), want 65", score, ok)
	}
	app.showCatalogDetails("500097")
	tt.Frame()
	tt.Advance(450 * time.Millisecond)
	tt.Frame()
	if _, ok := tt.Find("元素 65–88 · 浇水 65–88"); !ok {
		t.Fatal("catalog detail missing adapted labor range 元素 65–88 · 浇水 65–88")
	}
	app.catalogState.detailOpen.Set(false)
	tt.Frame()
	tt.Advance(450 * time.Millisecond)
	tt.Frame()

	// 我的奇波详情里的「图鉴 X–Y」也应同步适配
	detailTester := ui.NewTester(func() {
		app.petLaborSection(&app.pets.Pets[0], &app.catalog.Items[0])
	}, 400, 300)
	detailTester.Frame()
	if _, ok := detailTester.Find("图鉴 65–88"); !ok {
		t.Fatal("pet detail missing adapted catalog range 图鉴 65–88")
	}
}

func TestGuideCardsDragReorderAndReset(t *testing.T) {
	t.Setenv("LOCALAPPDATA", t.TempDir())
	guides, err := loadNativeHomesteadGuides()
	if err != nil {
		t.Fatal(err)
	}
	if len(guides.Homestead.Jobs) < 3 || len(guides.Ranch.Groups) < 3 {
		t.Fatalf("unexpected guide count: jobs=%d groups=%d", len(guides.Homestead.Jobs), len(guides.Ranch.Groups))
	}

	app := newNativeApp(buildInfo{}, false)
	app.page.Set(nativePageCatalog)
	app.catalogState.subview = 2
	app.guides = &nativeHomesteadGuides{
		Homestead: nativeHomesteadGuide{
			Title: guides.Homestead.Title,
			Jobs:  append([]nativeHomesteadJob(nil), guides.Homestead.Jobs[:3]...),
		},
		Ranch: nativeRanchGuide{
			Title:     guides.Ranch.Title,
			Collector: guides.Ranch.Collector,
			Groups:    append([]nativeRanchGroup(nil), guides.Ranch.Groups[:3]...),
		},
	}

	tt := ui.NewTester(app.view, 1400, 900)
	tt.Frame()

	j0 := app.guides.Homestead.Jobs[0]
	j1 := app.guides.Homestead.Jobs[1]
	j2 := app.guides.Homestead.Jobs[2]

	r0, ok0 := tt.Find(j0.Job)
	r2, ok2 := tt.Find(j2.Job)
	if !ok0 || !ok2 {
		t.Fatalf("missing job titles: %v %v", ok0, ok2)
	}
	from := ui.Point{X: r2.X + r2.W/2, Y: r2.Y + r2.H/2}
	to := ui.Point{X: r0.X + r0.W/2, Y: r0.Y + r0.H/2}
	tt.Press(from, 0)
	tt.MoveTo(ui.Point{X: from.X + 8, Y: from.Y + 8})
	tt.MoveTo(to)
	tt.Release(to)
	tt.Frame()

	wantLabor := []int{j2.LaborID, j1.LaborID, j0.LaborID}
	if !slices.Equal(app.settings.GuideLaborOrder, wantLabor) {
		t.Fatalf("GuideLaborOrder = %v, want %v", app.settings.GuideLaborOrder, wantLabor)
	}
	saved, err := (SettingsService{}).Load()
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(saved.GuideLaborOrder, wantLabor) {
		t.Fatalf("persisted GuideLaborOrder = %v, want %v", saved.GuideLaborOrder, wantLabor)
	}

	r2After, _ := tt.Find(j2.Job)
	r0After, _ := tt.Find(j0.Job)
	if r2After.X >= r0After.X {
		t.Fatalf("expected %q (x=%.1f) before %q (x=%.1f)", j2.Job, r2After.X, j0.Job, r0After.X)
	}

	if err := tt.Click("恢复默认排序"); err != nil {
		t.Fatalf("click reset order failed: %v", err)
	}
	tt.Frame()
	if len(app.settings.GuideLaborOrder) != 0 {
		t.Fatalf("expected GuideLaborOrder cleared, got %v", app.settings.GuideLaborOrder)
	}

	// 切换到牧场 tab，验证牧场排班卡也支持拖动排序
	app.catalogState.guideTab = 1
	app.invalidate()
	tt.Frame()
	g0 := app.guides.Ranch.Groups[0].Name
	g1 := app.guides.Ranch.Groups[1].Name
	g2 := app.guides.Ranch.Groups[2].Name
	gr0, okG0 := tt.Find(g0)
	gr1, okG1 := tt.Find(g1)
	if !okG0 || !okG1 {
		t.Fatalf("missing ranch group titles: %v %v", okG0, okG1)
	}
	rFrom := ui.Point{X: gr1.X + gr1.W/2, Y: gr1.Y + gr1.H/2}
	rTo := ui.Point{X: gr0.X + gr0.W/2, Y: gr0.Y + gr0.H/2}
	tt.Press(rFrom, 0)
	tt.MoveTo(ui.Point{X: rFrom.X + 8, Y: rFrom.Y + 8})
	tt.MoveTo(rTo)
	tt.Release(rTo)
	tt.Frame()

	wantRanch := []string{g1, g0, g2}
	if !slices.Equal(app.settings.GuideRanchOrder, wantRanch) {
		t.Fatalf("GuideRanchOrder = %v, want %v", app.settings.GuideRanchOrder, wantRanch)
	}
}

func TestGuideForgingDeploymentHint(t *testing.T) {
	guides, err := loadNativeHomesteadGuides()
	if err != nil {
		t.Fatal(err)
	}
	var forging nativeHomesteadJob
	for _, job := range guides.Homestead.Jobs {
		if job.LaborID == 11 {
			forging = job
		}
		if job.LaborID != 11 && job.DeploymentNote != "" {
			t.Fatalf("unexpected deployment hint on %s: %q", job.Job, job.DeploymentNote)
		}
	}
	const note = "务必派驻 · 提升指定锻造传奇概率"
	if forging.DeploymentNote != note || forging.DeploymentTip == "" {
		t.Fatalf("forging hint = %q / %q", forging.DeploymentNote, forging.DeploymentTip)
	}

	app := newNativeApp(buildInfo{}, false)
	app.page.Set(nativePageCatalog)
	app.catalogState.subview = 2
	app.guides = &nativeHomesteadGuides{Homestead: nativeHomesteadGuide{
		Title: guides.Homestead.Title, Jobs: []nativeHomesteadJob{forging},
	}}
	app.pets = &nativePetExport{
		LaborEfficiency: map[string]map[string]int{
			"60": {"AccessoryTimeReduct": 6000},
		},
		Pets: []nativePet{{
			GUID: "forger", Name: "笑面蝠", BoxIndex: 1, BoxSlot: 1,
			Labor: []nativePetLabor{{LaborID: 11, LaborGrade: 60}},
		}},
	}
	tt := ui.NewTester(app.view, 900, 900)
	tt.Frame()
	rect, ok := tt.Find(note)
	if !ok {
		t.Fatal("forging deployment hint is missing")
	}
	if tt.HasText("不建议驻扎") {
		t.Fatal("forging card should not show a not-recommended hint")
	}
	tt.MoveTo(ui.Point{X: rect.X + rect.W/2, Y: rect.Y + rect.H/2})
	tt.Advance(time.Second)
	tt.Frame()
	if !tt.HasText("不派驻按无奇波基础分布计算") {
		t.Fatal("forging hint tooltip is missing")
	}
}
