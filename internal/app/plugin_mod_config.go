package app

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf16"
)

// petModOption 对应 select 字段的一个选项，兼容纯字符串和 {label,value} 两种写法。
type petModOption struct {
	Label string
	Value string
}

func (o *petModOption) UnmarshalJSON(raw []byte) error {
	var str string
	if json.Unmarshal(raw, &str) == nil {
		o.Label = str
		o.Value = str
		return nil
	}
	var obj struct {
		Label string `json:"label"`
		Value any    `json:"value"`
	}
	if err := json.Unmarshal(raw, &obj); err != nil {
		return err
	}
	o.Value = strings.TrimSpace(fmt.Sprint(obj.Value))
	o.Label = obj.Label
	if o.Label == "" {
		o.Label = o.Value
	}
	return nil
}

// petModChecklistGroupSpec 是 checklist 字段的可选静态大类定义，支持在未扫描出明细前就展示大类开关，
// 并与动态 catalog.json 的分组按 ID 合并，实现「大类开关 + 点击下拉展开具体条目」的一体化交互。
type petModChecklistGroupSpec struct {
	ID        string `json:"id"`
	Label     string `json:"label"`
	Desc      string `json:"description"`
	ToggleKey string `json:"toggle_key"`
	Default   bool   `json:"default"`
}

// petModField 对应模组 config.ui.json 里的一个配置项。
type petModField struct {
	Key              string                     `json:"key"`
	Type             string                     `json:"type"`
	Label            string                     `json:"label"`
	Desc             string                     `json:"description"`
	Group            string                     `json:"group"`
	Presentation     string                     `json:"presentation"`
	Default          any                        `json:"default"`
	Min              float64                    `json:"min"`
	Max              float64                    `json:"max"`
	Step             float64                    `json:"step"`
	MaxLength        int                        `json:"max_length"`
	MinSelect        *int                       `json:"min_select"`
	MaxSelect        int                        `json:"max_select"`
	Options          []petModOption             `json:"options"`
	When             map[string][]string        `json:"when"`
	WhenNot          map[string][]string        `json:"when_not"`
	Advanced         bool                       `json:"advanced"`
	Source           string                     `json:"source"`
	SourceField      string                     `json:"source_field"`
	ExcludeField     string                     `json:"exclude_field"`
	EmptyHint        string                     `json:"empty_hint"`
	DefaultCollapsed bool                       `json:"default_collapsed"`
	Groups           []petModChecklistGroupSpec `json:"groups"`
	Unit             string
}

// AllowsEmpty 返回 multi_select 是否允许清空为 0 项（显式设置 min_select=0 时允许）。
func (f petModField) AllowsEmpty() bool {
	return f.MinSelect != nil && *f.MinSelect == 0
}

// EffectiveMinSelect 返回 multi_select 至少需要保留的选中数量（缺省 1）。
func (f petModField) EffectiveMinSelect() int {
	if f.MinSelect != nil {
		if *f.MinSelect < 0 {
			return 0
		}
		return *f.MinSelect
	}
	return 1
}

// petModAction 对应 config.ui.json 里的动作按钮。
type petModAction struct {
	ID               string
	Label            string
	ActiveLabel      string
	LabelByField     string
	LabelMap         map[string]string
	ToggleField      string
	ShowIfSelectedIn string
	SaveFields       *bool
	Values           map[string]string
	WhenState        []string
	Variant          string
}

func (a *petModAction) UnmarshalJSON(raw []byte) error {
	var obj struct {
		ID               string            `json:"id"`
		Label            string            `json:"label"`
		ActiveLabel      string            `json:"active_label"`
		LabelByField     string            `json:"label_by_field"`
		LabelMap         map[string]string `json:"label_map"`
		ToggleField      string            `json:"toggle_field"`
		ShowIfSelectedIn string            `json:"show_if_selected_in"`
		SaveFields       *bool             `json:"save_fields"`
		Values           map[string]any    `json:"values"`
		WhenState        []string          `json:"when_state"`
		Variant          string            `json:"variant"`
	}
	if err := json.Unmarshal(raw, &obj); err != nil {
		return err
	}
	a.ID = obj.ID
	a.Label = obj.Label
	a.ActiveLabel = strings.TrimSpace(obj.ActiveLabel)
	a.LabelByField = strings.TrimSpace(obj.LabelByField)
	a.LabelMap = obj.LabelMap
	a.ToggleField = strings.TrimSpace(obj.ToggleField)
	a.ShowIfSelectedIn = strings.TrimSpace(obj.ShowIfSelectedIn)
	a.SaveFields = obj.SaveFields
	a.WhenState = obj.WhenState
	a.Variant = strings.TrimSpace(obj.Variant)
	a.Values = map[string]string{}
	for k, v := range obj.Values {
		switch v := v.(type) {
		case nil:
			a.Values[k] = ""
		case string:
			a.Values[k] = v
		case bool:
			if v {
				a.Values[k] = "true"
			} else {
				a.Values[k] = "false"
			}
		case float64:
			a.Values[k] = strconv.FormatFloat(v, 'f', -1, 64)
		default:
			a.Values[k] = strings.TrimSpace(fmt.Sprint(v))
		}
	}
	return nil
}

