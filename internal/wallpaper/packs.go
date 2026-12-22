package wallpaper

import (
	"archive/zip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"kogyokubox/internal/netproxy"
	"kogyokubox/internal/wallpaper/engine"
)

const (
	// DefaultWallpaperRepo 是小玉壁纸包与渲染引擎 Release 仓库地址。
	DefaultWallpaperRepo = "https://github.com/kato-megumi-0923/KogyokuBox-Wallpapers"
	// DefaultManifestTag 是初始壁纸发布 Tag（作为 latest 回退）。
	DefaultManifestTag = "wallpapers-v1.0.0"

	installedStateFileName = "_installed.json"
)

// DefaultManifestURLs 按优先级列出拉取 manifest.json 的候选地址。
var DefaultManifestURLs = []string{
	DefaultWallpaperRepo + "/releases/latest/download/manifest.json",
	DefaultWallpaperRepo + "/releases/download/" + DefaultManifestTag + "/manifest.json",
}

// Manifest 描述 GitHub Release 发布的壁纸包与引擎清单。
type Manifest struct {
	Schema      int               `json:"schema"`
	Version     string            `json:"version"`
	ReleaseTag  string            `json:"releaseTag"`
	UpdatedAt   string            `json:"updatedAt"`
	Repository  string            `json:"repository"`
	ManifestURL string            `json:"manifestUrl"`
	Engines     []EngineAssetInfo `json:"engines,omitempty"`
	Packs       []PackInfo        `json:"packs"`
}

// EngineAssetInfo 描述单个渲染引擎 DLL 的远端发布信息（可选字段，未列出时按约定文件名拼接 Release URL）。
type EngineAssetInfo struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	FileName    string `json:"fileName"`
	Asset       string `json:"asset,omitempty"`
	URL         string `json:"url"`
	SizeBytes   int64  `json:"sizeBytes,omitempty"`
	SHA256      string `json:"sha256,omitempty"`
	Version     string `json:"version,omitempty"`
	Description string `json:"description,omitempty"`
}

// PackInfo 描述清单中的单个壁纸包。
type PackInfo struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Category    string `json:"category"` // dynamic | static | video
	Version     string `json:"version"`
	Description string `json:"description"`
	Asset       string `json:"asset"`
	URL         string `json:"url"`
	SizeBytes   int64  `json:"sizeBytes"`
	SHA256      string `json:"sha256"`
	FileCount   int    `json:"fileCount"`
	Count       int    `json:"count"`
	CountUnit   string `json:"countUnit"`
	Root        string `json:"root"`
}

// IsVideoPack 返回该壁纸包是否为暂未开放的视频壁纸包。
func (p PackInfo) IsVideoPack() bool {
	return strings.EqualFold(strings.TrimSpace(p.Category), "video")
}

// InstalledPack 记录本地已安装的壁纸包状态。
type InstalledPack struct {
	ID          string `json:"id"`
	Version     string `json:"version"`
	Root        string `json:"root"`
	InstalledAt string `json:"installedAt"`
	SizeBytes   int64  `json:"sizeBytes,omitempty"`
}

// InstalledState 持久化在 %LOCALAPPDATA%\KogyokuBox\wallpapers\_installed.json。
type InstalledState struct {
	Packs map[string]InstalledPack `json:"packs"`
}

// DownloadProgress 描述下载/校验/解压阶段的实时进度。
type DownloadProgress struct {
	Stage      string // downloading | verifying | extracting | done
	Downloaded int64
	Total      int64
	Percent    float64
	Message    string
}

// EngineStatus 描述本地单个渲染引擎 DLL 的就绪状态。
type EngineStatus struct {
	DLLName     string
	Label       string
	Description string
	Installed   bool
	Path        string
	Optional    bool
}

// AllEngineStatuses 返回三大渲染引擎 DLL 的当前安装状态。
func AllEngineStatuses() []EngineStatus {
	l2dPath, l2dOK := engine.FindLive2DPluginDLL()
	spinePath, spineOK := engine.FindSpinePluginDLL()
	imgPath, imgOK := engine.FindImagePluginDLL()
	return []EngineStatus{
		{
			DLLName:     engine.Live2DPluginDLLName,
			Label:       "Live2D 渲染引擎",
			Description: "用于播放 Live2D (.model3.json) 动态壁纸",
			Installed:   l2dOK,
			Path:        l2dPath,
		},
		{
			DLLName:     engine.SpinePluginDLLName,
			Label:       "Spine 4.2 渲染引擎",
			Description: "用于播放 Spine (.skel / .atlas) 动态壁纸与动态立绘",
			Installed:   spineOK,
			Path:        spinePath,
		},
		{
			DLLName:     engine.ImagePluginDLLName,
			Label:       "GPU 静态图引擎",
			Description: "可选硬件加速静态图后端（缺失时自动使用内置 GDI 渲染）",
			Installed:   imgOK,
			Path:        imgPath,
			Optional:    true,
		},
	}
}

