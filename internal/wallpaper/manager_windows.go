//go:build windows

package wallpaper

import (
	"fmt"
	"math"
	"reflect"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
	"unsafe"

	"kogyokubox/internal/wallpaper/engine"
)

const (
	wallpaperWindowClassName = "KogyokuBoxWallpaperRenderWindow"
	wallpaperWindowTitle     = "KogyokuBox Wallpaper Renderer"

	wmDestroy       = 0x0002
	wmPaint         = 0x000F
	wmEraseBkgnd    = 0x0014
	wmMouseActivate = 0x0021
	wmNcHitTest     = 0x0084

	htTransparent = ^uintptr(0)
	maNoActivate  = 3

	pmRemove                = 0x0001
	csVRedraw               = 0x0001
	csHRedraw               = 0x0002
	errorClassAlreadyExists = 1410

	vkLButton = 0x01
)

var (
	strWindowClassName = mustUTF16(wallpaperWindowClassName)
	strWindowTitle     = mustUTF16(wallpaperWindowTitle)
	strTaskbarCreated  = mustUTF16("TaskbarCreated")

	windowClassOnce sync.Once
	windowClassErr  error
	wndProcCallback = syscall.NewCallback(wallpaperWndProc)

	taskbarMessageOnce sync.Once
	taskbarCreatedMsg  atomic.Uintptr

	wndCtxMu sync.Mutex
	wndCtxs  = make(map[uintptr]*windowContext)
)

// windowContext 保存与窗口关联的轻量消息标志，供 WndProc 安全访问。
type windowContext struct {
	taskbarCreated  atomic.Bool
	externalBackend atomic.Bool
}

func (c *windowContext) consumeTaskbarCreated() bool {
	return c != nil && c.taskbarCreated.Swap(false)
}

type wndClassExW struct {
	cbSize        uint32
	style         uint32
	lpfnWndProc   uintptr
	cbClsExtra    int32
	cbWndExtra    int32
	hInstance     uintptr
	hIcon         uintptr
	hCursor       uintptr
	hbrBackground uintptr
	lpszMenuName  *uint16
	lpszClassName *uint16
	hIconSm       uintptr
}

// msgStruct 与 Win32 MSG 结构体布局一致（含 x64 尾部 lPrivate 字段）。
type msgStruct struct {
	hwnd     uintptr
	message  uint32
	wParam   uintptr
	lParam   uintptr
	time     uint32
	pt       point
	lPrivate uint32
}

type paintStruct struct {
	hdc         uintptr
	fErase      int32
	rcPaint     Rect
	fRestore    int32
	fIncUpdate  int32
	rgbReserved [32]byte
}

type workerCmdKind int

const (
	cmdStop workerCmdKind = iota
	cmdApply
	cmdSetManualPaused
	cmdGetMetaJSON
	cmdSetParamJSON
)

type metaResult struct {
	meta string
	err  error
}

type workerCmd struct {
	kind    workerCmdKind
	opts    StartOptions
	paused  bool
	cmdJSON string
	ack     chan error
	metaAck chan metaResult
}

type workerSession struct {
	opts  StartOptions
	cmdCh chan workerCmd
	ready chan error
	done  chan struct{}
}

type callbackItem struct {
	fn func(Status)
	st Status
}

// Manager 管理壁纸渲染工作线程、状态发布与异步回调通知，所有导出方法并发安全。
type Manager struct {
	opMu sync.Mutex

	mu            sync.Mutex
	onStateChange func(Status)
	status        Status
	session       *workerSession

	cbMu      sync.Mutex
	cbQueue   []callbackItem
	cbRunning bool
}

// NewManager 创建管理器；onStateChange 可为 nil，之后可通过 SetOnStateChange 设置。
func NewManager(onStateChange func(Status)) *Manager {
	return &Manager{
		onStateChange: onStateChange,
		status:        Status{State: StateStopped},
	}
}

// SetOnStateChange 更新状态变更回调（回调始终在独立 goroutine 中异步调用）。
func (m *Manager) SetOnStateChange(fn func(Status)) {
	m.mu.Lock()
	m.onStateChange = fn
	m.mu.Unlock()
}

// Status 返回当前状态快照。
func (m *Manager) Status() Status {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.status
}

