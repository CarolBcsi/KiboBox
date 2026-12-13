package app

import (
	"bytes"
	"container/list"
	"image"
	"image/color"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"runtime"
	"sync"
	"sync/atomic"
	"time"

	"kogyokubox/assets"

	"github.com/egoist/mygo/ui"
	_ "golang.org/x/image/webp"
)

type thumbKey struct {
	Path   string
	Size   int
	Pixel  bool
	Shadow bool
}

type thumbEntry struct {
	key     thumbKey
	bitmap  *ui.Bitmap
	bytes   int64
	element *list.Element
}

// thumbCache is a small decoded-image cache shared by every native page.
// Keys include the requested size so a 58px card never pins a 512px detail
// image, and the LRU budget keeps long scrolling from growing without bound.
type thumbCache struct {
	mu       sync.Mutex
	maxBytes int64
	used     int64
	entries  map[thumbKey]*thumbEntry
	lru      *list.List
	failed   map[thumbKey]bool

	inflight      map[thumbKey]bool
	queue         chan thumbKey
	asyncReady    func()
	workersOnce   sync.Once
	notifyPending atomic.Bool

	fullMu      sync.Mutex
	fullMax     int
	fullEntries []fullBitmapEntry
	fullFailed  map[string]bool
}

type fullBitmapEntry struct {
	path   string
	bitmap *ui.Bitmap
}

func newThumbCache(maxBytes int64) *thumbCache {
	return &thumbCache{
		maxBytes:   maxBytes,
		entries:    map[thumbKey]*thumbEntry{},
		lru:        list.New(),
		failed:     map[thumbKey]bool{},
		inflight:   map[thumbKey]bool{},
		fullMax:    2,
		fullFailed: map[string]bool{},
	}
}

// enableAsync 开启后台异步解码：UI 线程缓存未命中时立即返回 nil 占位，
// 由固定工作池解码入缓存后，按 16ms 合并节流回调 onReady 触发局部重绘。
// 无窗口测试不调用此方法，保持同步解码以确保截图测试首帧稳定。
func (t *thumbCache) enableAsync(onReady func()) {
	if onReady == nil {
		return
	}
	t.mu.Lock()
	t.asyncReady = onReady
	if t.queue == nil {
		t.queue = make(chan thumbKey, 256)
	}
	t.mu.Unlock()
	t.workersOnce.Do(func() {
		workers := runtime.NumCPU() / 2
		if workers < 2 {
			workers = 2
		}
		if workers > 4 {
			workers = 4
		}
		for i := 0; i < workers; i++ {
			go t.decodeWorker()
		}
	})
}

func (t *thumbCache) decodeWorker() {
	for key := range t.queue {
		var bmp *ui.Bitmap
		switch {
		case key.Shadow:
			bmp = t.warmCardArtBitmap(key.Path, key.Size, key.Pixel)
		case key.Pixel:
			bmp = t.warmPixelBitmap(key.Path, key.Size)
		default:
			bmp = t.warmBitmap(key.Path, key.Size)
		}
		t.mu.Lock()
		delete(t.inflight, key)
		ready := t.asyncReady
		t.mu.Unlock()
		if bmp != nil && ready != nil && t.notifyPending.CompareAndSwap(false, true) {
			time.AfterFunc(16*time.Millisecond, func() {
				t.notifyPending.Store(false)
				ready()
			})
		}
	}
}

func (t *thumbCache) enqueueAsync(key thumbKey) bool {
	t.mu.Lock()
	if t.asyncReady == nil || t.queue == nil {
		t.mu.Unlock()
		return false
	}
	if t.inflight[key] {
		t.mu.Unlock()
		return true
	}
	t.inflight[key] = true
	q := t.queue
	t.mu.Unlock()
	select {
	case q <- key:
	default:
		t.mu.Lock()
		delete(t.inflight, key)
		t.mu.Unlock()
	}
	return true
}

func (t *thumbCache) lookup(key thumbKey) (*ui.Bitmap, bool) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if entry, ok := t.entries[key]; ok {
		t.lru.MoveToFront(entry.element)
		return entry.bitmap, true
	}
	if t.failed[key] {
		return nil, true
	}
	return nil, false
}

func (t *thumbCache) markFailed(key thumbKey) {
	t.mu.Lock()
	t.failed[key] = true
	t.mu.Unlock()
}

