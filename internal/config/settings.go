package config

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	stdurl "net/url"
)

// RareKiboBaseline 记录某个角色在指定周一/周四刷新轮次中的图鉴累计获取基线，
// 用于在玩家曾经漏抓（obtainCount < 总轮数）时，仍能通过增量判断本轮是否已抓。
type RareKiboBaseline struct {
	CycleID        int `json:"cycleId"`
	BaselineObtain int `json:"baselineObtain"`
	LastObtain     int `json:"lastObtain"`
}

// UserSettings 原样沿用星原计算器的配置结构，字段名不改，
// 这样迁移过来的 settings.json 不用转换就能读。
type UserSettings struct {
	NormalPlots         int                `json:"normalPlots"`
	FertilePlots        int                `json:"fertilePlots"`
	PlotsSet            bool               `json:"plotsSet,omitempty"`
	FarmSpeedPct        float64            `json:"farmSpeedPct"`
	PlantPioneerPct     float64            `json:"plantPioneerPct"`
	WaterPioneerPct     float64            `json:"waterPioneerPct"`
	WaterSpeedPct       float64            `json:"waterSpeedPct"`
	SeedSavePct         float64            `json:"seedSavePct"`
	SeedPreferHighStar  bool               `json:"seedPreferHighStar,omitempty"`
	TechTool1           bool               `json:"techTool1"`
	TechTool2           bool               `json:"techTool2"`
	TechSoilLevel       int                `json:"techSoilLevel"`
	TechCookMaster      bool               `json:"techCookMaster"`
	TechCookTool1       bool               `json:"techCookTool1"`
	TechCookTool2       bool               `json:"techCookTool2"`
	HomeLevel           int                `json:"homeLevel"`
	CraftSpeedPct       float64            `json:"craftSpeedPct"`
	CraftTimeReductPct  float64            `json:"craftTimeReductPct"`
	MarketBoosts        map[string]float64 `json:"marketBoosts"`
	MarketDate          string             `json:"marketDate,omitempty"`
	MarketSource        string             `json:"marketSource,omitempty"`
	TodayMarketTags     []string           `json:"todayMarketTags,omitempty"`
	TomorrowTags        []string           `json:"tomorrowMarketTags,omitempty"`
	Favorites           []string           `json:"favorites"`
	Inventory           map[string]int     `json:"inventory"`
	RecRarities         []string           `json:"recRarities"`
	RecRaritiesSet      bool               `json:"recRaritiesSet,omitempty"`
	RecBoostedOnly      bool               `json:"recBoostedOnly,omitempty"`
	PlanHours           int                `json:"planHours,omitempty"`
	RecUseStock         *bool              `json:"recUseStock,omitempty"`
	RecIncludeDailyShop *bool              `json:"recIncludeDailyShop,omitempty"`
	RecLimitAux         *bool              `json:"recLimitAux,omitempty"`
	InventoryJSON       string                      `json:"inventoryJsonPath,omitempty"`
	RareKiboBaselines   map[string]RareKiboBaseline `json:"rareKiboBaselines,omitempty"`

	// 原生版的界面偏好。main 把这几个放在 localStorage；纯 Go 窗口没有
	// 页面存储，就跟设置一起落在 settings.json，字段空缺时按默认值处理。
	Theme            string `json:"theme,omitempty"`
	PetArtStyle      string `json:"petArtStyle,omitempty"`
	IconVariant      string `json:"iconVariant,omitempty"`
	IconPixel        bool   `json:"iconPixel,omitempty"`
	LastPage         string          `json:"lastPage,omitempty"`
	SidebarCollapsed bool            `json:"sidebarCollapsed,omitempty"`
	CraftView        string          `json:"craftView,omitempty"`
	StorageView      string          `json:"storageView,omitempty"`
	StorageSort      string          `json:"storageSort,omitempty"`
	HeroPortraitAlt  map[string]bool `json:"heroPortraitAlt,omitempty"`
	PetPluginPackage string `json:"petPluginPackage,omitempty"`
	PetPluginEnabled bool   `json:"petPluginEnabled,omitempty"`
	// PetPluginAutoSync 控制是否按固定间隔在后台静默拉取采集桥快照。
	PetPluginAutoSync bool `json:"petPluginAutoSync,omitempty"`
	// PetPluginSyncInterval 为后台自动同步间隔（秒），0 或非法值回落到 180 秒（3 分钟）。
	PetPluginSyncInterval int `json:"petPluginSyncInterval,omitempty"`
	// PetPluginLastRead 记录上次插件采集成功的时间，用来在设置页展示真实状态；
	// 插件是短进程，没有长连接可探活，所以只记"上次成功"而不是"当前可用"。
	PetPluginLastRead string `json:"petPluginLastRead,omitempty"`
	// 游戏侧安装需要知道游戏主程序所在目录；只记录游戏目录，启动器不参与安装。
	// PetPluginGameDir 镜像当前激活区服（PetPluginGameRegion）的目录，保持向后兼容；
	// PetPluginGameDirs 按区服（cn / tw / jp）分类记录已探寻或手动指定的目录。
	PetPluginGameDir       string            `json:"petPluginGameDir,omitempty"`
	PetPluginGameDirs      map[string]string `json:"petPluginGameDirs,omitempty"`
	PetPluginGameRegion    string            `json:"petPluginGameRegion,omitempty"`
	PetPluginGameInstalled bool              `json:"petPluginGameInstalled,omitempty"`
	// 写入游戏目录时用的目录单独记一份，即使之后改了设置也能按原路径移除。
	PetPluginGameDirInstalled string `json:"petPluginGameDirInstalled,omitempty"`

	// 游戏 HUD：开关、显示内容、显隐热键与用户拖拽后的位置。默认贴在游戏所在屏幕顶部正中，
	// 首次没有开关字段时默认开启；拖拽移动后会记住坐标。
	// HUDMode 为空或 radar 时显示雷达，messages 显示其他模组的消息，auto 在雷达空闲时显示消息。
	HUDEnabled *bool  `json:"hudEnabled,omitempty"`
	HUDMode    string `json:"hudMode,omitempty"`
	HUDHotkey  string `json:"hudHotkey,omitempty"`
	HUDX       *int   `json:"hudX,omitempty"`
	HUDY       *int   `json:"hudY,omitempty"`

	// 桌面小组件默认关闭且不置顶，坐标为空时由窗口按主屏工作区定位。
	DesktopWidgetEnabled        bool     `json:"desktopWidgetEnabled,omitempty"`
	DesktopWidgetPinTop         bool     `json:"desktopWidgetPinTop,omitempty"`
	DesktopWidgetOpacity        int      `json:"desktopWidgetOpacity,omitempty"`
	DesktopWidgetX              *int     `json:"desktopWidgetX,omitempty"`
	DesktopWidgetY              *int     `json:"desktopWidgetY,omitempty"`
	DesktopWidgetShowDroplet    *bool    `json:"desktopWidgetShowDroplet,omitempty"`
	DesktopWidgetShowWeekly     *bool    `json:"desktopWidgetShowWeekly,omitempty"`
	DesktopWidgetWeeklyItems    []string `json:"desktopWidgetWeeklyItems,omitempty"`
	DesktopWidgetShowCurrencies *bool    `json:"desktopWidgetShowCurrencies,omitempty"`
	DesktopWidgetCurrencyItems  []string `json:"desktopWidgetCurrencyItems,omitempty"`
	// CloseToTrayOnClose 控制点击主窗口关闭按钮时是否隐藏到系统托盘。
	// 默认值为 false，保持旧版本直接退出软件的行为。
	CloseToTrayOnClose bool `json:"closeToTrayOnClose,omitempty"`

	// 窗口内快捷键（为空时回落默认：聚焦搜索 Ctrl+K、刷新数据 Ctrl+R）。
	ShortcutSearch  string `json:"shortcutSearch,omitempty"`
	ShortcutRefresh string `json:"shortcutRefresh,omitempty"`

	// GitHub 下载加速：auto（自动内置镜像+回退）/ direct（仅直连）/ custom（自定义镜像）。
	GitHubMirrorMode   string `json:"githubMirrorMode,omitempty"`
	GitHubMirrorCustom string `json:"githubMirrorCustom,omitempty"`

	// DataSyncNoticeShown 记录是否已弹出过"数据与同步已转移至自有插件"的提示弹窗。
	DataSyncNoticeShown bool `json:"dataSyncNoticeShown,omitempty"`

	// 家园配置卡片自定义排序（按工种 LaborID / 牧场分组 Name 保存）。
	GuideLaborOrder []int    `json:"guideLaborOrder,omitempty"`
	GuideRanchOrder []string `json:"guideRanchOrder,omitempty"`

	// 云同步（推送加密快照给 iOS 端等副设备，配置仅保存在本机 settings.json）
	CloudSyncEnabled    bool   `json:"cloudSyncEnabled,omitempty"`
	CloudSyncPassphrase string `json:"cloudSyncPassphrase,omitempty"`
	// CloudSyncEndpoint 为空时默认使用内置官方节点；仅用户在「高级设置」中填写时覆盖。
	CloudSyncEndpoint string `json:"cloudSyncEndpoint,omitempty"`

	// 动态壁纸配置（路线 1：单 exe + 按需下载引擎 DLL 与壁纸包）。
	WallpaperEnabled           bool     `json:"wallpaperEnabled,omitempty"`
	WallpaperDir               string   `json:"wallpaperDir,omitempty"`
	WallpaperSelectedID        string   `json:"wallpaperSelectedId,omitempty"`
	WallpaperMonitorID         string   `json:"wallpaperMonitorId,omitempty"`
	WallpaperTargetFPS         int      `json:"wallpaperTargetFps,omitempty"`
	WallpaperPauseOnFullscreen *bool    `json:"wallpaperPauseOnFullscreen,omitempty"`
	WallpaperFavorites         []string `json:"wallpaperFavorites,omitempty"`
}

