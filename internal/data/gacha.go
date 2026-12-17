package data

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"kogyokubox/assets"
)

// GachaCatalogItem 是静态抽卡目录中的单条角色或灵子元数据。
type GachaCatalogItem struct {
	Name    string `json:"name"`
	Stars   int    `json:"stars"`
	Kind    string `json:"kind"` // "hero" | "soul"
	IconPNG string `json:"icon_png,omitempty"`
}

// GachaCatalogPool 是单个卡池的静态元数据。
type GachaCatalogPool struct {
	Name     string   `json:"name"`
	Category int      `json:"category"`
	UPIDs    []string `json:"up_ids,omitempty"`
}

// GachaCategoryMeta 描述一个卡池大类的名称、保底上限与排序。
type GachaCategoryMeta struct {
	ID      int    `json:"id"`
	Name    string `json:"name"`
	Pity5   int    `json:"pity5"`
	Pity4   int    `json:"pity4"`
	PityID5 int    `json:"pity_id5"`
	Order   int    `json:"order"`
}

// GachaCatalog 是内置抽卡静态映射目录。
type GachaCatalog struct {
	Items      map[string]GachaCatalogItem  `json:"items"`
	Pools      map[string]GachaCatalogPool  `json:"pools"`
	Categories map[string]GachaCategoryMeta `json:"categories"`
}

var (
	gachaCatalogOnce sync.Once
	gachaCatalogVal  *GachaCatalog
	gachaCatalogErr  error
)

// LoadGachaCatalog 读取并缓存 assets/data/gacha-catalog.json.gz。
func LoadGachaCatalog() (*GachaCatalog, error) {
	gachaCatalogOnce.Do(func() {
		raw, err := assets.ReadFile("data/gacha-catalog.json")
		if err != nil {
			gachaCatalogErr = err
			return
		}
		var cat GachaCatalog
		if err := json.Unmarshal(raw, &cat); err != nil {
			gachaCatalogErr = err
			return
		}
		gachaCatalogVal = &cat
	})
	return gachaCatalogVal, gachaCatalogErr
}

// ItemKey 返回 itemType:itemID 格式键。
func GachaItemKey(itemType, itemID int) string {
	return fmt.Sprintf("%d:%d", itemType, itemID)
}

// LookupItem 查询抽卡产物的名称、星级与类型；未命中时返回安全兜底值。
func (c *GachaCatalog) LookupItem(itemType, itemID int) GachaCatalogItem {
	if c != nil {
		if it, ok := c.Items[GachaItemKey(itemType, itemID)]; ok {
			return it
		}
	}
	kind := "soul"
	prefix := "灵子"
	if itemType == 1 {
		kind = "hero"
		prefix = "角色"
	}
	return GachaCatalogItem{
		Name:  fmt.Sprintf("%s #%d", prefix, itemID),
		Stars: 3,
		Kind:  kind,
	}
}

// PoolName 返回卡池名称；未知卡池回落到其大类名称或编号。
func (c *GachaCatalog) PoolName(poolID, gachaType int) string {
	if c != nil {
		if p, ok := c.Pools[strconv.Itoa(poolID)]; ok && p.Name != "" {
			return p.Name
		}
		if cat, ok := c.Categories[strconv.Itoa(gachaType)]; ok && cat.Name != "" {
			return fmt.Sprintf("%s #%d", cat.Name, poolID)
		}
	}
	return fmt.Sprintf("卡池 #%d", poolID)
}

// CategoryMeta 返回卡池大类的元数据。
func (c *GachaCatalog) CategoryMeta(gachaType int) GachaCategoryMeta {
	if c != nil {
		if cat, ok := c.Categories[strconv.Itoa(gachaType)]; ok {
			return cat
		}
	}
	return GachaCategoryMeta{ID: gachaType, Name: fmt.Sprintf("卡池 %d", gachaType), Pity5: 90, Pity4: 10, Order: 99}
}

