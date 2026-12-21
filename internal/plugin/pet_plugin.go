package plugin

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"debug/pe"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"time"

	"kogyokubox/internal/config"
	"kogyokubox/internal/data"
	"kogyokubox/internal/netproxy"
)

// release.json 走 releases/latest/download，302 到 CDN，不占 api.github.com 的配额。
const PetPluginReleaseURL = "https://github.com/kato-megumi-0923/KogyokuBox-Plugin/releases/latest/download/release.json"

var ErrPetPluginWaitingRuntime = errors.New("等待游戏同步组件连接")

func wrapPetPluginWaitingRuntime(detail string) error {
	msg := strings.TrimSpace(detail)
	prefix := ErrPetPluginWaitingRuntime.Error()
	if msg == "" || msg == prefix {
		return ErrPetPluginWaitingRuntime
	}
	if strings.HasPrefix(msg, prefix) {
		rest := strings.TrimSpace(msg[len(prefix):])
		rest = strings.TrimLeft(rest, "：: ")
		if rest == "" {
			return ErrPetPluginWaitingRuntime
		}
		return fmt.Errorf("%w：%s", ErrPetPluginWaitingRuntime, rest)
	}
	return fmt.Errorf("%w：%s", ErrPetPluginWaitingRuntime, msg)
}

const (
	petPluginProtocol       = 1
	PetPluginEntry          = "KogyokuPetPlugin.exe"
	PetPluginExternalMarker = ".user-installed"
	petPluginMaxZip         = 48 << 20
	petPluginMaxExe         = 96 << 20
	petPluginMaxTree        = 32 << 20
)

// 插件包除清单和 EXE 外还带一份游戏侧运行时：宿主、xinput 代理、启动脚本和配置。
// 核心运行时文件使用精确路径白名单；runtime/mods/<mod_id>/... 使用规则校验，
// 以便后续新增或拆分 Lua 模组时无需同步发版客户端。
var petPluginRuntimeFiles = map[string]int64{
	"runtime/AzurLuaHost.dll":       32 << 20,
	"runtime/xinput1_4.dll":         8 << 20,
	"runtime/runtime/bootstrap.lua": 1 << 20,
	"runtime/enabled.ini":           4 << 10,
	"runtime/loader.ini":            4 << 10,
}

var petPluginModExtLimits = map[string]int64{
	".lua":  4 << 20,
	".ini":  16 << 10,
	".json": 4 << 20,
	".md":   64 << 10,
	".txt":  64 << 10,
	".png":  8 << 20,
	".jpg":  8 << 20,
	".jpeg": 8 << 20,
	".webp": 8 << 20,
	".gif":  8 << 20,
}

// isPetPluginModJunkPath 判断是否为打包工具或 Git 产生的系统元数据。
// 这类文件不属于模组内容，扫描时直接跳过，避免误拒装或干扰顶层目录判断。
func isPetPluginModJunkPath(name string) bool {
	for _, part := range strings.Split(name, "/") {
		if strings.EqualFold(part, "__MACOSX") || strings.EqualFold(part, ".git") {
			return true
		}
	}
	switch strings.ToLower(path.Base(name)) {
	case ".ds_store", "thumbs.db", ".gitignore", ".gitattributes":
		return true
	}
	return false
}

var petPluginModDocNames = map[string]int64{
	"LICENSE":   64 << 10,
	"NOTICE":    64 << 10,
	"README":    64 << 10,
	"CHANGELOG": 64 << 10,
	"AUTHORS":   64 << 10,
	"COPYING":   64 << 10,
}

func petPluginModEntryLimit(rel string) int64 {
	ext := strings.ToLower(path.Ext(rel))
	if limit := petPluginModExtLimits[ext]; limit > 0 {
		return limit
	}
	if ext == "" {
		return petPluginModDocNames[strings.ToUpper(path.Base(rel))]
	}
	return 0
}

