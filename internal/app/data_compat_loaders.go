package app

import (
	"os"
	"strings"

	"kogyokubox/internal/data"
)

const flisCaptureMapID = data.FlisCaptureMapID

func loadNativeInventory(path string) (*nativeInventory, error) {
	return data.LoadNativeInventory(path)
}

func parseNativeInventoryRaw(raw []byte) (*nativeInventory, error) {
	return data.ParseNativeInventoryRaw(raw)
}

func loadNativeCrafting() (*nativeCrafting, error) {
	return data.LoadNativeCrafting()
}

func loadNativeForging() (*nativeForging, error) {
	return data.LoadNativeForging()
}

func loadNativeCatalog() (*nativeCatalog, error) {
	return data.LoadNativeCatalog()
}

func loadNativePets(path string) (*nativePetExport, error) {
	out, err := data.LoadNativePets(path)
	if err != nil {
		return nil, err
	}
	p := strings.TrimSpace(strings.Trim(path, `"`))
	if info, statErr := os.Stat(p); statErr == nil {
		raw, readErr := os.ReadFile(p)
		if readErr == nil {
			savePetCacheAsync(p, info.ModTime().UnixMilli(), info.Size(), raw)
		}
	}
	return out, nil
}

func parseNativePetsRaw(raw []byte) (*nativePetExport, error) {
	return data.ParseNativePetsRaw(raw)
}

// loadNativePetsWithCache 在源文件不可用时回退上次缓存的奇波快照，对齐 main 的 LoadCache 兜底。
func loadNativePetsWithCache(path string) (*nativePetExport, error) {
	out, err := loadNativePets(path)
	if err == nil {
		return out, nil
	}
	if cached, cacheErr := (PetLibrary{}).LoadCache(); cacheErr == nil && len(cached.Data) > 0 {
		if parsed, parseErr := data.ParseNativePetsRaw(cached.Data); parseErr == nil {
			return parsed, nil
		}
	}
	return nil, err
}

func loadNativeHomestead() (*nativeHomestead, error) {
	return data.LoadNativeHomestead()
}

func loadNativeRecommendations() (*nativeRecommendations, error) {
	return data.LoadNativeRecommendations()
}

func loadNativeEvolutions() (*nativeEvolutions, error) {
	return data.LoadNativeEvolutions()
}

func loadNativeCapturePoints() (map[string]nativeCaptureGroups, error) {
	return data.LoadNativeCapturePoints()
}

func loadNativeMapLandmarks() (map[string]nativeMapLandmarkSet, error) {
	return data.LoadNativeMapLandmarks()
}

func loadNativeFlisData() (*nativeFlisData, error) {
	return data.LoadNativeFlisData()
}

func mergeFlisCaptureGroups(base, extra nativeCaptureGroups, flisMapID string) nativeCaptureGroups {
	return data.MergeFlisCaptureGroups(base, extra, flisMapID)
}

func mergeFlisLandmarks(wikiLandmarks, gameLandmarks []nativeMapLandmark) []nativeMapLandmark {
	return data.MergeFlisLandmarks(wikiLandmarks, gameLandmarks)
}

func loadNativeHomesteadGuides() (*nativeHomesteadGuides, error) {
	return data.LoadNativeHomesteadGuides()
}

func loadNativeOutputRates() (*nativeOutputRates, error) {
	return data.LoadNativeOutputRates()
}
