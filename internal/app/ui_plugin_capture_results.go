package app

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const captureResultsModID = "kogyoku.capture"

var captureResultFilename = regexp.MustCompile(`^result-[0-9]{10}-[0-9]{6}-[0-9]{6}\.json$`)

type captureResultInt int

func (v *captureResultInt) UnmarshalJSON(data []byte) error {
	s := strings.TrimSpace(string(data))
	if s == "" || s == "null" || s == `""` {
		*v = 0
		return nil
	}
	if len(s) >= 2 && s[0] == '"' && s[len(s)-1] == '"' {
		var text string
		if err := json.Unmarshal(data, &text); err != nil {
			return err
		}
		text = strings.TrimSpace(text)
		if text == "" {
			*v = 0
			return nil
		}
		n, err := strconv.Atoi(text)
		if err != nil {
			*v = 0
			return nil
		}
		*v = captureResultInt(n)
		return nil
	}
	var n int
	if err := json.Unmarshal(data, &n); err != nil {
		return err
	}
	*v = captureResultInt(n)
	return nil
}

type captureResultRow struct {
	Name, State, Detail string
	Card, Score         captureResultInt
	CardsUsed           captureResultInt `json:"cards_used"`
	CardsDetail         string           `json:"cards_detail"`
}

type captureResult struct {
	Schema                                      int
	ID, Mode, State, Reason                     string
	Job, Threshold, Point, Points, Pass, Passes int
	Jobs                                        []int
	JobThresholds                               map[string]int `json:"job_thresholds"`
	Rows, Events                                []captureResultRow
}

type captureScoreRecommendation struct {
	Schema      int            `json:"schema"`
	Job         int            `json:"job"`
	Jobs        []int          `json:"jobs"`
	PlayerLevel int            `json:"player_level"`
	Maximum     int            `json:"maximum"`
	MinMaximum  int            `json:"min_maximum"`
	MaxMaximum  int            `json:"max_maximum"`
	ByJob       map[string]int `json:"by_job"`
	AutoByJob   map[string]int `json:"auto_by_job"`
}

func resolveCaptureScoreRecommendation(rec captureScoreRecommendation, jobs []int) (applyVal, minMax, maxMax int, tip string, ok bool) {
	if rec.Schema != 1 || rec.PlayerLevel <= 0 || len(jobs) == 0 {
		return 0, 0, 0, "", false
	}
	if len(rec.ByJob) > 0 {
		parts := make([]string, 0, len(jobs))
		for _, jid := range jobs {
			v := rec.ByJob[strconv.Itoa(jid)]
			if v <= 0 {
				return 0, 0, 0, "", false
			}
			if minMax == 0 || v < minMax {
				minMax = v
			}
			if v > maxMax {
				maxMax = v
			}
			if name := captureJobs[jid]; name != "" {
				parts = append(parts, fmt.Sprintf("%s %d", name, v))
			}
		}
		if minMax <= 0 {
			return 0, 0, 0, "", false
		}
		if len(jobs) > 1 && minMax < maxMax {
			tip = strings.Join(parts, " · ") + fmt.Sprintf("；应用 %d 可确保所选工种都能筛到各自最高档", minMax)
		} else if len(parts) > 1 {
			tip = strings.Join(parts, " · ")
		}
		return minMax, minMax, maxMax, tip, true
	}
	if len(jobs) == 1 && rec.Job == jobs[0] && rec.Maximum > 0 {
		return rec.Maximum, rec.Maximum, rec.Maximum, "", true
	}
	if len(rec.Jobs) == len(jobs) && len(jobs) > 0 {
		same := true
		for i := range jobs {
			if rec.Jobs[i] != jobs[i] {
				same = false
				break
			}
		}
		if same {
			lo := rec.MinMaximum
			hi := rec.MaxMaximum
			if lo <= 0 {
				lo = rec.Maximum
			}
			if hi <= 0 {
				hi = lo
			}
			if lo > 0 {
				return lo, lo, hi, "", true
			}
		}
	}
	return 0, 0, 0, "", false
}

func readCaptureScoreRecommendation(digest string) captureScoreRecommendation {
	dir, err := petPluginPackageDir(configRoot(), digest)
	if err != nil {
		return captureScoreRecommendation{}
	}
	raw, err := os.ReadFile(filepath.Join(dir, "runtime", "state", captureResultsModID, "score-recommendation.json"))
	if err != nil || len(raw) > 4096 {
		return captureScoreRecommendation{}
	}
	var recommendation captureScoreRecommendation
	if json.Unmarshal(raw, &recommendation) != nil || recommendation.Schema != 1 || recommendation.PlayerLevel <= 0 || recommendation.Maximum <= 0 {
		return captureScoreRecommendation{}
	}
	return recommendation
}

func captureScoreRecommendationStamp(digest string) string {
	dir, err := petPluginPackageDir(configRoot(), digest)
	if err != nil {
		return ""
	}
	info, err := os.Stat(filepath.Join(dir, "runtime", "state", captureResultsModID, "score-recommendation.json"))
	if err != nil {
		return "score:missing"
	}
	return fmt.Sprintf("score:%d:%d", info.ModTime().UnixNano(), info.Size())
}

var captureWorkJobOrder = []int{1, 2, 3, 4, 5, 6, 7, 9, 11}

// captureWorkBaseMax 与 kogyoku.capture/data_work.lua 一致的各工种基础评分上限（用于离线回退预览）。
var captureWorkBaseMax = map[int]int{
	1: 75, 2: 70, 3: 70, 4: 70, 5: 70, 6: 70, 7: 65, 9: 75, 11: 70,
}

// captureWorkAutoBaseMin 与 planner.work_auto_min_score（方案 A：野外累计 >= 3 点位的最高档）一致的基础档位。
var captureWorkAutoBaseMin = map[int]int{
	1: 70, 2: 70, 3: 60, 4: 70, 5: 65, 6: 70, 7: 65, 9: 75, 11: 70,
}

