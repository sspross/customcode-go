//go:build !spa

package web

import "io/fs"

func embeddedBuild() (fs.FS, bool, error) {
	return nil, false, nil
}
