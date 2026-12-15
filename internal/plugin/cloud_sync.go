package plugin

import (
	"bytes"
	"compress/gzip"
	"crypto/aes"
	"crypto/cipher"
	"crypto/hkdf"
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"
	"unicode/utf8"
)

const (
	// DefaultCloudSyncEndpoint 是内置的默认官方同步节点；用户在高级设置中填写自定义地址时可覆盖。
	DefaultCloudSyncEndpoint = "https://little-pond-2198-kogyoku.shiodome-official.workers.dev"
	// CloudSyncMinPassphrase 约束同步口令的最短字符数（按 Unicode 字符数计）。
	CloudSyncMinPassphrase = 6

	cloudSyncProtocolPrefix = "kogyoku-sync-v1"
	cloudSyncPBKDF2Iter     = 100000
	cloudSyncEnvelopeVer    = 1
	cloudSyncEnvelopeAlg    = "A256GCM"
	cloudSyncEnvelopeComp   = "gzip"
	cloudSyncNonceLen       = 12
	cloudSyncPassAlphabet   = "ABCDEFGHJKLMNPQRSTUVWXYZ23456789"
)

// CloudSyncConfig 描述云同步推送所需的目标地址与本地口令配置。
type CloudSyncConfig struct {
	Enabled    bool
	Endpoint   string // 留空则回落 DefaultCloudSyncEndpoint
	Passphrase string
	UserAgent  string
}

// CloudSyncResult 记录单次云同步推送的结果与去重摘要。
type CloudSyncResult struct {
	SyncedAt  time.Time
	Bytes     int
	Hash      string
	Skipped   bool // 与上次已上传槽位与内容哈希一致时为 true
	PlayerUID string
	SlotID    string
}

// CloudSyncCredentials 保存由 player_uid + 同步口令在本地派生出的槽位、鉴权令牌与加密密钥。
type CloudSyncCredentials struct {
	SlotID    string
	AuthToken string
	EncKey    []byte
}

type cloudSyncEnvelope struct {
	Version    int    `json:"v"`
	Alg        string `json:"alg"`
	Comp       string `json:"comp"`
	Nonce      string `json:"nonce"`
	Ciphertext string `json:"ciphertext"`
	UpdatedAt  int64  `json:"updated_at"`
}

func normalizeCloudSyncEndpoint(raw string) (string, error) {
	endpoint := strings.TrimSpace(raw)
	if endpoint == "" {
		endpoint = DefaultCloudSyncEndpoint
	}
	parsed, err := url.Parse(endpoint)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
		return "", errors.New("云同步服务器地址格式无效，需以 http:// 或 https:// 开头")
	}
	return strings.TrimRight(endpoint, "/"), nil
}

// DeriveCloudSyncCredentials 按 v1 跨端冻结协议（PBKDF2-HMAC-SHA256 + HKDF-SHA256）
// 从 player_uid 与同步口令本地派生 slotID、authToken 与 AES-256-GCM 密钥。
func DeriveCloudSyncCredentials(uid, passphrase string) (CloudSyncCredentials, error) {
	uid = strings.TrimSpace(uid)
	if uid == "" {
		return CloudSyncCredentials{}, errors.New("当前快照尚未包含角色 UID，请先完成一次全量游戏同步")
	}
	passphrase = strings.TrimSpace(passphrase)
	if utf8.RuneCountInString(passphrase) < CloudSyncMinPassphrase {
		return CloudSyncCredentials{}, fmt.Errorf("请先设置至少 %d 位同步口令", CloudSyncMinPassphrase)
	}

	masterKey, err := pbkdf2.Key(
		sha256.New,
		passphrase,
		[]byte(cloudSyncProtocolPrefix+":"+uid),
		cloudSyncPBKDF2Iter,
		32,
	)
	if err != nil {
		return CloudSyncCredentials{}, fmt.Errorf("派生云同步主密钥失败：%w", err)
	}

	hkdfSalt := []byte(cloudSyncProtocolPrefix)
	slotRaw, err := hkdf.Key(sha256.New, masterKey, hkdfSalt, "slot-id", 16)
	if err != nil {
		return CloudSyncCredentials{}, fmt.Errorf("派生云同步槽位标识失败：%w", err)
	}
	tokenRaw, err := hkdf.Key(sha256.New, masterKey, hkdfSalt, "auth-token", 32)
	if err != nil {
		return CloudSyncCredentials{}, fmt.Errorf("派生云同步鉴权令牌失败：%w", err)
	}
	encKey, err := hkdf.Key(sha256.New, masterKey, hkdfSalt, "aes-gcm-key", 32)
	if err != nil {
		return CloudSyncCredentials{}, fmt.Errorf("派生云同步加密密钥失败：%w", err)
	}

	return CloudSyncCredentials{
		SlotID:    hex.EncodeToString(slotRaw),
		AuthToken: hex.EncodeToString(tokenRaw),
		EncKey:    encKey,
	}, nil
}