// OrderedCategories 按展示顺序返回全部卡池大类。
func (c *GachaCatalog) OrderedCategories() []GachaCategoryMeta {
	if c == nil || len(c.Categories) == 0 {
		return nil
	}
	list := make([]GachaCategoryMeta, 0, len(c.Categories))
	for _, m := range c.Categories {
		list = append(list, m)
	}
	sort.Slice(list, func(i, j int) bool {
		if list[i].Order != list[j].Order {
			return list[i].Order < list[j].Order
		}
		return list[i].ID < list[j].ID
	})
	return list
}

// IsPoolUP 判断物品是否为指定限定池的当期 UP 产物。
// 返回 (isUP, known)：仅当该卡池配置了 up_ids 时 known 为 true。
func (c *GachaCatalog) IsPoolUP(poolID, itemType, itemID int) (bool, bool) {
	if c == nil {
		return false, false
	}
	p, ok := c.Pools[strconv.Itoa(poolID)]
	if !ok || len(p.UPIDs) == 0 {
		return false, false
	}
	key := GachaItemKey(itemType, itemID)
	for _, up := range p.UPIDs {
		if up == key {
			return true, true
		}
	}
	return false, true
}

// GachaPity 是服务端下发的卡池保底计数。
type GachaPity struct {
	PityID      int  `json:"pity_id"`
	PityCount   int  `json:"pity_count"`
	IsCompleted bool `json:"is_completed"`
}

// GachaPoolStatus 是活跃卡池的实时计数快照。
type GachaPoolStatus struct {
	PoolID        int         `json:"pool_id"`
	DrawCount     int         `json:"draw_count"`
	LastGachaTime int64       `json:"last_gacha_time"`
	UPCount       int         `json:"up_count,omitempty"`
	Pities        []GachaPity `json:"pities,omitempty"`
}

// GachaRecord 是单次抽卡记录（十连拆分为 10 条，按 sub_index=0..9 从旧到新编号）。
type GachaRecord struct {
	RecordID  int64 `json:"record_id"`
	SubIndex  int   `json:"sub_index"`
	PoolID    int   `json:"pool_id"`
	GachaType int   `json:"gacha_type"`
	ItemType  int   `json:"item_type"`
	ItemID    int   `json:"item_id"`
	ItemNum   int   `json:"item_num"`
	GachaTime int64 `json:"gacha_time"`
}

// UniqueKey 返回用于增量合并去重的稳定主键。
func (r GachaRecord) UniqueKey() string {
	if r.RecordID != 0 {
		return fmt.Sprintf("%d:%d:%d", r.GachaType, r.RecordID, r.SubIndex)
	}
	return fmt.Sprintf("%d:t%d:%d:%d:%d", r.GachaType, r.GachaTime, r.SubIndex, r.ItemType, r.ItemID)
}

// GachaArchive 是单个玩家 UID 的永久本地抽卡存档。
type GachaArchive struct {
	Schema     int                         `json:"schema"`
	PlayerUID  string                      `json:"player_uid"`
	PlayerName string                      `json:"player_name"`
	UpdatedAt  string                      `json:"updated_at"`
	Pools      []GachaPoolStatus           `json:"pools,omitempty"`
	Records    []GachaRecord               `json:"records"`
	ItemMeta   map[string]GachaCatalogItem `json:"item_meta,omitempty"`
}

