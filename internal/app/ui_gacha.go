package app

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	_ "image/png"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"kogyokubox/internal/data"
)

// nativeGachaState 保存「抽卡」页的存档、选中卡池与筛选状态。
type nativeGachaState struct {
	loaded     bool
	loadedUID  string
	archive    data.GachaArchive
	activeType int    // 明细页选中的卡池大类（0 表示全部）
	viewMode   int    // 0 卡池总览 / 1 历史明细
	starFilter int    // 明细筛选：0 全部 / 5 / 4 / 3
	pageIndex  int    // 明细分页（从 0 开始）
	syncing       bool
	message       string
	isError       bool
	iconCache     map[string]*ui.Bitmap // 游戏内动态缓存图标（未来新版本 0 延迟显示）
	detailOpen    *ui.Signal[bool]
	detailKind    string // "hero" | "soul"
	detailID      int
	detailName    string
	detailStars   int
	detailPity     int
	detailSoulMax  bool
	detailHeroTab  int // 角色弹窗分页：0 定弦 / 1 技能 / 2 档案
	detailSkillTab int // 角色弹窗技能页选中的技能下标
	detailGrow     dialogGrowAnchor
}

func (a *nativeApp) gachaDetailOpenSignal() *ui.Signal[bool] {
	if a.gachaState.detailOpen == nil {
		a.gachaState.detailOpen = ui.NewSignal(false)
	}
	return a.gachaState.detailOpen
}

func (a *nativeApp) openGachaItemDetail(anchor ui.Element, kind string, itemID int, name string, stars, pityUsed int) {
	if itemID <= 0 {
		return
	}
	a.gachaState.detailKind = kind
	a.gachaState.detailID = itemID
	a.gachaState.detailName = name
	a.gachaState.detailStars = stars
	a.gachaState.detailPity = pityUsed
	a.gachaState.detailSoulMax = false
	a.gachaState.detailHeroTab = 0
	a.gachaState.detailSkillTab = 0
	pw, ph := a.gachaDetailPanelSize(kind)
	a.prepareDialogGrow(&a.gachaState.detailGrow, anchor, pw, ph)
	a.gachaDetailOpenSignal().Set(true)
	a.invalidate()
}

func (a *nativeApp) closeGachaItemDetail() {
	a.gachaDetailOpenSignal().Set(false)
}

const gachaDetailPageSize = 30

func (a *nativeApp) ensureGachaLoaded() {
	wantUID := ""
	if a.inventory != nil && strings.TrimSpace(a.inventory.PlayerUID) != "" {
		wantUID = strings.TrimSpace(a.inventory.PlayerUID)
	}
	// 已加载且当前账号未切换时直接复用；切号时自动重载新账号的本地存档。
	if a.gachaState.loaded && (wantUID == "" || wantUID == a.gachaState.loadedUID) {
		return
	}
	a.gachaState.loaded = true
	a.gachaState.loadedUID = wantUID
	a.gachaState.pageIndex = 0
	arch, ok, err := data.LoadGachaArchive(wantUID)
	if err == nil && !ok && wantUID != "" {
		// 明确切到新账号且本地尚无存档时，清空旧账号展示，避免串号
		a.gachaState.archive = data.GachaArchive{PlayerUID: wantUID}
		if a.inventory != nil {
			a.gachaState.archive.PlayerName = a.inventory.PlayerName
		}
		return
	}
	if err != nil {
		a.gachaState.message = "读取本地抽卡存档失败：" + err.Error()
		a.gachaState.isError = true
		return
	}
	if ok {
		a.gachaState.archive = arch
		if arch.PlayerUID != "" {
			a.gachaState.loadedUID = arch.PlayerUID
		}
	}
}

func (a *nativeApp) syncGachaFromPlugin() {
	if a.gachaState.syncing {
		return
	}
	if !a.petBridgeSyncEnabled() {
		a.gachaState.message = "请先在设置 → 插件中开启「内置插件」和「装备 / 家园 / 奇波数据同步」模组"
		a.gachaState.isError = true
		a.invalidate()
		return
	}
	a.gachaState.syncing = true
	a.gachaState.isError = false
	a.gachaState.message = "正在从游戏拉取全卡池抽卡记录，请稍候…"
	a.invalidate()

	go func() {
		incoming, err := fetchGachaFromRuntimeBridge()
		finish := func() {
			a.gachaState.syncing = false
			if err != nil {
				a.gachaState.isError = true
				a.gachaState.message = "同步失败：" + err.Error()
				a.invalidate()
				return
			}
			// 若切换了账号，先尝试加载对应 UID 的已有本地存档再增量合并
			base := a.resolveGachaMergeBase(incoming)
			merged, added := data.MergeGachaArchive(base, incoming)
			if saveErr := data.SaveGachaArchive(merged); saveErr != nil {
				a.gachaState.isError = true
				a.gachaState.message = "已拉取数据但保存本地存档失败：" + saveErr.Error()
				a.invalidate()
				return
			}
			a.gachaState.archive = merged
			a.gachaState.loaded = true
			a.gachaState.iconCache = nil // 重新加载本次新同步落盘的动态图标
			if merged.PlayerUID != "" {
				a.gachaState.loadedUID = merged.PlayerUID
			}
			a.gachaState.isError = false
			if added > 0 {
				a.gachaState.message = fmt.Sprintf("同步完成：新增 %d 条记录，累计 %d 条", added, len(merged.Records))
			} else {
				a.gachaState.message = fmt.Sprintf("同步完成：已是最新，累计 %d 条记录", len(merged.Records))
			}
			a.invalidate()
		}
		if a.win != nil {
			a.win.Update(finish)
		} else {
			finish()
		}
	}()
}