// resolveCaptureJobScoreGuide 返回某个工种的（推荐自动档位 autoVal、理论世界上限 worldMax、是否来自实时游戏状态 live）。
func (a *nativeApp) resolveCaptureJobScoreGuide(digest string, jid int) (autoVal, worldMax int, live bool) {
	rec := readCaptureScoreRecommendation(digest)
	key := strconv.Itoa(jid)
	if rec.Schema == 1 && rec.PlayerLevel > 0 {
		if v := rec.AutoByJob[key]; v > 0 {
			autoVal = v
			live = true
		}
		if v := rec.ByJob[key]; v > 0 {
			worldMax = v
			live = true
		}
		if worldMax == 0 && rec.Job == jid && rec.Maximum > 0 {
			worldMax = rec.Maximum
			live = true
		}
		if autoVal == 0 && worldMax > 0 {
			autoVal = worldMax
		}
		if autoVal > 0 {
			return autoVal, worldMax, live
		}
	}
	lv := a.currentPlayerLevel()
	if lv <= 0 {
		return 0, 0, false
	}
	_, maxBonus := laborScoreWorldBonus(lv)
	if base := captureWorkBaseMax[jid]; base > 0 {
		worldMax = base + maxBonus
		if worldMax > 100 {
			worldMax = 100
		}
	}
	if autoBase := captureWorkAutoBaseMin[jid]; autoBase > 0 {
		autoVal = autoBase + maxBonus
		if autoVal > 100 {
			autoVal = 100
		}
	}
	if autoVal == 0 {
		autoVal = worldMax
	}
	return autoVal, worldMax, false
}

// pluginWorkAutoScorePreview 在「工种评分达标线 = 按世界高档自动」时，预览各已选工种自动锁定的筛选门槛。
func (a *nativeApp) pluginWorkAutoScorePreview(digest string, targetJobs []int) {
	if len(targetJobs) == 0 {
		return
	}
	type item struct {
		jid      int
		name     string
		autoVal  int
		worldMax int
	}
	var items []item
	anyLive := false
	for _, jid := range targetJobs {
		name := captureJobs[jid]
		if name == "" {
			continue
		}
		autoVal, worldMax, live := a.resolveCaptureJobScoreGuide(digest, jid)
		if autoVal <= 0 {
			continue
		}
		if live {
			anyLive = true
		}
		items = append(items, item{jid: jid, name: name, autoVal: autoVal, worldMax: worldMax})
	}
	if len(items) == 0 {
		ui.Text("等待世界等级读取后自动计算各工种高档筛选线").Style(s.FontSize(11), s.TextColor(a.pal.muted), s.Padding(3, 0, 0, 0))
		return
	}
	ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(6), s.Wrap(true), s.Padding(4, 0, 2, 0)).Children(func() {
		sourceLabel := "星识估算"
		dotColor := a.pal.muted
		if anyLive {
			sourceLabel = "实时高档"
			dotColor = s.Hex("#1f7a4c")
		}
		ui.Row().Style(
			s.Height(22), s.Padding(0, 7), s.Radius(6), s.Align(s.Center), s.Gap(4), s.NoShrink(true),
			s.Background(mixColor(dotColor, a.pal.paper, 0.08)),
		).Children(func() {
			ui.Box().Style(s.Width(5), s.Height(5), s.Radius(999), s.Background(dotColor))
			ui.Text(sourceLabel).Style(s.FontSize(10.5), s.TextColor(dotColor), s.NoWrap(true))
		})
		for _, it := range items {
			tip := fmt.Sprintf("%s：自动只刷评分上限 ≥%d 分的顶配物种（抓回后按下方保护线判留存）", it.name, it.autoVal)
			if it.worldMax > it.autoVal {
				tip += fmt.Sprintf("；理论上限 %d 分物种无足够野外点，已自动选用主力档", it.worldMax)
			}
			ui.Row().Tooltip(tip).Style(
				s.Height(22), s.Padding(0, 7), s.Radius(6), s.Align(s.Center), s.Gap(3), s.NoShrink(true),
				s.Background(a.pal.accentSoft), s.BorderWidth(1), s.BorderColor(mixColor(a.pal.accent, a.pal.line, 0.45)),
			).Children(func() {
				ui.Text(it.name).Style(s.FontSize(11), s.TextColor(a.pal.accent), s.NoWrap(true))
				ui.Text(fmt.Sprintf("%d档", it.autoVal)).Style(s.FontSize(11), s.FontWeight(s.Semibold), s.TextColor(a.pal.accent), s.NoWrap(true))
			})
		}
	})
}

type captureWorkProtectTrack struct {
	ID           string  `json:"id"`
	Label        string  `json:"label"`
	Kind         string  `json:"kind"`
	SlotN        int     `json:"slot_n"`
	Baseline     float64 `json:"baseline"`
	BaselineText string  `json:"baseline_text"`
	NthText      string  `json:"nth_text"`
	Top1Text     string  `json:"top1_text"`
	Count        int     `json:"count"`
	FloorGrade   int     `json:"floor_grade"`
	FloorUsed    bool    `json:"floor_used"`
}

type captureWorkProtectLine struct {
	Job         int                       `json:"job"`
	Baseline    int                       `json:"baseline"`
	PrimaryText string                    `json:"primary_text"`
	SlotN       int                       `json:"slot_n"`
	Nth         int                       `json:"nth"`
	Top1        int                       `json:"top1"`
	Count       int                       `json:"count"`
	WorldMax    int                       `json:"world_max"`
	Tracks      []captureWorkProtectTrack `json:"tracks"`
}

type captureWorkProtectSnapshot struct {
	Schema      int                      `json:"schema"`
	PlayerLevel int                      `json:"player_level"`
	Lines       []captureWorkProtectLine `json:"lines"`
	Live        bool                     `json:"-"`
}

