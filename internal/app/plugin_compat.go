package app

import (
	"net/http"
	"time"

	"kogyokubox/internal/plugin"
)

type PetLibrary = plugin.PetLibrary
type PetSnapshot = plugin.PetSnapshot
type PetSourceStat = plugin.PetSourceStat
type DataSourceService = plugin.DataSourceService
type DataSourceStatus = plugin.DataSourceStatus

type petPluginManifest = plugin.PetPluginManifest
type petPluginRelease = plugin.PetPluginRelease
type petPluginSnapshot = plugin.PetPluginSnapshot
type petPluginOutput = plugin.PetPluginOutput

const petPluginReleaseURL = plugin.PetPluginReleaseURL
const petPluginEntry = plugin.PetPluginEntry

var errPetPluginWaitingRuntime = plugin.ErrPetPluginWaitingRuntime

func readPetConfig() (string, error) {
	return plugin.ReadPetConfig()
}

func writePetConfig(path string) error {
	return plugin.WritePetConfig(path)
}

func savePetCacheAsync(path string, modified, size int64, raw []byte) {
	plugin.SavePetCacheAsync(path, modified, size, raw)
}

func probeDataSource(apply bool) (DataSourceStatus, error) {
	return plugin.ProbeDataSource(apply)
}

func petPluginPackageDir(root, digest string) (string, error) {
	return plugin.PetPluginPackageDir(root, digest)
}

func petPluginLegacyDir(root, digest string) (string, error) {
	return plugin.PetPluginLegacyDir(root, digest)
}

func installedPetPlugin(root, digest string) (petPluginManifest, string, error) {
	return plugin.InstalledPetPlugin(root, digest)
}

func checkPetPluginUpdate(client *http.Client, releaseURL, currentVersion string) (bool, petPluginRelease, error) {
	return plugin.CheckPetPluginUpdate(client, releaseURL, currentVersion)
}

func downloadPetPlugin(client *http.Client, releaseURL, root string) (string, error) {
	return plugin.DownloadPetPlugin(client, releaseURL, root)
}

func installPetPluginZip(raw []byte, dest string) error {
	return plugin.InstallPetPluginZip(raw, dest)
}

func installPetPluginLocalZip(zipPath, root string) (string, error) {
	return plugin.InstallPetPluginLocalZip(zipPath, root)
}

func installPetPluginLocalAuto(zipPath, root, currentDigest string) (bool, string, error) {
	return plugin.InstallPetPluginLocalAuto(zipPath, root, currentDigest)
}

const petPluginExternalMarker = plugin.PetPluginExternalMarker

func mergePetPluginTree(stage, dest string) error {
	return plugin.MergePetPluginTree(stage, dest)
}

func readPetPluginSnapshot(entry string) (*petPluginSnapshot, error) {
	return plugin.ReadPetPluginSnapshot(entry)
}

func readPetPluginSnapshotWithScope(entry, scope string) (*petPluginSnapshot, error) {
	return plugin.ReadPetPluginSnapshotWithScope(entry, scope)
}

func writePetPluginCache(snapshot *petPluginSnapshot, savedAt time.Time) error {
	return plugin.WritePetPluginCache(snapshot, savedAt)
}

func readPetPluginCache() (*petPluginSnapshot, time.Time, bool) {
	return plugin.ReadPetPluginCache()
}

func mergePartialInventory(base, partial *nativeInventory) map[string]any {
	return plugin.MergePartialInventory(base, partial)
}

type cloudSyncConfig = plugin.CloudSyncConfig
type cloudSyncResult = plugin.CloudSyncResult
type cloudSyncCredentials = plugin.CloudSyncCredentials

const cloudSyncMinPassphrase = plugin.CloudSyncMinPassphrase

func uploadPetPluginCache(client *http.Client, cfg cloudSyncConfig, lastHash string) (cloudSyncResult, error) {
	return plugin.UploadPetPluginCache(client, cfg, lastHash)
}

func deriveCloudSyncCredentials(uid, passphrase string) (cloudSyncCredentials, error) {
	return plugin.DeriveCloudSyncCredentials(uid, passphrase)
}

func generateCloudSyncPassphrase() (string, error) {
	return plugin.GenerateCloudSyncPassphrase()
}

func readCachedPlayerUID() string {
	return plugin.ReadCachedPlayerUID()
}