// MergeGachaArchive 把新采集或导入的抽卡记录增量合并到现有存档中，返回合并后存档与新增条数。
func MergeGachaArchive(base, incoming GachaArchive) (GachaArchive, int) {
	out := GachaArchive{
		Schema:     1,
		PlayerUID:  strings.TrimSpace(base.PlayerUID),
		PlayerName: strings.TrimSpace(base.PlayerName),
		UpdatedAt:  time.Now().Format(time.RFC3339),
	}
	if u := strings.TrimSpace(incoming.PlayerUID); u != "" {
		out.PlayerUID = u
	}
	if n := strings.TrimSpace(incoming.PlayerName); n != "" {
		out.PlayerName = n
	}
	out.Pools = mergeGachaPools(base.Pools, incoming.Pools)
	if len(base.ItemMeta) > 0 || len(incoming.ItemMeta) > 0 {
		out.ItemMeta = make(map[string]GachaCatalogItem, len(base.ItemMeta)+len(incoming.ItemMeta))
		for k, v := range base.ItemMeta {
			out.ItemMeta[k] = v
		}
		for k, v := range incoming.ItemMeta {
			if v.Name != "" && v.Stars > 0 {
				out.ItemMeta[k] = v
			}
		}
	}

	seen := make(map[string]struct{}, len(base.Records)+len(incoming.Records))
	merged := make([]GachaRecord, 0, len(base.Records)+len(incoming.Records))
	for _, r := range base.Records {
		if r.ItemID <= 0 {
			continue
		}
		k := r.UniqueKey()
		if _, dup := seen[k]; dup {
			continue
		}
		seen[k] = struct{}{}
		merged = append(merged, r)
	}
	added := 0
	for _, r := range incoming.Records {
		if r.ItemID <= 0 {
			continue
		}
		k := r.UniqueKey()
		if _, dup := seen[k]; dup {
			continue
		}
		seen[k] = struct{}{}
		merged = append(merged, r)
		added++
	}

	sort.Slice(merged, func(i, j int) bool {
		if merged[i].GachaTime != merged[j].GachaTime {
			return merged[i].GachaTime < merged[j].GachaTime
		}
		if merged[i].RecordID != merged[j].RecordID {
			return merged[i].RecordID < merged[j].RecordID
		}
		return merged[i].SubIndex < merged[j].SubIndex
	})
	out.Records = merged
	return out, added
}

// mergeGachaPools 按 PoolID 合并卡池状态，优先保留 LastGachaTime 更新、其次 DrawCount 更大的记录，
// 防止导入旧备份 JSON 时把本地较新的服务端实时保底计数回退覆盖。
func mergeGachaPools(base, incoming []GachaPoolStatus) []GachaPoolStatus {
	if len(base) == 0 && len(incoming) == 0 {
		return nil
	}
	byID := make(map[int]GachaPoolStatus, len(base)+len(incoming))
	for _, p := range base {
		if p.PoolID <= 0 {
			continue
		}
		byID[p.PoolID] = p
	}
	for _, p := range incoming {
		if p.PoolID <= 0 {
			continue
		}
		cur, exists := byID[p.PoolID]
		if !exists {
			byID[p.PoolID] = p
			continue
		}
		if p.LastGachaTime > cur.LastGachaTime ||
			(p.LastGachaTime == cur.LastGachaTime && p.DrawCount >= cur.DrawCount) {
			byID[p.PoolID] = p
		}
	}
	out := make([]GachaPoolStatus, 0, len(byID))
	for _, p := range byID {
		out = append(out, p)
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].PoolID < out[j].PoolID
	})
	return out
}

// ParseGachaImportJSON 解析本工具导出或插件原始返回的抽卡 JSON。
func ParseGachaImportJSON(raw []byte) (GachaArchive, error) {
	var wrapper struct {
		GachaExport *GachaArchive `json:"gacha_export"`
	}
	if err := json.Unmarshal(raw, &wrapper); err == nil && wrapper.GachaExport != nil && (len(wrapper.GachaExport.Records) > 0 || len(wrapper.GachaExport.Pools) > 0) {
		return *wrapper.GachaExport, nil
	}
	var direct GachaArchive
	if err := json.Unmarshal(raw, &direct); err != nil {
		return GachaArchive{}, fmt.Errorf("解析抽卡 JSON 失败：%w", err)
	}
	if len(direct.Records) == 0 && len(direct.Pools) == 0 {
		return GachaArchive{}, errors.New("文件中未找到有效的抽卡记录")
	}
	return direct, nil
}