func readCaptureWorkProtectSnapshot(digest string) (captureWorkProtectSnapshot, bool) {
	dir, err := petPluginPackageDir(configRoot(), digest)
	if err != nil {
		return captureWorkProtectSnapshot{}, false
	}
	raw, err := os.ReadFile(filepath.Join(dir, "runtime", "state", captureResultsModID, "work-protect-lines.json"))
	if err != nil || len(raw) > 65536 {
		return captureWorkProtectSnapshot{}, false
	}
	var snap captureWorkProtectSnapshot
	if json.Unmarshal(raw, &snap) != nil || (snap.Schema != 1 && snap.Schema != 2) || len(snap.Lines) == 0 {
		return captureWorkProtectSnapshot{}, false
	}
	snap.Live = true
	return snap, true
}

func captureWorkProtectStamp(digest string) string {
	dir, err := petPluginPackageDir(configRoot(), digest)
	if err != nil {
		return ""
	}
	info, err := os.Stat(filepath.Join(dir, "runtime", "state", captureResultsModID, "work-protect-lines.json"))
	if err != nil {
		return "wprot:missing"
	}
	return fmt.Sprintf("wprot:%d:%d", info.ModTime().UnixNano(), info.Size())
}

type captureProtectTrackSpec struct {
	id                 string
	job                int
	label              string
	kind               string // eff | sow | water | hatch | pure | refund
	field              string
	pkey               int
	dkey               int
	rkey               int
	requiresPioneerLv3 bool
	slotN              int
}

var captureProtectTrackSpecs = []captureProtectTrackSpec{
	{id: "fire_eff", job: 1, label: "熔炉效率", kind: "eff", field: "TimeReduct", pkey: 3003, requiresPioneerLv3: true, slotN: 1},
	{id: "fire_ref", job: 1, label: "熔炉返料", kind: "refund", rkey: 3003, slotN: 1},
	{id: "leather_eff", job: 2, label: "制革效率", kind: "eff", field: "TimeReduct", pkey: 3004, requiresPioneerLv3: true, slotN: 1},
	{id: "leather_ref", job: 2, label: "制革返料", kind: "refund", rkey: 3004, slotN: 1},
	{id: "spin_eff", job: 2, label: "纺车效率", kind: "eff", field: "TimeReduct", pkey: 3007, requiresPioneerLv3: true, slotN: 1},
	{id: "spin_ref", job: 2, label: "纺车返料", kind: "refund", rkey: 3007, slotN: 1},
	{id: "mill_eff", job: 2, label: "磨坊效率", kind: "eff", field: "TimeReduct", pkey: 3006, requiresPioneerLv3: true, slotN: 1},
	{id: "mill_ref", job: 2, label: "磨坊返料", kind: "refund", rkey: 3006, slotN: 1},
	{id: "lumber_eff", job: 3, label: "林果园", kind: "eff", field: "GatherTimeReduct", pkey: 2001, dkey: 2001, slotN: 1},
	{id: "elem_eff", job: 4, label: "石炉效率", kind: "eff", field: "TimeReduct", pkey: 3005, requiresPioneerLv3: true, slotN: 1},
	{id: "elem_ref", job: 4, label: "石炉返料", kind: "refund", rkey: 3005, slotN: 1},
	{id: "farm_sow", job: 5, label: "播种综合", kind: "sow", field: "SeedRecycle", pkey: 1001, slotN: 1},
	{id: "farm_harvest", job: 5, label: "收获纯分", kind: "pure", slotN: 1},
	{id: "water_eff", job: 6, label: "浇水成熟", kind: "water", field: "WaterTimeReduct", pkey: 1002, slotN: 1},
	{id: "mine_eff", job: 7, label: "矿场", kind: "eff", field: "GatherTimeReduct", pkey: 2003, dkey: 2003, slotN: 5},
	{id: "care_pasture", job: 9, label: "牧场纯分", kind: "pure", slotN: 1},
	{id: "care_hunt", job: 9, label: "投食点", kind: "eff", field: "GatherTimeReduct", pkey: 2004, dkey: 2004, slotN: 1},
	{id: "care_hatch", job: 9, label: "孵化桩", kind: "hatch", field: "EggTimeReduct", slotN: 3},
	{id: "forge_eff", job: 11, label: "锻造铺", kind: "eff", field: "AccessoryTimeReduct", pkey: 8008, slotN: 1},
}

type captureParsedTalents struct {
	pioneer map[int]float64
	dbl     map[int]float64
	refund  map[int]int
	hatch   int
}

func parseCapturePetTalents(ids []int64) captureParsedTalents {
	out := captureParsedTalents{
		pioneer: map[int]float64{},
		dbl:     map[int]float64{},
		refund:  map[int]int{},
	}
	lvPct := [4]float64{0, 0.03, 0.05, 0.10}
	hatchSec := [4]int{0, 900, 1350, 1800}
	for _, raw := range ids {
		tid := int(raw)
		if tid <= 100000 {
			continue
		}
		sub := tid / 100
		lv := (tid / 10) % 10
		fam := tid / 10000
		if lv < 1 || lv > 3 {
			continue
		}
		switch sub {
		case 500102:
			if hatchSec[lv] > out.hatch {
				out.hatch = hatchSec[lv]
			}
		case 100103, 100203, 200101, 200301, 200401, 300301, 300402, 300501, 300602, 300702, 800801:
			if lvPct[lv] > out.pioneer[fam] {
				out.pioneer[fam] = lvPct[lv]
			}
		case 200102, 200302, 200402:
			if lvPct[lv] > out.dbl[fam] {
				out.dbl[fam] = lvPct[lv]
			}
		case 300302, 300401, 300502, 300601, 300701:
			if lv > out.refund[fam] {
				out.refund[fam] = lv
			}
		default:
			if fam == 2005 && lvPct[lv] > out.dbl[sub] {
				out.dbl[sub] = lvPct[lv]
			}
		}
	}
	return out
}

