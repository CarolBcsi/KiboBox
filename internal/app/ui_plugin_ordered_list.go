package app

import (
	"fmt"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// orderedListEntry 是 ordered_list 字段中的一项：Value 写入模组配置，Label 用于界面展示。
type orderedListEntry struct {
	Value string
	Label string
	Known bool
}

func isPairedOrderedList(primary, secondary petModField) bool {
	if primary.Type != "ordered_list" || secondary.Type != "ordered_list" {
		return false
	}
	exKey := strings.TrimSpace(secondary.ExcludeField)
	return exKey != "" && exKey == primary.Key
}

func orderedListDefaultRaw(field petModField) string {
	if field.Default == nil {
		return ""
	}
	if v, ok := field.Default.(string); ok {
		return v
	}
	return strings.TrimSpace(fmt.Sprint(field.Default))
}

func splitOrderedListTokens(raw string) []string {
	// 先把中文逗号/分号统一成 ASCII 分隔符，避免多字节字符参与字符集切割。
	replacer := strings.NewReplacer("，", ",", "；", ",", ";", ",", "|", ",")
	parts := strings.Split(replacer.Replace(raw), ",")
	out := make([]string, 0, len(parts))
	for _, part := range parts {
		t := strings.TrimSpace(part)
		if t != "" {
			out = append(out, t)
		}
	}
	return out
}

func orderedListLookup(field petModField) map[string]petModOption {
	lookup := map[string]petModOption{}
	for _, opt := range field.Options {
		value := strings.TrimSpace(opt.Value)
		label := strings.TrimSpace(opt.Label)
		if label == "" {
			label = value
		}
		if value == "" {
			value = label
		}
		if value == "" {
			continue
		}
		opt.Value, opt.Label = value, label
		if _, exists := lookup[strings.ToLower(value)]; !exists {
			lookup[strings.ToLower(value)] = opt
		}
		if _, exists := lookup[strings.ToLower(label)]; !exists {
			lookup[strings.ToLower(label)] = opt
		}
	}
	return lookup
}

func parseOrderedListField(field petModField, raw string, hasRaw bool) []orderedListEntry {
	if !hasRaw {
		raw = orderedListDefaultRaw(field)
	}
	lookup := orderedListLookup(field)
	seen := map[string]bool{}
	entries := make([]orderedListEntry, 0, len(field.Options))
	for _, token := range splitOrderedListTokens(raw) {
		key := strings.ToLower(token)
		if opt, ok := lookup[key]; ok {
			canonical := strings.ToLower(opt.Value)
			if seen[canonical] {
				continue
			}
			seen[canonical] = true
			entries = append(entries, orderedListEntry{Value: opt.Value, Label: opt.Label, Known: true})
			continue
		}
		if seen[key] {
			continue
		}
		seen[key] = true
		entries = append(entries, orderedListEntry{Value: token, Label: token, Known: false})
	}
	return entries
}

func formatOrderedListEntries(entries []orderedListEntry) string {
	values := make([]string, 0, len(entries))
	for _, entry := range entries {
		if v := strings.TrimSpace(entry.Value); v != "" {
			values = append(values, v)
		}
	}
	return strings.Join(values, ",")
}

func (a *nativeApp) saveOrderedListField(digest, modID string, allFields []petModField, values map[string]string, key string, entries []orderedListEntry) {
	updates := map[string]string{
		key: formatOrderedListEntries(entries),
	}
	// 若有其他 ordered_list 通过 exclude_field 排除当前字段，写回时顺手清掉其中重复项，避免 UI 隐藏但 INI 残留。
	if len(entries) > 0 && len(allFields) > 0 {
		excluded := map[string]bool{}
		for _, entry := range entries {
			if v := strings.ToLower(strings.TrimSpace(entry.Value)); v != "" {
				excluded[v] = true
			}
		}
		for _, other := range allFields {
			if other.Type != "ordered_list" || strings.TrimSpace(other.ExcludeField) != key {
				continue
			}
			otherRaw, otherHas := values[other.Key]
			parsed := parseOrderedListField(other, otherRaw, otherHas)
			kept := make([]orderedListEntry, 0, len(parsed))
			changed := false
			for _, e := range parsed {
				if excluded[strings.ToLower(strings.TrimSpace(e.Value))] {
					changed = true
					continue
				}
				kept = append(kept, e)
			}
			if changed {
				updates[other.Key] = formatOrderedListEntries(kept)
			}
		}
	}
	if err := writeModOptions(digest, modID, updates); err != nil {
		a.petPluginMessage = "写入模组配置失败：" + err.Error()
	} else {
		a.petPluginMessage = ""
	}
	a.invalidate()
}

func (a *nativeApp) orderedListButton(label, glyph string, disabled bool, danger bool, onClick func()) ui.Element {
	fg := a.pal.muted
	hoverBG := a.pal.hover
	if danger {
		hoverBG = a.pal.dangerSoft
	}
	attrs := []s.Attr{
		s.Width(26), s.Height(26), s.Radius(7), s.NoShrink(true),
		s.Background(s.Transparent), s.Align(s.Center), s.Justify(s.Center),
		s.Position(s.Relative),
	}
	if disabled {
		attrs = append(attrs, s.Opacity(0.26), s.Cursor(s.CursorDefault))
	} else {
		attrs = append(attrs, s.Hover(s.Background(hoverBG)))
	}
	// 禁用态也保持同一套按钮节点与盒模型，只去掉 hover/点击，避免首/末行按钮宽度或位置漂移。
	btn := motionButton().Label(label).Style(attrs...).Children(func() {
		ui.Text(glyph).Style(s.FontSize(13), s.FontWeight(s.Bold), s.TextColor(fg), s.NoWrap(true))
	})
	if !disabled && onClick != nil {
		btn.OnClick(onClick)
	}
	return btn
}

// orderedListExcludedValues 读取 exclude_field 指向列表的当前值（含默认值），
// 优先复用外层传入的 allFields，避免每次渲染重复读盘。
func orderedListExcludedValues(allFields []petModField, digest, modID string, field petModField, values map[string]string) (map[string]bool, string) {
	excluded := map[string]bool{}
	exKey := strings.TrimSpace(field.ExcludeField)
	if exKey == "" {
		return excluded, ""
	}
	exRaw, exHas := values[exKey]
	var exField *petModField
	for i := range allFields {
		if allFields[i].Key == exKey {
			f := allFields[i]
			exField = &f
			break
		}
	}
	if exField == nil {
		if cfg, ok := readPetModConfig(digest, modID); ok {
			for i := range cfg.Fields {
				if cfg.Fields[i].Key == exKey {
					f := cfg.Fields[i]
					exField = &f
					break
				}
			}
		}
	}
	if exField != nil {
		for _, entry := range parseOrderedListField(*exField, exRaw, exHas) {
			if v := strings.ToLower(strings.TrimSpace(entry.Value)); v != "" {
				excluded[v] = true
			}
		}
		exLabel := strings.TrimSpace(exField.Label)
		if exLabel == "" {
			exLabel = exField.Key
		}
		return excluded, exLabel
	}
	for _, token := range splitOrderedListTokens(exRaw) {
		excluded[strings.ToLower(token)] = true
	}
	return excluded, exKey
}

// pluginOrderedListRow 渲染单个可手动增删、上移/下移的优先级列表，值按当前顺序写回逗号分隔字符串。
func (a *nativeApp) pluginOrderedListRow(digest, modID string, allFields []petModField, field petModField, values map[string]string, raw string, hasRaw, first bool) {
	a.settingsRow(first, func() {
		ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Padding(8, 2, 10, 2)).Children(func() {
			a.pluginOrderedListPanel(digest, modID, allFields, field, values, raw, hasRaw, false)
		})
	})
}

