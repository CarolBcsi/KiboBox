package data

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadCodexAndCacheMerge(t *testing.T) {
	t.Setenv("LOCALAPPDATA", t.TempDir())
	c := ReloadCodex()
	if len(c.Heroes) < 20 {
		t.Fatalf("expected >= 20 heroes in codex, got %d", len(c.Heroes))
	}
	if len(c.Souls) < 50 {
		t.Fatalf("expected >= 50 souls in codex, got %d", len(c.Souls))
	}
	h, ok := c.Hero(101010)
	if !ok || h.Name != "涂山小玉" || len(h.Skills) == 0 || h.Intro == "" {
		t.Fatalf("unexpected hero 101010: ok=%v %+v", ok, h)
	}
	s, ok := c.Soul(10122)
	if !ok || s.Name != "花之舞" || s.BaseHP == 0 || s.MaxHP == 0 || s.SkillDescMin == "" {
		t.Fatalf("unexpected soul 10122: ok=%v %+v", ok, s)
	}
	// 验证本地运行时缓存覆盖生效
	cachePath := CodexCachePath()
	if err := os.MkdirAll(filepath.Dir(cachePath), 0o700); err != nil {
		t.Fatal(err)
	}
	cacheJSON := `{"schema":1,"heroes":{"104001":{"id":104001,"constellations":[{"rank":1,"name":"一刃断影","desc":"暴击率提升12%"}]}}}`
	if err := os.WriteFile(cachePath, []byte(cacheJSON), 0o600); err != nil {
		t.Fatal(err)
	}
	c2 := ReloadCodex()
	chiyo, ok := c2.Hero(104001)
	if !ok || len(chiyo.Constellations) != 1 || chiyo.Constellations[0].Name != "一刃断影" {
		t.Fatalf("expected cached constellation merged for 104001, got %+v", chiyo)
	}
}

func TestMergeSoulDetailPreservesSubStatFmt(t *testing.T) {
	base := SoulDetail{ID: 10164, Name: "斩尽妖影", Stars: 5}
	inc := SoulDetail{ID: 10164, SubStatName: "暴击伤害", SubStatFmt: "7.5% → 45.75%"}
	merged := mergeSoulDetail(base, inc)
	if merged.SubStatFmt != "7.5% → 45.75%" {
		t.Fatalf("expected SubStatFmt merged, got %q", merged.SubStatFmt)
	}
	if merged.SubStatName != "暴击伤害" {
		t.Fatalf("expected SubStatName merged, got %q", merged.SubStatName)
	}
}