// FetchManifest 从 GitHub Release（自动经由 netproxy 镜像与代理）拉取壁纸清单。
func FetchManifest(ctx context.Context) (*Manifest, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	client := netproxy.HTTPClient(25 * time.Second)
	var lastErr error
	for _, rawURL := range DefaultManifestURLs {
		var parsed Manifest
		err := netproxy.FetchWithMirror(client, rawURL, func(targetURL string) (*http.Request, error) {
			req, err := http.NewRequestWithContext(ctx, http.MethodGet, targetURL, nil)
			if err != nil {
				return nil, err
			}
			req.Header.Set("Accept", "application/json")
			return req, nil
		}, func(resp *http.Response, _ string) error {
			if resp.StatusCode != http.StatusOK {
				return fmt.Errorf("HTTP %d", resp.StatusCode)
			}
			body, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
			if err != nil {
				return err
			}
			if err := json.Unmarshal(body, &parsed); err != nil {
				return fmt.Errorf("解析 manifest.json 失败: %w", err)
			}
			if len(parsed.Packs) == 0 {
				return errors.New("manifest.json 中未包含壁纸包列表")
			}
			return nil
		})
		if err == nil {
			return &parsed, nil
		}
		lastErr = err
	}
	if lastErr == nil {
		lastErr = errors.New("拉取壁纸清单失败")
	}
	return nil, lastErr
}

// ResolveEngineDownloadURL 解析引擎 DLL 的远端下载地址与可选 SHA-256。
func ResolveEngineDownloadURL(manifest *Manifest, dllName string) (downloadURL, expectedSHA string) {
	if manifest != nil {
		for _, item := range manifest.Engines {
			if strings.EqualFold(strings.TrimSpace(item.FileName), dllName) ||
				strings.EqualFold(strings.TrimSpace(item.Asset), dllName) {
				if strings.TrimSpace(item.URL) != "" {
					return strings.TrimSpace(item.URL), strings.TrimSpace(item.SHA256)
				}
			}
		}
		repo := strings.TrimRight(strings.TrimSpace(manifest.Repository), "/")
		if repo == "" {
			repo = DefaultWallpaperRepo
		}
		if tag := strings.TrimSpace(manifest.ReleaseTag); tag != "" {
			return repo + "/releases/download/" + tag + "/" + dllName, ""
		}
	}
	return DefaultWallpaperRepo + "/releases/latest/download/" + dllName, ""
}

// DownloadEngineDLL 从 Release 下载指定渲染引擎 DLL 到 %LOCALAPPDATA%\KogyokuBox\wallpapers\_engines\。
func DownloadEngineDLL(ctx context.Context, manifest *Manifest, dllName string, onProgress func(DownloadProgress)) (string, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	enginesDir := engine.DefaultEnginesDir()
	if err := os.MkdirAll(enginesDir, 0o755); err != nil {
		return "", fmt.Errorf("创建引擎目录失败: %w", err)
	}

	rawURL, expectedSHA := ResolveEngineDownloadURL(manifest, dllName)
	destPath := filepath.Join(enginesDir, dllName)
	partPath := destPath + ".part"

	gotSHA, err := downloadFileWithProgress(ctx, rawURL, partPath, 0, onProgress)
	if err != nil {
		_ = os.Remove(partPath)
		return "", err
	}
	if expectedSHA != "" && !strings.EqualFold(gotSHA, expectedSHA) {
		_ = os.Remove(partPath)
		return "", fmt.Errorf("%s SHA-256 校验失败", dllName)
	}
	_ = os.Remove(destPath)
	if err := os.Rename(partPath, destPath); err != nil {
		_ = os.Remove(partPath)
		return "", fmt.Errorf("保存引擎文件失败: %w", err)
	}
	if onProgress != nil {
		onProgress(DownloadProgress{Stage: "done", Percent: 100, Message: dllName + " 已就绪"})
	}
	return destPath, nil
}

// LoadInstalledPacks 读取本地已安装的壁纸包记录。
func LoadInstalledPacks(root string) InstalledState {
	state := InstalledState{Packs: make(map[string]InstalledPack)}
	if strings.TrimSpace(root) == "" {
		root = DefaultWallpapersDir()
	}
	raw, err := os.ReadFile(filepath.Join(root, installedStateFileName))
	if err != nil {
		return state
	}
	if err := json.Unmarshal(raw, &state); err != nil || state.Packs == nil {
		state.Packs = make(map[string]InstalledPack)
	}
	return state
}

