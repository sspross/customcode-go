package outpostpath

import (
	"path/filepath"
	"strings"
)

const (
	DirectoryTilde = "~/.customcode/outpost"
	BinaryName     = "outpost"
	BinaryTilde    = DirectoryTilde + "/" + BinaryName
)

func Directory(homeDirectory string) string {
	return filepath.Join(homeDirectory, strings.TrimPrefix(DirectoryTilde, "~"))
}

func Binary(homeDirectory string) string {
	return filepath.Join(Directory(homeDirectory), BinaryName)
}

const (
	ReporterSubcommand  = "statusline"
	ReporterHarnessFlag = "harness"
	SelfTestSubcommand  = "self-test"
)

func ReporterCommand(harnessKey string) string {
	return BinaryTilde + " " + ReporterSubcommand + " --" + ReporterHarnessFlag + " " + harnessKey
}

const (
	AsideSuffix      = ".pre-customcode"
	ManifestFilename = ".customcode-manifest.json"
)

func FromTilde(homeDirectory, tildePath string) string {
	return filepath.Join(homeDirectory, filepath.FromSlash(strings.TrimPrefix(tildePath, "~")))
}

const (
	UninstallSubcommand = "uninstall"
	UninstallCommand    = BinaryTilde + " " + UninstallSubcommand
)
