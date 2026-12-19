package app

import "sync"

// staticCoreBundle 缓存所有内嵌的只读静态业务表，进程生命周期内只解压解析一次，
// 避免手动刷新或单元测试重复解析多份 JSON。
type staticCoreBundle struct {
	crafting     *nativeCrafting
	craftingErr  error
	forging      *nativeForging
	forgingErr   error
	catalog      *nativeCatalog
	catalogErr   error
	homestead    *nativeHomestead
	homesteadErr error
	ratings      map[string]map[string]nativeRating
	teams        []nativeTeam
	evolutions   map[string][]nativeEvolutionStep
	guides       *nativeHomesteadGuides
	outputRates  *nativeOutputRates
}

type staticCaptureBundle struct {
	capturePoints map[string]nativeCaptureGroups
	mapLandmarks  map[string]nativeMapLandmarkSet
}

var (
	staticCoreOnce    sync.Once
	staticCoreCache   staticCoreBundle
	staticCaptureOnce sync.Once
	staticCaptureData staticCaptureBundle
)

func loadStaticCoreData() *staticCoreBundle {
	staticCoreOnce.Do(func() {
		var wg sync.WaitGroup
		wg.Add(8)
		go func() {
			defer wg.Done()
			staticCoreCache.crafting, staticCoreCache.craftingErr = loadNativeCrafting()
		}()
		go func() {
			defer wg.Done()
			staticCoreCache.forging, staticCoreCache.forgingErr = loadNativeForging()
		}()
		go func() {
			defer wg.Done()
			staticCoreCache.catalog, staticCoreCache.catalogErr = loadNativeCatalog()
		}()
		go func() {
			defer wg.Done()
			staticCoreCache.homestead, staticCoreCache.homesteadErr = loadNativeHomestead()
		}()
		go func() {
			defer wg.Done()
			if rec, err := loadNativeRecommendations(); err == nil {
				staticCoreCache.ratings = rec.Ratings
				staticCoreCache.teams = rec.Teams
			}
		}()
		go func() {
			defer wg.Done()
			if evo, err := loadNativeEvolutions(); err == nil {
				evos := map[string][]nativeEvolutionStep{}
				for _, chain := range evo.Chains {
					for _, step := range chain {
						evos[step.ID] = chain
					}
				}
				staticCoreCache.evolutions = evos
			}
		}()
		go func() {
			defer wg.Done()
			staticCoreCache.guides, _ = loadNativeHomesteadGuides()
		}()
		go func() {
			defer wg.Done()
			staticCoreCache.outputRates, _ = loadNativeOutputRates()
		}()
		wg.Wait()
		if len(staticCoreCache.evolutions) > 0 {
			setReleaseStarterFamilies(staticCoreCache.evolutions)
		}
	})
	return &staticCoreCache
}

// loadStaticCaptureData 懒加载并合并捕捉点位、地标与大体积的 bwiki-flis.json，
// 冷启动首屏无需等待其解压解析，可在开屏后台预热或首次打开图鉴捕捉点位时按需触发。
func loadStaticCaptureData() *staticCaptureBundle {
	staticCaptureOnce.Do(func() {
		var (
			points    map[string]nativeCaptureGroups
			landmarks map[string]nativeMapLandmarkSet
			flis      *nativeFlisData
			wg        sync.WaitGroup
		)
		wg.Add(3)
		go func() {
			defer wg.Done()
			if p, err := loadNativeCapturePoints(); err == nil {
				points = p
			}
		}()
		go func() {
			defer wg.Done()
			if l, err := loadNativeMapLandmarks(); err == nil {
				landmarks = l
			}
		}()
		go func() {
			defer wg.Done()
			if f, err := loadNativeFlisData(); err == nil {
				flis = f
			}
		}()
		wg.Wait()

		if flis != nil {
			if landmarks == nil {
				landmarks = map[string]nativeMapLandmarkSet{}
			}
			existing := landmarks[flisCaptureMapID]
			existing.Points = mergeFlisLandmarks(flis.Landmarks, existing.Points)
			landmarks[flisCaptureMapID] = existing
			if points == nil {
				points = map[string]nativeCaptureGroups{}
			}
			seen := map[string]bool{}
			for id := range points {
				seen[id] = true
			}
			for id := range flis.Captures {
				seen[id] = true
			}
			for id := range seen {
				points[id] = mergeFlisCaptureGroups(points[id], flis.Captures[id], flisCaptureMapID)
			}
		}
		staticCaptureData = staticCaptureBundle{
			capturePoints: points,
			mapLandmarks:  landmarks,
		}
	})
	return &staticCaptureData
}

func preloadStaticCaptureData() {
	go func() {
		_ = loadStaticCaptureData()
	}()
}

func (a *nativeApp) ensureCaptureData() {
	if a.capturePoints != nil && a.mapLandmarks != nil {
		return
	}
	bundle := loadStaticCaptureData()
	if a.capturePoints == nil {
		a.capturePoints = bundle.capturePoints
	}
	if a.mapLandmarks == nil {
		a.mapLandmarks = bundle.mapLandmarks
	}
}
