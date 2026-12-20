package app

import (
	"os"
	"path/filepath"
	"strings"
)

type petGameRegion string

const (
	petGameRegionCN petGameRegion = "cn"
	petGameRegionTW petGameRegion = "tw"
	petGameRegionJP petGameRegion = "jp"
)

var petGameRegionOrder = []petGameRegion{
	petGameRegionCN,
	petGameRegionTW,
	petGameRegionJP,
}

func normalizePetGameRegion(raw string) petGameRegion {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "cn", "mainland", "mainlandchina":
		return petGameRegionCN
	case "tw", "tc", "global", "hktw":
		return petGameRegionTW
	case "jp", "japan":
		return petGameRegionJP
	default:
		return ""
	}
}

func petGameRegionLabel(region petGameRegion) string {
	switch region {
	case petGameRegionCN:
		return "国服"
	case petGameRegionTW:
		return "台服"
	case petGameRegionJP:
		return "日服"
	default:
		return "未分类"
	}
}

func petGameRegionDirName(region petGameRegion) string {
	switch region {
	case petGameRegionTW:
		return "AzurPromilia_TC_game"
	case petGameRegionJP:
		return "AZUPRO_JP"
	default:
		return "AzurPromilia_Game"
	}
}

func petGameRegionExecutableName(region petGameRegion) string {
	if region == petGameRegionJP {
		return petGameExecutableJP
	}
	return petGameExecutable
}

// detectPetGameRegion 根据目录内可执行文件与路径层级特征判断游戏所属区服。
// 日服以 AzurPromiliaJP.exe / AZUPRO_JP 区分；国服与台服共用 AzurPromilia.exe，
// 通过目录名与上层目录名（AzurPromilia_TC_game / AzurPromilia_TC / 藍色星原）区分。
func detectPetGameRegion(dir string) petGameRegion {
	clean := filepath.Clean(strings.TrimSpace(dir))
	if clean == "" || clean == "." {
		return ""
	}
	exe := resolvePetGameExecutable(clean)
	if exe != "" && strings.EqualFold(filepath.Base(exe), petGameExecutableJP) {
		return petGameRegionJP
	}

	cur := clean
	for depth := 0; depth < 4 && cur != "" && cur != "." && cur != string(filepath.Separator); depth++ {
		base := strings.ToLower(filepath.Base(cur))
		switch {
		case base == "azupro_jp" || strings.Contains(base, "azupro_jp") || strings.Contains(base, "azurpromiliajp"):
			return petGameRegionJP
		case base == "azurpromilia_tc_game" || base == "azurpromilia_tc" ||
			strings.Contains(base, "azurpromilia_tc") ||
			strings.Contains(base, "藍色星原") ||
			strings.HasSuffix(base, "_tc_game") || strings.HasSuffix(base, "_tc"):
			return petGameRegionTW
		case base == "azurpromilia_game" || base == "azurpromilia" ||
			strings.Contains(base, "蓝色星原"):
			return petGameRegionCN
		}
		parent := filepath.Dir(cur)
		if parent == cur {
			break
		}
		cur = parent
	}

	if exe != "" {
		return petGameRegionCN
	}
	return ""
}

// isPetGameDirValidForRegion 检查目录是否包含对应区服的主程序。
func isPetGameDirValidForRegion(dir string, region petGameRegion) bool {
	dir = strings.TrimSpace(dir)
	if dir == "" {
		return false
	}
	wantExe := petGameRegionExecutableName(region)
	if info, err := os.Stat(filepath.Join(dir, wantExe)); err == nil && info.Mode().IsRegular() {
		return true
	}
	return false
}