func (a *nativeApp) captureLaborEffRate(field string, grade int) float64 {
	if grade < 1 {
		return 0
	}
	if grade > 100 {
		grade = 100
	}
	if a.pets != nil {
		if byField, ok := a.pets.LaborEfficiency[strconv.Itoa(grade)]; ok {
			if bp, ok := byField[field]; ok && bp >= 0 && bp < 10000 {
				return float64(bp) / 10000.0
			}
		}
	}
	if a.outputRates != nil {
		if values, ok := a.outputRates.BasisPointsByScore[field]; ok && grade <= len(values) {
			return float64(values[grade-1]) / 10000.0
		}
	}
	// 单测或离线未载入 outputRates 时的分段锚点兜底（与 labor-output-rates.json 一致）。
	anchors := map[string][][2]float64{
		"GatherTimeReduct":    {{1, 100}, {86, 2735}, {100, 3182}},
		"TimeReduct":          {{1, 100}, {80, 8000}, {100, 9000}},
		"WaterTimeReduct":     {{1, 100}, {20, 385}, {39, 632}, {40, 654}, {59, 901}, {60, 909}, {70, 1150}, {80, 1453}, {90, 1736}, {100, 2000}},
		"AccessoryTimeReduct": {{1, 1667}, {20, 2857}, {40, 5000}, {60, 6000}, {70, 6667}, {80, 7143}, {90, 7500}, {100, 8000}},
		"SeedRecycle":         {{1, 100}, {20, 480}, {100, 2000}},
		"EggTimeReduct":       {{1, 1667}, {20, 3750}, {40, 5000}, {60, 5833}, {70, 6296}, {80, 6667}, {90, 6970}, {100, 7222}},
	}
	pts := anchors[field]
	g := float64(grade)
	for i := 0; i < len(pts)-1; i++ {
		if g >= pts[i][0] && g <= pts[i+1][0] {
			x1, y1 := pts[i][0], pts[i][1]
			x2, y2 := pts[i+1][0], pts[i+1][1]
			if x2 == x1 {
				return y1 / 10000.0
			}
			return (y1 + (y2-y1)*(g-x1)/(x2-x1)) / 10000.0
		}
	}
	return 0
}

func (a *nativeApp) evalCaptureTrack(spec captureProtectTrackSpec, grade int, tal *captureParsedTalents) (float64, string, bool) {
	if grade <= 0 {
		return 0, "", false
	}
	var t captureParsedTalents
	if tal != nil {
		t = *tal
	}
	switch spec.kind {
	case "pure":
		return float64(grade), fmt.Sprintf("%d分", grade), true
	case "refund":
		if t.refund[spec.rkey] < 3 {
			return 0, "", false
		}
		return float64(grade), fmt.Sprintf("Lv3/%d分", grade), true
	case "sow":
		pr := t.pioneer[spec.pkey]
		sr := a.captureLaborEffRate(spec.field, grade)
		rem := (1 - pr) * (1 - sr)
		if rem < 0.01 {
			rem = 0.01
		}
		val := 1/rem - 1
		desc := fmt.Sprintf("%d分", grade)
		if pr > 0 {
			desc = fmt.Sprintf("%d分+先锋%.0f%%", grade, pr*100)
		}
		return val, desc, true
	case "water":
		pr := t.pioneer[spec.pkey]
		wr := a.captureLaborEffRate(spec.field, grade)
		rem := (1 - wr) - pr
		if rem < 0.01 {
			rem = 0.01
		}
		val := 1/rem - 1
		desc := fmt.Sprintf("%d分", grade)
		if pr > 0 {
			desc = fmt.Sprintf("%d分+先锋%.0f%%", grade, pr*100)
		}
		return val, desc, true
	case "hatch":
		er := a.captureLaborEffRate(spec.field, grade)
		sec := 18000*(1-er) - float64(t.hatch)
		if sec < 1 {
			sec = 1
		}
		val := 18000/sec - 1
		desc := fmt.Sprintf("%d分", grade)
		if t.hatch > 0 {
			desc = fmt.Sprintf("%d分-%ds", grade, t.hatch)
		}
		return val, desc, true
	default:
		pr := t.pioneer[spec.pkey]
		dr := t.dbl[spec.dkey]
		if spec.requiresPioneerLv3 && pr < 0.099 {
			return 0, "", false
		}
		br := a.captureLaborEffRate(spec.field, grade)
		rem := (1 - br) * (1 - pr)
		if rem < 0.01 {
			rem = 0.01
		}
		val := (1+dr)/rem - 1
		tags := []string{fmt.Sprintf("%d分", grade)}
		if pr > 0 {
			tags = append(tags, fmt.Sprintf("先锋%.0f%%", pr*100))
		}
		if dr > 0 {
			tags = append(tags, fmt.Sprintf("双倍%.0f%%", dr*100))
		}
		return val, strings.Join(tags, "+"), true
	}
}

func formatCaptureTrackMetric(spec captureProtectTrackSpec, val float64) string {
	switch spec.kind {
	case "pure":
		return fmt.Sprintf("%d分", int(val+0.5))
	case "refund":
		if val <= 0 {
			return "Lv3"
		}
		return fmt.Sprintf("Lv3/%d分", int(val+0.5))
	default:
		if spec.requiresPioneerLv3 {
			return fmt.Sprintf("Lv3/+%.1f%%", val*100)
		}
		return fmt.Sprintf("+%.1f%%", val*100)
	}
}

