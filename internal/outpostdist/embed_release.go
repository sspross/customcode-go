//go:build embedoutposts

package outpostdist

import "embed"

const embeddedDirectory = "builds"

//go:embed builds/outpost-linux-amd64 builds/outpost-linux-arm64 builds/outpost-darwin-amd64 builds/outpost-darwin-arm64
var embedded embed.FS
