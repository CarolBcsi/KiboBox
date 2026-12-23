package app

import (
	"io"
	"os/exec"
	"sync/atomic"
	"time"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

type nativePage int

const (
	nativePagePets nativePage = iota
	nativePageHeroes
	nativePageCatalog
	nativePageHome
	nativePageCraft
	nativePageStorage
	nativePageGacha
	nativePagePlugins
	nativePageWallpaper
)

// 一级页切换照 main 的 WAAPI 参数：新页 360ms 从导航方向整幅盖入，
// 旧页只留 90ms 淡出，位移是 10vw，缓动 innerEase。
// 一级页切页（1:1 参照 Cloudy 切换歌单的 pageMotion）：
// 旧页立即卸载（ExitDuration: -1），避免同时渲染两整页几百张卡片掉帧或重影；
// 新页轻盈向上浮起 10px 并顺滑淡入（300ms），左→右与右→左完全一致且满帧流畅。
var pageSwapMotion = &ui.Transition{
	Animation:    ui.Animation{Duration: 300 * time.Millisecond, Ease: ui.CubicBezier(.22, 1, .36, 1)},
	Pose:         true,
	Opacity:      true,
	ExitDuration: -1,
}

// 二级面板照 main 的 inner-page：新面板 360ms 盖入，旧面板留 240ms
// 反向滑出淡出，方向和一级页一致。
var innerSwapMotion = &ui.Transition{
	Animation:    ui.Animation{Duration: 360 * time.Millisecond, Ease: ui.CubicBezier(.22, .61, .36, 1)},
	Pose:         true,
	Opacity:      true,
	Shadow:       true,
	ExitDuration: 240 * time.Millisecond,
	ExitEase:     ui.CubicBezier(.22, .61, .36, 1),
}

// innerSwap 是二级 tab 的面板转场壳：tab 自己只改信号，不重建整页。
func (a *nativeApp) innerSwap(key *ui.Signal[int], grow bool, gap float32, render func(int)) {
	host := []s.Attr{s.Width(s.Fill), s.Overflow(s.Clip)}
	if grow {
		host = append(host, s.Grow(1), s.MinHeight(0))
	}
	first := true
	ui.Box().Style(host...).ChildExit(s.Dynamic(func() s.Attr {
		dir := a.innerDirection
		if dir == 0 {
			return s.Of()
		}
		return s.Of(s.TranslatePercent(float32(-dir)*10, 0), s.Opacity(0), s.ZIndex(3))
	})).Children(func() {
		ui.DynamicOn(key.Get, func(value int) {
			dir := a.innerDirection
			// 首次建壳（含切页后重建、筛选项重建）不再补一次入场；
			// 只有 tab 真的换了才滑入。
			if first {
				dir = 0
				first = false
			}
			attrs := []s.Attr{s.Width(s.Fill), ui.Animate(innerSwapMotion), s.Overflow(s.Clip)}
			if grow {
				attrs = append(attrs, s.Height(s.Fill))
			}
			if gap > 0 {
				attrs = append(attrs, s.Gap(gap))
			}
			if dir != 0 {
				attrs = append(attrs, s.Enter(
					s.TranslatePercent(float32(dir)*10, 0),
					s.Shadow(s.BoxShadow{X: float32(dir) * 18, Y: 0, Blur: 32, Color: s.RGBA(0, 0, 0, 0.12)}),
				))
			}
			attrs = append(attrs, s.Exit(
				s.TranslatePercent(float32(-dir)*10, 0),
				s.Opacity(0),
			))
			ui.Column().Style(attrs...).Children(func() {
				render(value)
			})
		})
	})
}


type nativeStorageState struct {
	query         string
	group         string
	groupSig      *ui.Signal[string]
	mode          int
	sortMode      int
	selected      string
	revealName    string
	detailOpen    *ui.Signal[bool]
	detailNameSig *ui.Signal[string]
	groupDrag     *ui.Signal[ui.Point]
}

type nativeCraftState struct {
	query        string
	facility        string
	facilitySig     *ui.Signal[string]
	facilityDrag    *ui.Signal[ui.Point]
	facilityPillKey string
	tab          string
	tabSig       *ui.Signal[string]
	tier         string
	tierOpen     bool
	mode         int
	selected     string
	revealID     string
	// forgeItemID 是锻造副本详情里点开的装备；为空时详情展示副本本身（可能掉落、消耗材料）。
	forgeItemID      string
	forgeMatPick     map[string]int
	forgeDetailSlide *ui.Animated
	forgeDetailDir   int
	detailOpen       *ui.Signal[bool]
}

// nativeCatalogFacet 是「配置筛选」里的一行：显示哪个 facet、是否展示。
type nativeCatalogFacet struct {
	Name    string `json:"name"`
	Visible bool   `json:"visible"`
}

type nativeCatalogState struct {
	subview int

	// 筛选
	selection      map[string]map[string]bool
	allOf          map[string]bool
	layout         []nativeCatalogFacet
	showMore       bool
	query          string
	queryField     string
	queryFieldOpen bool

	// 范围与排序
	scope      string
	strength   string
	sortKey    string
	sortScope  string
	descending bool
	view       int

	// 筛选弹窗草稿
	filterOpen     *ui.Signal[bool]
	filterGrow     dialogGrowAnchor
	filterName     string
	filterDraft    map[string]bool
	filterDraftAll bool
	filterQuery    string

	// 配置筛选弹窗草稿
	configOpen   *ui.Signal[bool]
	configAnchor ui.Element
	configGrow   dialogGrowAnchor
	configDraft  []nativeCatalogFacet

	selected   string
	detailOpen *ui.Signal[bool]

	// 捕捉点位：分组展开状态与大地图弹窗
	captureExpanded map[string]bool
	mapOpen         *ui.Signal[bool]
	mapPreview      *captureCrop
	mapTitle        string
	mapMeta         string

	// 家园配置
	guideTab           int
	guideTarget        map[int]int
	guideKindlingMode  string // 燃火卡片排序：refund=返料优先（默认），efficiency=按总效率
	guideOpen          map[string]bool
	guideDragLabor     int
	guideDragOverLabor int
	guideDragRanch     string
	guideDragOverRanch string
}

type nativePetsState struct {
	tab                int
	query              string
	queryField         string
	selected           string
	selectedByHouse    map[string]string
	revealGUID         string
	sort               string
	box                string
	boxReady           bool
	release            map[string]bool
	assignments        map[string]bool
	toolbarWidths      map[string]*petToolbarWidthAnim
	live               bool
	filterOpen         *ui.Signal[bool]
	filterAnchor       ui.Element
	filterGrow         dialogGrowAnchor
	housePickerOpen    *ui.Signal[bool]
	housePickerAnchor  ui.Element
	housePickerShiftX  float32
	housePickerShiftY  float32
	housePickerScale   float32
	toolbarPopoverOpen *ui.Signal[bool]
	toolbarPopoverSpec *petToolbarPopoverSpec
	detailOpen         bool
	filter             filterState
	filterDraft        filterState
	sections           map[string]bool
	collection         collectionView
}

// nativePetsOptionsState holds the release rules being edited in settings.
type nativePetsOptionsState struct {
	config       ReleaseConfig
	whitelist    []int
	exempt       map[string]bool
	resetExempt  bool
	speciesQuery string
	summaryOpen  bool
	gradeText    string
	laborText    string
	talentText   string
	speedText    string
}

type nativeHomeState struct {
	tab                   int
	query                 string
	foodFilter            int
	tier                  string
	sortKey               string
	sortDesc              bool
	selected              string
	revealDishID          string
	crafts                float64
	deduct                bool
	normal                float64
	fertile               float64
	planHours             float64
	cropFilter            int
	cropQuery             string
	seedView              int    // 0 仓库视图 / 1 全部图鉴
	seedFilter            int    // 0 全部 / 1 可升星 / 2 只能种良田
	seedSort              int    // 0 默认 / 1 数量 / 2 星级 / 3 效率
	seedQuery             string // 仓库视图搜索词
	seedSelected          string // 当前选中的种子键（wh:<name> 或 bag:<name>）
	seedPreferHighStar    bool   // 是否优先播种高星种子
	seedViewSig           *ui.Signal[int]
	seedFilterSig         *ui.Signal[int]
	seedSortSig           *ui.Signal[int]
	seedQuerySig          *ui.Signal[string]
	seedSelSig            *ui.Signal[string]
	seedDetailTabSig       *ui.Signal[int]
	seedPreferHighStarSig  *ui.Signal[bool]
	seedLiveHeaderSig      *ui.Signal[int]
	seedLiveBagSig         *ui.Signal[int]
	seedLiveModalSig       *ui.Signal[int]
	seedLiveSlotSigs       [seedWarehouseSlots]*ui.Signal[int]
	seedLiveLastHeaderFP   string
	seedLiveLastBagFP      string
	seedLiveLastSlotFPs    [seedWarehouseSlots]string
	seedLiveFPsInitialized bool
	seedDetailOpen         *ui.Signal[bool]
	seedDetailGrow        dialogGrowAnchor
	seedForecastOpen       *ui.Signal[bool]
	seedForecastGrow       dialogGrowAnchor
	seedForecastSnap       *seedWarehouseForecast
	seedKeeperLiveOverride *seedKeeperRuntime
	seedKeeperCache        seedKeeperRuntime
	seedKeeperCachePath    string
	seedKeeperCacheSize    int64
	seedKeeperCacheMod     time.Time
	seedKeeperCacheValid   bool
	seedKeeperWatchStop    chan struct{}
	planUseStock          bool
	planShopSeeds         bool
	planAllowAux          bool
	planBoosted           bool
	planCacheKey          string
	planCache             *cookPlan
	marketMode            int
	marketMult            float64
	marketSyncing         bool
	marketCleared         bool
	multiplier            float64
	multiApplied          float64
	productionOpen        *ui.Signal[bool]
	productionAnchor      ui.Element
	productionGrow        dialogGrowAnchor
	prodLoaded            bool
	prodFarm              float64
	prodCraft             float64
	prodPlant             float64
	prodWater             float64
	prodWaterSpeed        float64
	prodSeedSave          float64
	prodSoil              int
	prodTool1             bool
	prodTool2             bool
	prodCookMaster        bool
	prodCook1             bool
	prodCook2             bool
	onlinePrices          map[string]int
	marketLabel           string
	prodSoilLabel         string
	noticeText            string
	booted                bool
}

// pluginSyncDomain 收拢插件同步桥、后台定时同步与快照元数据状态。
type pluginSyncDomain struct {
	petAutoSyncStop         chan struct{}
	petAutoSyncBusy         bool
	petAutoSyncInterval     time.Duration
	petAutoSyncLastFull     time.Time
	petAutoSyncLastAt       time.Time
	petAutoSyncLastMode     string
	petStartupSyncFired     bool
	petGameConnectStop      chan struct{}
	petGameConnectDigest    string
	petSyncedGamePID        int
	petPluginBusy           bool
	petPluginCheckingUpdate bool
	petPluginUpdateAvail    bool
	petPluginRefreshing     bool
	petPluginSnapshot       bool
	petPluginCachedAt       string
	petPluginSavedAt        time.Time
	petPluginLastReadSig    *ui.Signal[string]
	petBridgeSyncSig        *ui.Signal[bool]
	petPluginMessage        string
	petBridge               *exec.Cmd
	petBridgeInput          io.WriteCloser
	petBridgeDone           chan struct{}
	petBridgeReady          bool
	petBridgeExternal       bool
	cloudSyncTimer          *time.Timer
	cloudSyncBusy           bool
	cloudSyncPending        bool
	cloudSyncLastHash       string
	cloudSyncLastAt         time.Time
	cloudSyncLastSize       int
	cloudSyncErr            string
	cloudSyncURLSig         *ui.Signal[string]
	cloudSyncPassphraseSig  *ui.Signal[string]
	cloudSyncAdvancedOpen   bool
	cloudSyncUIDVisible     bool
	cloudSyncCachedUID      string
	cloudSyncUIDLoaded      bool
}

// topPopoverDomain 收拢顶栏体力与周常浮层的信号、锚点与自适应定时器状态。
type topPopoverDomain struct {
	staminaOpen         *ui.Signal[bool]
	staminaTick         *ui.Signal[int64]
	staminaTickerActive bool
	staminaWake         chan struct{}
	playerNameAnchor    ui.Element
	staminaAnchor       ui.Element
	staminaPanelX       float32
	staminaPanelY       float32
	staminaShiftX       float32
	staminaShiftY       float32
	staminaScale        float32
	weeklyOpen          *ui.Signal[bool]
	weeklyTab           *ui.Signal[string]
	weeklyPanelX        float32
	weeklyPanelY        float32
	weeklyShiftX        float32
	weeklyShiftY        float32
	weeklyScale         float32
}

// updateUIDomain 收拢应用版本检查与下载进度弹窗状态。
type updateUIDomain struct {
	updateOpen     *ui.Signal[bool]
	updateChecking bool
	updatePolling  atomic.Bool
	updateHint     string
	updateStatus   UpdateStatus
}

type nativeApp struct {
	build          buildInfo
	win            *mygo.Window
	rootCtx        *ui.Context
	themeOff       func()
	pinned         bool
	viewportHeight float32

	page                *ui.Signal[nativePage]
	pageDirection       int
	innerDirection      int
	petsHouseSlide      *ui.Animated
	pinTilt             *ui.Animated
	petDetailIn         *ui.Animated
	petDetailEnterX     float32
	petDetailEnterY     float32
	petDetailEnterAlpha float32
	panelIn             *ui.Animated
	petCardsIn          *ui.Animated
	animateLaunch       bool
	splashAt            time.Time
	splashDone          *ui.Signal[bool]
	imeWarmText         *ui.Signal[string]
	iconEggCount        int
	iconEggLastAt       time.Time
	toastText           string
	toastHint           string
	toastSeq            int
	toasts              []*activeToast
	toastHovered        map[int]bool
	popoverLayouts      map[string]*anchoredPopoverLayout
	toastTickerActive   bool
	toastRev            *ui.Signal[int]
	refreshStarted      time.Time
	refreshPhase        string  // "" | loading | success | error
	refreshT            float32 // 当前状态已持续秒数
	refreshFade         float32 // 指示器可见度 0..1
	refreshLoop         bool
	refreshBusy         bool
	refreshTick         *ui.Signal[int]
	pluginSyncDomain
	topPopoverDomain
	updateUIDomain
	pluginModsReady       bool
	builtinModsCollapsed  bool
	externalModsCollapsed bool
	pluginModExpanded     map[string]bool
	autoShopState         autoShopUIState
	pluginModsDigest      string
	pluginModsIniMod      time.Time
	pluginModsIniSize     int64
	pluginModsCache       []petModInfo
	pluginRuntime         petPluginRuntime
	pluginRuntimeDigest   string
	pluginRuntimeAt       time.Time
	pluginSwitchPos       map[string]*ui.Signal[float32]
	pluginSwitchLoops     map[string]*ui.FrameLoop
	pluginSwitchTargets   map[string]float32
	pluginSwitchLoopRev   map[string]int
	pluginReloadingMods   atomic.Bool
	pluginReloadingMod    map[string]bool
	pluginReloadCancel    map[string]*atomic.Bool
	pluginReloadDelay     time.Duration
	pluginModPending      map[string]pluginModIntent
	pluginHotkeySigs      map[string]*ui.Signal[ui.KeyShortcut]
	pluginConfigTextSigs    map[string]*ui.Signal[string]
	pluginConfigNumSigs     map[string]*ui.Signal[string]
	pluginConfigNumValSigs  map[string]*ui.Signal[string]
	pluginConfigNumEdit     map[string]bool
	pluginConfigNumEditSigs map[string]*ui.Signal[bool]
	pluginConfigAdvOpen      map[string]bool
	pluginActionFeedback     map[string]pluginActionFeedback
	pluginMultiSelectNotice  map[string]string
	pluginCaptureResultOpen  bool
	pluginCaptureHistory     bool
	pluginCaptureProcess     bool
	pluginChecklistQuery     map[string]string
	pluginChecklistCollapsed map[string]bool
	pluginSelectedModID      string
	pluginDetailSlide     *ui.Animated
	pluginListSeq         int
	hudMsgSeen            map[string]string
	hudMsgAt              map[string]uint64
	hudMsgSeq             uint64
	shortcutSearchSig     *ui.Signal[ui.KeyShortcut]
	shortcutRefreshSig    *ui.Signal[ui.KeyShortcut]
	shortcutRecording     bool
	mirrorCustomSig       *ui.Signal[string]
	pluginPollScheduled   bool
	pluginStatusSig       string
	hud                   *pluginHUD
	desktopWidget         *desktopWidgetWindow
	shuttingDown          bool
	quitting              bool
	tray                  *mygo.Tray
	petsHouseDirNow       int
	scrolls               map[string]*ui.ScrollState
	selectOpen            map[string]bool
	pluginSelectOpen      map[string]*ui.Signal[bool]
	pluginsRegionOpen     *ui.Signal[bool]
	pluginsRegionSpec     *pluginsRegionSelectSpec
	pluginsRegionAnimate  bool
	rev                   *ui.Signal[int]
	searchRefocus         string
	searchInputs          map[string]*ui.TextInputElement
	searchSelKey          string
	searchSelStart        int
	searchSelEnd          int
	settingsOpen          *ui.Signal[bool]
	settingsTab           string
	settingsOpenSeq       int
	settingsTabSeq        int
	settingsQuery         string
	settingsSpotlight     string
	settingsReleaseTab    string
	currentSwitchKey      string
	settingsError         string
	settingsAnchor        ui.Element
	settingsGrow          dialogGrowAnchor
	settingsShiftX        float32
	settingsShiftY        float32
	settingsScale         float32
	dataSyncNoticeOpen    *ui.Signal[bool]
	pal                   nativePalette
	assets                *thumbCache

	settings UserSettings

	inventory          *nativeInventory
	crafting           *nativeCrafting
	forging            *nativeForging
	forgePoolByCraftID map[string]*nativeForgePool
	forgeItemByID      map[string]*nativeForgeItem
	forgePoolByID      map[int]*nativeForgePool
	catalog            *nativeCatalog
	pets               *nativePetExport
	petSourcePath      string
	petSourceUpdated   string
	homestead          *nativeHomestead
	ratings            map[string]map[string]nativeRating
	teams              []nativeTeam
	evolutions         map[string][]nativeEvolutionStep
	capturePoints      map[string]nativeCaptureGroups
	mapLandmarks       map[string]nativeMapLandmarkSet
	captureCache       map[string]*ui.Bitmap
	guides             *nativeHomesteadGuides
	outputRates        *nativeOutputRates
	inventoryErr       error
	craftingErr        error
	forgingErr         error
	catalogErr         error
	petsErr            error
	homesteadErr       error

	storageRows       []nativeStorageRow
	stock             map[string]float64
	craftByName       map[string]*nativeCraftItem
	craftMaterialUses map[string]int
	storageGroups     map[string]float64

	storage       nativeStorageState
	craft         nativeCraftState
	cookItems     map[string]*nativeHomesteadItem
	cookSeeds     map[string]*nativeSeed
	cookFoods     map[string]*nativeFood
	cookSeedItem  map[string]string
	cookStock     map[string]float64
	cookCache     *cookAnalysis
	numText       map[string]string
	numLast       map[string]float64
	plotsFromSave bool
	catalogState  nativeCatalogState
	petsState     nativePetsState
	petsOptions   nativePetsOptionsState
	starState     nativeStarState
	heroesState    nativeHeroesState
	gachaState     nativeGachaState
	wallpaperState nativeWallpaperState
	// dark 记录当前是否暗色主题，卡片这类按元素取色的组件要用。
	dark      bool
	homeState nativeHomeState

	releaseConfig   ReleaseConfig
	releaseVerdicts map[string]releaseVerdict

	// liveStop 是实时同步轮询的停止信号；nil 表示没在跑。
	liveStop       chan struct{}
	livePath       string
	liveSize       int64
	liveMod        time.Time
	livePulseStart time.Time
	liveDotAt      time.Time

	petAnimKey         string
	petAnimStart       time.Time
	petsPopoverAnimate string

	sidebarCollapsed    *ui.Signal[bool]
	sidebarWidthAnim    *ui.Animated
	sidebarToggleSeq    int
	sidebarAnimUntil    time.Time
	sidebarTooltipText  *ui.Signal[string]
	sidebarTooltipX     float32
	sidebarTooltipY     float32
	sidebarTooltipBelow bool
}

var (
	iconFolder   = ui.MustParseSVG([]byte(`<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><path d="M3 7.5A1.5 1.5 0 0 1 4.5 6h4l2 2.5h6.5A1.5 1.5 0 0 1 18.5 10v7.5A1.5 1.5 0 0 1 17 19H4.5A1.5 1.5 0 0 1 3 17.5z"/></svg>`))
	iconPin      = ui.MustParseSVG([]byte(`<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><path d="M12 17v5"/><path d="M9 10.76a2 2 0 0 1-1.11 1.79l-1.78.9A2 2 0 0 0 5 15.24V16a1 1 0 0 0 1 1h12a1 1 0 0 0 1-1v-.76a2 2 0 0 0-1.11-1.79l-1.78-.9A2 2 0 0 1 15 10.76V7a1 1 0 0 1 1-1 2 2 0 0 0 0-4H8a2 2 0 0 0 0 4 1 1 0 0 1 1 1z"/></svg>`))
	iconGear     = ui.MustParseSVG([]byte(`<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><path d="M12.22 2h-.44a2 2 0 0 0-2 2v.18a2 2 0 0 1-1 1.73l-.43.25a2 2 0 0 1-2 0l-.15-.08a2 2 0 0 0-2.73.73l-.22.38a2 2 0 0 0 .73 2.73l.15.1a2 2 0 0 1 1 1.72v.51a2 2 0 0 1-1 1.74l-.15.09a2 2 0 0 0-.73 2.73l.22.38a2 2 0 0 0 2.73.73l.15-.08a2 2 0 0 1 2 0l.43.25a2 2 0 0 1 1 1.73V20a2 2 0 0 0 2 2h.44a2 2 0 0 0 2-2v-.18a2 2 0 0 1 1-1.73l.43-.25a2 2 0 0 1 2 0l.15.08a2 2 0 0 0 2.73-.73l.22-.39a2 2 0 0 0-.73-2.73l-.15-.08a2 2 0 0 1-1-1.74v-.5a2 2 0 0 1 1-1.74l.15-.09a2 2 0 0 0 .73-2.73l-.22-.38a2 2 0 0 0-2.73-.73l-.15.08a2 2 0 0 1-2 0l-.43-.25a2 2 0 0 1-1-1.73V4a2 2 0 0 0-2-2z"/><circle cx="12" cy="12" r="3"/></svg>`))
	iconMinimize = ui.MustParseSVG([]byte(`<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round"><path d="M6 12h12"/></svg>`))
	iconMaximize = ui.MustParseSVG([]byte(`<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round"><rect x="6" y="6" width="12" height="12" rx="1.5"/></svg>`))
	iconRestore  = ui.MustParseSVG([]byte(`<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round"><rect x="5.5" y="8.5" width="10" height="10" rx="1.4"/><path d="M8.5 8.5V7a1.5 1.5 0 0 1 1.5-1.5h7A1.5 1.5 0 0 1 18.5 7v7a1.5 1.5 0 0 1-1.5 1.5h-1.5"/></svg>`))
	iconCheck    = ui.MustParseSVG([]byte(`<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="3.2" stroke-linecap="round" stroke-linejoin="round"><path d="M5 12.6l4.6 4.6L19 7"/></svg>`))
	iconCross    = ui.MustParseSVG([]byte(`<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="3.2" stroke-linecap="round"><path d="M6.5 6.5l11 11"/><path d="M17.5 6.5l-11 11"/></svg>`))
	iconRefresh  = ui.MustParseSVG([]byte(`<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><path d="M21 12a9 9 0 1 1-2.64-6.36"/><path d="M21 3v6h-6"/></svg>`))
	iconClose    = ui.MustParseSVG([]byte(`<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round"><path d="M6.5 6.5l11 11"/><path d="M17.5 6.5l-11 11"/></svg>`))
	iconLock     = ui.MustParseSVG([]byte(`<svg viewBox="0 0 16 16" xmlns="http://www.w3.org/2000/svg"><path fill="currentColor" d="M8 1C9.65685 1 11 2.34315 11 4V6C12.1046 6 13 6.89543 13 8V13C13 14.1046 12.1046 15 11 15H5C3.89543 15 3 14.1046 3 13V8C3 6.89543 3.89543 6 5 6V4C5 2.34315 6.34315 1 8 1ZM8 9.5C7.44772 9.5 7 9.94772 7 10.5C7 11.0523 7.44772 11.5 8 11.5C8.55228 11.5 9 11.0523 9 10.5C9 9.94772 8.55228 9.5 8 9.5ZM8 2C6.89543 2 6 2.89543 6 4V6H10V4C10 2.89543 9.10457 2 8 2Z"/></svg>`))
)

func newNativeApp(build buildInfo, pinned bool) *nativeApp {
	return &nativeApp{
		build:              build,
		pinned:             pinned,
		assets:             newThumbCache(128 << 20),
		page:               ui.NewSignal(nativePagePets),
		rev:                ui.NewSignal(0),
		settingsTab:        settingsPagePets,
		settingsOpen:       ui.NewSignal(false),
		splashDone:         ui.NewSignal(false),
		imeWarmText:        ui.NewSignal(""),
		selectOpen:         map[string]bool{},
		dataSyncNoticeOpen: ui.NewSignal(false),
		updateOpen:         ui.NewSignal(false),
		staminaOpen:        ui.NewSignal(false),
		staminaTick:        ui.NewSignal(int64(0)),
		weeklyOpen:         ui.NewSignal(false),
		weeklyTab:          ui.NewSignal("weekly"),
		toastRev:           ui.NewSignal(0),
		toastHovered:       map[int]bool{},
		refreshTick:        ui.NewSignal(0),
		petsState: nativePetsState{
			selectedByHouse:    map[string]string{},
			filter:             newFilterState(),
			sort:               "box",
			assignments:        map[string]bool{},
			release:            map[string]bool{},
			filterOpen:         ui.NewSignal(false),
			housePickerOpen:    ui.NewSignal(false),
			toolbarPopoverOpen: ui.NewSignal(false),
			detailOpen:         true,
			sections: map[string]bool{
				"skills":  true,
				"six":     false,
				"genes":   false,
				"talents": true,
				"labor":   true,
			},
		},
		homeState: nativeHomeState{
			productionOpen: ui.NewSignal(false),
		},
		catalogState: nativeCatalogState{
			filterOpen: ui.NewSignal(false),
			configOpen: ui.NewSignal(false),
			detailOpen: ui.NewSignal(false),
			mapOpen:    ui.NewSignal(false),
		},
		starState:      newNativeStarState(),
		wallpaperState: newNativeWallpaperState(),
		releaseConfig:  defaultReleaseConfig(),
		storage:        nativeStorageState{group: "all", groupSig: ui.NewSignal("all"), detailOpen: ui.NewSignal(false), groupDrag: ui.NewSignal(ui.Point{})},
		craft:          nativeCraftState{tier: "全部", facility: "all", facilitySig: ui.NewSignal("all"), facilityDrag: ui.NewSignal(ui.Point{}), detailOpen: ui.NewSignal(false)},
	}
}


func nativeTheme(p nativePalette, dark bool) *ui.Theme {
	var t *ui.Theme
	if dark {
		t = ui.DarkTheme()
	} else {
		t = ui.LightTheme()
	}
	t.Background = p.canvas
	t.Surface = p.paper
	t.SurfaceHover = p.hover
	t.SurfacePressed = p.hover
	t.Border = p.line
	t.Text = p.ink
	t.TextMuted = p.muted
	t.Accent = p.accent
	t.AccentHover = p.accent
	t.AccentPressed = p.accentFill
	t.AccentText = s.Hex("#ffffff")
	t.Selection = p.accentSoft
	t.Focus = p.accent
	t.Radius = 12
	t.Spacing = 4
	t.FontSize = 14
	// main 的样式表是 Inter, "Segoe UI", "Microsoft YaHei UI"：
	// 拉丁字母和数字走 Segoe UI，中文再回退到雅黑。MyGo 的字体列表支持逗号回退。
	t.Font = "Inter, Segoe UI, Microsoft YaHei UI, sans-serif"
	return t
}

func (a *nativeApp) view() {
	c := ui.Current()
	a.viewportHeight = c.Size().Get().Height
	// 1.0 的视图只运行一次：窗口尺寸变化时按新宽度重建，卡片列数和详情栏才会跟着走。
	ui.Watch(func() float32 { return c.Size().Get().Width }, func(w, prev float32) {
		if w != prev {
			a.invalidate()
		}
	})
	dark := c.Theme() != nil && c.Theme().Dark
	a.rootCtx = c
	a.applyCurrentTheme(dark)
	if a.themeOff == nil {
		a.themeOff = mygo.Theme.OnUpdated(func() {
			if a.win == nil {
				return
			}
			a.win.Update(func() {
				a.applyCurrentTheme(mygo.Theme.IsDark())
				a.refreshHUDTheme()
				a.invalidate()
			})
		})
	}
	// 小屋卡片切换的动画值挂在根视图上创建，避免随页面 Dynamic 重建被回收。
	if a.petsHouseSlide == nil {
		a.petsHouseSlide = ui.NewAnimated(1, ui.Animation{Duration: 190 * time.Millisecond, Ease: ui.CubicBezier(.22, 1, .36, 1)})
	}
	if a.petDetailIn == nil {
		a.petDetailIn = ui.NewAnimated(1, ui.Animation{Duration: 190 * time.Millisecond, Ease: ui.CubicBezier(.22, 1, .36, 1)})
		a.petDetailEnterAlpha = 1
	}
	if a.petCardsIn == nil {
		a.petCardsIn = ui.NewAnimated(1, ui.Animation{Duration: 190 * time.Millisecond, Ease: ui.CubicBezier(.22, 1, .36, 1)})
	}
	if a.panelIn == nil {
		a.panelIn = ui.NewAnimated(1, ui.Animation{Duration: 220 * time.Millisecond, Ease: ui.CubicBezier(.2, .8, .2, 1)})
	}
	if a.pinTilt == nil {
		tilt := float32(-45)
		if a.pinned {
			tilt = 0
		}
		a.pinTilt = ui.NewAnimated(tilt, ui.Animation{Duration: 150 * time.Millisecond, Ease: ui.CubicBezier(.22, .8, .24, 1)})
	}
	a.ensureSidebarAnim()

	// 全局快捷键：随设置动态绑定（默认 Ctrl+R 刷新、Ctrl+K 聚焦搜索、Esc 关闭浮层/详情）。
	ui.Dynamic(func() {
		_ = a.rev.Get()
		refKey := a.refreshShortcut()
		if refKey.Key != 0 {
			ui.Shortcut(refKey.Mods, refKey.Key, func() {
				if !a.shortcutRecording {
					a.refreshData()
				}
			})
		}
		searchKey := a.searchShortcut()
		if searchKey.Key != 0 {
			ui.Shortcut(searchKey.Mods, searchKey.Key, func() {
				if !a.shortcutRecording {
					a.focusActiveSearch()
				}
			})
		}
	})
	ui.Shortcut(0, ui.KeyEscape, func() {
		if !a.shortcutRecording {
			a.handleGlobalEscape()
		}
	})

	// 主壳采用「一体化通栏顶栏 + 左侧无缝导航轨 + 右侧内嵌圆角画布」结构；
	// 顶栏与侧栏共享 sidebar 外壳底色，页面层只按 page 重建以保留切页转场动画。
	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Overflow(s.Clip)).Draw(func(p *ui.Painter, r ui.Rect) {
		p.Fill(r, a.pal.sidebar, 0)
	}).Children(func() {
		ui.Dynamic(func() {
			_ = a.page.Get()
			_ = a.rev.Get()
			if a.sidebarCollapsed != nil {
				_ = a.sidebarCollapsed.Get()
			}
			a.topBar()
		})
		ui.Row().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0), s.Overflow(s.Clip)).Children(func() {
			a.sideBar()
			ui.Box().Style(
				s.Grow(1), s.MinWidth(0), s.Height(s.Fill),
				s.Padding(0, contentInsetGap, contentInsetGap, 0),
			).Children(func() {
				ui.Box().Style(
					s.Width(s.Fill), s.Height(s.Fill),
					s.Radius(radiusCard),
					s.BorderWidth(1),
					s.Overflow(s.Clip),
					s.Dynamic(func() s.Attr {
						_ = a.rev.Get()
						return s.Of(s.Background(a.pal.canvas), s.BorderColor(a.pal.lineSubtle))
					}),
				).Children(func() {
					ui.DynamicOn(func() int { return int(a.page.Get()) }, func(value int) {
						a.pageSurface(nativePage(value))
					})
				})
			})
		})
	})

	// 全部弹窗挂在 rev 重建之外：弹窗内切菜单、改开关或搜索只重建面板内容，
	// 不再销毁重挂 DialogBase 导致遮罩和面板重播入场动画。
	a.petFilterModal()
	a.petHousePickerModal()
	a.petToolbarPopoverHost()
	a.pluginsRegionSelectHost()
	a.catalogFilterModal()
	a.catalogConfigModal()
	a.productionDialog()
	a.mountedDialog(a.catalogState.detailOpen, a.catalogDetailDialog)
	a.mountedDialog(a.catalogState.mapOpen, a.catalogMapDialog)

	ui.Dynamic(func() {
		_ = a.rev.Get()
		a.updateModal()
		a.starDetailModal()
	})
	// 设置弹窗与原初之流弹窗放在 rev 重建之外：只更新弹窗内部内容，
	// 不再把 Dialog 面板整个换掉重播一次“从按钮长出”的动画。
	a.settingsModal()
	a.autoShopModal()
	a.staminaModal()
	a.weeklyModal()
	a.gachaDetailModal()
	a.seedDetailModal()
	a.seedForecastModal()
	if wallpaperFeatureEnabled {
		a.wallpaperPacksModal()
		a.wallpaperSettingsModal()
	}
	ui.Dynamic(func() {
		_ = a.rev.Get()
		a.dataSyncNoticeModal()
	})
	a.sidebarTooltipOverlay()
	a.toastOverlay()
	a.splashOverlay()
}

