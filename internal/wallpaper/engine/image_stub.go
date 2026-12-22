//go:build !windows

package engine

import (
	"encoding/json"
	"errors"
	"image"
	"strings"
	"sync"
)

// ImageBackend 在非 Windows 平台提供最小内存实现，便于跨平台编译。
type ImageBackend struct {
	mu        sync.Mutex
	width     int32
	height    int32
	modelPath string
	img       image.Image
	view      imageViewTransform
	lastError string
}

func NewImageBackend() *ImageBackend {
	return &ImageBackend{view: defaultImageTransform()}
}

func (b *ImageBackend) Create(_ uintptr, width, height int32) error {
	if width <= 0 || height <= 0 {
		return errors.New("engine: invalid size")
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	b.width = width
	b.height = height
	return nil
}

func (b *ImageBackend) Destroy() {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.img = nil
	b.modelPath = ""
}

func (b *ImageBackend) Resize(width, height int32) {
	if width <= 0 || height <= 0 {
		return
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	b.width = width
	b.height = height
}

func (b *ImageBackend) LoadModel(entryPath string) error {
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
	return nil
}

func (b *ImageBackend) UpdateAndRender(_ float32)     {}
func (b *ImageBackend) SetPointer(_, _ float32, _ bool) {}

func (b *ImageBackend) GetMetaJSON() (string, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	var iw, ih int
	if b.img != nil {
		bounds := b.img.Bounds()
		iw, ih = bounds.Dx(), bounds.Dy()
	}
	raw, err := json.Marshal(imageMetaPayload{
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
	})
	if err != nil {
		return "", err
	}
	return string(raw), nil
}

func (b *ImageBackend) SetParamJSON(cmdJSON string) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	next, err := applyImageControlCommand(cmdJSON, b.view)
	if err != nil {
		b.lastError = err.Error()
		return err
	}
	b.view = next
	b.lastError = ""
	return nil
}

var _ Backend = (*ImageBackend)(nil)
