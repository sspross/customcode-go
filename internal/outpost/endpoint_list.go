package outpost

import (
	"slices"

	"github.com/sspross/customcode-go/internal/outbound"
)

func newDialing(bases []string) (dialing, error) {
	gate, err := outbound.NewGate(outbound.Outpost, bases...)
	if err != nil {
		return dialing{}, err
	}
	httpClient := gate.HTTPClient()
	endpoints := make([]endpoint, 0, len(bases))
	for _, base := range bases {
		url, err := socketURL(base)
		if err != nil {
			return dialing{}, err
		}
		endpoints = append(endpoints, endpoint{base: base, socketURL: url, httpClient: httpClient})
	}
	return dialing{bases: slices.Clone(bases), endpoints: endpoints}, nil
}

func (client *Client) adoptEndpointList(received []string) {
	if len(received) == 0 || slices.Equal(received, client.dialing.bases) {
		return
	}
	dialingTheReceivedList, err := newDialing(received)
	if err != nil {
		client.logger.Warn("the server sent an endpoint list that cannot be dialed; keeping the current one", "error", err.Error())
		return
	}
	if client.configPath != "" {
		updated := Config{Endpoints: dialingTheReceivedList.bases, Credential: client.credential}
		if err := WriteConfig(client.configPath, updated); err != nil {
			client.logger.Error("the new endpoint list could not be saved; keeping the current one", "error", err.Error())
			return
		}
	}
	client.dialing = dialingTheReceivedList
	client.logger.Info("endpoint list changed; dialing it from the next connect", "endpoints", dialingTheReceivedList.bases)
}