// fetchGachaFromRuntimeBridge 通过本机同步桥向游戏内 kogyoku.petbridge 发送 gacha 采集请求。
func fetchGachaFromRuntimeBridge() (data.GachaArchive, error) {
	cfgPath, err := petRuntimeConfigPath()
	if err != nil {
		return data.GachaArchive{}, err
	}
	ep, ok := readPetRuntimeEndpoint(cfgPath)
	if !ok {
		return data.GachaArchive{}, errors.New("同步桥未就绪，请确认游戏已进入大世界且插件已开启")
	}
	payload, err := json.Marshal(map[string]any{
		"protocol_version": 1,
		"command":          "read_pets",
		"scope":            "gacha",
	})
	if err != nil {
		return data.GachaArchive{}, err
	}
	addr := net.JoinHostPort("127.0.0.1", strconv.Itoa(ep.Port))
	req, err := http.NewRequest(http.MethodPost, "http://"+addr+"/v1/pets", bytes.NewReader(payload))
	if err != nil {
		return data.GachaArchive{}, err
	}
	req.Header.Set("Authorization", "Bearer "+ep.Token)
	req.Header.Set("Content-Type", "application/json")
	client := &http.Client{
		Transport: &http.Transport{DisableKeepAlives: true},
		Timeout:   65 * time.Second,
	}
	resp, err := client.Do(req)
	if err != nil {
		return data.GachaArchive{}, fmt.Errorf("连接同步桥失败：%w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return data.GachaArchive{}, fmt.Errorf("同步桥返回 HTTP %d", resp.StatusCode)
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 15<<20))
	if err != nil {
		return data.GachaArchive{}, fmt.Errorf("读取同步响应失败：%w", err)
	}
	var envelope struct {
		ProtocolVersion int             `json:"protocol_version"`
		PetsExport      json.RawMessage `json:"pets_export"`
		GachaExport     json.RawMessage `json:"gacha_export"`
		Error           string          `json:"error"`
		State           string          `json:"state"`
	}
	if err := json.Unmarshal(raw, &envelope); err != nil {
		return data.GachaArchive{}, errors.New("同步响应格式无效")
	}
	if envelope.State == "waiting_runtime" {
		return data.GachaArchive{}, errors.New("等待游戏同步组件连接（请先进入游戏大世界）")
	}
	if envelope.Error != "" {
		return data.GachaArchive{}, errors.New(envelope.Error)
	}
	if len(envelope.GachaExport) > 0 {
		return data.ParseGachaImportJSON(envelope.GachaExport)
	}
	if len(envelope.PetsExport) > 0 {
		return data.ParseGachaImportJSON(envelope.PetsExport)
	}
	return data.GachaArchive{}, errors.New("游戏未返回抽卡记录数据，请确认插件已更新")
}

func (a *nativeApp) importGachaJSON() {
	if a.win == nil || a.gachaState.syncing {
		return
	}
	go func() {
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
			Parent:      a.win,
			Title:       "导入抽卡记录 JSON",
			ButtonLabel: "导入",
			Message:     "选择抽卡记录备份文件（.json），将与现有记录按唯一 ID 增量合并",
			Filters:     []mygo.FileFilter{{Name: "JSON 文件", Extensions: []string{"json"}}},
		})
		a.win.Update(func() {
			if err != nil {
				a.gachaState.isError = true
				a.gachaState.message = "打开文件选择器失败：" + err.Error()
				a.invalidate()
				return
			}
			if len(paths) == 0 || strings.TrimSpace(paths[0]) == "" {
				return
			}
			raw, readErr := os.ReadFile(paths[0])
			if readErr != nil {
				a.gachaState.isError = true
				a.gachaState.message = "读取文件失败：" + readErr.Error()
				a.invalidate()
				return
			}
			incoming, parseErr := data.ParseGachaImportJSON(raw)
			if parseErr != nil {
				a.gachaState.isError = true
				a.gachaState.message = parseErr.Error()
				a.invalidate()
				return
			}
			base := a.resolveGachaMergeBase(incoming)
			merged, added := data.MergeGachaArchive(base, incoming)
			if saveErr := data.SaveGachaArchive(merged); saveErr != nil {
				a.gachaState.isError = true
				a.gachaState.message = "保存合并存档失败：" + saveErr.Error()
				a.invalidate()
				return
			}
			a.gachaState.archive = merged
			a.gachaState.loaded = true
			a.gachaState.iconCache = nil // 重新加载本次新同步落盘的动态图标
			if merged.PlayerUID != "" {
				a.gachaState.loadedUID = merged.PlayerUID
			}
			a.gachaState.isError = false
			a.gachaState.message = fmt.Sprintf("导入完成：新增 %d 条记录，累计 %d 条", added, len(merged.Records))
			a.invalidate()
		})
	}()
}

func (a *nativeApp) resolveGachaMergeBase(incoming data.GachaArchive) data.GachaArchive {
	base := a.gachaState.archive
	inUID := strings.TrimSpace(incoming.PlayerUID)
	baseUID := strings.TrimSpace(base.PlayerUID)
	if inUID != "" && inUID != baseUID {
		if existing, ok, loadErr := data.LoadGachaArchive(inUID); loadErr == nil && ok {
			return existing
		}
		return data.GachaArchive{PlayerUID: inUID, PlayerName: strings.TrimSpace(incoming.PlayerName)}
	}
	return base
}

func (a *nativeApp) exportGachaJSON() {
	if a.win == nil || len(a.gachaState.archive.Records) == 0 {
		a.gachaState.isError = true
		a.gachaState.message = "当前没有可导出的抽卡记录"
		a.invalidate()
		return
	}
	archiveCopy := a.gachaState.archive
	defaultName := "kogyoku-gacha.json"
	if archiveCopy.PlayerUID != "" {
		defaultName = fmt.Sprintf("kogyoku-gacha-%s.json", archiveCopy.PlayerUID)
	}
	go func() {
		dst, err := mygo.Dialog.Save(mygo.SaveDialogOptions{
			Parent:      a.win,
			Title:       "导出抽卡记录 JSON",
			ButtonLabel: "导出",
			DefaultPath: defaultName,
			Filters:     []mygo.FileFilter{{Name: "JSON 文件", Extensions: []string{"json"}}},
		})
		a.win.Update(func() {
			if err != nil {
				a.gachaState.isError = true
				a.gachaState.message = "打开保存对话框失败：" + err.Error()
				a.invalidate()
				return
			}
			if strings.TrimSpace(dst) == "" {
				return
			}
			raw, mErr := json.MarshalIndent(archiveCopy, "", "  ")
			if mErr != nil {
				a.gachaState.isError = true
				a.gachaState.message = "序列化存档失败：" + mErr.Error()
				a.invalidate()
				return
			}
			if wErr := os.WriteFile(dst, raw, 0o644); wErr != nil {
				a.gachaState.isError = true
				a.gachaState.message = "写入文件失败：" + wErr.Error()
				a.invalidate()
				return
			}
			a.gachaState.isError = false
			a.gachaState.message = fmt.Sprintf("已导出 %d 条抽卡记录至 %s", len(archiveCopy.Records), filepath.Base(dst))
			a.invalidate()
		})
	}()
}