// GachaArchiveDir 返回本地抽卡存档目录（%LOCALAPPDATA%\KogyokuBox\gacha）。
func GachaArchiveDir() (string, error) {
	root := strings.TrimSpace(os.Getenv("LOCALAPPDATA"))
	if root == "" {
		return "", errors.New("无法定位 LOCALAPPDATA 目录")
	}
	return filepath.Join(root, "KogyokuBox", "gacha"), nil
}

// GachaIconDir 返回从游戏内实时导出的 5★ 图标本地缓存目录。
func GachaIconDir() (string, error) {
	dir, err := GachaArchiveDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "icons"), nil
}

// GachaIconCachePath 返回指定角色或灵子动态缓存图标的文件路径。
func GachaIconCachePath(kind string, itemID int) string {
	if itemID <= 0 {
		return ""
	}
	dir, err := GachaIconDir()
	if err != nil {
		return ""
	}
	prefix := "soul"
	if kind == "hero" {
		prefix = "hero"
	}
	return filepath.Join(dir, fmt.Sprintf("%s_%d.png", prefix, itemID))
}

// PersistGachaIcons 将游戏内实时采集到的 5★ 图标 Base64 PNG 落盘缓存，并清理内存中的 Base64 字段以保持 JSON 存档轻量。
func PersistGachaIcons(archive *GachaArchive) {
	if archive == nil || len(archive.ItemMeta) == 0 {
		return
	}
	dir, err := GachaIconDir()
	if err != nil {
		return
	}
	var dirReady bool
	for key, meta := range archive.ItemMeta {
		if strings.TrimSpace(meta.IconPNG) == "" {
			continue
		}
		raw, decErr := base64.StdEncoding.DecodeString(strings.TrimSpace(meta.IconPNG))
		meta.IconPNG = ""
		archive.ItemMeta[key] = meta
		// 仅接受合法 PNG 头且大小合理（<= 256KB）的图标
		if decErr != nil || len(raw) < 24 || len(raw) > 256*1024 ||
			raw[0] != 0x89 || raw[1] != 'P' || raw[2] != 'N' || raw[3] != 'G' {
			continue
		}
		parts := strings.Split(key, ":")
		if len(parts) != 2 {
			continue
		}
		itemID, idErr := strconv.Atoi(parts[1])
		if idErr != nil || itemID <= 0 {
			continue
		}
		if !dirReady {
			if mkErr := os.MkdirAll(dir, 0o700); mkErr != nil {
				return
			}
			dirReady = true
		}
		prefix := "soul"
		if meta.Kind == "hero" || parts[0] == "1" {
			prefix = "hero"
		}
		dst := filepath.Join(dir, fmt.Sprintf("%s_%d.png", prefix, itemID))
		tmp := dst + ".tmp"
		if wErr := os.WriteFile(tmp, raw, 0o600); wErr == nil {
			_ = os.Rename(tmp, dst)
		}
	}
}

