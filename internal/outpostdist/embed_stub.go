//go:build !embedoutposts

package outpostdist

import "embed"

const embeddedDirectory = "stub"

//go:embed stub/outpost-linux-amd64 stub/outpost-linux-arm64 stub/outpost-darwin-amd64 stub/outpost-darwin-arm64
var embedded embed.FS
