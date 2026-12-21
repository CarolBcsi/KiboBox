package app

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

type modChecklistItem struct {
	ID    string `json:"id"`
	Label string `json:"label"`
	Meta  string `json:"meta"`
}

type modChecklistGroup struct {
	ID    string             `json:"id"`
	Name  string             `json:"name"`
	Desc  string             `json:"description"`
	Items []modChecklistItem `json:"items"`
}

type modChecklistCatalog struct {
	Schema    int                 `json:"schema"`
	UpdatedAt string              `json:"updated_at"`
	MapName   string              `json:"map_name"`
	Groups    []modChecklistGroup `json:"groups"`
}

type mergedChecklistGroup struct {
	ID            string
	Name          string
	Desc          string
	ToggleKey     string
	ToggleDefault bool
	HasToggle     bool
	Items         []modChecklistItem
}

// resolveModChecklistPath 解析 checklist 的数据源路径（优先 runtime/state/<modID>/，其次 runtime/mods/<modID>/），
// 严格禁止路径穿越。
func resolveModChecklistPath(digest, modID, source string) string {
	clean := filepath.Clean(strings.TrimSpace(source))
	if clean == "" || clean == "." || strings.HasPrefix(clean, "..") || filepath.IsAbs(clean) {
		return ""
	}
	dir, err := petPluginPackageDir(configRoot(), digest)
	if err != nil {
		return ""
	}
	stateBase := filepath.Join(dir, "runtime", "state", modID)
	statePath := filepath.Join(stateBase, clean)
	if rel, err := filepath.Rel(stateBase, statePath); err == nil && !strings.HasPrefix(rel, "..") {
		if _, err := os.Stat(statePath); err == nil {
			return statePath
		}
	}
	modBase := filepath.Join(dir, "runtime", "mods", modID)
	modPath := filepath.Join(modBase, clean)
	if rel, err := filepath.Rel(modBase, modPath); err == nil && !strings.HasPrefix(rel, "..") {
		if _, err := os.Stat(modPath); err == nil {
			return modPath
		}
	}
	return ""
}

func readModChecklistCatalog(digest, modID, source string) (modChecklistCatalog, bool) {
	path := resolveModChecklistPath(digest, modID, source)
	if path == "" {
		return modChecklistCatalog{}, false
	}
	raw, err := os.ReadFile(path)
	if err != nil || len(raw) == 0 || len(raw) > 2<<20 {
		return modChecklistCatalog{}, false
	}
	var cat modChecklistCatalog
	if json.Unmarshal(raw, &cat) != nil {
		return modChecklistCatalog{}, false
	}
	return cat, true
}

// pluginChecklistSourceStamp 返回当前模组所有 checklist 数据源文件的修改时间摘要，供轮询自动重绘。
func pluginChecklistSourceStamp(digest, modID string) string {
	cfg, ok := readPetModConfig(digest, modID)
	if !ok {
		return ""
	}
	var b strings.Builder
	for _, field := range cfg.Fields {
		if field.Type != "checklist" || strings.TrimSpace(field.Source) == "" {
			continue
		}
		path := resolveModChecklistPath(digest, modID, field.Source)
		if path == "" {
			continue
		}
		if st, err := os.Stat(path); err == nil {
			fmt.Fprintf(&b, "%s:%d:%d|", field.Key, st.ModTime().UnixNano(), st.Size())
		}
	}
	return b.String()
}

func parseChecklistSelection(raw string) map[string]bool {
	out := map[string]bool{}
	for _, part := range strings.Split(raw, ",") {
		part = strings.TrimSpace(part)
		if part != "" {
			out[part] = true
		}
	}
	return out
}

func formatChecklistSelection(selected map[string]bool) string {
	ids := make([]string, 0, len(selected))
	for id, on := range selected {
		id = strings.TrimSpace(id)
		if on && id != "" {
			ids = append(ids, id)
		}
	}
	sort.Strings(ids)
	return strings.Join(ids, ",")
}

func cloneChecklistSelection(selected map[string]bool) map[string]bool {
	next := make(map[string]bool, len(selected))
	for k, v := range selected {
		if v {
			next[k] = true
		}
	}
	return next
}

func (a *nativeApp) saveChecklistUpdates(digest, modID string, updates map[string]string) {
	if err := writeModOptions(digest, modID, updates); err != nil {
		a.petPluginMessage = "写入模组清单失败：" + err.Error()
	} else {
		a.petPluginMessage = ""
	}
	a.invalidate()
}

