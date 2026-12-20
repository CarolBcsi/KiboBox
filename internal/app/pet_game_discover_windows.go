//go:build windows

package app

import (
	"os"
	"path/filepath"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

const (
	jpLauncherExecutable = "AZUPRO_JP_Gamelauncher.exe"
	jpLauncherDirName    = "AZUPRO_JP_Gamelauncher"
)

func discoverPetGameClientsOS() map[petGameRegion]string {
	runningExes := listRunningPetGameExecutables()
	roots := map[petGameRegion][]string{
		petGameRegionCN: {},
		petGameRegionTW: {},
		petGameRegionJP: {},
	}
	appendUnique := func(r petGameRegion, path string) {
		path = strings.TrimSpace(path)
		if path == "" {
			return
		}
		path = filepath.Clean(path)
		for _, existing := range roots[r] {
			if strings.EqualFold(existing, path) {
				return
			}
		}
		roots[r] = append(roots[r], path)
	}

	// 1. 注册表（Uninstall + App Paths）
	collectPetGameRegistryRoots(appendUnique)

	// 2. 常见环境变量父目录（ProgramFiles / ProgramFiles(x86) / LOCALAPPDATA）
	for _, envKey := range []string{"ProgramFiles", "ProgramFiles(x86)", "LOCALAPPDATA"} {
		if base := strings.TrimSpace(os.Getenv(envKey)); base != "" {
			for _, r := range petGameRegionOrder {
				appendUnique(r, base)
			}
		}
	}

	// 3. 本机所有固定盘符根目录（C:\ .. Z:\），浅层探测，毫秒级完成。
	for _, drive := range listFixedDriveRoots() {
		for _, r := range petGameRegionOrder {
			appendUnique(r, drive)
		}
	}

	return discoverPetGameClientsFrom(runningExes, roots)
}

func listFixedDriveRoots() []string {
	mask, err := windows.GetLogicalDrives()
	if err != nil || mask == 0 {
		return nil
	}
	var out []string
	for i := 0; i < 26; i++ {
		if mask&(1<<uint(i)) == 0 {
			continue
		}
		root := string(rune('A'+i)) + `:\`
		ptr, err := windows.UTF16PtrFromString(root)
		if err != nil {
			continue
		}
		if windows.GetDriveType(ptr) == windows.DRIVE_FIXED {
			out = append(out, root)
		}
	}
	return out
}

func listRunningPetGameExecutables() []string {
	snap, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return nil
	}
	defer windows.CloseHandle(snap)

	var entry windows.ProcessEntry32
	entry.Size = uint32(unsafe.Sizeof(entry))
	if err := windows.Process32First(snap, &entry); err != nil {
		return nil
	}

	var out []string
	for {
		name := windows.UTF16ToString(entry.ExeFile[:])
		if strings.EqualFold(name, petGameExecutable) || strings.EqualFold(name, petGameExecutableJP) {
			if full := queryProcessImagePath(entry.ProcessID); full != "" {
				out = append(out, full)
			}
		}
		if err := windows.Process32Next(snap, &entry); err != nil {
			break
		}
	}
	return out
}

func queryProcessImagePath(pid uint32) string {
	h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, pid)
	if err != nil {
		return ""
	}
	defer windows.CloseHandle(h)

	buf := make([]uint16, 1024)
	size := uint32(len(buf))
	if err := windows.QueryFullProcessImageName(h, 0, &buf[0], &size); err != nil || size == 0 {
		return ""
	}
	return windows.UTF16ToString(buf[:size])
}

func extractExecutablePathFromReg(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" {
		return ""
	}
	if strings.HasPrefix(s, `"`) {
		if end := strings.Index(s[1:], `"`); end > 0 {
			return strings.TrimSpace(s[1 : 1+end])
		}
		return ""
	}
	if idx := strings.Index(s, ","); idx > 0 {
		s = s[:idx]
	}
	low := strings.ToLower(s)
	if idx := strings.Index(low, ".exe"); idx > 0 {
		s = s[:idx+4]
	}
	return strings.TrimSpace(s)
}

func addLauncherAncestorRoots(appendUnique func(petGameRegion, string), region petGameRegion, p string) {
	if p == "" {
		return
	}
	clean := filepath.Clean(p)
	if info, err := os.Stat(clean); err == nil && info.Mode().IsRegular() {
		clean = filepath.Dir(clean)
	}
	cur := clean
	for depth := 0; depth < 3 && cur != "" && cur != "."; depth++ {
		appendUnique(region, cur)
		// 日服启动器位于 AZUPRO_JP_Gamelauncher，游戏本体在同级 AZUPRO_JP。
		if region == petGameRegionJP && strings.EqualFold(filepath.Base(cur), jpLauncherDirName) {
			appendUnique(petGameRegionJP, filepath.Join(filepath.Dir(cur), petGameRegionDirName(petGameRegionJP)))
		}
		parent := filepath.Dir(cur)
		if parent == cur {
			break
		}
		cur = parent
	}
}

func collectPetGameRegistryRoots(appendUnique func(petGameRegion, string)) {
	hives := []registry.Key{registry.CURRENT_USER, registry.LOCAL_MACHINE}
	views := []uint32{registry.QUERY_VALUE | registry.ENUMERATE_SUB_KEYS | registry.WOW64_64KEY, registry.QUERY_VALUE | registry.ENUMERATE_SUB_KEYS | registry.WOW64_32KEY}

	// 1. App Paths\AZUPRO_JP_Gamelauncher.exe
	for _, hive := range hives {
		for _, access := range views {
			k, err := registry.OpenKey(hive, `Software\Microsoft\Windows\CurrentVersion\App Paths\`+jpLauncherExecutable, access)
			if err != nil {
				continue
			}
			if exe, _, err := k.GetStringValue(""); err == nil {
				addLauncherAncestorRoots(appendUnique, petGameRegionJP, extractExecutablePathFromReg(exe))
			}
			if p, _, err := k.GetStringValue("Path"); err == nil {
				addLauncherAncestorRoots(appendUnique, petGameRegionJP, p)
			}
			_ = k.Close()
		}
	}

	// 2. Uninstall 列表
	for _, hive := range hives {
		for _, access := range views {
			rootKey, err := registry.OpenKey(hive, `Software\Microsoft\Windows\CurrentVersion\Uninstall`, access)
			if err != nil {
				continue
			}
			subNames, err := rootKey.ReadSubKeyNames(-1)
			if err == nil {
				for _, sub := range subNames {
					entry, err := registry.OpenKey(rootKey, sub, registry.QUERY_VALUE)
					if err != nil {
						continue
					}
					dispName, _, _ := entry.GetStringValue("DisplayName")
					dispIcon, _, _ := entry.GetStringValue("DisplayIcon")
					installLoc, _, _ := entry.GetStringValue("InstallLocation")
					uninst, _, _ := entry.GetStringValue("UninstallString")
					_ = entry.Close()

					iconExe := extractExecutablePathFromReg(dispIcon)
					uninstExe := extractExecutablePathFromReg(uninst)
					joined := strings.ToLower(dispName + " " + dispIcon + " " + installLoc + " " + uninst)

					// 日服：通过 Yostar 启动器或 AZUPRO_JP 特征匹配
					if strings.EqualFold(filepath.Base(iconExe), jpLauncherExecutable) ||
						strings.Contains(joined, "azupro_jp") ||
						strings.Contains(joined, "azurpromiliajp") {
						addLauncherAncestorRoots(appendUnique, petGameRegionJP, installLoc)
						addLauncherAncestorRoots(appendUnique, petGameRegionJP, iconExe)
						addLauncherAncestorRoots(appendUnique, petGameRegionJP, uninstExe)
						continue
					}

					// 国服 / 台服：通过 蓝色星原 / 藍色星原 / AzurPromilia 匹配
					if !strings.Contains(joined, "蓝色星原") &&
						!strings.Contains(joined, "藍色星原") &&
						!strings.Contains(joined, "azurpromilia") {
						continue
					}
					region := petGameRegionCN
					if strings.Contains(joined, "藍色星原") || strings.Contains(joined, "azurpromilia_tc") {
						region = petGameRegionTW
					}
					addLauncherAncestorRoots(appendUnique, region, installLoc)
					addLauncherAncestorRoots(appendUnique, region, iconExe)
					addLauncherAncestorRoots(appendUnique, region, uninstExe)
				}
			}
			_ = rootKey.Close()
		}
	}
}
