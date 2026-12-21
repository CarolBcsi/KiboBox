package app

import (
	"archive/zip"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo"
)

const (
	petBridgeLogMaxBytes = 512 << 10
	petLogExportMaxFile  = 8 << 20
	petLogExportMaxTotal = 32 << 20
)

var petBridgeLogMu sync.Mutex

func petBridgeLogPath(digest string) string {
	root := configRoot()
	if root == "" {
		return ""
	}
	if dir, err := petPluginPackageDir(root, digest); err == nil {
		return filepath.Join(dir, "runtime", "logs", "petbridge.log")
	}
	return filepath.Join(root, "plugins", "pets", "live", "runtime", "logs", "petbridge.log")
}

// appendPetBridgeLog 将小玉工具箱侧的同步桥生命周期与同步报错追加到
// runtime/logs/petbridge.log，便于与游戏宿主日志一并排查。
func (a *nativeApp) appendPetBridgeLog(component, format string, args ...any) {
	path := petBridgeLogPath(a.settings.PetPluginPackage)
	if path == "" {
		return
	}
	msg := strings.TrimSpace(fmt.Sprintf(format, args...))
	if msg == "" {
		return
	}
	petBridgeLogMu.Lock()
	defer petBridgeLogMu.Unlock()
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return
	}
	if info, err := os.Stat(path); err == nil && info.Size() >= petBridgeLogMaxBytes {
		backup := path + ".1"
		_ = os.Remove(backup)
		_ = os.Rename(path, backup)
	}
	file, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0600)
	if err != nil {
		return
	}
	defer file.Close()
	line := fmt.Sprintf("%s [%s] %s\n", time.Now().Format("2006-01-02 15:04:05.000"), component, strings.ReplaceAll(msg, "\n", " "))
	_, _ = file.WriteString(line)
}

func (a *nativeApp) buildPetDiagnosticsReport(digest string) string {
	var b strings.Builder
	now := time.Now()
	fmt.Fprintf(&b, "KogyokuBox Diagnostics Report\n")
	fmt.Fprintf(&b, "ExportedAt: %s\n", now.Format(time.RFC3339))
	fmt.Fprintf(&b, "AppVersion: %s (%s)\n", strings.TrimSpace(a.build.Version), strings.TrimSpace(a.build.Build))
	fmt.Fprintf(&b, "OS/Arch: %s/%s\n", runtime.GOOS, runtime.GOARCH)

	manifest, entry, pkgErr := installedPetPlugin(configRoot(), digest)
	if pkgErr != nil {
		fmt.Fprintf(&b, "Plugin: error (%v)\n", pkgErr)
	} else {
		fmt.Fprintf(&b, "Plugin: v%s (protocol=%d, entry=%s)\n", manifest.Version, manifest.Protocol, filepath.Base(entry))
	}
	fmt.Fprintf(&b, "PluginEnabled: %t, AutoSync: %t, SyncIntervalSec: %d\n",
		a.settings.PetPluginEnabled, a.settings.PetPluginAutoSync, a.petPluginSyncIntervalSec())

	gameDirs, activeRegion := a.petGameDirs()
	fmt.Fprintf(&b, "ActiveRegion: %s (%s)\n", activeRegion, petGameRegionLabel(activeRegion))
	for _, r := range petGameRegionOrder {
		dir := strings.TrimSpace(gameDirs[r])
		if dir == "" {
			continue
		}
		exe := resolvePetGameExecutable(dir)
		exeName := "(missing)"
		if exe != "" {
			exeName = filepath.Base(exe)
		}
		state := petGameSideState(dir, digest)
		fmt.Fprintf(&b, "Region[%s]: exe=%s side=%s\n", r, exeName, state)
	}
	if installedDir := a.petGameInstalledDir(); installedDir != "" {
		fmt.Fprintf(&b, "GameInstalled: %t, Proxy=%s, SideState=%s\n",
			a.settings.PetPluginGameInstalled,
			petGameProxyNameForDir(installedDir),
			petGameSideState(installedDir, digest))
	} else {
		fmt.Fprintf(&b, "GameInstalled: %t\n", a.settings.PetPluginGameInstalled)
	}

	// 仅输出端口和监听状态，绝不写入 runtime.json 内的会话 token。
	bridgeStatus := "missing"
	if cfgPath, err := petRuntimeConfigPath(); err == nil {
		if ep, ok := readPetRuntimeEndpoint(cfgPath); ok {
			bridgeStatus = fmt.Sprintf("present port=%d listening=%t", ep.Port, localPortListening(ep.Port))
		} else if _, statErr := os.Stat(cfgPath); statErr == nil {
			bridgeStatus = "invalid"
		}
	}
	fmt.Fprintf(&b, "BridgeState: ready=%t external=%t managed=%t runtime_json=(%s)\n",
		a.petBridgeReady, a.petBridgeExternal, a.petBridge != nil, bridgeStatus)
	if msg := strings.TrimSpace(a.petPluginMessage); msg != "" {
		fmt.Fprintf(&b, "LastMessage: %s\n", msg)
	}

	info := readPetPluginRuntime(digest)
	updated := "never"
	if !info.UpdatedAt.IsZero() {
		updated = info.UpdatedAt.Format(time.RFC3339)
	}
	fmt.Fprintf(&b, "RuntimeStatus: active=%t live=%t state=%s pid=%d updated=%s\n",
		info.Active, info.GameLive, info.State, info.PID, updated)

	if len(info.Mods) > 0 {
		ids := make([]string, 0, len(info.Mods))
		for id := range info.Mods {
			ids = append(ids, id)
		}
		sort.Strings(ids)
		fmt.Fprintf(&b, "\n[Mods]\n")
		for _, id := range ids {
			m := info.Mods[id]
			fmt.Fprintf(&b, "- %s: state=%s message=%s\n", id, m.State, m.Message)
		}
	}
	return b.String()
}