// ResolveLabel 按当前配置返回按钮展示文案（支持 toggle_field 开关文案与 label_by_field 动态模式文案）。
func (a petModAction) ResolveLabel(cfg petModConfig) string {
	if a.ToggleField != "" {
		if petModActionToggleOn(a, cfg) && a.ActiveLabel != "" {
			return a.ActiveLabel
		}
	}
	if a.LabelByField != "" && len(a.LabelMap) > 0 {
		cur := petModEffectiveValue(a.LabelByField, cfg)
		if mapped := strings.TrimSpace(a.LabelMap[cur]); mapped != "" {
			return mapped
		}
	}
	if label := strings.TrimSpace(a.Label); label != "" {
		return label
	}
	return a.ID
}

// petModActionToggleOn 返回开关型动作按钮关联的 checkbox 字段当前是否开启。
func petModActionToggleOn(act petModAction, cfg petModConfig) bool {
	if act.ToggleField == "" {
		return false
	}
	return strings.EqualFold(petModEffectiveValue(act.ToggleField, cfg), "true")
}

// petModActionVisibleWithConfig 同时校验运行态 when_state 与自定义快捷按钮勾选（show_if_selected_in）。
func petModActionVisibleWithConfig(act petModAction, cfg petModConfig, state string) bool {
	if !petModActionVisible(act, state) {
		return false
	}
	if act.ShowIfSelectedIn == "" {
		return true
	}
	var target *petModField
	for i := range cfg.Fields {
		if cfg.Fields[i].Key == act.ShowIfSelectedIn {
			target = &cfg.Fields[i]
			break
		}
	}
	if target == nil {
		return true
	}
	raw, hasRaw := cfg.Values[target.Key]
	selected := pluginMultiSelectCurrentValuesWithPresence(raw, hasRaw, *target)
	for _, item := range selected {
		if strings.EqualFold(strings.TrimSpace(item), strings.TrimSpace(act.ID)) {
			return true
		}
	}
	return false
}

// petModActionVisible 判断动作按钮在当前模组运行态下是否可见。
// WhenState 支持肯定匹配（如 "running"）与否定匹配（如 "!running"）；未配置时始终可见。
// 多个否定项按「全部不命中」判定（AND），多个肯定项按「命中任一」判定（OR）。
func petModActionVisible(act petModAction, state string) bool {
	if len(act.WhenState) == 0 {
		return true
	}
	cur := strings.ToLower(strings.TrimSpace(state))
	hasPositive := false
	positiveMatched := false
	for _, cond := range act.WhenState {
		c := strings.ToLower(strings.TrimSpace(cond))
		if c == "" {
			continue
		}
		if strings.HasPrefix(c, "!") {
			if cur == strings.TrimSpace(c[1:]) {
				return false
			}
			continue
		}
		hasPositive = true
		if cur == c {
			positiveMatched = true
		}
	}
	if hasPositive {
		return positiveMatched
	}
	return true
}

// SavesFields 返回动作前是否要连同当前表单值一起保存；描述符缺省为 true。
func (a petModAction) SavesFields() bool {
	return a.SaveFields == nil || *a.SaveFields
}

type petModConfig struct {
	Schema          int            `json:"schema"`
	Title           string         `json:"title"`
	Desc            string         `json:"description"`
	ActionsPosition string         `json:"actions_position"`
	Fields          []petModField  `json:"fields"`
	Actions         []petModAction `json:"actions"`
	Values          map[string]string
}

// petModEffectiveValue 返回字段当前生效的字符串值（已保存值优先，否则回退默认值），供 when 条件显隐使用。
func petModEffectiveValue(key string, cfg petModConfig) string {
	var target *petModField
	for i := range cfg.Fields {
		if cfg.Fields[i].Key == key {
			target = &cfg.Fields[i]
			break
		}
	}
	raw, hasRaw := cfg.Values[key]
	if target == nil {
		return strings.TrimSpace(raw)
	}
	switch target.Type {
	case "checkbox":
		on, _ := petModCheckboxValue(raw, target.Default)
		return modBoolText(on)
	case "select":
		return pluginSelectCurrentValue(raw, *target)
	case "multi_select":
		return strings.Join(pluginMultiSelectCurrentValuesWithPresence(raw, hasRaw, *target), ",")
	default:
		if hasRaw && strings.TrimSpace(raw) != "" {
			return strings.TrimSpace(raw)
		}
		if target.Default != nil {
			return strings.TrimSpace(fmt.Sprint(target.Default))
		}
		return ""
	}
}