type SettingsService struct{}

// ConfigRoot 是小玉工具箱自己的数据目录。
// 首个版本还没发，目录名先按产品走；读取时依次回退到计算器和更早的目录，
// 让老用户的田数、科技、库存导入路径不用重填。
func ConfigRoot() string {
	local := os.Getenv("LOCALAPPDATA")
	if local == "" {
		return ""
	}
	return filepath.Join(local, "KogyokuBox")
}

func settingsPath() (string, error) {
	root := ConfigRoot()
	if root == "" {
		return "", fmt.Errorf("无法定位本机数据目录")
	}
	return filepath.Join(root, "settings.json"), nil
}

func legacySettingsPaths() []string {
	local := os.Getenv("LOCALAPPDATA")
	if local == "" {
		return nil
	}
	return []string{
		filepath.Join(local, "AzurCalc", "settings.json"), filepath.Join(local, "HomesteadCalc", "settings.json"),
	}
}

func (SettingsService) Load() (UserSettings, error) {
	defaults := UserSettings{
		NormalPlots:   12,
		FertilePlots:  0,
		FarmSpeedPct:  0,
		CraftSpeedPct: 0,
		MarketBoosts:  map[string]float64{},
		Favorites:     []string{},
		Inventory:     map[string]int{},
	}
	path, err := settingsPath()
	if err != nil {
		return defaults, nil
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		for _, legacy := range legacySettingsPaths() {
			raw, err = os.ReadFile(legacy)
			if err == nil {
				break
			}
		}
		if err != nil {
			return defaults, nil
		}
	}
	var loaded UserSettings
	if err := json.Unmarshal(raw, &loaded); err != nil {
		return defaults, nil
	}
	if loaded.NormalPlots < 0 {
		loaded.NormalPlots = 0
	}
	if loaded.FertilePlots < 0 {
		loaded.FertilePlots = 0
	}
	if !loaded.PlotsSet && loaded.NormalPlots == 0 && loaded.FertilePlots == 0 {
		loaded.NormalPlots = defaults.NormalPlots
	}
	if loaded.MarketBoosts == nil {
		loaded.MarketBoosts = map[string]float64{}
	}
	if loaded.Favorites == nil {
		loaded.Favorites = []string{}
	}
	if loaded.Inventory == nil {
		loaded.Inventory = map[string]int{}
	}
	loaded.normalizeDesktopWidget()
	return loaded, nil
}