func (a *nativeApp) gachaPage() {
	a.ensureGachaLoaded()
	cat, _ := data.LoadGachaCatalog()
	sum := data.AnalyzeGacha(a.gachaState.archive, cat)

	ui.ScrollView().TrackScroll(a.scrollState("gacha-main")).Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.Padding(24, 30, 32, 30), s.Gap(16)).Children(func() {
			// 页头与操作栏
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(10)).Children(func() {
				ui.Column().Style(s.Gap(3)).Children(func() {
					ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
						ui.Text("抽卡分析").Style(s.FontSize(18), s.FontWeight(s.Bold))
						if a.gachaState.archive.PlayerName != "" {
							ui.Text(a.gachaState.archive.PlayerName).Style(
								s.FontSize(11), s.TextColor(a.pal.muted),
								s.Padding(2, 8), s.Radius(999), s.Background(a.pal.surface),
							)
						}
						if sum.LuckLevel != "" {
							fg, bg := gachaLuckColors(sum.LuckTag)
							ui.Text("综合 · "+sum.LuckLevel).Style(
								s.FontSize(11), s.FontWeight(s.Semibold), s.TextColor(fg),
								s.Padding(2, 9), s.Radius(999), s.Background(bg),
							)
						}
					})
					sub := "只读读取游戏内抽卡历史并永久本地增量保存"
					if a.gachaState.archive.UpdatedAt != "" {
						if t, err := time.Parse(time.RFC3339, a.gachaState.archive.UpdatedAt); err == nil {
							span := gachaTimeSpanText(sum.FirstTime, sum.LastTime)
							if span != "" {
								sub = fmt.Sprintf("最近同步 %s · 本地永久存档 %d 抽 · %s", t.Local().Format("01-02 15:04"), sum.TotalPulls, span)
							} else {
								sub = fmt.Sprintf("最近同步 %s · 本地永久存档 %d 抽", t.Local().Format("01-02 15:04"), sum.TotalPulls)
							}
						}
					}
					ui.Text(sub).Style(s.FontSize(12), s.TextColor(a.pal.muted))
				})
				ui.Box().Style(s.Grow(1))
				// 视图切换：卡池总览 / 历史明细（带滑动药丸动画）
				ui.Row().Style(s.Background(a.pal.surface), s.Radius(10), s.Padding(3), s.Gap(2)).Children(func() {
					modes := []string{"卡池总览", "历史明细"}
					for i, label := range modes {
						idx := i
						active := a.gachaState.viewMode == idx
						mfg := a.pal.muted
						if active {
							mfg = a.pal.ink
						}
						b := ui.ButtonBase().Style(
							s.Height(28), s.Padding(0, 12), s.Radius(8),
							s.Position(s.Relative), s.Align(s.Center), s.Justify(s.Center),
						).Children(func() {
							if active {
								a.selectionPill("gacha-view-mode", 8, a.pal.paper, selectionPillMotion,
									s.ZIndex(0), s.Shadow(pillIndicatorShadow)).Key("pill")
							}
							ui.Text(label).Style(
								s.FontSize(12), s.FontWeight(s.Semibold), s.TextColor(mfg),
								s.NoWrap(true), s.Position(s.Relative), s.ZIndex(1),
							)
						})
						b.OnClick(func() {
							if a.gachaState.viewMode != idx {
								a.gachaState.viewMode = idx
								a.gachaState.pageIndex = 0
								a.invalidate()
							}
						})
					}
				})
				a.gachaSecondaryButton("导入", a.importGachaJSON)
				a.gachaSecondaryButton("导出", a.exportGachaJSON)
				syncLabel := "同步抽卡记录"
				if a.gachaState.syncing {
					syncLabel = "同步中…"
				}
				a.gachaPrimaryButton(syncLabel, !a.gachaState.syncing, a.syncGachaFromPlugin)
			})

			if a.gachaState.message != "" {
				msgBg := a.pal.accentSoft
				msgColor := a.pal.accent
				if a.gachaState.isError {
					msgBg = s.RGBA(220, 68, 68, 0.10)
					msgColor = s.RGB(190, 48, 48)
				}
				ui.Row().Style(
					s.Width(s.Fill), s.Padding(10, 14), s.Radius(10),
					s.Background(msgBg), s.Align(s.Center),
				).Children(func() {
					ui.Text(a.gachaState.message).Style(s.FontSize(12), s.TextColor(msgColor))
				})
			}

			if sum.TotalPulls == 0 {
				ui.Column().Style(
					s.Width(s.Fill), s.Padding(48, 24), s.Radius(14),
					s.Background(a.pal.paper), s.BorderColor(a.pal.line), s.BorderWidth(1),
					s.Align(s.Center), s.Gap(10),
				).Children(func() {
					ui.Text("暂无抽卡记录").Style(s.FontSize(15), s.FontWeight(s.Semibold))
					ui.Text("进入游戏大世界并开启内置插件后，点击右上角「同步抽卡记录」即可一键读取全卡池历史并永久存档。").Style(s.FontSize(12), s.TextColor(a.pal.muted))
				})
				return
			}

			if a.gachaState.viewMode == 0 {
				a.gachaOverviewView(&sum)
			} else {
				a.gachaDetailView(&sum)
			}
		})
	})
}