// Start 启动壁纸引擎；若已在运行则等价于 ApplyOptions。
func (m *Manager) Start(opts StartOptions) error {
	opts = opts.Normalize()

	m.opMu.Lock()
	defer m.opMu.Unlock()

	m.mu.Lock()
	existing := m.session
	m.mu.Unlock()
	if existing != nil {
		return m.applyOptionsSession(existing, opts)
	}

	s := &workerSession{
		opts:  opts,
		cmdCh: make(chan workerCmd, 16),
		ready: make(chan error, 1),
		done:  make(chan struct{}),
	}
	m.mu.Lock()
	m.status = Status{
		State:       StateStopped,
		AccentTheme: opts.AccentTheme,
		SceneID:     opts.SceneID,
		BackendName: opts.BackendName,
	}
	m.session = s
	m.mu.Unlock()

	go m.workerMain(s)

	err := <-s.ready
	if err != nil {
		<-s.done
		m.mu.Lock()
		if m.session == s {
			m.session = nil
		}
		m.mu.Unlock()
		return err
	}
	return nil
}

// ApplyOptions 在运行中热更新配置；未启动时返回 ErrNotRunning。
func (m *Manager) ApplyOptions(opts StartOptions) error {
	opts = opts.Normalize()

	m.opMu.Lock()
	defer m.opMu.Unlock()

	m.mu.Lock()
	s := m.session
	m.mu.Unlock()
	if s == nil {
		return ErrNotRunning
	}
	return m.applyOptionsSession(s, opts)
}

func (m *Manager) applyOptionsSession(s *workerSession, opts StartOptions) error {
	ack := make(chan error, 1)
	select {
	case s.cmdCh <- workerCmd{kind: cmdApply, opts: opts, ack: ack}:
	case <-s.done:
		return ErrNotRunning
	}
	select {
	case err := <-ack:
		return err
	case <-s.done:
		select {
		case err := <-ack:
			return err
		default:
			return ErrNotRunning
		}
	}
}

// Stop 停止壁纸引擎并等待工作线程完成窗口/GDI 清理；可重复调用。
func (m *Manager) Stop() error {
	m.opMu.Lock()
	defer m.opMu.Unlock()

	m.mu.Lock()
	s := m.session
	m.mu.Unlock()
	if s == nil {
		return nil
	}

	select {
	case s.cmdCh <- workerCmd{kind: cmdStop}:
	case <-s.done:
	}
	<-s.done

	m.mu.Lock()
	if m.session == s {
		m.session = nil
	}
	m.mu.Unlock()
	return nil
}

// SetManualPaused 设置或取消手动暂停；手动暂停优先于全屏检测状态展示。
func (m *Manager) SetManualPaused(paused bool) error {
	m.opMu.Lock()
	defer m.opMu.Unlock()

	m.mu.Lock()
	s := m.session
	m.mu.Unlock()
	if s == nil {
		return ErrNotRunning
	}

	ack := make(chan error, 1)
	select {
	case s.cmdCh <- workerCmd{kind: cmdSetManualPaused, paused: paused, ack: ack}:
	case <-s.done:
		return ErrNotRunning
	}
	select {
	case err := <-ack:
		return err
	case <-s.done:
		select {
		case err := <-ack:
			return err
		default:
			return ErrNotRunning
		}
	}
}

// GetMetaJSON 通过渲染线程命令通道同步读取当前外部后端的元信息 JSON。
func (m *Manager) GetMetaJSON() (string, error) {
	m.opMu.Lock()
	defer m.opMu.Unlock()

	m.mu.Lock()
	s := m.session
	m.mu.Unlock()
	if s == nil {
		return "", ErrNotRunning
	}

	ack := make(chan metaResult, 1)
	select {
	case s.cmdCh <- workerCmd{kind: cmdGetMetaJSON, metaAck: ack}:
	case <-s.done:
		return "", ErrNotRunning
	}
	select {
	case res := <-ack:
		return res.meta, res.err
	case <-s.done:
		select {
		case res := <-ack:
			return res.meta, res.err
		default:
			return "", ErrNotRunning
		}
	}
}

// SetParamJSON 通过渲染线程命令通道同步发送外部后端控制指令 JSON。
func (m *Manager) SetParamJSON(cmdJSON string) error {
	m.opMu.Lock()
	defer m.opMu.Unlock()

	m.mu.Lock()
	s := m.session
	m.mu.Unlock()
	if s == nil {
		return ErrNotRunning
	}

	ack := make(chan error, 1)
	select {
	case s.cmdCh <- workerCmd{kind: cmdSetParamJSON, cmdJSON: cmdJSON, ack: ack}:
	case <-s.done:
		return ErrNotRunning
	}
	select {
	case err := <-ack:
		return err
	case <-s.done:
		select {
		case err := <-ack:
			return err
		default:
			return ErrNotRunning
		}
	}
}

