package plugin

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"regexp"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestDeriveCloudSyncCredentials(t *testing.T) {
	hex32 := regexp.MustCompile(`^[0-9a-f]{32}$`)
	hex64 := regexp.MustCompile(`^[0-9a-f]{64}$`)

	c1, err := DeriveCloudSyncCredentials("14682748123", "K7M9-P4X2")
	if err != nil {
		t.Fatalf("DeriveCloudSyncCredentials failed: %v", err)
	}
	c2, err := DeriveCloudSyncCredentials(" 14682748123 ", " K7M9-P4X2 ")
	if err != nil {
		t.Fatalf("DeriveCloudSyncCredentials repeat failed: %v", err)
	}
	if !hex32.MatchString(c1.SlotID) {
		t.Fatalf("SlotID invalid format: %q", c1.SlotID)
	}
	if !hex64.MatchString(c1.AuthToken) {
		t.Fatalf("AuthToken invalid format: %q", c1.AuthToken)
	}
	if len(c1.EncKey) != 32 {
		t.Fatalf("EncKey len=%d, want 32", len(c1.EncKey))
	}
	if c1.SlotID != c2.SlotID || c1.AuthToken != c2.AuthToken || !bytes.Equal(c1.EncKey, c2.EncKey) {
		t.Fatal("DeriveCloudSyncCredentials is not deterministic")
	}

	diffUID, err := DeriveCloudSyncCredentials("14682748124", "K7M9-P4X2")
	if err != nil {
		t.Fatalf("DeriveCloudSyncCredentials diffUID failed: %v", err)
	}
	if diffUID.SlotID == c1.SlotID || diffUID.AuthToken == c1.AuthToken || bytes.Equal(diffUID.EncKey, c1.EncKey) {
		t.Fatal("changing uid must change all derived secrets")
	}

	diffPass, err := DeriveCloudSyncCredentials("14682748123", "k7m9-p4x2")
	if err != nil {
		t.Fatalf("DeriveCloudSyncCredentials diffPass failed: %v", err)
	}
	if diffPass.SlotID == c1.SlotID || diffPass.AuthToken == c1.AuthToken || bytes.Equal(diffPass.EncKey, c1.EncKey) {
		t.Fatal("changing passphrase case must change all derived secrets")
	}

	if _, err := DeriveCloudSyncCredentials("", "K7M9-P4X2"); err == nil {
		t.Fatal("expected error for empty uid")
	}
	if _, err := DeriveCloudSyncCredentials("14682748123", "12345"); err == nil {
		t.Fatal("expected error for passphrase shorter than 6 runes")
	}
}

func TestEncryptDecryptCloudSyncPayload(t *testing.T) {
	creds, err := DeriveCloudSyncCredentials("14682748123", "K7M9-P4X2")
	if err != nil {
		t.Fatalf("DeriveCloudSyncCredentials failed: %v", err)
	}
	plain := []byte(`{"inventory":{"player_uid":"14682748123","player_name":"夏川真凉","stamina":{"current":120,"max":300}}}`)
	now := time.Unix(1765783200, 0)

	envBytes, err := EncryptCloudSyncPayload(plain, creds.SlotID, creds.EncKey, now)
	if err != nil {
		t.Fatalf("EncryptCloudSyncPayload failed: %v", err)
	}

	var env cloudSyncEnvelope
	if err := json.Unmarshal(envBytes, &env); err != nil {
		t.Fatalf("unmarshal envelope failed: %v", err)
	}
	if env.Version != 1 || env.Alg != "A256GCM" || env.Comp != "gzip" || env.UpdatedAt != 1765783200 {
		t.Fatalf("unexpected envelope header: %+v", env)
	}

	got, err := DecryptCloudSyncPayload(envBytes, creds.SlotID, creds.EncKey)
	if err != nil {
		t.Fatalf("DecryptCloudSyncPayload failed: %v", err)
	}
	if !bytes.Equal(got, plain) {
		t.Fatalf("decrypted mismatch: got=%s want=%s", got, plain)
	}

	// 篡改 slotID（AAD 不匹配）
	if _, err := DecryptCloudSyncPayload(envBytes, strings.Repeat("a", 32), creds.EncKey); err == nil {
		t.Fatal("expected error when slotID AAD does not match")
	}

	// 更换 encKey
	wrongKey := append([]byte(nil), creds.EncKey...)
	wrongKey[0] ^= 0xff
	if _, err := DecryptCloudSyncPayload(envBytes, creds.SlotID, wrongKey); err == nil {
		t.Fatal("expected error when encKey is wrong")
	}

	// 篡改 ciphertext
	ct, err := base64.StdEncoding.DecodeString(env.Ciphertext)
	if err != nil {
		t.Fatalf("decode ciphertext failed: %v", err)
	}
	ct[len(ct)-1] ^= 0x01
	env.Ciphertext = base64.StdEncoding.EncodeToString(ct)
	tampered, _ := json.Marshal(env)
	if _, err := DecryptCloudSyncPayload(tampered, creds.SlotID, creds.EncKey); err == nil {
		t.Fatal("expected error when ciphertext is tampered")
	}

	// 随机口令格式校验
	passRe := regexp.MustCompile(`^[ABCDEFGHJKLMNPQRSTUVWXYZ23456789]{4}-[ABCDEFGHJKLMNPQRSTUVWXYZ23456789]{4}$`)
	for range 8 {
		p, err := GenerateCloudSyncPassphrase()
		if err != nil {
			t.Fatalf("GenerateCloudSyncPassphrase failed: %v", err)
		}
		if !passRe.MatchString(p) {
			t.Fatalf("generated passphrase format invalid: %q", p)
		}
	}
}