func (a *nativeApp) mountedDialog(open *ui.Signal[bool], render func(panel ui.Element)) {
	ui.DialogBase(open, func(backdrop, panel ui.Element) {
		a.styleGlassDialogBackdrop(backdrop)
		styleDialogPanelMotion(panel)
		panel.Style(s.Background(s.Transparent), s.Padding(0)).Children(func() {
			ui.Dynamic(func() {
				_ = a.rev.Get()
				inner := ui.Column()
				render(inner)
			})
		})
	})
}

// pageSurface 是一级页的转场壳。main 里目标在右侧时 direction=-1，
// 新页从左侧整幅盖入；目标在左侧时从右侧盖入，阴影也跟着方向翻转。
func (a *nativeApp) applyCurrentTheme(dark bool) {
	a.dark = dark
	a.pal = nativePaletteFor(dark)
	if a.rootCtx != nil {
		a.rootCtx.SetTheme(nativeTheme(a.pal, dark))
	}
	if a.desktopWidget != nil {
		a.invalidateDesktopWidget()
	}
}

func (a *nativeApp) pageSurface(page nativePage) {
	dir := a.pageDirection
	attrs := []s.Attr{
		s.Width(s.Fill),
		s.Height(s.Fill),
		s.Background(s.Transparent),
		s.Overflow(s.Clip),
		ui.Animate(pageSwapMotion),
	}
	// 首屏没有入场方向；第一次切页时退出方向由外层 ChildExit 按切页那一刻补上。
	// 首屏不做入场动画；切页时参照 Cloudy 切歌单轻盈上浮 10px 并淡入。
	if dir != 0 {
		attrs = append(attrs,
			s.Enter(
				s.Translate(0, 10),
				s.Opacity(0),
			),
		)
	}
	ui.Column().Style(attrs...).Children(func() {
		ui.Dynamic(func() {
			_ = a.rev.Get()
			ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(a.pal.canvas), s.Overflow(s.Clip)).Children(func() {
				switch page {
				case nativePagePets:
					a.petsPage()
				case nativePageCatalog:
					a.catalogPage()
				case nativePageHome:
					a.homePage()
				case nativePageCraft:
					a.craftPage()
				case nativePageStorage:
					a.storagePage()
				case nativePageHeroes:
					a.heroesPage()
				case nativePageGacha:
					a.gachaPage()
				case nativePagePlugins:
					a.pluginsPage()
				case nativePageWallpaper:
					if wallpaperFeatureEnabled {
						a.wallpaperPage()
					}
				}
			})
		})
	})
}