func sanitizeArchiveUID(uid string) string {
	uid = strings.TrimSpace(uid)
	if uid == "" {
		return "default"
	}
	var b strings.Builder
	for _, r := range uid {
		if (r >= '0' && r <= '9') || (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || r == '-' || r == '_' {
			b.WriteRune(r)
		}
	}
	if b.Len() == 0 {
		return "default"
	}
	return b.String()
}

// SaveGachaArchive 原子保存玩家抽卡存档（同时落盘动态图标缓存）。
func SaveGachaArchive(archive GachaArchive) error {
	PersistGachaIcons(&archive)
	dir, err := GachaArchiveDir()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	dst := filepath.Join(dir, sanitizeArchiveUID(archive.PlayerUID)+".json")
	raw, err := json.MarshalIndent(archive, "", "  ")
	if err != nil {
		return err
	}
	tmp := dst + ".tmp"
	if err := os.WriteFile(tmp, raw, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, dst)
}

// LoadGachaArchive 读取指定 UID 的抽卡存档；若 uid 为空则读取最近更新的一份存档。
func LoadGachaArchive(uid string) (GachaArchive, bool, error) {
	dir, err := GachaArchiveDir()
	if err != nil {
		return GachaArchive{}, false, err
	}
	if strings.TrimSpace(uid) != "" {
		path := filepath.Join(dir, sanitizeArchiveUID(uid)+".json")
		raw, err := os.ReadFile(path)
		if errors.Is(err, os.ErrNotExist) {
			return GachaArchive{}, false, nil
		}
		if err != nil {
			return GachaArchive{}, false, err
		}
		var a GachaArchive
		if err := json.Unmarshal(raw, &a); err != nil {
			return GachaArchive{}, false, err
		}
		return a, true, nil
	}
	entries, err := os.ReadDir(dir)
	if errors.Is(err, os.ErrNotExist) {
		return GachaArchive{}, false, nil
	}
	if err != nil {
		return GachaArchive{}, false, err
	}
	var latestPath string
	var latestMod time.Time
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(strings.ToLower(e.Name()), ".json") {
			continue
		}
		info, err := e.Info()
		if err != nil {
			continue
		}
		if latestPath == "" || info.ModTime().After(latestMod) {
			latestPath = filepath.Join(dir, e.Name())
			latestMod = info.ModTime()
		}
	}
	if latestPath == "" {
		return GachaArchive{}, false, nil
	}
	raw, err := os.ReadFile(latestPath)
	if err != nil {
		return GachaArchive{}, false, err
	}
	var a GachaArchive
	if err := json.Unmarshal(raw, &a); err != nil {
		return GachaArchive{}, false, err
	}
	return a, true, nil
}

// GachaFiveStar 是单个 5★ 出金记录的统计条目。
type GachaFiveStar struct {
	Record     GachaRecord
	Name       string
	Kind       string // "hero" | "soul"
	PoolName   string
	PityUsed   int  // 距离上一个 5★ 用了多少抽
	UPKnown    bool // 该池是否明确区分 UP / 歪
	IsUP       bool
}

// GachaResolvedRecord 是附带展示元数据的单条记录（按时间从新到旧排序供明细页展示）。
type GachaResolvedRecord struct {
	Record   GachaRecord
	Name     string
	Stars    int
	Kind     string
	PoolName string
	PullNo   int // 该卡池大类内从旧到新的第几抽
}

// GachaCategoryStats 是单个卡池大类的完整统计结果。
type GachaCategoryStats struct {
	Meta         GachaCategoryMeta
	TotalPulls   int
	Count5       int
	Count4       int
	Count3       int
	Rate5        float64
	Rate4        float64
	AvgPity5     float64
	AvgPity4     float64
	MinPity5     int    // 最欧单金抽数（0 表示尚无出金）
	MaxPity5     int    // 最非单金抽数（0 表示尚无出金）
	CurrentPity5 int    // 距上次 5★ 已垫抽数
	CurrentPity4 int    // 距上次 4★/5★ 已垫抽数
	ServerPity5  int    // 服务端实时保底计数（-1 表示未返回）
	FirstTime    int64  // 该卡池最早抽卡时间戳
	LastTime     int64  // 该卡池最近抽卡时间戳
	LuckLevel    string // 欧非评级文案（欧皇 / 小欧 / 平稳 / 偏非 / 非酋）
	LuckTag      string // 欧非分档键（lucky / good / normal / unlucky / cursed）
	FiveStars    []GachaFiveStar       // 按出金时间从新到旧排序
	Records      []GachaResolvedRecord // 按时间从新到旧排序
}

