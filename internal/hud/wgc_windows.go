//go:build windows

package hud

import (
	"image"
	"runtime"
	"sync"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

// WGC（Windows.Graphics.Capture）定向抓取游戏单个 HWND 的 GPU 画面：
// 1. 只抓取游戏窗口自身，天然不会拍到浮在其上的 HUD，无需开启 WDA_EXCLUDEFROMCAPTURE，
//    因此系统截图与第三方截图工具 100% 随时可以拍到 HUD。
// 2. 通过 ID3D11DeviceContext::CopySubresourceRegion 只回读 HUD 透明画布重叠的一小块矩形
//    （例如 496×184），避免整屏/整窗 GDI BitBlt 与 CPU 全帧像素转换开销。
// 3. 所有 COM/WinRT 交互均通过纯 syscall 完成，零 CGo、零额外依赖。

var (
	wgcOle32   = windows.NewLazySystemDLL("ole32.dll")
	wgcCombase = windows.NewLazySystemDLL("combase.dll")
	wgcD3D11   = windows.NewLazySystemDLL("d3d11.dll")

	procCoIncrementMTAUsage            = wgcOle32.NewProc("CoIncrementMTAUsage")
	procRoInitialize                   = wgcCombase.NewProc("RoInitialize")
	procRoGetActivationFactory         = wgcCombase.NewProc("RoGetActivationFactory")
	procWindowsCreateString            = wgcCombase.NewProc("WindowsCreateString")
	procWindowsDeleteString            = wgcCombase.NewProc("WindowsDeleteString")
	procD3D11CreateDevice              = wgcD3D11.NewProc("D3D11CreateDevice")
	procCreateDirect3D11DeviceFromDXGI = wgcD3D11.NewProc("CreateDirect3D11DeviceFromDXGIDevice")
)

var (
	iidIDXGIDevice                     = windows.GUID{Data1: 0x54EC77FA, Data2: 0x1377, Data3: 0x44E6, Data4: [8]byte{0x8C, 0x32, 0x88, 0xFD, 0x5F, 0x44, 0xC8, 0x4C}}
	iidID3D11Texture2D                 = windows.GUID{Data1: 0x6F15AAF2, Data2: 0xD208, Data3: 0x4E89, Data4: [8]byte{0x9A, 0xB4, 0x48, 0x95, 0x35, 0xD3, 0x4F, 0x9C}}
	iidIDirect3DDevice                 = windows.GUID{Data1: 0xA37624AB, Data2: 0x8D5F, Data3: 0x4650, Data4: [8]byte{0x9D, 0x3E, 0x9E, 0xAE, 0x3D, 0x9B, 0xC6, 0x70}}
	iidIDirect3DDxgiInterfaceAccess    = windows.GUID{Data1: 0xA9B3D012, Data2: 0x3DF2, Data3: 0x4EE3, Data4: [8]byte{0xB8, 0xD1, 0x86, 0x95, 0xF4, 0x57, 0xD3, 0xC1}}
	iidIClosable                       = windows.GUID{Data1: 0x30D5A829, Data2: 0x7FA4, Data3: 0x4026, Data4: [8]byte{0x83, 0xBB, 0xD7, 0x5B, 0xAE, 0x4E, 0xA9, 0x9E}}
	iidIGraphicsCaptureItemInterop     = windows.GUID{Data1: 0x3628E81B, Data2: 0x3CAC, Data3: 0x4C60, Data4: [8]byte{0xB7, 0xF4, 0x23, 0xCE, 0x0E, 0x0C, 0x33, 0x56}}
	iidIGraphicsCaptureItem            = windows.GUID{Data1: 0x79C3F95B, Data2: 0x31F7, Data3: 0x4EC2, Data4: [8]byte{0xA4, 0x64, 0x63, 0x2E, 0xF5, 0xD3, 0x07, 0x60}}
	iidIDirect3D11CaptureFramePoolStat = windows.GUID{Data1: 0x589B103F, Data2: 0x6BBC, Data3: 0x5DF5, Data4: [8]byte{0xA9, 0x91, 0x02, 0xE2, 0x8B, 0x3B, 0x66, 0xD5}}
	iidIGraphicsCaptureSession2        = windows.GUID{Data1: 0x2C39AE40, Data2: 0x7D2E, Data3: 0x5044, Data4: [8]byte{0x80, 0x4E, 0x8B, 0x67, 0x99, 0xD4, 0xCF, 0x9E}}
	iidIGraphicsCaptureSession3        = windows.GUID{Data1: 0xF2CDD966, Data2: 0x22AE, Data3: 0x5EA1, Data4: [8]byte{0x95, 0x96, 0x3A, 0x28, 0x93, 0x44, 0xC3, 0xBE}}
)

const (
	roInitMultithreaded            = 1
	d3dDriverTypeHardware          = 1
	d3d11CreateDeviceBgraSupport   = 0x20
	d3d11SDKVersion                = 7
	dxgiFormatB8G8R8A8UNorm        = 87
	d3d11UsageStaging              = 3
	d3d11CPUAccessRead             = 0x20000
	d3d11MapRead                   = 1
	dwmwaExtendedFrameBounds       = 9
	wgcBufferCount                 = 2
	maxHUDCaptureW, maxHUDCaptureH = 4096, 2048
)

type wgcSizeInt32 struct {
	width  int32
	height int32
}

func packSizeInt32(w, h int32) uintptr {
	return uintptr(uint32(w)) | (uintptr(uint32(h)) << 32)
}

func hrFailed(hr uintptr) bool {
	return int32(hr) < 0
}

type d3d11Texture2DDesc struct {
	Width          uint32
	Height         uint32
	MipLevels      uint32
	ArraySize      uint32
	Format         uint32
	SampleCount    uint32
	SampleQuality  uint32
	Usage          uint32
	BindFlags      uint32
	CPUAccessFlags uint32
	MiscFlags      uint32
}

type d3d11Box struct {
	Left, Top, Front    uint32
	Right, Bottom, Back uint32
}

type d3d11MappedSubresource struct {
	pData      unsafe.Pointer
	rowPitch   uint32
	depthPitch uint32
}

func comVtbl(obj uintptr) *[64]uintptr {
	return *(**[64]uintptr)(unsafe.Pointer(obj))
}

func comRelease(obj uintptr) {
	if obj == 0 {
		return
	}
	vtbl := comVtbl(obj)
	syscall.SyscallN(vtbl[2], obj)
}

func comQueryInterface(obj uintptr, iid *windows.GUID) (uintptr, bool) {
	if obj == 0 {
		return 0, false
	}
	var out uintptr
	vtbl := comVtbl(obj)
	hr, _, _ := syscall.SyscallN(vtbl[0], obj, uintptr(unsafe.Pointer(iid)), uintptr(unsafe.Pointer(&out)))
	if hrFailed(hr) || out == 0 {
		return 0, false
	}
	return out, true
}

func comClose(obj uintptr) {
	if obj == 0 {
		return
	}
	if closable, ok := comQueryInterface(obj, &iidIClosable); ok {
		vtbl := comVtbl(closable)
		syscall.SyscallN(vtbl[6], closable)
		comRelease(closable)
	}
}

func newHString(s string) (uintptr, error) {
	u, err := windows.UTF16FromString(s)
	if err != nil {
		return 0, err
	}
	length := uint32(len(u) - 1)
	var hs uintptr
	hr, _, _ := procWindowsCreateString.Call(uintptr(unsafe.Pointer(&u[0])), uintptr(length), uintptr(unsafe.Pointer(&hs)))
	if hrFailed(hr) {
		return 0, windows.Errno(hr)
	}
	return hs, nil
}

func deleteHString(hs uintptr) {
	if hs != 0 {
		_, _, _ = procWindowsDeleteString.Call(hs)
	}
}

func roGetActivationFactory(className string, iid *windows.GUID) (uintptr, bool) {
	hs, err := newHString(className)
	if err != nil {
		return 0, false
	}
	defer deleteHString(hs)
	var factory uintptr
	hr, _, _ := procRoGetActivationFactory.Call(hs, uintptr(unsafe.Pointer(iid)), uintptr(unsafe.Pointer(&factory)))
	if hrFailed(hr) || factory == 0 {
		return 0, false
	}
	return factory, true
}

var (
	wgcRoOnce    sync.Once
	wgcMTACookie uintptr
	wgcMu        sync.Mutex
	wgcCap       *wgcCapturer
)

// ensureRoInitialized 通过 CoIncrementMTAUsage 保持进程级 MTA 常驻，
// 避免 Go 调度器销毁或迁移普通工作线程后导致 WinRT MTA 计数归零。
func ensureRoInitialized() {
	wgcRoOnce.Do(func() {
		if procCoIncrementMTAUsage.Find() == nil {
			hr, _, _ := procCoIncrementMTAUsage.Call(uintptr(unsafe.Pointer(&wgcMTACookie)))
			if !hrFailed(hr) {
				return
			}
		}
		_, _, _ = procRoInitialize.Call(roInitMultithreaded)
	})
}

type wgcCapturer struct {
	targetHWND   uintptr
	d3dDevice    uintptr
	d3dContext   uintptr
	winrtDevice  uintptr
	item         uintptr
	framePool    uintptr
	session      uintptr
	poolW, poolH int32

	stagingTex uintptr
	stagingW   uint32
	stagingH   uint32

	// 双缓冲复用 RGBA 像素切片，消除 60fps 下的持续大块堆分配与 GC 抖动。
	bufs   [2]*image.RGBA
	bufIdx int
}

func (c *wgcCapturer) close() {
	if c == nil {
		return
	}
	if c.stagingTex != 0 {
		comRelease(c.stagingTex)
		c.stagingTex = 0
	}
	if c.session != 0 {
		comClose(c.session)
		comRelease(c.session)
		c.session = 0
	}
	if c.framePool != 0 {
		comClose(c.framePool)
		comRelease(c.framePool)
		c.framePool = 0
	}
	if c.item != 0 {
		comRelease(c.item)
		c.item = 0
	}
	if c.winrtDevice != 0 {
		comRelease(c.winrtDevice)
		c.winrtDevice = 0
	}
	if c.d3dContext != 0 {
		comRelease(c.d3dContext)
		c.d3dContext = 0
	}
	if c.d3dDevice != 0 {
		comRelease(c.d3dDevice)
		c.d3dDevice = 0
	}
	c.targetHWND = 0
	c.poolW, c.poolH = 0, 0
	c.stagingW, c.stagingH = 0, 0
	c.bufs[0], c.bufs[1] = nil, nil
}

func newWGCCapturer(gameHWND uintptr) *wgcCapturer {
	if gameHWND == 0 {
		return nil
	}
	ensureRoInitialized()

	// 1. 创建带 BGRA 支持的 D3D11 设备。
	var d3dDevice, d3dContext uintptr
	hr, _, _ := procD3D11CreateDevice.Call(
		0,
		d3dDriverTypeHardware,
		0,
		d3d11CreateDeviceBgraSupport,
		0,
		0,
		d3d11SDKVersion,
		uintptr(unsafe.Pointer(&d3dDevice)),
		0,
		uintptr(unsafe.Pointer(&d3dContext)),
	)
	if hrFailed(hr) || d3dDevice == 0 || d3dContext == 0 {
		comRelease(d3dContext)
		comRelease(d3dDevice)
		return nil
	}

	c := &wgcCapturer{
		targetHWND: gameHWND,
		d3dDevice:  d3dDevice,
		d3dContext: d3dContext,
	}

	// 2. 转成 WinRT IDirect3DDevice。
	dxgiDevice, ok := comQueryInterface(d3dDevice, &iidIDXGIDevice)
	if !ok {
		c.close()
		return nil
	}
	var inspectable uintptr
	hr, _, _ = procCreateDirect3D11DeviceFromDXGI.Call(dxgiDevice, uintptr(unsafe.Pointer(&inspectable)))
	comRelease(dxgiDevice)
	if hrFailed(hr) || inspectable == 0 {
		c.close()
		return nil
	}
	winrtDevice, ok := comQueryInterface(inspectable, &iidIDirect3DDevice)
	comRelease(inspectable)
	if !ok {
		c.close()
		return nil
	}
	c.winrtDevice = winrtDevice

	// 3. 为目标游戏 HWND 创建 GraphicsCaptureItem。
	interop, ok := roGetActivationFactory("Windows.Graphics.Capture.GraphicsCaptureItem", &iidIGraphicsCaptureItemInterop)
	if !ok {
		c.close()
		return nil
	}
	var item uintptr
	vtbl := comVtbl(interop)
	// IGraphicsCaptureItemInterop::CreateForWindow is vtable slot 3.
	hr, _, _ = syscall.SyscallN(vtbl[3], interop, gameHWND, uintptr(unsafe.Pointer(&iidIGraphicsCaptureItem)), uintptr(unsafe.Pointer(&item)))
	comRelease(interop)
	if hrFailed(hr) || item == 0 {
		c.close()
		return nil
	}
	c.item = item

	var sz wgcSizeInt32
	itemVtbl := comVtbl(item)
	// IGraphicsCaptureItem::get_Size is vtable slot 7.
	hr, _, _ = syscall.SyscallN(itemVtbl[7], item, uintptr(unsafe.Pointer(&sz)))
	if hrFailed(hr) || sz.width <= 0 || sz.height <= 0 {
		c.close()
		return nil
	}
	c.poolW, c.poolH = sz.width, sz.height

	// 4. 创建 FreeThreaded FramePool（后台线程直接 TryGetNextFrame，不依赖 DispatcherQueue）。
	poolStatics, ok := roGetActivationFactory("Windows.Graphics.Capture.Direct3D11CaptureFramePool", &iidIDirect3D11CaptureFramePoolStat)
	if !ok {
		c.close()
		return nil
	}
	var framePool uintptr
	psVtbl := comVtbl(poolStatics)
	// IDirect3D11CaptureFramePoolStatics2::CreateFreeThreaded is vtable slot 6.
	hr, _, _ = syscall.SyscallN(
		psVtbl[6],
		poolStatics,
		winrtDevice,
		dxgiFormatB8G8R8A8UNorm,
		wgcBufferCount,
		packSizeInt32(sz.width, sz.height),
		uintptr(unsafe.Pointer(&framePool)),
	)
	comRelease(poolStatics)
	if hrFailed(hr) || framePool == 0 {
		c.close()
		return nil
	}
	c.framePool = framePool

	// 5. 创建并启动 CaptureSession；尽量关闭鼠标光标与 Win11 黄色捕获边框。
	var session uintptr
	fpVtbl := comVtbl(framePool)
	// IDirect3D11CaptureFramePool::CreateCaptureSession is vtable slot 10.
	hr, _, _ = syscall.SyscallN(fpVtbl[10], framePool, item, uintptr(unsafe.Pointer(&session)))
	if hrFailed(hr) || session == 0 {
		c.close()
		return nil
	}
	c.session = session

	if s2, ok := comQueryInterface(session, &iidIGraphicsCaptureSession2); ok {
		s2Vtbl := comVtbl(s2)
		// put_IsCursorCaptureEnabled is vtable slot 7.
		syscall.SyscallN(s2Vtbl[7], s2, 0)
		comRelease(s2)
	}
	if s3, ok := comQueryInterface(session, &iidIGraphicsCaptureSession3); ok {
		s3Vtbl := comVtbl(s3)
		// put_IsBorderRequired is vtable slot 7 (Win11+).
		syscall.SyscallN(s3Vtbl[7], s3, 0)
		comRelease(s3)
	}

	sVtbl := comVtbl(session)
	// IGraphicsCaptureSession::StartCapture is vtable slot 6.
	hr, _, _ = syscall.SyscallN(sVtbl[6], session)
	if hrFailed(hr) {
		c.close()
		return nil
	}

	return c
}

func (c *wgcCapturer) ensureStaging(w, h uint32) bool {
	if c.stagingTex != 0 && c.stagingW == w && c.stagingH == h {
		return true
	}
	if c.stagingTex != 0 {
		comRelease(c.stagingTex)
		c.stagingTex = 0
		c.stagingW, c.stagingH = 0, 0
	}
	desc := d3d11Texture2DDesc{
		Width:          w,
		Height:         h,
		MipLevels:      1,
		ArraySize:      1,
		Format:         dxgiFormatB8G8R8A8UNorm,
		SampleCount:    1,
		Usage:          d3d11UsageStaging,
		CPUAccessFlags: d3d11CPUAccessRead,
	}
	var tex uintptr
	devVtbl := comVtbl(c.d3dDevice)
	// ID3D11Device::CreateTexture2D is vtable slot 5.
	hr, _, _ := syscall.SyscallN(devVtbl[5], c.d3dDevice, uintptr(unsafe.Pointer(&desc)), 0, uintptr(unsafe.Pointer(&tex)))
	if hrFailed(hr) || tex == 0 {
		return false
	}
	c.stagingTex = tex
	c.stagingW, c.stagingH = w, h
	return true
}

func (c *wgcCapturer) nextBuffer(w, h int) *image.RGBA {
	idx := c.bufIdx
	c.bufIdx ^= 1
	buf := c.bufs[idx]
	if buf == nil || buf.Rect.Dx() != w || buf.Rect.Dy() != h {
		buf = image.NewRGBA(image.Rect(0, 0, w, h))
		c.bufs[idx] = buf
	}
	return buf
}

func (c *wgcCapturer) recreatePool(w, h int32) bool {
	if w <= 0 || h <= 0 || c.framePool == 0 {
		return false
	}
	fpVtbl := comVtbl(c.framePool)
	// IDirect3D11CaptureFramePool::Recreate is vtable slot 6.
	hr, _, _ := syscall.SyscallN(
		fpVtbl[6],
		c.framePool,
		c.winrtDevice,
		dxgiFormatB8G8R8A8UNorm,
		wgcBufferCount,
		packSizeInt32(w, h),
	)
	if hrFailed(hr) {
		return false
	}
	c.poolW, c.poolH = w, h
	return true
}

func (c *wgcCapturer) grabRegion(hudRect, frameRect hudRect) (img *image.RGBA, fatal bool) {
	if c == nil || c.framePool == 0 {
		return nil, true
	}

	// 尺寸变化时先在本帧拷贝并释放完 latestFrame / surface / srcTex 后再 Recreate，
	// 避免持有帧表面期间重建帧池引发未定义行为。
	var recreateW, recreateH int32
	defer func() {
		if !fatal && recreateW > 0 && recreateH > 0 {
			if !c.recreatePool(recreateW, recreateH) {
				fatal = true
			}
		}
	}()

	// Drain 掉队列里可能积压的旧帧，只保留最新一帧，压低延迟。
	var latestFrame uintptr
	fpVtbl := comVtbl(c.framePool)
	for {
		var frame uintptr
		// IDirect3D11CaptureFramePool::TryGetNextFrame is vtable slot 7.
		hr, _, _ := syscall.SyscallN(fpVtbl[7], c.framePool, uintptr(unsafe.Pointer(&frame)))
		if hrFailed(hr) {
			if latestFrame != 0 {
				comRelease(latestFrame)
			}
			return nil, true
		}
		if frame == 0 {
			break
		}
		if latestFrame != 0 {
			comRelease(latestFrame)
		}
		latestFrame = frame
	}
	if latestFrame == 0 {
		return nil, false
	}
	defer comRelease(latestFrame)

	fVtbl := comVtbl(latestFrame)
	var contentSz wgcSizeInt32
	// IDirect3D11CaptureFrame::get_ContentSize is vtable slot 8.
	hr, _, _ := syscall.SyscallN(fVtbl[8], latestFrame, uintptr(unsafe.Pointer(&contentSz)))
	if !hrFailed(hr) && (contentSz.width != c.poolW || contentSz.height != c.poolH) && contentSz.width > 0 && contentSz.height > 0 {
		recreateW, recreateH = contentSz.width, contentSz.height
	}

	var surface uintptr
	// IDirect3D11CaptureFrame::get_Surface is vtable slot 6.
	hr, _, _ = syscall.SyscallN(fVtbl[6], latestFrame, uintptr(unsafe.Pointer(&surface)))
	if hrFailed(hr) || surface == 0 {
		return nil, hrFailed(hr)
	}
	defer comRelease(surface)

	access, ok := comQueryInterface(surface, &iidIDirect3DDxgiInterfaceAccess)
	if !ok {
		return nil, true
	}
	defer comRelease(access)

	var srcTex uintptr
	accVtbl := comVtbl(access)
	// IDirect3DDxgiInterfaceAccess::GetInterface is vtable slot 3.
	hr, _, _ = syscall.SyscallN(accVtbl[3], access, uintptr(unsafe.Pointer(&iidID3D11Texture2D)), uintptr(unsafe.Pointer(&srcTex)))
	if hrFailed(hr) || srcTex == 0 {
		return nil, true
	}
	defer comRelease(srcTex)

	var srcDesc d3d11Texture2DDesc
	texVtbl := comVtbl(srcTex)
	// ID3D11Texture2D::GetDesc is vtable slot 10.
	syscall.SyscallN(texVtbl[10], srcTex, uintptr(unsafe.Pointer(&srcDesc)))
	if srcDesc.Width == 0 || srcDesc.Height == 0 {
		return nil, false
	}

	// 取纹理尺寸与 ContentSize 的较小值，避免窗口缩小瞬间采到右侧/底部黑边。
	validW := int(srcDesc.Width)
	validH := int(srcDesc.Height)
	if contentSz.width > 0 && int(contentSz.width) < validW {
		validW = int(contentSz.width)
	}
	if contentSz.height > 0 && int(contentSz.height) < validH {
		validH = int(contentSz.height)
	}

	hudW := int(hudRect.right - hudRect.left)
	hudH := int(hudRect.bottom - hudRect.top)
	if hudW <= 0 || hudH <= 0 || hudW > maxHUDCaptureW || hudH > maxHUDCaptureH {
		return nil, false
	}

	// 计算 HUD 与 WGC 有效内容区的物理像素交集区域。
	srcLeft := int(hudRect.left - frameRect.left)
	srcTop := int(hudRect.top - frameRect.top)
	srcRight := srcLeft + hudW
	srcBottom := srcTop + hudH

	dstX, dstY := 0, 0
	if srcLeft < 0 {
		dstX = -srcLeft
		srcLeft = 0
	}
	if srcTop < 0 {
		dstY = -srcTop
		srcTop = 0
	}
	if srcRight > validW {
		srcRight = validW
	}
	if srcBottom > validH {
		srcBottom = validH
	}
	copyW := srcRight - srcLeft
	copyH := srcBottom - srcTop
	if copyW <= 0 || copyH <= 0 {
		return nil, false
	}

	if !c.ensureStaging(uint32(copyW), uint32(copyH)) {
		return nil, true
	}

	box := d3d11Box{
		Left:   uint32(srcLeft),
		Top:    uint32(srcTop),
		Front:  0,
		Right:  uint32(srcRight),
		Bottom: uint32(srcBottom),
		Back:   1,
	}
	ctxVtbl := comVtbl(c.d3dContext)
	// ID3D11DeviceContext::CopySubresourceRegion is vtable slot 46.
	syscall.SyscallN(
		ctxVtbl[46],
		c.d3dContext,
		c.stagingTex,
		0,
		0, 0, 0,
		srcTex,
		0,
		uintptr(unsafe.Pointer(&box)),
	)

	var mapped d3d11MappedSubresource
	// ID3D11DeviceContext::Map is vtable slot 14.
	hr, _, _ = syscall.SyscallN(
		ctxVtbl[14],
		c.d3dContext,
		c.stagingTex,
		0,
		d3d11MapRead,
		0,
		uintptr(unsafe.Pointer(&mapped)),
	)
	if hrFailed(hr) || mapped.pData == nil {
		return nil, true
	}
	defer func() {
		// ID3D11DeviceContext::Unmap is vtable slot 15.
		syscall.SyscallN(ctxVtbl[15], c.d3dContext, c.stagingTex, 0)
	}()

	out := c.nextBuffer(hudW, hudH)
	if copyW < hudW || copyH < hudH {
		clear(out.Pix)
	}
	dst := out.Pix
	dstStride := out.Stride
	srcPitch := int(mapped.rowPitch)

	for y := 0; y < copyH; y++ {
		srcRow := unsafe.Slice((*byte)(unsafe.Add(mapped.pData, y*srcPitch)), copyW*4)
		dstOff := (dstY+y)*dstStride + dstX*4
		for x := 0; x < copyW; x++ {
			si := x * 4
			di := dstOff + x*4
			dst[di] = srcRow[si+2]
			dst[di+1] = srcRow[si+1]
			dst[di+2] = srcRow[si]
			dst[di+3] = 255
		}
	}
	runtime.KeepAlive(box)
	return out, false
}

func isWindowOwnedByPID(hwnd uintptr, pid uint32) bool {
	if hwnd == 0 || pid == 0 {
		return false
	}
	visible, _, _ := hudIsWindowVisible.Call(hwnd)
	if visible == 0 {
		return false
	}
	var wpid uint32
	hudGetWindowThreadProcessID.Call(hwnd, uintptr(unsafe.Pointer(&wpid)))
	return wpid == pid
}

func gameFrameRect(gameHWND uintptr) (hudRect, bool) {
	var r hudRect
	if hr, _, _ := hudDwmGetWindowAttribute.Call(gameHWND, dwmwaExtendedFrameBounds, uintptr(unsafe.Pointer(&r)), unsafe.Sizeof(r)); hr == 0 {
		if r.right > r.left && r.bottom > r.top {
			return r, true
		}
	}
	if ok, _, _ := hudGetWindowRect.Call(gameHWND, uintptr(unsafe.Pointer(&r))); ok != 0 {
		if r.right > r.left && r.bottom > r.top {
			return r, true
		}
	}
	return hudRect{}, false
}

// CaptureGameBackdrop 使用 WGC 定向抓取游戏窗口的 GPU 画面，并只回读 HUD 重叠区域。
// 不会开启 WDA_EXCLUDEFROMCAPTURE，因此截图工具随时可以正常捕获 HUD。
func CaptureGameBackdrop(hudHWND uintptr, gamePID uint32) *image.RGBA {
	if hudHWND == 0 || gamePID == 0 {
		return nil
	}
	var hr hudRect
	if ok, _, _ := hudGetWindowRect.Call(hudHWND, uintptr(unsafe.Pointer(&hr))); ok == 0 {
		return nil
	}

	wgcMu.Lock()
	defer wgcMu.Unlock()

	var gameHWND uintptr
	if wgcCap != nil && isWindowOwnedByPID(wgcCap.targetHWND, gamePID) {
		gameHWND = wgcCap.targetHWND
	} else {
		gameHWND = gameWindow(gamePID)
	}
	if gameHWND == 0 {
		if wgcCap != nil {
			wgcCap.close()
			wgcCap = nil
		}
		return nil
	}

	fr, ok := gameFrameRect(gameHWND)
	if !ok {
		return nil
	}

	if wgcCap != nil && wgcCap.targetHWND != gameHWND {
		wgcCap.close()
		wgcCap = nil
	}
	if wgcCap == nil {
		wgcCap = newWGCCapturer(gameHWND)
		if wgcCap == nil {
			return nil
		}
	}
	img, fatal := wgcCap.grabRegion(hr, fr)
	if fatal {
		wgcCap.close()
		wgcCap = nil
		return nil
	}
	return img
}

// StopBackdropCapture 释放 WGC 捕获会话、帧池与 D3D11 设备资源。
func StopBackdropCapture() {
	wgcMu.Lock()
	defer wgcMu.Unlock()
	if wgcCap != nil {
		wgcCap.close()
		wgcCap = nil
	}
}
