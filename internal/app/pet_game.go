package app

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"
	"unicode/utf16"
)

// 游戏侧运行时随插件包一起下发，解压后留在小玉自己的目录里；
// 游戏目录只写 xinput 代理和一份指向本目录宿主的启动配置。
const (
	petGameExecutable   = "AzurPromilia.exe"
	petGameExecutableJP = "AzurPromiliaJP.exe"
)

var petGameExecutables = []string{petGameExecutable, petGameExecutableJP}

// 游戏目录里由小玉写入的文件名，和插件侧的 game_install.go 保持一致。
const (
	petGameProxyName     = "xinput1_4.dll"
	petGameProxyJPName   = "xinput1_3.dll"
	petGameBootstrapName = "azurlua-bootstrap.ini"
	petGameHostName      = "AzurLuaHost.dll"
)

func petGameProxyNameForDir(gameDir string) string {
	exe := resolvePetGameExecutable(gameDir)
	if strings.EqualFold(filepath.Base(exe), petGameExecutableJP) {
		return petGameProxyJPName
	}
	return petGameProxyName
}

// ensurePetPluginLive 把旧版按哈希分目录的安装迁到固定目录，重复调用幂等。
func (a *nativeApp) ensurePetPluginLive() bool {
	digest := a.settings.PetPluginPackage
	if digest == "" {
		return false
	}
	root := configRoot()
	live, err := petPluginPackageDir(root, digest)
	if err != nil {
		return false
	}
	if info, statErr := os.Stat(filepath.Join(live, "manifest.json")); statErr == nil && info.Mode().IsRegular() {
		return false
	}
	legacy, err := petPluginLegacyDir(root, digest)
	if err != nil {
		return false
	}
	if _, statErr := os.Stat(filepath.Join(legacy, "manifest.json")); statErr != nil {
		return false
	}
	if err := copyTree(legacy, live); err != nil {
		a.petPluginMessage = "插件目录迁移失败：" + err.Error()
		return false
	}
	_ = os.WriteFile(filepath.Join(live, ".digest"), []byte(digest), 0600)
	return true
}

func copyTree(src, dst string) error {
	return filepath.Walk(src, func(path string, info os.FileInfo, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		rel, err := filepath.Rel(src, path)
		if err != nil {
			return err
		}
		target := filepath.Join(dst, rel)
		if info.IsDir() {
			return os.MkdirAll(target, 0700)
		}
		payload, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		if err := os.MkdirAll(filepath.Dir(target), 0700); err != nil {
			return err
		}
		return os.WriteFile(target, payload, 0700)
	})
}

// petGameSideIsLegacyOurs 判断启动配置是否指向旧版哈希目录里的小玉运行时。
func petGameSideIsLegacyOurs(gameDir, digest string) bool {
	if strings.TrimSpace(gameDir) == "" {
		return false
	}
	raw, err := os.ReadFile(filepath.Join(gameDir, petGameBootstrapName))
	if err != nil {
		return false
	}
	library := petBootstrapLibrary(decodePetBootstrap(raw))
	if library == "" {
		return false
	}
	legacy, err := petPluginLegacyDir(configRoot(), digest)
	if err != nil {
		return false
	}
	want := filepath.Join(legacy, "runtime", petGameHostName)
	return strings.EqualFold(filepath.Clean(library), filepath.Clean(want))
}

// petPluginRuntimeDir 是当前在役的运行时目录；游戏侧注入与采集桥都指向它。
func petPluginRuntimeDir(digest string) (string, error) {
	dir, err := petPluginPackageDir(configRoot(), digest)
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "runtime"), nil
}

func resolvePetGameExecutable(dir string) string {
	dir = strings.TrimSpace(dir)
	if dir == "" {
		return ""
	}
	for _, name := range petGameExecutables {
		exe := filepath.Join(dir, name)
		if info, err := os.Stat(exe); err == nil && info.Mode().IsRegular() {
			return exe
		}
	}
	return ""
}

type petGameToolReply struct {
	OK       bool   `json:"ok"`
	Error    string `json:"error"`
	Game     string `json:"game"`
	INI      string `json:"ini"`
	Replaced string `json:"replaced"`
}

