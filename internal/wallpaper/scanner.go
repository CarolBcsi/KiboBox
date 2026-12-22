package wallpaper

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"kogyokubox/internal/config"
)

// WallpaperKind 表示壁纸场景类型。
type WallpaperKind string

const (
	// KindBuiltin 是内置测试场景。
	KindBuiltin WallpaperKind = "builtin"
	// KindLive2D 是 Live2D 模型目录。
	KindLive2D WallpaperKind = "live2d"
	// KindSpine 是 Spine 模型目录。
	KindSpine WallpaperKind = "spine"
	// KindImage 是静态图片壁纸文件。
	KindImage WallpaperKind = "image"
)

const (
	// BuiltinSceneID 是内置极光测试场景 ID。
	BuiltinSceneID = "builtin-aurora"
	// BuiltinSceneName 是内置极光测试场景名称。
	BuiltinSceneName = "极光脉冲 · 内置场景"
	// BuiltinSceneNote 是内置测试场景说明。
	BuiltinSceneNote = "纯 Go GDI 双缓冲场景"
	// Live2DNote 是 Live2D 场景的说明。
	Live2DNote = "Live2D 动态"
	// SpineNote 是 Spine 场景的说明。
	SpineNote = "Spine 4.2 动态"
	// ImageNote 是静态图片壁纸的说明。
	ImageNote = "静态图片"
	// MaxScanDepth 是素材目录递归扫描的最大深度（root 为深度 0）。
	MaxScanDepth = 6
)

// WallpaperItem 描述一个可选的壁纸场景条目。
type WallpaperItem struct {
	ID          string        `json:"id"`
	Name        string        `json:"name"`
	Kind        WallpaperKind `json:"kind"`
	Folder      string        `json:"folder,omitempty"`
	Dir         string        `json:"dir,omitempty"`
	EntryPath   string        `json:"entry_path,omitempty"`
	PreviewPath string        `json:"preview_path,omitempty"`
	Supported   bool          `json:"supported"`
	Note        string        `json:"note,omitempty"`
}

// DefaultWallpapersDir 返回小玉工具箱托管壁纸库根目录（%LOCALAPPDATA%\KogyokuBox\wallpapers）。
func DefaultWallpapersDir() string {
	return filepath.Join(config.ConfigRoot(), "wallpapers")
}

// BuiltinItem 返回内置极光场景。
func BuiltinItem() WallpaperItem {
	return WallpaperItem{
		ID:        BuiltinSceneID,
		Name:      BuiltinSceneName,
		Kind:      KindBuiltin,
		Folder:    "内置",
		Supported: true,
		Note:      BuiltinSceneNote,
	}
}

// ScanWallpaperDirs 合并扫描多个壁纸目录（只读），自动按 EntryPath 去重并稳定排序。
func ScanWallpaperDirs(roots ...string) ([]WallpaperItem, error) {
	seenPath := make(map[string]struct{})
	seenID := make(map[string]struct{})
	merged := make([]WallpaperItem, 0, 64)
	var firstErr error

	for _, rawRoot := range roots {
		root := strings.TrimSpace(rawRoot)
		if root == "" {
			continue
		}
		items, err := ScanWallpaperDir(root)
		if err != nil && firstErr == nil {
			firstErr = err
		}
		for _, item := range items {
			key := strings.ToLower(filepath.Clean(item.EntryPath))
			if key != "" {
				if _, dup := seenPath[key]; dup {
					continue
				}
				seenPath[key] = struct{}{}
			}
			// 若多个目录产生相同相对 ID，补全后缀避免冲突
			if _, dup := seenID[item.ID]; dup {
				item.ID = item.ID + "@" + filepath.Base(root)
			}
			seenID[item.ID] = struct{}{}
			merged = append(merged, item)
		}
	}

	sortWallpaperItems(merged)
	return merged, firstErr
}

// ScanWallpaperDir 只读递归扫描 root，识别 Live2D、Spine 与静态图片壁纸。
func ScanWallpaperDir(root string) ([]WallpaperItem, error) {
	items := []WallpaperItem{}

	root = strings.TrimSpace(root)
	if root == "" {
		return items, nil
	}

	info, err := os.Stat(root)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return items, nil
		}
		return items, fmt.Errorf("wallpaper: stat wallpaper dir %q: %w", root, err)
	}
	if !info.IsDir() {
		return items, nil
	}

	root = filepath.Clean(root)
	scanDir(root, root, 0, &items)
	sortWallpaperItems(items)
	return items, nil
}

func scanDir(root, dir string, depth int, out *[]WallpaperItem) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}

	files := make([]string, 0, len(entries))
	subdirs := make([]string, 0, len(entries))
	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() {
			if strings.HasPrefix(name, ".") || strings.HasPrefix(name, "_") {
				continue
			}
			if depth+1 <= MaxScanDepth {
				subdirs = append(subdirs, filepath.Join(dir, name))
			}
			continue
		}
		if !entry.Type().IsRegular() {
			continue
		}
		files = append(files, name)
	}

	sort.Strings(files)
	sort.Strings(subdirs)

	detected, isModelDir := detectItems(root, dir, files)
	*out = append(*out, detected...)
	if isModelDir {
		return
	}

	for _, sub := range subdirs {
		scanDir(root, sub, depth+1, out)
	}
}