// gachaOverviewView 展示顶部精简汇总条 + 2 列多卡池并排分析卡片网格。
func (a *nativeApp) gachaOverviewView(sum *data.GachaSummary) {
	// 顶部 4 格精简汇总卡
	ui.Row().Style(s.Width(s.Fill), s.Gap(12)).Children(func() {
		a.gachaStatCard(
			"累计总抽数",
			fmt.Sprintf("%d 抽", sum.TotalPulls),
			fmt.Sprintf("5★ %d · 4★ %d · 3★ %d", sum.Total5, sum.Total4, sum.Total3),
			a.pal.ink,
		)
		rateHint := "综合出金率 —"
		if sum.TotalPulls > 0 {
			rateHint = fmt.Sprintf("综合出金率 %.2f%%", sum.Rate5)
		}
		a.gachaStatCard(
			"累计获得 5★",
			fmt.Sprintf("%d 金", sum.Total5),
			rateHint,
			s.RGB(205, 134, 24),
		)
		avgTitle := "限定池平均出金"
		avgText := "—"
		avgHint := "弦定 + 羁点 · 100% 不歪"
		if sum.Limited5 > 0 {
			avgText = fmt.Sprintf("%.1f 抽", sum.LimitedAvgPity5)
			avgHint = fmt.Sprintf("弦定 + 羁点共 %d 抽 · %d 金", sum.LimitedPulls, sum.Limited5)
		} else if sum.Total5 > 0 {
			avgTitle = "全池平均出金"
			avgText = fmt.Sprintf("%.1f 抽", sum.AvgPity5)
			avgHint = fmt.Sprintf("全部卡池共 %d 金", sum.Total5)
		}
		a.gachaStatCard(avgTitle, avgText, avgHint, a.pal.ink)

		luckVal := "—"
		luckHint := "暂无 5★ 出金样本"
		luckCol := a.pal.muted
		if sum.LuckLevel != "" {
			luckVal = sum.LuckLevel
			luckCol, _ = gachaLuckColors(sum.LuckTag)
			luckHint = fmt.Sprintf("最欧 %d 抽 · 最非 %d 抽", sum.MinPity5, sum.MaxPity5)
		}
		a.gachaStatCard("综合欧非评价", luckVal, luckHint, luckCol)
	})

	// 2 列并排卡池分析卡片网格（一屏看全所有卡池保底进度与出金走势）
	cats := sum.Categories
	for i := 0; i < len(cats); i += 2 {
		left := cats[i]
		hasRight := i+1 < len(cats)
		var right data.GachaCategoryStats
		if hasRight {
			right = cats[i+1]
		}
		ui.Row().Style(s.Width(s.Fill), s.Gap(14), s.Align(s.Start)).Children(func() {
			ui.Box().Style(s.Grow(1), s.Basis(0), s.MinWidth(0)).Children(func() {
				a.gachaPoolOverviewCard(&left)
			})
			ui.Box().Style(s.Grow(1), s.Basis(0), s.MinWidth(0)).Children(func() {
				if hasRight {
					a.gachaPoolOverviewCard(&right)
				}
			})
		})
	}
}