func (t *thumbCache) bitmap(path string, size int) *ui.Bitmap {
	if path == "" {
		return nil
	}
	if size < 32 {
		size = 32
	}
	if size > 768 {
		size = 768
	}
	key := thumbKey{Path: path, Size: size}
	if bmp, hit := t.lookup(key); hit {
		return bmp
	}
	if t.enqueueAsync(key) {
		return nil
	}
	return t.warmBitmap(path, size)
}

func (t *thumbCache) warmBitmap(path string, size int) *ui.Bitmap {
	if path == "" {
		return nil
	}
	if size < 32 {
		size = 32
	}
	if size > 768 {
		size = 768
	}
	key := thumbKey{Path: path, Size: size}
	if bmp, hit := t.lookup(key); hit {
		return bmp
	}
	raw, err := assets.ReadFile(path)
	if err != nil {
		t.markFailed(key)
		return nil
	}
	bitmap, err := ui.DecodeBitmapScaled(raw, size)
	if err != nil {
		t.markFailed(key)
		return nil
	}
	return t.store(key, bitmap, size)
}

// fullBitmap 按原图尺寸解码大图（不经过 768px 缩放上限），
// 仅在独立小槽位中保留最近使用的数张，避免挤占共享缩略图缓存。
func (t *thumbCache) fullBitmap(path string) *ui.Bitmap {
	if path == "" {
		return nil
	}
	t.fullMu.Lock()
	for i, entry := range t.fullEntries {
		if entry.path == path {
			if i > 0 {
				copy(t.fullEntries[1:i+1], t.fullEntries[:i])
				t.fullEntries[0] = entry
			}
			t.fullMu.Unlock()
			return entry.bitmap
		}
	}
	if t.fullFailed[path] {
		t.fullMu.Unlock()
		return nil
	}
	t.fullMu.Unlock()

	raw, err := assets.ReadFile(path)
	if err != nil {
		t.fullMu.Lock()
		t.fullFailed[path] = true
		t.fullMu.Unlock()
		return nil
	}
	bitmap, err := ui.DecodeBitmap(raw)
	if err != nil {
		t.fullMu.Lock()
		t.fullFailed[path] = true
		t.fullMu.Unlock()
		return nil
	}

	t.fullMu.Lock()
	defer t.fullMu.Unlock()
	for i, entry := range t.fullEntries {
		if entry.path == path {
			if i > 0 {
				copy(t.fullEntries[1:i+1], t.fullEntries[:i])
				t.fullEntries[0] = entry
			}
			return entry.bitmap
		}
	}
	limit := t.fullMax
	if limit < 1 {
		limit = 2
	}
	t.fullEntries = append([]fullBitmapEntry{{path: path, bitmap: bitmap}}, t.fullEntries...)
	if len(t.fullEntries) > limit {
		t.fullEntries = t.fullEntries[:limit]
	}
	return bitmap
}

// pixelBitmap keeps pixel art crisp: it decodes the sprite once and samples
// its nearest pixel for every destination pixel, instead of letting the
// scaler average the source grid into a blurry thumbnail.
func (t *thumbCache) pixelBitmap(path string, size int) *ui.Bitmap {
	if path == "" {
		return nil
	}
	if size < 32 {
		size = 32
	}
	if size > 768 {
		size = 768
	}
	key := thumbKey{Path: path, Size: size, Pixel: true}
	if bmp, hit := t.lookup(key); hit {
		return bmp
	}
	if t.enqueueAsync(key) {
		return nil
	}
	return t.warmPixelBitmap(path, size)
}

func clampThumbSize(size int) int {
	if size < 32 {
		return 32
	}
	if size > 768 {
		return 768
	}
	return size
}

// prefetchPixel 后台预解码多帧像素图进缓存，不触发整页 invalidate（适合自带 RepaintAfter 的动画帧）。
// 通过 inflight 与 failed 集合去重，避免 view() 连续重建时重复解码同一批帧。
func (t *thumbCache) prefetchPixel(paths []string, size int) {
	if len(paths) == 0 {
		return
	}
	size = clampThumbSize(size)
	var missing []thumbKey
	t.mu.Lock()
	for _, p := range paths {
		if p == "" {
			continue
		}
		key := thumbKey{Path: p, Size: size, Pixel: true}
		if _, ok := t.entries[key]; ok || t.failed[key] || t.inflight[key] {
			continue
		}
		t.inflight[key] = true
		missing = append(missing, key)
	}
	t.mu.Unlock()
	if len(missing) == 0 {
		return
	}
	go func() {
		for _, key := range missing {
			t.warmPixelBitmap(key.Path, key.Size)
			t.mu.Lock()
			delete(t.inflight, key)
			t.mu.Unlock()
		}
	}()
}