// scrollState 为长列表和详情卡保留一份跨重建的滚动位置。key 在页面内
// 稳定；详情类 key 带上当前对象 id，换对象时从顶部重新开始。
func (a *nativeApp) scrollState(key string) *ui.ScrollState {
	if a.scrolls == nil {
		a.scrolls = map[string]*ui.ScrollState{}
	}
	if st := a.scrolls[key]; st != nil {
		return st
	}
	st := ui.NewScrollState()
	a.scrolls[key] = st
	return st
}

func (a *nativeApp) bindSearchInput(key string, el *ui.TextInputElement) {
	if el == nil || key == "" {
		return
	}
	if a.searchInputs == nil {
		a.searchInputs = map[string]*ui.TextInputElement{}
	}
	a.searchInputs[key] = el
	if a.searchRefocus == key {
		el.AutoFocus()
		if a.searchSelKey == key {
			el.SetTextSelection(a.searchSelStart, a.searchSelEnd)
			a.searchSelKey = ""
		}
	}
}

// invalidate 让当前页整页重建：1.0 的视图只运行一次，筛选、排序这类
// 直接读结构体字段的旧代码要靠这次重建才能把结果画出来。
func (a *nativeApp) invalidate() {
	if !a.sidebarAnimUntil.IsZero() && time.Now().Before(a.sidebarAnimUntil) {
		a.sidebarToggleSeq++
	}
	a.searchRefocus = ""
	a.searchSelKey = ""
	a.rev.Update(func(v int) int { return v + 1 })
}