// buildCaptureWorkProtectSnapshot 优先读取游戏内实时计算的保护线快照；
// 未启动游戏时自动回退使用小玉本地奇波库与星识等级按相同公式（评分 + 对口天赋综合效率 + Lv.3 返料）估算。
func (a *nativeApp) buildCaptureWorkProtectSnapshot(digest string) (captureWorkProtectSnapshot, bool) {
	if snap, ok := readCaptureWorkProtectSnapshot(digest); ok {
		return snap, true
	}
	if a.pets == nil || len(a.pets.Pets) == 0 {
		return captureWorkProtectSnapshot{}, false
	}
	lv := a.currentPlayerLevel()
	_, maxBonus := laborScoreWorldBonus(lv)

	type trackItem struct {
		val   float64
		desc  string
		grade int
	}
	buckets := make(map[string][]trackItem, len(captureProtectTrackSpecs))
	for _, pet := range a.pets.Pets {
		perPet := map[int]int{}
		for _, lb := range pet.Labor {
			if lb.LaborID <= 0 || lb.LaborGrade <= 0 {
				continue
			}
			if lb.LaborGrade > perPet[lb.LaborID] {
				perPet[lb.LaborID] = lb.LaborGrade
			}
		}
		if len(perPet) == 0 {
			continue
		}
		tal := parseCapturePetTalents(pet.TalentIDs)
		for _, spec := range captureProtectTrackSpecs {
			grade := perPet[spec.job]
			if grade <= 0 {
				continue
			}
			val, desc, ok := a.evalCaptureTrack(spec, grade, &tal)
			if ok {
				buckets[spec.id] = append(buckets[spec.id], trackItem{val: val, desc: desc, grade: grade})
			}
		}
	}

	tracksByJob := map[int][]captureWorkProtectTrack{}
	for _, spec := range captureProtectTrackSpecs {
		arr := buckets[spec.id]
		sort.Slice(arr, func(i, j int) bool {
			if arr[i].val != arr[j].val {
				return arr[i].val > arr[j].val
			}
			return arr[i].grade > arr[j].grade
		})
		wmax := 0
		if lv > 0 {
			if base := captureWorkBaseMax[spec.job]; base > 0 {
				wmax = base + maxBonus
				if wmax > 100 {
					wmax = 100
				}
			}
		}
		floorGrade := 0
		if wmax > 10 {
			floorGrade = wmax - 10
		}
		var nthVal, top1Val float64
		nthDesc, top1Desc := "", ""
		if len(arr) > 0 {
			top1Val = arr[0].val
			top1Desc = arr[0].desc
		}
		if len(arr) >= spec.slotN {
			nthVal = arr[spec.slotN-1].val
			nthDesc = arr[spec.slotN-1].desc
		}
		baseline := 0.0
		floorUsed := false
		if spec.kind == "refund" {
			if len(arr) < spec.slotN {
				baseline = 0
			} else if floorGrade > 0 && float64(floorGrade) > nthVal {
				baseline = float64(floorGrade)
				floorUsed = true
			} else {
				baseline = nthVal
			}
		} else {
			floorVal := 0.0
			if floorGrade > 0 {
				var floorTal *captureParsedTalents
				if spec.requiresPioneerLv3 && spec.pkey > 0 {
					floorTal = &captureParsedTalents{pioneer: map[int]float64{spec.pkey: 0.10}}
				}
				floorVal, _, _ = a.evalCaptureTrack(spec, floorGrade, floorTal)
			}
			if wmax > 0 {
				if floorVal > nthVal {
					baseline = floorVal
					floorUsed = true
				} else {
					baseline = nthVal
				}
			} else {
				baseline = top1Val
			}
		}
		tracksByJob[spec.job] = append(tracksByJob[spec.job], captureWorkProtectTrack{
			ID:           spec.id,
			Label:        spec.label,
			Kind:         spec.kind,
			SlotN:        spec.slotN,
			Baseline:     baseline,
			BaselineText: formatCaptureTrackMetric(spec, baseline),
			NthText:      nthDesc,
			Top1Text:     top1Desc,
			Count:        len(arr),
			FloorGrade:   floorGrade,
			FloorUsed:    floorUsed,
		})
	}

	lines := make([]captureWorkProtectLine, 0, len(captureWorkJobOrder))
	for _, jid := range captureWorkJobOrder {
		slotN := 1
		if jid == 7 {
			slotN = 5
		}
		wmax := 0
		if lv > 0 {
			if base := captureWorkBaseMax[jid]; base > 0 {
				wmax = base + maxBonus
				if wmax > 100 {
					wmax = 100
				}
			}
		}
		tracks := tracksByJob[jid]
		primaryText := ""
		primaryBaseline := 0
		if len(tracks) > 0 {
			slotN = tracks[0].SlotN
			primaryText = tracks[0].BaselineText
			primaryBaseline = int(tracks[0].Baseline + 0.5)
		}
		lines = append(lines, captureWorkProtectLine{
			Job:         jid,
			SlotN:       slotN,
			WorldMax:    wmax,
			Baseline:    primaryBaseline,
			PrimaryText: primaryText,
			Tracks:      tracks,
		})
	}
	return captureWorkProtectSnapshot{
		Schema:      2,
		PlayerLevel: lv,
		Lines:       lines,
		Live:        false,
	}, true
}