func (t *thumbCache) warmPixelBitmap(path string, size int) *ui.Bitmap {
	if path == "" {
		return nil
	}
	if size < 32 {
		size = 32
	}
	if size > 768 {
		size = 768
	}
	key := thumbKey{Path: path, Size: size, Pixel: true}
	if bmp, hit := t.lookup(key); hit {
		return bmp
	}
	raw, err := assets.ReadFile(path)
	if err != nil {
		t.markFailed(key)
		return nil
	}
	src, _, err := image.Decode(bytes.NewReader(raw))
	if err != nil {
		t.markFailed(key)
		return nil
	}
	b := src.Bounds()
	sw, sh := b.Dx(), b.Dy()
	dw, dh := size, size
	if sw >= sh {
		dh = size * sh / sw
	} else {
		dw = size * sw / sh
	}
	if dw < 1 {
		dw = 1
	}
	if dh < 1 {
		dh = 1
	}
	dst := image.NewNRGBA(image.Rect(0, 0, dw, dh))
	for y := 0; y < dh; y++ {
		sy := b.Min.Y + y*sh/dh
		for x := 0; x < dw; x++ {
			sx := b.Min.X + x*sw/dw
			dst.Set(x, y, src.At(sx, sy))
		}
	}
	return t.store(key, ui.NewBitmap(dst).Pixelated(), size)
}

// cardArtBitmap 预烘一张带投影像的立绘，对应 main 的
// filter: drop-shadow(0 8px 6px #2840353a)。画布比立绘多留 12px，
// 让 8px 偏移和模糊不被裁边；立绘本体的显示尺寸仍是 artSize。
func (t *thumbCache) cardArtBitmap(path string, artSize int, pixel bool) *ui.Bitmap {
	if path == "" {
		return nil
	}
	if artSize < 32 {
		artSize = 32
	}
	if artSize > 768 {
		artSize = 768
	}
	key := thumbKey{Path: path, Size: artSize, Pixel: pixel, Shadow: true}
	if bmp, hit := t.lookup(key); hit {
		return bmp
	}
	if t.enqueueAsync(key) {
		return nil
	}
	return t.warmCardArtBitmap(path, artSize, pixel)
}

func (t *thumbCache) warmCardArtBitmap(path string, artSize int, pixel bool) *ui.Bitmap {
	if path == "" {
		return nil
	}
	if artSize < 32 {
		artSize = 32
	}
	if artSize > 768 {
		artSize = 768
	}
	size := artSize + 24
	key := thumbKey{Path: path, Size: artSize, Pixel: pixel, Shadow: true}
	if bmp, hit := t.lookup(key); hit {
		return bmp
	}
	raw, err := assets.ReadFile(path)
	if err != nil {
		t.markFailed(key)
		return nil
	}
	src, _, err := image.Decode(bytes.NewReader(raw))
	if err != nil {
		t.markFailed(key)
		return nil
	}
	b := src.Bounds()
	scale := min(float64(artSize)/float64(b.Dx()), float64(artSize)/float64(b.Dy()))
	dw := max(1, int(float64(b.Dx())*scale+0.5))
	dh := max(1, int(float64(b.Dy())*scale+0.5))
	ox, oy := (size-dw)/2, (size-dh)/2

	// 像素画按最近邻缩放，保持 main 的硬边，不用平滑插值。
	// 只取 alpha 做三次盒糊，等价于 CSS 的 6px 高斯模糊。
	alpha := make([]float32, size*size)
	const offsetY = 8
	for y := 0; y < dh; y++ {
		dy := oy + offsetY + y
		if dy < 0 || dy >= size {
			continue
		}
		sy := b.Min.Y + y*b.Dy()/dh
		for x := 0; x < dw; x++ {
			dx := ox + x
			if dx < 0 || dx >= size {
				continue
			}
			sx := b.Min.X + x*b.Dx()/dw
			_, _, _, a := src.At(sx, sy).RGBA()
			if a > 0 {
				alpha[dy*size+dx] = float32(a) / 65535
			}
		}
	}
	tmp := make([]float32, len(alpha))
	for i := 0; i < 3; i++ {
		boxBlur(alpha, tmp, size, 3)
		boxBlur(tmp, alpha, size, 3)
	}

	dst := image.NewNRGBA(image.Rect(0, 0, size, size))
	for y := 0; y < size; y++ {
		for x := 0; x < size; x++ {
			a := alpha[y*size+x] * 58 / 255
			if a <= 0 {
				continue
			}
			dst.SetNRGBA(x, y, color.NRGBA{R: 40, G: 64, B: 53, A: uint8(a*255 + 0.5)})
		}
	}
	// 投影在下，立绘在上，合成一张图，卡片只显示一个图层。
	drawPixelOver(dst, image.Rect(ox, oy, ox+dw, oy+dh), src, b)
	bitmap := ui.NewBitmap(dst)
	if pixel {
		bitmap = bitmap.Pixelated()
	}
	return t.store(key, bitmap, size)
}

