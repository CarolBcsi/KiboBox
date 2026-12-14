package updater

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strconv"
	"time"

	"github.com/egoist/mygo"
	"kogyokubox/internal/netproxy"
)

func (UpdateService) Status() UpdateStatus {
	updater.mu.Lock()
	defer updater.mu.Unlock()
	if updater.status.CurrentDisplay == "" {
		updater.status.CurrentDisplay = currentBuild.Display
	}
	return updater.status
}

func (UpdateService) Check(force bool) UpdateStatus {
	updater.mu.Lock()
	if updater.status.CurrentDisplay == "" {
		updater.status.CurrentDisplay = currentBuild.Display
	}
	if updater.applied || updater.applying || updater.checking || updater.downloading {
		s := updater.status
		updater.mu.Unlock()
		return s
	}
	if !force && updater.lastChecked.IsZero() {
		updater.lastChecked = readLastCheck()
	}
	// 自动检查两小时内不重复请求，避免把 GitHub 的匿名配额打光；手动点仍强制检查。
	if !force && !updater.lastChecked.IsZero() && time.Since(updater.lastChecked) < autoCheckTTL {
		s := updater.status
		updater.mu.Unlock()
		return s
	}
	updater.checking = true
	updater.status.State = "checking"
	updater.status.Error = ""
	updater.mu.Unlock()

	rel, err := fetchRelease()
	if err != nil {
		// 失败也记一次时间（内存和落盘都要记），免得这次会话里反复去撞同一个限额。
		if pending, _, perr := readPendingUpdate(); perr == nil {
			if shouldUpdateRelease(pending.TagName, currentBuild.Version) {
				return finishCheck(UpdateStatus{
					State:           "ready",
					CurrentDisplay:  currentBuild.Display,
					LatestLabel:     pending.Label,
					LatestUpdatedAt: pending.UpdatedAt,
					Notes:           pending.Notes,
					ReleaseURL:      pending.ReleaseURL,
					DownloadURL:     pending.DownloadURL,
					Downloaded:      pending.Size,
					Total:           pending.Size,
				}, true)
			}
			clearPendingFiles()
		}
		return finishCheck(UpdateStatus{
			State:          "error",
			CurrentDisplay: currentBuild.Display,
			ReleaseURL:     releasePageURL(),
			Error:          err.Error(),
		}, true)
	}

	remoteHash := rel.Digest

	// 严格按版本号判断是否需要更新：只要远端版本号不高于本地（包括同版本不同构建），
	// 一律不触发更新；仅当远端版本号严格更高时才提示升级。
	hasUpdate := shouldUpdateRelease(rel.Version, currentBuild.Version)

	if !hasUpdate {
		clearPendingFiles()
		return finishCheck(UpdateStatus{
			State:           "up_to_date",
			CurrentDisplay:  currentBuild.Display,
			LatestLabel:     rel.Label,
			LatestUpdatedAt: rel.UpdatedAt,
			Notes:           rel.Notes,
			ReleaseURL:      rel.ReleaseURL,
			DownloadURL:     rel.DownloadURL,
		}, true)
	}

	if pending, _, perr := readPendingUpdate(); perr == nil {
		samePending := (remoteHash != "" && pending.Digest == remoteHash) ||
			(remoteHash == "" && pending.Size == rel.Size && pending.UpdatedAt == rel.UpdatedAt)
		if samePending {
			return finishCheck(UpdateStatus{
				State:           "ready",
				CurrentDisplay:  currentBuild.Display,
				LatestLabel:     rel.Label,
				LatestUpdatedAt: rel.UpdatedAt,
				Notes:           rel.Notes,
				ReleaseURL:      rel.ReleaseURL,
				DownloadURL:     rel.DownloadURL,
				Downloaded:      rel.Size,
				Total:           rel.Size,
			}, true)
		}
	}

	updater.mu.Lock()
	updater.checking = false
	updater.downloading = true
	updater.lastChecked = time.Now()
	markChecked(updater.lastChecked)
	updater.status = UpdateStatus{
		State:           "downloading",
		CurrentDisplay:  currentBuild.Display,
		LatestLabel:     rel.Label,
		LatestUpdatedAt: rel.UpdatedAt,
		Notes:           rel.Notes,
		ReleaseURL:      rel.ReleaseURL,
		DownloadURL:     rel.DownloadURL,
		Downloaded:      0,
		Total:           rel.Size,
	}
	s := updater.status
	updater.mu.Unlock()

	go downloadUpdateAsset(rel, remoteHash)
	return s
}