// petModFieldVisible 判断配置项是否满足 when / when_not 条件（无条件时默认可见）。
// when：所有键各自命中允许列表之一才显示；when_not：所有键同时命中排除列表时隐藏。
func petModFieldVisible(field petModField, cfg petModConfig) bool {
	if len(field.When) > 0 {
		for depKey, allowed := range field.When {
			if len(allowed) == 0 {
				continue
			}
			cur := petModEffectiveValue(depKey, cfg)
			matched := false
			for _, want := range allowed {
				if strings.EqualFold(cur, strings.TrimSpace(want)) {
					matched = true
					break
				}
			}
			if !matched {
				return false
			}
		}
	}
	if len(field.WhenNot) > 0 {
		allExcluded := true
		hasRule := false
		for depKey, excluded := range field.WhenNot {
			if len(excluded) == 0 {
				continue
			}
			hasRule = true
			cur := petModEffectiveValue(depKey, cfg)
			matched := false
			for _, deny := range excluded {
				if strings.EqualFold(cur, strings.TrimSpace(deny)) {
					matched = true
					break
				}
			}
			if !matched {
				allExcluded = false
				break
			}
		}
		if hasRule && allExcluded {
			return false
		}
	}
	return true
}

func readPetModConfig(digest, id string) (petModConfig, bool) {
	dir, err := petPluginPackageDir(configRoot(), digest)
	if err != nil {
		return petModConfig{}, false
	}
	modDir := filepath.Join(dir, "runtime", "mods", id)
	raw, err := os.ReadFile(filepath.Join(modDir, "config.ui.json"))
	if err != nil {
		if compat, ok := modConfigCompatDescriptors[id]; ok {
			raw = []byte(compat)
			err = nil
		}
	}
	if err != nil || len(raw) > 256<<10 {
		return petModConfig{}, false
	}
	var cfg petModConfig
	if json.Unmarshal(raw, &cfg) != nil || (len(cfg.Fields) == 0 && len(cfg.Actions) == 0) {
		return petModConfig{}, false
	}
	cfg.Values = readModOptions(filepath.Join(dir, "runtime", "config", id+".ini"))
	return cfg, true
}

// readModOptions 读取 [options] 段；宿主用 GetPrivateProfileString 读的就是这里。
// 兼容官方管理器写出的 UTF-16 BOM 配置和工具箱早期写出的 UTF-8 配置。
func readModOptions(path string) map[string]string {
	values := map[string]string{}
	raw, err := os.ReadFile(path)
	if err != nil || len(raw) == 0 {
		return values
	}
	text := decodeModConfigText(raw)
	section := ""
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(strings.TrimPrefix(line, "\ufeff"))
		if line == "" || strings.HasPrefix(line, ";") || strings.HasPrefix(line, "#") {
			continue
		}
		if strings.HasPrefix(line, "[") && strings.HasSuffix(line, "]") {
			section = strings.TrimSpace(line[1 : len(line)-1])
			continue
		}
		if !strings.EqualFold(section, "options") {
			continue
		}
		key, value, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		values[strings.TrimSpace(key)] = strings.TrimSpace(value)
	}
	return values
}

// decodeModConfigText 解码 INI：支持 UTF-16LE / UTF-16BE BOM、UTF-8 BOM 与无 BOM 的 UTF-8。
func decodeModConfigText(raw []byte) string {
	switch {
	case len(raw) >= 2 && raw[0] == 0xff && raw[1] == 0xfe:
		return decodeUTF16(raw[2:], false)
	case len(raw) >= 2 && raw[0] == 0xfe && raw[1] == 0xff:
		return decodeUTF16(raw[2:], true)
	case len(raw) >= 3 && raw[0] == 0xef && raw[1] == 0xbb && raw[2] == 0xbf:
		return string(raw[3:])
	}
	return string(raw)
}