// invalidateSearch 只在搜索内容变化时重绘，并允许同一个搜索框在重建后拿回焦点与光标位置。
// 其他 invalidate 会清掉这个标记，所以点 chip、切页时焦点不会被搜索框抢回去。
func (a *nativeApp) invalidateSearch(key string) {
	a.searchRefocus = key
	a.searchSelKey = ""
	if el := a.searchInputs[key]; el != nil {
		a.searchSelStart, a.searchSelEnd = el.TextSelection()
		a.searchSelKey = key
	}
	a.rev.Update(func(v int) int { return v + 1 })
}

// activeSearchPlaceholder 返回当前上下文（设置弹窗或当前页）主搜索框的占位文案，供 Ctrl+K 聚焦。
func (a *nativeApp) activeSearchPlaceholder() string {
	if a.settingsOpen != nil && a.settingsOpen.Peek() {
		return "搜索设置"
	}
	switch a.page.Peek() {
	case nativePagePets:
		return petQueryPlaceholder(petQueryFieldValue(a.petsState.queryField))
	case nativePageCatalog:
		return catalogQueryPlaceholder(a.catalogState.queryField)
	case nativePageHome:
		switch a.homeState.tab {
		case 0:
			return "搜索料理名、原料或行情标签"
		case 2:
			return "搜索作物或种子"
		default:
			return ""
		}
	case nativePageCraft:
		return "搜索产物或材料"
	case nativePageStorage:
		return "搜索库存物品"
	}
	return ""
}