// pluginOrderedListPairRow 将主/副（通过 exclude_field 关联）两个优先级列表左右双栏并排渲染，
// 显著压缩纵向高度与行内留白，并让两栏联动关系一目了然。
func (a *nativeApp) pluginOrderedListPairRow(digest, modID string, allFields []petModField, primary, secondary petModField, values map[string]string, first bool) {
	pRaw, pHas := values[primary.Key]
	sRaw, sHas := values[secondary.Key]
	a.settingsRow(first, func() {
		ui.Row().Style(s.Width(s.Fill), s.Gap(12), s.Align(s.Stretch), s.Padding(8, 2, 10, 2)).Children(func() {
			ui.Column().Style(
				s.Grow(1), s.Basis(0), s.MinWidth(0), s.Padding(12, 12), s.Radius(12),
				s.Background(a.pal.paper), s.BorderWidth(1), s.BorderColor(a.pal.line),
			).Children(func() {
				a.pluginOrderedListPanel(digest, modID, allFields, primary, values, pRaw, pHas, true)
			})
			ui.Column().Style(
				s.Grow(1), s.Basis(0), s.MinWidth(0), s.Padding(12, 12), s.Radius(12),
				s.Background(a.pal.paper), s.BorderWidth(1), s.BorderColor(a.pal.line),
			).Children(func() {
				a.pluginOrderedListPanel(digest, modID, allFields, secondary, values, sRaw, sHas, true)
			})
		})
	})
}

