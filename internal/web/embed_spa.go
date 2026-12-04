//go:build spa

package web

import (
	"embed"
	"io/fs"
)

//go:embed all:dist
var embeddedDist embed.FS

func embeddedBuild() (fs.FS, bool, error) {
	build, err := fs.Sub(embeddedDist, "dist")
	return build, true, err
}