// gachaPoolOverviewCard 渲染单个卡池的完整分析卡片（保底进度 + 指标 + 紧凑出金条）。
func (a *nativeApp) gachaPoolOverviewCard(st *data.GachaCategoryStats) {
	pityMax := st.Meta.Pity5
	if pityMax <= 0 {
		pityMax = 90
	}
	pity4Max := st.Meta.Pity4
	if pity4Max <= 0 {
		pity4Max = 10
	}
	curPity5 := st.CurrentPity5
	if st.TotalPulls == 0 && st.ServerPity5 > 0 {
		curPity5 = st.ServerPity5
	}
	remain5 := pityMax - curPity5
	if remain5 < 0 {
		remain5 = 0
	}
	ratio5 := float32(curPity5) / float32(pityMax)
	if ratio5 > 1 {
		ratio5 = 1
	}
	curPity4 := st.CurrentPity4
	if curPity4 > pity4Max {
		curPity4 = pity4Max
	}
	ratio4 := float32(curPity4) / float32(pity4Max)
	if ratio4 > 1 {
		ratio4 = 1
	}

	ui.Column().Style(
		s.Width(s.Fill),
		s.Padding(16, 18), s.Radius(14),
		s.Background(a.pal.paper), s.BorderColor(a.pal.line), s.BorderWidth(1),
		s.Gap(12),
	).Children(func() {
		// 卡片头：池名 + 机制副标 + 欧非标签 + 总抽数
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
			ui.Column().Style(s.Gap(2)).Children(func() {
				ui.Row().Style(s.Align(s.Center), s.Gap(6)).Children(func() {
					ui.Text(st.Meta.Name).Style(s.FontSize(15), s.FontWeight(s.Bold))
					if st.LuckLevel != "" {
						fg, bg := gachaLuckColors(st.LuckTag)
						ui.Text(st.LuckLevel).Style(
							s.FontSize(10), s.FontWeight(s.Bold), s.TextColor(fg),
							s.Padding(1, 7), s.Radius(999), s.Background(bg),
						)
					}
				})
				ui.Text(gachaCategoryRuleText(st.Meta)).Style(s.FontSize(11), s.TextColor(a.pal.muted))
			})
			ui.Box().Style(s.Grow(1))
			ui.Row().Style(s.Align(s.Baseline), s.Gap(2)).Children(func() {
				ui.Text(fmt.Sprintf("%d", st.TotalPulls)).Style(s.FontSize(20), s.FontWeight(s.Bold), s.TextColor(a.pal.ink))
				ui.Text("抽").Style(s.FontSize(11), s.TextColor(a.pal.muted))
			})
		})

		// 双保底进度区（5★ + 4★）
		pityCol := gachaPityColor(curPity5, pityMax)
		ui.Column().Style(
			s.Width(s.Fill), s.Padding(10, 12), s.Radius(10),
			s.Background(a.pal.surface), s.Gap(8),
		).Children(func() {
			// 5★ 保底行
			ui.Column().Style(s.Width(s.Fill), s.Gap(5)).Children(func() {
				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center)).Children(func() {
					ui.Text("5★ 保底已垫").Style(s.FontSize(11), s.TextColor(a.pal.muted))
					ui.Text(fmt.Sprintf(" %d / %d", curPity5, pityMax)).Style(s.FontSize(12), s.FontWeight(s.Bold), s.TextColor(pityCol))
					ui.Box().Style(s.Grow(1))
					rightTip := fmt.Sprintf("距保底最多 %d 抽", remain5)
					if st.ServerPity5 >= 0 && st.ServerPity5 != st.CurrentPity5 {
						rightTip = fmt.Sprintf("游戏实时 %d · 距保底最多 %d 抽", st.ServerPity5, remain5)
					}
					ui.Text(rightTip).Style(s.FontSize(11), s.TextColor(a.pal.muted))
				})
				ui.Box().Style(s.Width(s.Fill), s.Height(7), s.Radius(999), s.Background(a.pal.paper), s.Overflow(s.Clip)).Children(func() {
					if curPity5 > 0 {
						pct := ratio5 * 100
						if pct < 3 {
							pct = 3
						}
						ui.Box().Style(s.Width(s.Percent(pct)), s.Height(s.Fill), s.Radius(999), s.Background(pityCol))
					}
				})
			})
			// 4★ 保底行
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
				ui.Text(fmt.Sprintf("4★ 已垫 %d / %d", curPity4, pity4Max)).Style(s.FontSize(10), s.TextColor(a.pal.muted), s.Width(82), s.NoShrink(true))
				ui.Box().Style(s.Grow(1), s.Height(4), s.Radius(999), s.Background(a.pal.paper), s.Overflow(s.Clip)).Children(func() {
					if curPity4 > 0 {
						pct := ratio4 * 100
						if pct < 6 {
							pct = 6
						}
						ui.Box().Style(s.Width(s.Percent(pct)), s.Height(s.Fill), s.Radius(999), s.Background(s.RGB(142, 101, 218)))
					}
				})
			})
		})

		// 4 格核心指标行
		ui.Row().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
			rate5Str := "—"
			if st.TotalPulls > 0 {
				rate5Str = fmt.Sprintf("%.2f%%", st.Rate5)
			}
			a.gachaMiniMetric("5★ 数量", fmt.Sprintf("%d", st.Count5), rate5Str, s.RGB(205, 134, 24))

			avg5Str := "—"
			if st.Count5 > 0 {
				avg5Str = fmt.Sprintf("%.1f", st.AvgPity5)
			}
			a.gachaMiniMetric("平均出金", avg5Str, "抽 / 金", a.pal.ink)

			rangeStr := "—"
			if st.Count5 > 0 {
				rangeStr = fmt.Sprintf("%d / %d", st.MinPity5, st.MaxPity5)
			}
			a.gachaMiniMetric("最欧 / 最非", rangeStr, "单金抽数", a.pal.ink)

			avg4Hint := "均 — 抽"
			if st.Count4 > 0 {
				avg4Hint = fmt.Sprintf("均 %.1f 抽", st.AvgPity4)
			}
			a.gachaMiniMetric("4★ 数量", fmt.Sprintf("%d", st.Count4), avg4Hint, s.RGB(122, 82, 200))
		})

		// 5★ 出金走势列表头
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(6)).Children(func() {
			ui.Text(fmt.Sprintf("5★ 出金走势（%d）", len(st.FiveStars))).Style(s.FontSize(12), s.FontWeight(s.Semibold))
			if span := gachaTimeSpanText(st.FirstTime, st.LastTime); span != "" {
				ui.Text(span).Style(s.FontSize(10), s.TextColor(a.pal.muted))
			}
			ui.Box().Style(s.Grow(1))
			if st.TotalPulls > 0 {
				poolTypeID := st.Meta.ID
				link := motionButton().Style(
					s.Padding(2, 8), s.Radius(6),
					s.Hover(s.Background(a.pal.surface)),
				).Children(func() {
					ui.Text("查看明细 ›").Style(s.FontSize(11), s.TextColor(a.pal.accent), s.NoWrap(true))
				})
				link.OnClick(func() {
					a.gachaState.activeType = poolTypeID
					a.gachaState.viewMode = 1
					a.gachaState.starFilter = 0
					a.gachaState.pageIndex = 0
					a.invalidate()
				})
			}
		})

		// 5★ 出金紧凑条形列表
		if len(st.FiveStars) == 0 && curPity5 == 0 {
			ui.Text("该卡池暂无抽卡记录").Style(s.FontSize(11), s.TextColor(a.pal.muted), s.Padding(6, 0))
		} else {
			ui.Column().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
				// 当前已垫占位条（便于与下方历史出金直观对比）
				if curPity5 > 0 && st.TotalPulls > 0 {
					barPct := ratio5 * 100
					if barPct < 5 {
						barPct = 5
					}
					ui.Row().Style(
						s.Width(s.Fill), s.Padding(6, 10), s.Radius(9),
						s.Background(a.pal.surface), s.Align(s.Center), s.Gap(8),
					).Children(func() {
						a.gachaSmallBadge("垫", a.pal.muted)
						ui.Text("当前已垫").Style(s.Width(76), s.NoShrink(true), s.FontSize(12), s.TextColor(a.pal.muted), s.NoWrap(true))
						ui.Box().Style(s.Grow(1), s.Height(8), s.Radius(999), s.Background(a.pal.paper), s.Overflow(s.Clip)).Children(func() {
							ui.Box().Style(s.Width(s.Percent(barPct)), s.Height(s.Fill), s.Radius(999), s.Background(s.RGBA(pityCol.R, pityCol.G, pityCol.B, 0.55)))
						})
						ui.Text(fmt.Sprintf("%d 抽", curPity5)).Style(
							s.Width(46), s.NoShrink(true), s.FontSize(12), s.FontWeight(s.Semibold), s.TextColor(pityCol), s.TextAlign(s.End),
						)
						ui.Text("进行中").Style(s.Width(38), s.NoShrink(true), s.FontSize(10), s.TextColor(a.pal.muted), s.TextAlign(s.End))
					})
				}

				for _, item := range st.FiveStars {
					fs := item
					barPct := float32(fs.PityUsed) * 100 / float32(pityMax)
					if barPct < 5 {
						barPct = 5
					}
					if barPct > 100 {
						barPct = 100
					}
					rowCol := gachaPityColor(fs.PityUsed, pityMax)
					rowBtn := motionButton().Style(
						s.Width(s.Fill), s.Padding(6, 10), s.Radius(9),
						s.Background(a.pal.surface), s.Align(s.Center), s.Gap(8),
						s.Hover(s.Background(a.pal.hover)),
					).Children(func() {
						if bmp := a.gachaItemBitmap(fs.Kind, fs.Record.ItemID); bmp != nil {
							ui.Image(bmp).Fit(ui.Cover).Style(s.Width(28), s.Height(28), s.Radius(7), s.NoShrink(true))
						} else if fs.Kind == "hero" {
							a.gachaSmallBadge("角", s.RGB(205, 134, 24))
						} else {
							a.gachaSmallBadge("灵", s.RGB(142, 101, 218))
						}
						ui.Text(fs.Name).Style(s.Width(76), s.NoShrink(true), s.FontSize(12), s.FontWeight(s.Semibold), s.NoWrap(true))
						ui.Box().Style(s.Grow(1), s.Height(8), s.Radius(999), s.Background(a.pal.paper), s.Overflow(s.Clip)).Children(func() {
							ui.Box().Style(s.Width(s.Percent(barPct)), s.Height(s.Fill), s.Radius(999), s.Background(rowCol))
						})
						ui.Text(fmt.Sprintf("%d 抽", fs.PityUsed)).Style(
							s.Width(46), s.NoShrink(true), s.FontSize(12), s.FontWeight(s.Bold), s.TextColor(rowCol), s.TextAlign(s.End),
						)
						dateStr := "—"
						if fs.Record.GachaTime > 0 {
							dateStr = time.Unix(fs.Record.GachaTime, 0).Local().Format("01-02")
						}
						ui.Text(dateStr).Style(s.Width(38), s.NoShrink(true), s.FontSize(10), s.TextColor(a.pal.muted), s.TextAlign(s.End))
					})
					rowBtn.OnClick(func() {
						a.openGachaItemDetail(rowBtn, fs.Kind, fs.Record.ItemID, fs.Name, 5, fs.PityUsed)
					})
				}
			})
		}
	})
}

