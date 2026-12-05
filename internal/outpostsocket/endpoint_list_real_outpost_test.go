package outpostsocket_test

import (
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"reflect"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sspross/customcode-go/internal/apitest"
	"github.com/sspross/customcode-go/internal/fakeoutpost"
	"github.com/sspross/customcode-go/internal/httpserver"
	"github.com/sspross/customcode-go/internal/outpost"
	"github.com/sspross/customcode-go/internal/outposthub"
)

const quickRedial = 10 * time.Millisecond

type swappableListener struct {
	*httptest.Server
	serving atomic.Pointer[http.Handler]

	socketsLock sync.Mutex
	sockets     []net.Conn
}

func listenSwappable(t *testing.T) *swappableListener {
	t.Helper()
	listener := &swappableListener{}
	listener.Server = httptest.NewUnstartedServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		(*listener.serving.Load()).ServeHTTP(writer, request)
	}))
	listener.Config.ConnState = func(connection net.Conn, state http.ConnState) {
		if state == http.StateHijacked {
			listener.socketsLock.Lock()
			defer listener.socketsLock.Unlock()
			listener.sockets = append(listener.sockets, connection)
		}
	}
	listener.Start()
	t.Cleanup(listener.Close)
	return listener
}

func (listener *swappableListener) dropSockets() {
	listener.socketsLock.Lock()
	defer listener.socketsLock.Unlock()
	for _, socket := range listener.sockets {
		_ = socket.Close()
	}
	listener.sockets = nil
}

func (listener *swappableListener) serve(handler http.Handler) {
	listener.serving.Store(&handler)
}

func redialingQuickly(ctx context.Context, _ time.Duration) error {
	select {
	case <-time.After(quickRedial):
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func TestTheRealOutpostSavesTheNewListWhenItReconnectsAfterAURLChange(t *testing.T) {
	oldName, newName := listenSwappable(t), listenSwappable(t)
	hub := outposthub.NewWithTiming(outposthub.Timing{})
	server := apitest.NewServerWithHub(t, oldName.URL, hub)
	oldName.serve(server.Handler)
	before := stack{Stack: fakeoutpost.Stack{T: t, Server: server, Cookies: server.LogIn(t), Endpoint: oldName.URL}, hub: hub}
	machine := before.Enroll("laptop")
	configPath := filepath.Join(t.TempDir(), "outpost", "config.json")
	config := outpost.Config{Endpoints: []string{oldName.URL}, Credential: machine.Credential}
	if err := outpost.WriteConfig(configPath, config); err != nil {
		t.Fatal(err)
	}
	client, err := outpost.New(config, outpost.Options{Hostname: "laptop", ConfigPath: configPath, Sleep: redialingQuickly})
	if err != nil {
		t.Fatal(err)
	}
	before.run(realOutpost{client: client})
	before.WaitUntil("the Outpost connected through the old URL", func() bool { return before.listedMachine(machine.ID).Connected })

	after := before.restartedWith(httpserver.Dependencies{URL: newName.URL})
	oldName.serve(after.Server.Handler)
	newName.serve(after.Server.Handler)
	oldName.dropSockets()

	after.WaitUntil("the Outpost's config holds the new list", func() bool {
		saved, err := outpost.LoadConfig(configPath)
		return err == nil && reflect.DeepEqual(saved, outpost.Config{Endpoints: []string{newName.URL}, Credential: machine.Credential})
	})
	after.WaitUntil("the Outpost connected again", func() bool { return after.listedMachine(machine.ID).Connected })
	if after.reenrollNeeded(machine.ID) {
		t.Fatal("a Machine that reconnected after the URL change reads reenroll_needed")
	}
}
