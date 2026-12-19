package plugin

import (
	"archive/zip"
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func buildModTestZip(t *testing.T, files map[string][]byte) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for name, data := range files {
		f, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := f.Write(data); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func baseModFiles(extra map[string][]byte) map[string][]byte {
	files := map[string][]byte{
		"mod.ini":  []byte("[mod]\nid=kibo.demo\nentry=main.lua\n"),
		"main.lua": []byte("return {}\n"),
	}
	for k, v := range extra {
		files[k] = v
	}
	return files
}

func TestInstallPetPluginModZipSkipsJunkFiles(t *testing.T) {
	liveDir := t.TempDir()
	// 根目录文件放进单层目录，验证跳过 __MACOSX 后仍能正确剥离顶层目录。
	raw := buildModTestZip(t, map[string][]byte{
		"kibo.demo-main/mod.ini":            []byte("[mod]\nid=kibo.demo\nentry=main.lua\n"),
		"kibo.demo-main/main.lua":           []byte("return {}\n"),
		"__MACOSX/kibo.demo-main/._mod.ini": []byte("junk"),
		"__MACOSX/kibo.demo-main/main.lua":  []byte("junk"),
		"kibo.demo-main/.DS_Store":          []byte("junk"),
		"kibo.demo-main/Thumbs.db":          []byte("junk"),
		"kibo.demo-main/.gitignore":         []byte("*.log\n"),
		"kibo.demo-main/.gitattributes":     []byte("* text=auto\n"),
		"kibo.demo-main/.git/config":        []byte("[core]\n"),
		"kibo.demo-main/sub/.DS_Store":      []byte("junk"),
	})

	modID, err := InstallPetPluginModZip(raw, liveDir)
	if err != nil {
		t.Fatalf("包含系统垃圾文件的模组应可安装：%v", err)
	}
	if modID != "kibo.demo" {
		t.Fatalf("modID=%q", modID)
	}
	modDir := filepath.Join(liveDir, "runtime", "mods", "kibo.demo")
	for _, rel := range []string{"mod.ini", "main.lua"} {
		if _, err := os.Stat(filepath.Join(modDir, rel)); err != nil {
			t.Fatalf("缺少模组文件 %s：%v", rel, err)
		}
	}
	for _, rel := range []string{".DS_Store", "Thumbs.db", ".gitignore", ".gitattributes", filepath.Join(".git", "config"), filepath.Join("sub", ".DS_Store")} {
		if _, err := os.Stat(filepath.Join(modDir, rel)); !os.IsNotExist(err) {
			t.Fatalf("垃圾文件不应被解压：%s", rel)
		}
	}

	// 根目录直接放 mod.ini 时，根目录的系统/Git 元数据同样应跳过。
	rootLive := t.TempDir()
	rootRaw := buildModTestZip(t, baseModFiles(map[string][]byte{
		".DS_Store":      []byte("junk"),
		"Thumbs.db":      []byte("junk"),
		".gitignore":     []byte("*.log\n"),
		".gitattributes": []byte("* text=auto\n"),
	}))
	if modID, err := InstallPetPluginModZip(rootRaw, rootLive); err != nil || modID != "kibo.demo" {
		t.Fatalf("根目录伪垃圾文件导致拒装：modID=%q err=%v", modID, err)
	}
}

func TestInstallPetPluginModZipRejectsNonRegularWithName(t *testing.T) {
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for name, data := range baseModFiles(nil) {
		f, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := f.Write(data); err != nil {
			t.Fatal(err)
		}
	}
	link := &zip.FileHeader{Name: "link.lua", Method: zip.Store}
	link.SetMode(os.ModeSymlink | 0o777)
	f, err := zw.CreateHeader(link)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.Write([]byte("main.lua")); err != nil {
		t.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	_, err = InstallPetPluginModZip(buf.Bytes(), t.TempDir())
	if err == nil || !strings.Contains(err.Error(), "不是普通文件") || !strings.Contains(err.Error(), "link.lua") {
		t.Fatalf("非普通文件应报错并带文件名：%v", err)
	}
}

func TestInstallPetPluginModZipRejectsWithFileReason(t *testing.T) {
	cases := []struct {
		name string
		raw  []byte
		want []string
	}{
		{
			name: "不支持的类型",
			raw: buildModTestZip(t, baseModFiles(map[string][]byte{
				"bad.exe": []byte("MZ"),
			})),
			want: []string{"不支持的文件类型", "bad.exe"},
		},
		{
			name: "单文件超限",
			raw: buildModTestZip(t, baseModFiles(map[string][]byte{
				"big.ini": []byte(strings.Repeat("a", (16<<10)+1)),
			})),
			want: []string{"文件超过大小限制", "big.ini"},
		},
		{
			name: "大小写冲突",
			raw: buildModTestZip(t, baseModFiles(map[string][]byte{
				"README.md": []byte("upper"),
				"readme.md": []byte("lower"),
			})),
			want: []string{"重复或大小写冲突", "readme.md"},
		},
		{
			name: "路径非法",
			raw: buildModTestZip(t, baseModFiles(map[string][]byte{
				"../evil.lua": []byte("return {}\n"),
			})),
			want: []string{"路径非法", "../evil.lua"},
		},
		{
			name: "缺少 mod.ini",
			raw: buildModTestZip(t, map[string][]byte{
				"main.lua": []byte("return {}\n"),
			}),
			want: []string{"缺少 mod.ini"},
		},
		{
			name: "缺少 Lua",
			raw: buildModTestZip(t, map[string][]byte{
				"mod.ini": []byte("[mod]\nid=kibo.demo\n"),
			}),
			want: []string{"缺少 Lua"},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			liveDir := t.TempDir()
			_, err := InstallPetPluginModZip(tc.raw, liveDir)
			if err == nil {
				t.Fatalf("应当拒装")
			}
			msg := strings.ToLower(err.Error())
			for _, want := range tc.want {
				if !strings.Contains(msg, strings.ToLower(want)) {
					t.Fatalf("错误信息 %q 缺少 %q", err.Error(), want)
				}
			}
			if _, statErr := os.Stat(filepath.Join(liveDir, "runtime", "mods", "kibo.demo")); !os.IsNotExist(statErr) {
				t.Fatalf("拒装后不应留下模组目录")
			}
		})
	}
}

func TestInstallPetPluginModZipJSONLimit(t *testing.T) {
	okRaw := buildModTestZip(t, baseModFiles(map[string][]byte{
		"data/dict.json": bytes.Repeat([]byte("a"), 200<<10),
	}))
	modID, err := InstallPetPluginModZip(okRaw, t.TempDir())
	if err != nil || modID != "kibo.demo" {
		t.Fatalf("200KB JSON 应允许安装：modID=%q err=%v", modID, err)
	}

	tooBig := bytes.Repeat([]byte("a"), (4<<20)+1)
	badRaw := buildModTestZip(t, baseModFiles(map[string][]byte{
		"data/huge.json": tooBig,
	}))
	_, err = InstallPetPluginModZip(badRaw, t.TempDir())
	if err == nil || !strings.Contains(err.Error(), "文件超过大小限制") || !strings.Contains(err.Error(), "data/huge.json") {
		t.Fatalf("超过 4MB 的 JSON 应报错并带文件名：%v", err)
	}
}