func (UpdateService) ApplyNow(ctx context.Context) error {
	updater.mu.Lock()
	if updater.applied || updater.applying {
		updater.mu.Unlock()
		return errRestartRequired
	}
	updater.applying = true
	updater.mu.Unlock()

	pending, stagedPath, err := readPendingUpdate()
	if err != nil {
		updater.mu.Lock()
		updater.applying = false
		updater.mu.Unlock()
		return fmt.Errorf("还没有就绪的更新包，请先检查更新")
	}
	err = swapExecutableAndRestart(pending, stagedPath, mygo.CallerWindow(ctx), false)
	if err == nil {
		// swapExecutableAndRestart 成功后会在 150ms–1650ms 后异步退出；
		// 这段时间内再次点击也可能进入这里，必须立刻标记为已应用。
		updater.mu.Lock()
		updater.applied = true
		updater.applying = false
		updater.mu.Unlock()
		return nil
	}
	if errors.Is(err, errAlreadyUpdated) {
		updater.mu.Lock()
		updater.applying = false
		updater.startupErr = ""
		updater.status.State = "up_to_date"
		updater.status.Error = ""
		updater.mu.Unlock()
		return errAlreadyUpdated
	}
	if errors.Is(err, errRestartRequired) {
		logUpdateError(err)
		updater.mu.Lock()
		updater.applying = false
		updater.applied = true
		updater.startupErr = ""
		updater.status.State = "applied"
		updater.status.Error = err.Error()
		updater.mu.Unlock()
		return err
	}
	logUpdateError(err)
	updater.mu.Lock()
	updater.applying = false
	updater.mu.Unlock()
	return err
}

// rateLimitError turns GitHub's 403 into something actionable: the anonymous
// quota is 60 requests per hour per IP, and X-RateLimit-Reset says when it is
// back. Telling the user "请稍后再试" without a number is useless.
func rateLimitError(resp *http.Response) error {
	if resp.Header.Get("X-RateLimit-Remaining") == "0" {
		if ts, err := strconv.ParseInt(resp.Header.Get("X-RateLimit-Reset"), 10, 64); err == nil && ts > 0 {
			if wait := time.Until(time.Unix(ts, 0)); wait > 0 {
				return fmt.Errorf("GitHub 接口限额已用完（每小时 60 次），约 %d 分钟后恢复", int(wait.Minutes())+1)
			}
		}
		return fmt.Errorf("GitHub 接口限额已用完（每小时 60 次），请稍后再试")
	}
	return fmt.Errorf("GitHub API 请求受限，请稍后再试")
}