func runPetPluginTool(entry string, args ...string) (petGameToolReply, error) {
	var reply petGameToolReply
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, entry, args...)
	cmd.Dir = filepath.Dir(entry)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	cmd.WaitDelay = time.Second
	var out petPluginOutput
	cmd.Stdout = &out
	waitErr := cmd.Run()
	if ctx.Err() == context.DeadlineExceeded {
		return reply, fmt.Errorf("插件工具执行超时")
	}
	if waitErr != nil {
		return reply, waitErr
	}
	if err := json.Unmarshal(out.Bytes(), &reply); err != nil {
		return reply, fmt.Errorf("插件工具返回无效结果")
	}
	if !reply.OK {
		if reply.Error == "" {
			reply.Error = "插件工具执行失败"
		}
		return reply, fmt.Errorf("%s", reply.Error)
	}
	return reply, nil
}

// installPetGameSide 把代理写进游戏目录并生成启动配置；重复执行是幂等的。
// 返回插件工具的回执，里面有「是否覆盖了别的加载器代理」这条信息。
var installPetGameSideFunc = installPetGameSide
var removePetGameSideFunc = removePetGameSide

func installPetGameSide(entry, digest, gameExe string) (petGameToolReply, error) {
	runtimeDir, err := petPluginRuntimeDir(digest)
	if err != nil {
		return petGameToolReply{}, err
	}
	if info, statErr := os.Stat(filepath.Join(runtimeDir, "AzurLuaHost.dll")); statErr != nil || !info.Mode().IsRegular() {
		return petGameToolReply{}, fmt.Errorf("插件包缺少游戏侧运行时，请先重新安装插件")
	}
	return runPetPluginTool(entry, "--install-game", "--game", gameExe, "--runtime", runtimeDir)
}

func removePetGameSide(entry, digest, gameExe string) error {
	runtimeDir, err := petPluginRuntimeDir(digest)
	if err != nil {
		return err
	}
	_, err = runPetPluginTool(entry, "--remove-game", "--game", gameExe, "--runtime", runtimeDir)
	return err
}

func (a *nativeApp) setPetPluginGameState(installed bool, dir string) {
	next := a.settings
	next.PetPluginGameInstalled = installed
	next.PetPluginGameDirInstalled = ""
	if installed {
		next.PetPluginGameDirInstalled = dir
	}
	if (SettingsService{}).Save(next) != nil {
		return
	}
	a.settings = next
}

// petGameInstalledDir 优先用写入时记下的目录，用户后来改设置也不会漏删旧文件。
func (a *nativeApp) petGameInstalledDir() string {
	if dir := strings.TrimSpace(a.settings.PetPluginGameDirInstalled); dir != "" {
		return dir
	}
	return strings.TrimSpace(a.settings.PetPluginGameDir)
}

// petGameSideState 判断游戏目录里的注入现在归谁。AzurLua 的「修复注入」会重写
// 同名的 xinput 代理与 azurlua-bootstrap.ini，把宿主指回它自己；这种情况下
// 小玉的采集模组不会加载，页面要告诉用户怎么拿回来。
const (
	petGameSideMissing = "missing" // 游戏目录里没有任何注入文件
	petGameSideOurs    = "ours"    // 代理与启动配置都指向小玉的运行时
	petGameSideTaken   = "taken"   // 有注入，但不是小玉写的
)

// petGameSideState 只看启动配置里的 Library 和代理是否存在，都是 O(1) 级小文件读写。
func petGameSideState(gameDir, digest string) string {
	gameDir = strings.TrimSpace(gameDir)
	if gameDir == "" {
		return petGameSideMissing
	}
	runtimeDir, err := petPluginRuntimeDir(digest)
	if err != nil {
		return petGameSideTaken
	}
	iniPath := filepath.Join(gameDir, petGameBootstrapName)
	proxyName := petGameProxyNameForDir(gameDir)
	raw, err := os.ReadFile(iniPath)
	if err != nil {
		if _, statErr := os.Stat(filepath.Join(gameDir, proxyName)); statErr == nil {
			return petGameSideTaken
		}
		return petGameSideMissing
	}
	library := filepath.Join(runtimeDir, petGameHostName)
	text := decodePetBootstrap(raw)
	if !strings.Contains(text, "Library="+library) {
		return petGameSideTaken
	}
	// 配置是我们的，但代理被别的加载器换掉了：一样等于注入失效。
	if _, err := os.Stat(filepath.Join(gameDir, proxyName)); err != nil {
		return petGameSideTaken
	}
	return petGameSideOurs
}

