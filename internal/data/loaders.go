package data

const FlisCaptureMapID = flisCaptureMapID

func LoadNativeInventory(path string) (*NativeInventory, error) {
	return loadNativeInventory(path)
}

func ParseNativeInventoryRaw(raw []byte) (*NativeInventory, error) {
	return parseNativeInventoryRaw(raw)
}

func LoadNativeCrafting() (*NativeCrafting, error) {
	return loadNativeCrafting()
}

func LoadNativeForging() (*NativeForging, error) {
	return loadNativeForging()
}

func LoadNativeCatalog() (*NativeCatalog, error) {
	return loadNativeCatalog()
}

func LoadNativePets(path string) (*NativePetExport, error) {
	return loadNativePets(path)
}

func ParseNativePetsRaw(raw []byte) (*NativePetExport, error) {
	return parseNativePetsRaw(raw)
}

func LoadNativeHomestead() (*NativeHomestead, error) {
	return loadNativeHomestead()
}

func LoadNativeRecommendations() (*NativeRecommendations, error) {
	return loadNativeRecommendations()
}

func LoadNativeEvolutions() (*NativeEvolutions, error) {
	return loadNativeEvolutions()
}

func LoadNativeCapturePoints() (map[string]NativeCaptureGroups, error) {
	return loadNativeCapturePoints()
}

func LoadNativeMapLandmarks() (map[string]NativeMapLandmarkSet, error) {
	return loadNativeMapLandmarks()
}

func LoadNativeFlisData() (*NativeFlisData, error) {
	return loadNativeFlisData()
}

func MergeFlisCaptureGroups(base, extra NativeCaptureGroups, flisMapID string) NativeCaptureGroups {
	return mergeFlisCaptureGroups(base, extra, flisMapID)
}

func MergeFlisLandmarks(wikiLandmarks, gameLandmarks []NativeMapLandmark) []NativeMapLandmark {
	return mergeFlisLandmarks(wikiLandmarks, gameLandmarks)
}

func LoadNativeHomesteadGuides() (*NativeHomesteadGuides, error) {
	return loadNativeHomesteadGuides()
}

func LoadNativeOutputRates() (*NativeOutputRates, error) {
	return loadNativeOutputRates()
}