func detectItems(root, dir string, files []string) ([]WallpaperItem, bool) {
	if len(files) == 0 {
		return nil, false
	}

	byLower := make(map[string]string, len(files))
	for _, name := range files {
		lower := strings.ToLower(name)
		if _, exists := byLower[lower]; !exists {
			byLower[lower] = name
		}
	}

	preview := findPreview(files, byLower)
	if preview != "" {
		preview = filepath.Join(dir, preview)
	}
	var items []WallpaperItem

	var live2DEntry string
	for _, name := range files {
		if strings.HasSuffix(strings.ToLower(name), ".model3.json") {
			live2DEntry = filepath.Join(dir, name)
			break
		}
	}
	if live2DEntry != "" {
		items = append(items, WallpaperItem{
			ID:          makeItemID(KindLive2D, root, dir),
			Name:        filepath.Base(dir),
			Kind:        KindLive2D,
			Folder:      makeFolderLabel(root, filepath.Dir(dir)),
			Dir:         dir,
			EntryPath:   live2DEntry,
			PreviewPath: preview,
			Supported:   true,
			Note:        Live2DNote,
		})
	}

	var atlas string
	for _, name := range files {
		if strings.HasSuffix(strings.ToLower(name), ".atlas") {
			atlas = name
			break
		}
	}
	if atlas != "" {
		if spineEntry := findSpineEntry(dir, atlas, files); spineEntry != "" {
			items = append(items, WallpaperItem{
				ID:          makeItemID(KindSpine, root, dir),
				Name:        filepath.Base(dir),
				Kind:        KindSpine,
				Folder:      makeFolderLabel(root, filepath.Dir(dir)),
				Dir:         dir,
				EntryPath:   spineEntry,
				PreviewPath: preview,
				Supported:   true,
				Note:        SpineNote,
			})
		}
	}

	if len(items) > 0 {
		return items, true
	}

	for _, name := range files {
		lower := strings.ToLower(name)
		if strings.HasSuffix(lower, ".atlas") || strings.HasSuffix(lower, ".skel") || strings.HasSuffix(lower, ".moc3") {
			return nil, true
		}
	}

	folder := makeFolderLabel(root, dir)
	for _, name := range files {
		if !isStaticImageFile(name) {
			continue
		}
		fullPath := filepath.Join(dir, name)
		ext := filepath.Ext(name)
		displayName := strings.TrimSuffix(name, ext)
		if displayName == "" {
			displayName = name
		}
		items = append(items, WallpaperItem{
			ID:          makeItemID(KindImage, root, fullPath),
			Name:        displayName,
			Kind:        KindImage,
			Folder:      folder,
			Dir:         dir,
			EntryPath:   fullPath,
			PreviewPath: fullPath,
			Supported:   true,
			Note:        ImageNote,
		})
	}

	return items, false
}

func isStaticImageFile(name string) bool {
	switch strings.ToLower(filepath.Ext(name)) {
	case ".png", ".jpg", ".jpeg", ".webp", ".bmp":
		return true
	default:
		return false
	}
}

func findPreview(files []string, byLower map[string]string) string {
	for _, candidate := range []string{
		"preview.jpg",
		"preview.png",
		"preview.jpeg",
		"preview.webp",
		"cover.jpg",
		"cover.png",
	} {
		if name, ok := byLower[candidate]; ok {
			return name
		}
	}
	for _, name := range files {
		switch strings.ToLower(filepath.Ext(name)) {
		case ".jpg", ".jpeg", ".png", ".webp":
			return name
		}
	}
	return ""
}

func findSpineEntry(dir, atlas string, files []string) string {
	atlasStem := strings.TrimSuffix(strings.ToLower(atlas), ".atlas")

	var skels, jsons []string
	for _, name := range files {
		lower := strings.ToLower(name)
		switch {
		case strings.HasSuffix(lower, ".skel"):
			skels = append(skels, name)
		case strings.HasSuffix(lower, ".json"):
			if lower == "project.json" {
				continue
			}
			jsons = append(jsons, name)
		}
	}

	for _, candidates := range [][]string{skels, jsons} {
		for _, name := range candidates {
			stem := strings.TrimSuffix(strings.ToLower(name), filepath.Ext(name))
			if stem == atlasStem {
				return filepath.Join(dir, name)
			}
		}
	}
	if len(skels) > 0 {
		return filepath.Join(dir, skels[0])
	}
	if len(jsons) > 0 {
		return filepath.Join(dir, jsons[0])
	}
	return ""
}

func makeFolderLabel(root, targetDir string) string {
	rel, err := filepath.Rel(root, targetDir)
	if err != nil || rel == "" || rel == "." || strings.HasPrefix(rel, "..") {
		return "根目录"
	}
	return filepath.ToSlash(rel)
}

func makeItemID(kind WallpaperKind, root, dir string) string {
	rel, err := filepath.Rel(root, dir)
	if err != nil || rel == "" || rel == "." {
		if err != nil {
			rel = filepath.Base(dir)
		} else {
			rel = filepath.Base(root)
		}
	}
	return string(kind) + ":" + filepath.ToSlash(rel)
}

func kindOrder(kind WallpaperKind) int {
	switch kind {
	case KindLive2D:
		return 0
	case KindSpine:
		return 1
	case KindImage:
		return 2
	default:
		return 3
	}
}

func sortWallpaperItems(items []WallpaperItem) {
	sort.SliceStable(items, func(i, j int) bool {
		ki, kj := kindOrder(items[i].Kind), kindOrder(items[j].Kind)
		if ki != kj {
			return ki < kj
		}
		if items[i].Name != items[j].Name {
			return items[i].Name < items[j].Name
		}
		return items[i].ID < items[j].ID
	})
}
