package osupdates

import "github.com/sspross/customcode-go/internal/outpost"

func init() {
	outpost.RegisterFeature(func(client *outpost.Client, machine outpost.Machine) {
		NewReporter(ReporterOptions{Machine: ThisMachine(), Logger: machine.Logger}).Register(client)
	})
}