// decodePetBootstrap 读 UTF-16LE 的启动配置；不是 BOM 开头时按 UTF-8 兜底。
func decodePetBootstrap(raw []byte) string {
	if len(raw) >= 2 && raw[0] == 0xff && raw[1] == 0xfe {
		units := make([]uint16, 0, (len(raw)-2)/2)
		for i := 2; i+1 < len(raw); i += 2 {
			units = append(units, uint16(raw[i])|uint16(raw[i+1])<<8)
		}
		return string(utf16.Decode(units))
	}
	return string(raw)
}

// ensurePetGameSide 启动时只补缺口，不跟 AzurLua 抢注入：抢回来的话用户既看不到提示，
// AzurLua 那边还会悄悄失效。旧版哈希目录的注入视作小玉自己的，顺手迁到固定目录。
func (a *nativeApp) ensurePetGameSide() {
	digest := a.settings.PetPluginPackage
	if digest == "" || !a.settings.PetPluginEnabled {
		return
	}
	gameDir := a.petGameInstalledDir()
	switch petGameSideState(gameDir, digest) {
	case petGameSideOurs:
		return
	case petGameSideMissing:
		a.applyPetGameSide(true, digest, digest)
	case petGameSideTaken:
		if petGameSideIsLegacyOurs(gameDir, digest) {
			a.applyPetGameSide(true, digest, digest)
			a.petPluginMessage = "游戏侧已改指固定插件目录，重启游戏一次后生效；之后更新同步脚本不用再重启。"
			a.invalidate()
		}
	}
}

// cleanupStalePetBootstrap 删掉指向不存在宿主的启动配置：停用时还原的第一份备份
// 可能来自旧插件包，包删掉后这份 ini 会让游戏加载器起不来。
func cleanupStalePetBootstrap(gameDir string) bool {
	iniPath := filepath.Join(gameDir, petGameBootstrapName)
	raw, err := os.ReadFile(iniPath)
	if err != nil {
		return false
	}
	library := petBootstrapLibrary(decodePetBootstrap(raw))
	if library == "" {
		return false
	}
	if _, err := os.Stat(library); err == nil {
		return false
	}
	return os.Remove(iniPath) == nil
}

// petBootstrapLibrary 取 [Loader] 段里的 Library= 指向，没有时返回空。
func petBootstrapLibrary(text string) string {
	const prefix = "library="
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(strings.TrimPrefix(line, "\ufeff"))
		if len(line) < len(prefix) || !strings.EqualFold(line[:len(prefix)], prefix) {
			continue
		}
		return strings.TrimSpace(line[len(prefix):])
	}
	return ""
}

// reinstallPetGameSide 一键把代理和启动配置写回小玉的运行时，覆盖被接管的注入。
func (a *nativeApp) reinstallPetGameSide() {
	digest := a.settings.PetPluginPackage
	if digest == "" || !a.settings.PetPluginEnabled {
		return
	}
	a.applyPetGameSide(true, digest, digest)
	if a.petPluginMessage == "" {
		a.petPluginMessage = "已重新写入游戏侧，重启游戏后同步恢复。"
	}
	a.invalidate()
}