func isValidPetPluginModID(id string) bool {
	if id == "" || id == "." || id == ".." {
		return false
	}
	for i := 0; i < len(id); i++ {
		c := id[i]
		if (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') ||
			c == '.' || c == '-' || c == '_' {
			continue
		}
		return false
	}
	return true
}

func petPluginModFileLimit(name string) int64 {
	const prefix = "runtime/mods/"
	if !strings.HasPrefix(name, prefix) || strings.HasSuffix(name, "/") {
		return 0
	}
	rest := strings.TrimPrefix(name, prefix)
	parts := strings.Split(rest, "/")
	if len(parts) < 2 {
		return 0
	}
	for _, part := range parts {
		if part == "" || part == "." || part == ".." {
			return 0
		}
	}
	if !isValidPetPluginModID(parts[0]) {
		return 0
	}
	return petPluginModEntryLimit(strings.Join(parts[1:], "/"))
}

func petPluginFileLimit(name string) int64 {
	if name == "manifest.json" {
		return 16 << 10
	}
	if name == PetPluginEntry {
		return petPluginMaxExe
	}
	if limit, ok := petPluginRuntimeFiles[name]; ok {
		return limit
	}
	return petPluginModFileLimit(name)
}

var petPluginRequiredFiles = []string{
	"manifest.json",
	PetPluginEntry,
	"runtime/AzurLuaHost.dll",
	"runtime/xinput1_4.dll",
	"runtime/runtime/bootstrap.lua",
	"runtime/mods/kogyoku.petbridge/mod.lua",
}

type PetPluginManifest struct {
	ID       string `json:"id"`
	Version  string `json:"version"`
	Protocol int    `json:"protocol_version"`
	Entry    string `json:"entry"`
}

type PetPluginRelease struct {
	Version string `json:"version"`
	URL     string `json:"url"`
	SHA256  string `json:"sha256"`
}

// PetPluginPackageDir 是插件唯一的“在役”目录：固定路径，游戏侧注入与采集桥都指向它。
// 包仍按 sha256 校验，但不再按哈希分目录，这样更新模组后游戏里停用/启用一次就能重载。
func PetPluginPackageDir(root, digest string) (string, error) {
	data, err := hex.DecodeString(digest)
	if root == "" || err != nil || len(data) != sha256.Size {
		return "", fmt.Errorf("插件安装位置无效")
	}
	return filepath.Join(root, "plugins", "pets", "live"), nil
}

// PetPluginLegacyDir 是旧版按哈希分目录的安装位置，只用于迁移。
func PetPluginLegacyDir(root, digest string) (string, error) {
	data, err := hex.DecodeString(digest)
	if root == "" || err != nil || len(data) != sha256.Size {
		return "", fmt.Errorf("插件安装位置无效")
	}
	return filepath.Join(root, "plugins", "pets", strings.ToLower(digest)), nil
}

func parsePetPluginManifest(raw []byte) (PetPluginManifest, error) {
	var manifest PetPluginManifest
	if err := json.Unmarshal(raw, &manifest); err != nil {
		return manifest, fmt.Errorf("插件清单无效：%w", err)
	}
	if manifest.ID != "kogyoku.pets" || manifest.Protocol != petPluginProtocol ||
		manifest.Entry != PetPluginEntry || strings.TrimSpace(manifest.Version) == "" {
		return manifest, fmt.Errorf("插件清单或协议版本不兼容")
	}
	return manifest, nil
}

func InstalledPetPlugin(root, digest string) (PetPluginManifest, string, error) {
	dir, err := PetPluginPackageDir(root, digest)
	if err != nil {
		return PetPluginManifest{}, "", err
	}
	raw, err := os.ReadFile(filepath.Join(dir, "manifest.json"))
	if err != nil {
		return PetPluginManifest{}, "", err
	}
	manifest, err := parsePetPluginManifest(raw)
	if err != nil {
		return manifest, "", err
	}
	entry := filepath.Join(dir, manifest.Entry)
	info, err := os.Stat(entry)
	if err != nil || !info.Mode().IsRegular() {
		return manifest, "", fmt.Errorf("插件可执行文件缺失")
	}
	return manifest, entry, nil
}

func readPetPluginBytes(r io.Reader, limit int64) ([]byte, error) {
	raw, err := io.ReadAll(io.LimitReader(r, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(raw)) > limit {
		return nil, fmt.Errorf("插件数据超过大小限制")
	}
	return raw, nil
}

func fetchPetPluginBytes(client *http.Client, location string, limit int64) ([]byte, error) {
	raw, _, err := fetchPetPluginBytesWithValidate(client, location, limit, "", nil)
	return raw, err
}

func fetchPetPluginBytesWithValidate(client *http.Client, location string, limit int64, avoidMirror string, validate func([]byte) error) ([]byte, string, error) {
	addr, err := url.Parse(location)
	if err != nil || addr.Scheme != "https" || addr.Host == "" || addr.User != nil {
		return nil, "", fmt.Errorf("插件下载地址无效")
	}
	var result []byte
	usedMirror, err := netproxy.FetchWithMirrorExcluding(client, location, avoidMirror, nil, func(response *http.Response, _ string) error {
		if response.StatusCode != http.StatusOK || response.Request.URL.Scheme != "https" {
			return fmt.Errorf("无法下载插件（HTTP %d）", response.StatusCode)
		}
		raw, readErr := readPetPluginBytes(response.Body, limit)
		if readErr != nil {
			return fmt.Errorf("下载失败：%w", readErr)
		}
		if validate != nil {
			if valErr := validate(raw); valErr != nil {
				return valErr
			}
		}
		result = raw
		return nil
	})
	if err != nil {
		return nil, "", err
	}
	return result, usedMirror, nil
}

func withCacheBust(raw string) string {
	parsed, err := url.Parse(raw)
	if err != nil {
		return raw
	}
	query := parsed.Query()
	query.Set("cb", strconv.FormatInt(time.Now().Unix(), 10))
	parsed.RawQuery = query.Encode()
	return parsed.String()
}

type petPluginVersion struct {
	major int
	minor int
	patch int
	fix   int
}

// parsePetPluginVersion 解析插件版本号：新版本统一采用三段纯数字（x.y.z），
// 同时向下兼容历史已发布的四段修复版（如 0.1.1.1），确保旧版用户可平滑升级到 0.1.2+。
func parsePetPluginVersion(raw string) (petPluginVersion, bool) {
	s := strings.TrimSpace(raw)
	s = strings.TrimPrefix(strings.TrimPrefix(s, "v"), "V")
	if s == "" {
		return petPluginVersion{}, false
	}
	parts := strings.Split(s, ".")
	if len(parts) != 3 && len(parts) != 4 {
		return petPluginVersion{}, false
	}
	nums := make([]int, len(parts))
	for i, part := range parts {
		if part == "" {
			return petPluginVersion{}, false
		}
		v, err := strconv.Atoi(part)
		if err != nil || v < 0 {
			return petPluginVersion{}, false
		}
		nums[i] = v
	}
	fix := 0
	if len(nums) == 4 {
		if nums[3] <= 0 {
			return petPluginVersion{}, false
		}
		fix = nums[3]
	}
	return petPluginVersion{
		major: nums[0],
		minor: nums[1],
		patch: nums[2],
		fix:   fix,
	}, true
}

// ComparePetPluginVersion 比较两个插件版本号（标准三段 x.y.z，兼容历史四段 x.y.z.p）。
// 返回 1 表示 a > b，-1 表示 a < b，0 表示相等。
func ComparePetPluginVersion(a, b string) (int, bool) {
	va, okA := parsePetPluginVersion(a)
	vb, okB := parsePetPluginVersion(b)
	if !okA || !okB {
		return 0, false
	}
	for _, pair := range [][2]int{
		{va.major, vb.major},
		{va.minor, vb.minor},
		{va.patch, vb.patch},
		{va.fix, vb.fix},
	} {
		if pair[0] > pair[1] {
			return 1, true
		}
		if pair[0] < pair[1] {
			return -1, true
		}
	}
	return 0, true
}

func CheckPetPluginUpdate(client *http.Client, releaseURL, currentVersion string) (bool, PetPluginRelease, error) {
	var release PetPluginRelease
	if strings.TrimSpace(releaseURL) == "" {
		return false, release, fmt.Errorf("未配置插件发布地址")
	}
	_, _, err := fetchPetPluginBytesWithValidate(client, withCacheBust(releaseURL), 32<<10, "", func(raw []byte) error {
		if err := json.Unmarshal(raw, &release); err != nil {
			return fmt.Errorf("插件发布清单无效：%w", err)
		}
		if strings.TrimSpace(release.SHA256) == "" || strings.TrimSpace(release.URL) == "" {
			return fmt.Errorf("插件发布清单缺少下载信息")
		}
		return nil
	})
	if err != nil {
		return false, release, err
	}
	remoteVer := strings.TrimSpace(release.Version)
	if remoteVer == "" {
		return false, release, nil
	}
	localVer := strings.TrimSpace(currentVersion)
	if localVer == "" {
		return true, release, nil
	}
	if cmp, ok := ComparePetPluginVersion(remoteVer, localVer); ok {
		return cmp > 0, release, nil
	}
	return false, release, nil
}

func DownloadPetPlugin(client *http.Client, releaseURL, root string) (string, error) {
	// releases/latest/download 走 CDN，刚发完版会短暂命中旧缓存；带一个时间戳绕开。
	var release PetPluginRelease
	_, manifestMirror, err := fetchPetPluginBytesWithValidate(client, withCacheBust(releaseURL), 32<<10, "", func(raw []byte) error {
		if err := json.Unmarshal(raw, &release); err != nil {
			return fmt.Errorf("插件发布清单无效：%w", err)
		}
		return nil
	})
	if err != nil {
		return "", err
	}
	dest, err := PetPluginPackageDir(root, release.SHA256)
	if err != nil {
		return "", err
	}
	var digest string
	// 拉取插件包时避开清单命中的同一镜像家族，降低单点中间人风险。
	raw, _, err := fetchPetPluginBytesWithValidate(client, release.URL, petPluginMaxZip, manifestMirror, func(raw []byte) error {
		sum := sha256.Sum256(raw)
		d := hex.EncodeToString(sum[:])
		if !strings.EqualFold(d, release.SHA256) {
			return fmt.Errorf("插件包校验失败")
		}
		digest = d
		return nil
	})
	if err != nil {
		return "", err
	}
	if _, _, err := InstalledPetPlugin(root, digest); err == nil {
		// 固定目录不区分哈希，用包内记录的摘要判断这一版是否已经装过。
		if raw, readErr := os.ReadFile(filepath.Join(dest, ".digest")); readErr == nil &&
			strings.EqualFold(strings.TrimSpace(string(raw)), digest) {
			return digest, nil
		}
	}
	if err := InstallPetPluginZip(raw, dest); err != nil {
		return "", err
	}
	if err := os.WriteFile(filepath.Join(dest, ".digest"), []byte(digest), 0600); err != nil {
		return "", err
	}
	return digest, nil
}

// InstallPetPluginLocalZip 从本地 zip 安装包安装或更新插件，走与在线下载一致的校验与合并流程。
func InstallPetPluginLocalZip(zipPath, root string) (string, error) {
	if strings.TrimSpace(zipPath) == "" {
		return "", fmt.Errorf("未选择插件安装包")
	}
	file, err := os.Open(zipPath)
	if err != nil {
		return "", fmt.Errorf("无法读取插件包：%w", err)
	}
	defer file.Close()

	raw, err := readPetPluginBytes(file, petPluginMaxZip)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(raw)
	digest := hex.EncodeToString(sum[:])
	dest, err := PetPluginPackageDir(root, digest)
	if err != nil {
		return "", err
	}
	if err := InstallPetPluginZip(raw, dest); err != nil {
		return "", err
	}
	if err := os.WriteFile(filepath.Join(dest, ".digest"), []byte(digest), 0600); err != nil {
		return "", err
	}
	return digest, nil
}

func InstallPetPluginZip(raw []byte, dest string) error {
	bundle, err := zip.NewReader(bytes.NewReader(raw), int64(len(raw)))
	if err != nil {
		return fmt.Errorf("插件压缩包无效：%w", err)
	}
	parent := filepath.Dir(dest)
	if err := os.MkdirAll(parent, 0700); err != nil {
		return err
	}
	stage, err := os.MkdirTemp(parent, ".install-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(stage)
	seen := map[string]bool{}
	var total int64
	for _, entry := range bundle.File {
		// 有些打包器（如旧版 Compress-Archive）用反斜杠分隔，先统一成 / 再比对白名单。
		name := strings.ReplaceAll(entry.Name, "\\", "/")
		if entry.Mode().IsDir() || strings.HasSuffix(name, "/") {
			continue
		}
		limit := petPluginFileLimit(name)
		if limit == 0 || !entry.Mode().IsRegular() || seen[name] {
			return fmt.Errorf("插件包含有无效文件")
		}
		if entry.UncompressedSize64 > uint64(limit) {
			return fmt.Errorf("插件包含有无效文件")
		}
		total += int64(entry.UncompressedSize64)
		if total > petPluginMaxTree {
			return fmt.Errorf("插件包超过大小限制")
		}
		seen[name] = true
		in, err := entry.Open()
		if err != nil {
			return err
		}
		payload, err := readPetPluginBytes(in, limit)
		in.Close()
		if err != nil {
			return err
		}
		switch {
		case name == "manifest.json":
			if _, err := parsePetPluginManifest(payload); err != nil {
				return err
			}
		case strings.HasSuffix(name, ".dll"):
			if err := checkPluginBinary(payload); err != nil {
				return err
			}
		}
		target := filepath.Join(stage, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(target), 0700); err != nil {
			return err
		}
		if err := os.WriteFile(target, payload, 0700); err != nil {
			return err
		}
	}
	for _, name := range petPluginRequiredFiles {
		if !seen[name] {
			return fmt.Errorf("插件包缺少 %s", name)
		}
	}
	return MergePetPluginTree(stage, dest)
}

// MergePetPluginTree 把新包合并进在役目录，保留 enabled.ini 这类用户配置。
// 只覆盖有变化的文件；被游戏占用的运行时文件给出可读错误，模组脚本仍能更新。
func MergePetPluginTree(stage, dest string) error {
	if _, err := os.Stat(dest); os.IsNotExist(err) {
		if err := initDisabledEnabledINI(stage); err != nil {
			return err
		}
		return os.Rename(stage, dest)
	}
	if err := filepath.Walk(stage, func(path string, info os.FileInfo, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		rel, err := filepath.Rel(stage, path)
		if err != nil {
			return err
		}
		target := filepath.Join(dest, rel)
		if info.IsDir() {
			return os.MkdirAll(target, 0700)
		}
		if filepath.ToSlash(rel) == "runtime/enabled.ini" {
			return mergePetPluginEnabledINI(path, target)
		}
		if same, err := sameFileContent(path, target); err == nil && same {
			return nil
		}
		payload, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		if err := writePluginFileAtomic(target, payload, filepath.ToSlash(rel)); err != nil {
			return err
		}
		return nil
	}); err != nil {
		return err
	}
	// 新包里删掉的模组要从在役目录清掉，否则宿主下次扫目录还会把它加载起来。
	return prunePetPluginMods(stage, dest)
}

// initDisabledEnabledINI 在首次安装时把包内所有模组默认设为未启用（=0），
// 让用户开启总开关后再按需启用具体模组。
func initDisabledEnabledINI(stage string) error {
	modsDir := filepath.Join(stage, "runtime", "mods")
	entries, err := os.ReadDir(modsDir)
	if err != nil {
		return nil
	}
	var ids []string
	seen := map[string]bool{}
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		id := parseModIniIDFromFile(filepath.Join(modsDir, entry.Name(), "mod.ini"))
		if id == "" {
			id = entry.Name()
		}
		if !seen[id] {
			seen[id] = true
			ids = append(ids, id)
		}
	}
	if len(ids) == 0 {
		return nil
	}
	var b strings.Builder
	b.WriteString("[mods]\r\n")
	for _, id := range ids {
		b.WriteString(id + "=0\r\n")
	}
	return writePluginFileAtomic(filepath.Join(stage, "runtime", "enabled.ini"), []byte(b.String()), "runtime/enabled.ini")
}

func parseModIniIDFromFile(path string) string {
	raw, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	return parseModIniID(string(raw))
}

func writePluginFileAtomic(target string, payload []byte, relSlash string) error {
	if err := os.MkdirAll(filepath.Dir(target), 0700); err != nil {
		return err
	}
	tmp := target + ".new"
	if err := os.WriteFile(tmp, payload, 0700); err != nil {
		return err
	}
	if err := os.Rename(tmp, target); err != nil {
		_ = os.Remove(tmp)
		if isFileLocked(err) {
			return fmt.Errorf("游戏正在占用 %s，关掉游戏后再更新", relSlash)
		}
		return err
	}
	return nil
}

type enabledModEntry struct {
	key  string
	line string
}

func parseEnabledModEntries(raw string) []enabledModEntry {
	var entries []enabledModEntry
	inMods := false
	for _, line := range strings.Split(strings.ReplaceAll(raw, "\r\n", "\n"), "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, ";") || strings.HasPrefix(trimmed, "#") {
			continue
		}
		if strings.HasPrefix(trimmed, "[") && strings.HasSuffix(trimmed, "]") {
			inMods = strings.EqualFold(trimmed, "[mods]")
			continue
		}
		if !inMods {
			continue
		}
		eq := strings.IndexByte(trimmed, '=')
		if eq <= 0 {
			continue
		}
		key := strings.TrimSpace(trimmed[:eq])
		val := strings.TrimSpace(trimmed[eq+1:])
		if key != "" {
			entries = append(entries, enabledModEntry{key: key, line: key + "=" + val})
		}
	}
	return entries
}

// mergePetPluginEnabledINI 保留用户已有的模组开关配置，仅补齐新包中新增的模组默认条目。
func mergePetPluginEnabledINI(stagePath, target string) error {
	if _, err := os.Stat(target); os.IsNotExist(err) {
		payload, readErr := os.ReadFile(stagePath)
		if readErr != nil {
			return readErr
		}
		return writePluginFileAtomic(target, payload, "runtime/enabled.ini")
	} else if err != nil {
		return err
	}

	stageText, err := readTextFile(stagePath)
	if err != nil {
		return err
	}
	targetText, err := readTextFile(target)
	if err != nil {
		return err
	}

	existing := map[string]bool{}
	for _, entry := range parseEnabledModEntries(targetText) {
		existing[strings.ToLower(entry.key)] = true
	}
	var added []string
	for _, entry := range parseEnabledModEntries(stageText) {
		lower := strings.ToLower(entry.key)
		if !existing[lower] {
			existing[lower] = true
			added = append(added, entry.line)
		}
	}
	if len(added) == 0 {
		return nil
	}

	eol := "\r\n"
	if !strings.Contains(targetText, "\r\n") && strings.Contains(targetText, "\n") {
		eol = "\n"
	}
	lines := strings.Split(strings.ReplaceAll(targetText, "\r\n", "\n"), "\n")
	// 去掉末尾空行，方便确定插入位置并在最后统一补换行。
	for len(lines) > 0 && strings.TrimSpace(lines[len(lines)-1]) == "" {
		lines = lines[:len(lines)-1]
	}

	insertAt := -1
	inMods := false
	for i, line := range lines {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "[") && strings.HasSuffix(trimmed, "]") {
			if inMods {
				insertAt = i
				break
			}
			if strings.EqualFold(trimmed, "[mods]") {
				inMods = true
				insertAt = i + 1
			}
			continue
		}
		if inMods && trimmed != "" && !strings.HasPrefix(trimmed, ";") && !strings.HasPrefix(trimmed, "#") {
			insertAt = i + 1
		}
	}

	var out []string
	if insertAt >= 0 {
		out = append(out, lines[:insertAt]...)
		out = append(out, added...)
		out = append(out, lines[insertAt:]...)
	} else {
		out = append(out, lines...)
		out = append(out, "[mods]")
		out = append(out, added...)
	}
	merged := strings.Join(out, eol) + eol
	return writePluginFileAtomic(target, []byte(merged), "runtime/enabled.ini")
}

