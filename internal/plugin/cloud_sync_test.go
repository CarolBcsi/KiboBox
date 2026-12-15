package plugin

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestUploadPetPluginCacheSuccessAndDedup(t *testing.T) {
	t.Setenv("LOCALAPPDATA", t.TempDir())

	snap := &PetPluginSnapshot{
		PetsRaw:      json.RawMessage(`{"total_pets":1,"pets":[{"guid":"p1"}]}`),
		InventoryRaw: json.RawMessage(`{"stamina":{"current":120,"max":300}}`),
	}
	if err := WritePetPluginCache(snap, time.Date(2026, 12, 15, 15, 0, 0, 0, time.UTC)); err != nil {
		t.Fatalf("WritePetPluginCache failed: %v", err)
	}
	cachePath, err := petPluginCachePath()
	if err != nil {
		t.Fatalf("petPluginCachePath failed: %v", err)
	}
	wantBody, err := os.ReadFile(cachePath)
	if err != nil {
		t.Fatalf("read cache file failed: %v", err)
	}

	var calls atomic.Int32
	var gotMethod, gotAuth, gotCT, gotUA string
	var gotBody []byte
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		gotMethod = r.Method
		gotAuth = r.Header.Get("Authorization")
		gotCT = r.Header.Get("Content-Type")
		gotUA = r.Header.Get("User-Agent")
		gotBody, _ = io.ReadAll(r.Body)
		w.WriteHeader(http.StatusNoContent)
	}))
	defer srv.Close()

	cfg := CloudSyncConfig{
		Enabled:   true,
		Endpoint:  "  " + srv.URL + "/snapshot  ",
		Token:     "test-token-123",
		UserAgent: "KogyokuBox/0.5.5",
	}

	res, err := UploadPetPluginCache(srv.Client(), cfg, "")
	if err != nil {
		t.Fatalf("UploadPetPluginCache first upload failed: %v", err)
	}
	if res.Skipped || res.Hash == "" || res.Bytes != len(wantBody) || res.SyncedAt.IsZero() {
		t.Fatalf("unexpected first result: %+v", res)
	}
	if calls.Load() != 1 {
		t.Fatalf("server calls = %d, want 1", calls.Load())
	}
	if gotMethod != http.MethodPut {
		t.Fatalf("method = %q, want PUT", gotMethod)
	}
	if gotAuth != "Bearer test-token-123" {
		t.Fatalf("Authorization = %q, want Bearer test-token-123", gotAuth)
	}
	if gotCT != "application/json" {
		t.Fatalf("Content-Type = %q, want application/json", gotCT)
	}
	if gotUA != "KogyokuBox/0.5.5" {
		t.Fatalf("User-Agent = %q, want KogyokuBox/0.5.5", gotUA)
	}
	if !bytes.Equal(gotBody, wantBody) {
		t.Fatalf("uploaded body mismatch: got %d bytes, want %d bytes", len(gotBody), len(wantBody))
	}

	// 第二次传入相同哈希时应跳过重复上传，不发请求
	res2, err := UploadPetPluginCache(srv.Client(), cfg, res.Hash)
	if err != nil {
		t.Fatalf("UploadPetPluginCache dedup failed: %v", err)
	}
	if !res2.Skipped || res2.Hash != res.Hash {
		t.Fatalf("expected Skipped=true with same hash, got %+v", res2)
	}
	if calls.Load() != 1 {
		t.Fatalf("server calls after dedup = %d, want 1", calls.Load())
	}
}

func TestUploadPetPluginCacheErrors(t *testing.T) {
	t.Setenv("LOCALAPPDATA", t.TempDir())

	// 1. 非法 URL
	if _, err := UploadPetPluginCache(nil, CloudSyncConfig{Endpoint: "ftp://example.com", Token: "t"}, ""); err == nil {
		t.Fatal("expected error for invalid URL scheme")
	}

	// 2. 空 Token
	if _, err := UploadPetPluginCache(nil, CloudSyncConfig{Endpoint: "https://example.com", Token: "   "}, ""); err == nil {
		t.Fatal("expected error for empty token")
	}

	// 3. 缺少本地 snapshot.json
	if _, err := UploadPetPluginCache(nil, CloudSyncConfig{Endpoint: "https://example.com", Token: "t"}, ""); err == nil || !strings.Contains(err.Error(), "尚无本地同步快照") {
		t.Fatalf("expected missing snapshot error, got %v", err)
	}

	// 写入一份合法快照用于测试 HTTP 401 / 500
	snap := &PetPluginSnapshot{
		PetsRaw:      json.RawMessage(`{"total_pets":1,"pets":[]}`),
		InventoryRaw: json.RawMessage(`{}`),
	}
	if err := WritePetPluginCache(snap, time.Now().UTC()); err != nil {
		t.Fatalf("WritePetPluginCache failed: %v", err)
	}

	for _, tc := range []struct {
		code int
		body string
		want string
	}{
		{http.StatusUnauthorized, "unauthorized", "HTTP 401"},
		{http.StatusInternalServerError, "r2 write error", "HTTP 500"},
	} {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(tc.code)
			_, _ = w.Write([]byte(tc.body))
		}))
		_, err := UploadPetPluginCache(srv.Client(), CloudSyncConfig{Endpoint: srv.URL, Token: "bad"}, "")
		srv.Close()
		if err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Fatalf("status %d: got err=%v, want substring %q", tc.code, err, tc.want)
		}
	}
}