// applyPetGameSide 在启用/停用时维护游戏目录里的代理与启动配置。
func (a *nativeApp) applyPetGameSide(enabled bool, digest, oldDigest string) {
	if !enabled {
		if !a.settings.PetPluginGameInstalled {
			return
		}
		gameExe := resolvePetGameExecutable(a.petGameInstalledDir())
		if gameExe == "" {
			a.petPluginMessage = "找不到写入时的游戏目录，游戏侧组件没有移除；重新选择游戏目录后再停用一次即可清理"
			return
		}
		_, entry, err := installedPetPlugin(configRoot(), oldDigest)
		if err != nil {
			a.petPluginMessage = "插件文件已缺失，游戏目录里的同步组件没有移除"
			return
		}
		if err := removePetGameSideFunc(entry, oldDigest, gameExe); err != nil {
			a.petPluginMessage = "游戏侧组件移除失败：" + err.Error()
			return
		}
		// 还原出来的启动配置可能指向已经删掉的插件包，留着只会让游戏目录变成半残状态。
		if cleanupStalePetBootstrap(filepath.Dir(gameExe)) {
			a.petPluginMessage = "已移除游戏侧注入；原启动配置指向的宿主已不存在，一并清理了。"
		}
		a.setPetPluginGameState(false, "")
		return
	}
	gameExe := resolvePetGameExecutable(a.settings.PetPluginGameDir)
	if gameExe == "" {
		a.petPluginMessage = "先在底座与环境设置中探寻或选择游戏目录（国服 / 台服 / 日服）"
		return
	}
	_, entry, err := installedPetPlugin(configRoot(), digest)
	if err != nil {
		return
	}
	reply, err := installPetGameSideFunc(entry, digest, gameExe)
	if err != nil {
		a.petPluginMessage = "游戏侧安装失败：" + err.Error()
		return
	}
	a.setPetPluginGameState(true, filepath.Dir(gameExe))
	a.petPluginMessage = ""
	if reply.Replaced != "" {
		// 覆盖别的加载器代理这件事必须说出来，原文件留在 .kogyoku-backup。
		proxyName := petGameProxyNameForDir(filepath.Dir(gameExe))
		a.petPluginMessage = reply.Replaced + "（备份文件：" + proxyName + ".kogyoku-backup，停用或切服时会还原）。"
	}
}

const petSavedEnabledModsName = "enabled.saved.ini"

// disableAllPetPluginMods 将当前插件运行时目录 enabled.ini 中的所有模组开关写为 0，
// 供退出小玉工具箱时让游戏内宿主在约 0.5 秒内立即停用全部模组；
// 写 0 前会把用户原本的配置备份到 enabled.saved.ini，供下次启动小玉时按上次用户配置恢复。
func (a *nativeApp) disableAllPetPluginMods() {
	digest := a.settings.PetPluginPackage
	if digest == "" {
		return
	}
	runtimeDir, err := petPluginRuntimeDir(digest)
	if err != nil {
		return
	}
	path := filepath.Join(runtimeDir, "enabled.ini")
	raw, err := os.ReadFile(path)
	if err != nil {
		return
	}
	lines := strings.Split(string(raw), "\n")
	changed := false
	for i, line := range lines {
		hasCR := strings.HasSuffix(line, "\r")
		trimmed := strings.TrimSpace(strings.TrimSuffix(line, "\r"))
		eq := strings.Index(trimmed, "=")
		if eq > 0 && !strings.HasPrefix(trimmed, "[") && !strings.HasPrefix(trimmed, ";") && !strings.HasPrefix(trimmed, "#") {
			if strings.TrimSpace(trimmed[eq+1:]) != "0" {
				out := strings.TrimSpace(trimmed[:eq]) + "=0"
				if hasCR {
					out += "\r"
				}
				lines[i] = out
				changed = true
			}
		}
	}
	if !changed {
		return
	}
	savedPath := filepath.Join(runtimeDir, petSavedEnabledModsName)
	_ = os.WriteFile(savedPath, raw, 0600)
	_ = os.WriteFile(path, []byte(strings.Join(lines, "\n")), 0600)
	a.pluginModsReady = false
}

// restorePetPluginModsOnLaunch 在小玉启动时恢复上次退出前被动关闭的模组配置，
// 使下次打开时各模组的启停状态仍遵循用户上次自己的选择。
func (a *nativeApp) restorePetPluginModsOnLaunch() {
	digest := a.settings.PetPluginPackage
	if digest == "" {
		return
	}
	runtimeDir, err := petPluginRuntimeDir(digest)
	if err != nil {
		return
	}
	savedPath := filepath.Join(runtimeDir, petSavedEnabledModsName)
	saved, err := os.ReadFile(savedPath)
	if err != nil {
		return
	}
	if a.settings.PetPluginEnabled {
		_ = os.WriteFile(filepath.Join(runtimeDir, "enabled.ini"), saved, 0600)
		a.pluginModsReady = false
		if a.rev != nil {
			a.invalidate()
		}
	}
	_ = os.Remove(savedPath)
}