// gachaDetailView 展示按卡池大类与星级筛选的分页流水明细。
func (a *nativeApp) gachaDetailView(sum *data.GachaSummary) {
	// 卡池大类筛选栏（支持「全部」+ 各大类）
	ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
		a.gachaFilterChip("全部卡池", sum.TotalPulls, a.gachaState.activeType == 0, func() {
			if a.gachaState.activeType != 0 {
				a.gachaState.activeType = 0
				a.gachaState.pageIndex = 0
				a.invalidate()
			}
		})
		for _, catSt := range sum.Categories {
			st := catSt
			a.gachaFilterChip(st.Meta.Name, st.TotalPulls, a.gachaState.activeType == st.Meta.ID, func() {
				if a.gachaState.activeType != st.Meta.ID {
					a.gachaState.activeType = st.Meta.ID
					a.gachaState.pageIndex = 0
					a.invalidate()
				}
			})
		}
	})

	// 聚合目标记录（单池直接取 st.Records，全部时合并按时间倒序）
	var records []data.GachaResolvedRecord
	if a.gachaState.activeType == 0 {
		for _, st := range sum.Categories {
			records = append(records, st.Records...)
		}
		// 按时间从新到旧排序
		for i := 1; i < len(records); i++ {
			cur := records[i]
			j := i - 1
			for j >= 0 && (records[j].Record.GachaTime < cur.Record.GachaTime ||
				(records[j].Record.GachaTime == cur.Record.GachaTime && records[j].Record.RecordID < cur.Record.RecordID) ||
				(records[j].Record.GachaTime == cur.Record.GachaTime && records[j].Record.RecordID == cur.Record.RecordID && records[j].Record.SubIndex < cur.Record.SubIndex)) {
				records[j+1] = records[j]
				j--
			}
			records[j+1] = cur
		}
	} else if st := sum.ByType[a.gachaState.activeType]; st != nil {
		records = st.Records
	}

	a.gachaDetailTableRecords(records)
}

func (a *nativeApp) gachaFilterChip(label string, count int, active bool, onClick func()) {
	fg := a.pal.ink
	if active {
		fg = a.pal.accent
	}
	btn := motionButton().Style(
		s.Height(32), s.Padding(0, 12), s.Radius(9),
		s.Background(a.pal.paper), s.BorderColor(a.pal.line), s.BorderWidth(1),
		s.Position(s.Relative), s.Align(s.Center), s.Gap(6),
	).Children(func() {
		if active {
			a.selectionPill("gacha-pool-tab", 9, a.pal.accentSoft, selectionPillMotion,
				s.ZIndex(0), s.BorderWidth(1), s.BorderColor(a.pal.accent)).Key("pill")
		}
		ui.Text(label).Style(
			s.FontSize(12), s.FontWeight(s.Semibold), s.TextColor(fg),
			s.NoWrap(true), s.Position(s.Relative), s.ZIndex(1),
		)
		ui.Text(fmt.Sprintf("%d", count)).Style(
			s.FontSize(11), s.TextColor(a.pal.muted),
			s.NoWrap(true), s.Position(s.Relative), s.ZIndex(1),
		)
	})
	if onClick != nil {
		btn.OnClick(onClick)
	}
}