func formatCaptureWorkProtectTooltip(name string, line captureWorkProtectLine) string {
	var b strings.Builder
	slotTitle := fmt.Sprintf("前%d顶替", line.SlotN)
	if line.SlotN == 1 {
		slotTitle = "仅比第1"
	}
	if len(line.Tracks) > 1 {
		sameSlot := true
		for _, tr := range line.Tracks[1:] {
			if tr.SlotN != line.Tracks[0].SlotN {
				sameSlot = false
				break
			}
		}
		if !sameSlot {
			slotTitle = "按岗位名额"
		}
	}
	fmt.Fprintf(&b, "%s（%s", name, slotTitle)
	if line.WorldMax > 0 {
		fmt.Fprintf(&b, " · 当前世界上限 %d", line.WorldMax)
	}
	b.WriteString("）")
	if len(line.Tracks) == 0 {
		fmt.Fprintf(&b, "\n仓库最高 %d · 第%d只 %d · 抓到 >%d 分保留", line.Top1, line.SlotN, line.Nth, line.Baseline)
		return b.String()
	}
	for _, tr := range line.Tracks {
		b.WriteString("\n• ")
		b.WriteString(tr.Label)
		b.WriteString("：")
		switch {
		case tr.Kind == "refund" && tr.Count < tr.SlotN:
			fmt.Fprintf(&b, "优先保 Lv.3（已有 %d/%d 只）", tr.Count, tr.SlotN)
		case tr.Kind == "refund" && tr.FloorUsed:
			fmt.Fprintf(&b, "Lv.3 且 ≥%d分（世界保底，当前第%d只 %s）", tr.FloorGrade, tr.SlotN, tr.NthText)
		case tr.Kind == "refund":
			fmt.Fprintf(&b, "Lv.3 且 >%s（第%d只 %s）", tr.BaselineText, tr.SlotN, tr.NthText)
		case tr.FloorUsed:
			if strings.HasPrefix(tr.BaselineText, "Lv3/") {
				fmt.Fprintf(&b, "≥%s（世界保底 先锋Lv.3 %d分", tr.BaselineText, tr.FloorGrade)
			} else {
				fmt.Fprintf(&b, "≥%s（世界保底 %d分", tr.BaselineText, tr.FloorGrade)
			}
			if tr.NthText != "" {
				fmt.Fprintf(&b, "，当前第%d只 %s", tr.SlotN, tr.NthText)
			}
			b.WriteString("）")
		default:
			fmt.Fprintf(&b, ">%s", tr.BaselineText)
			if tr.NthText != "" {
				fmt.Fprintf(&b, "（第%d只 %s）", tr.SlotN, tr.NthText)
			}
		}
	}
	return b.String()
}

func (a *nativeApp) pluginWorkProtectPreview(digest string, targetJobs []int) {
	snap, ok := a.buildCaptureWorkProtectSnapshot(digest)
	if !ok || len(snap.Lines) == 0 {
		ui.Text("等待读取奇波库后自动计算各工种保护线").Style(s.FontSize(11), s.TextColor(a.pal.muted), s.Padding(3, 0, 0, 0))
		return
	}
	targetSet := make(map[int]bool, len(targetJobs))
	for _, jid := range targetJobs {
		if jid > 0 {
			targetSet[jid] = true
		}
	}
	ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(6), s.Wrap(true), s.Padding(4, 0, 2, 0)).Children(func() {
		sourceLabel := "奇波库快照"
		dotColor := a.pal.muted
		if snap.Live {
			sourceLabel = "实时仓库"
			dotColor = s.Hex("#1f7a4c")
		}
		ui.Row().Style(
			s.Height(22), s.Padding(0, 7), s.Radius(6), s.Align(s.Center), s.Gap(4), s.NoShrink(true),
			s.Background(mixColor(dotColor, a.pal.paper, 0.08)),
		).Children(func() {
			ui.Box().Style(s.Width(5), s.Height(5), s.Radius(999), s.Background(dotColor))
			ui.Text(sourceLabel).Style(s.FontSize(10.5), s.TextColor(dotColor), s.NoWrap(true))
		})
		renderChip := func(line captureWorkProtectLine, isTarget bool) {
			name := captureJobs[line.Job]
			if name == "" {
				return
			}
			badge := line.PrimaryText
			if badge == "" {
				badge = fmt.Sprintf("%d", line.Baseline)
			}
			prefix := ">"
			if len(line.Tracks) > 0 && line.Tracks[0].FloorUsed {
				prefix = "≥"
			}
			tip := formatCaptureWorkProtectTooltip(name, line)
			if isTarget {
				tip = "当前目标工种 · " + tip
			}
			bg := a.pal.canvas
			border := a.pal.line
			nameColor := a.pal.muted
			if isTarget {
				bg = a.pal.accentSoft
				border = mixColor(a.pal.accent, a.pal.line, 0.45)
				nameColor = a.pal.accent
			}
			ui.Row().Tooltip(tip).Style(
				s.Height(22), s.Padding(0, 7), s.Radius(6), s.Align(s.Center), s.Gap(3), s.NoShrink(true),
				s.Background(bg), s.BorderWidth(1), s.BorderColor(border),
			).Children(func() {
				label := name
				if isTarget {
					label = "目标·" + name
				}
				ui.Text(label).Style(s.FontSize(11), s.TextColor(nameColor), s.NoWrap(true))
				ui.Text(prefix+badge).Style(s.FontSize(11), s.FontWeight(s.Semibold), s.TextColor(a.pal.accent), s.NoWrap(true))
			})
		}
		for _, line := range snap.Lines {
			if targetSet[line.Job] {
				renderChip(line, true)
			}
		}
		for _, line := range snap.Lines {
			if !targetSet[line.Job] {
				renderChip(line, false)
			}
		}
	})
}

func captureResultFiles(digest string) []string {
	dir, err := petPluginPackageDir(configRoot(), digest)
	if err != nil {
		return nil
	}
	dir = filepath.Join(dir, "runtime", "state", captureResultsModID)
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	var files []string
	for i := len(entries) - 1; i >= 0; i-- {
		entry := entries[i]
		if entry.Type().IsRegular() && captureResultFilename.MatchString(entry.Name()) {
			files = append(files, filepath.Join(dir, entry.Name()))
		}
		if len(files) == 2 {
			break
		}
	}
	return files
}

func captureResultsStamp(digest string) string {
	var stamp strings.Builder
	for _, path := range captureResultFiles(digest) {
		if info, err := os.Stat(path); err == nil {
			fmt.Fprintf(&stamp, "%s:%d:%d;", info.Name(), info.ModTime().UnixNano(), info.Size())
		}
	}
	return stamp.String()
}

func readCaptureResult(path string) (captureResult, bool) {
	var result captureResult
	file, err := os.Open(path)
	if err != nil {
		return result, false
	}
	defer file.Close()
	const limit = 4 << 20
	raw, err := io.ReadAll(io.LimitReader(file, limit+1))
	if err != nil || len(raw) > limit || json.Unmarshal(raw, &result) != nil {
		return result, false
	}
	name := filepath.Base(path)
	return result, result.Schema == 1 && captureResultFilename.MatchString(name) && "result-"+result.ID+".json" == name
}