func (SettingsService) Save(cfg UserSettings) error {
	path, err := settingsPath()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return err
	}
	cfg.normalizeDesktopWidget()
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, 0600)
}

func (SettingsService) OpenExternal(url string) error {
	parsed, err := stdurl.Parse(url)
	if err != nil {
		return err
	}
	if parsed.Scheme != "https" {
		return fmt.Errorf("仅允许打开 https 资料链接")
	}
	host := strings.ToLower(parsed.Hostname())
	allowed := false
	for _, domain := range externalSourceDomains {
		if host == domain || strings.HasSuffix(host, "."+domain) {
			allowed = true
			break
		}
	}
	if !allowed {
		return fmt.Errorf("不在可打开的资料站点里：%s", host)
	}
	return exec.Command("rundll32", "url.dll,FileProtocolHandler", url).Start()
}

// externalSourceDomains 是图鉴里资料链接的来源域名，只允许这些站点被打开。
var externalSourceDomains = []string{
	"promilia.wiki",
	"game8.jp",
	"taptap.cn",
	"biligame.com",
	"github.com",
}

// AppDataFile 指向小玉工具箱自己的数据文件。
func AppDataFile(name string) (string, error) {
	root := ConfigRoot()
	if root == "" {
		return "", fmt.Errorf("无法找到本机数据目录")
	}
	return filepath.Join(root, name), nil
}

// ReadAppData 先读新目录，再依次回退到 KiboBox / KiboSelector 的同名文件，
// 让改名前的宠物来源、窗口位置和筛选布局原样接过来。
func ReadAppData(name string) ([]byte, error) {
	path, err := AppDataFile(name)
	if err != nil {
		return nil, err
	}
	raw, err := os.ReadFile(path)
	if err == nil {
		return raw, nil
	}
	local := os.Getenv("LOCALAPPDATA")
	if local == "" {
		return nil, err
	}
	for _, dir := range []string{"KiboBox", "KiboSelector"} {
		legacy, legacyErr := os.ReadFile(filepath.Join(local, dir, name))
		if legacyErr == nil {
			return legacy, nil
		}
	}
	return nil, err
}
