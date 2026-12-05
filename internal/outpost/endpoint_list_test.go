package outpost_test

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/sspross/customcode-go/internal/outpost"
	"github.com/sspross/customcode-go/internal/wire"
)

const readOnlyDirectoryMode = 0o500

type endpointListServer struct {
	*stubServer
	hellos chan struct{}
}

func startServerSendingEndpoints(t *testing.T, endpoints func() []string) endpointListServer {
	t.Helper()
	hellos := make(chan struct{})
	server := startRawStubServer(t, func(connection *stubConnection) {
		connection.send(wire.HelloOK{MachineID: 7, Name: "laptop", ServerVersion: "1.2.3", Endpoints: endpoints()})
		deliverWhileTheTestRuns(connection, hellos, struct{}{})
		connection.closeWith(1000, "")
	})
	return endpointListServer{stubServer: server, hellos: hellos}
}

func savedConfig(t *testing.T, endpoints ...string) (path string) {
	t.Helper()
	path = filepath.Join(t.TempDir(), "outpost", "config.json")
	if err := outpost.WriteConfig(path, outpost.Config{Endpoints: endpoints, Credential: testCredential}); err != nil {
		t.Fatal(err)
	}
	return path
}

func runClientOfConfig(t *testing.T, configPath string) {
	t.Helper()
	config, err := outpost.LoadConfig(configPath)
	if err != nil {
		t.Fatal(err)
	}
	client, err := outpost.New(config, outpost.Options{
		Hostname:   "laptop",
		ConfigPath: configPath,
		Sleep:      redialAtOnce,
	})
	if err != nil {
		t.Fatal(err)
	}
	runInBackground(t, client)
}

func fileAt(t *testing.T, path string) os.FileInfo {
	t.Helper()
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	return info
}

func TestAChangedEndpointListIsSavedAndDialedFromTheNextConnect(t *testing.T) {
	moved := startServerSendingEndpoints(t, func() []string { return nil })
	original := startServerSendingEndpoints(t, func() []string { return []string{moved.URL} })
	configPath := savedConfig(t, original.URL)

	runClientOfConfig(t, configPath)

	receive(t, original.hellos, "the hello at the original endpoint")
	receive(t, moved.hellos, "the next hello to go to the endpoint the server named")
	saved, err := outpost.LoadConfig(configPath)
	want := outpost.Config{Endpoints: []string{moved.URL}, Credential: testCredential}
	if err != nil || !reflect.DeepEqual(saved, want) {
		t.Fatalf("saved config = %+v, %v; want %+v", saved, err, want)
	}
}

func TestAnEndpointListThatGivesNoReasonToWriteLeavesTheConfigFileAlone(t *testing.T) {
	lists := map[string]func(ownURL string) []string{
		"the list the Outpost holds":    func(ownURL string) []string { return []string{ownURL} },
		"no list, from an older server": func(string) []string { return nil },
		"a list the Outpost cannot dial": func(string) []string {
			return []string{"ftp://customcode.example.com"}
		},
	}
	for name, list := range lists {
		t.Run(name, func(t *testing.T) {
			var ownURL string
			server := startServerSendingEndpoints(t, func() []string { return list(ownURL) })
			ownURL = server.URL
			configPath := savedConfig(t, server.URL)
			before := fileAt(t, configPath)

			runClientOfConfig(t, configPath)

			receive(t, server.hellos, "the first hello")
			receive(t, server.hellos, "the second hello at the same endpoint")
			if !os.SameFile(before, fileAt(t, configPath)) {
				t.Fatal("the config file was replaced")
			}
			if entries, err := os.ReadDir(filepath.Dir(configPath)); err != nil || len(entries) != 1 {
				t.Fatalf("config directory holds %v (%v); want the config file alone", entries, err)
			}
		})
	}
}

func TestAFailedWriteLeavesTheOldConfigIntactAndTheOldListDialed(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("a read-only directory does not stop the superuser from writing")
	}
	moved := startServerSendingEndpoints(t, func() []string { return nil })
	original := startServerSendingEndpoints(t, func() []string { return []string{moved.URL} })
	configPath := savedConfig(t, original.URL)
	before, err := os.ReadFile(configPath)
	if err != nil {
		t.Fatal(err)
	}
	directory := filepath.Dir(configPath)
	if err := os.Chmod(directory, readOnlyDirectoryMode); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(directory, 0o700) })

	runClientOfConfig(t, configPath)

	receive(t, original.hellos, "the first hello")
	receive(t, original.hellos, "the second hello at the endpoint of the config that stayed")
	after, err := os.ReadFile(configPath)
	if err != nil || string(after) != string(before) {
		t.Fatalf("config file = %q, %v; want the old content %q", after, err, before)
	}
	if _, err := outpost.LoadConfig(configPath); err != nil {
		t.Fatalf("the old config no longer loads: %v", err)
	}
	select {
	case <-moved.hellos:
		t.Fatal("the Outpost dialed a list it could not save")
	default:
	}
}

func TestAFetchStillReachesTheActiveEndpointAfterTheListNamedAnotherOne(t *testing.T) {
	served := make(chan struct{}, 1)
	server := startRawStubServer(t, func(connection *stubConnection) {
		connection.send(wire.HelloOK{MachineID: 7, Name: "laptop", ServerVersion: "1.2.3", Endpoints: []string{"https://moved.example"}})
		connection.sendText(`{"type":"ping","ts":1}`)
		connection.readText()
		served <- struct{}{}
		connection.waitUntilClosed()
	})
	client := newClient(t, []string{server.URL}, outpost.Options{})
	runInBackground(t, client)
	receive(t, served, "the connection to serve")

	response, err := client.Fetch(context.Background(), "/outpost/drops/0f3c9a1b2d4e5f60718293a4b5c6d7e8")

	if err != nil {
		t.Fatalf("fetch over the connection's own endpoint: %v", err)
	}
	_ = response.Body.Close()
}