// Close 停止引擎，等价于 Stop。
func (m *Manager) Close() {
	_ = m.Stop()
}

func (m *Manager) updateStatus(notify bool, mutate func(*Status)) Status {
	m.mu.Lock()
	if mutate != nil {
		mutate(&m.status)
	}
	st := m.status
	cb := m.onStateChange
	m.mu.Unlock()

	if notify && cb != nil {
		m.enqueueCallback(cb, st)
	}
	return st
}

func (m *Manager) enqueueCallback(fn func(Status), st Status) {
	m.cbMu.Lock()
	m.cbQueue = append(m.cbQueue, callbackItem{fn: fn, st: st})
	if !m.cbRunning {
		m.cbRunning = true
		go m.drainCallbacks()
	}
	m.cbMu.Unlock()
}

func (m *Manager) drainCallbacks() {
	for {
		m.cbMu.Lock()
		if len(m.cbQueue) == 0 {
			m.cbRunning = false
			m.cbMu.Unlock()
			return
		}
		item := m.cbQueue[0]
		m.cbQueue[0] = callbackItem{}
		m.cbQueue = m.cbQueue[1:]
		m.cbMu.Unlock()

		callCallbackSafely(item.fn, item.st)
	}
}

func callCallbackSafely(fn func(Status), st Status) {
	defer func() {
		_ = recover()
	}()
	fn(st)
}

func ensureTaskbarCreatedMessage() {
	taskbarMessageOnce.Do(func() {
		r, _, _ := procRegisterWindowMessageW.Call(uintptr(unsafe.Pointer(strTaskbarCreated)))
		taskbarCreatedMsg.Store(r)
	})
}

func ensureWindowClass() error {
	windowClassOnce.Do(func() {
		hInstance, _, _ := procGetModuleHandleW.Call(0)
		classNamePtr := mustUTF16(wallpaperWindowClassName)
		wc := wndClassExW{
			cbSize:        uint32(unsafe.Sizeof(wndClassExW{})),
			style:         csVRedraw | csHRedraw,
			lpfnWndProc:   wndProcCallback,
			hInstance:     hInstance,
			lpszClassName: classNamePtr,
		}
		r, _, callErr := procRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc)))
		runtime.KeepAlive(&wc)
		runtime.KeepAlive(classNamePtr)
		if r == 0 {
			if errno, ok := callErr.(syscall.Errno); ok && uint32(errno) == errorClassAlreadyExists {
				return
			}
			windowClassErr = fmt.Errorf("wallpaper: RegisterClassExW 失败: %s", winErrString(callErr))
		}
	})
	return windowClassErr
}

func registerWindowContext(hwnd uintptr, ctx *windowContext) {
	if hwnd == 0 || ctx == nil {
		return
	}
	wndCtxMu.Lock()
	wndCtxs[hwnd] = ctx
	wndCtxMu.Unlock()
}

func unregisterWindowContext(hwnd uintptr) {
	if hwnd == 0 {
		return
	}
	wndCtxMu.Lock()
	delete(wndCtxs, hwnd)
	wndCtxMu.Unlock()
}

func lookupWindowContext(hwnd uintptr) *windowContext {
	wndCtxMu.Lock()
	ctx := wndCtxs[hwnd]
	wndCtxMu.Unlock()
	return ctx
}

func wallpaperWndProc(hwnd, msg, wparam, lparam uintptr) uintptr {
	if tmsg := taskbarCreatedMsg.Load(); tmsg != 0 && msg == tmsg {
		if ctx := lookupWindowContext(hwnd); ctx != nil {
			ctx.taskbarCreated.Store(true)
		}
		return 0
	}
	switch msg {
	case wmEraseBkgnd:
		return 1
	case wmPaint:
		if ctx := lookupWindowContext(hwnd); ctx != nil && ctx.externalBackend.Load() {
			_, _, _ = procValidateRect.Call(hwnd, 0)
			return 0
		}
		var ps paintStruct
		hdc, _, _ := procBeginPaint.Call(hwnd, uintptr(unsafe.Pointer(&ps)))
		if hdc != 0 {
			_, _, _ = procEndPaint.Call(hwnd, uintptr(unsafe.Pointer(&ps)))
		}
		runtime.KeepAlive(&ps)
		return 0
	case wmNcHitTest:
		return htTransparent
	case wmMouseActivate:
		return maNoActivate
	case wmDestroy:
		return 0
	}
	r, _, _ := procDefWindowProcW.Call(hwnd, msg, wparam, lparam)
	return r
}