func prunePetPluginMods(stage, dest string) error {
	keep := map[string]bool{}
	entries, err := os.ReadDir(filepath.Join(stage, "runtime", "mods"))
	if err != nil {
		return nil
	}
	for _, entry := range entries {
		keep[strings.ToLower(entry.Name())] = true
	}
	liveMods := filepath.Join(dest, "runtime", "mods")
	liveEntries, err := os.ReadDir(liveMods)
	if err != nil {
		return nil
	}
	for _, entry := range liveEntries {
		if keep[strings.ToLower(entry.Name())] {
			continue
		}
		// 用户手动导入的外部模组带有标记，升级运行时包时不清理。
		if _, err := os.Stat(filepath.Join(liveMods, entry.Name(), PetPluginExternalMarker)); err == nil {
			continue
		}
		if err := os.RemoveAll(filepath.Join(liveMods, entry.Name())); err != nil {
			return err
		}
	}
	return nil
}

// InstallPetPluginLocalAuto 自动识别本地 .zip 是整套插件运行时还是单个外部模组并安装。
// 返回 isMod=true 时 result 为 modID；isMod=false 时 result 为新运行时的 sha256。
func InstallPetPluginLocalAuto(zipPath, root, currentDigest string) (isMod bool, result string, err error) {
	raw, err := readLocalZipBytes(zipPath)
	if err != nil {
		return false, "", err
	}
	bundle, err := zip.NewReader(bytes.NewReader(raw), int64(len(raw)))
	if err != nil {
		return false, "", fmt.Errorf("插件包不是有效的 zip 文件：%w", err)
	}
	hasManifest := false
	for _, entry := range bundle.File {
		name := strings.ReplaceAll(entry.Name, "\\", "/")
		if name == "manifest.json" {
			hasManifest = true
			break
		}
	}
	if hasManifest {
		sum := sha256.Sum256(raw)
		digest := hex.EncodeToString(sum[:])
		dest, err := PetPluginPackageDir(root, digest)
		if err != nil {
			return false, "", err
		}
		if err := InstallPetPluginZip(raw, dest); err != nil {
			return false, "", err
		}
		if err := os.WriteFile(filepath.Join(dest, ".digest"), []byte(digest), 0600); err != nil {
			return false, "", err
		}
		return false, digest, nil
	}
	if currentDigest == "" {
		return false, "", fmt.Errorf("请先安装插件运行时底座，再导入外部模组")
	}
	if _, _, err := InstalledPetPlugin(root, currentDigest); err != nil {
		return false, "", fmt.Errorf("请先安装完整插件运行时底座，再导入外部模组")
	}
	liveDir, err := PetPluginPackageDir(root, currentDigest)
	if err != nil {
		return false, "", err
	}
	modID, err := InstallPetPluginModZip(raw, liveDir)
	if err != nil {
		return false, "", err
	}
	return true, modID, nil
}

