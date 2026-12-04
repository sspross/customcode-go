package servercli

import (
	"flag"

	"github.com/sspross/customcode-go/internal/filedrop"
)

const (
	dropDirFlagName            = "drop-dir"
	dropDirEnvironmentVariable = "CUSTOMCODE_DROP_DIR"
)

func addDropDirFlag(flags *flag.FlagSet) *string {
	return flags.String(dropDirFlagName, environmentOr(dropDirEnvironmentVariable, filedrop.DefaultRemoteDirectory),
		"directory on a Machine that files dropped onto a Terminal are written to; ~ is that Machine's home directory ("+dropDirEnvironmentVariable+")")
}
