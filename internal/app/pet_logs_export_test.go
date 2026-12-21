package app

import (
	"archive/zip"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestExportPetPluginLogsZipExcludesSensitiveFiles(t *testing.T) {
	root := t.TempDir()
	runtimeDir := filepath.Join(root, "live", "runtime")
	logsDir := filepath.Join(runtimeDir, "logs")
	if err := os.MkdirAll(logsDir, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(logsDir, "azlua-1234.log"), []byte("[pet_bridge] BRIDGE_CONNECTED\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(logsDir, "petbridge.log"), []byte("[bridge] BRIDGE_STARTED\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(runtimeDir, "status.json"), []byte(`{"runtime":"ready","pid":1234}`), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(runtimeDir, "enabled.ini"), []byte("[mods]\nkogyoku.petbridge=1\n"), 0600); err != nil {
		t.Fatal(err)
	}
	// 故意放一个敏感文件在同目录，验证绝不会被打包进去。
	if err := os.WriteFile(filepath.Join(runtimeDir, "runtime.json"), []byte(`{"port":12345,"token":"secret"}`), 0600); err != nil {
		t.Fatal(err)
	}

	outZip := filepath.Join(root, "out", "diag.zip")
	count, err := exportPetPluginLogsZip(outZip, runtimeDir, "KogyokuBox Diagnostics Report\nBridgeState: ready=true\n")
	if err != nil {
		t.Fatalf("export zip failed: %v", err)
	}
	if count != 5 {
		t.Fatalf("expected 5 files in zip, got %d", count)
	}

	reader, err := zip.OpenReader(outZip)
	if err != nil {
		t.Fatalf("open exported zip: %v", err)
	}
	defer reader.Close()
	got := map[string]bool{}
	for _, f := range reader.File {
		got[f.Name] = true
		if strings.Contains(strings.ToLower(f.Name), "runtime.json") {
			t.Fatalf("sensitive file must not be exported: %s", f.Name)
		}
	}
	for _, want := range []string{"diagnostics.txt", "status.json", "enabled.ini", "logs/azlua-1234.log", "logs/petbridge.log"} {
		if !got[want] {
			t.Fatalf("missing expected entry %q in zip: %+v", want, got)
		}
	}
}