func (a *nativeApp) gachaDetailTableRecords(records []data.GachaResolvedRecord) {
	filtered := make([]data.GachaResolvedRecord, 0, len(records))
	for _, r := range records {
		if a.gachaState.starFilter == 0 || r.Stars == a.gachaState.starFilter {
			filtered = append(filtered, r)
		}
	}
	totalPages := (len(filtered) + gachaDetailPageSize - 1) / gachaDetailPageSize
	if totalPages == 0 {
		totalPages = 1
	}
	if a.gachaState.pageIndex >= totalPages {
		a.gachaState.pageIndex = totalPages - 1
	}
	if a.gachaState.pageIndex < 0 {
		a.gachaState.pageIndex = 0
	}
	start := a.gachaState.pageIndex * gachaDetailPageSize
	end := start + gachaDetailPageSize
	if end > len(filtered) {
		end = len(filtered)
	}

	ui.Column().Style(
		s.Width(s.Fill), s.Padding(16, 18), s.Radius(14),
		s.Background(a.pal.paper), s.BorderColor(a.pal.line), s.BorderWidth(1),
		s.Gap(10),
	).Children(func() {
		// 筛选与分页头
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
			stars := []struct {
				val   int
				label string
			}{{0, "全部"}, {5, "5★"}, {4, "4★"}, {3, "3★"}}
			ui.Row().Style(s.Background(a.pal.surface), s.Radius(9), s.Padding(2), s.Gap(2)).Children(func() {
				for _, sf := range stars {
					v := sf.val
					active := a.gachaState.starFilter == v
					fg := a.pal.muted
					weight := s.Medium
					if active {
						fg = a.pal.accent
						weight = s.Semibold
					}
					b := ui.ButtonBase().Style(
						s.Height(24), s.Padding(0, 10), s.Radius(7),
						s.Position(s.Relative), s.Align(s.Center), s.Justify(s.Center),
					).Children(func() {
						if active {
							a.selectionPill("gacha-star-filter", 7, a.pal.paper, selectionPillMotion,
								s.ZIndex(0), s.Shadow(pillIndicatorShadow)).Key("pill")
						}
						ui.Text(sf.label).Style(
							s.FontSize(12), s.FontWeight(weight), s.TextColor(fg),
							s.NoWrap(true), s.Position(s.Relative), s.ZIndex(1),
						)
					})
					b.OnClick(func() {
						if a.gachaState.starFilter != v {
							a.gachaState.starFilter = v
							a.gachaState.pageIndex = 0
							a.invalidate()
						}
					})
				}
			})
			ui.Box().Style(s.Grow(1))
			ui.Text(fmt.Sprintf("共 %d 条 · 第 %d / %d 页", len(filtered), a.gachaState.pageIndex+1, totalPages)).Style(s.FontSize(11), s.TextColor(a.pal.muted))
			a.gachaPageButton("上一页", a.gachaState.pageIndex > 0, func() {
				a.gachaState.pageIndex--
				a.invalidate()
			})
			a.gachaPageButton("下一页", a.gachaState.pageIndex+1 < totalPages, func() {
				a.gachaState.pageIndex++
				a.invalidate()
			})
		})

		// 表头
		ui.Row().Style(s.Width(s.Fill), s.Padding(6, 10), s.Radius(8), s.Background(a.pal.surface), s.Gap(10)).Children(func() {
			ui.Text("#").Style(s.Width(44), s.FontSize(11), s.TextColor(a.pal.muted))
			ui.Text("星级").Style(s.Width(44), s.FontSize(11), s.TextColor(a.pal.muted))
			ui.Text("名称").Style(s.Grow(1), s.FontSize(11), s.TextColor(a.pal.muted))
			ui.Text("类型").Style(s.Width(52), s.FontSize(11), s.TextColor(a.pal.muted))
			ui.Text("卡池").Style(s.Width(130), s.FontSize(11), s.TextColor(a.pal.muted))
			ui.Text("时间").Style(s.Width(126), s.FontSize(11), s.TextColor(a.pal.muted), s.TextAlign(s.End))
		})

		if start >= end {
			ui.Text("当前筛选条件下暂无记录。").Style(s.FontSize(12), s.TextColor(a.pal.muted), s.Padding(12, 0))
			return
		}
		for _, itemRec := range filtered[start:end] {
			r := itemRec
			rowColor := a.pal.ink
			starBg := a.pal.surface
			starFg := a.pal.muted
			switch r.Stars {
			case 5:
				rowColor = s.RGB(196, 120, 16)
				starBg = s.RGBA(235, 168, 40, 0.16)
				starFg = s.RGB(185, 114, 14)
			case 4:
				rowColor = s.RGB(122, 82, 200)
				starBg = s.RGBA(142, 101, 218, 0.14)
				starFg = s.RGB(122, 82, 200)
			}
			kindText := "灵子"
			if r.Kind == "hero" {
				kindText = "角色"
			}
			rowRender := func() {
				ui.Text(fmt.Sprintf("%d", r.PullNo)).Style(s.Width(44), s.FontSize(12), s.TextColor(a.pal.muted))
				ui.Row().Style(s.Width(44)).Children(func() {
					ui.Text(fmt.Sprintf("%d★", r.Stars)).Style(
						s.FontSize(11), s.FontWeight(s.Semibold), s.TextColor(starFg),
						s.Padding(1, 6), s.Radius(6), s.Background(starBg),
					)
				})
				ui.Row().Style(s.Grow(1), s.Align(s.Center), s.Gap(7), s.MinWidth(0)).Children(func() {
					if r.Stars >= 4 {
						if bmp := a.gachaItemBitmap(r.Kind, r.Record.ItemID); bmp != nil {
							ui.Image(bmp).Fit(ui.Cover).Style(s.Width(22), s.Height(22), s.Radius(5), s.NoShrink(true))
						}
					}
					ui.Text(r.Name).Style(s.FontSize(12), s.FontWeight(s.Semibold), s.TextColor(rowColor), s.NoWrap(true))
				})
				ui.Text(kindText).Style(s.Width(52), s.FontSize(12), s.TextColor(a.pal.muted))
				ui.Text(r.PoolName).Style(s.Width(130), s.FontSize(12), s.TextColor(a.pal.muted), s.NoWrap(true))
				ui.Text(time.Unix(r.Record.GachaTime, 0).Local().Format("2006-01-02 15:04")).Style(
					s.Width(126), s.FontSize(11), s.TextColor(a.pal.muted), s.TextAlign(s.End),
				)
			}
			if r.Stars >= 4 {
				btn := motionButton().Style(
					s.Width(s.Fill), s.Padding(7, 10), s.Radius(8), s.Align(s.Center), s.Gap(10),
					s.BorderColor(a.pal.line), s.BorderWidth(0, 0, 1, 0),
					s.Hover(s.Background(a.pal.surface)),
				).Children(rowRender)
				btn.OnClick(func() {
					a.openGachaItemDetail(btn, r.Kind, r.Record.ItemID, r.Name, r.Stars, 0)
				})
			} else {
				ui.Row().Style(
					s.Width(s.Fill), s.Padding(7, 10), s.Align(s.Center), s.Gap(10),
					s.BorderColor(a.pal.line), s.BorderWidth(0, 0, 1, 0),
				).Children(rowRender)
			}
		}
	})
}

func (a *nativeApp) gachaStatCard(title, value, hint string, valColor s.Color) {
	ui.Column().Style(
		s.Grow(1), s.Basis(0), s.MinWidth(0),
		s.Padding(14, 16), s.Radius(14),
		s.Background(a.pal.paper), s.BorderColor(a.pal.line), s.BorderWidth(1),
		s.Gap(4),
	).Children(func() {
		ui.Text(title).Style(s.FontSize(12), s.TextColor(a.pal.muted))
		ui.Text(value).Style(s.FontSize(21), s.FontWeight(s.Bold), s.TextColor(valColor))
		ui.Text(hint).Style(s.FontSize(11), s.TextColor(a.pal.muted))
	})
}

func (a *nativeApp) gachaMiniMetric(label, value, sub string, valColor s.Color) {
	ui.Column().Style(
		s.Grow(1), s.Basis(0), s.MinWidth(0),
		s.Padding(8, 10), s.Radius(9),
		s.Background(a.pal.surface), s.Gap(2),
	).Children(func() {
		ui.Text(label).Style(s.FontSize(10), s.TextColor(a.pal.muted), s.NoWrap(true))
		ui.Text(value).Style(s.FontSize(14), s.FontWeight(s.Bold), s.TextColor(valColor), s.NoWrap(true))
		ui.Text(sub).Style(s.FontSize(10), s.TextColor(a.pal.muted), s.NoWrap(true))
	})
}

