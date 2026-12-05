package repostatus

import "github.com/sspross/customcode-go/internal/outpost"

func init() {
	outpost.RegisterFeature(func(client *outpost.Client, machine outpost.Machine) {
		New(Options{HomeDirectory: machine.HomeDirectory, LoginPath: machine.LoginPath, Logger: machine.Logger}).Register(client)
	})
}