func fetchLatestRelease() (githubRelease, githubAsset, error) {
	client := updateHTTPClient(10 * time.Second)
	req, err := http.NewRequest(http.MethodGet, "https://api.github.com/repos/"+updateRepo+"/releases/latest", nil)
	if err != nil {
		return githubRelease{}, githubAsset{}, err
	}
	req.Header.Set("User-Agent", "KogyokuBox/"+currentBuild.Version)
	req.Header.Set("Accept", "application/vnd.github+json")

	resp, err := client.Do(req)
	if err != nil {
		return githubRelease{}, githubAsset{}, fmt.Errorf("连接 GitHub 失败，请检查网络或代理")
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusForbidden || resp.StatusCode == http.StatusTooManyRequests {
		return githubRelease{}, githubAsset{}, rateLimitError(resp)
	}
	if resp.StatusCode != http.StatusOK {
		return githubRelease{}, githubAsset{}, fmt.Errorf("检查更新失败（HTTP %d）", resp.StatusCode)
	}

	var rel githubRelease
	if err := json.NewDecoder(resp.Body).Decode(&rel); err != nil {
		return githubRelease{}, githubAsset{}, fmt.Errorf("解析更新信息失败")
	}
	if asset, ok := pickReleaseAsset(rel.Assets); ok {
		return rel, asset, nil
	}
	return githubRelease{}, githubAsset{}, fmt.Errorf("最新发布页未找到 Windows 可执行文件")
}

func downloadUpdateAsset(rel releaseInfo, expectedHash string) {
	fail := func(msg string) {
		updater.mu.Lock()
		updater.downloading = false
		updater.status.State = "error"
		updater.status.Error = msg
		updater.mu.Unlock()
	}

	dir, err := updateDir()
	if err != nil {
		fail(err.Error())
		return
	}
	if err := os.MkdirAll(dir, 0700); err != nil {
		fail("无法创建更新缓存目录")
		return
	}
	stagedPath, _ := stagedExePath()
	partPath := stagedPath + ".part"

	client := updateHTTPClient(10 * time.Minute)
	var written int64
	var actualHash string
	usedAssetMirror, err := netproxy.FetchWithMirrorExcluding(client, rel.DownloadURL, rel.ManifestMirror, func(targetURL string) (*http.Request, error) {
		req, err := http.NewRequest(http.MethodGet, targetURL, nil)
		if err != nil {
			return nil, fmt.Errorf("创建下载请求失败")
		}
		req.Header.Set("User-Agent", "KogyokuBox/"+currentBuild.Version)
		return req, nil
	}, func(resp *http.Response, _ string) error {
		if resp.StatusCode != http.StatusOK {
			return fmt.Errorf("下载更新包失败（HTTP %d）", resp.StatusCode)
		}

		updater.mu.Lock()
		updater.status.Downloaded = 0
		updater.mu.Unlock()

		out, err := os.OpenFile(partPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0600)
		if err != nil {
			return fmt.Errorf("无法写入临时更新文件")
		}

		hasher := sha256.New()
		writer := io.MultiWriter(out, hasher)
		buf := make([]byte, 32*1024)
		var curWritten int64
		var lastReport time.Time
		for {
			n, rerr := resp.Body.Read(buf)
			if n > 0 {
				if _, werr := writer.Write(buf[:n]); werr != nil {
					out.Close()
					_ = os.Remove(partPath)
					return fmt.Errorf("写入更新文件时出错")
				}
				curWritten += int64(n)
				if time.Since(lastReport) > 120*time.Millisecond {
					lastReport = time.Now()
					updater.mu.Lock()
					updater.status.Downloaded = curWritten
					updater.mu.Unlock()
				}
			}
			if rerr == io.EOF {
				break
			}
			if rerr != nil {
				out.Close()
				_ = os.Remove(partPath)
				return fmt.Errorf("下载中断，请重试")
			}
		}
		if err := out.Close(); err != nil {
			_ = os.Remove(partPath)
			return fmt.Errorf("保存更新文件失败")
		}

		curHash := hex.EncodeToString(hasher.Sum(nil))
		if rel.Size > 0 && curWritten != rel.Size {
			_ = os.Remove(partPath)
			return fmt.Errorf("更新包大小校验未通过，请重试")
		}
		if expectedHash != "" && curHash != expectedHash {
			_ = os.Remove(partPath)
			return fmt.Errorf("更新包 SHA-256 校验未通过，请重试")
		}
		if ok, err := isWindowsExecutable(partPath); err != nil || !ok {
			_ = os.Remove(partPath)
			return fmt.Errorf("下载内容不是有效的程序文件")
		}
		written = curWritten
		actualHash = curHash
		return nil
	})
	if err != nil {
		fail(err.Error())
		return
	}
	// 清单来自镜像时，仅在安装包从独立不同源下载且 SHA-256/PE 校验全部通过后才信任并落盘 mirrors。
	if rel.ManifestMirror != "" && !netproxy.SameMirrorFamily(rel.ManifestMirror, usedAssetMirror) {
		applyRemoteMirrors(rel.Mirrors)
	}

	_ = os.Remove(stagedPath)
	if err := os.Rename(partPath, stagedPath); err != nil {
		_ = os.Remove(partPath)
		fail("保存更新包失败")
		return
	}

	metaPath, _ := pendingMetaPath()
	meta := pendingUpdate{
		TagName:     rel.Version,
		Label:       rel.Label,
		UpdatedAt:   rel.UpdatedAt,
		Size:        written,
		Digest:      actualHash,
		Notes:       rel.Notes,
		ReleaseURL:  rel.ReleaseURL,
		DownloadURL: rel.DownloadURL,
	}
	payload, _ := json.Marshal(meta)
	tmpMeta := metaPath + ".tmp"
	if err := os.WriteFile(tmpMeta, payload, 0600); err != nil || os.Rename(tmpMeta, metaPath) != nil {
		_ = os.Remove(tmpMeta)
		fail("写入更新记录失败")
		return
	}

	updater.mu.Lock()
	updater.downloading = false
	updater.startupErr = ""
	updater.status.State = "ready"
	updater.status.Downloaded = written
	updater.status.Total = written
	updater.status.Error = ""
	updater.mu.Unlock()
}
