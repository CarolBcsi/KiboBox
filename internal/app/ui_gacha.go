package app

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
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
	activeType int    // 当前选中的卡池大类（默认 1 弦定观测）
	viewMode   int    // 0 出金统计 / 1 全部明细
	starFilter int    // 明细筛选：0 全部 / 5 / 4 / 3
	pageIndex  int    // 明细分页（从 0 开始）
	syncing    bool
	message    string
	isError    bool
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
	if a.gachaState.activeType == 0 {
		a.gachaState.activeType = 1
	}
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
			base := a.gachaState.archive
			if incoming.PlayerUID != "" && incoming.PlayerUID != base.PlayerUID {
				if existing, ok, loadErr := data.LoadGachaArchive(incoming.PlayerUID); loadErr == nil && ok {
					base = existing
				} else {
					base = data.GachaArchive{PlayerUID: incoming.PlayerUID, PlayerName: incoming.PlayerName}
				}
			}
			merged, added := data.MergeGachaArchive(base, incoming)
			if saveErr := data.SaveGachaArchive(merged); saveErr != nil {
				a.gachaState.isError = true
				a.gachaState.message = "已拉取数据但保存本地存档失败：" + saveErr.Error()
				a.invalidate()
				return
			}
			a.gachaState.archive = merged
			a.gachaState.loaded = true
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
			merged, added := data.MergeGachaArchive(a.gachaState.archive, incoming)
			if saveErr := data.SaveGachaArchive(merged); saveErr != nil {
				a.gachaState.isError = true
				a.gachaState.message = "保存合并存档失败：" + saveErr.Error()
				a.invalidate()
				return
			}
			a.gachaState.archive = merged
			a.gachaState.loaded = true
			if merged.PlayerUID != "" {
				a.gachaState.loadedUID = merged.PlayerUID
			}
			a.gachaState.isError = false
			a.gachaState.message = fmt.Sprintf("导入完成：新增 %d 条记录，累计 %d 条", added, len(merged.Records))
			a.invalidate()
		})
	}()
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

	// 确保当前选中的卡池大类有效
	activeStats := sum.ByType[a.gachaState.activeType]
	if activeStats == nil && len(sum.Categories) > 0 {
		a.gachaState.activeType = sum.Categories[0].Meta.ID
		activeStats = &sum.Categories[0]
	}

	ui.ScrollView().TrackScroll(a.scrollState("gacha-main")).Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.Padding(24, 30, 32, 30), s.Gap(16)).Children(func() {
			// 页头与操作栏
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(10)).Children(func() {
				ui.Column().Style(s.Gap(3)).Children(func() {
					ui.Row().Style(s.Align(s.Center), s.Gap(10)).Children(func() {
						ui.Text("抽卡分析").Style(s.FontSize(18), s.FontWeight(s.Bold))
						if a.gachaState.archive.PlayerName != "" {
							ui.Text(a.gachaState.archive.PlayerName).Style(
								s.FontSize(11), s.TextColor(a.pal.muted),
								s.Padding(2, 8), s.Radius(999), s.Background(a.pal.surface),
							)
						}
					})
					sub := "只读读取游戏内抽卡历史并永久本地增量保存"
					if a.gachaState.archive.UpdatedAt != "" {
						if t, err := time.Parse(time.RFC3339, a.gachaState.archive.UpdatedAt); err == nil {
							sub = fmt.Sprintf("最近同步 %s · 本地永久存档 %d 抽", t.Local().Format("01-02 15:04"), sum.TotalPulls)
						}
					}
					ui.Text(sub).Style(s.FontSize(12), s.TextColor(a.pal.muted))
				})
				ui.Box().Style(s.Grow(1))
				a.gachaSecondaryButton("导入 JSON", a.importGachaJSON)
				a.gachaSecondaryButton("导出 JSON", a.exportGachaJSON)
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

			// 顶部 4 格总览统计卡
			ui.Row().Style(s.Width(s.Fill), s.Gap(12)).Children(func() {
				a.gachaStatCard("累计总抽数", fmt.Sprintf("%d", sum.TotalPulls), fmt.Sprintf("4★ %d · 3★ %d", sum.Total4, sum.Total3), a.pal.ink)
				a.gachaStatCard("累计 5★ 数量", fmt.Sprintf("%d", sum.Total5), "含角色与灵子", s.RGB(205, 134, 24))
				avgText := "—"
				if sum.Total5 > 0 {
					avgText = fmt.Sprintf("%.1f 抽", sum.AvgPity5)
				}
				a.gachaStatCard("平均出金抽数", avgText, "按已出 5★ 计算", a.pal.ink)
				rateText := "—"
				if sum.TotalPulls > 0 {
					rateText = fmt.Sprintf("%.2f%%", sum.Rate5)
				}
				a.gachaStatCard("综合 5★ 出率", rateText, "全部卡池汇总", a.pal.accent)
			})

			// 卡池大类切换栏
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
				for _, catSt := range sum.Categories {
					st := catSt
					active := st.Meta.ID == a.gachaState.activeType
					bg := a.pal.paper
					fg := a.pal.ink
					bd := a.pal.line
					if active {
						bg = a.pal.accentSoft
						fg = a.pal.accent
						bd = a.pal.accent
					}
					btn := motionButton().Style(
						s.Height(34), s.Padding(0, 14), s.Radius(10),
						s.Background(bg), s.BorderColor(bd), s.BorderWidth(1),
						s.Align(s.Center), s.Gap(6),
					).Children(func() {
						ui.Text(st.Meta.Name).Style(s.FontSize(13), s.FontWeight(s.Semibold), s.TextColor(fg), s.NoWrap(true))
						ui.Text(fmt.Sprintf("%d", st.TotalPulls)).Style(s.FontSize(11), s.TextColor(a.pal.muted), s.NoWrap(true))
					})
					btn.OnClick(func() {
						if a.gachaState.activeType != st.Meta.ID {
							a.gachaState.activeType = st.Meta.ID
							a.gachaState.pageIndex = 0
							a.invalidate()
						}
					})
				}
				ui.Box().Style(s.Grow(1))
				// 视图模式切换：出金统计 / 全部明细
				ui.Row().Style(s.Background(a.pal.surface), s.Radius(10), s.Padding(3), s.Gap(3)).Children(func() {
					modes := []string{"出金统计", "全部明细"}
					for i, label := range modes {
						idx := i
						active := a.gachaState.viewMode == idx
						mbg := s.RGBA(0, 0, 0, 0)
						mfg := a.pal.muted
						if active {
							mbg = a.pal.paper
							mfg = a.pal.ink
						}
						b := motionButton().Style(
							s.Height(28), s.Padding(0, 12), s.Radius(8),
							s.Background(mbg), s.Align(s.Center),
						).Children(func() {
							ui.Text(label).Style(s.FontSize(12), s.TextColor(mfg), s.NoWrap(true))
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
			})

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

			if activeStats != nil {
				a.gachaCategoryPanel(activeStats)
			}
		})
	})
}

func (a *nativeApp) gachaCategoryPanel(st *data.GachaCategoryStats) {
	pityMax := st.Meta.Pity5
	if pityMax <= 0 {
		pityMax = 90
	}
	curPity := st.CurrentPity5
	if st.TotalPulls == 0 && st.ServerPity5 > 0 {
		curPity = st.ServerPity5
	}
	remain := pityMax - curPity
	if remain < 0 {
		remain = 0
	}
	ratio := float32(curPity) / float32(pityMax)
	if ratio > 1 {
		ratio = 1
	}

	// 当前卡池保底进度卡
	ui.Column().Style(
		s.Width(s.Fill), s.Padding(16, 18), s.Radius(14),
		s.Background(a.pal.paper), s.BorderColor(a.pal.line), s.BorderWidth(1),
		s.Gap(10),
	).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(12)).Children(func() {
			ui.Text(st.Meta.Name).Style(s.FontSize(15), s.FontWeight(s.Bold))
			ui.Text(fmt.Sprintf("已垫 %d / %d 抽", curPity, pityMax)).Style(
				s.FontSize(12), s.FontWeight(s.Semibold), s.TextColor(gachaPityColor(curPity, pityMax)),
				s.Padding(2, 9), s.Radius(999), s.Background(gachaPityBg(curPity, pityMax)),
			)
			if st.ServerPity5 >= 0 && st.ServerPity5 != st.CurrentPity5 {
				ui.Text(fmt.Sprintf("游戏实时保底：%d 抽", st.ServerPity5)).Style(s.FontSize(11), s.TextColor(a.pal.muted))
			}
			ui.Box().Style(s.Grow(1))
			avgStr := "—"
			if st.Count5 > 0 {
				avgStr = fmt.Sprintf("%.1f 抽", st.AvgPity5)
			}
			ui.Text(fmt.Sprintf("共 %d 抽 · 5★ %d（平均 %s） · 4★ %d（%.1f%%） · 距保底最多 %d 抽",
				st.TotalPulls, st.Count5, avgStr, st.Count4, st.Rate4, remain)).Style(s.FontSize(12), s.TextColor(a.pal.muted))
		})
		// 进度条
		ui.Box().Style(s.Width(s.Fill), s.Height(8), s.Radius(999), s.Background(a.pal.surface), s.Overflow(s.Clip)).Children(func() {
			ui.Box().Style(s.Width(s.Percent(ratio*100)), s.Height(s.Fill), s.Radius(999), s.Background(gachaPityColor(curPity, pityMax)))
		})
	})

	if a.gachaState.viewMode == 0 {
		a.gachaFiveStarList(st, pityMax)
	} else {
		a.gachaDetailTable(st)
	}
}

