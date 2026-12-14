package plugin

import (
	"encoding/binary"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"time"
	"unicode/utf16"
	"unsafe"

	"golang.org/x/sys/windows"

	"kogyokubox/internal/config"
)

// 数据源自动发现：先看玩家上次选过的文件，再找本机 AzurLua 安装目录。
// 整个过程只读，不创建、不删除游戏或 mod 文件；找到可用文件后才把它记进设置。
type DataSourceService struct{}

const (
	dataSourceReady       = "ready"
	dataSourceNoLoader    = "no-loader"
	dataSourceNoMod       = "no-mod"
	dataSourceModDisabled = "mod-disabled"
	dataSourceNoExport    = "no-export"
	dataSourceUnreadable  = "unreadable"
)

type DataSourceStatus struct {
	State        string `json:"state"`
	Message      string `json:"message"`
	Path         string `json:"path"`
	LoaderRoot   string `json:"loaderRoot"`
	ModRoot      string `json:"modRoot"`
	ModVersion   string `json:"modVersion"`
	PlayerName   string `json:"playerName"`
	ExportedAt   int64  `json:"exportedAt"`
	ExportedText string `json:"exportedText"`
	Modified     int64  `json:"modified"`
	Size         int64  `json:"size"`
	ItemCount    int    `json:"itemCount"`
	PetCount     int    `json:"petCount"`
	HasInventory bool   `json:"hasInventory"`
	HasPets      bool   `json:"hasPets"`
}

type exportInfo struct {
	Path         string
	Modified     int64
	Size         int64
	Format       string
	Schema       int
	PlayerUID    string
	PlayerName   string
	ItemCount    int
	PetCount     int
	HasInventory bool
	HasPets      bool
}

type exportPointer struct {
	Format       string `json:"format"`
	Schema       int    `json:"schema"`
	Entry        string `json:"entry"`
	ModVersion   string `json:"mod_version"`
	UID          string `json:"uid"`
	PlayerName   string `json:"player_name"`
	ExportedAt   int64  `json:"exported_at"`
	ExportedText string `json:"exported_text"`
	ItemCount    int    `json:"item_count"`
	PetCount     int    `json:"pet_count"`
}

type loaderCandidate struct {
	Root    string
	Mod     modInfo
	Export  exportInfo
	Pointer exportPointer
	Err     error
}

type modInfo struct {
	Exists  bool
	Root    string
	Version string
	Enabled bool
	Known   bool
}

var (
	procGetLogicalDrives = windows.NewLazySystemDLL("kernel32.dll").NewProc("GetLogicalDrives")
	procGetDriveType     = windows.NewLazySystemDLL("kernel32.dll").NewProc("GetDriveTypeW")
)

func fileExists(path string) bool {
	info, err := os.Stat(path)
	return err == nil && !info.IsDir()
}

func dirExists(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}

// 管理器写 enabled.ini 时用 UTF-16 LE（带 BOM），不能直接按字节当 UTF-8 读。
func readTextFile(path string) (string, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	if len(raw) >= 2 && raw[0] == 0xFF && raw[1] == 0xFE {
		units := make([]uint16, 0, (len(raw)-2)/2)
		for i := 2; i+1 < len(raw); i += 2 {
			units = append(units, binary.LittleEndian.Uint16(raw[i:i+2]))
		}
		return string(utf16.Decode(units)), nil
	}
	if len(raw) >= 3 && raw[0] == 0xEF && raw[1] == 0xBB && raw[2] == 0xBF {
		return string(raw[3:]), nil
	}
	return string(raw), nil
}