func createHiddenListenerWindow(hInstance uintptr, ctx *windowContext) (uintptr, error) {
	hwnd, _, callErr := procCreateWindowExW.Call(
		wsExToolWindow|wsExNoActivate,
		uintptr(unsafe.Pointer(strWindowClassName)),
		uintptr(unsafe.Pointer(strWindowTitle)),
		wsPopup,
		0, 0, 0, 0,
		0, 0, hInstance, 0,
	)
	if hwnd == 0 {
		return 0, fmt.Errorf("wallpaper: 创建 TaskbarCreated 监听窗口失败: %s", winErrString(callErr))
	}
	registerWindowContext(hwnd, ctx)
	return hwnd, nil
}

func createRenderWindow(hInstance uintptr, width, height int32, ctx *windowContext) (uintptr, error) {
	hwnd, _, callErr := procCreateWindowExW.Call(
		wsExToolWindow|wsExNoActivate|wsExTransparent,
		uintptr(unsafe.Pointer(strWindowClassName)),
		uintptr(unsafe.Pointer(strWindowTitle)),
		wsPopup,
		0, 0, uintptr(width), uintptr(height),
		0, 0, hInstance, 0,
	)
	if hwnd == 0 {
		return 0, fmt.Errorf("wallpaper: 创建壁纸渲染窗口失败: %s", winErrString(callErr))
	}
	registerWindowContext(hwnd, ctx)
	return hwnd, nil
}

type worker struct {
	mgr  *Manager
	opts StartOptions
	mon  MonitorInfo
	topo WorkerTopology

	parent   uintptr
	hwnd     uintptr
	listener uintptr
	ctx      *windowContext

	renderer *gdiRenderer
	backend  engine.Backend

	manualPaused bool
	currentState RunState

	cmdCh chan workerCmd
	ready chan error
	done  chan struct{}

	frameDur        time.Duration
	lastFrame       time.Time
	nextFsCheck     time.Time
	nextParentCheck time.Time
	reattachAt      time.Time
	fsObscured      bool

	displayFPS float64
	fpsFrames  int
	fpsStart   time.Time
}

func (m *Manager) workerMain(s *workerSession) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	w := &worker{
		mgr:          m,
		opts:         s.opts,
		cmdCh:        s.cmdCh,
		ready:        s.ready,
		done:         s.done,
		currentState: StateStopped,
	}
	defer close(s.done)

	if err := w.startup(); err != nil {
		w.cleanupResources()
		m.updateStatus(true, func(st *Status) {
			st.State = StateStopped
			st.FPS = 0
			st.LastError = err.Error()
		})
		s.ready <- err
		return
	}

	m.updateStatus(true, func(st *Status) {
		st.State = StateRunning
		st.Topology = w.topo
		st.Monitor = w.mon
		st.AccentTheme = w.opts.AccentTheme
		st.SceneID = w.opts.SceneID
		st.BackendName = w.opts.BackendName
		st.FPS = 0
		st.PointerX = 0
		st.PointerY = 0
		st.LastError = ""
	})
	w.currentState = StateRunning
	s.ready <- nil

	w.runLoop()

	w.cleanupResources()
	m.updateStatus(true, func(st *Status) {
		st.State = StateStopped
		st.FPS = 0
	})
}

func (w *worker) startup() error {
	if err := ensureWindowClass(); err != nil {
		return err
	}
	ensureTaskbarCreatedMessage()

	monitors, err := ListMonitors()
	if err != nil {
		return err
	}
	mon, err := SelectMonitor(monitors, w.opts.MonitorID)
	if err != nil {
		return err
	}
	w.mon = mon

	parent, topo, err := FindWorkerW()
	if err != nil {
		return err
	}
	w.parent = parent
	w.topo = topo

	hInstance, _, _ := procGetModuleHandleW.Call(0)
	ctx := &windowContext{}
	listener, err := createHiddenListenerWindow(hInstance, ctx)
	if err != nil {
		return err
	}
	w.ctx = ctx
	w.listener = listener

	hwnd, err := createRenderWindow(hInstance, mon.Width, mon.Height, ctx)
	if err != nil {
		return err
	}
	w.hwnd = hwnd

	if err := AttachToDesktop(hwnd, parent, mon, topo); err != nil {
		return err
	}

	if err := w.initRenderer(); err != nil {
		return err
	}
	return nil
}

func (w *worker) setExternalBackend(on bool) {
	if w.ctx != nil {
		w.ctx.externalBackend.Store(on)
	}
}

