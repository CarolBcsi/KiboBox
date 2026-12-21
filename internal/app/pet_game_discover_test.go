package app

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func makeFakeRegionClientDir(t *testing.T, base string, region petGameRegion) string {
	t.Helper()
	var dir string
	switch region {
	case petGameRegionTW:
		dir = filepath.Join(base, "AzurPromilia_TC", "AzurPromilia_TC_game")
	case petGameRegionJP:
		dir = filepath.Join(base, "AZUPRO_JP")
	default:
		dir = filepath.Join(base, "AzurPromilia", "AzurPromilia_Game")
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	exe := filepath.Join(dir, petGameRegionExecutableName(region))
	if err := os.WriteFile(exe, []byte("MZ"), 0o600); err != nil {
		t.Fatal(err)
	}
	return dir
}

func TestDetectPetGameRegion(t *testing.T) {
	base := t.TempDir()
	cnDir := makeFakeRegionClientDir(t, base, petGameRegionCN)
	twDir := makeFakeRegionClientDir(t, base, petGameRegionTW)
	jpDir := makeFakeRegionClientDir(t, base, petGameRegionJP)

	if got := detectPetGameRegion(cnDir); got != petGameRegionCN {
		t.Fatalf("CN dir detected as %q, want cn", got)
	}
	if got := detectPetGameRegion(twDir); got != petGameRegionTW {
		t.Fatalf("TW dir detected as %q, want tw", got)
	}
	if got := detectPetGameRegion(jpDir); got != petGameRegionJP {
		t.Fatalf("JP dir detected as %q, want jp", got)
	}
}

func TestDiscoverPetGameClientsFrom(t *testing.T) {
	base := t.TempDir()
	cnDir := makeFakeRegionClientDir(t, base, petGameRegionCN)
	twDir := makeFakeRegionClientDir(t, base, petGameRegionTW)
	jpDir := makeFakeRegionClientDir(t, base, petGameRegionJP)

	roots := map[petGameRegion][]string{
		petGameRegionCN: {base},
		petGameRegionTW: {base},
		petGameRegionJP: {base},
	}
	found := discoverPetGameClientsFrom([]string{filepath.Join(twDir, petGameExecutable)}, roots)
	if !strings.EqualFold(found[petGameRegionCN], cnDir) {
		t.Fatalf("CN=%q, want %q", found[petGameRegionCN], cnDir)
	}
	if !strings.EqualFold(found[petGameRegionTW], twDir) {
		t.Fatalf("TW=%q, want %q", found[petGameRegionTW], twDir)
	}
	if !strings.EqualFold(found[petGameRegionJP], jpDir) {
		t.Fatalf("JP=%q, want %q", found[petGameRegionJP], jpDir)
	}
}

func TestNormalizedPetGameDirsMigration(t *testing.T) {
	base := t.TempDir()
	twDir := makeFakeRegionClientDir(t, base, petGameRegionTW)

	dirs, active := normalizedPetGameDirs(UserSettings{
		PetPluginGameDir: twDir,
	})
	if active != petGameRegionTW {
		t.Fatalf("active=%q, want tw", active)
	}
	if !strings.EqualFold(dirs[petGameRegionTW], twDir) {
		t.Fatalf("dirs[tw]=%q, want %q", dirs[petGameRegionTW], twDir)
	}
}

func TestSwitchPetGameRegionExclusiveCleanup(t *testing.T) {
	t.Setenv("LOCALAPPDATA", t.TempDir())
	digest := strings.Repeat("b1", 32)
	installFakePluginWithMods(t, digest)

	base := t.TempDir()
	cnDir := makeFakeRegionClientDir(t, base, petGameRegionCN)
	twDir := makeFakeRegionClientDir(t, base, petGameRegionTW)

	runtimeDir, err := petPluginRuntimeDir(digest)
	if err != nil {
		t.Fatal(err)
	}
	// 伪造国服已写入代理状态
	writeGameSideFiles := func(dir string) {
		proxy := filepath.Join(dir, petGameProxyNameForDir(dir))
		ini := filepath.Join(dir, petGameBootstrapName)
		_ = os.WriteFile(proxy, []byte("proxy"), 0o600)
		_ = os.WriteFile(ini, []byte("[Loader]\r\nLibrary="+filepath.Join(runtimeDir, petGameHostName)+"\r\n"), 0o600)
	}
	writeGameSideFiles(cnDir)

	origInstall := installPetGameSideFunc
	origRemove := removePetGameSideFunc
	defer func() {
		installPetGameSideFunc = origInstall
		removePetGameSideFunc = origRemove
	}()

	var removedExes, installedExes []string
	removePetGameSideFunc = func(entry, dig, gameExe string) error {
		removedExes = append(removedExes, gameExe)
		dir := filepath.Dir(gameExe)
		_ = os.Remove(filepath.Join(dir, petGameProxyNameForDir(dir)))
		_ = os.Remove(filepath.Join(dir, petGameBootstrapName))
		return nil
	}
	installPetGameSideFunc = func(entry, dig, gameExe string) (petGameToolReply, error) {
		installedExes = append(installedExes, gameExe)
		writeGameSideFiles(filepath.Dir(gameExe))
		return petGameToolReply{OK: true, Game: gameExe}, nil
	}

	app := newNativeApp(buildInfo{}, false)
	app.settings.PetPluginPackage = digest
	app.settings.PetPluginEnabled = true
	app.settings.PetPluginGameRegion = string(petGameRegionCN)
	app.settings.PetPluginGameDir = cnDir
	app.settings.PetPluginGameDirs = map[string]string{
		string(petGameRegionCN): cnDir,
		string(petGameRegionTW): twDir,
	}
	app.settings.PetPluginGameInstalled = true
	app.settings.PetPluginGameDirInstalled = cnDir

	if ok := app.switchPetGameRegion(petGameRegionTW); !ok {
		t.Fatalf("switch to TW failed: %s", app.petPluginMessage)
	}
	if len(removedExes) != 1 || !strings.EqualFold(filepath.Dir(removedExes[0]), cnDir) {
		t.Fatalf("expected CN to be removed first, got %v", removedExes)
	}
	if len(installedExes) != 1 || !strings.EqualFold(filepath.Dir(installedExes[0]), twDir) {
		t.Fatalf("expected TW to be installed, got %v", installedExes)
	}
	if petGameSideState(cnDir, digest) != petGameSideMissing {
		t.Fatalf("CN game dir should be completely clean after switching to TW")
	}
	if petGameSideState(twDir, digest) != petGameSideOurs {
		t.Fatalf("TW game dir should have our proxy installed")
	}
	if app.settings.PetPluginGameRegion != string(petGameRegionTW) || !strings.EqualFold(app.settings.PetPluginGameDir, twDir) {
		t.Fatalf("settings not updated to TW: region=%q dir=%q", app.settings.PetPluginGameRegion, app.settings.PetPluginGameDir)
	}
}

func TestSwitchPetGameRegionAbortsWhenOldCleanupFails(t *testing.T) {
	t.Setenv("LOCALAPPDATA", t.TempDir())
	digest := strings.Repeat("b2", 32)
	installFakePluginWithMods(t, digest)

	base := t.TempDir()
	cnDir := makeFakeRegionClientDir(t, base, petGameRegionCN)
	twDir := makeFakeRegionClientDir(t, base, petGameRegionTW)

	runtimeDir, _ := petPluginRuntimeDir(digest)
	_ = os.WriteFile(filepath.Join(cnDir, petGameProxyName), []byte("proxy"), 0o600)
	_ = os.WriteFile(filepath.Join(cnDir, petGameBootstrapName), []byte("Library="+filepath.Join(runtimeDir, petGameHostName)), 0o600)

	origInstall := installPetGameSideFunc
	origRemove := removePetGameSideFunc
	defer func() {
		installPetGameSideFunc = origInstall
		removePetGameSideFunc = origRemove
	}()

	installCalled := false
	removePetGameSideFunc = func(entry, dig, gameExe string) error {
		return fmt.Errorf("file is locked by running game")
	}
	installPetGameSideFunc = func(entry, dig, gameExe string) (petGameToolReply, error) {
		installCalled = true
		return petGameToolReply{OK: true}, nil
	}

	app := newNativeApp(buildInfo{}, false)
	app.settings.PetPluginPackage = digest
	app.settings.PetPluginEnabled = true
	app.settings.PetPluginGameRegion = string(petGameRegionCN)
	app.settings.PetPluginGameDir = cnDir
	app.settings.PetPluginGameDirs = map[string]string{
		string(petGameRegionCN): cnDir,
		string(petGameRegionTW): twDir,
	}
	app.settings.PetPluginGameInstalled = true
	app.settings.PetPluginGameDirInstalled = cnDir

	if ok := app.switchPetGameRegion(petGameRegionTW); ok {
		t.Fatal("switch should fail when old region cleanup fails")
	}
	if installCalled {
		t.Fatal("must not install TW proxy when CN cleanup failed")
	}
	if app.settings.PetPluginGameRegion != string(petGameRegionCN) {
		t.Fatalf("region should stay CN, got %q", app.settings.PetPluginGameRegion)
	}
	if !strings.Contains(app.petPluginMessage, "请先关闭国服游戏") {
		t.Fatalf("unexpected error message: %q", app.petPluginMessage)
	}
}

func TestPluginsPageTopbarRegionSwitcher(t *testing.T) {
	t.Setenv("LOCALAPPDATA", t.TempDir())
	digest := strings.Repeat("b3", 32)
	installFakePluginWithMods(t, digest)

	base := t.TempDir()
	cnDir := makeFakeRegionClientDir(t, base, petGameRegionCN)
	twDir := makeFakeRegionClientDir(t, base, petGameRegionTW)

	origInstall := installPetGameSideFunc
	origRemove := removePetGameSideFunc
	defer func() {
		installPetGameSideFunc = origInstall
		removePetGameSideFunc = origRemove
	}()
	removePetGameSideFunc = func(entry, dig, gameExe string) error { return nil }
	installPetGameSideFunc = func(entry, dig, gameExe string) (petGameToolReply, error) {
		return petGameToolReply{OK: true, Game: gameExe}, nil
	}

	app := newNativeApp(buildInfo{}, false)
	app.settings.PetPluginPackage = digest
	app.settings.PetPluginEnabled = true
	app.settings.PetPluginGameRegion = string(petGameRegionCN)
	app.settings.PetPluginGameDir = cnDir
	app.settings.PetPluginGameDirs = map[string]string{
		string(petGameRegionCN): cnDir,
		string(petGameRegionTW): twDir,
	}

	tt := ui.NewTester(func() {
		ui.Dynamic(func() {
			_ = app.rev.Get()
			app.pluginsPage()
		})
		app.pluginsRegionSelectHost()
	}, 1220, 800)
	tt.Frame()

	trigger, ok := tt.Find("切换区服")
	if !ok {
		t.Fatal("顶栏未展示区服切换下拉")
	}
	if !tt.HasText("国服") {
		t.Fatal("区服下拉默认应显示当前选中项国服")
	}
	if _, open := tt.Find("pet-select-popover"); open {
		t.Fatal("区服下拉未点击时不应直接铺开选项")
	}
	if err := tt.Click("切换区服"); err != nil {
		t.Fatalf("打开区服下拉失败: %v", err)
	}
	tt.Advance(300 * time.Millisecond)
	tt.Frame()
	panel, ok := tt.Find("pet-select-popover")
	if !ok {
		t.Fatal("打开区服下拉后未展示通用下拉弹层")
	}
	if panel.W <= trigger.W+1 {
		// 两个候选同为两字时可等宽；至少弹层不应比触发按钮更窄。
		if panel.W < trigger.W-1 {
			t.Fatalf("下拉弹层宽度 %.1f 小于触发按钮 %.1f", panel.W, trigger.W)
		}
	}
	// 轮询刷新触发整页重建时，弹层状态与动画应保持同步，不能意外关闭或重播丢失。
	app.invalidate()
	tt.Advance(120 * time.Millisecond)
	tt.Frame()
	if _, ok := tt.Find("pet-select-popover"); !ok {
		t.Fatal("轮询刷新后区服下拉弹层被意外关闭")
	}
	if err := tt.Click("台服"); err != nil {
		t.Fatalf("点击选项台服失败: %v", err)
	}
	tt.Advance(300 * time.Millisecond)
	tt.Frame()

	if app.settings.PetPluginGameRegion != string(petGameRegionTW) {
		t.Fatalf("region=%q, want tw", app.settings.PetPluginGameRegion)
	}
	if !strings.EqualFold(app.settings.PetPluginGameDir, twDir) {
		t.Fatalf("dir=%q, want %q", app.settings.PetPluginGameDir, twDir)
	}
	if _, ok := tt.Find("pet-select-popover"); ok {
		t.Fatal("选中区服后下拉弹层未关闭")
	}
	if !tt.HasText("台服") {
		t.Fatal("切服后下拉触发按钮未显示台服")
	}
	if err := tt.Click("切换区服"); err != nil {
		t.Fatalf("动画后再次打开区服下拉失败: %v", err)
	}
	tt.Advance(300 * time.Millisecond)
	if err := tt.Click("国服"); err != nil {
		t.Fatalf("动画后点击切回国服失败: %v", err)
	}
	tt.Advance(300 * time.Millisecond)
	tt.Frame()
	if app.settings.PetPluginGameRegion != string(petGameRegionCN) {
		t.Fatalf("region=%q, want cn", app.settings.PetPluginGameRegion)
	}
	if _, ok := tt.Find("pet-select-popover"); ok {
		t.Fatal("切回国服后下拉弹层未关闭")
	}
}