func defaultSearchShortcut() ui.KeyShortcut {
	return ui.KeyShortcut{Mods: ui.Cmd, Key: ui.KeyK}
}

func defaultRefreshShortcut() ui.KeyShortcut {
	return ui.KeyShortcut{Mods: ui.Cmd, Key: ui.KeyR}
}

func (a *nativeApp) searchShortcut() ui.KeyShortcut {
	if raw := a.settings.ShortcutSearch; raw != "" {
		if parsed, err := ui.ParseKeyShortcut(raw); err == nil && parsed.Key != 0 {
			return parsed
		}
	}
	return defaultSearchShortcut()
}

func (a *nativeApp) refreshShortcut() ui.KeyShortcut {
	if raw := a.settings.ShortcutRefresh; raw != "" {
		if parsed, err := ui.ParseKeyShortcut(raw); err == nil && parsed.Key != 0 {
			return parsed
		}
	}
	return defaultRefreshShortcut()
}

func (a *nativeApp) setSearchShortcut(ks ui.KeyShortcut) bool {
	acc := ks.Accelerator()
	if acc == "" || ks.Key == 0 {
		return false
	}
	a.settings.ShortcutSearch = acc
	_ = (SettingsService{}).Save(a.settings)
	if a.shortcutSearchSig != nil {
		a.shortcutSearchSig.Set(ks)
	}
	a.invalidate()
	return true
}