func readLocalZipBytes(zipPath string) ([]byte, error) {
	f, err := os.Open(zipPath)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return nil, err
	}
	if info.Size() > petPluginMaxZip {
		return nil, fmt.Errorf("插件包超过大小限制")
	}
	return readPetPluginBytes(f, petPluginMaxZip)
}

// InstallPetPluginModZip 将单个模组压缩包校验并安装到运行时的 runtime/mods/<mod_id>/ 目录。
func InstallPetPluginModZip(raw []byte, liveDir string) (string, error) {
	bundle, err := zip.NewReader(bytes.NewReader(raw), int64(len(raw)))
	if err != nil {
		return "", fmt.Errorf("模组包不是有效的 zip 文件：%w", err)
	}

	type modZipEntry struct {
		rel   string
		limit int64
		file  *zip.File
	}
	var rawNames []string
	var files []*zip.File
	for _, entry := range bundle.File {
		name := strings.ReplaceAll(entry.Name, "\\", "/")
		if entry.Mode().IsDir() || strings.HasSuffix(name, "/") {
			continue
		}
		if isPetPluginModJunkPath(name) {
			continue
		}
		if !entry.Mode().IsRegular() {
			return "", fmt.Errorf("模组文件不是普通文件：%s", name)
		}
		rawNames = append(rawNames, name)
		files = append(files, entry)
	}
	if len(files) == 0 {
		return "", fmt.Errorf("模组压缩包为空")
	}

	// 支持根目录直接放 mod.ini，或带一层 <mod_id>/ 目录。
	stripPrefix := ""
	hasRootModIni := false
	topDirs := map[string]bool{}
	for _, name := range rawNames {
		if strings.EqualFold(name, "mod.ini") {
			hasRootModIni = true
		}
		if idx := strings.IndexByte(name, '/'); idx > 0 {
			topDirs[name[:idx]] = true
		} else {
			topDirs[""] = true
		}
	}
	if !hasRootModIni && len(topDirs) == 1 {
		for dir := range topDirs {
			if dir != "" && isValidPetPluginModID(dir) {
				stripPrefix = dir + "/"
			}
		}
	}

	var entries []modZipEntry
	seen := map[string]bool{}
	var total int64
	var modIniPayload []byte
	modIniRel := ""
	hasLua := false
	for i, name := range rawNames {
		rel := strings.TrimPrefix(name, stripPrefix)
		if rel == "" || strings.HasPrefix(rel, "/") || strings.HasSuffix(rel, "/") {
			return "", fmt.Errorf("模组文件路径非法：%s", name)
		}
		parts := strings.Split(rel, "/")
		for _, part := range parts {
			if part == "" || part == "." || part == ".." {
				return "", fmt.Errorf("模组文件路径非法：%s", name)
			}
		}
		ext := strings.ToLower(path.Ext(rel))
		limit := petPluginModEntryLimit(rel)
		if limit == 0 {
			return "", fmt.Errorf("模组包含不支持的文件类型：%s", rel)
		}
		// Windows 文件系统不区分大小写，大小写不同的同名文件解压时会互相覆盖。
		seenKey := strings.ToLower(rel)
		if seen[seenKey] {
			return "", fmt.Errorf("模组包含重复或大小写冲突的文件：%s", rel)
		}
		if files[i].UncompressedSize64 > uint64(limit) {
			return "", fmt.Errorf("模组文件超过大小限制：%s（%d 字节，上限 %d 字节）", rel, files[i].UncompressedSize64, limit)
		}
		total += int64(files[i].UncompressedSize64)
		if total > petPluginMaxTree {
			return "", fmt.Errorf("模组包超过大小限制")
		}
		seen[seenKey] = true
		if seenKey == "mod.ini" {
			modIniRel = rel
		}
		if ext == ".lua" {
			hasLua = true
		}
		entries = append(entries, modZipEntry{rel: rel, limit: limit, file: files[i]})
	}
	if modIniRel == "" {
		return "", fmt.Errorf("模组缺少 mod.ini")
	}
	if !hasLua {
		return "", fmt.Errorf("模组缺少 Lua 脚本文件")
	}

	// 读取并解析 mod.ini 确定模组 ID
	for _, item := range entries {
		if item.rel != modIniRel {
			continue
		}
		in, err := item.file.Open()
		if err != nil {
			return "", fmt.Errorf("读取模组文件失败：%s：%w", item.rel, err)
		}
		modIniPayload, err = readPetPluginBytes(in, item.limit)
		in.Close()
		if err != nil {
			return "", fmt.Errorf("读取模组文件失败：%s：%w", item.rel, err)
		}
		break
	}
	modID := parseModIniID(string(modIniPayload))
	if modID == "" && stripPrefix != "" {
		modID = strings.TrimSuffix(stripPrefix, "/")
	}
	if !isValidPetPluginModID(modID) {
		return "", fmt.Errorf("模组 mod.ini 缺少有效 id")
	}

	modsRoot := filepath.Join(liveDir, "runtime", "mods")
	destModDir := filepath.Join(modsRoot, modID)
	if info, err := os.Stat(destModDir); err == nil && info.IsDir() {
		if _, markerErr := os.Stat(filepath.Join(destModDir, PetPluginExternalMarker)); os.IsNotExist(markerErr) {
			return "", fmt.Errorf("内置模组 %s 已存在，请通过「更新」升级插件运行时", modID)
		}
	}

	if err := os.MkdirAll(modsRoot, 0700); err != nil {
		return "", err
	}
	stage, err := os.MkdirTemp(modsRoot, ".mod-install-")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(stage)

	for _, item := range entries {
		in, err := item.file.Open()
		if err != nil {
			return "", fmt.Errorf("读取模组文件失败：%s：%w", item.rel, err)
		}
		payload, err := readPetPluginBytes(in, item.limit)
		in.Close()
		if err != nil {
			return "", fmt.Errorf("读取模组文件失败：%s：%w", item.rel, err)
		}
		target := filepath.Join(stage, filepath.FromSlash(item.rel))
		if err := os.MkdirAll(filepath.Dir(target), 0700); err != nil {
			return "", fmt.Errorf("写入模组文件失败：%s：%w", item.rel, err)
		}
		if err := os.WriteFile(target, payload, 0700); err != nil {
			return "", fmt.Errorf("写入模组文件失败：%s：%w", item.rel, err)
		}
	}
	if err := os.WriteFile(filepath.Join(stage, PetPluginExternalMarker), []byte("external\n"), 0600); err != nil {
		return "", err
	}
	if err := mergeModIniOptions(filepath.Join(destModDir, "mod.ini"), filepath.Join(stage, "mod.ini")); err != nil {
		return "", err
	}

	if _, err := os.Stat(destModDir); err == nil {
		backupDir, err := os.MkdirTemp(modsRoot, ".mod-backup-")
		if err != nil {
			return "", err
		}
		_ = os.RemoveAll(backupDir)
		if err := os.Rename(destModDir, backupDir); err != nil {
			if isFileLocked(err) {
				return "", fmt.Errorf("模组文件正在被占用，请关闭游戏后再导入")
			}
			return "", err
		}
		if err := os.Rename(stage, destModDir); err != nil {
			_ = os.Rename(backupDir, destModDir)
			return "", err
		}
		_ = os.RemoveAll(backupDir)
		return modID, nil
	} else if !os.IsNotExist(err) {
		return "", err
	}
	if err := os.Rename(stage, destModDir); err != nil {
		return "", err
	}
	return modID, nil
}