func (w *worker) initRenderer() error {
	if w.opts.Backend != nil {
		_, isImageBackend := w.opts.Backend.(*engine.ImageBackend)
		w.setExternalBackend(!isImageBackend)
		if err := w.opts.Backend.Create(w.hwnd, w.mon.Width, w.mon.Height); err != nil {
			w.opts.Backend.Destroy()
			w.setExternalBackend(false)
			return fmt.Errorf("wallpaper: 渲染后端 Create 失败: %w", err)
		}
		if entry := strings.TrimSpace(w.opts.ModelEntryPath); entry != "" {
			if err := w.opts.Backend.LoadModel(entry); err != nil {
				w.opts.Backend.Destroy()
				w.setExternalBackend(false)
				return fmt.Errorf("wallpaper: 加载模型失败: %w", err)
			}
		}
		w.backend = w.opts.Backend
		return nil
	}
	w.setExternalBackend(false)
	r, err := newGDIRenderer(w.hwnd, w.mon.Width, w.mon.Height)
	if err != nil {
		return err
	}
	w.renderer = r
	return nil
}

func (w *worker) resetRenderWindow() error {
	if w.hwnd != 0 {
		unregisterWindowContext(w.hwnd)
		if isWindowHandle(w.hwnd) {
			_, _, _ = procDestroyWindow.Call(w.hwnd)
		}
		w.hwnd = 0
	}
	hInstance, _, _ := procGetModuleHandleW.Call(0)
	if w.ctx == nil {
		w.ctx = &windowContext{}
	}
	hwnd, err := createRenderWindow(hInstance, w.mon.Width, w.mon.Height, w.ctx)
	if err != nil {
		return err
	}
	w.hwnd = hwnd
	if w.parent == 0 || !isWindowHandle(w.parent) {
		parent, topo, err := FindWorkerW()
		if err != nil {
			return err
		}
		w.parent = parent
		w.topo = topo
	}
	if err := AttachToDesktop(w.hwnd, w.parent, w.mon, w.topo); err != nil {
		return err
	}
	return nil
}

func (w *worker) cleanupResources() {
	if w.backend != nil {
		w.backend.Destroy()
		w.backend = nil
	}
	w.setExternalBackend(false)
	if w.renderer != nil {
		w.renderer.Destroy()
		w.renderer = nil
	}

	hadWindow := w.hwnd != 0
	if w.hwnd != 0 {
		unregisterWindowContext(w.hwnd)
		if isWindowHandle(w.hwnd) {
			_, _, _ = procDestroyWindow.Call(w.hwnd)
		}
		w.hwnd = 0
	}
	if w.listener != 0 {
		unregisterWindowContext(w.listener)
		if isWindowHandle(w.listener) {
			_, _, _ = procDestroyWindow.Call(w.listener)
		}
		w.listener = 0
	}
	w.parent = 0

	if hadWindow {
		RefreshDesktopAfterExit()
	}
}

func (w *worker) pumpMessages() {
	var msg msgStruct
	for {
		r, _, _ := procPeekMessageW.Call(uintptr(unsafe.Pointer(&msg)), 0, 0, 0, pmRemove)
		if r == 0 {
			break
		}
		_, _, _ = procTranslateMessage.Call(uintptr(unsafe.Pointer(&msg)))
		_, _, _ = procDispatchMessageW.Call(uintptr(unsafe.Pointer(&msg)))
	}
	runtime.KeepAlive(&msg)
}

func (w *worker) handleCommand(cmd workerCmd) bool {
	switch cmd.kind {
	case cmdStop:
		if cmd.ack != nil {
			cmd.ack <- nil
		}
		return true
	case cmdApply:
		err := w.applyOptions(cmd.opts)
		if cmd.ack != nil {
			cmd.ack <- err
		}
		return false
	case cmdSetManualPaused:
		w.manualPaused = cmd.paused
		if cmd.paused {
			w.publishStateIfChanged(StatePausedManual)
		} else {
			w.nextFsCheck = time.Time{}
		}
		if cmd.ack != nil {
			cmd.ack <- nil
		}
		return false
	case cmdGetMetaJSON:
		var res metaResult
		if w.backend == nil {
			res.err = ErrNoBackend
		} else {
			res.meta, res.err = w.backend.GetMetaJSON()
		}
		if cmd.metaAck != nil {
			cmd.metaAck <- res
		}
		return false
	case cmdSetParamJSON:
		var err error
		if w.backend == nil {
			err = ErrNoBackend
		} else {
			err = w.backend.SetParamJSON(cmd.cmdJSON)
		}
		if cmd.ack != nil {
			cmd.ack <- err
		}
		return false
	default:
		return false
	}
}