// EncryptCloudSyncPayload 对明文载荷做 gzip 压缩 + AES-256-GCM 加密，并封装为 v1 JSON 信封。
func EncryptCloudSyncPayload(plain []byte, slotID string, encKey []byte, now time.Time) ([]byte, error) {
	slotID = strings.TrimSpace(slotID)
	if slotID == "" {
		return nil, errors.New("云同步槽位标识不能为空")
	}
	if len(encKey) != 32 {
		return nil, errors.New("云同步加密密钥长度无效")
	}

	var gzBuf bytes.Buffer
	gz := gzip.NewWriter(&gzBuf)
	if _, err := gz.Write(plain); err != nil {
		_ = gz.Close()
		return nil, fmt.Errorf("压缩同步快照失败：%w", err)
	}
	if err := gz.Close(); err != nil {
		return nil, fmt.Errorf("结束快照压缩失败：%w", err)
	}

	block, err := aes.NewCipher(encKey)
	if err != nil {
		return nil, fmt.Errorf("初始化加密器失败：%w", err)
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, fmt.Errorf("初始化 GCM 失败：%w", err)
	}

	nonce := make([]byte, cloudSyncNonceLen)
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return nil, fmt.Errorf("生成加密随机数失败：%w", err)
	}

	aad := []byte(cloudSyncProtocolPrefix + ":" + slotID)
	sealed := gcm.Seal(nil, nonce, gzBuf.Bytes(), aad)
	if now.IsZero() {
		now = time.Now()
	}

	env := cloudSyncEnvelope{
		Version:    cloudSyncEnvelopeVer,
		Alg:        cloudSyncEnvelopeAlg,
		Comp:       cloudSyncEnvelopeComp,
		Nonce:      base64.StdEncoding.EncodeToString(nonce),
		Ciphertext: base64.StdEncoding.EncodeToString(sealed),
		UpdatedAt:  now.Unix(),
	}
	encoded, err := json.Marshal(env)
	if err != nil {
		return nil, fmt.Errorf("编码密文信封失败：%w", err)
	}
	return encoded, nil
}

// DecryptCloudSyncPayload 校验并解密 v1 密文信封，还原原始 snapshot.json 明文字节。
func DecryptCloudSyncPayload(envelopeJSON []byte, slotID string, encKey []byte) ([]byte, error) {
	slotID = strings.TrimSpace(slotID)
	if slotID == "" {
		return nil, errors.New("云同步槽位标识不能为空")
	}
	if len(encKey) != 32 {
		return nil, errors.New("云同步加密密钥长度无效")
	}

	var env cloudSyncEnvelope
	if err := json.Unmarshal(envelopeJSON, &env); err != nil {
		return nil, fmt.Errorf("解析密文信封失败：%w", err)
	}
	if env.Version != cloudSyncEnvelopeVer || env.Alg != cloudSyncEnvelopeAlg || env.Comp != cloudSyncEnvelopeComp {
		return nil, errors.New("不支持的云同步密文信封格式")
	}
	nonce, err := base64.StdEncoding.DecodeString(env.Nonce)
	if err != nil || len(nonce) != cloudSyncNonceLen {
		return nil, errors.New("密文信封 nonce 无效")
	}
	ciphertext, err := base64.StdEncoding.DecodeString(env.Ciphertext)
	if err != nil || len(ciphertext) == 0 {
		return nil, errors.New("密文信封密文内容无效")
	}

	block, err := aes.NewCipher(encKey)
	if err != nil {
		return nil, fmt.Errorf("初始化解密器失败：%w", err)
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, fmt.Errorf("初始化 GCM 失败：%w", err)
	}

	aad := []byte(cloudSyncProtocolPrefix + ":" + slotID)
	compressed, err := gcm.Open(nil, nonce, ciphertext, aad)
	if err != nil {
		return nil, fmt.Errorf("解密同步快照失败：%w", err)
	}

	gz, err := gzip.NewReader(bytes.NewReader(compressed))
	if err != nil {
		return nil, fmt.Errorf("读取压缩快照失败：%w", err)
	}
	defer gz.Close()

	plain, err := io.ReadAll(gz)
	if err != nil {
		return nil, fmt.Errorf("解压同步快照失败：%w", err)
	}
	return plain, nil
}