func parseModIniID(raw string) string {
	for _, line := range strings.Split(strings.ReplaceAll(raw, "\r\n", "\n"), "\n") {
		line = strings.TrimSpace(strings.TrimPrefix(line, "\ufeff"))
		if line == "" || strings.HasPrefix(line, "[") || strings.HasPrefix(line, ";") || strings.HasPrefix(line, "#") {
			continue
		}
		k, v, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		if strings.EqualFold(strings.TrimSpace(k), "id") {
			return strings.TrimSpace(v)
		}
	}
	return ""
}

func parseModIniOptions(raw string) map[string]string {
	opts := map[string]string{}
	inOptions := false
	for _, line := range strings.Split(strings.ReplaceAll(raw, "\r\n", "\n"), "\n") {
		trimmed := strings.TrimSpace(strings.TrimPrefix(line, "\ufeff"))
		if strings.HasPrefix(trimmed, "[") && strings.HasSuffix(trimmed, "]") {
			inOptions = strings.EqualFold(trimmed, "[options]")
			continue
		}
		if !inOptions || trimmed == "" || strings.HasPrefix(trimmed, ";") || strings.HasPrefix(trimmed, "#") {
			continue
		}
		k, v, ok := strings.Cut(trimmed, "=")
		if !ok {
			continue
		}
		key := strings.TrimSpace(k)
		if key != "" {
			opts[strings.ToLower(key)] = strings.TrimSpace(v)
		}
	}
	return opts
}