// shutdownHUDAndPlugins 在关闭小玉主窗口或进程退出时执行（幂等）：
// 立刻关闭 HUD 浮窗与热键、停止采集桥，并将游戏内所有插件模组置为停用。
func (a *nativeApp) shutdownHUDAndPlugins() {
	a.shuttingDown = true
	a.closeDesktopWidget()
	a.stopCloudSyncTimer()
	a.stopPetAutoSyncTimer()
	a.stopPetGameConnectWatcher()
	a.stopSeedKeeperLiveWatcher()
	a.closeHUDWindow()
	a.stopPetBridge()
	a.disableAllPetPluginMods()
}

// reloadPetPluginMods 触发游戏内宿主重读模组：把 enabled.ini 的开关全部关掉，
// 等宿主同步一轮后再恢复。宿主每 0.5 秒扫一次，所以这里留两个多周期。
func (a *nativeApp) reloadPetPluginMods() error {
	digest := a.settings.PetPluginPackage
	if digest == "" {
		return nil
	}
	runtimeDir, err := petPluginRuntimeDir(digest)
	if err != nil {
		return err
	}
	path := filepath.Join(runtimeDir, "enabled.ini")
	raw, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	lines := strings.Split(string(raw), "\n")
	quiet := make([]string, len(lines))
	changed := false
	for i, line := range lines {
		trimmed := strings.TrimSpace(strings.TrimSuffix(line, "\r"))
		eq := strings.Index(trimmed, "=")
		if eq > 0 && !strings.HasPrefix(trimmed, "[") && !strings.HasPrefix(trimmed, ";") && !strings.HasPrefix(trimmed, "#") {
			quiet[i] = trimmed[:eq] + "=0"
			changed = true
			continue
		}
		quiet[i] = line
	}
	if !changed {
		return nil
	}
	a.pluginReloadingMods.Store(true)
	defer a.pluginReloadingMods.Store(false)
	if err := os.WriteFile(path, []byte(strings.Join(quiet, "\n")), 0600); err != nil {
		return err
	}
	time.Sleep(700 * time.Millisecond)
	if err := os.WriteFile(path, raw, 0600); err != nil {
		return err
	}
	time.Sleep(900 * time.Millisecond)
	return nil
}

func (a *nativeApp) petGameDirs() (map[petGameRegion]string, petGameRegion) {
	return normalizedPetGameDirs(a.settings)
}

func (a *nativeApp) activePetGameRegion() petGameRegion {
	_, active := normalizedPetGameDirs(a.settings)
	return active
}

func (a *nativeApp) installedPetGameRegion() petGameRegion {
	if !a.settings.PetPluginGameInstalled {
		return ""
	}
	installedDir := strings.TrimSpace(a.petGameInstalledDir())
	if installedDir == "" {
		return ""
	}
	dirs, active := normalizedPetGameDirs(a.settings)
	for _, r := range petGameRegionOrder {
		if dirs[r] != "" && strings.EqualFold(filepath.Clean(dirs[r]), filepath.Clean(installedDir)) {
			return r
		}
	}
	if r := detectPetGameRegion(installedDir); r != "" {
		return r
	}
	return active
}

// cleanInstalledPetGameDir 在切换区服或更换当前激活区服目录前，先把旧游戏目录里的代理与配置清干净。
// 若旧服游戏正在运行导致文件被占用，返回错误并中止切换，确保两服绝不同时残留代理。
func (a *nativeApp) cleanInstalledPetGameDir(digest string) error {
	if !a.settings.PetPluginGameInstalled {
		return nil
	}
	oldDir := strings.TrimSpace(a.petGameInstalledDir())
	if oldDir == "" {
		a.setPetPluginGameState(false, "")
		return nil
	}
	if petGameSideState(oldDir, digest) == petGameSideMissing {
		a.setPetPluginGameState(false, "")
		return nil
	}
	oldRegion := a.installedPetGameRegion()
	oldLabel := petGameRegionLabel(oldRegion)
	oldExe := resolvePetGameExecutable(oldDir)
	if oldExe == "" {
		// 目录或主程序已不存在，跳过工具移除，但顺手清掉可能残留的失效启动配置。
		_ = cleanupStalePetBootstrap(oldDir)
		a.setPetPluginGameState(false, "")
		return nil
	}
	_, entry, err := installedPetPlugin(configRoot(), digest)
	if err != nil {
		return fmt.Errorf("插件底座不完整，无法清理旧服（%s）注入文件", oldLabel)
	}
	if err := removePetGameSideFunc(entry, digest, oldExe); err != nil {
		return fmt.Errorf("无法清理旧服（%s）注入文件，请先关闭%s游戏后再切换：%v", oldLabel, oldLabel, err)
	}
	_ = cleanupStalePetBootstrap(filepath.Dir(oldExe))
	a.setPetPluginGameState(false, "")
	return nil
}

