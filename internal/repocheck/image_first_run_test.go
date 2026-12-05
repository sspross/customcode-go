package repocheck_test

import (
	"encoding/json"
	"net"
	"net/http"
	"net/http/cookiejar"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

const (
	installPage                 = "docs/install.md"
	documentedRunPrefix         = "docker run "
	documentedExecPrefix        = "docker exec "
	documentedContainerName     = "--name customcode "
	documentedVolume            = "--volume customcode-data:/var/lib/customcode "
	documentedPublishedPort     = "--publish 127.0.0.1:8000:8000 "
	documentedImage             = "ghcr.io/sspross/customcode-go:latest"
	documentedEnrollCommand     = "docker exec customcode customcode enroll-command --name laptop"
	enrolledMachineName         = "laptop"
	outpostConnectTimeout       = 30 * time.Second
	outpostStopTimeout          = 10 * time.Second
	serviceManagerStandIn       = "#!/bin/sh\nexit 1\n"
	executableMode              = 0o755
	sessionVariablePrefixOfUser = "XDG_"
)

var (
	loggedSetupLink      = regexp.MustCompile(`(?m)^setup link: (\S+)$`)
	serviceManagersNamed = []string{"systemctl", "loginctl", "launchctl"}
)

func documentedCommand(t *testing.T, prefix string) string {
	t.Helper()
	page, err := os.ReadFile(filepath.Join(repositoryRoot(t), installPage))
	if err != nil {
		t.Fatal(err)
	}
	var found []string
	for line := range strings.SplitSeq(string(page), "\n") {
		if strings.HasPrefix(line, prefix) {
			found = append(found, line)
		}
	}
	if len(found) != 1 {
		t.Fatalf("%s holds %d lines starting with %q, want one: %q", installPage, len(found), prefix, found)
	}
	return found[0]
}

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

type tryOut struct {
	container  string
	runCommand []string
	url        string
}

func tryOutFromTheDocumentedCommand(t *testing.T, image builtImage) tryOut {
	t.Helper()
	container := uniqueDockerName(t)
	volume := uniqueDockerName(t)
	port := freeLoopbackPort(t)
	commandLine := documentedCommand(t, documentedRunPrefix)
	commandLine = replacedOnce(t, commandLine, documentedContainerName, "--detach --name "+container+" ")
	commandLine = replacedOnce(t, commandLine, documentedVolume, "--volume "+volume+":/var/lib/customcode ")
	commandLine = replacedOnce(t, commandLine, documentedPublishedPort,
		"--publish 127.0.0.1:"+port+":"+port+" --env CUSTOMCODE_PORT="+port+" ")
	commandLine = replacedOnce(t, commandLine, documentedImage, image.reference)
	t.Cleanup(func() {
		_ = exec.Command("docker", "rm", "--force", container).Run()
		_ = exec.Command("docker", "volume", "rm", "--force", volume).Run()
	})
	return tryOut{
		container:  container,
		runCommand: strings.Fields(strings.TrimPrefix(commandLine, "docker ")),
		url:        "http://localhost:" + port,
	}
}

func (o tryOut) run(t *testing.T) {
	t.Helper()
	docker(t, o.runCommand...)
	o.waitUntilItAnswersOnLoopback(t)
}

func (o tryOut) waitUntilItAnswersOnLoopback(t *testing.T) {
	t.Helper()
	published := strings.TrimSpace(docker(t, "port", o.container))
	wantPublished := strings.Replace(o.url, "http://localhost:", "127.0.0.1:", 1)
	if !strings.HasSuffix(published, " -> "+wantPublished) || strings.Contains(published, "\n") {
		t.Fatalf("published ports of the documented command: %q, want only %s", published, wantPublished)
	}
	waitUntilTheServerAnswersOn(t, o.container, wantPublished)
}

func (o tryOut) setupLinksLoggedUntilStopped(t *testing.T) []string {
	t.Helper()
	docker(t, "stop", o.container)
	logs, err := exec.Command("docker", "logs", o.container).Output()
	if err != nil {
		t.Fatal(err)
	}
	var links []string
	for _, match := range loggedSetupLink.FindAllStringSubmatch(string(logs), -1) {
		links = append(links, match[1])
	}
	return links
}

func (o tryOut) startAgain(t *testing.T) {
	t.Helper()
	docker(t, "start", o.container)
	o.waitUntilItAnswersOnLoopback(t)
}

func (o tryOut) remove(t *testing.T) {
	t.Helper()
	docker(t, "rm", "--force", o.container)
}

func (o tryOut) browserWithAnAccount(t *testing.T, setupLink string) servedBinary {
	t.Helper()
	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	browser := servedBinary{url: o.url, setupLink: setupLink, browser: &http.Client{
		Jar:     jar,
		Timeout: servedBinaryWaitSeconds * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}}
	browser.createAccount(t)
	return browser
}

func (o tryOut) enrollCommand(t *testing.T) string {
	t.Helper()
	documented := documentedCommand(t, documentedExecPrefix)
	if documented != documentedEnrollCommand {
		t.Fatalf("documented enroll command: %q, want %q", documented, documentedEnrollCommand)
	}
	arguments := strings.Fields(strings.TrimPrefix(documented, "docker "))
	arguments[1] = o.container
	printed, err := exec.Command("docker", arguments...).Output()
	if err != nil {
		t.Fatalf("docker %s: %v", strings.Join(arguments, " "), err)
	}
	return strings.TrimSpace(string(printed))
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
		time.Sleep(imageHealthPollPause)
	}
}

func TestTheDocumentedTryOutLogsOneSetupLinkUntilItIsUsedAndEnrollsAMachineOverLocalhost(t *testing.T) {
	skipWithoutDocker(t)
	image := makeImage(t, runtime.GOARCH)
	tryOut := tryOutFromTheDocumentedCommand(t, image)

	tryOut.run(t)
	firstStart := tryOut.setupLinksLoggedUntilStopped(t)
	if len(firstStart) != 1 || !strings.HasPrefix(firstStart[0], tryOut.url+"/accounts/setup/") {
		t.Fatalf("setup links logged by the first start: %q, want one under %s", firstStart, tryOut.url)
	}

	tryOut.remove(t)
	tryOut.run(t)
	browser := tryOut.browserWithAnAccount(t, firstStart[0])
	machine := machineWithATemporaryHomeAndNoServiceManager(t)
	machine.run(t, tryOut.enrollCommand(t))
	machine.startOutpostInTheForeground(t)
	waitUntilTheMachineIsConnected(t, browser, enrolledMachineName)
	secondContainer := tryOut.setupLinksLoggedUntilStopped(t)
	if len(secondContainer) != 1 || secondContainer[0] != firstStart[0] {
		t.Fatalf("a second container on the same volume logged %q, want the unused link %q again", secondContainer, firstStart[0])
	}

	tryOut.startAgain(t)
	if afterTheAccount := tryOut.setupLinksLoggedUntilStopped(t); len(afterTheAccount) != 1 {
		t.Fatalf("a start with an account logged a setup link again: %q", afterTheAccount)
	}
}