// mergeModIniOptions 覆盖安装外部模组时，将旧 mod.ini 的 [options] 配置保留到新 mod.ini 中。
func mergeModIniOptions(oldModIniPath, newModIniPath string) error {
	oldText, err := readTextFile(oldModIniPath)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	oldOpts := parseModIniOptions(oldText)
	if len(oldOpts) == 0 {
		return nil
	}
	newRaw, err := os.ReadFile(newModIniPath)
	if err != nil {
		return err
	}
	newText := strings.ReplaceAll(string(newRaw), "\r\n", "\n")
	eol := "\r\n"
	if !bytes.Contains(newRaw, []byte("\r\n")) && bytes.Contains(newRaw, []byte("\n")) {
		eol = "\n"
	}
	lines := strings.Split(newText, "\n")
	inOptions := false
	changed := false
	for i, line := range lines {
		trimmed := strings.TrimSpace(strings.TrimPrefix(line, "\ufeff"))
		if strings.HasPrefix(trimmed, "[") && strings.HasSuffix(trimmed, "]") {
			inOptions = strings.EqualFold(trimmed, "[options]")
			continue
		}
		if !inOptions || trimmed == "" || strings.HasPrefix(trimmed, ";") || strings.HasPrefix(trimmed, "#") {
			continue
		}
		k, _, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		keyClean := strings.TrimSpace(strings.TrimPrefix(k, "\ufeff"))
		if oldVal, exists := oldOpts[strings.ToLower(keyClean)]; exists {
			lines[i] = k + "=" + oldVal
			changed = true
		}
	}
	if !changed {
		return nil
	}
	return os.WriteFile(newModIniPath, []byte(strings.Join(lines, eol)), 0700)
}

