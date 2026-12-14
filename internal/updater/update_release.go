package updater

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"time"

	"kogyokubox/internal/netproxy"
)

func updateHTTPClient(timeout time.Duration) *http.Client {
	return netproxy.HTTPClient(timeout)
}

// baseVersion strips the leading v and any -YYYYMMDD / +build suffix, so
// v0.3.3-20261210 compares as 0.3.3.
func baseVersion(tag string) string {
	v := strings.TrimSpace(strings.TrimLeft(tag, "vV"))
	if idx := strings.IndexAny(v, "-+ "); idx >= 0 {
		v = v[:idx]
	}
	return v
}

func compareSemver(a, b string) int {
	parse := func(v string) []int {
		v = baseVersion(v)
		if v == "" {
			return nil
		}
		parts := strings.Split(v, ".")
		nums := make([]int, 0, len(parts))
		for _, p := range parts {
			n, err := strconv.Atoi(p)
			if err != nil {
				return nil
			}
			nums = append(nums, n)
		}
		return nums
	}
	pa, pb := parse(a), parse(b)
	if len(pa) == 0 || len(pb) == 0 {
		return 0
	}
	maxLen := len(pa)
	if len(pb) > maxLen {
		maxLen = len(pb)
	}
	for i := 0; i < maxLen; i++ {
		va, vb := 0, 0
		if i < len(pa) {
			va = pa[i]
		}
		if i < len(pb) {
			vb = pb[i]
		}
		if va < vb {
			return -1
		}
		if va > vb {
			return 1
		}
	}
	return 0
}

func localBuildTime(exePath string) time.Time {
	if currentBuild.BuiltAt != "" {
		if t, err := time.Parse(time.RFC3339, currentBuild.BuiltAt); err == nil {
			return t.UTC()
		}
	}
	if info, err := os.Stat(exePath); err == nil {
		return info.ModTime().UTC()
	}
	return time.Time{}
}

var rollingReleaseTitle = regexp.MustCompile(`^小玉工具箱 (\d+\.\d+\.\d+(?:\.\d+)?) · \d{8}$`)

func releaseVersion(rel githubRelease) string {
	if rel.TagName == "rolling" {
		if matches := rollingReleaseTitle.FindStringSubmatch(rel.Name); matches != nil {
			return matches[1]
		}
		return ""
	}
	return baseVersion(rel.TagName)
}

func releaseNotes(rel githubRelease, version string) string {
	if rel.TagName != "rolling" {
		return strings.TrimSpace(rel.Body)
	}
	body := strings.ReplaceAll(rel.Body, "\r\n", "\n")
	_, entry, _ := strings.Cut(body, "\n## "+version+" · ")
	_, notes, _ := strings.Cut(entry, "\n")
	notes, _, _ = strings.Cut(notes, "\n## ")
	return strings.TrimSpace(notes)
}

func formatReleaseLabel(rel githubRelease, asset githubAsset) string {
	ver := releaseVersion(rel)
	if t, err := time.Parse(time.RFC3339, asset.UpdatedAt); err == nil {
		dateStr := t.In(time.Local).Format("20060102")
		if ver != "" {
			return ver + " · " + dateStr
		}
		return dateStr
	}
	if ver != "" {
		return ver
	}
	return rel.Name
}

// pickReleaseAsset accepts the versioned asset names used by the releases
// (KiboBox-v0.3.3-20261210-windows-x64.exe) and prefers the one built for the
// current architecture.
func pickReleaseAsset(assets []githubAsset) (githubAsset, bool) {
	var candidates []githubAsset
	for _, a := range assets {
		lower := strings.ToLower(a.Name)
		if !strings.HasPrefix(lower, "kogyokubox") || !strings.HasSuffix(lower, ".exe") {
			continue
		}
		if strings.Contains(lower, "setup") || strings.Contains(lower, "installer") {
			continue
		}
		candidates = append(candidates, a)
	}
	if len(candidates) == 0 {
		return githubAsset{}, false
	}

	archRank := func(name string) int {
		lower := strings.ToLower(name)
		hints := []string{"windows-x64", "x64", "amd64"}
		if runtime.GOARCH == "arm64" {
			hints = []string{"windows-arm64", "arm64"}
		}
		for i, hint := range hints {
			if strings.Contains(lower, hint) {
				return i
			}
		}
		if strings.EqualFold(name, updateAssetName) {
			return len(hints)
		}
		return len(hints) + 1
	}

	// Architecture first, then newest upload, then biggest file, so the pick
	// never depends on the order GitHub returns assets in.
	sort.Slice(candidates, func(i, j int) bool {
		ri, rj := archRank(candidates[i].Name), archRank(candidates[j].Name)
		if ri != rj {
			return ri < rj
		}
		if candidates[i].UpdatedAt != candidates[j].UpdatedAt {
			return candidates[i].UpdatedAt > candidates[j].UpdatedAt
		}
		return candidates[i].Size > candidates[j].Size
	})
	return candidates[0], true
}

// latest.json 由 build.ps1 生成，随 Release 一起上传。github.com/.../releases/
// latest/download/ 会 302 到 CDN，不占用 api.github.com 每小时 60 次的配额，
// 所以它是主通道；只有拿不到 manifest 时才退回 API。
const latestManifestName = "latest.json"

func latestManifestURL() string {
	return "https://github.com/" + updateRepo + "/releases/latest/download/" + latestManifestName
}

func releaseDownloadURL(assetName string) string {
	return "https://github.com/" + updateRepo + "/releases/latest/download/" + assetName
}