func (a *nativeApp) setRefreshShortcut(ks ui.KeyShortcut) bool {
	acc := ks.Accelerator()
	if acc == "" || ks.Key == 0 {
		return false
	}
	a.settings.ShortcutRefresh = acc
	_ = (SettingsService{}).Save(a.settings)
	if a.shortcutRefreshSig != nil {
		a.shortcutRefreshSig.Set(ks)
	}
	a.invalidate()
	return true
}

func (a *nativeApp) resetAppShortcuts() {
	defSearch := defaultSearchShortcut()
	defRefresh := defaultRefreshShortcut()
	a.settings.ShortcutSearch = ""
	a.settings.ShortcutRefresh = ""
	a.settings.HUDHotkey = "F8"
	_ = (SettingsService{}).Save(a.settings)
	if a.shortcutSearchSig != nil {
		a.shortcutSearchSig.Set(defSearch)
	}
	if a.shortcutRefreshSig != nil {
		a.shortcutRefreshSig.Set(defRefresh)
	}
	if a.hud != nil {
		_ = a.setHUDHotkey("F8")
		if a.hud.hotkeySig != nil {
			a.hud.hotkeySig.Set(ui.KeyShortcut{Key: ui.KeyF8})
		}
	}
	a.invalidate()
}

func (a *nativeApp) focusActiveSearch() {
	if key := a.activeSearchPlaceholder(); key != "" {
		a.searchRefocus = key
		a.searchSelKey = ""
		a.rev.Update(func(v int) int { return v + 1 })
	}
}