func sameFileContent(left, right string) (bool, error) {
	a, err := os.ReadFile(left)
	if err != nil {
		return false, err
	}
	b, err := os.ReadFile(right)
	if err != nil {
		return false, err
	}
	return bytes.Equal(a, b), nil
}

func isFileLocked(err error) bool {
	if errors.Is(err, syscall.Errno(32)) || errors.Is(err, syscall.Errno(5)) {
		return true
	}
	text := strings.ToLower(err.Error())
	return strings.Contains(text, "being used by another process") || strings.Contains(text, "另一个程序正在使用")
}

// checkPluginBinary 确认包里的 DLL 与本机架构一致。
func checkPluginBinary(payload []byte) error {
	exe, err := pe.NewFile(bytes.NewReader(payload))
	if err != nil {
		return fmt.Errorf("插件入口不是有效的 Windows 程序")
	}
	machine := exe.Machine
	exe.Close()
	want := map[string]uint16{"amd64": pe.IMAGE_FILE_MACHINE_AMD64, "arm64": pe.IMAGE_FILE_MACHINE_ARM64, "386": pe.IMAGE_FILE_MACHINE_I386}
	if machine != want[runtime.GOARCH] {
		return fmt.Errorf("插件与当前系统架构不兼容")
	}
	return nil
}

// PetPluginSnapshot 是插件一次刷新带回的全部数据：奇波与家园/道具。
type PetPluginSnapshot struct {
	Pets             *data.NativePetExport
	Inventory        *data.NativeInventory
	PartialInventory bool
	Unchanged        bool
	// 原始载荷保留下来，写缓存时原样落盘，重启后按同一套解析读回。
	PetsRaw      json.RawMessage
	InventoryRaw json.RawMessage
}

func ReadPetPluginSnapshot(entry string) (*PetPluginSnapshot, error) {
	return ReadPetPluginSnapshotWithScope(entry, "")
}

func ReadPetPluginSnapshotWithScope(entry, scope string) (*PetPluginSnapshot, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, entry)
	cmd.Dir = filepath.Dir(entry)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	reqBytes, _ := json.Marshal(struct {
		Protocol int    `json:"protocol_version"`
		Command  string `json:"command"`
		Scope    string `json:"scope,omitempty"`
	}{
		Protocol: petPluginProtocol,
		Command:  "read_pets",
		Scope:    scope,
	})
	cmd.Stdin = bytes.NewReader(append(reqBytes, '\n'))
	cmd.WaitDelay = time.Second
	var out PetPluginOutput
	cmd.Stdout = &out
	waitErr := cmd.Run()
	if ctx.Err() == context.DeadlineExceeded {
		return nil, fmt.Errorf("插件读取超时")
	}
	if waitErr != nil {
		return nil, waitErr
	}
	var response struct {
		Protocol  int             `json:"protocol_version"`
		Pets      json.RawMessage `json:"pets_export"`
		Inventory json.RawMessage `json:"inventory"`
		Unchanged bool            `json:"unchanged"`
		Error     string          `json:"error"`
		State     string          `json:"state"`
	}
	if err := json.Unmarshal(out.Bytes(), &response); err != nil || response.Protocol != petPluginProtocol {
		return nil, fmt.Errorf("插件响应无效或协议版本不兼容")
	}
	if response.State == "waiting_runtime" {
		return nil, wrapPetPluginWaitingRuntime(response.Error)
	}
	if response.Error != "" {
		return nil, fmt.Errorf("插件读取失败：%s", response.Error)
	}
	if response.Unchanged {
		return &PetPluginSnapshot{Unchanged: true}, nil
	}
	hasPets := len(response.Pets) > 0 && response.Pets[0] == '{'
	hasInv := len(response.Inventory) > 0 && response.Inventory[0] == '{'
	if !hasPets && !hasInv {
		return nil, fmt.Errorf("插件没有返回奇波快照")
	}
	snapshot := &PetPluginSnapshot{}
	if hasPets {
		pets, err := data.ParseNativePetsRaw(response.Pets)
		if err != nil {
			return nil, err
		}
		snapshot.Pets = pets
		snapshot.PetsRaw = response.Pets
	}
	// 家园/道具（或轻量体力/周常状态包）是附带载荷：解析失败不影响奇波刷新。
	if hasInv {
		var meta struct {
			PartialStatus bool `json:"partial_status"`
		}
		_ = json.Unmarshal(response.Inventory, &meta)
		if inventory, invErr := data.ParseNativeInventoryRaw(response.Inventory); invErr == nil {
			snapshot.Inventory = inventory
			snapshot.InventoryRaw = response.Inventory
			snapshot.PartialInventory = meta.PartialStatus
		} else if !hasPets {
			return nil, invErr
		}
	}
	return snapshot, nil
}

