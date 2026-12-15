package plugin

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"
)

// CloudSyncConfig 描述云同步推送所需的目标地址与鉴权配置。
// 后续多用户阶段可在此结构扩展口令或加密参数，保持 UI 与上传层解耦。
type CloudSyncConfig struct {
	Enabled   bool
	Endpoint  string
	Token     string
	UserAgent string
}

// CloudSyncResult 记录单次云同步推送的结果与去重摘要。
type CloudSyncResult struct {
	SyncedAt time.Time
	Bytes    int
	Hash     string
	Skipped  bool // 与上次已上传内容哈希一致时为 true
}

func normalizeCloudSyncEndpoint(raw string) (string, error) {
	endpoint := strings.TrimSpace(raw)
	if endpoint == "" {
		return "", errors.New("请先填写云同步 Worker 地址")
	}
	parsed, err := url.Parse(endpoint)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
		return "", errors.New("云同步 Worker 地址格式无效，需以 http:// 或 https:// 开头")
	}
	return endpoint, nil
}

// UploadPetPluginCache 读取本机已落盘的 snapshot.json 并以 PUT 推送至云端网关。
// 当 lastHash 非空且与本次快照内容 SHA-256 一致时直接跳过重复上传。
func UploadPetPluginCache(client *http.Client, cfg CloudSyncConfig, lastHash string) (CloudSyncResult, error) {
	endpoint, err := normalizeCloudSyncEndpoint(cfg.Endpoint)
	if err != nil {
		return CloudSyncResult{}, err
	}
	token := strings.TrimSpace(cfg.Token)
	if token == "" {
		return CloudSyncResult{}, errors.New("请先填写云同步访问令牌")
	}
	cachePath, err := petPluginCachePath()
	if err != nil {
		return CloudSyncResult{}, fmt.Errorf("无法定位本地快照目录：%w", err)
	}
	raw, err := os.ReadFile(cachePath)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return CloudSyncResult{}, errors.New("尚无本地同步快照，请先同步一次游戏数据")
		}
		return CloudSyncResult{}, fmt.Errorf("读取本地同步快照失败：%w", err)
	}
	if len(bytes.TrimSpace(raw)) == 0 {
		return CloudSyncResult{}, errors.New("尚无本地同步快照，请先同步一次游戏数据")
	}

	sum := sha256.Sum256(raw)
	hash := hex.EncodeToString(sum[:])
	if lastHash != "" && strings.EqualFold(strings.TrimSpace(lastHash), hash) {
		return CloudSyncResult{
			Bytes:   len(raw),
			Hash:    hash,
			Skipped: true,
		}, nil
	}

	if client == nil {
		client = &http.Client{Timeout: 15 * time.Second}
	}
	req, err := http.NewRequest(http.MethodPut, endpoint, bytes.NewReader(raw))
	if err != nil {
		return CloudSyncResult{}, fmt.Errorf("构造云同步请求失败：%w", err)
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")
	ua := strings.TrimSpace(cfg.UserAgent)
	if ua == "" {
		ua = "KogyokuBox"
	}
	req.Header.Set("User-Agent", ua)

	resp, err := client.Do(req)
	if err != nil {
		return CloudSyncResult{}, fmt.Errorf("云同步请求失败：%w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		snippetBytes, _ := io.ReadAll(io.LimitReader(resp.Body, 256))
		snippet := strings.TrimSpace(string(snippetBytes))
		if snippet != "" {
			return CloudSyncResult{}, fmt.Errorf("云同步失败（HTTP %d）：%s", resp.StatusCode, snippet)
		}
		return CloudSyncResult{}, fmt.Errorf("云同步失败（HTTP %d）", resp.StatusCode)
	}
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 1024))

	return CloudSyncResult{
		SyncedAt: time.Now(),
		Bytes:    len(raw),
		Hash:     hash,
	}, nil
}