func (w *worker) publishStateIfChanged(state RunState) {
	if w.currentState == state {
		return
	}
	w.currentState = state
	if state != StateRunning {
		w.displayFPS = 0
	}
	w.mgr.updateStatus(true, func(st *Status) {
		st.State = state
		if state == StateRunning {
			st.LastError = ""
		}
	})
}

func (w *worker) runLoop() {
	now := time.Now()
	w.frameDur = time.Second / time.Duration(w.opts.TargetFPS)
	w.lastFrame = now
	w.fpsStart = now
	w.nextFsCheck = now
	w.nextParentCheck = now.Add(2 * time.Second)
	nextFrame := now

	for {
		for {
			select {
			case cmd := <-w.cmdCh:
				if w.handleCommand(cmd) {
					return
				}
				continue
			default:
			}
			break
		}

		w.pumpMessages()
		now = time.Now()

		if w.ctx != nil && w.ctx.consumeTaskbarCreated() {
			w.reattachAt = now.Add(300 * time.Millisecond)
		}
		if !w.reattachAt.IsZero() && !now.Before(w.reattachAt) {
			w.reattachAt = time.Time{}
			w.tryReattach()
			now = time.Now()
			nextFrame = now
		}

		if !now.Before(w.nextParentCheck) {
			w.nextParentCheck = now.Add(2 * time.Second)
			if w.hwnd == 0 || !isWindowHandle(w.hwnd) || w.parent == 0 || !isWindowHandle(w.parent) {
				w.tryReattach()
				now = time.Now()
				nextFrame = now
			}
		}

		if w.opts.PauseOnFullscreen {
			if !now.Before(w.nextFsCheck) {
				w.nextFsCheck = now.Add(500 * time.Millisecond)
				w.fsObscured = isFullscreenObscuring(w.mon, w.hwnd)
			}
		} else {
			w.fsObscured = false
		}

		paused := w.manualPaused || w.fsObscured
		if paused {
			state := StatePausedManual
			if !w.manualPaused && w.fsObscured {
				state = StatePausedFullscreen
			}
			w.publishStateIfChanged(state)

			wait := 500 * time.Millisecond
			if !w.reattachAt.IsZero() {
				if d := time.Until(w.reattachAt); d < wait {
					if d < time.Millisecond {
						d = time.Millisecond
					}
					wait = d
				}
			}
			if d := time.Until(w.nextParentCheck); d < wait {
				if d < time.Millisecond {
					d = time.Millisecond
				}
				wait = d
			}

			timer := time.NewTimer(wait)
			select {
			case cmd := <-w.cmdCh:
				if !timer.Stop() {
					select {
					case <-timer.C:
					default:
					}
				}
				if w.handleCommand(cmd) {
					return
				}
			case <-timer.C:
			}
			w.lastFrame = time.Now()
			w.fpsStart = w.lastFrame
			w.fpsFrames = 0
			nextFrame = w.lastFrame
			continue
		}

		w.publishStateIfChanged(StateRunning)

		if wait := time.Until(nextFrame); wait > 0 {
			time.Sleep(wait)
			handled := false
			for {
				select {
				case cmd := <-w.cmdCh:
					if w.handleCommand(cmd) {
						return
					}
					handled = true
					continue
				default:
				}
				break
			}
			w.pumpMessages()
			if handled {
				continue
			}
		}

		now = time.Now()
		dt := now.Sub(w.lastFrame).Seconds()
		if dt <= 0 || math.IsNaN(dt) || math.IsInf(dt, 0) {
			dt = 1.0 / float64(w.opts.TargetFPS)
		}
		if dt > 0.25 {
			dt = 0.25
		}
		w.lastFrame = now

		px, py, pressed := pollPointer(w.mon)
		w.mgr.updateStatus(false, func(st *Status) {
			st.PointerX = px
			st.PointerY = py
		})

		w.displayFPS = smoothDisplayFPS(w.displayFPS, dt)
		if w.backend != nil {
			w.backend.SetPointer(px, py, pressed)
			w.backend.UpdateAndRender(float32(dt))
		} else if w.renderer != nil {
			w.renderer.Render(dt, renderHUD{
				SceneID:     w.opts.SceneID,
				AccentTheme: w.opts.AccentTheme,
				FPS:         w.displayFPS,
				Topology:    w.topo,
				Monitor:     w.mon,
				PointerX:    px,
				PointerY:    py,
				Pressed:     pressed,
			})
		}

		w.fpsFrames++
		if elapsed := now.Sub(w.fpsStart).Seconds(); elapsed >= 1.0 {
			fps := float64(w.fpsFrames) / elapsed
			w.fpsFrames = 0
			w.fpsStart = now
			w.displayFPS = fps
			w.mgr.updateStatus(true, func(st *Status) {
				st.FPS = fps
			})
		}

		nextFrame = nextFrame.Add(w.frameDur)
		if now.Sub(nextFrame) > 4*w.frameDur {
			nextFrame = now.Add(w.frameDur)
		}
	}
}