func decodeUTF16(raw []byte, bigEndian bool) string {
	if len(raw)%2 != 0 {
		raw = raw[:len(raw)-1]
	}
	units := make([]uint16, 0, len(raw)/2)
	for i := 0; i+1 < len(raw); i += 2 {
		if bigEndian {
			units = append(units, uint16(raw[i])<<8|uint16(raw[i+1]))
		} else {
			units = append(units, uint16(raw[i+1])<<8|uint16(raw[i]))
		}
	}
	return string(utf16.Decode(units))
}

// encodeModConfigText 按官方约定写出 UTF-16LE BOM 的 INI 文本。
// 宿主的 GetPrivateProfileStringW 与官方管理器都按 UTF-16 BOM 读取。
func encodeModConfigText(text string) []byte {
	units := utf16.Encode([]rune(text))
	out := make([]byte, 0, 2+len(units)*2)
	out = append(out, 0xff, 0xfe)
	for _, u := range units {
		out = append(out, byte(u), byte(u>>8))
	}
	return out
}

// writeModOption 改写某个键；模组每个采样周期都会读一次配置，所以改完即生效。
func writeModOption(digest, id, key, value string) error {
	return writeModOptions(digest, id, map[string]string{key: value})
}

// writeModOptions 原子地合并写入多个键，保留其它已有键。
func writeModOptions(digest, id string, updates map[string]string) error {
	dir, err := petPluginPackageDir(configRoot(), digest)
	if err != nil {
		return err
	}
	optionsDir := filepath.Join(dir, "runtime", "config")
	if err := os.MkdirAll(optionsDir, 0700); err != nil {
		return err
	}
	path := filepath.Join(optionsDir, id+".ini")
	values := readModOptions(path)
	for k, v := range updates {
		values[k] = v
	}
	keys := make([]string, 0, len(values))
	for k := range values {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var b strings.Builder
	b.WriteString("[options]\r\n")
	for _, k := range keys {
		b.WriteString(k + "=" + values[k] + "\r\n")
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, encodeModConfigText(b.String()), 0600); err != nil {
		return err
	}
	if err := renameModConfigWithRetry(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return nil
}

// renameModConfigWithRetry 处理 Windows 上模组宿主正在读取配置时的短暂占用：
// 宿主每个采样周期会多次调用 GetPrivateProfileStringW 打开配置文件，
// 与这里的原子 rename 撞上时会返回 Access is denied。短暂重试即可等到读取空隙。
func renameModConfigWithRetry(tmp, path string) error {
	const attempts = 30
	const retryDelay = 15 * time.Millisecond
	var err error
	for i := 0; i < attempts; i++ {
		if err = os.Rename(tmp, path); err == nil {
			return nil
		}
		if i+1 < attempts {
			time.Sleep(retryDelay)
		}
	}
	return err
}

// newModRevision 生成动作按钮使用的新 revision，让模组能识别重复点击。
func newModRevision() string {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return fmt.Sprintf("%032x", uint64(time.Now().UnixNano()))
	}
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	return hex.EncodeToString(b[:])
}

func sortStrings(list []string) {
	for i := 1; i < len(list); i++ {
		for j := i; j > 0 && list[j] < list[j-1]; j-- {
			list[j], list[j-1] = list[j-1], list[j]
		}
	}
}

func modBoolText(value bool) string {
	if value {
		return "true"
	}
	return "false"
}

// petModCheckboxValue 解析 INI 里的勾选值；缺失或无效时回落到描述符默认值。
func petModCheckboxValue(raw string, def any) (on bool, valid bool) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "1", "true":
		return true, true
	case "0", "false":
		return false, true
	case "":
		return petModCheckboxDefault(def), true
	}
	return petModCheckboxDefault(def), false
}

func petModCheckboxDefault(def any) bool {
	switch v := def.(type) {
	case bool:
		return v
	case string:
		s := strings.ToLower(strings.TrimSpace(v))
		return s == "true" || s == "1"
	case float64:
		return v != 0
	}
	return false
}

// DefaultNumber 兼容 default 是数字或布尔（checkbox）两种写法。
func (f petModField) DefaultNumber() float64 {
	switch value := f.Default.(type) {
	case float64:
		return value
	case bool:
		if value {
			return 1
		}
	}
	return f.Min
}

func (f petModField) hasBounds() bool {
	return f.Max > f.Min
}

func (f petModField) normalizeNumber(v float64) float64 {
	if f.Type == "integer" {
		v = math.Round(v)
	}
	if f.hasBounds() {
		if v < f.Min {
			v = f.Min
		} else if v > f.Max {
			v = f.Max
		}
	}
	if f.Type != "integer" {
		v = math.Round(v*1e6) / 1e6
	}
	return v
}