func (a *nativeApp) pluginOrderedListPanel(digest, modID string, allFields []petModField, field petModField, values map[string]string, raw string, hasRaw, compact bool) {
	label := strings.TrimSpace(field.Label)
	if label == "" {
		label = field.Key
	}
	secondary := strings.TrimSpace(field.ExcludeField) != ""
	excluded, excludedLabel := orderedListExcludedValues(allFields, digest, modID, field, values)
	parsedEntries := parseOrderedListField(field, raw, hasRaw)
	entries := make([]orderedListEntry, 0, len(parsedEntries))
	for _, entry := range parsedEntries {
		if excluded[strings.ToLower(strings.TrimSpace(entry.Value))] {
			continue
		}
		entries = append(entries, entry)
	}
	options := field.Options

	selectedValues := map[string]bool{}
	for _, entry := range entries {
		selectedValues[strings.ToLower(entry.Value)] = true
	}
	remaining := make([]petModOption, 0, len(options))
	excludedOptionCount := 0
	for _, opt := range options {
		value := strings.TrimSpace(opt.Value)
		optLabel := strings.TrimSpace(opt.Label)
		if optLabel == "" {
			optLabel = value
		}
		if value == "" {
			value = optLabel
		}
		if value == "" {
			continue
		}
		opt.Value, opt.Label = value, optLabel
		if excluded[strings.ToLower(value)] {
			excludedOptionCount++
			continue
		}
		if !selectedValues[strings.ToLower(value)] {
			remaining = append(remaining, opt)
		}
	}

	rowBG := a.pal.paper
	rowHeight := float32(36)
	if compact {
		rowBG = a.pal.surface
		rowHeight = 34
	}
	badgeBG, badgeFG := a.pal.accentSoft, a.pal.accent
	if secondary {
		badgeBG, badgeFG = a.pal.hover, a.pal.muted
	}

	ui.Column().Style(s.Width(s.Fill), s.Gap(10)).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
			ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
				ui.Row().Style(s.Align(s.Center), s.Gap(6)).Children(func() {
					ui.Text(label).Style(s.FontSize(13), s.FontWeight(s.Bold), s.TextColor(a.pal.ink), s.NoWrap(true))
					ui.Text(fmt.Sprintf("已选 %d 项", len(entries))).Style(
						s.FontSize(11.5), s.TextColor(a.pal.muted), s.NoWrap(true),
					)
				})
				if desc := strings.TrimSpace(field.Desc); desc != "" {
					ui.Text(desc).Style(s.FontSize(11.5), s.TextColor(a.pal.muted), s.Width(s.Fill), s.LineHeight(1.45))
				}
			})
			if len(entries) > 0 {
				clearText := "清空列表"
				if compact {
					clearText = "清空"
				}
				clearBtn := motionButton().Label("清空 " + label).Style(
					s.Height(26), s.Padding(0, 9), s.Radius(7), s.NoShrink(true),
					s.Background(rowBG), s.BorderWidth(1), s.BorderColor(a.pal.line),
					s.Hover(s.Background(a.pal.hover)), s.Align(s.Center), s.Justify(s.Center),
				).Children(func() {
					ui.Text(clearText).Style(s.FontSize(11.5), s.TextColor(a.pal.muted), s.NoWrap(true))
				})
				clearBtn.OnClick(func() {
					a.saveOrderedListField(digest, modID, allFields, values, field.Key, nil)
				})
			}
		})

		if len(entries) == 0 {
			emptyHint := strings.TrimSpace(field.EmptyHint)
			if emptyHint == "" {
				emptyHint = "列表为空。点击下方可选项即可加入列表，再用上移 / 下移调整优先级。"
			}
			ui.Box().Style(
				s.Width(s.Fill), s.Padding(10, 12), s.Radius(9),
				s.Background(rowBG), s.BorderWidth(1), s.BorderColor(a.pal.line),
			).Children(func() {
				ui.Text(emptyHint).Style(s.FontSize(12), s.TextColor(a.pal.muted), s.Width(s.Fill), s.LineHeight(1.5))
			})
		} else {
			ui.Column().Style(s.Width(s.Fill), s.Gap(5)).Children(func() {
				for idx := range entries {
					index := idx
					entry := entries[index]
					display := entry.Label
					ui.Row().Style(
						s.Width(s.Fill), s.Height(rowHeight), s.Padding(0, 6, 0, 8), s.Radius(9),
						s.Background(rowBG), s.BorderWidth(1), s.BorderColor(a.pal.line),
						s.Align(s.Center), s.Gap(6),
					).Children(func() {
						ui.Box().Style(
							s.Width(20), s.Height(20), s.Radius(6), s.NoShrink(true),
							s.Background(badgeBG), s.Align(s.Center), s.Justify(s.Center),
						).Children(func() {
							ui.Text(fmt.Sprintf("%d", index+1)).Style(
								s.FontSize(11), s.FontWeight(s.Bold), s.TextColor(badgeFG),
							)
						})
						ui.Text(display).Style(
							s.FontSize(12.5), s.FontWeight(s.Medium), s.TextColor(a.pal.ink),
							s.NoWrap(true), s.Ellipsis(display), s.Grow(1), s.MinWidth(0),
						)
						upDisabled := index == 0
						a.orderedListButton("上移 "+display, "↑", upDisabled, false, func() {
							if index <= 0 {
								return
							}
							next := append([]orderedListEntry(nil), entries...)
							next[index-1], next[index] = next[index], next[index-1]
							a.saveOrderedListField(digest, modID, allFields, values, field.Key, next)
						})
						downDisabled := index == len(entries)-1
						a.orderedListButton("下移 "+display, "↓", downDisabled, false, func() {
							if index >= len(entries)-1 {
								return
							}
							next := append([]orderedListEntry(nil), entries...)
							next[index], next[index+1] = next[index+1], next[index]
							a.saveOrderedListField(digest, modID, allFields, values, field.Key, next)
						})
						a.orderedListButton("移除 "+display, "×", false, true, func() {
							next := make([]orderedListEntry, 0, len(entries)-1)
							next = append(next, entries[:index]...)
							next = append(next, entries[index+1:]...)
							a.saveOrderedListField(digest, modID, allFields, values, field.Key, next)
						})
					})
				}
			})
		}

		if len(remaining) > 0 {
			ui.Column().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
				addHeading := "点击添加至末尾"
				if !compact {
					addHeading = "添加选项（点击加入列表末尾）"
				}
				ui.Text(addHeading).Style(s.FontSize(11.5), s.TextColor(a.pal.muted))
				ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Gap(6), s.Align(s.Center)).Children(func() {
					for _, opt := range remaining {
						option := opt
						addBtn := motionButton().Label("添加 " + option.Label).Style(
							s.Height(26), s.Padding(0, 9), s.Radius(13), s.NoShrink(true),
							s.Background(a.pal.surface), s.BorderWidth(1), s.BorderColor(a.pal.line),
							s.Hover(s.Background(a.pal.hover)), s.Align(s.Center), s.Justify(s.Center), s.Gap(3),
						).Children(func() {
							ui.Text("＋").Style(s.FontSize(11), s.TextColor(a.pal.muted), s.NoWrap(true))
							ui.Text(option.Label).Style(s.FontSize(11.5), s.TextColor(a.pal.ink), s.NoWrap(true))
						})
						addBtn.OnClick(func() {
							next := append([]orderedListEntry(nil), entries...)
							next = append(next, orderedListEntry{Value: option.Value, Label: option.Label, Known: true})
							a.saveOrderedListField(digest, modID, allFields, values, field.Key, next)
						})
					}
				})
			})
		} else if len(options) > 0 {
			hint := "已添加全部可选项"
			if len(entries) == 0 && excludedOptionCount > 0 {
				if excludedLabel != "" {
					hint = "可选项均已包含在" + excludedLabel + "中"
				} else {
					hint = "可选项均已包含在排除列表中"
				}
			}
			ui.Text(hint).Style(s.FontSize(11.5), s.TextColor(a.pal.muted))
		}
	})
}
