package outpost

import (
	"context"
	"log/slog"
	"slices"
)

type Machine struct {
	HomeDirectory string
	Logger        *slog.Logger
	LoginPath     func(ctx context.Context) string
	Stop          func()
}

type Feature func(client *Client, machine Machine)

var registeredFeatures []Feature

func RegisterFeature(feature Feature) {
	registeredFeatures = append(registeredFeatures, feature)
}

func (client *Client) StartFeatures(machine Machine) {
	for _, start := range registeredFeatures {
		start(client, machine)
	}
}

func (client *Client) OnStop(hook func()) {
	client.stopHooks = append(client.stopHooks, hook)
}

func (client *Client) stopFeatures() {
	for _, stop := range slices.Backward(client.stopHooks) {
		stop()
	}
}