func formatModNumber(field petModField, v float64) string {
	if field.Type == "integer" {
		return strconv.Itoa(int(math.Round(v)))
	}
	rounded := math.Round(v*1e6) / 1e6
	return strconv.FormatFloat(rounded, 'f', -1, 64)
}

// petModFieldNumber 读取数值字段：空值用默认值，无法解析时也回落默认值并标记 invalid。
func petModFieldNumber(raw string, field petModField) (value float64, valid bool) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return field.normalizeNumber(field.DefaultNumber()), true
	}
	v, err := strconv.ParseFloat(raw, 64)
	if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
		return field.normalizeNumber(field.DefaultNumber()), false
	}
	return field.normalizeNumber(v), true
}

func petModFieldValue(raw string, fallback float64) float64 {
	if value, err := strconv.ParseFloat(strings.TrimSpace(raw), 64); err == nil {
		return value
	}
	return fallback
}

// petModFieldPresets 返回指定字段值的快捷档位，并过滤掉超出描述符范围的档位。
func petModFieldPresets(field petModField) []int {
	if field.Type != "integer" {
		return nil
	}
	var all []int
	switch field.Key {
	case "range_m":
		all = []int{1000, 3000, 5000, 10000}
	case "pulse_sec":
		all = []int{3, 5, 10}
	default:
		return nil
	}
	out := make([]int, 0, len(all))
	for _, v := range all {
		if field.hasBounds() && (float64(v) < field.Min || float64(v) > field.Max) {
			continue
		}
		out = append(out, v)
	}
	return out
}

func petModFieldPresetLabel(key string, value int) string {
	if key == "range_m" {
		if value%1000 == 0 {
			return strconv.Itoa(value/1000) + "k"
		}
		return strconv.Itoa(value) + "m"
	}
	return strconv.Itoa(value) + "s"
}

// 文本字段：未配置 max_length 时默认为 256，最长 4096。
func (f petModField) textMaxLength() int {
	if f.MaxLength <= 0 {
		return 256
	}
	if f.MaxLength > 4096 {
		return 4096
	}
	return f.MaxLength
}

func (f petModField) defaultText() string {
	if s, ok := f.Default.(string); ok {
		return s
	}
	return ""
}

func normalizeModText(raw string, field petModField) string {
	text := strings.TrimSpace(strings.NewReplacer("\r", "", "\n", "", "\x00", "").Replace(raw))
	runes := []rune(text)
	if limit := field.textMaxLength(); len(runes) > limit {
		runes = runes[:limit]
	}
	return string(runes)
}

// 热键字段：默认值形如 {"key":118,"control":false,"alt":false,"shift":false}。
func petModHotkeyDefault(field petModField) (vk int, ctrl, alt, shift bool) {
	obj, ok := field.Default.(map[string]any)
	if !ok {
		return 0, false, false, false
	}
	if n, ok := obj["key"].(float64); ok && n > 0 {
		vk = int(n)
	}
	flag := func(name string) bool {
		v, ok := obj[name]
		if !ok {
			return false
		}
		b, _ := petModCheckboxValue(fmt.Sprint(v), false)
		return b
	}
	return vk, flag("control"), flag("alt"), flag("shift")
}

func petModHotkeyRead(field petModField, values map[string]string) (vk int, ctrl, alt, shift bool, valid bool) {
	defVK, defCtrl, defAlt, defShift := petModHotkeyDefault(field)
	vk, ctrl, alt, shift, valid = defVK, defCtrl, defAlt, defShift, true
	if raw, ok := values[field.Key+"_vk"]; ok {
		n, err := strconv.Atoi(strings.TrimSpace(raw))
		if err != nil || n <= 0 || n > 255 {
			valid = false
		} else {
			vk = n
		}
	}
	if raw, ok := values[field.Key+"_ctrl"]; ok {
		b, okFlag := petModCheckboxValue(raw, defCtrl)
		ctrl = b
		valid = valid && okFlag
	}
	if raw, ok := values[field.Key+"_alt"]; ok {
		b, okFlag := petModCheckboxValue(raw, defAlt)
		alt = b
		valid = valid && okFlag
	}
	if raw, ok := values[field.Key+"_shift"]; ok {
		b, okFlag := petModCheckboxValue(raw, defShift)
		shift = b
		valid = valid && okFlag
	}
	return vk, ctrl, alt, shift, valid
}

func modHotkeyOptionValues(prefix string, vk int, ctrl, alt, shift bool) map[string]string {
	return map[string]string{
		prefix + "_vk":    strconv.Itoa(vk),
		prefix + "_ctrl":  modBoolText(ctrl),
		prefix + "_alt":   modBoolText(alt),
		prefix + "_shift": modBoolText(shift),
	}
}