// GachaSummary 是整个账号的抽卡统计总览。
type GachaSummary struct {
	TotalPulls      int
	Total5          int
	Total4          int
	Total3          int
	Rate5           float64
	AvgPity5        float64
	LimitedPulls    int     // 限定池（弦定+羁点）总抽数
	Limited5        int     // 限定池总 5★ 数
	LimitedAvgPity5 float64 // 限定池平均出金抽数
	MinPity5        int     // 全池最欧单金
	MaxPity5        int     // 全池最非单金
	FirstTime       int64   // 全池最早抽卡时间
	LastTime        int64   // 全池最近抽卡时间
	LuckLevel       string  // 账号综合欧非评级
	LuckTag         string  // 账号综合欧非分档键
	Categories      []GachaCategoryStats
	ByType          map[int]*GachaCategoryStats
}

// gachaLuckGrade 按出金均值占该池硬保底上限的比例评定欧非分档。
func gachaLuckGrade(avgRatio float64) (level, tag string) {
	switch {
	case avgRatio <= 0.45:
		return "欧皇", "lucky"
	case avgRatio <= 0.62:
		return "小欧", "good"
	case avgRatio <= 0.78:
		return "平稳", "normal"
	case avgRatio <= 0.88:
		return "偏非", "unlucky"
	default:
		return "非酋", "cursed"
	}
}

