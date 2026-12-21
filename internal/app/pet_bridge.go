package app

import (
	"bytes"
	"encoding/json"
	"errors"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"
)

// 采集桥是插件 EXE 的 --runtime-bridge 模式：它写入 runtime.json 供游戏侧
// 运行时连接，并在收到一次小玉的采集请求后转交给游戏线程。
// 桥的 stdin 由小玉持有，关掉管道桥就会自行退出并清理 runtime.json。

type petRuntimeEndpoint struct {
	Port  int    `json:"port"`
	Token string `json:"token"`
}

func petRuntimeConfigPath() (string, error) {
	root := configRoot()
	if root == "" {
		return "", errors.New("无法定位本机数据目录")
	}
	return filepath.Join(root, "plugins", "pets", "runtime.json"), nil
}

func readPetRuntimeEndpoint(path string) (petRuntimeEndpoint, bool) {
	var endpoint petRuntimeEndpoint
	raw, err := os.ReadFile(path)
	if err != nil || len(raw) > 4096 || json.Unmarshal(raw, &endpoint) != nil {
		return endpoint, false
	}
	if endpoint.Port < 1 || endpoint.Port > 65535 || len(endpoint.Token) != 64 {
		return endpoint, false
	}
	return endpoint, true
}

func localPortListening(port int) bool {
	conn, err := net.DialTimeout("tcp4", net.JoinHostPort("127.0.0.1", strconv.Itoa(port)), 200*time.Millisecond)
	if err != nil {
		return false
	}
	conn.Close()
	return true
}

// clearStalePetRuntime 只删除已经没人监听的 runtime.json：上一次桥被强制结束时
// 会留下这个文件，新桥的 O_EXCL 创建会因此失败。
func clearStalePetRuntime() {
	path, err := petRuntimeConfigPath()
	if err != nil {
		return
	}
	if endpoint, ok := readPetRuntimeEndpoint(path); ok && localPortListening(endpoint.Port) {
		return
	}
	_ = os.Remove(path)
}

func (a *nativeApp) syncPetBridge() {
	if !a.settings.PetPluginEnabled {
		a.stopPetBridge()
		return
	}
	_, entry, err := installedPetPlugin(configRoot(), a.settings.PetPluginPackage)
	if err != nil {
		a.stopPetBridge()
		a.petPluginMessage = "插件不可用：" + err.Error()
		return
	}
	a.startPetBridge(entry)
}

func (a *nativeApp) startPetBridge(entry string) {
	if a.petBridge != nil || a.win == nil {
		return
	}
	config, err := petRuntimeConfigPath()
	if err != nil {
		a.petPluginMessage = err.Error()
		return
	}
	// 已有一个桥在跑（例如手动启动的），直接复用，不接管它的生命周期。
	if endpoint, ok := readPetRuntimeEndpoint(config); ok && localPortListening(endpoint.Port) {
		a.petBridgeExternal = true
		a.appendPetBridgeLog("app", "BRIDGE_REUSE_EXTERNAL port=%d", endpoint.Port)
		a.schedulePetStartupSync()
		return
	}
	clearStalePetRuntime()

	cmd := exec.Command(entry, "--runtime-bridge")
	cmd.Dir = filepath.Dir(entry)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	input, err := cmd.StdinPipe()
	if err != nil {
		a.petPluginMessage = "无法建立同步桥管道：" + err.Error()
		return
	}
	var output bytes.Buffer
	cmd.Stdout = &output
	cmd.Stderr = &output
	cmd.WaitDelay = 2 * time.Second
	if err := cmd.Start(); err != nil {
		input.Close()
		a.petPluginMessage = "无法启动同步桥：" + err.Error()
		a.appendPetBridgeLog("app", "BRIDGE_LAUNCH_FAILED err=%v", err)
		return
	}
	done := make(chan struct{})
	a.petBridge, a.petBridgeInput, a.petBridgeDone = cmd, input, done
	a.petBridgeExternal = false
	go func() {
		waitErr := cmd.Wait()
		close(done)
		a.onPetBridgeExit(cmd, waitErr, strings.TrimSpace(output.String()))
	}()

	// 桥启动后立刻写 runtime.json；等一小会儿，好把启动失败反馈到设置页。
	go a.awaitPetBridgeReady(config, done)
}