func readFileTailLimited(path string, maxBytes int64) ([]byte, bool, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, false, err
	}
	defer file.Close()
	stat, err := file.Stat()
	if err != nil {
		return nil, false, err
	}
	truncated := false
	if stat.Size() > maxBytes {
		if _, err := file.Seek(stat.Size()-maxBytes, io.SeekStart); err != nil {
			return nil, false, err
		}
		truncated = true
	}
	data, err := io.ReadAll(io.LimitReader(file, maxBytes))
	return data, truncated, err
}

// exportPetPluginLogsZip 将诊断摘要、运行配置与 runtime/logs 下的日志文件打包为 zip。
// 绝不打包 runtime.json（含会话令牌）或 settings.json。
func exportPetPluginLogsZip(dstPath, runtimeDir, diagText string) (int, error) {
	if strings.TrimSpace(dstPath) == "" {
		return 0, fmt.Errorf("导出路径为空")
	}
	if err := os.MkdirAll(filepath.Dir(dstPath), 0755); err != nil {
		return 0, err
	}
	tmp, err := os.CreateTemp(filepath.Dir(dstPath), ".kogyoku-logs-*.zip")
	if err != nil {
		return 0, err
	}
	tmpPath := tmp.Name()
	cleanupTmp := true
	defer func() {
		if cleanupTmp {
			_ = os.Remove(tmpPath)
		}
	}()

	archive := zip.NewWriter(tmp)
	count := 0
	var totalBytes int64

	addBytes := func(name string, payload []byte, modTime time.Time) error {
		header := &zip.FileHeader{
			Name:     name,
			Method:   zip.Deflate,
			Modified: modTime,
		}
		writer, err := archive.CreateHeader(header)
		if err != nil {
			return err
		}
		if _, err := writer.Write(payload); err != nil {
			return err
		}
		count++
		totalBytes += int64(len(payload))
		return nil
	}

	if strings.TrimSpace(diagText) != "" {
		if err := addBytes("diagnostics.txt", []byte(diagText), time.Now()); err != nil {
			_ = archive.Close()
			_ = tmp.Close()
			return 0, err
		}
	}

	// 运行时配置文件与最新状态快照（白名单，避免把无关/敏感文件打进包里）。
	for _, rel := range []string{"status.json", "enabled.ini", "loader.ini"} {
		full := filepath.Join(runtimeDir, rel)
		info, statErr := os.Stat(full)
		if statErr != nil || !info.Mode().IsRegular() {
			continue
		}
		raw, _, readErr := readFileTailLimited(full, 1<<20)
		if readErr != nil {
			continue
		}
		if err := addBytes(rel, raw, info.ModTime()); err != nil {
			_ = archive.Close()
			_ = tmp.Close()
			return 0, err
		}
	}

	// 日志目录所有文件（按最新修改时间优先，单文件限 8MB，总包限 32MB）。
	logsDir := filepath.Join(runtimeDir, "logs")
	if entries, err := os.ReadDir(logsDir); err == nil {
		type logFile struct {
			name string
			path string
			info os.FileInfo
		}
		var files []logFile
		for _, entry := range entries {
			if entry.IsDir() {
				continue
			}
			info, infoErr := entry.Info()
			if infoErr != nil || !info.Mode().IsRegular() {
				continue
			}
			files = append(files, logFile{
				name: entry.Name(),
				path: filepath.Join(logsDir, entry.Name()),
				info: info,
			})
		}
		sort.Slice(files, func(i, j int) bool {
			return files[i].info.ModTime().After(files[j].info.ModTime())
		})
		for _, lf := range files {
			if totalBytes >= petLogExportMaxTotal {
				break
			}
			remain := petLogExportMaxTotal - totalBytes
			limit := int64(petLogExportMaxFile)
			if remain < limit {
				limit = remain
			}
			raw, truncated, readErr := readFileTailLimited(lf.path, limit)
			if readErr != nil {
				continue
			}
			if truncated {
				raw = append([]byte("...[truncated, showing tail]...\n"), raw...)
			}
			if err := addBytes("logs/"+lf.name, raw, lf.info.ModTime()); err != nil {
				_ = archive.Close()
				_ = tmp.Close()
				return 0, err
			}
		}
	}

	if err := archive.Close(); err != nil {
		_ = tmp.Close()
		return 0, err
	}
	if err := tmp.Close(); err != nil {
		return 0, err
	}
	_ = os.Remove(dstPath)
	if err := os.Rename(tmpPath, dstPath); err != nil {
		return 0, err
	}
	cleanupTmp = false
	return count, nil
}

