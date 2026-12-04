package servercli

import (
	"github.com/sspross/customcode-go/internal/filedrop"
	"github.com/sspross/customcode-go/internal/setting"
)

var dropDirSetting = setting.Setting{
	Flag:    "drop-dir",
	EnvVar:  "CUSTOMCODE_DROP_DIR",
	Default: filedrop.DefaultRemoteDirectory,
	Help:    "directory on a Machine that files dropped onto a Terminal are written to; ~ is that Machine's home directory",
}