// switchPetGameRegion 按方案 A（单服互斥指向）切换当前激活区服：
// 若插件总开关已启用，先彻底清理旧服目录中的注入文件，确认干净后再写入新服。
func (a *nativeApp) switchPetGameRegion(region petGameRegion) bool {
	region = normalizePetGameRegion(string(region))
	if region == "" {
		return false
	}
	dirs, prevActive := a.petGameDirs()
	targetDir := strings.TrimSpace(dirs[region])
	label := petGameRegionLabel(region)
	if targetDir == "" || resolvePetGameExecutable(targetDir) == "" {
		a.petPluginMessage = fmt.Sprintf("尚未配置有效的%s目录，请先在「底座与环境设置」中探寻或手动选择。", label)
		a.invalidate()
		return false
	}

	digest := a.settings.PetPluginPackage
	hadOldInstalled := false
	oldRegionLabel := ""
	if a.settings.PetPluginEnabled && digest != "" && a.settings.PetPluginGameInstalled {
		oldDir := strings.TrimSpace(a.petGameInstalledDir())
		if oldDir != "" && !strings.EqualFold(filepath.Clean(oldDir), filepath.Clean(targetDir)) {
			hadOldInstalled = true
			oldRegionLabel = petGameRegionLabel(a.installedPetGameRegion())
			if err := a.cleanInstalledPetGameDir(digest); err != nil {
				a.petPluginMessage = err.Error()
				a.invalidate()
				return false
			}
		}
	}

	next := a.settings
	next.PetPluginGameRegion = string(region)
	next.PetPluginGameDir = filepath.Clean(targetDir)
	next.PetPluginGameDirs = clonePetGameDirsToMap(dirs)
	if err := (SettingsService{}).Save(next); err != nil {
		a.petPluginMessage = "无法保存区服指向：" + err.Error()
		a.invalidate()
		return false
	}
	a.settings = next
	a.petPluginMessage = ""

	if a.settings.PetPluginEnabled && digest != "" {
		a.applyPetGameSide(true, digest, digest)
		if a.petPluginMessage == "" {
			if hadOldInstalled && oldRegionLabel != "" {
				a.pushToast(ToastItem{
					Key:      "plugin-region",
					Level:    ToastSuccess,
					Title:    fmt.Sprintf("已切换指向%s", label),
					Subtitle: fmt.Sprintf("已清理%s注入，重启%s游戏后生效", oldRegionLabel, label),
				})
			} else if prevActive != region {
				a.pushToast(ToastItem{
					Key:      "plugin-region",
					Level:    ToastSuccess,
					Title:    fmt.Sprintf("已切换指向%s并写入组件", label),
					Subtitle: fmt.Sprintf("重启%s游戏后生效", label),
				})
			} else {
				a.pushToast(ToastItem{
					Key:   "plugin-region",
					Level: ToastSuccess,
					Title: fmt.Sprintf("已写入%s游戏侧组件", label),
				})
			}
		}
	} else {
		a.pushToast(ToastItem{
			Key:      "plugin-region",
			Level:    ToastInfo,
			Title:    fmt.Sprintf("已将目标区服设为%s", label),
			Subtitle: "启用插件总开关后写入",
		})
	}
	a.invalidate()
	return true
}

// savePetGameDirForRegion 保存指定区服的游戏目录；若为当前激活区服（或尚无激活区服），
// 则自动走互斥切换逻辑更新指向与注入；若为非激活区服，仅记录路径而不影响当前区服。
func (a *nativeApp) savePetGameDirForRegion(region petGameRegion, dir string) {
	dir = strings.TrimSpace(dir)
	if dir == "" {
		return
	}
	clean := filepath.Clean(dir)
	if region == "" {
		region = detectPetGameRegion(clean)
		if region == "" {
			region = petGameRegionCN
		}
	}
	dirs, active := a.petGameDirs()
	dirs[region] = clean

	next := a.settings
	next.PetPluginGameDirs = clonePetGameDirsToMap(dirs)
	needActivate := active == "" || active == region
	if needActivate {
		next.PetPluginGameRegion = string(region)
		next.PetPluginGameDir = clean
	}
	if err := (SettingsService{}).Save(next); err != nil {
		a.petPluginMessage = "无法保存游戏目录：" + err.Error()
		a.invalidate()
		return
	}
	a.settings = next

	if needActivate {
		a.switchPetGameRegion(region)
		return
	}
	label := petGameRegionLabel(region)
	a.petPluginMessage = ""
	a.pushToast(ToastItem{
		Key:      "plugin-region",
		Level:    ToastSuccess,
		Title:    fmt.Sprintf("已保存%s目录", label),
		Subtitle: fmt.Sprintf("可随时点击「指向%s」切换", label),
	})
	a.invalidate()
}

