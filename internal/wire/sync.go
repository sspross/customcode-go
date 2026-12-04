package wire

import "strings"

const (
	configTarPathPrefix = "/outpost/config/"
	configTarSuffix     = ".tar"
)

const ConfigTarPattern = configTarPathPrefix + "{" + ConfigTarSegment + "}"

const ConfigTarSegment = "sync_tar"

type Sync struct {
	SyncID  string `json:"sync_id"`
	Harness string `json:"harness"`
	URL     string `json:"url"`
}

func (Sync) Type() string { return "sync" }

func ConfigTarPath(syncID string) string {
	return configTarPathPrefix + syncID + configTarSuffix
}

func SyncIDOfConfigTar(segment string) (syncID string, isConfigTar bool) {
	syncID, isConfigTar = strings.CutSuffix(segment, configTarSuffix)
	return syncID, isConfigTar && syncID != ""
}

func init() { register[Sync]() }