func smoothDisplayFPS(prev, dt float64) float64 {
	if dt <= 0 {
		return prev
	}
	inst := 1.0 / dt
	if prev <= 0 || math.IsNaN(prev) || math.IsInf(prev, 0) {
		return inst
	}
	return prev*0.9 + inst*0.1
}

func pollPointer(mon MonitorInfo) (normX, normY float32, pressed bool) {
	var pt point
	r, _, _ := procGetCursorPos.Call(uintptr(unsafe.Pointer(&pt)))
	runtime.KeepAlive(&pt)
	if r != 0 {
		normX, normY = NormalizeCursorPos(pt.X, pt.Y, mon)
	}
	ks, _, _ := procGetAsyncKeyState.Call(vkLButton)
	pressed = ks&0x8000 != 0
	return normX, normY, pressed
}

func sameBackend(a, b engine.Backend) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	va, vb := reflect.ValueOf(a), reflect.ValueOf(b)
	if va.Type() != vb.Type() {
		return false
	}
	if va.Type().Comparable() {
		return a == b
	}
	return false
}

func (w *worker) applyOptions(opts StartOptions) error {
	opts = opts.Normalize()

	monitors, err := ListMonitors()
	if err != nil {
		return err
	}
	newMon, err := SelectMonitor(monitors, opts.MonitorID)
	if err != nil {
		return err
	}

	monChanged := newMon.ID != w.mon.ID ||
		newMon.Left != w.mon.Left || newMon.Top != w.mon.Top ||
		newMon.Right != w.mon.Right || newMon.Bottom != w.mon.Bottom ||
		newMon.Width != w.mon.Width || newMon.Height != w.mon.Height

	if monChanged {
		if w.hwnd != 0 && isWindowHandle(w.hwnd) && w.parent != 0 && isWindowHandle(w.parent) {
			if err := AttachToDesktop(w.hwnd, w.parent, newMon, w.topo); err != nil {
				return err
			}
		}
		if w.renderer != nil {
			if err := w.renderer.Resize(newMon.Width, newMon.Height); err != nil {
				return err
			}
		}
		if w.backend != nil {
			w.backend.Resize(newMon.Width, newMon.Height)
		}
		w.mon = newMon
	}

	switch {
	case opts.Backend != nil && sameBackend(opts.Backend, w.backend):
		newEntry := strings.TrimSpace(opts.ModelEntryPath)
		oldEntry := strings.TrimSpace(w.opts.ModelEntryPath)
		if newEntry != oldEntry && newEntry != "" {
			if err := w.backend.LoadModel(newEntry); err != nil {
				return fmt.Errorf("wallpaper: 切换模型失败: %w", err)
			}
		}
		w.opts.Backend = opts.Backend
	case opts.Backend == nil && w.backend == nil:
		w.opts.Backend = nil
	default:
		oldRenderer, oldBackend := w.renderer, w.backend
		w.renderer = nil
		w.backend = nil
		w.setExternalBackend(false)
		if oldBackend != nil {
			oldBackend.Destroy()
		}
		if oldRenderer != nil {
			oldRenderer.Destroy()
		}
		if err := w.resetRenderWindow(); err != nil {
			return err
		}

		if opts.Backend == nil {
			r, err := newGDIRenderer(w.hwnd, w.mon.Width, w.mon.Height)
			if err != nil {
				return err
			}
			w.renderer = r
		} else {
			_, isImageBackend := opts.Backend.(*engine.ImageBackend)
			w.setExternalBackend(!isImageBackend)
			if err := opts.Backend.Create(w.hwnd, w.mon.Width, w.mon.Height); err != nil {
				opts.Backend.Destroy()
				w.setExternalBackend(false)
				return fmt.Errorf("wallpaper: 切换渲染后端 Create 失败: %w", err)
			}
			if entry := strings.TrimSpace(opts.ModelEntryPath); entry != "" {
				if err := opts.Backend.LoadModel(entry); err != nil {
					opts.Backend.Destroy()
					w.setExternalBackend(false)
					return fmt.Errorf("wallpaper: 切换模型加载失败: %w", err)
				}
			}
			w.backend = opts.Backend
		}
		w.opts.Backend = opts.Backend
	}

	w.opts.MonitorID = opts.MonitorID
	w.opts.TargetFPS = opts.TargetFPS
	w.opts.PauseOnFullscreen = opts.PauseOnFullscreen
	w.opts.AccentTheme = opts.AccentTheme
	w.opts.SceneID = opts.SceneID
	w.opts.ModelEntryPath = opts.ModelEntryPath
	w.opts.BackendName = opts.BackendName
	w.frameDur = time.Second / time.Duration(w.opts.TargetFPS)
	if w.opts.PauseOnFullscreen {
		w.nextFsCheck = time.Time{}
	} else {
		w.fsObscured = false
	}

	w.mgr.updateStatus(true, func(st *Status) {
		st.Topology = w.topo
		st.Monitor = w.mon
		st.AccentTheme = w.opts.AccentTheme
		st.SceneID = w.opts.SceneID
		st.BackendName = w.opts.BackendName
		st.LastError = ""
	})
	return nil
}