func (a *nativeApp) saveChecklistSelection(digest, modID, fieldKey string, selected map[string]bool) {
	a.saveChecklistUpdates(digest, modID, map[string]string{
		fieldKey: formatChecklistSelection(selected),
	})
}

func mergeChecklistGroups(specs []petModChecklistGroupSpec, cat modChecklistCatalog) []mergedChecklistGroup {
	if len(specs) == 0 {
		out := make([]mergedChecklistGroup, 0, len(cat.Groups))
		for _, g := range cat.Groups {
			out = append(out, mergedChecklistGroup{
				ID:    g.ID,
				Name:  g.Name,
				Desc:  g.Desc,
				Items: g.Items,
			})
		}
		return out
	}

	byID := make(map[string]modChecklistGroup, len(cat.Groups))
	for _, g := range cat.Groups {
		byID[g.ID] = g
	}
	used := make(map[string]bool, len(specs))
	out := make([]mergedChecklistGroup, 0, len(specs)+len(cat.Groups))
	for _, sp := range specs {
		dyn, ok := byID[sp.ID]
		name := strings.TrimSpace(sp.Label)
		if name == "" && ok {
			name = dyn.Name
		}
		if name == "" {
			name = sp.ID
		}
		desc := strings.TrimSpace(sp.Desc)
		if desc == "" && ok {
			desc = dyn.Desc
		}
		tkey := strings.TrimSpace(sp.ToggleKey)
		var items []modChecklistItem
		if ok {
			items = dyn.Items
		}
		out = append(out, mergedChecklistGroup{
			ID:            sp.ID,
			Name:          name,
			Desc:          desc,
			ToggleKey:     tkey,
			ToggleDefault: sp.Default,
			HasToggle:     tkey != "",
			Items:         items,
		})
		used[sp.ID] = true
	}
	for _, g := range cat.Groups {
		if used[g.ID] {
			continue
		}
		out = append(out, mergedChecklistGroup{
			ID:    g.ID,
			Name:  g.Name,
			Desc:  g.Desc,
			Items: g.Items,
		})
	}
	return out
}