func fixedDriveRoots() []string {
	mask, _, _ := procGetLogicalDrives.Call()
	var roots []string
	for i := 0; i < 26; i++ {
		if mask&(1<<uint(i)) == 0 {
			continue
		}
		root := string(rune('A'+i)) + `:\`
		ptr, err := windows.UTF16PtrFromString(root)
		if err != nil {
			continue
		}
		kind, _, _ := procGetDriveType.Call(uintptr(unsafe.Pointer(ptr)))
		// DRIVE_FIXED = 3。网络盘和光驱不扫，避免掉线时卡住启动。
		if kind == 3 {
			roots = append(roots, root)
		}
	}
	return roots
}

// bridgeLoaderRoot 是小玉插件自带的加载器目录：插件把整包放在
// %LOCALAPPDATA%\KogyokuBox\plugins\pets\live 下，游戏注入用的是 live\runtime。
func bridgeLoaderRoot() string {
	local := os.Getenv("LOCALAPPDATA")
	if local == "" {
		return ""
	}
	return filepath.Join(local, "KogyokuBox", "plugins", "pets", "live", "runtime")
}

// bridgeSnapshotFile 是插件桥写下的实时数据快照。新流程不再往
// state\home.inventory\<UID>\data.json 导出文件，采集结果直接落在这里。
func bridgeSnapshotFile() string {
	local := os.Getenv("LOCALAPPDATA")
	if local == "" {
		return ""
	}
	return filepath.Join(local, "KogyokuBox", "plugins", "pets", "snapshot.json")
}

func loaderRoots() []string {
	seen := map[string]bool{}
	var roots []string
	add := func(path string) {
		path = strings.TrimSpace(path)
		if path == "" {
			return
		}
		path = filepath.Clean(path)
		key := strings.ToLower(path)
		if seen[key] {
			return
		}
		seen[key] = true
		roots = append(roots, path)
	}
	if local := os.Getenv("LOCALAPPDATA"); local != "" {
		add(filepath.Join(local, "AzurLuaModLoader"))
		// 新版加载器随小玉插件整包安装在这里，旧的独立 AzurLua 目录已不再更新。
		add(bridgeLoaderRoot())
	}
	if roaming := os.Getenv("APPDATA"); roaming != "" {
		add(filepath.Join(roaming, "AzurLuaModLoader"))
	}
	for _, drive := range fixedDriveRoots() {
		for _, name := range []string{"AzurLuaModLoader", "AzurLua"} {
			add(filepath.Join(drive, name))
		}
	}
	return roots
}

func readModInfo(root string) modInfo {
	if strings.TrimSpace(root) == "" {
		return modInfo{}
	}
	info := modInfo{Root: filepath.Join(root, "mods", "home.inventory")}
	if !fileExists(filepath.Join(info.Root, "main.lua")) {
		return info
	}
	info.Exists = true

	if raw, err := readTextFile(filepath.Join(info.Root, "mod.ini")); err == nil {
		for _, line := range strings.Split(string(raw), "\n") {
			line = strings.TrimSpace(strings.TrimPrefix(line, "\ufeff"))
			if strings.HasPrefix(line, "version=") {
				info.Version = strings.TrimSpace(strings.TrimPrefix(line, "version="))
			}
			if strings.HasPrefix(line, "enabled=") {
				info.Enabled = strings.TrimSpace(strings.TrimPrefix(line, "enabled=")) == "true"
				info.Known = true
			}
		}
	}

	// 管理器的启用状态优先于 mod.ini 里的默认值。
	if raw, err := readTextFile(filepath.Join(root, "enabled.ini")); err == nil {
		inMods := false
		for _, line := range strings.Split(string(raw), "\n") {
			line = strings.TrimSpace(strings.TrimPrefix(line, "\ufeff"))
			if strings.HasPrefix(line, "[") {
				inMods = strings.EqualFold(line, "[mods]")
				continue
			}
			if inMods && strings.HasPrefix(line, "home.inventory=") {
				value := strings.TrimSpace(strings.TrimPrefix(line, "home.inventory="))
				info.Enabled = value == "1" || strings.EqualFold(value, "true")
				info.Known = true
			}
		}
	} else if raw, err := readTextFile(filepath.Join(root, "settings.json")); err == nil {
		var settings struct {
			Enabled map[string]bool `json:"Enabled"`
		}
		if json.Unmarshal([]byte(raw), &settings) == nil {
			if value, ok := settings.Enabled["home.inventory"]; ok {
				info.Enabled = value
				info.Known = true
			}
		}
	}
	return info
}

func readExportPointer(root string) exportPointer {
	// 手动选择的文件不一定位于 AzurLua 的 state\home.inventory 下；
	// inferLoaderRoot 可能返回空字符串，不能把空 root 当成当前工作目录去读。
	if strings.TrimSpace(root) == "" {
		return exportPointer{}
	}
	raw, err := readTextFile(filepath.Join(root, "state", "home.inventory", "source.json"))
	if err != nil {
		return exportPointer{}
	}
	var pointer exportPointer
	if json.Unmarshal([]byte(raw), &pointer) != nil {
		return exportPointer{}
	}
	return pointer
}

func exportFiles(root string) []string {
	base := filepath.Join(root, "state", "home.inventory")
	// mod 的真实导出在 <UID>/data.json；根目录的 data.json 只是旧版兼容副本。
	// 只要存在 UID 文件就优先用 UID，避免工具箱一直连到根目录那份。
	backups, _ := filepath.Glob(filepath.Join(base, "*", "data.json"))

	type dated struct {
		path     string
		modified int64
	}
	var found []dated
	for _, path := range backups {
		info, err := os.Stat(path)
		if err != nil || info.IsDir() || info.Size() == 0 {
			continue
		}
		found = append(found, dated{path: path, modified: info.ModTime().UnixMilli()})
	}
	if len(found) > 0 {
		sort.Slice(found, func(i, j int) bool { return found[i].modified > found[j].modified })
		result := make([]string, 0, len(found))
		for _, item := range found {
			result = append(result, item.path)
		}
		return result
	}

	legacy := filepath.Join(base, "data.json")
	if info, err := os.Stat(legacy); err == nil && !info.IsDir() && info.Size() > 0 {
		return []string{legacy}
	}
	return nil
}

func inspectExport(path string) (exportInfo, error) {
	info, err := os.Stat(path)
	if err != nil {
		return exportInfo{}, fmt.Errorf("无法访问文件: %w", err)
	}
	if info.IsDir() {
		return exportInfo{}, fmt.Errorf("路径是文件夹")
	}
	if info.Size() <= 0 {
		return exportInfo{}, fmt.Errorf("文件是空的")
	}
	if info.Size() > petFileLimit {
		return exportInfo{}, fmt.Errorf("文件超过 48 MB")
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return exportInfo{}, fmt.Errorf("读取文件失败: %w", err)
	}
	var wrapper struct {
		Format    string `json:"format"`
		Schema    int    `json:"schema"`
		Inventory *struct {
			PlayerUID  string          `json:"player_uid"`
			PlayerName string          `json:"player_name"`
			ItemCount  int             `json:"item_count"`
			Items      json.RawMessage `json:"items"`
		} `json:"inventory"`
		PetsExport *struct {
			TotalPets int `json:"total_pets"`
		} `json:"pets_export"`
		Items json.RawMessage `json:"items"`
	}
	if err := json.Unmarshal(raw, &wrapper); err != nil {
		return exportInfo{}, fmt.Errorf("不是有效的 JSON: %w", err)
	}
	if wrapper.Format == "" && wrapper.Inventory == nil && len(wrapper.Items) == 0 && wrapper.PetsExport == nil {
		return exportInfo{}, fmt.Errorf("不是工具箱导出的数据文件")
	}
	result := exportInfo{
		Path:         path,
		Modified:     info.ModTime().UnixMilli(),
		Size:         info.Size(),
		Format:       wrapper.Format,
		Schema:       wrapper.Schema,
		HasInventory: wrapper.Inventory != nil || len(wrapper.Items) > 0,
		HasPets:      wrapper.PetsExport != nil,
	}
	if wrapper.Inventory != nil {
		result.PlayerUID = wrapper.Inventory.PlayerUID
		result.PlayerName = wrapper.Inventory.PlayerName
		result.ItemCount = wrapper.Inventory.ItemCount
		if result.ItemCount == 0 && len(wrapper.Inventory.Items) > 0 {
			var items []json.RawMessage
			if json.Unmarshal(wrapper.Inventory.Items, &items) == nil {
				result.ItemCount = len(items)
			}
		}
	}
	if wrapper.PetsExport != nil {
		result.PetCount = wrapper.PetsExport.TotalPets
	}
	return result, nil
}

func inferLoaderRoot(path string) string {
	lower := strings.ToLower(path)
	marker := `\state\home.inventory\`
	if index := strings.Index(lower, marker); index > 0 {
		return path[:index]
	}
	return ""
}

// isRootExport 判断路径是不是 state\home.inventory\data.json 这份旧版兼容副本；
// UID 导出的父目录是 UID，不会命中。
func isRootExport(path string) bool {
	return strings.EqualFold(filepath.Base(filepath.Dir(path)), "home.inventory")
}

func statusFromExport(info exportInfo, root string, mod modInfo, pointer exportPointer) DataSourceStatus {
	status := DataSourceStatus{
		State:        dataSourceReady,
		Path:         info.Path,
		LoaderRoot:   root,
		ModRoot:      mod.Root,
		ModVersion:   mod.Version,
		PlayerName:   info.PlayerName,
		ExportedAt:   info.Modified / 1000,
		Modified:     info.Modified,
		Size:         info.Size,
		ItemCount:    info.ItemCount,
		PetCount:     info.PetCount,
		HasInventory: info.HasInventory,
		HasPets:      info.HasPets,
	}
	if pointer.PlayerName != "" {
		status.PlayerName = pointer.PlayerName
	}
	if pointer.ExportedAt > 0 {
		status.ExportedAt = pointer.ExportedAt
	}
	if pointer.ItemCount > 0 {
		status.ItemCount = pointer.ItemCount
	}
	if pointer.PetCount > 0 {
		status.PetCount = pointer.PetCount
	}
	if status.ModVersion == "" {
		status.ModVersion = pointer.ModVersion
	}
	status.ExportedText = formatExportTime(status.ExportedAt)
	if mod.Exists && mod.Known && !mod.Enabled {
		status.State = dataSourceModDisabled
	}
	switch status.State {
	case dataSourceModDisabled:
		status.Message = "home.inventory 已安装但未启用；当前显示上次导出的数据。"
	case dataSourceReady:
		status.Message = "已自动连接游戏数据。"
	}
	return status
}

func formatExportTime(seconds int64) string {
	if seconds <= 0 {
		return ""
	}
	return time.Unix(seconds, 0).Local().Format("2006-01-02 15:04")
}

func emptyStatus(state, message string) DataSourceStatus {
	return DataSourceStatus{State: state, Message: message}
}

func ProbeDataSource(apply bool) (DataSourceStatus, error) {
	savedPath, _ := ReadPetConfig()
	// 插件桥的快照优先：新版采集不走 state\home.inventory 导出文件了。
	if path := bridgeSnapshotFile(); path != "" {
		if info, err := inspectExport(path); err == nil {
			root := bridgeLoaderRoot()
			status := statusFromExport(info, root, readModInfo(root), readExportPointer(root))
			status.Message = "已连接小玉插件的实时数据。"
			if apply {
				persistDataSourcePath(path)
			}
			return status, nil
		}
	}
	status, hasFile := probeRoots(loaderRoots(), savedPath)
	if hasFile && apply {
		persistDataSourcePath(status.Path)
	}
	return status, nil
}

// probeRoots 只做扫描和判定，不写设置；roots 可注入，便于覆盖四种状态。
func probeRoots(roots []string, savedPath string) (DataSourceStatus, bool) {
	var best *loaderCandidate
	sawLoader, sawMod := false, false
	modRoots := make([]string, 0, len(roots))

	for _, root := range roots {
		if !dirExists(root) {
			continue
		}
		sawLoader = true
		modRoots = append(modRoots, root)
		mod := readModInfo(root)
		if mod.Exists {
			sawMod = true
		}
		for _, path := range exportFiles(root) {
			info, err := inspectExport(path)
			if err != nil {
				// mod 正在写文件时可能读到半截 JSON；稍等再试一次，避免误报“没有导出”。
				time.Sleep(80 * time.Millisecond)
				info, err = inspectExport(path)
			}
			if err != nil {
				continue
			}
			candidate := loaderCandidate{Root: root, Mod: mod, Export: info, Pointer: readExportPointer(root)}
			if best == nil || candidate.Export.Modified > best.Export.Modified {
				copied := candidate
				best = &copied
			}
			break
		}
	}

	// 玩家上次手动选的文件优先，但只有在它仍然有效时才用。
	// 旧版设置里可能记的是根目录兼容副本；这种路径让扫描重新选 UID 文件。
	if savedPath != "" && !isRootExport(savedPath) {
		if info, err := inspectExport(savedPath); err == nil {
			root := inferLoaderRoot(savedPath)
			mod := readModInfo(root)
			return statusFromExport(info, root, mod, readExportPointer(root)), true
		}
	}
	if best != nil {
		return statusFromExport(best.Export, best.Root, best.Mod, best.Pointer), true
	}

	switch {
	case !sawLoader:
		return emptyStatus(dataSourceNoLoader, "未检测到 AzurLua。可以离线使用图鉴、加工和收益估算。"), false
	case !sawMod:
		status := emptyStatus(dataSourceNoMod, "已检测到 AzurLua，但还没安装 home.inventory 数据导出 mod。")
		if len(modRoots) > 0 {
			status.LoaderRoot = modRoots[0]
		}
		return status, false
	default:
		for _, root := range modRoots {
			mod := readModInfo(root)
			if mod.Exists && mod.Known && !mod.Enabled {
				status := emptyStatus(dataSourceModDisabled, "home.inventory 已安装但未启用。启用后进入游戏大世界即可导出。")
				status.LoaderRoot = root
				status.ModRoot = mod.Root
				status.ModVersion = mod.Version
				return status, false
			}
		}
		status := emptyStatus(dataSourceNoExport, "mod 已安装，还没有导出文件。进入游戏大世界后会生成。")
		for _, root := range modRoots {
			if mod := readModInfo(root); mod.Exists {
				status.LoaderRoot = root
				status.ModRoot = mod.Root
				status.ModVersion = mod.Version
				break
			}
		}
		return status, false
	}
}

func persistDataSourcePath(path string) {
	if path == "" {
		return
	}
	if cfg, err := (config.SettingsService{}).Load(); err == nil && cfg.InventoryJSON != path {
		cfg.InventoryJSON = path
		_ = (config.SettingsService{}).Save(cfg)
	}
	_ = WritePetConfig(path)
}

// Probe 是设置页「重新检测」和启动时共用的入口：会重新扫描，并把可用路径写回设置。
func (DataSourceService) Probe() (DataSourceStatus, error) {
	return ProbeDataSource(true)
}

// OpenModFolder 打开检测到的 home.inventory 目录；没装 mod 时退到 mods 目录。
func (DataSourceService) OpenModFolder() error {
	status, _ := ProbeDataSource(false)
	target := status.ModRoot
	if target == "" && status.LoaderRoot != "" {
		target = filepath.Join(status.LoaderRoot, "mods")
	}
	if target == "" {
		return fmt.Errorf("还没检测到 AzurLua 目录")
	}
	if !dirExists(target) && status.LoaderRoot != "" && dirExists(status.LoaderRoot) {
		target = status.LoaderRoot
	}
	if !dirExists(target) {
		return fmt.Errorf("目录不存在：%s", target)
	}
	return exec.Command("explorer.exe", target).Start()
}
