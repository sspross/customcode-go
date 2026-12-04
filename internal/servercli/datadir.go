package servercli

import (
	"errors"

	"github.com/sspross/customcode-go/internal/setting"
)

var dataDirSetting = setting.Setting{
	Flag:     "data-dir",
	EnvVar:   "CUSTOMCODE_DATA_DIR",
	Required: true,
	Help:     "directory that holds the database and every other file the server writes",
}

var errNoDataDir = errors.New("no data directory given: pass --" + dataDirSetting.Flag + " or set " + dataDirSetting.EnvVar)
