package servercli

import (
	"errors"
	"flag"
	"os"
)

const (
	dataDirFlagName            = "data-dir"
	dataDirEnvironmentVariable = "CUSTOMCODE_DATA_DIR"
)

var errNoDataDir = errors.New("no data directory given: pass --" + dataDirFlagName + " or set " + dataDirEnvironmentVariable)

func addDataDirFlag(flags *flag.FlagSet) *string {
	return flags.String(dataDirFlagName, os.Getenv(dataDirEnvironmentVariable),
		"directory that holds the database and every other file the server writes ("+dataDirEnvironmentVariable+")")
}