// drawPixelOver 把 src 最近邻缩放到 dr，并按 alpha 叠到 dst 上。
func drawPixelOver(dst *image.NRGBA, dr image.Rectangle, src image.Image, sr image.Rectangle) {
	for y := 0; y < dr.Dy(); y++ {
		sy := sr.Min.Y + y*sr.Dy()/dr.Dy()
		for x := 0; x < dr.Dx(); x++ {
			sx := sr.Min.X + x*sr.Dx()/dr.Dx()
			c := color.NRGBAModel.Convert(src.At(sx, sy)).(color.NRGBA)
			if c.A == 0 {
				continue
			}
			dx, dy := dr.Min.X+x, dr.Min.Y+y
			if dx < dst.Rect.Min.X || dx >= dst.Rect.Max.X || dy < dst.Rect.Min.Y || dy >= dst.Rect.Max.Y {
				continue
			}
			di := dst.PixOffset(dx, dy)
			if c.A == 255 || dst.Pix[di+3] == 0 {
				dst.Pix[di] = c.R
				dst.Pix[di+1] = c.G
				dst.Pix[di+2] = c.B
				dst.Pix[di+3] = c.A
				continue
			}
			sa, da := uint32(c.A), uint32(dst.Pix[di+3])
			outA := sa*255 + da*(255-sa)
			dst.Pix[di] = uint8((uint32(c.R)*sa*255 + uint32(dst.Pix[di])*da*(255-sa)) / outA)
			dst.Pix[di+1] = uint8((uint32(c.G)*sa*255 + uint32(dst.Pix[di+1])*da*(255-sa)) / outA)
			dst.Pix[di+2] = uint8((uint32(c.B)*sa*255 + uint32(dst.Pix[di+2])*da*(255-sa)) / outA)
			dst.Pix[di+3] = uint8((outA + 127) / 255)
		}
	}
}

func boxBlur(src, dst []float32, size, radius int) {
	window := float32(radius*2 + 1)
	for y := 0; y < size; y++ {
		row := y * size
		var sum float32
		for x := 0; x <= radius; x++ {
			sum += src[row+x]
		}
		for x := 0; x < size; x++ {
			dst[row+x] = sum / window
			if add := x + radius + 1; add < size {
				sum += src[row+add]
			}
			if sub := x - radius; sub >= 0 {
				sum -= src[row+sub]
			}
		}
	}
	for x := 0; x < size; x++ {
		var sum float32
		for y := 0; y <= radius; y++ {
			sum += dst[y*size+x]
		}
		for y := 0; y < size; y++ {
			alpha := sum / window
			if add := y + radius + 1; add < size {
				sum += dst[add*size+x]
			}
			if sub := y - radius; sub >= 0 {
				sum -= dst[sub*size+x]
			}
			src[y*size+x] = alpha
		}
	}
}

func (t *thumbCache) store(key thumbKey, bitmap *ui.Bitmap, size int) *ui.Bitmap {
	t.mu.Lock()
	defer t.mu.Unlock()
	if existing, ok := t.entries[key]; ok {
		t.lru.MoveToFront(existing.element)
		return existing.bitmap
	}
	bytes := int64(size) * int64(size) * 4
	entry := &thumbEntry{key: key, bitmap: bitmap, bytes: bytes}
	entry.element = t.lru.PushFront(key)
	t.entries[key] = entry
	t.used += bytes
	t.evict()
	return bitmap
}

func (t *thumbCache) evict() {
	for t.used > t.maxBytes && t.lru.Len() > 1 {
		back := t.lru.Back()
		key := back.Value.(thumbKey)
		entry := t.entries[key]
		if entry == nil {
			t.lru.Remove(back)
			continue
		}
		delete(t.entries, key)
		t.lru.Remove(back)
		t.used -= entry.bytes
	}
}