var captureModes = map[string]string{"nearby": "附近星结", "dex": "补图鉴", "route": "全图巡回", "boss": "首领巡回", "work": "工作奇波"}
var captureJobs = map[int]string{1: "燃火", 2: "手工", 3: "伐木", 4: "元素", 5: "耕作", 6: "浇水", 7: "采矿", 9: "照料", 11: "锻造"}
var captureCards = map[int]string{1000001: "普通", 1000002: "奇特", 1000003: "珍贵", 1000004: "闪耀", 1000005: "鎏光", 1000006: "卓然", 1000007: "精美", 1000008: "出众", 1000009: "无瑕", 1000091: "幻彩"}

func formatCaptureWorkSummaryPrefix(jobs []int, fallback int, threshold int, jobThresholds map[string]int) string {
	ids := jobs
	if len(ids) == 0 && fallback > 0 {
		ids = []int{fallback}
	}
	var validIDs []int
	seen := map[int]bool{}
	for _, jid := range ids {
		if seen[jid] || captureJobs[jid] == "" {
			continue
		}
		seen[jid] = true
		validIDs = append(validIDs, jid)
	}
	if len(validIDs) == 0 {
		return ""
	}
	allSame := true
	firstTh := 0
	perScore := make([]int, len(validIDs))
	for i, jid := range validIDs {
		th := jobThresholds[strconv.Itoa(jid)]
		if th <= 0 {
			th = threshold
		}
		perScore[i] = th
		if i == 0 {
			firstTh = th
		} else if th != firstTh {
			allSame = false
		}
	}
	if allSame {
		names := make([]string, len(validIDs))
		for i, jid := range validIDs {
			names[i] = captureJobs[jid]
		}
		label := strings.Join(names, "、")
		if len(names) > 4 {
			label = strings.Join(names[:3], "、") + fmt.Sprintf(" 等%d项", len(names))
		}
		return fmt.Sprintf("%s ≥%d", label, firstTh)
	}
	parts := make([]string, 0, len(validIDs))
	limit := len(validIDs)
	if limit > 3 {
		limit = 3
	}
	for i := 0; i < limit; i++ {
		parts = append(parts, fmt.Sprintf("%s≥%d", captureJobs[validIDs[i]], perScore[i]))
	}
	text := strings.Join(parts, "、")
	if len(validIDs) > 3 {
		text += fmt.Sprintf(" 等%d项", len(validIDs))
	}
	return text
}

func (r captureResult) summary(gameLive bool) string {
	mode := captureModes[r.Mode]
	if mode == "" {
		mode = "星结"
	}
	if jobLabel := formatCaptureWorkSummaryPrefix(r.Jobs, r.Job, r.Threshold, r.JobThresholds); r.Mode == "work" && jobLabel != "" {
		mode = jobLabel
	}
	status := "已停止"
	switch r.State {
	case "completed":
		status = "已完成"
	case "running":
		if gameLive {
			status = "进行中"
			if r.Points > 0 {
				status = fmt.Sprintf("第 %d/%d 轮 · 点位 %d/%d", r.Pass, r.Passes, r.Point, r.Points)
			}
		} else {
			status = "未结束（游戏离线）"
		}
	}
	passed, protected, released := 0, 0, 0
	for _, row := range r.Rows {
		switch row.State {
		case "passed":
			passed++
		case "protected":
			protected++
		case "released":
			released++
		}
	}
	text := fmt.Sprintf("%s · %s · 已抓 %d", mode, status, len(r.Rows))
	if r.Mode == "work" {
		text += fmt.Sprintf(" · 达标 %d", passed)
	}
	return text + fmt.Sprintf(" · 保护保留 %d · 已放生 %d", protected, released)
}

func captureCardDisplayName(id int) string {
	if name := captureCards[id]; name != "" {
		return name
	}
	if id > 0 {
		return fmt.Sprintf("卡%d", id)
	}
	return "—"
}

// formatCaptureRowCards 格式化逐只详情中的用卡信息：
// - 单种卡（新版带数量）：如「出众卡 ×3」
// - 混用多种卡：如「共 3 张（珍贵×2 + 出众×1）」
// - 历史旧格式（无 cards_used / cards_detail）：回退为卡名本身（如「闪耀」）。
func formatCaptureRowCards(row captureResultRow) string {
	detail := strings.TrimSpace(row.CardsDetail)
	if detail != "" {
		type cardCount struct {
			id  int
			cnt int
		}
		var list []cardCount
		total := 0
		for _, tok := range strings.Split(detail, ",") {
			tok = strings.TrimSpace(tok)
			if tok == "" {
				continue
			}
			parts := strings.SplitN(tok, ":", 2)
			if len(parts) != 2 {
				continue
			}
			cid, err1 := strconv.Atoi(strings.TrimSpace(parts[0]))
			cnt, err2 := strconv.Atoi(strings.TrimSpace(parts[1]))
			if err1 == nil && err2 == nil && cid > 0 && cnt > 0 {
				list = append(list, cardCount{id: cid, cnt: cnt})
				total += cnt
			}
		}
		if len(list) == 1 {
			return fmt.Sprintf("%s卡 ×%d", captureCardDisplayName(list[0].id), list[0].cnt)
		}
		if len(list) > 1 {
			segs := make([]string, 0, len(list))
			for _, it := range list {
				segs = append(segs, fmt.Sprintf("%s×%d", captureCardDisplayName(it.id), it.cnt))
			}
			return fmt.Sprintf("共 %d 张（%s）", total, strings.Join(segs, " + "))
		}
	}
	if row.CardsUsed > 0 {
		if row.Card > 0 {
			return fmt.Sprintf("%s卡 ×%d", captureCardDisplayName(int(row.Card)), int(row.CardsUsed))
		}
		return fmt.Sprintf("共 %d 张", int(row.CardsUsed))
	}
	card := captureCards[int(row.Card)]
	if card == "" {
		return "—"
	}
	return card
}

