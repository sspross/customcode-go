package outposttunnel

import "github.com/sspross/customcode-go/internal/outpost"

func init() {
	outpost.RegisterFeature(func(client *outpost.Client, machine outpost.Machine) {
		tunnel := New(Options{HomeDirectory: machine.HomeDirectory, LoginPath: machine.LoginPath, Logger: machine.Logger})
		tunnel.Register(client)
		client.OnStop(tunnel.Close)
	})
}