// pluginChecklistRow 渲染通用分组多选清单控件：
// 支持按大类折叠下拉展开具体条目、大类内嵌开关与具体项三态联动、搜索与两列对齐。
func (a *nativeApp) pluginChecklistRow(digest, modID string, field petModField, values map[string]string, raw string, first bool) {
	label := strings.TrimSpace(field.Label)
	if label == "" {
		label = field.Key
	}
	stateKey := digest + "|" + modID + "|" + field.Key
	cat, hasCat := readModChecklistCatalog(digest, modID, field.Source)
	selected := parseChecklistSelection(raw)
	groups := mergeChecklistGroups(field.Groups, cat)
	hasToggleGroups := false
	for _, g := range groups {
		if g.HasToggle {
			hasToggleGroups = true
			break
		}
	}

	totalItems := 0
	effectiveSelectedItems := 0
	activeToggleGroups := 0
	totalToggleGroups := 0
	for _, g := range groups {
		totalItems += len(g.Items)
		selInGroup := 0
		for _, it := range g.Items {
			if selected[it.ID] {
				selInGroup++
			}
		}
		if g.HasToggle {
			totalToggleGroups++
			catAll, _ := petModCheckboxValue(values[g.ToggleKey], g.ToggleDefault)
			if catAll || selInGroup > 0 {
				activeToggleGroups++
			}
			if catAll {
				effectiveSelectedItems += len(g.Items)
			} else {
				effectiveSelectedItems += selInGroup
			}
		} else {
			effectiveSelectedItems += selInGroup
		}
	}
	selectedCount := len(selected)
	if hasCat && totalItems > 0 && effectiveSelectedItems > 0 {
		selectedCount = effectiveSelectedItems
	}

	query := ""
	if a.pluginChecklistQuery != nil {
		query = a.pluginChecklistQuery[stateKey]
	}
	qLower := strings.ToLower(strings.TrimSpace(query))

	a.settingsRow(first, func() {
		ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(10), s.Padding(8, 2, 10, 2)).Children(func() {
			// 头部：标题 + 摘要 + 搜索框 + 清空按钮（无大类开关时展示）
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(10)).Children(func() {
				ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
					ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
						ui.Text(label).Style(s.FontSize(13), s.FontWeight(s.Bold), s.TextColor(a.pal.ink))
						if hasCat && strings.TrimSpace(cat.MapName) != "" {
							a.tag(cat.MapName, true)
						}
						if hasToggleGroups {
							if totalItems > 0 {
								ui.Text(fmt.Sprintf("已启 %d / %d 大类 · 共 %d / %d 项", activeToggleGroups, totalToggleGroups, effectiveSelectedItems, totalItems)).Style(
									s.FontSize(11.5), s.TextColor(a.pal.muted),
								)
							} else {
								ui.Text(fmt.Sprintf("已启 %d / %d 大类", activeToggleGroups, totalToggleGroups)).Style(
									s.FontSize(11.5), s.TextColor(a.pal.muted),
								)
							}
						} else if totalItems > 0 {
							ui.Text(fmt.Sprintf("已选 %d / %d 项", selectedCount, totalItems)).Style(
								s.FontSize(11.5), s.TextColor(a.pal.muted),
							)
						} else if len(selected) > 0 {
							ui.Text(fmt.Sprintf("已选 %d 项", len(selected))).Style(
								s.FontSize(11.5), s.TextColor(a.pal.muted),
							)
						}
					})
					if desc := strings.TrimSpace(field.Desc); desc != "" {
						ui.Text(desc).Style(s.FontSize(11.5), s.TextColor(a.pal.muted), s.Width(s.Fill), s.LineHeight(1.5))
					}
				})
				if !hasToggleGroups && len(selected) > 0 {
					clearBtn := motionButton().Label("清空 "+label).Style(
						s.Height(28), s.Padding(0, 10), s.Radius(8), s.NoShrink(true),
						s.Background(a.pal.paper), s.BorderWidth(1), s.BorderColor(a.pal.line),
						s.Hover(s.Background(a.pal.hover)), s.Align(s.Center), s.Justify(s.Center),
					).Children(func() {
						ui.Text("清空已选").Style(s.FontSize(11.5), s.TextColor(a.pal.muted), s.NoWrap(true))
					})
					clearBtn.OnClick(func() {
						a.saveChecklistSelection(digest, modID, field.Key, map[string]bool{})
					})
				}
				if hasCat && totalItems > 0 {
					qSig := ui.NewSignal(query)
					placeholder := "搜索大类或名称"
					a.searchField(placeholder, qSig, s.Width(210), s.Height(30))
					ui.Effect(func() {
						if v := qSig.Get(); v != query {
							if a.pluginChecklistQuery == nil {
								a.pluginChecklistQuery = map[string]string{}
							}
							a.pluginChecklistQuery[stateKey] = v
							a.invalidateSearch(placeholder)
						}
					})
				}
			})

			// 无静态大类且无动态数据时展示空态提示
			if len(groups) == 0 || (!hasToggleGroups && (!hasCat || totalItems == 0)) {
				hint := strings.TrimSpace(field.EmptyHint)
				if hint == "" {
					hint = "进入游戏大世界并刷新清单后，此处将按大类展示当前地图全部可选项。"
				}
				ui.Box().Style(
					s.Width(s.Fill), s.Padding(16, 14), s.Radius(12),
					s.Background(a.pal.paper), s.BorderWidth(1), s.BorderColor(a.pal.line),
				).Children(func() {
					ui.Text(hint).Style(s.FontSize(12), s.TextColor(a.pal.muted), s.LineHeight(1.5))
				})
				return
			}

			// 按大类渲染可折叠分组卡片
			visibleGroups := 0
			for _, grp := range groups {
				group := grp
				groupNameMatch := qLower != "" && (strings.Contains(strings.ToLower(group.Name), qLower) ||
					strings.Contains(strings.ToLower(group.Desc), qLower))
				var visible []modChecklistItem
				for _, it := range group.Items {
					if qLower == "" || groupNameMatch ||
						strings.Contains(strings.ToLower(it.Label), qLower) ||
						strings.Contains(strings.ToLower(it.ID), qLower) ||
						strings.Contains(strings.ToLower(it.Meta), qLower) {
						visible = append(visible, it)
					}
				}
				if qLower != "" && len(visible) == 0 && !groupNameMatch {
					continue
				}
				if qLower == "" && !group.HasToggle && len(visible) == 0 {
					continue
				}
				visibleGroups++
				a.pluginChecklistGroupCard(digest, modID, field, values, stateKey, group, visible, selected, qLower != "", hasCat)
			}
			if visibleGroups == 0 {
				ui.Box().Style(
					s.Width(s.Fill), s.Padding(16, 14), s.Radius(12),
					s.Background(a.pal.paper), s.BorderWidth(1), s.BorderColor(a.pal.line),
				).Children(func() {
					ui.Text("没有匹配当前搜索词的分类或条目").Style(s.FontSize(12), s.TextColor(a.pal.muted))
				})
			}
		})
	})
}