// petPluginCachePath 是上次成功采集的快照，小玉重启后先用它，避免退回更旧的本地 JSON。
func petPluginCachePath() (string, error) {
	root := config.ConfigRoot()
	if root == "" {
		return "", errors.New("无法定位本机数据目录")
	}
	return filepath.Join(root, "plugins", "pets", "snapshot.json"), nil
}

type petPluginCacheFile struct {
	SavedAt   string          `json:"saved_at"`
	Pets      json.RawMessage `json:"pets_export"`
	Inventory json.RawMessage `json:"inventory,omitempty"`
}

// MergePartialInventory 将轻量状态包（partial_status）中的增量状态段合并进 base，
// 并返回本次更新的 JSON 字段映射（供磁盘快照缓存写回）。
// 磁盘快照缓存与 UI 内存态共用此唯一实现，后续新增增量状态段只需维护这一处。
func MergePartialInventory(base, partial *data.NativeInventory) map[string]any {
	if base == nil || partial == nil {
		return nil
	}
	updated := make(map[string]any, 3)
	if partial.Stamina != nil {
		st := *partial.Stamina
		// 轻量状态包不扫背包，droplet_expire_at 为 0 时保留上次全量采到的水滴过期时间。
		if st.DropletExpireAt == 0 && base.Stamina != nil {
			st.DropletExpireAt = base.Stamina.DropletExpireAt
		}
		base.Stamina = &st
		updated["stamina"] = base.Stamina
	}
	if partial.Weekly != nil {
		wk := *partial.Weekly
		if wk.NebulaObtainCount != nil {
			v := *wk.NebulaObtainCount
			wk.NebulaObtainCount = &v
		}
		if wk.VelvetObtainCount != nil {
			v := *wk.VelvetObtainCount
			wk.VelvetObtainCount = &v
		}
		base.Weekly = &wk
		updated["weekly"] = base.Weekly
	}
	if partial.Currencies != nil {
		cur := *partial.Currencies
		base.Currencies = &cur
		updated["currencies"] = base.Currencies
	}
	return updated
}

func mergePartialInventoryRaw(prevRaw, partialRaw json.RawMessage) json.RawMessage {
	if len(prevRaw) == 0 || prevRaw[0] != '{' {
		return partialRaw
	}
	var baseMap map[string]json.RawMessage
	var baseInv, patchInv data.NativeInventory
	if json.Unmarshal(prevRaw, &baseMap) != nil ||
		json.Unmarshal(prevRaw, &baseInv) != nil ||
		json.Unmarshal(partialRaw, &patchInv) != nil {
		return prevRaw
	}
	for key, val := range MergePartialInventory(&baseInv, &patchInv) {
		if raw, err := json.Marshal(val); err == nil {
			baseMap[key] = raw
		}
	}
	merged, err := json.Marshal(baseMap)
	if err != nil {
		return prevRaw
	}
	return merged
}

func WritePetPluginCache(snapshot *PetPluginSnapshot, savedAt time.Time) error {
	path, err := petPluginCachePath()
	if err != nil {
		return err
	}
	var prev *PetPluginSnapshot
	if len(snapshot.PetsRaw) == 0 || len(snapshot.InventoryRaw) == 0 || snapshot.PartialInventory {
		if p, _, ok := ReadPetPluginCache(); ok && p != nil {
			prev = p
		}
	}
	petsRaw := snapshot.PetsRaw
	if len(petsRaw) == 0 && prev != nil {
		petsRaw = prev.PetsRaw
	}
	if len(petsRaw) == 0 {
		return errors.New("快照为空")
	}
	invRaw := snapshot.InventoryRaw
	if snapshot.PartialInventory {
		if prev != nil && len(prev.InventoryRaw) > 0 {
			invRaw = mergePartialInventoryRaw(prev.InventoryRaw, snapshot.InventoryRaw)
		} else {
			// 没有全量底包时绝不把半残的状态包落盘，避免重启后误当成空仓库。
			invRaw = nil
		}
	} else if len(invRaw) == 0 && prev != nil {
		invRaw = prev.InventoryRaw
	}
	payload, err := json.Marshal(petPluginCacheFile{
		SavedAt:   savedAt.Format(time.RFC3339),
		Pets:      petsRaw,
		Inventory: invRaw,
	})
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return err
	}
	return os.WriteFile(path, payload, 0600)
}

// ReadPetPluginCache 读取上次的插件快照；文件不存在或内容失效时返回 false。
func ReadPetPluginCache() (*PetPluginSnapshot, time.Time, bool) {
	path, err := petPluginCachePath()
	if err != nil {
		return nil, time.Time{}, false
	}
	raw, err := os.ReadFile(path)
	if err != nil || len(raw) > 32<<20 {
		return nil, time.Time{}, false
	}
	var file petPluginCacheFile
	if json.Unmarshal(raw, &file) != nil || len(file.Pets) == 0 || file.Pets[0] != '{' {
		return nil, time.Time{}, false
	}
	pets, err := data.ParseNativePetsRaw(file.Pets)
	if err != nil {
		return nil, time.Time{}, false
	}
	snapshot := &PetPluginSnapshot{Pets: pets, PetsRaw: file.Pets}
	if len(file.Inventory) > 0 && file.Inventory[0] == '{' {
		if inventory, invErr := data.ParseNativeInventoryRaw(file.Inventory); invErr == nil {
			snapshot.Inventory = inventory
			snapshot.InventoryRaw = file.Inventory
		}
	}
	savedAt, _ := time.Parse(time.RFC3339, file.SavedAt)
	return snapshot, savedAt, true
}

type PetPluginOutput struct{ bytes.Buffer }

func (out *PetPluginOutput) Write(data []byte) (int, error) {
	if len(data) > (16<<20)-out.Len() {
		return 0, fmt.Errorf("插件响应超过大小限制")
	}
	return out.Buffer.Write(data)
}