// SaveInstalledPacks 持久化本地已安装的壁纸包记录。
func SaveInstalledPacks(root string, state InstalledState) error {
	if strings.TrimSpace(root) == "" {
		root = DefaultWallpapersDir()
	}
	if err := os.MkdirAll(root, 0o755); err != nil {
		return err
	}
	if state.Packs == nil {
		state.Packs = make(map[string]InstalledPack)
	}
	data, err := json.MarshalIndent(state, "", "  ")
	if err != nil {
		return err
	}
	tmp := filepath.Join(root, installedStateFileName+".tmp")
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, filepath.Join(root, installedStateFileName))
}

// DownloadAndInstallPack 下载壁纸包、校验 SHA-256 并安全解压到托管壁纸库目录。
func DownloadAndInstallPack(ctx context.Context, root string, pack PackInfo, onProgress func(DownloadProgress)) error {
	if ctx == nil {
		ctx = context.Background()
	}
	if pack.IsVideoPack() {
		return errors.New("暂不支持视频壁纸，后续版本开放")
	}
	if strings.TrimSpace(pack.URL) == "" {
		return errors.New("壁纸包下载地址为空")
	}
	if strings.TrimSpace(root) == "" {
		root = DefaultWallpapersDir()
	}
	if err := os.MkdirAll(root, 0o755); err != nil {
		return fmt.Errorf("创建壁纸库目录失败: %w", err)
	}

	tmpDir := filepath.Join(root, "_downloads")
	if err := os.MkdirAll(tmpDir, 0o755); err != nil {
		return fmt.Errorf("创建临时下载目录失败: %w", err)
	}
	partPath := filepath.Join(tmpDir, pack.ID+".zip.part")
	defer func() {
		_ = os.Remove(partPath)
	}()

	gotSHA, err := downloadFileWithProgress(ctx, pack.URL, partPath, pack.SizeBytes, onProgress)
	if err != nil {
		return err
	}

	if onProgress != nil {
		onProgress(DownloadProgress{Stage: "verifying", Percent: 100, Message: "正在校验文件完整性..."})
	}
	if expected := strings.TrimSpace(pack.SHA256); expected != "" && !strings.EqualFold(gotSHA, expected) {
		return fmt.Errorf("壁纸包 %s 校验失败，请重试", pack.Name)
	}

	if onProgress != nil {
		onProgress(DownloadProgress{Stage: "extracting", Percent: 100, Message: "正在解压壁纸资源..."})
	}
	if err := extractPackZip(partPath, root, pack.Root); err != nil {
		return err
	}

	state := LoadInstalledPacks(root)
	state.Packs[pack.ID] = InstalledPack{
		ID:          pack.ID,
		Version:     pack.Version,
		Root:        pack.Root,
		InstalledAt: time.Now().Format(time.RFC3339),
		SizeBytes:   pack.SizeBytes,
	}
	if err := SaveInstalledPacks(root, state); err != nil {
		return fmt.Errorf("写入壁纸包状态失败: %w", err)
	}

	if onProgress != nil {
		onProgress(DownloadProgress{Stage: "done", Percent: 100, Message: "安装完成"})
	}
	return nil
}

// UninstallPack 卸载指定壁纸包并移除其对应目录。
func UninstallPack(root string, pack PackInfo) error {
	if strings.TrimSpace(root) == "" {
		root = DefaultWallpapersDir()
	}
	relRoot := strings.TrimSpace(pack.Root)
	if relRoot != "" {
		targetDir := filepath.Clean(filepath.Join(root, filepath.FromSlash(relRoot)))
		cleanRoot := filepath.Clean(root)
		rel, err := filepath.Rel(cleanRoot, targetDir)
		if err == nil && rel != "." && rel != "" && !strings.HasPrefix(rel, "..") {
			if err := os.RemoveAll(targetDir); err != nil {
				return fmt.Errorf("清理壁纸包目录失败: %w", err)
			}
		}
	}

	state := LoadInstalledPacks(root)
	delete(state.Packs, pack.ID)
	return SaveInstalledPacks(root, state)
}