// GenerateCloudSyncPassphrase 使用密码学随机数生成 8 位无歧义配对口令（格式 XXXX-XXXX）。
func GenerateCloudSyncPassphrase() (string, error) {
	const totalChars = 8
	buf := make([]byte, totalChars)
	if _, err := io.ReadFull(rand.Reader, buf); err != nil {
		return "", fmt.Errorf("生成同步口令失败：%w", err)
	}
	var out [totalChars + 1]byte
	for i := 0; i < totalChars; i++ {
		ch := cloudSyncPassAlphabet[int(buf[i])%len(cloudSyncPassAlphabet)]
		if i < 4 {
			out[i] = ch
		} else {
			out[i+1] = ch
		}
	}
	out[4] = '-'
	return string(out[:]), nil
}

// ExtractPlayerUIDFromCache 从 snapshot.json 原始字节提取 inventory.player_uid。
func ExtractPlayerUIDFromCache(raw []byte) string {
	var meta struct {
		Inventory struct {
			PlayerUID json.RawMessage `json:"player_uid"`
		} `json:"inventory"`
	}
	if err := json.Unmarshal(raw, &meta); err != nil {
		return ""
	}
	val := bytes.TrimSpace(meta.Inventory.PlayerUID)
	if len(val) == 0 || bytes.Equal(val, []byte("null")) {
		return ""
	}
	var asString string
	if err := json.Unmarshal(val, &asString); err == nil {
		return strings.TrimSpace(asString)
	}
	return strings.TrimSpace(string(val))
}

// ReadCachedPlayerUID 读取本机落盘的 snapshot.json 并返回其中的 player_uid（失败返回空串）。
func ReadCachedPlayerUID() string {
	cachePath, err := petPluginCachePath()
	if err != nil {
		return ""
	}
	raw, err := os.ReadFile(cachePath)
	if err != nil || len(bytes.TrimSpace(raw)) == 0 {
		return ""
	}
	return ExtractPlayerUIDFromCache(raw)
}

// UploadPetPluginCache 读取本机已落盘的 snapshot.json，基于 player_uid 与口令派生凭据，
// 做 gzip + AES-256-GCM 加密后以 PUT 推送至 /v1/slots/{slotID}。
// 当 lastHash 非空且与本次 "slotID:sha256(raw)" 一致时直接跳过重复上传。
func UploadPetPluginCache(client *http.Client, cfg CloudSyncConfig, lastHash string) (CloudSyncResult, error) {
	endpoint, err := normalizeCloudSyncEndpoint(cfg.Endpoint)
	if err != nil {
		return CloudSyncResult{}, err
	}
	passphrase := strings.TrimSpace(cfg.Passphrase)
	if utf8.RuneCountInString(passphrase) < CloudSyncMinPassphrase {
		return CloudSyncResult{}, fmt.Errorf("请先设置至少 %d 位同步口令", CloudSyncMinPassphrase)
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

	uid := ExtractPlayerUIDFromCache(raw)
	if uid == "" {
		return CloudSyncResult{}, errors.New("当前快照尚未包含角色 UID，请先完成一次全量游戏同步")
	}

	creds, err := DeriveCloudSyncCredentials(uid, passphrase)
	if err != nil {
		return CloudSyncResult{}, err
	}

	sum := sha256.Sum256(raw)
	dedupKey := creds.SlotID + ":" + hex.EncodeToString(sum[:])
	if lastHash != "" && strings.EqualFold(strings.TrimSpace(lastHash), dedupKey) {
		return CloudSyncResult{
			Bytes:     len(raw),
			Hash:      dedupKey,
			Skipped:   true,
			PlayerUID: uid,
			SlotID:    creds.SlotID,
		}, nil
	}

	now := time.Now()
	envelope, err := EncryptCloudSyncPayload(raw, creds.SlotID, creds.EncKey, now)
	if err != nil {
		return CloudSyncResult{}, err
	}

	if client == nil {
		client = &http.Client{Timeout: 15 * time.Second}
	}
	targetURL := endpoint + "/v1/slots/" + creds.SlotID
	req, err := http.NewRequest(http.MethodPut, targetURL, bytes.NewReader(envelope))
	if err != nil {
		return CloudSyncResult{}, fmt.Errorf("构造云同步请求失败：%w", err)
	}
	req.Header.Set("Authorization", "Bearer "+creds.AuthToken)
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
		SyncedAt:  now,
		Bytes:     len(envelope),
		Hash:      dedupKey,
		PlayerUID: uid,
		SlotID:    creds.SlotID,
	}, nil
}
