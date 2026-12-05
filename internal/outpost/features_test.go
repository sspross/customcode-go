package outpost_test

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/sspross/customcode-go/internal/outpost"
)

type startedFeature struct {
	client  *outpost.Client
	machine outpost.Machine
}

var startedByTheRegisteredFeature []startedFeature

func init() {
	outpost.RegisterFeature(func(client *outpost.Client, machine outpost.Machine) {
		startedByTheRegisteredFeature = append(startedByTheRegisteredFeature, startedFeature{client: client, machine: machine})
	})
}

func clientOfNoServer(t *testing.T) *outpost.Client {
	t.Helper()
	client, err := outpost.New(outpost.Config{Endpoints: []string{"https://customcode.example.com"}, Credential: "secret"}, outpost.Options{})
	if err != nil {
		t.Fatal(err)
	}
	return client
}

func TestARegisteredFeatureIsStartedWithTheClientAndTheMachine(t *testing.T) {
	startedByTheRegisteredFeature = nil
	client := clientOfNoServer(t)

	client.StartFeatures(outpost.Machine{HomeDirectory: "/home/dev"})

	if len(startedByTheRegisteredFeature) != 1 {
		t.Fatalf("the registered feature was started %d times; want once", len(startedByTheRegisteredFeature))
	}
	started := startedByTheRegisteredFeature[0]
	if started.client != client || started.machine.HomeDirectory != "/home/dev" {
		t.Fatalf("started with %+v; want this client and the Machine it was handed", started)
	}
}

func TestWhatAFeatureWantsStoppedIsStoppedWhenTheRunEndsLastRegisteredFirst(t *testing.T) {
	client := clientOfNoServer(t)
	var stopped []string
	client.OnStop(func() { stopped = append(stopped, "terminals") })
	client.OnStop(func() { stopped = append(stopped, "tunnel") })
	alreadyStopped, stop := context.WithCancel(context.Background())
	stop()

	err := client.Run(alreadyStopped)

	if !errors.Is(err, context.Canceled) {
		t.Fatalf("Run returned %v; want the cancellation", err)
	}
	if want := []string{"tunnel", "terminals"}; !slices.Equal(stopped, want) {
		t.Fatalf("stopped %q; want %q", stopped, want)
	}
}