func (a *nativeApp) gachaFiveStarList(st *data.GachaCategoryStats, pityMax int) {
	ui.Column().Style(
		s.Width(s.Fill), s.Padding(16, 18), s.Radius(14),
		s.Background(a.pal.paper), s.BorderColor(a.pal.line), s.BorderWidth(1),
		s.Gap(10),
	).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center)).Children(func() {
			ui.Text(fmt.Sprintf("5★ 出金记录（%d）", len(st.FiveStars))).Style(s.FontSize(14), s.FontWeight(s.Semibold))
			ui.Box().Style(s.Grow(1))
			ui.Text("按出金时间从新到旧排列").Style(s.FontSize(11), s.TextColor(a.pal.muted))
		})
		if len(st.FiveStars) == 0 {
			ui.Text("该卡池暂未统计到 5★ 出金记录。").Style(s.FontSize(12), s.TextColor(a.pal.muted), s.Padding(12, 0))
			return
		}
		for _, item := range st.FiveStars {
			fs := item
			barPct := float32(fs.PityUsed) * 100 / float32(pityMax)
			if barPct < 4 {
				barPct = 4
			}
			if barPct > 100 {
				barPct = 100
			}
			pityCol := gachaPityColor(fs.PityUsed, pityMax)
			ui.Row().Style(
				s.Width(s.Fill), s.Padding(10, 12), s.Radius(10),
				s.Background(a.pal.surface), s.Align(s.Center), s.Gap(12),
			).Children(func() {
				// 头像或灵子徽章
				if fs.Kind == "hero" {
					if bmp := a.assets.bitmap(fmt.Sprintf("heroes/%d.webp", fs.Record.ItemID), 96); bmp != nil {
						ui.Image(bmp).Fit(ui.Cover).Style(s.Width(36), s.Height(36), s.Radius(9), s.NoShrink(true))
					} else {
						a.gachaKindBadge("角", s.RGB(205, 134, 24))
					}
				} else {
					a.gachaKindBadge("灵", s.RGB(142, 101, 218))
				}
				// 名称与卡池信息
				ui.Column().Style(s.Width(170), s.NoShrink(true), s.Gap(2)).Children(func() {
					ui.Row().Style(s.Align(s.Center), s.Gap(6)).Children(func() {
						ui.Text(fs.Name).Style(s.FontSize(13), s.FontWeight(s.Semibold), s.NoWrap(true))
						if fs.UPKnown {
							tag := "歪"
							tbg := s.RGBA(220, 68, 68, 0.14)
							tfg := s.RGB(190, 48, 48)
							if fs.IsUP {
								tag = "UP"
								tbg = s.RGBA(46, 158, 92, 0.14)
								tfg = s.RGB(34, 132, 74)
							}
							ui.Text(tag).Style(s.FontSize(10), s.FontWeight(s.Bold), s.TextColor(tfg), s.Padding(1, 6), s.Radius(999), s.Background(tbg))
						}
					})
					ui.Text(fmt.Sprintf("%s · %s", fs.PoolName, time.Unix(fs.Record.GachaTime, 0).Local().Format("01-02 15:04"))).Style(
						s.FontSize(11), s.TextColor(a.pal.muted), s.NoWrap(true),
					)
				})
				// 欧非进度条
				ui.Box().Style(s.Grow(1), s.Height(10), s.Radius(999), s.Background(a.pal.paper), s.Overflow(s.Clip)).Children(func() {
					ui.Box().Style(s.Width(s.Percent(barPct)), s.Height(s.Fill), s.Radius(999), s.Background(pityCol))
				})
				// 抽数数字
				ui.Text(fmt.Sprintf("%d 抽", fs.PityUsed)).Style(
					s.Width(58), s.NoShrink(true), s.FontSize(14), s.FontWeight(s.Bold), s.TextColor(pityCol), s.TextAlign(s.End),
				)
			})
		}
	})
}