func TestUploadPetPluginCacheEncryptedAndDedup(t *testing.T) {
	t.Setenv("LOCALAPPDATA", t.TempDir())

	// 空 Endpoint 应回落默认官方节点
	defEndpoint, err := normalizeCloudSyncEndpoint("")
	if err != nil || defEndpoint != DefaultCloudSyncEndpoint {
		t.Fatalf("normalizeCloudSyncEndpoint(\"\") = (%q, %v), want %q", defEndpoint, err, DefaultCloudSyncEndpoint)
	}

	snap := &PetPluginSnapshot{
		PetsRaw:      json.RawMessage(`{"total_pets":1,"pets":[{"guid":"p1"}]}`),
		InventoryRaw: json.RawMessage(`{"player_uid":"14682748123","stamina":{"current":120,"max":300}}`),
	}
	if err := WritePetPluginCache(snap, time.Date(2026, 12, 15, 15, 0, 0, 0, time.UTC)); err != nil {
		t.Fatalf("WritePetPluginCache failed: %v", err)
	}
	cachePath, err := petPluginCachePath()
	if err != nil {
		t.Fatalf("petPluginCachePath failed: %v", err)
	}
	wantPlain, err := os.ReadFile(cachePath)
	if err != nil {
		t.Fatalf("read cache file failed: %v", err)
	}

	creds1, err := DeriveCloudSyncCredentials("14682748123", "K7M9-P4X2")
	if err != nil {
		t.Fatalf("DeriveCloudSyncCredentials failed: %v", err)
	}

	var calls atomic.Int32
	var gotMethod, gotPath, gotAuth, gotCT, gotUA string
	var gotBody []byte
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		gotMethod = r.Method
		gotPath = r.URL.Path
		gotAuth = r.Header.Get("Authorization")
		gotCT = r.Header.Get("Content-Type")
		gotUA = r.Header.Get("User-Agent")
		gotBody, _ = io.ReadAll(r.Body)
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	defer srv.Close()

	cfg := CloudSyncConfig{
		Enabled:    true,
		Endpoint:   "  " + srv.URL + "/  ",
		Passphrase: "K7M9-P4X2",
		UserAgent:  "KogyokuBox/0.5.5",
	}

	res, err := UploadPetPluginCache(srv.Client(), cfg, "")
	if err != nil {
		t.Fatalf("UploadPetPluginCache first upload failed: %v", err)
	}
	if res.Skipped || res.Hash == "" || res.Bytes != len(gotBody) || res.SyncedAt.IsZero() {
		t.Fatalf("unexpected first upload result: %+v", res)
	}
	if res.PlayerUID != "14682748123" || res.SlotID != creds1.SlotID {
		t.Fatalf("unexpected result identity: %+v", res)
	}
	if gotMethod != http.MethodPut ||
		gotPath != "/v1/slots/"+creds1.SlotID ||
		gotAuth != "Bearer "+creds1.AuthToken ||
		gotCT != "application/json" ||
		gotUA != "KogyokuBox/0.5.5" {
		t.Fatalf("unexpected request metadata: method=%q path=%q auth=%q ct=%q ua=%q", gotMethod, gotPath, gotAuth, gotCT, gotUA)
	}
	if bytes.Contains(gotBody, []byte("14682748123")) {
		t.Fatal("uploaded envelope must not contain plaintext player_uid")
	}
	decrypted, err := DecryptCloudSyncPayload(gotBody, creds1.SlotID, creds1.EncKey)
	if err != nil {
		t.Fatalf("DecryptCloudSyncPayload failed: %v", err)
	}
	if !bytes.Equal(decrypted, wantPlain) {
		t.Fatal("decrypted payload does not match snapshot.json")
	}

	// 相同明文 + 相同口令应直接跳过
	res2, err := UploadPetPluginCache(srv.Client(), cfg, res.Hash)
	if err != nil {
		t.Fatalf("UploadPetPluginCache dedup failed: %v", err)
	}
	if !res2.Skipped || calls.Load() != 1 {
		t.Fatalf("expected skipped second upload, got res=%+v calls=%d", res2, calls.Load())
	}

	// 修改口令后，即使明文未变也应重新上传至新槽位
	cfg2 := cfg
	cfg2.Passphrase = "N8Q3-W5Y7"
	creds2, _ := DeriveCloudSyncCredentials("14682748123", cfg2.Passphrase)
	res3, err := UploadPetPluginCache(srv.Client(), cfg2, res.Hash)
	if err != nil {
		t.Fatalf("UploadPetPluginCache after passphrase change failed: %v", err)
	}
	if res3.Skipped || calls.Load() != 2 || gotPath != "/v1/slots/"+creds2.SlotID || gotAuth != "Bearer "+creds2.AuthToken {
		t.Fatalf("expected re-upload to new slot, got res=%+v calls=%d path=%q", res3, calls.Load(), gotPath)
	}
}

