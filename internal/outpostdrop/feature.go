package outpostdrop

import "github.com/sspross/customcode-go/internal/outpost"

func init() {
	outpost.RegisterFeature(func(client *outpost.Client, machine outpost.Machine) {
		New(Options{HomeDirectory: machine.HomeDirectory, Logger: machine.Logger}).Register(client)
	})
}