func (a *nativeApp) exportPetPluginLogs(digest string) {
	if a.win == nil {
		return
	}
	dir, err := petPluginPackageDir(configRoot(), digest)
	if err != nil {
		a.petPluginMessage = "无法定位插件目录：" + err.Error()
		a.invalidate()
		return
	}
	runtimeDir := filepath.Join(dir, "runtime")
	diagText := a.buildPetDiagnosticsReport(digest)
	defaultName := fmt.Sprintf("kogyoku-logs-%s.zip", time.Now().Format("20060102-150405"))

	go func() {
		dst, dlgErr := mygo.Dialog.Save(mygo.SaveDialogOptions{
			Parent:      a.win,
			Title:       "导出诊断日志 ZIP",
			ButtonLabel: "导出",
			DefaultPath: defaultName,
			Filters:     []mygo.FileFilter{{Name: "ZIP 压缩包", Extensions: []string{"zip"}}},
		})
		if dlgErr != nil {
			a.win.Update(func() {
				a.petPluginMessage = "打开保存对话框失败：" + dlgErr.Error()
				a.pushToast(ToastItem{
					Key:      "export-logs",
					Level:    ToastError,
					Title:    "导出日志失败",
					Subtitle: dlgErr.Error(),
				})
				a.invalidate()
			})
			return
		}
		dst = strings.TrimSpace(dst)
		if dst == "" {
			return
		}
		if !strings.EqualFold(filepath.Ext(dst), ".zip") {
			dst += ".zip"
		}
		count, zipErr := exportPetPluginLogsZip(dst, runtimeDir, diagText)
		a.win.Update(func() {
			if zipErr != nil {
				a.petPluginMessage = "导出日志失败：" + zipErr.Error()
				a.pushToast(ToastItem{
					Key:      "export-logs",
					Level:    ToastError,
					Title:    "导出日志失败",
					Subtitle: zipErr.Error(),
				})
				a.invalidate()
				return
			}
			a.pushToast(ToastItem{
				Key:      "export-logs",
				Level:    ToastSuccess,
				Title:    "诊断日志已导出",
				Subtitle: fmt.Sprintf("已打包 %d 个文件至 %s", count, filepath.Base(dst)),
			})
			a.invalidate()
		})
	}()
}
