package app

import (
	"os"
	"strings"
	"sync"

	"github.com/egoist/mygo/ui"
)

// wallpaperThumbCache 为壁纸卡片提供有界并发的本地缩略图异步解码与内存缓存。
type wallpaperThumbCache struct {
	mu      sync.Mutex
	cache   map[string]*ui.Bitmap
	failed  map[string]bool
	loading map[string]bool
	sem     chan struct{}
	onReady func()
}

func newWallpaperThumbCache() *wallpaperThumbCache {
	return &wallpaperThumbCache{
		cache:   make(map[string]*ui.Bitmap),
		failed:  make(map[string]bool),
		loading: make(map[string]bool),
		sem:     make(chan struct{}, 4),
	}
}

func (c *wallpaperThumbCache) setOnReady(fn func()) {
	if c == nil {
		return
	}
	c.mu.Lock()
	c.onReady = fn
	c.mu.Unlock()
}

func (c *wallpaperThumbCache) clear() {
	if c == nil {
		return
	}
	c.mu.Lock()
	c.cache = make(map[string]*ui.Bitmap)
	c.failed = make(map[string]bool)
	c.loading = make(map[string]bool)
	c.mu.Unlock()
}

// get 返回指定本地图片的缩略图位图；若尚未解码则异步启动解码并在完成后触发刷新回调。
func (c *wallpaperThumbCache) get(path string, targetPx int) (*ui.Bitmap, bool) {
	path = strings.TrimSpace(path)
	if c == nil || path == "" {
		return nil, false
	}
	if targetPx <= 0 {
		targetPx = 360
	}

	c.mu.Lock()
	if bmp, ok := c.cache[path]; ok {
		c.mu.Unlock()
		return bmp, true
	}
	if c.failed[path] || c.loading[path] {
		c.mu.Unlock()
		return nil, false
	}
	c.loading[path] = true
	onReady := c.onReady
	c.mu.Unlock()

	go func() {
		c.sem <- struct{}{}
		defer func() { <-c.sem }()

		raw, err := os.ReadFile(path)
		if err != nil || len(raw) == 0 {
			c.mu.Lock()
			delete(c.loading, path)
			c.failed[path] = true
			c.mu.Unlock()
			return
		}

		bmp, err := ui.DecodeBitmapScaled(raw, targetPx)
		c.mu.Lock()
		delete(c.loading, path)
		if err != nil || bmp == nil {
			c.failed[path] = true
			c.mu.Unlock()
			return
		}
		c.cache[path] = bmp
		cb := c.onReady
		if cb == nil {
			cb = onReady
		}
		c.mu.Unlock()

		if cb != nil {
			cb()
		}
	}()

	return nil, false
}
