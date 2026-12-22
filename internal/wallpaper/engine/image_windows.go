//go:build windows

package engine

import (
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"runtime"
	"strings"
	"sync"
	"syscall"
	"time"
	"unsafe"
)

const (
	imgSrcCopy         = 0x00CC0020
	imgDIBRGBColors    = 0
	imgBIRGB           = 0
	imgRefreshInterval = 1500 * time.Millisecond
)

var (
	imgUser32 = syscall.NewLazyDLL("user32.dll")
	imgGdi32  = syscall.NewLazyDLL("gdi32.dll")

	imgProcGetDC              = imgUser32.NewProc("GetDC")
	imgProcReleaseDC          = imgUser32.NewProc("ReleaseDC")
	imgProcCreateCompatibleDC = imgGdi32.NewProc("CreateCompatibleDC")
	imgProcCreateDIBSection   = imgGdi32.NewProc("CreateDIBSection")
	imgProcSelectObject       = imgGdi32.NewProc("SelectObject")
	imgProcDeleteObject       = imgGdi32.NewProc("DeleteObject")
	imgProcDeleteDC           = imgGdi32.NewProc("DeleteDC")
	imgProcBitBlt             = imgGdi32.NewProc("BitBlt")
	imgProcGdiFlush           = imgGdi32.NewProc("GdiFlush")
)

type imgBitmapInfoHeader struct {
	biSize          uint32
	biWidth         int32
	biHeight        int32
	biPlanes        uint16
	biBitCount      uint16
	biCompression   uint32
	biSizeImage     uint32
	biXPelsPerMeter int32
	biYPelsPerMeter int32
	biClrUsed       uint32
	biClrImportant  uint32
}

type imgBitmapInfo struct {
	bmiHeader imgBitmapInfoHeader
	bmiColors [3]uint32
}

// ImageBackend 是纯 Go + Win32 GDI DIBSection 的静态高清图片壁纸后端（零 CGo）。
type ImageBackend struct {
	mu sync.Mutex

	hwnd      uintptr
	width     int32
	height    int32
	memDC     uintptr
	bitmap    uintptr
	oldBitmap uintptr
	pixels    []uint32

	modelPath string
	img       image.Image
	view      imageViewTransform
	lastError string

	needsCompose bool
	needsBlit    bool
	lastBlit     time.Time
}

func NewImageBackend() *ImageBackend {
	return &ImageBackend{
		view: defaultImageTransform(),
	}
}

func (b *ImageBackend) Create(hwnd uintptr, width, height int32) error {
	if b == nil {
		return errors.New("engine: nil ImageBackend")
	}
	if hwnd == 0 {
		return errors.New("engine: ImageBackend 无效的 HWND")
	}
	if width <= 0 || height <= 0 {
		return fmt.Errorf("engine: ImageBackend 无效尺寸 %dx%d", width, height)
	}

	b.mu.Lock()
	defer b.mu.Unlock()

	b.releaseGDILocked()
	b.hwnd = hwnd
	b.width = width
	b.height = height
	if err := b.allocDIBLocked(); err != nil {
		b.releaseGDILocked()
		b.hwnd = 0
		return err
	}
	b.needsCompose = true
	b.needsBlit = true
	b.lastError = ""
	return nil
}