func (a *nativeApp) savePetGameDir(dir string) {
	a.savePetGameDirForRegion("", dir)
}

// applyDiscoveredPetGameClients 把自动探寻到的国服/台服/日服目录合并进设置：
// 1. 保留用户已保存且仍然有效的自定义路径；
// 2. 自动填充空槽位或已失效的路径；
// 3. 若已有激活区服绝不擅自切服；仅在首次完全未配置时选定默认区服。
func (a *nativeApp) applyDiscoveredPetGameClients(found map[petGameRegion]string, userInitiated bool) {
	dirs, active := a.petGameDirs()
	changed := false
	for _, r := range petGameRegionOrder {
		cand := strings.TrimSpace(found[r])
		if cand == "" {
			continue
		}
		cur := strings.TrimSpace(dirs[r])
		if cur == "" || resolvePetGameExecutable(cur) == "" {
			dirs[r] = filepath.Clean(cand)
			changed = true
		}
	}

	// 兼容老配置迁移：即使没新探寻到目录，也把老的 PetPluginGameDir 规范到分服表里。
	if len(dirs) > 0 && len(a.settings.PetPluginGameDirs) == 0 {
		changed = true
	}

	autoPicked := false
	if active == "" || strings.TrimSpace(dirs[active]) == "" {
		for _, r := range petGameRegionOrder {
			if dirs[r] != "" {
				active = r
				autoPicked = true
				changed = true
				break
			}
		}
	}

	if changed {
		next := a.settings
		next.PetPluginGameDirs = clonePetGameDirsToMap(dirs)
		if active != "" {
			next.PetPluginGameRegion = string(active)
			next.PetPluginGameDir = dirs[active]
		}
		if err := (SettingsService{}).Save(next); err == nil {
			a.settings = next
			if autoPicked && a.settings.PetPluginEnabled && a.settings.PetPluginPackage != "" && !a.settings.PetPluginGameInstalled {
				a.applyPetGameSide(true, a.settings.PetPluginPackage, a.settings.PetPluginPackage)
			}
		}
	}

	if userInitiated {
		var labels []string
		for _, r := range petGameRegionOrder {
			if dirs[r] != "" && resolvePetGameExecutable(dirs[r]) != "" {
				labels = append(labels, petGameRegionLabel(r))
			}
		}
		if len(labels) == 0 {
			a.petPluginMessage = "未自动探寻到国服 / 台服 / 日服游戏目录，请点击对应区服后的「选择…」手动指定。"
		} else {
			a.petPluginMessage = ""
			a.pushToast(ToastItem{
				Key:   "plugin-discover",
				Level: ToastSuccess,
				Title: "已探寻到客户端：" + strings.Join(labels, "、"),
			})
		}
	}
	if changed || userInitiated {
		a.invalidate()
	}
}

// discoverPetGameClientsAsync 后台探寻本机安装的国服/台服/日服客户端，不阻塞主线程 UI。
func (a *nativeApp) discoverPetGameClientsAsync(userInitiated bool) {
	if userInitiated {
		a.petPluginMessage = ""
		a.pushToast(ToastItem{
			Key:   "plugin-discover",
			Level: ToastInfo,
			Title: "正在探寻本机国服 / 台服 / 日服客户端…",
		})
	}
	go func() {
		found := discoverPetGameClients()
		if a.win == nil {
			a.applyDiscoveredPetGameClients(found, userInitiated)
			return
		}
		a.win.Update(func() {
			a.applyDiscoveredPetGameClients(found, userInitiated)
		})
	}()
}
