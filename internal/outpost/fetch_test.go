package outpost_test

import (
	"context"
	"errors"
	"testing"

	"github.com/sspross/customcode-go/internal/outpost"
)

func TestAFetchBeforeAnyEndpointAnsweredFailsWithoutARequest(t *testing.T) {
	client := newClient(t, []string{refusedEndpoint(t)}, outpost.Options{})

	response, err := client.Fetch(context.Background(), "/outpost/drops/0f3c9a1b2d4e5f60718293a4b5c6d7e8")

	if response != nil {
		_ = response.Body.Close()
	}
	if !errors.Is(err, outpost.ErrNoActiveEndpoint) {
		t.Fatalf("error = %v; want ErrNoActiveEndpoint", err)
	}
}