func (a *nativeApp) pluginChecklistGroupCard(
	digest, modID string,
	field petModField,
	values map[string]string,
	stateKey string,
	group mergedChecklistGroup,
	visible []modChecklistItem,
	selected map[string]bool,
	searching bool,
	hasCat bool,
) {
	colKey := stateKey + "|" + group.ID
	collapsed := field.DefaultCollapsed
	if a.pluginChecklistCollapsed != nil {
		if savedCol, ok := a.pluginChecklistCollapsed[colKey]; ok {
			collapsed = savedCol
		}
	}
	if searching {
		collapsed = false
	}

	selAll := 0
	for _, it := range group.Items {
		if selected[it.ID] {
			selAll++
		}
	}
	selVisible := 0
	for _, it := range visible {
		if selected[it.ID] {
			selVisible++
		}
	}

	catAll := false
	if group.HasToggle {
		catAll, _ = petModCheckboxValue(values[group.ToggleKey], group.ToggleDefault)
	}
	groupActive := catAll || selAll > 0
	allVisibleSelected := catAll || (len(visible) > 0 && selVisible == len(visible))

	arrow := "▾"
	if collapsed {
		arrow = "▸"
	}

	ui.Column().Style(
		s.Width(s.Fill), s.Padding(10, 14), s.Gap(8), s.Radius(12),
		s.Background(a.pal.paper), s.BorderWidth(1), s.BorderColor(a.pal.line),
	).Children(func() {
		// 大类标题行：左侧点击展开/收起下拉明细，右侧大类开关或全选按钮
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(10)).Children(func() {
			toggleBtn := motionButton().Label("展开或收起 "+group.Name).Style(
				s.Grow(1), s.MinWidth(0), s.Padding(4, 6), s.Radius(8),
				s.Background(s.Transparent), s.Hover(s.Background(a.pal.surface)),
				s.Align(s.Center), s.Justify(s.Start), s.Gap(8),
			).Children(func() {
				ui.Text(arrow).Style(s.FontSize(12), s.TextColor(a.pal.muted), s.NoWrap(true), s.NoShrink(true))
				ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
					ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
						ui.Text(group.Name).Style(s.FontSize(13), s.FontWeight(s.Bold), s.TextColor(a.pal.ink), s.NoWrap(true))
						if group.HasToggle {
							badgeText := ""
							badgeColor := a.pal.muted
							switch {
							case catAll && len(group.Items) > 0:
								badgeText = fmt.Sprintf("全部 · %d 种", len(group.Items))
								badgeColor = a.pal.accent
							case catAll:
								badgeText = "全部"
								badgeColor = a.pal.accent
							case selAll > 0:
								badgeText = fmt.Sprintf("已选 %d / %d 种", selAll, len(group.Items))
								badgeColor = a.pal.accent
							case len(group.Items) > 0:
								badgeText = fmt.Sprintf("未开启 · %d 种", len(group.Items))
							default:
								badgeText = "未开启"
							}
							ui.Text(badgeText).Style(s.FontSize(11.5), s.TextColor(badgeColor), s.NoWrap(true))
						} else {
							ui.Text(fmt.Sprintf("%d/%d", selVisible, len(visible))).Style(s.FontSize(11.5), s.TextColor(a.pal.muted), s.NoWrap(true))
						}
					})
					if desc := strings.TrimSpace(group.Desc); desc != "" {
						ui.Text(desc).Style(s.FontSize(11.5), s.TextColor(a.pal.muted), s.Width(s.Fill), s.LineHeight(1.4))
					}
				})
			})
			toggleBtn.OnClick(func() {
				if a.pluginChecklistCollapsed == nil {
					a.pluginChecklistCollapsed = map[string]bool{}
				}
				a.pluginChecklistCollapsed[colKey] = !collapsed
				a.invalidate()
			})

			if group.HasToggle {
				sw := a.pluginSwitch("chk|"+digest+"|"+modID+"|"+group.ToggleKey, groupActive, true, func(nextOn bool) {
					next := cloneChecklistSelection(selected)
					for _, it := range group.Items {
						delete(next, it.ID)
					}
					a.saveChecklistUpdates(digest, modID, map[string]string{
						group.ToggleKey: modBoolText(nextOn),
						field.Key:       formatChecklistSelection(next),
					})
				})
				sw.Label("切换 " + group.Name)
			} else {
				allText := "全选本类"
				if allVisibleSelected {
					allText = "取消本类"
				}
				allBtn := motionButton().Label(allText+" "+group.Name).Style(
					s.Height(26), s.Padding(0, 10), s.Radius(13), s.NoShrink(true),
					s.Background(a.pal.surface), s.BorderWidth(1), s.BorderColor(a.pal.line),
					s.Hover(s.Background(a.pal.hover)), s.Align(s.Center), s.Justify(s.Center),
				).Children(func() {
					ui.Text(allText).Style(s.FontSize(11.5), s.TextColor(a.pal.ink), s.NoWrap(true))
				})
				allBtn.OnClick(func() {
					next := cloneChecklistSelection(selected)
					for _, it := range visible {
						if allVisibleSelected {
							delete(next, it.ID)
						} else {
							next[it.ID] = true
						}
					}
					a.saveChecklistSelection(digest, modID, field.Key, next)
				})
			}
		})

		if collapsed {
			return
		}

		// 下拉展开明细区
		if group.HasToggle {
			ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(a.pal.line))
		}

		if len(visible) == 0 {
			emptyMsg := "当前地图暂无该类可采目标。"
			if !hasCat {
				emptyMsg = strings.TrimSpace(field.EmptyHint)
				if emptyMsg == "" {
					emptyMsg = "进入游戏大世界并点击「刷新地图清单」后，将在此列出具体条目。"
				}
			}
			ui.Text(emptyMsg).Style(s.FontSize(11.5), s.TextColor(a.pal.muted), s.Padding(2, 6, 4, 6), s.LineHeight(1.5))
			return
		}

		if group.HasToggle {
			// 展开区快捷操作行：全选本类 / 清空本类
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8), s.Padding(0, 4)).Children(func() {
				tip := "勾选下方具体条目即可精准筛选本类"
				if catAll {
					tip = "当前采集本类全部 · 点掉任意一项可切换为精准筛选，或先清空再单选"
				}
				ui.Text(tip).Style(s.FontSize(11), s.TextColor(a.pal.muted), s.Grow(1), s.MinWidth(0))
				if !catAll {
					allBtn := motionButton().Label("全选本类 "+group.Name).Style(
						s.Height(24), s.Padding(0, 9), s.Radius(12), s.NoShrink(true),
						s.Background(a.pal.surface), s.BorderWidth(1), s.BorderColor(a.pal.line),
						s.Hover(s.Background(a.pal.hover)), s.Align(s.Center), s.Justify(s.Center),
					).Children(func() {
						ui.Text("全选本类").Style(s.FontSize(11), s.TextColor(a.pal.ink), s.NoWrap(true))
					})
					allBtn.OnClick(func() {
						next := cloneChecklistSelection(selected)
						for _, it := range group.Items {
							delete(next, it.ID)
						}
						a.saveChecklistUpdates(digest, modID, map[string]string{
							group.ToggleKey: "true",
							field.Key:       formatChecklistSelection(next),
						})
					})
				}
				if groupActive {
					clrBtn := motionButton().Label("清空本类 "+group.Name).Style(
						s.Height(24), s.Padding(0, 9), s.Radius(12), s.NoShrink(true),
						s.Background(a.pal.surface), s.BorderWidth(1), s.BorderColor(a.pal.line),
						s.Hover(s.Background(a.pal.hover)), s.Align(s.Center), s.Justify(s.Center),
					).Children(func() {
						ui.Text("清空本类").Style(s.FontSize(11), s.TextColor(a.pal.muted), s.NoWrap(true))
					})
					clrBtn.OnClick(func() {
						next := cloneChecklistSelection(selected)
						for _, it := range group.Items {
							delete(next, it.ID)
						}
						a.saveChecklistUpdates(digest, modID, map[string]string{
							group.ToggleKey: "false",
							field.Key:       formatChecklistSelection(next),
						})
					})
				}
			})
		}

		// 严格 50/50 两列网格
		for i := 0; i < len(visible); i += 2 {
			left := visible[i]
			hasRight := i+1 < len(visible)
			ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Stretch)).Children(func() {
				a.pluginChecklistCell(digest, modID, field.Key, group, catAll, left, selected)
				if hasRight {
					a.pluginChecklistCell(digest, modID, field.Key, group, catAll, visible[i+1], selected)
				} else {
					// 与左侧勾选格保持相同的水平 padding 与 1px 透明边框，确保奇数行严格 50/50 对齐。
					ui.Box().Style(
						s.Grow(1), s.Basis(0), s.MinWidth(0),
						s.Padding(7, 10), s.BorderWidth(1), s.BorderColor(s.Transparent),
					)
				}
			})
		}
	})
}