func releasePageURL() string {
	return "https://github.com/" + updateRepo + "/releases/latest"
}

type latestManifest struct {
	Version     string `json:"version"`
	Build       string `json:"build"`
	BuiltAt     string `json:"builtAt"`
	AssetName   string `json:"assetName"`
	Size        int64  `json:"size"`
	SHA256      string `json:"sha256"`
	Notes       string   `json:"notes"`
	DownloadURL string   `json:"downloadUrl"`
	Mirrors     []string `json:"mirrors,omitempty"`
}

// releaseInfo normalises both channels (manifest and API) into one shape.
type releaseInfo struct {
	Version        string
	Label          string
	UpdatedAt      string
	Notes          string
	ReleaseURL     string
	DownloadURL    string
	AssetName      string
	Size           int64
	Digest         string
	ManifestMirror string
	Mirrors        []string
}

func applyRemoteMirrors(mirrors []string) {
	if len(mirrors) == 0 {
		return
	}
	netproxy.SetRemoteMirrors(mirrors)
	netproxy.SaveCachedMirrors(mirrorsCachePath(), mirrors)
}

func mirrorsCachePath() string {
	local := os.Getenv("LOCALAPPDATA")
	if local == "" {
		return ""
	}
	return filepath.Join(local, "KogyokuBox", "mirrors.json")
}

func fetchManifest() (releaseInfo, error) {
	client := updateHTTPClient(10 * time.Second)
	var manifest latestManifest
	usedMirror, err := netproxy.FetchWithMirrorExcluding(client, latestManifestURL(), "", func(targetURL string) (*http.Request, error) {
		req, err := http.NewRequest(http.MethodGet, targetURL, nil)
		if err != nil {
			return nil, err
		}
		req.Header.Set("User-Agent", "KogyokuBox/"+currentBuild.Version)
		req.Header.Set("Cache-Control", "no-cache")
		return req, nil
	}, func(resp *http.Response, _ string) error {
		if resp.StatusCode != http.StatusOK {
			return fmt.Errorf("latest.json 不可用（HTTP %d）", resp.StatusCode)
		}
		var m latestManifest
		if err := json.NewDecoder(resp.Body).Decode(&m); err != nil {
			return fmt.Errorf("解析 latest.json 失败")
		}
		if strings.TrimSpace(m.Version) == "" {
			return fmt.Errorf("latest.json 缺少版本号")
		}
		manifest = m
		return nil
	})
	if err != nil {
		return releaseInfo{}, err
	}
	// 只有直连 GitHub 拿到的清单才立即更新本地镜像缓存；
	// 若清单来自第三方镜像，延后到后续跨源下载安装包并校验通过后再落盘，防止投毒污染。
	if usedMirror == "" {
		applyRemoteMirrors(manifest.Mirrors)
	}
	assetName := strings.TrimSpace(manifest.AssetName)
	if assetName == "" {
		assetName = updateAssetName
	}
	downloadURL := strings.TrimSpace(manifest.DownloadURL)
	if downloadURL == "" {
		downloadURL = releaseDownloadURL(assetName)
	}
	label := manifest.Version
	if manifest.Build != "" {
		label = manifest.Version + " · " + manifest.Build
	}
	return releaseInfo{
		Version:     manifest.Version,
		Label:       label,
		UpdatedAt:   manifest.BuiltAt,
		Notes:       strings.TrimSpace(manifest.Notes),
		ReleaseURL:     releasePageURL(),
		DownloadURL:    downloadURL,
		AssetName:      assetName,
		Size:           manifest.Size,
		Digest:         parseSHA256Digest(manifest.SHA256),
		ManifestMirror: usedMirror,
		Mirrors:        manifest.Mirrors,
	}, nil
}

func fetchReleaseFromAPI() (releaseInfo, error) {
	rel, asset, err := fetchLatestRelease()
	if err != nil {
		return releaseInfo{}, err
	}
	version := releaseVersion(rel)
	if version == "" {
		return releaseInfo{}, fmt.Errorf("发布页缺少有效版本号")
	}
	return releaseInfo{
		Version:     version,
		Label:       formatReleaseLabel(rel, asset),
		UpdatedAt:   asset.UpdatedAt,
		Notes:       releaseNotes(rel, version),
		ReleaseURL:  rel.HTMLURL,
		DownloadURL: asset.BrowserDownloadURL,
		AssetName:   asset.Name,
		Size:        asset.Size,
		Digest:      parseSHA256Digest(asset.Digest),
	}, nil
}

// fetchRelease prefers latest.json and falls back to the API when the file is
// missing (older releases) or the network fails.
func fetchRelease() (releaseInfo, error) {
	info, err := fetchManifest()
	if err == nil {
		return info, nil
	}
	fromAPI, apiErr := fetchReleaseFromAPI()
	if apiErr == nil {
		return fromAPI, nil
	}
	return releaseInfo{}, fmt.Errorf("%v；备用接口同样失败：%v", err, apiErr)
}

func finishCheck(status UpdateStatus, recordTime bool) UpdateStatus {
	updater.mu.Lock()
	defer updater.mu.Unlock()
	updater.checking = false
	if updater.applied {
		return updater.status
	}
	if recordTime {
		updater.lastChecked = time.Now()
		markChecked(updater.lastChecked)
	}
	if status.State == "ready" && status.Error == "" && updater.startupErr != "" {
		status.Error = updater.startupErr
	}
	if status.State == "up_to_date" {
		updater.startupErr = ""
	}
	updater.status = status
	return status
}