func (a *nativeApp) awaitPetBridgeReady(config string, done <-chan struct{}) {
	deadline := time.Now().Add(8 * time.Second)
	for time.Now().Before(deadline) {
		if endpoint, ok := readPetRuntimeEndpoint(config); ok && localPortListening(endpoint.Port) {
			a.applyPetBridgeState(func() {
				a.petBridgeReady = true
				a.schedulePetStartupSync()
			})
			return
		}
		select {
		case <-done:
			return
		case <-time.After(80 * time.Millisecond):
		}
	}
}

// petBridgeAvailable 检查同步桥是否已就绪；若初始探测曾短暂超时但端口现已监听，
// 则顺手补回就绪标记，避免自动同步与首次连线同步被永久跳过。
func (a *nativeApp) petBridgeAvailable() bool {
	if a.petBridgeReady || a.petBridgeExternal {
		return true
	}
	config, err := petRuntimeConfigPath()
	if err != nil {
		return false
	}
	if endpoint, ok := readPetRuntimeEndpoint(config); ok && localPortListening(endpoint.Port) {
		if a.petBridge != nil {
			a.petBridgeReady = true
		} else {
			a.petBridgeExternal = true
		}
		return true
	}
	return false
}

func (a *nativeApp) onPetBridgeExit(cmd *exec.Cmd, waitErr error, output string) {
	a.applyPetBridgeState(func() {
		if a.petBridge != cmd {
			return
		}
		a.petBridge, a.petBridgeInput, a.petBridgeDone = nil, nil, nil
		a.petBridgeReady = false
		if waitErr != nil && output != "" {
			a.petPluginMessage = "同步桥已退出：" + output
			a.appendPetBridgeLog("app", "BRIDGE_PROCESS_EXITED err=%v output=%s", waitErr, output)
		} else if waitErr != nil {
			a.appendPetBridgeLog("app", "BRIDGE_PROCESS_EXITED err=%v", waitErr)
		}
	})
}

func (a *nativeApp) applyPetBridgeState(apply func()) {
	if a.win != nil {
		a.win.Update(func() {
			apply()
			a.invalidate()
		})
		return
	}
	apply()
}

func (a *nativeApp) stopPetBridge() {
	cmd, input, done := a.petBridge, a.petBridgeInput, a.petBridgeDone
	a.petBridge, a.petBridgeInput, a.petBridgeDone = nil, nil, nil
	a.petBridgeReady, a.petBridgeExternal = false, false
	if cmd == nil || input == nil {
		clearStalePetRuntime()
		return
	}
	// 关 stdin 让桥自己收尾：它会关闭监听并删除 runtime.json。
	_ = input.Close()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		_ = cmd.Process.Kill()
		select {
		case <-done:
		case <-time.After(time.Second):
		}
	}
	clearStalePetRuntime()
}

// waitPetBridgeEndpoint 在刚启动桥时给 runtime.json 一点落地时间，
// 避免刷新立刻拿到 waiting_runtime 而白白回退读 JSON。
func (a *nativeApp) waitPetBridgeEndpoint(timeout time.Duration) {
	config, err := petRuntimeConfigPath()
	if err != nil {
		return
	}
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if endpoint, ok := readPetRuntimeEndpoint(config); ok && localPortListening(endpoint.Port) {
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
}

// petBridgeHint 返回设置页要展示的桥状态说明。
func (a *nativeApp) petBridgeHint() string {
	if !a.settings.PetPluginEnabled {
		return ""
	}
	switch {
	case a.petBridgeReady:
		return "同步桥已启动，进入大世界后点顶栏刷新即可同步。"
	case a.petBridgeExternal:
		return "检测到已在运行的同步桥，将直接复用它。"
	case a.petBridge != nil:
		return "同步桥启动中…"
	}
	return ""
}