func TestUploadPetPluginCacheErrors(t *testing.T) {
	t.Setenv("LOCALAPPDATA", t.TempDir())

	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		http.Error(w, "forbidden", http.StatusForbidden)
	}))
	defer srv.Close()

	// 口令不足 6 位，不应发网络请求
	if _, err := UploadPetPluginCache(srv.Client(), CloudSyncConfig{Endpoint: srv.URL, Passphrase: "12345"}, ""); err == nil || !strings.Contains(err.Error(), "同步口令") {
		t.Fatalf("expected short passphrase error, got %v", err)
	}
	if calls.Load() != 0 {
		t.Fatalf("expected 0 HTTP calls for invalid passphrase, got %d", calls.Load())
	}

	// 无效 URL，不应发网络请求
	if _, err := UploadPetPluginCache(srv.Client(), CloudSyncConfig{Endpoint: "ftp://example.com", Passphrase: "K7M9-P4X2"}, ""); err == nil {
		t.Fatal("expected invalid endpoint error")
	}

	// 无本地快照文件
	if _, err := UploadPetPluginCache(srv.Client(), CloudSyncConfig{Endpoint: srv.URL, Passphrase: "K7M9-P4X2"}, ""); err == nil || !strings.Contains(err.Error(), "尚无本地同步快照") {
		t.Fatalf("expected missing snapshot error, got %v", err)
	}

	// 缺少 player_uid，不应发网络请求
	snapNoUID := &PetPluginSnapshot{
		PetsRaw:      json.RawMessage(`{"total_pets":0,"pets":[]}`),
		InventoryRaw: json.RawMessage(`{"stamina":{"current":80,"max":300}}`),
	}
	if err := WritePetPluginCache(snapNoUID, time.Now()); err != nil {
		t.Fatalf("WritePetPluginCache failed: %v", err)
	}
	if _, err := UploadPetPluginCache(srv.Client(), CloudSyncConfig{Endpoint: srv.URL, Passphrase: "K7M9-P4X2"}, ""); err == nil || !strings.Contains(err.Error(), "UID") {
		t.Fatalf("expected missing player_uid error, got %v", err)
	}
	if calls.Load() != 0 {
		t.Fatalf("expected 0 HTTP calls when player_uid missing, got %d", calls.Load())
	}

	// 带 player_uid 时服务端返回 403，应返回可读中文错误
	snapWithUID := &PetPluginSnapshot{
		PetsRaw:      json.RawMessage(`{"total_pets":0,"pets":[]}`),
		InventoryRaw: json.RawMessage(`{"player_uid":"14682748123","stamina":{"current":80,"max":300}}`),
	}
	if err := WritePetPluginCache(snapWithUID, time.Now()); err != nil {
		t.Fatalf("WritePetPluginCache failed: %v", err)
	}
	if _, err := UploadPetPluginCache(srv.Client(), CloudSyncConfig{Endpoint: srv.URL, Passphrase: "K7M9-P4X2"}, ""); err == nil || !strings.Contains(err.Error(), "HTTP 403") {
		t.Fatalf("expected HTTP 403 error, got %v", err)
	}
	if calls.Load() != 1 {
		t.Fatalf("expected 1 HTTP call, got %d", calls.Load())
	}
}