func downloadFileWithProgress(
	ctx context.Context,
	rawURL string,
	destPath string,
	hintTotal int64,
	onProgress func(DownloadProgress),
) (string, error) {
	// 下载大包时不设整体 client.Timeout，改由 ctx 控制取消。
	client := netproxy.HTTPClient(0)
	var finalHash string

	err := netproxy.FetchWithMirror(client, rawURL, func(targetURL string) (*http.Request, error) {
		return http.NewRequestWithContext(ctx, http.MethodGet, targetURL, nil)
	}, func(resp *http.Response, _ string) error {
		if resp.StatusCode != http.StatusOK {
			return fmt.Errorf("下载失败（HTTP %d）", resp.StatusCode)
		}
		f, err := os.Create(destPath)
		if err != nil {
			return err
		}
		total := resp.ContentLength
		if total <= 0 {
			total = hintTotal
		}
		hasher := sha256.New()
		buf := make([]byte, 64*1024)
		var downloaded int64
		lastReport := time.Time{}

		for {
			if err := ctx.Err(); err != nil {
				_ = f.Close()
				return err
			}
			n, readErr := resp.Body.Read(buf)
			if n > 0 {
				if _, werr := f.Write(buf[:n]); werr != nil {
					_ = f.Close()
					return werr
				}
				_, _ = hasher.Write(buf[:n])
				downloaded += int64(n)
				if onProgress != nil && time.Since(lastReport) >= 120*time.Millisecond {
					lastReport = time.Now()
					pct := 0.0
					if total > 0 {
						pct = float64(downloaded) * 100 / float64(total)
						if pct > 100 {
							pct = 100
						}
					}
					onProgress(DownloadProgress{
						Stage:      "downloading",
						Downloaded: downloaded,
						Total:      total,
						Percent:    pct,
						Message:    fmt.Sprintf("已下载 %s / %s", FormatBytes(downloaded), FormatBytes(total)),
					})
				}
			}
			if readErr == io.EOF {
				break
			}
			if readErr != nil {
				_ = f.Close()
				return readErr
			}
		}
		if err := f.Close(); err != nil {
			return err
		}
		finalHash = hex.EncodeToString(hasher.Sum(nil))
		return nil
	})
	if err != nil {
		return "", err
	}
	return finalHash, nil
}

func extractPackZip(zipPath, root, packRoot string) error {
	zr, err := zip.OpenReader(zipPath)
	if err != nil {
		return fmt.Errorf("打开壁纸压缩包失败: %w", err)
	}
	defer func() {
		_ = zr.Close()
	}()

	cleanRoot := filepath.Clean(root)
	normPackRoot := strings.Trim(filepath.ToSlash(strings.TrimSpace(packRoot)), "/")

	// 检测 zip 内部是否已经带有 packRoot 前缀；若没有则解压到 root/packRoot 下。
	extractBase := cleanRoot
	if normPackRoot != "" && !zipHasPrefix(zr.File, normPackRoot) {
		extractBase = filepath.Clean(filepath.Join(cleanRoot, filepath.FromSlash(normPackRoot)))
	}

	for _, f := range zr.File {
		relName := filepath.Clean(filepath.FromSlash(f.Name))
		if relName == "." || relName == "" || filepath.IsAbs(relName) || strings.HasPrefix(relName, "..") {
			continue
		}
		targetPath := filepath.Clean(filepath.Join(extractBase, relName))
		rel, err := filepath.Rel(cleanRoot, targetPath)
		if err != nil || strings.HasPrefix(rel, "..") {
			return fmt.Errorf("压缩包包含非法路径: %s", f.Name)
		}

		if f.FileInfo().IsDir() {
			if err := os.MkdirAll(targetPath, 0o755); err != nil {
				return err
			}
			continue
		}
		if err := os.MkdirAll(filepath.Dir(targetPath), 0o755); err != nil {
			return err
		}
		rc, err := f.Open()
		if err != nil {
			return err
		}
		out, err := os.OpenFile(targetPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
		if err != nil {
			_ = rc.Close()
			return err
		}
		_, copyErr := io.Copy(out, rc)
		closeErr := out.Close()
		_ = rc.Close()
		if copyErr != nil {
			return copyErr
		}
		if closeErr != nil {
			return closeErr
		}
	}
	return nil
}

func zipHasPrefix(files []*zip.File, prefix string) bool {
	if prefix == "" || len(files) == 0 {
		return false
	}
	prefixSlash := prefix + "/"
	checked := 0
	for _, f := range files {
		name := strings.TrimLeft(filepath.ToSlash(f.Name), "/")
		if name == "" {
			continue
		}
		checked++
		if name == prefix || strings.HasPrefix(name, prefixSlash) {
			return true
		}
		if checked >= 5 {
			break
		}
	}
	return false
}

// FormatBytes 将字节数格式化为易读字符串（MB / GB）。
func FormatBytes(n int64) string {
	if n <= 0 {
		return "0 B"
	}
	const (
		kb = 1024.0
		mb = kb * 1024
		gb = mb * 1024
	)
	v := float64(n)
	switch {
	case v >= gb:
		return fmt.Sprintf("%.2f GB", v/gb)
	case v >= mb:
		return fmt.Sprintf("%.1f MB", v/mb)
	case v >= kb:
		return fmt.Sprintf("%.1f KB", v/kb)
	default:
		return fmt.Sprintf("%d B", n)
	}
}