func (w *worker) refreshMonitorOnReattach() {
	monitors, err := ListMonitors()
	if err != nil {
		return
	}
	newMon, err := SelectMonitor(monitors, w.opts.MonitorID)
	if err != nil {
		return
	}
	geomChanged := newMon.ID != w.mon.ID ||
		newMon.Left != w.mon.Left || newMon.Top != w.mon.Top ||
		newMon.Right != w.mon.Right || newMon.Bottom != w.mon.Bottom ||
		newMon.Width != w.mon.Width || newMon.Height != w.mon.Height
	if !geomChanged {
		return
	}
	sizeChanged := newMon.Width != w.mon.Width || newMon.Height != w.mon.Height
	w.mon = newMon
	if sizeChanged {
		if w.renderer != nil {
			_ = w.renderer.Resize(newMon.Width, newMon.Height)
		}
		if w.backend != nil {
			w.backend.Resize(newMon.Width, newMon.Height)
		}
	}
}

func (w *worker) tryReattach() {
	w.refreshMonitorOnReattach()

	if w.hwnd == 0 || !isWindowHandle(w.hwnd) {
		if err := w.recreateRenderWindow(); err != nil {
			w.reportRecoveryError(err)
			return
		}
	}

	parent, topo, err := FindWorkerW()
	if err != nil {
		w.reportRecoveryError(err)
		return
	}
	if err := AttachToDesktop(w.hwnd, parent, w.mon, topo); err != nil {
		w.reportRecoveryError(err)
		return
	}
	w.parent = parent
	w.topo = topo
	w.mgr.updateStatus(true, func(st *Status) {
		st.Topology = topo
		st.Monitor = w.mon
		st.LastError = ""
	})
}

func (w *worker) reportRecoveryError(err error) {
	if err == nil {
		return
	}
	w.mgr.updateStatus(true, func(st *Status) {
		st.LastError = err.Error()
	})
}

func (w *worker) recreateRenderWindow() error {
	if w.backend != nil {
		w.backend.Destroy()
		w.backend = nil
	}
	w.setExternalBackend(false)
	if w.renderer != nil {
		w.renderer.Destroy()
		w.renderer = nil
	}
	if w.hwnd != 0 {
		unregisterWindowContext(w.hwnd)
		if isWindowHandle(w.hwnd) {
			_, _, _ = procDestroyWindow.Call(w.hwnd)
		}
		w.hwnd = 0
	}

	hInstance, _, _ := procGetModuleHandleW.Call(0)
	if w.ctx == nil {
		w.ctx = &windowContext{}
	}
	if w.listener == 0 || !isWindowHandle(w.listener) {
		if w.listener != 0 {
			unregisterWindowContext(w.listener)
			w.listener = 0
		}
		listener, err := createHiddenListenerWindow(hInstance, w.ctx)
		if err != nil {
			return err
		}
		w.listener = listener
	}

	hwnd, err := createRenderWindow(hInstance, w.mon.Width, w.mon.Height, w.ctx)
	if err != nil {
		return err
	}
	w.hwnd = hwnd
	if err := w.initRenderer(); err != nil {
		unregisterWindowContext(hwnd)
		if isWindowHandle(hwnd) {
			_, _, _ = procDestroyWindow.Call(hwnd)
		}
		w.hwnd = 0
		return err
	}
	return nil
}