// matchRegionCandidates 在一组候选根目录下按标准布局查找指定区服的游戏目录。
func matchRegionCandidates(roots []string, region petGameRegion) string {
	gameDirName := petGameRegionDirName(region)
	var rels []string
	switch region {
	case petGameRegionTW:
		rels = []string{
			"",
			gameDirName,
			filepath.Join("AzurPromilia_TC", gameDirName),
			filepath.Join("藍色星原：旅謠", gameDirName),
			filepath.Join("Games", "AzurPromilia_TC", gameDirName),
			filepath.Join("Program Files", "AzurPromilia_TC", gameDirName),
		}
	case petGameRegionJP:
		rels = []string{
			"",
			gameDirName,
			filepath.Join("Games", gameDirName),
			filepath.Join("Program Files", gameDirName),
		}
	default:
		rels = []string{
			"",
			gameDirName,
			filepath.Join("AzurPromilia", gameDirName),
			filepath.Join("蓝色星原：旅谣", gameDirName),
			filepath.Join("Games", "AzurPromilia", gameDirName),
			filepath.Join("Program Files", "AzurPromilia", gameDirName),
		}
	}

	seen := make(map[string]struct{}, len(roots)*len(rels))
	for _, root := range roots {
		root = strings.TrimSpace(root)
		if root == "" {
			continue
		}
		for _, rel := range rels {
			cand := root
			if rel != "" {
				cand = filepath.Join(root, rel)
			}
			cand = filepath.Clean(cand)
			key := strings.ToLower(cand)
			if _, ok := seen[key]; ok {
				continue
			}
			seen[key] = struct{}{}
			if !isPetGameDirValidForRegion(cand, region) {
				continue
			}
			// 国服与台服主程序同名，必须确认目录归属不串服。
			detected := detectPetGameRegion(cand)
			if detected != "" && detected != region {
				continue
			}
			return cand
		}
	}
	return ""
}

// discoverPetGameClientsFrom 结合运行中进程、注册表/系统候选根目录，按国服/台服/日服分类返回发现的目录。
func discoverPetGameClientsFrom(runningExes []string, regionRoots map[petGameRegion][]string) map[petGameRegion]string {
	found := make(map[petGameRegion]string, 3)

	// 1. 优先识别正在运行的游戏进程，路径绝对准确。
	for _, exe := range runningExes {
		exe = strings.TrimSpace(exe)
		if exe == "" {
			continue
		}
		dir := filepath.Clean(filepath.Dir(exe))
		region := detectPetGameRegion(dir)
		if region == "" {
			continue
		}
		if _, exists := found[region]; !exists && isPetGameDirValidForRegion(dir, region) {
			found[region] = dir
		}
	}

	// 2. 补充从注册表和固定盘符标准路径探寻的其余区服。
	for _, region := range petGameRegionOrder {
		if _, exists := found[region]; exists {
			continue
		}
		if dir := matchRegionCandidates(regionRoots[region], region); dir != "" {
			found[region] = dir
		}
	}
	return found
}

// petGameDiscoverFunc 允许单元测试替换系统级探寻，避免测试扫描真实本机磁盘。
var petGameDiscoverFunc = discoverPetGameClientsOS

func discoverPetGameClients() map[petGameRegion]string {
	if petGameDiscoverFunc == nil {
		return map[petGameRegion]string{}
	}
	return petGameDiscoverFunc()
}

// normalizedPetGameDirs 将老配置中的 PetPluginGameDir 与新配置中的 PetPluginGameDirs 合并整理，
// 保证每个区服槽位都是规范化后的非空路径。
func normalizedPetGameDirs(s UserSettings) (map[petGameRegion]string, petGameRegion) {
	dirs := make(map[petGameRegion]string, 3)
	for k, v := range s.PetPluginGameDirs {
		r := normalizePetGameRegion(k)
		v = strings.TrimSpace(v)
		if r != "" && v != "" {
			dirs[r] = filepath.Clean(v)
		}
	}

	active := normalizePetGameRegion(s.PetPluginGameRegion)
	legacyDir := strings.TrimSpace(s.PetPluginGameDir)
	if legacyDir != "" {
		cleanLegacy := filepath.Clean(legacyDir)
		// 先检查是否已在某个区服槽位中。
		matched := petGameRegion("")
		for _, r := range petGameRegionOrder {
			if strings.EqualFold(dirs[r], cleanLegacy) {
				matched = r
				break
			}
		}
		if matched == "" {
			if active != "" && dirs[active] == "" {
				matched = active
			} else {
				matched = detectPetGameRegion(cleanLegacy)
				if matched == "" {
					matched = petGameRegionCN
				}
			}
			dirs[matched] = cleanLegacy
		}
		if active == "" {
			active = matched
		}
	}

	if active == "" {
		for _, r := range petGameRegionOrder {
			if dirs[r] != "" {
				active = r
				break
			}
		}
	}
	return dirs, active
}

func clonePetGameDirsToMap(dirs map[petGameRegion]string) map[string]string {
	if len(dirs) == 0 {
		return nil
	}
	out := make(map[string]string, len(dirs))
	for _, r := range petGameRegionOrder {
		if v := strings.TrimSpace(dirs[r]); v != "" {
			out[string(r)] = filepath.Clean(v)
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}
