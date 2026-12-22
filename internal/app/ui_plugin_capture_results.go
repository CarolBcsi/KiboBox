package app

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const captureResultsModID = "kogyoku.capture"

var captureResultFilename = regexp.MustCompile(`^result-[0-9]{10}-[0-9]{6}-[0-9]{6}\.json$`)

type captureResultRow struct {
	Name, State, Detail string
	Card, Score         int
}

type captureResult struct {
	Schema                                      int
	ID, Mode, State, Reason                     string
	Job, Threshold, Point, Points, Pass, Passes int
	Rows, Events                                []captureResultRow
}

type captureScoreRecommendation struct {
	Schema      int `json:"schema"`
	Job         int `json:"job"`
	PlayerLevel int `json:"player_level"`
	Maximum     int `json:"maximum"`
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

func (r captureResult) summary(gameLive bool) string {
	mode := captureModes[r.Mode]
	if mode == "" {
		mode = "星结"
	}
	if job := captureJobs[r.Job]; r.Mode == "work" && job != "" {
		mode = fmt.Sprintf("%s ≥%d", job, r.Threshold)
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

func captureResultOutcome(row captureResultRow) string {
	label := map[string]string{"caught": "已捕获", "pending": "待评分", "passed": "达标保留", "below": "未达标", "unknown": "无法核对，保留", "protected": "保护保留", "releasing": "放生待确认", "released": "已放生", "release_failed": "放生失败", "release_unknown": "放生未确认"}[row.State]
	if row.Detail != "" {
		return label + " · " + row.Detail
	}
	return label
}

func (a *nativeApp) pluginCaptureResults(digest string, gameLive bool) {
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
	a.pluginWorkbenchGroupCard("本轮结果", func() {
		a.settingsRow(true, func() {
			if !ok {
				ui.Text("开始星结后，这里会显示本轮进度和结果。").Style(s.FontSize(12), s.TextColor(a.pal.muted))
				return
			}
			ui.Text(result.summary(gameLive && index == 0)).Style(s.Grow(1), s.MinWidth(0), s.FontSize(12), s.TextColor(a.pal.ink))
			label := "查看详情 ▸"
			if a.pluginCaptureResultOpen {
				label = "收起详情 ▾"
			}
			a.settingsAction(label, func() { a.pluginCaptureResultOpen = !a.pluginCaptureResultOpen; a.invalidate() })
		})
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
				parts := []string{event.Name, captureCards[event.Card], event.Detail}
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
			card := captureCards[row.Card]
			if card == "" {
				card = "—"
			}
			a.captureResultLine(fmt.Sprintf("%s · %s · %s · %s", row.Name, card, score, captureResultOutcome(row)))
		}
	})
}

func (a *nativeApp) captureResultLine(text string) {
	a.settingsRow(false, func() {
		ui.Text(text).Style(s.Width(s.Fill), s.FontSize(12), s.TextColor(a.pal.muted), s.LineHeight(1.45))
	})
}
