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
		if err := removePetGameSide(entry, oldDigest, gameExe); err != nil {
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
		a.petPluginMessage = "先在插件页选择游戏目录（目录里要有 AzurPromilia.exe 或 AzurPromiliaJP.exe）"
		return
	}
	_, entry, err := installedPetPlugin(configRoot(), digest)
	if err != nil {
		return
	}
	reply, err := installPetGameSide(entry, digest, gameExe)
	if err != nil {
		a.petPluginMessage = "游戏侧安装失败：" + err.Error()
		return
	}
	a.setPetPluginGameState(true, filepath.Dir(gameExe))
	a.petPluginMessage = ""
	if reply.Replaced != "" {
		// 覆盖别的加载器代理这件事必须说出来，原文件留在 .kogyoku-backup。
		a.petPluginMessage = reply.Replaced + "（备份文件：" + petGameProxyName + ".kogyoku-backup，停用插件时会还原）。"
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

func (a *nativeApp) savePetGameDir(dir string) {	next := a.settings
	next.PetPluginGameDir = strings.TrimSpace(dir)
	if err := (SettingsService{}).Save(next); err != nil {
		a.petPluginMessage = "无法保存游戏目录：" + err.Error()
		a.invalidate()
		return
	}
	a.settings = next
	a.petPluginMessage = ""
	if a.settings.PetPluginEnabled {
		a.applyPetGameSide(true, a.settings.PetPluginPackage, a.settings.PetPluginPackage)
	}
	a.invalidate()
}
