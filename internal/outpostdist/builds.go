package outpostdist

import (
	"crypto/sha256"
	"encoding/hex"
	"sync"
)

type Build struct {
	OS      string
	Arch    string
	Content []byte
	SHA256  string
}

type platform struct {
	os   string
	arch string
}

var platforms = []platform{
	{os: "linux", arch: "amd64"},
	{os: "linux", arch: "arm64"},
	{os: "darwin", arch: "amd64"},
	{os: "darwin", arch: "arm64"},
}

func (p platform) name() string {
	return p.os + "-" + p.arch
}

var readBuilds = sync.OnceValue(func() []Build {
	builds := make([]Build, 0, len(platforms))
	for _, platform := range platforms {
		content, err := embedded.ReadFile(embeddedDirectory + "/outpost-" + platform.name())
		if err != nil {
			panic(err)
		}
		sum := sha256.Sum256(content)
		builds = append(builds, Build{OS: platform.os, Arch: platform.arch, Content: content, SHA256: hex.EncodeToString(sum[:])})
	}
	return builds
})

func Builds() []Build {
	return readBuilds()
}

func ForPlatform(operatingSystem, architecture string) (Build, bool) {
	for _, build := range readBuilds() {
		if build.OS == operatingSystem && build.Arch == architecture {
			return build, true
		}
	}
	return Build{}, false
}
