package repocheck_test

import (
	"encoding/json"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

const (
	installPage                 = "docs/install.md"
	outpostConnectTimeout       = 30 * time.Second
	outpostStopTimeout          = 10 * time.Second
	machineListPollPause        = 200 * time.Millisecond
	serviceManagerStandIn       = "#!/bin/sh\nexit 1\n"
	executableMode              = 0o755
	sessionVariablePrefixOfUser = "XDG_"
)

var serviceManagersNamed = []string{"systemctl", "loginctl", "launchctl"}

func replacedOnce(t *testing.T, commandLine, documented, replacement string) string {
	t.Helper()
	if strings.Count(commandLine, documented) != 1 {
		t.Fatalf("the documented command %q does not hold %q exactly once", commandLine, documented)
	}
	return strings.Replace(commandLine, documented, replacement, 1)
}

func freeLoopbackPort(t *testing.T) string {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = listener.Close() }()
	return strconv.Itoa(listener.Addr().(*net.TCPAddr).Port)
}

type temporaryMachine struct {
	home        string
	environment []string
}

func machineWithATemporaryHomeAndNoServiceManager(t *testing.T) temporaryMachine {
	t.Helper()
	home := filepath.Join(t.TempDir(), "home")
	standIns := filepath.Join(t.TempDir(), "service-managers")
	for _, directory := range []string{home, standIns} {
		if err := os.MkdirAll(directory, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	for _, name := range serviceManagersNamed {
		if err := os.WriteFile(filepath.Join(standIns, name), []byte(serviceManagerStandIn), executableMode); err != nil {
			t.Fatal(err)
		}
	}
	environment := []string{"HOME=" + home, "SHELL=/bin/sh", "PATH=" + standIns + string(os.PathListSeparator) + os.Getenv("PATH")}
	for _, entry := range environmentWithoutServerSettings() {
		name, _, _ := strings.Cut(entry, "=")
		if name == "HOME" || name == "SHELL" || name == "PATH" || name == "DBUS_SESSION_BUS_ADDRESS" ||
			strings.HasPrefix(name, sessionVariablePrefixOfUser) {
			continue
		}
		environment = append(environment, entry)
	}
	return temporaryMachine{home: home, environment: environment}
}

func (m temporaryMachine) run(t *testing.T, commandLine string) {
	t.Helper()
	command := exec.Command("/bin/sh", "-c", commandLine)
	command.Dir = m.home
	command.Env = m.environment
	if output, err := command.CombinedOutput(); err != nil {
		t.Fatalf("%s: %v\n%s", commandLine, err, output)
	}
}

func (m temporaryMachine) startOutpostInTheForeground(t *testing.T) {
	t.Helper()
	outpost := exec.Command(filepath.Join(m.home, ".customcode", "outpost", "outpost"), "run")
	outpost.Dir = m.home
	outpost.Env = m.environment
	if err := outpost.Start(); err != nil {
		t.Fatalf("the enroll command left no Outpost to run: %v", err)
	}
	t.Cleanup(func() {
		_ = outpost.Process.Signal(syscall.SIGTERM)
		exited := make(chan struct{})
		go func() {
			_ = outpost.Wait()
			close(exited)
		}()
		select {
		case <-exited:
		case <-time.After(outpostStopTimeout):
			_ = outpost.Process.Kill()
			<-exited
		}
	})
}

func waitUntilTheMachineIsConnected(t *testing.T, browser servedBinary, name string) {
	t.Helper()
	deadline := time.Now().Add(outpostConnectTimeout)
	for {
		listed := browser.get(t, "/api/machines")
		var machines []struct {
			Name      string `json:"name"`
			Connected bool   `json:"connected"`
		}
		if err := json.Unmarshal([]byte(listed.body), &machines); err != nil {
			t.Fatalf("GET /api/machines: status %d, body %q: %v", listed.status, listed.body, err)
		}
		if len(machines) == 1 && machines[0].Name == name && machines[0].Connected {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("the Machine %q did not connect: %s", name, listed.body)
		}
		time.Sleep(machineListPollPause)
	}
}
