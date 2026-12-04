package workspace

import (
	"github.com/sspross/customcode-go/internal/api"
	"github.com/sspross/customcode-go/internal/outpostdist"
	"github.com/sspross/customcode-go/internal/version"
)

const (
	outpostCurrent  = "current"
	outpostOutdated = "outdated"
	outpostUnknown  = "unknown"
)

func outpostState(saidHello bool, outpostVersion, serverVersion string) string {
	switch {
	case !saidHello:
		return outpostUnknown
	case version.Same(outpostVersion, serverVersion):
		return outpostCurrent
	default:
		return outpostOutdated
	}
}

func completeOutpost(outpost *api.OutpostOut, saidHello bool) {
	outpost.State = outpostState(saidHello, outpost.Version, version.Version)
	if build, served := outpostdist.ForPlatform(outpost.Os, outpost.Arch); served {
		outpost.OfferedHash = build.SHA256
	}
}