func (a *nativeApp) pluginChecklistCell(
	digest, modID, fieldKey string,
	group mergedChecklistGroup,
	catAll bool,
	item modChecklistItem,
	selected map[string]bool,
) {
	checked := catAll || selected[item.ID]
	label := strings.TrimSpace(item.Label)
	if label == "" {
		label = item.ID
	}
	bg := a.pal.surface
	border := a.pal.line
	if checked {
		bg = a.pal.accentSoft
		border = a.pal.accent
	}
	btn := motionButton().Label("勾选 "+label).Style(
		s.Grow(1), s.Basis(0), s.MinWidth(0),
		s.MinHeight(38), s.Padding(7, 10), s.Radius(9),
		s.Background(bg), s.BorderWidth(1), s.BorderColor(border),
		s.Hover(s.Background(a.pal.hover)),
		s.Align(s.Center), s.Gap(8),
	).Children(func() {
		boxBG := a.pal.paper
		boxBorder := a.pal.line
		if checked {
			boxBG = a.pal.accentFill
			boxBorder = a.pal.accentFill
		}
		ui.Box().Style(
			s.Width(16), s.Height(16), s.Radius(4), s.NoShrink(true),
			s.Background(boxBG), s.BorderWidth(1), s.BorderColor(boxBorder),
			s.Align(s.Center), s.Justify(s.Center),
		).Children(func() {
			if checked {
				ui.Icon(iconCheck).Style(s.Width(11), s.Height(11), s.TextColor(s.Hex("#ffffff")))
			}
		})
		ui.Text(label).Style(
			s.FontSize(12.5), s.TextColor(a.pal.ink),
			s.Grow(1), s.MinWidth(0), s.SingleLine(true), s.Ellipsis("…"),
		)
		if meta := strings.TrimSpace(item.Meta); meta != "" {
			ui.Text(meta).Style(s.FontSize(11), s.TextColor(a.pal.muted), s.NoWrap(true), s.NoShrink(true))
		}
	})
	btn.OnClick(func() {
		if !group.HasToggle {
			next := cloneChecklistSelection(selected)
			if checked {
				delete(next, item.ID)
			} else {
				next[item.ID] = true
			}
			a.saveChecklistSelection(digest, modID, fieldKey, next)
			return
		}

		next := cloneChecklistSelection(selected)
		if catAll {
			// 全类模式下点掉某一项：转为精准勾选本类其余全部项，同时关闭整类开关
			for _, it := range group.Items {
				if it.ID == item.ID {
					delete(next, it.ID)
				} else {
					next[it.ID] = true
				}
			}
			a.saveChecklistUpdates(digest, modID, map[string]string{
				group.ToggleKey: "false",
				fieldKey:        formatChecklistSelection(next),
			})
			return
		}

		if selected[item.ID] {
			delete(next, item.ID)
		} else {
			next[item.ID] = true
		}
		// 若本类全部具体项都已被勾选，则自动归并为整类采集（跨地图自动生效）
		allChecked := len(group.Items) > 0
		for _, it := range group.Items {
			if !next[it.ID] {
				allChecked = false
				break
			}
		}
		if allChecked {
			for _, it := range group.Items {
				delete(next, it.ID)
			}
			a.saveChecklistUpdates(digest, modID, map[string]string{
				group.ToggleKey: "true",
				fieldKey:        formatChecklistSelection(next),
			})
			return
		}
		a.saveChecklistUpdates(digest, modID, map[string]string{
			group.ToggleKey: "false",
			fieldKey:        formatChecklistSelection(next),
		})
	})
}
