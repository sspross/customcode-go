package upgradefreeze_test

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"github.com/sspross/customcode-go/internal/api"
	"github.com/sspross/customcode-go/internal/apitest"
	"github.com/sspross/customcode-go/internal/fakeoutpost"
	"github.com/sspross/customcode-go/internal/outpost"
	"github.com/sspross/customcode-go/internal/outpostdist"
	"github.com/sspross/customcode-go/internal/outpostpath"
	"github.com/sspross/customcode-go/internal/upgradefreeze"
	"github.com/sspross/customcode-go/internal/version"
)

const (
	fixtureOutpostEnvVar      = "CUSTOMCODE_FROZEN_OUTPOST"
	fixtureUpgradeWaitSeconds = 120
	machinesPath              = "/api/machines"
)

func TestAnOutpostBuiltFromTheFrozenReleaseInstallsTheBuildOfThisServer(t *testing.T) {
	fixturePath := os.Getenv(fixtureOutpostEnvVar)
	if fixturePath == "" {
		t.Skipf("%s names no Outpost built from an older release; make test.frozen-upgrade sets it", fixtureOutpostEnvVar)
	}
	offered, served := outpostdist.ForPlatform(runtime.GOOS, runtime.GOARCH)
	if !served || bytes.HasPrefix(offered.Content, []byte("#!")) {
		t.Fatalf("this test binary serves no real Outpost for %s/%s: run it through make test.frozen-upgrade", runtime.GOOS, runtime.GOARCH)
	}
	var handler atomic.Pointer[http.Handler]
	listener := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		(*handler.Load()).ServeHTTP(writer, request)
	}))
	t.Cleanup(listener.Close)
	server := apitest.NewServerAt(t, listener.URL)
	handler.Store(&server.Handler)
	cookies := server.LogIn(t)
	machine := fakeoutpost.Enroll(t, server, cookies, "laptop")

	homeDirectory := t.TempDir()
	binaryPath := outpostpath.Binary(homeDirectory)
	fixture, err := os.ReadFile(fixturePath)
	if err != nil {
		t.Fatal(err)
	}
	configPath := filepath.Join(filepath.Dir(binaryPath), "config.json")
	if err := outpost.WriteConfig(configPath, outpost.Config{Endpoints: []string{listener.URL}, Credential: machine.Credential}); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(binaryPath, fixture, 0o700); err != nil {
		t.Fatal(err)
	}
	log := &bytes.Buffer{}
	process := exec.Command(binaryPath, "run")
	process.Dir = homeDirectory
	process.Stderr = log
	process.Env = []string{"HOME=" + homeDirectory, "PATH=" + os.Getenv("PATH"), "SHELL=/bin/sh"}
	if err := process.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = process.Process.Signal(syscall.SIGTERM)
		_ = process.Wait()
		if t.Failed() {
			t.Logf("Outpost log:\n%s", log.String())
		}
	})

	var reported api.OutpostOut
	deadline := time.Now().Add(fixtureUpgradeWaitSeconds * time.Second)
	for reported.Hash != offered.SHA256 || reported.Version != version.Version {
		if time.Now().After(deadline) {
			upgradefreeze.Violated(t, "the Outpost of the frozen release still reports %+v; this server offers version %s with hash %s",
				reported, version.Version, offered.SHA256)
			return
		}
		time.Sleep(100 * time.Millisecond)
		var machines []api.MachineOut
		if err := json.Unmarshal([]byte(server.Get(machinesPath, cookies...).Body), &machines); err != nil {
			t.Fatal(err)
		}
		for _, listed := range machines {
			if listed.ID == machine.ID && listed.Connected {
				reported = listed.Outpost
			}
		}
	}
	if kept, err := os.ReadFile(binaryPath + ".previous"); err != nil || !bytes.Equal(kept, fixture) {
		upgradefreeze.Violated(t, "the Outpost of the frozen release is not kept as outpost.previous (%v)", err)
	}
}