func (a *nativeApp) handleGlobalEscape() {
	if a.staminaOpen != nil && a.staminaOpen.Peek() {
		a.staminaOpen.Set(false)
		return
	}
	if a.weeklyOpen != nil && a.weeklyOpen.Peek() {
		a.weeklyOpen.Set(false)
		return
	}
	if a.page.Peek() == nativePagePets && a.petsState.detailOpen {
		a.petsState.detailOpen = false
		a.invalidate()
	}
}

func (a *nativeApp) setPage(page nativePage) {
	if prev := a.page.Peek(); prev != page {
		// 符合直觉的空间方向：往右点 Tab 时新页从右侧(+1)滑入、旧页往左侧退场；
		// 往左点 Tab 时新页从左侧(-1)滑入、旧页往右侧退场。
		if page > prev {
			a.pageDirection = 1
		} else {
			a.pageDirection = -1
		}
		a.innerDirection = 0
		a.searchRefocus = ""
		a.searchSelKey = ""
		a.searchInputs = nil
		a.selectOpen = map[string]bool{}
		for _, open := range a.pluginSelectOpen {
			if open != nil && open.Peek() {
				open.Set(false)
			}
		}
		if a.pluginsRegionOpen != nil && a.pluginsRegionOpen.Peek() {
			a.pluginsRegionAnimate = false
			a.pluginsRegionOpen.Set(false)
		}
		if page == nativePageCraft {
			a.craft.facilityPillKey = ""
		}
		if page == nativePagePlugins {
			a.pluginListSeq++
		}
		a.page.Set(page)
		if name := nativePageKey(page); name != "" && a.settings.LastPage != name {
			a.settings.LastPage = name
			_ = (SettingsService{}).Save(a.settings)
		}
	}
	if page != nativePageCraft {
		a.craft.tierOpen = false
	}
	// 旧版只在「我的奇波 / 图鉴」页挂着实时轮询，离开就停。
	if a.petsState.live {
		if page == nativePagePets || page == nativePageCatalog {
			a.startLiveWatcher()
		} else {
			a.stopLiveWatcher()
		}
	}
}

func (a *nativeApp) detailCloseButton(action func()) {
	b := closeButton().Label("关闭").Style(s.Width(28), s.Height(28), s.Radius(14), s.Background(s.RGBA(128, 128, 128, 0.09)), s.Align(s.Center), s.Justify(s.Center), s.Hover(s.Background(s.RGBA(128, 128, 128, 0.16)))).Children(func() {
		ui.Icon(iconClose).Style(s.Width(15), s.Height(15), s.TextColor(a.pal.muted))
	})
	b.OnClick(func() {
		action()
	})
}

// detailPanelMaxHeight 按通栏顶栏与底部内嵌留白计算详情卡最大高度。
func (a *nativeApp) detailPanelMaxHeight() float32 {
	h := a.viewportHeight - (topBarHeight + contentInsetGap + 36)
	if h < 320 {
		h = 320
	}
	return h
}