// AnalyzeGacha 对抽卡存档做分卡池与全局统计分析。
func AnalyzeGacha(archive GachaArchive, cat *GachaCatalog) GachaSummary {
	summary := GachaSummary{
		ByType: make(map[int]*GachaCategoryStats),
	}

	// 收集服务端实时保底计数（按 pity_id 索引）
	serverPityByID := make(map[int]int)
	for _, p := range archive.Pools {
		for _, py := range p.Pities {
			if py.PityID > 0 {
				serverPityByID[py.PityID] = py.PityCount
			}
		}
	}

	// 按卡池大类分桶（保持原存档中由旧到新的顺序）
	buckets := make(map[int][]GachaRecord)
	for _, r := range archive.Records {
		gt := r.GachaType
		if gt == 0 && cat != nil {
			if p, ok := cat.Pools[strconv.Itoa(r.PoolID)]; ok {
				gt = p.Category
			}
		}
		buckets[gt] = append(buckets[gt], r)
	}

	// 确定要展示的大类顺序（内置大类优先，再加上可能出现的新大类）
	ordered := cat.OrderedCategories()
	seenType := make(map[int]bool, len(ordered))
	for _, m := range ordered {
		seenType[m.ID] = true
	}
	for gt := range buckets {
		if !seenType[gt] {
			ordered = append(ordered, cat.CategoryMeta(gt))
			seenType[gt] = true
		}
	}

	totalPitySum := 0
	totalPityCount := 0
	totalNormRatioSum := 0.0
	limitedPitySum := 0

	for _, meta := range ordered {
		recs := buckets[meta.ID]
		st := GachaCategoryStats{
			Meta:        meta,
			TotalPulls:  len(recs),
			ServerPity5: -1,
		}
		if meta.PityID5 > 0 {
			if sp, ok := serverPityByID[meta.PityID5]; ok {
				st.ServerPity5 = sp
			}
		}
		pityMax := meta.Pity5
		if pityMax <= 0 {
			pityMax = 90
		}
		isLimited := meta.ID == 1 || meta.ID == 2

		pity := 0
		pity4 := 0
		pitySum := 0
		pity4Sum := 0
		pity4Count := 0
		resolved := make([]GachaResolvedRecord, len(recs))
		fiveAsc := make([]GachaFiveStar, 0)

		for idx, r := range recs {
			pity++
			pity4++
			if r.GachaTime > 0 {
				if st.FirstTime == 0 || r.GachaTime < st.FirstTime {
					st.FirstTime = r.GachaTime
				}
				if r.GachaTime > st.LastTime {
					st.LastTime = r.GachaTime
				}
				if summary.FirstTime == 0 || r.GachaTime < summary.FirstTime {
					summary.FirstTime = r.GachaTime
				}
				if r.GachaTime > summary.LastTime {
					summary.LastTime = r.GachaTime
				}
			}
			var item GachaCatalogItem
			if metaItem, ok := archive.ItemMeta[GachaItemKey(r.ItemType, r.ItemID)]; ok && metaItem.Name != "" && metaItem.Stars > 0 {
				item = metaItem
			} else {
				item = cat.LookupItem(r.ItemType, r.ItemID)
			}
			poolName := cat.PoolName(r.PoolID, meta.ID)
			switch item.Stars {
			case 5:
				st.Count5++
				isUP, known := cat.IsPoolUP(r.PoolID, r.ItemType, r.ItemID)
				fiveAsc = append(fiveAsc, GachaFiveStar{
					Record:   r,
					Name:     item.Name,
					Kind:     item.Kind,
					PoolName: poolName,
					PityUsed: pity,
					UPKnown:  known,
					IsUP:     isUP,
				})
				if st.MinPity5 == 0 || pity < st.MinPity5 {
					st.MinPity5 = pity
				}
				if pity > st.MaxPity5 {
					st.MaxPity5 = pity
				}
				if summary.MinPity5 == 0 || pity < summary.MinPity5 {
					summary.MinPity5 = pity
				}
				if pity > summary.MaxPity5 {
					summary.MaxPity5 = pity
				}
				pitySum += pity
				totalPitySum += pity
				totalPityCount++
				totalNormRatioSum += float64(pity) / float64(pityMax)
				if isLimited {
					limitedPitySum += pity
				}
				pity = 0
				pity4 = 0
			case 4:
				st.Count4++
				pity4Sum += pity4
				pity4Count++
				pity4 = 0
			default:
				st.Count3++
			}
			resolved[idx] = GachaResolvedRecord{
				Record:   r,
				Name:     item.Name,
				Stars:    item.Stars,
				Kind:     item.Kind,
				PoolName: poolName,
				PullNo:   idx + 1,
			}
		}

		st.CurrentPity5 = pity
		st.CurrentPity4 = pity4
		if st.TotalPulls > 0 {
			st.Rate5 = float64(st.Count5) * 100 / float64(st.TotalPulls)
			st.Rate4 = float64(st.Count4) * 100 / float64(st.TotalPulls)
		}
		if st.Count5 > 0 {
			st.AvgPity5 = float64(pitySum) / float64(st.Count5)
			st.LuckLevel, st.LuckTag = gachaLuckGrade(st.AvgPity5 / float64(pityMax))
		}
		if pity4Count > 0 {
			st.AvgPity4 = float64(pity4Sum) / float64(pity4Count)
		}

		// 翻转为从新到旧，方便界面展示最近出金与最近记录
		for i, j := 0, len(fiveAsc)-1; i < j; i, j = i+1, j-1 {
			fiveAsc[i], fiveAsc[j] = fiveAsc[j], fiveAsc[i]
		}
		for i, j := 0, len(resolved)-1; i < j; i, j = i+1, j-1 {
			resolved[i], resolved[j] = resolved[j], resolved[i]
		}
		st.FiveStars = fiveAsc
		st.Records = resolved

		summary.TotalPulls += st.TotalPulls
		summary.Total5 += st.Count5
		summary.Total4 += st.Count4
		summary.Total3 += st.Count3
		if isLimited {
			summary.LimitedPulls += st.TotalPulls
			summary.Limited5 += st.Count5
		}
		summary.Categories = append(summary.Categories, st)
	}

	if summary.TotalPulls > 0 {
		summary.Rate5 = float64(summary.Total5) * 100 / float64(summary.TotalPulls)
	}
	if totalPityCount > 0 {
		summary.AvgPity5 = float64(totalPitySum) / float64(totalPityCount)
		summary.LuckLevel, summary.LuckTag = gachaLuckGrade(totalNormRatioSum / float64(totalPityCount))
	}
	if summary.Limited5 > 0 {
		summary.LimitedAvgPity5 = float64(limitedPitySum) / float64(summary.Limited5)
	}
	for i := range summary.Categories {
		summary.ByType[summary.Categories[i].Meta.ID] = &summary.Categories[i]
	}
	return summary
}