func (a *nativeApp) gachaSmallBadge(label string, col s.Color) {
	ui.Box().Style(
		s.Width(28), s.Height(28), s.Radius(7), s.NoShrink(true),
		s.Background(s.RGBA(col.R, col.G, col.B, 0.14)),
		s.Align(s.Center), s.Justify(s.Center),
	).Children(func() {
		ui.Text(label).Style(s.FontSize(12), s.FontWeight(s.Bold), s.TextColor(col))
	})
}

// gachaItemBitmap 优先加载内置高清图标，未命中时回退读取从游戏内实时缓存的 96x96 PNG 图标。
func (a *nativeApp) gachaItemBitmap(kind string, itemID int) *ui.Bitmap {
	if itemID <= 0 {
		return nil
	}
	assetPath := fmt.Sprintf("souls/%d.webp", itemID)
	if kind == "hero" {
		assetPath = fmt.Sprintf("heroes/%d.webp", itemID)
	}
	if bmp := a.assets.bitmap(assetPath, 64); bmp != nil {
		return bmp
	}
	cacheKey := fmt.Sprintf("%s:%d", kind, itemID)
	if a.gachaState.iconCache != nil {
		if bmp, ok := a.gachaState.iconCache[cacheKey]; ok {
			return bmp
		}
	} else {
		a.gachaState.iconCache = make(map[string]*ui.Bitmap)
	}
	diskPath := data.GachaIconCachePath(kind, itemID)
	if diskPath == "" {
		a.gachaState.iconCache[cacheKey] = nil
		return nil
	}
	raw, err := os.ReadFile(diskPath)
	if err != nil {
		a.gachaState.iconCache[cacheKey] = nil
		return nil
	}
	img, _, err := image.Decode(bytes.NewReader(raw))
	if err != nil {
		a.gachaState.iconCache[cacheKey] = nil
		return nil
	}
	bmp := ui.NewBitmap(img)
	a.gachaState.iconCache[cacheKey] = bmp
	return bmp
}

func gachaCategoryRuleText(meta data.GachaCategoryMeta) string {
	pity := meta.Pity5
	if pity <= 0 {
		pity = 90
	}
	switch meta.ID {
	case 1:
		return fmt.Sprintf("角色限定 · %d 抽保底 · 100%% 不歪", pity)
	case 2:
		return fmt.Sprintf("灵子限定 · %d 抽保底 · 100%% 不歪", pity)
	case 9:
		return fmt.Sprintf("角色常驻 · %d 抽保底", pity)
	case 10:
		return fmt.Sprintf("灵子常驻 · %d 抽保底", pity)
	case 8:
		return fmt.Sprintf("新手专属 · %d 抽保底", pity)
	default:
		return fmt.Sprintf("%d 抽保底", pity)
	}
}

func gachaTimeSpanText(first, last int64) string {
	if first <= 0 || last <= 0 {
		return ""
	}
	f := time.Unix(first, 0).Local()
	l := time.Unix(last, 0).Local()
	if f.Format("2006-01-02") == l.Format("2006-01-02") {
		return f.Format("2006-01-02")
	}
	if f.Year() == l.Year() {
		return fmt.Sprintf("%s ~ %s", f.Format("01-02"), l.Format("01-02"))
	}
	return fmt.Sprintf("%s ~ %s", f.Format("2006-01-02"), l.Format("2006-01-02"))
}

func gachaLuckColors(tag string) (fg, bg s.Color) {
	switch tag {
	case "lucky":
		return s.RGB(28, 142, 82), s.RGBA(42, 157, 94, 0.14)
	case "good":
		return s.RGB(42, 134, 188), s.RGBA(56, 152, 210, 0.14)
	case "normal":
		return s.RGB(185, 118, 18), s.RGBA(217, 138, 28, 0.14)
	case "unlucky":
		return s.RGB(206, 92, 34), s.RGBA(224, 108, 44, 0.14)
	default:
		return s.RGB(196, 48, 48), s.RGBA(214, 69, 69, 0.14)
	}
}

func (a *nativeApp) gachaPrimaryButton(label string, enabled bool, onClick func()) {
	bg := a.pal.accent
	if !enabled {
		bg = a.pal.muted
	}
	btn := motionButton().Style(
		s.Height(32), s.Padding(0, 14), s.Radius(9),
		s.Background(bg), s.Align(s.Center), s.NoShrink(true),
	).Children(func() {
		ui.Text(label).Style(s.FontSize(12), s.FontWeight(s.Semibold), s.TextColor(s.RGB(255, 255, 255)), s.NoWrap(true))
	})
	if enabled && onClick != nil {
		btn.OnClick(onClick)
	}
}

func (a *nativeApp) gachaSecondaryButton(label string, onClick func()) {
	btn := motionButton().Style(
		s.Height(32), s.Padding(0, 12), s.Radius(9),
		s.Background(a.pal.paper), s.BorderColor(a.pal.line), s.BorderWidth(1),
		s.Align(s.Center), s.NoShrink(true),
		s.Hover(s.Background(a.pal.hover)),
	).Children(func() {
		ui.Text(label).Style(s.FontSize(12), s.TextColor(a.pal.ink), s.NoWrap(true))
	})
	if onClick != nil {
		btn.OnClick(onClick)
	}
}

func (a *nativeApp) gachaPageButton(label string, enabled bool, onClick func()) {
	fg := a.pal.ink
	if !enabled {
		fg = a.pal.muted
	}
	btn := motionButton().Style(
		s.Height(26), s.Padding(0, 10), s.Radius(7),
		s.Background(a.pal.surface), s.Align(s.Center),
	).Children(func() {
		ui.Text(label).Style(s.FontSize(11), s.TextColor(fg), s.NoWrap(true))
	})
	if enabled && onClick != nil {
		btn.OnClick(onClick)
	}
}

func gachaPityColor(pity, maxPity int) s.Color {
	if maxPity <= 0 {
		maxPity = 90
	}
	ratio := float64(pity) / float64(maxPity)
	switch {
	case ratio <= 0.50:
		return s.RGB(42, 157, 94) // 欧：翠绿
	case ratio <= 0.78:
		return s.RGB(217, 138, 28) // 稳：琥珀橙
	default:
		return s.RGB(214, 69, 69) // 非：绯红
	}
}

func gachaPityBg(pity, maxPity int) s.Color {
	c := gachaPityColor(pity, maxPity)
	return s.RGBA(c.R, c.G, c.B, 0.13)
}