func captureResultOutcome(row captureResultRow) string {
	label := map[string]string{"caught": "已捕获", "pending": "待评分", "passed": "达标保留", "below": "未达标", "unknown": "无法核对，保留", "protected": "保护保留", "releasing": "放生待确认", "released": "已放生", "release_failed": "放生失败", "release_unknown": "放生未确认"}[row.State]
	if row.Detail != "" {
		return label + " · " + row.Detail
	}
	return label
}

var (
	reCapturePassSeg     = regexp.MustCompile(`^第\s*\d+(?:/\d+)?\s*轮$`)
	reCaptureStopSeg     = regexp.MustCompile(`^(?:站点|点位)\s*\d+/\d+$`)
	reCaptureCaughtSeg   = regexp.MustCompile(`^已抓\s*\d+$`)
	reCaptureDoneRepeat  = regexp.MustCompile(`^已完成\s*\d+\s*轮巡回(?:（[^）]*）)?$`)
)

// compactCaptureLiveAction 当「本轮结果」第一行已展示模式、轮次、点位与已抓统计时，
// 剥离宿主 status.message 中与之重复的前缀段，只保留当前这一步的实时动作。
func compactCaptureLiveAction(liveMsg string, resultState string) string {
	liveMsg = strings.TrimSpace(liveMsg)
	if liveMsg == "" {
		return ""
	}
	rawParts := strings.Split(liveMsg, "·")
	kept := make([]string, 0, len(rawParts))
	for _, p := range rawParts {
		seg := strings.TrimSpace(p)
		if seg == "" {
			continue
		}
		switch seg {
		case "巡回中", "首领清次中", "星结中", "待命":
			continue
		}
		if reCapturePassSeg.MatchString(seg) || reCaptureStopSeg.MatchString(seg) || reCaptureCaughtSeg.MatchString(seg) {
			continue
		}
		if resultState == "completed" && reCaptureDoneRepeat.MatchString(seg) {
			continue
		}
		kept = append(kept, seg)
	}
	if len(kept) == 0 {
		return ""
	}
	return "当前：" + strings.Join(kept, " · ")
}

func (a *nativeApp) pluginCaptureResults(digest string, gameLive, modRunning bool, rt petModRuntime) {
	files := captureResultFiles(digest)
	index := 0
	if a.pluginCaptureHistory && len(files) > 1 {
		index = 1
	}
	var result captureResult
	var ok bool
	if len(files) > 0 {
		result, ok = readCaptureResult(files[index])
	}
	liveStatus := ""
	if modRunning && index == 0 {
		liveStatus = strings.TrimSpace(rt.Message)
	}
	a.pluginWorkbenchGroupCard("本轮结果", func() {
		a.settingsRow(true, func() {
			if !ok {
				msg := liveStatus
				if msg == "" {
					msg = "开始星结后，这里会显示本轮进度和结果。"
				}
				ui.Text(msg).Style(s.Grow(1), s.MinWidth(0), s.FontSize(12), s.TextColor(a.pal.muted), s.LineHeight(1.45))
				return
			}
			ui.Text(result.summary(gameLive && index == 0)).Style(s.Grow(1), s.MinWidth(0), s.FontSize(12), s.TextColor(a.pal.ink))
			label := "查看详情 ▸"
			if a.pluginCaptureResultOpen {
				label = "收起详情 ▾"
			}
			a.settingsAction(label, func() { a.pluginCaptureResultOpen = !a.pluginCaptureResultOpen; a.invalidate() })
		})
		if ok && liveStatus != "" {
			if compact := compactCaptureLiveAction(liveStatus, result.State); compact != "" {
				a.settingsRow(false, func() {
					ui.Text(compact).Style(s.Grow(1), s.MinWidth(0), s.FontSize(12), s.TextColor(a.pal.muted), s.LineHeight(1.45))
				})
			}
		}
		if !ok || !a.pluginCaptureResultOpen {
			return
		}
		a.settingsRow(false, func() {
			if unix, err := strconv.ParseInt(result.ID[:10], 10, 64); err == nil && unix > 0 {
				ui.Text(time.Unix(unix, 0).Format("01-02 15:04:05")).Style(s.FontSize(11), s.TextColor(a.pal.muted), s.Grow(1))
			}
			if len(files) > 1 {
				label := "查看上一轮"
				if index == 1 {
					label = "返回本轮"
				}
				a.settingsAction(label, func() { a.pluginCaptureHistory = !a.pluginCaptureHistory; a.invalidate() })
			}
			label := "过程记录"
			if a.pluginCaptureProcess {
				label = "逐只结果"
			}
			a.settingsAction(label, func() { a.pluginCaptureProcess = !a.pluginCaptureProcess; a.invalidate() })
		})
		if result.Reason != "" {
			a.captureResultLine(result.Reason)
		}
		if a.pluginCaptureProcess {
			if len(result.Events) == 0 {
				a.captureResultLine("暂无过程记录")
			}
			for _, event := range result.Events {
				parts := []string{event.Name, captureCards[int(event.Card)], event.Detail}
				var text []string
				for _, part := range parts {
					if part != "" {
						text = append(text, part)
					}
				}
				a.captureResultLine(strings.Join(text, " · "))
			}
			return
		}
		if len(result.Rows) == 0 {
			a.captureResultLine("暂无捕获结果")
		}
		for _, row := range result.Rows {
			score := "—"
			if row.Score > 0 {
				score = fmt.Sprintf("%d 分", row.Score)
			}
			card := formatCaptureRowCards(row)
			a.captureResultLine(fmt.Sprintf("%s · %s · %s · %s", row.Name, card, score, captureResultOutcome(row)))
		}
	})
}

func (a *nativeApp) captureResultLine(text string) {
	a.settingsRow(false, func() {
		ui.Text(text).Style(s.Width(s.Fill), s.FontSize(12), s.TextColor(a.pal.muted), s.LineHeight(1.45))
	})
}