func (a *nativeApp) gachaDetailTable(st *data.GachaCategoryStats) {
	filtered := make([]data.GachaResolvedRecord, 0, len(st.Records))
	for _, r := range st.Records {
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
			for _, sf := range stars {
				v := sf.val
				active := a.gachaState.starFilter == v
				bg := a.pal.surface
				fg := a.pal.muted
				if active {
					bg = a.pal.accentSoft
					fg = a.pal.accent
				}
				b := motionButton().Style(s.Height(26), s.Padding(0, 10), s.Radius(8), s.Background(bg), s.Align(s.Center)).Children(func() {
					ui.Text(sf.label).Style(s.FontSize(12), s.TextColor(fg), s.NoWrap(true))
				})
				b.OnClick(func() {
					if a.gachaState.starFilter != v {
						a.gachaState.starFilter = v
						a.gachaState.pageIndex = 0
						a.invalidate()
					}
				})
			}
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
		for _, r := range filtered[start:end] {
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
			ui.Row().Style(
				s.Width(s.Fill), s.Padding(7, 10), s.Align(s.Center), s.Gap(10),
				s.BorderColor(a.pal.line), s.BorderWidth(0, 0, 1, 0),
			).Children(func() {
				ui.Text(fmt.Sprintf("%d", r.PullNo)).Style(s.Width(44), s.FontSize(12), s.TextColor(a.pal.muted))
				ui.Row().Style(s.Width(44)).Children(func() {
					ui.Text(fmt.Sprintf("%d★", r.Stars)).Style(
						s.FontSize(11), s.FontWeight(s.Semibold), s.TextColor(starFg),
						s.Padding(1, 6), s.Radius(6), s.Background(starBg),
					)
				})
				ui.Text(r.Name).Style(s.Grow(1), s.FontSize(12), s.FontWeight(s.Semibold), s.TextColor(rowColor), s.NoWrap(true))
				ui.Text(kindText).Style(s.Width(52), s.FontSize(12), s.TextColor(a.pal.muted))
				ui.Text(r.PoolName).Style(s.Width(130), s.FontSize(12), s.TextColor(a.pal.muted), s.NoWrap(true))
				ui.Text(time.Unix(r.Record.GachaTime, 0).Local().Format("2006-01-02 15:04")).Style(
					s.Width(126), s.FontSize(11), s.TextColor(a.pal.muted), s.TextAlign(s.End),
				)
			})
		}
	})
}

func (a *nativeApp) gachaStatCard(title, value, hint string, valColor s.Color) {
	ui.Column().Style(
		s.Grow(1), s.Padding(14, 16), s.Radius(14),
		s.Background(a.pal.paper), s.BorderColor(a.pal.line), s.BorderWidth(1),
		s.Gap(4),
	).Children(func() {
		ui.Text(title).Style(s.FontSize(12), s.TextColor(a.pal.muted))
		ui.Text(value).Style(s.FontSize(22), s.FontWeight(s.Bold), s.TextColor(valColor))
		ui.Text(hint).Style(s.FontSize(11), s.TextColor(a.pal.muted))
	})
}

func (a *nativeApp) gachaKindBadge(label string, col s.Color) {
	ui.Box().Style(
		s.Width(36), s.Height(36), s.Radius(9), s.NoShrink(true),
		s.Background(s.RGBA(col.R, col.G, col.B, 0.14)),
		s.Align(s.Center), s.Justify(s.Center),
	).Children(func() {
		ui.Text(label).Style(s.FontSize(14), s.FontWeight(s.Bold), s.TextColor(col))
	})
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