func (b *ImageBackend) Destroy() {
	if b == nil {
		return
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	b.releaseGDILocked()
	b.hwnd = 0
	b.width = 0
	b.height = 0
	b.img = nil
	b.modelPath = ""
	b.needsCompose = false
	b.needsBlit = false
}

func (b *ImageBackend) Resize(width, height int32) {
	if b == nil || width <= 0 || height <= 0 {
		return
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.hwnd == 0 {
		return
	}
	if width == b.width && height == b.height && b.memDC != 0 {
		return
	}
	b.releaseGDILocked()
	b.width = width
	b.height = height
	if err := b.allocDIBLocked(); err != nil {
		b.lastError = err.Error()
		b.releaseGDILocked()
		return
	}
	b.needsCompose = true
	b.needsBlit = true
}

func (b *ImageBackend) LoadModel(entryPath string) error {
	if b == nil {
		return errors.New("engine: nil ImageBackend")
	}
	img, err := decodeStaticImage(entryPath)
	b.mu.Lock()
	defer b.mu.Unlock()
	if err != nil {
		b.lastError = err.Error()
		return err
	}
	b.img = img
	b.modelPath = strings.TrimSpace(entryPath)
	b.view = defaultImageTransform()
	b.lastError = ""
	b.needsCompose = true
	b.needsBlit = true
	return nil
}

func (b *ImageBackend) UpdateAndRender(_ float32) {
	if b == nil {
		return
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.hwnd == 0 || b.memDC == 0 || len(b.pixels) == 0 {
		return
	}
	if b.needsCompose {
		rgba := composeImageToRGBA(b.img, int(b.width), int(b.height), b.view)
		copyRGBAToDIB32(rgba, b.pixels)
		b.needsCompose = false
		b.needsBlit = true
	}
	now := time.Now()
	if !b.needsBlit && !b.lastBlit.IsZero() && now.Sub(b.lastBlit) < imgRefreshInterval {
		return
	}
	_, _, _ = imgProcGdiFlush.Call()
	hdcWindow, _, _ := imgProcGetDC.Call(b.hwnd)
	if hdcWindow == 0 {
		return
	}
	_, _, _ = imgProcBitBlt.Call(
		hdcWindow, 0, 0, uintptr(b.width), uintptr(b.height),
		b.memDC, 0, 0, imgSrcCopy,
	)
	_, _, _ = imgProcReleaseDC.Call(b.hwnd, hdcWindow)
	b.needsBlit = false
	b.lastBlit = now
}

func (b *ImageBackend) SetPointer(_, _ float32, _ bool) {}

func (b *ImageBackend) GetMetaJSON() (string, error) {
	if b == nil {
		return "", errors.New("engine: nil ImageBackend")
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	var iw, ih int
	if b.img != nil {
		bounds := b.img.Bounds()
		iw, ih = bounds.Dx(), bounds.Dy()
	}
	payload := imageMetaPayload{
		Backend:     imageBackendID,
		ModelPath:   b.modelPath,
		Loaded:      b.img != nil,
		Motions:     []string{},
		PlayMode:    "static",
		Scale:       b.view.Scale,
		OffsetX:     b.view.OffsetX,
		OffsetY:     b.view.OffsetY,
		FitMode:     b.view.FitMode,
		ImageWidth:  iw,
		ImageHeight: ih,
		LastError:   b.lastError,
	}
	raw, err := json.Marshal(payload)
	if err != nil {
		return "", err
	}
	return string(raw), nil
}

func (b *ImageBackend) SetParamJSON(cmdJSON string) error {
	if b == nil {
		return errors.New("engine: nil ImageBackend")
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	next, err := applyImageControlCommand(cmdJSON, b.view)
	if err != nil {
		b.lastError = err.Error()
		return err
	}
	if next != b.view {
		b.view = next
		b.needsCompose = true
		b.needsBlit = true
	}
	b.lastError = ""
	return nil
}

func (b *ImageBackend) allocDIBLocked() error {
	hdcWindow, _, _ := imgProcGetDC.Call(b.hwnd)
	if hdcWindow == 0 {
		return errors.New("engine: ImageBackend GetDC 失败")
	}
	defer func() {
		_, _, _ = imgProcReleaseDC.Call(b.hwnd, hdcWindow)
	}()

	memDC, _, _ := imgProcCreateCompatibleDC.Call(hdcWindow)
	if memDC == 0 {
		return errors.New("engine: ImageBackend CreateCompatibleDC 失败")
	}
	b.memDC = memDC

	var bmi imgBitmapInfo
	bmi.bmiHeader.biSize = uint32(unsafe.Sizeof(imgBitmapInfoHeader{}))
	bmi.bmiHeader.biWidth = b.width
	bmi.bmiHeader.biHeight = -b.height
	bmi.bmiHeader.biPlanes = 1
	bmi.bmiHeader.biBitCount = 32
	bmi.bmiHeader.biCompression = imgBIRGB

	var bits unsafe.Pointer
	bmp, _, callErr := imgProcCreateDIBSection.Call(
		hdcWindow,
		uintptr(unsafe.Pointer(&bmi)),
		imgDIBRGBColors,
		uintptr(unsafe.Pointer(&bits)),
		0,
		0,
	)
	runtime.KeepAlive(&bmi)
	if bmp == 0 || bits == nil {
		return fmt.Errorf("engine: ImageBackend CreateDIBSection 失败: %v", callErr)
	}
	b.bitmap = bmp
	b.pixels = unsafe.Slice((*uint32)(bits), int(b.width)*int(b.height))
	for i := range b.pixels {
		b.pixels[i] = imageClearPixel
	}
	oldBmp, _, _ := imgProcSelectObject.Call(memDC, bmp)
	b.oldBitmap = oldBmp
	return nil
}

func (b *ImageBackend) releaseGDILocked() {
	if b.memDC != 0 && b.oldBitmap != 0 {
		_, _, _ = imgProcSelectObject.Call(b.memDC, b.oldBitmap)
		b.oldBitmap = 0
	}
	if b.memDC != 0 {
		_, _, _ = imgProcDeleteDC.Call(b.memDC)
		b.memDC = 0
	}
	if b.bitmap != 0 {
		_, _, _ = imgProcDeleteObject.Call(b.bitmap)
		b.bitmap = 0
	}
	b.pixels = nil
}

var _ Backend = (*ImageBackend)(nil)
