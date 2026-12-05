package repocheck_test

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/coder/websocket"

	"github.com/sspross/customcode-go/internal/harness"
	"github.com/sspross/customcode-go/internal/outbound"
)

const (
	offlineMachineName             = "laptop"
	offlineProjectName             = "notes"
	offlineSkillRepository         = "example/skills"
	offlineLoginToken              = "offline-core-test-token"
	offlineCarriedPath             = "notes/offline.md"
	offlineCoreWait                = 30 * time.Second
	offlineUpgradeWait             = 150 * time.Second
	offlinePollPause               = 100 * time.Millisecond
	coreBesideADegradedFeatureWait = 5 * time.Second
	unlistedHost                   = "example.com"
	offlineServerStopWait          = 10 * time.Second
	documentationAddress           = "192.0.2.1:443"
	outsideProbeTimeout            = 2 * time.Second
	networkDevicesFile             = "/proc/net/dev"
	transmittedPacketsColumn       = 9
	statusLineStdin                = `{"model": {"id": "claude-opus-4-7"}, "context_window": {"used_percentage": 42.9}}`
	usageRefreshProcessArgument    = "--refresh-usage"
	loginFileMode                  = 0o600
	gateRefusalWording             = "not on the outbound list"
)

type degradeBounds struct {
	skillImport  time.Duration
	editorTunnel time.Duration
	statusLine   time.Duration
	usageRefresh time.Duration
}

var degradeBoundsOf = map[string]degradeBounds{
	noRouteOut:         {skillImport: 5 * time.Second, editorTunnel: 10 * time.Second, statusLine: 5 * time.Second, usageRefresh: 5 * time.Second},
	everyPacketDropped: {skillImport: 35 * time.Second, editorTunnel: 40 * time.Second, statusLine: 5 * time.Second, usageRefresh: 15 * time.Second},
}

func requireANamespaceWithNoWayOut(t *testing.T, mode string) {
	t.Helper()
	interfaces, err := net.Interfaces()
	if err != nil {
		t.Fatal(err)
	}
	for _, networkInterface := range interfaces {
		isBlackHole := mode == everyPacketDropped && networkInterface.Name == blackHoleInterface
		if networkInterface.Flags&net.FlagLoopback == 0 && !isBlackHole {
			t.Fatalf("interface %s leads out of this namespace; the scenario runs only where nothing does", networkInterface.Name)
		}
	}
	connection, err := net.DialTimeout("tcp", documentationAddress, outsideProbeTimeout)
	if err == nil {
		_ = connection.Close()
		t.Fatalf("a connection to %s opened; this namespace is not cut off", documentationAddress)
	}
	ctx, cancel := context.WithTimeout(t.Context(), outsideProbeTimeout)
	defer cancel()
	if addresses, err := net.DefaultResolver.LookupHost(ctx, unlistedHost); err == nil {
		t.Fatalf("%s resolved to %v; this namespace is not cut off", unlistedHost, addresses)
	}
	for _, connection := range outbound.Connections {
		for _, host := range connection.Hosts {
			addresses, err := net.DefaultResolver.LookupHost(t.Context(), host)
			if err != nil || len(addresses) != 1 || addresses[0] != addressNoHostAnswersAt {
				t.Fatalf("%s resolves to %v (%v), want only %s, where no host answers", host, addresses, err, addressNoHostAnswersAt)
			}
		}
	}
}

func packetsSentIntoTheBlackHole(t *testing.T) int {
	t.Helper()
	devices, err := os.ReadFile(networkDevicesFile)
	if err != nil {
		t.Fatal(err)
	}
	for line := range strings.SplitSeq(string(devices), "\n") {
		name, counters, found := strings.Cut(strings.TrimSpace(line), ":")
		if !found || name != blackHoleInterface {
			continue
		}
		fields := strings.Fields(counters)
		if len(fields) <= transmittedPacketsColumn {
			break
		}
		packets, err := strconv.Atoi(fields[transmittedPacketsColumn])
		if err != nil {
			t.Fatal(err)
		}
		return packets
	}
	t.Fatalf("%s lists no %s interface:\n%s", networkDevicesFile, blackHoleInterface, devices)
	return 0
}

type lockedLog struct {
	guard   sync.Mutex
	content bytes.Buffer
}

func (l *lockedLog) Write(written []byte) (int, error) {
	l.guard.Lock()
	defer l.guard.Unlock()
	return l.content.Write(written)
}

func (l *lockedLog) String() string {
	l.guard.Lock()
	defer l.guard.Unlock()
	return l.content.String()
}

type offlineServer struct {
	process *exec.Cmd
	log     *lockedLog
	served  servedBinary
}

func startOfflineServer(t *testing.T, release, dataDirectory, port string, printsSetupLink bool) *offlineServer {
	t.Helper()
	process := exec.Command(filepath.Join(release, "customcode"), "serve", "--data-dir", dataDirectory, "--port", port)
	process.Env = environmentWithoutServerSettings()
	log := &lockedLog{}
	process.Stderr = log
	stdout, err := process.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := process.Start(); err != nil {
		t.Fatal(err)
	}
	server := &offlineServer{process: process, log: log}
	t.Cleanup(func() {
		server.stop()
		if t.Failed() {
			t.Logf("server log:\n%s", log.String())
		}
	})
	found := make(chan servedBinary, 1)
	go func() {
		var served servedBinary
		reported := false
		lines := bufio.NewScanner(stdout)
		for lines.Scan() {
			_, _ = log.Write([]byte(lines.Text() + "\n"))
			if match := servedURLLine.FindStringSubmatch(lines.Text()); match != nil {
				served.url = match[1]
			}
			if match := servedSetupLinkLine.FindStringSubmatch(lines.Text()); match != nil {
				served.setupLink = match[1]
			}
			if !reported && served.url != "" && (served.setupLink != "" || !printsSetupLink) {
				reported = true
				found <- served
			}
		}
	}()
	select {
	case server.served = <-found:
	case <-time.After(servedBinaryWaitSeconds * time.Second):
		t.Fatalf("the server did not start: %s", log.String())
	}
	return server
}

func (s *offlineServer) stop() {
	if s.process.ProcessState != nil {
		return
	}
	_ = s.process.Process.Signal(syscall.SIGTERM)
	exited := make(chan struct{})
	go func() {
		_ = s.process.Wait()
		close(exited)
	}()
	select {
	case <-exited:
	case <-time.After(offlineServerStopWait):
		_ = s.process.Process.Kill()
		<-exited
	}
}

type offlineBrowser struct {
	servedBinary
	csrfToken string
}

func browserWithAnAccountOn(t *testing.T, served servedBinary) offlineBrowser {
	t.Helper()
	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	served.browser = &http.Client{
		Jar:     jar,
		Timeout: time.Minute,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
	served.createAccount(t)
	browser := offlineBrowser{servedBinary: served}
	if page := browser.get(t, "/"); page.status != http.StatusOK {
		t.Fatalf("GET /: status %d, body %q", page.status, page.body)
	}
	for _, cookie := range jar.Cookies(browser.pageURL(t)) {
		if cookie.Name == "csrftoken" {
			browser.csrfToken = cookie.Value
		}
	}
	if browser.csrfToken == "" {
		t.Fatal("the server set no csrftoken cookie")
	}
	return browser
}

func (b offlineBrowser) pageURL(t *testing.T) *url.URL {
	t.Helper()
	parsed, err := url.Parse(b.url)
	if err != nil {
		t.Fatal(err)
	}
	return parsed
}

func (b offlineBrowser) sendJSON(t *testing.T, method, path, body string) fetched {
	t.Helper()
	request, err := http.NewRequest(method, b.url+path, strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Origin", b.url)
	request.Header.Set("X-CSRFToken", b.csrfToken)
	return b.send(t, request)
}

type timedAnswer struct {
	answer fetched
	err    error
	after  time.Duration
}

func (b offlineBrowser) attempt(method, path, body string) (fetched, error) {
	request, err := http.NewRequest(method, b.url+path, strings.NewReader(body))
	if err != nil {
		return fetched{}, err
	}
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Origin", b.url)
	request.Header.Set("X-CSRFToken", b.csrfToken)
	response, err := b.browser.Do(request)
	if err != nil {
		return fetched{}, err
	}
	defer func() { _ = response.Body.Close() }()
	answer, err := io.ReadAll(response.Body)
	return fetched{status: response.StatusCode, body: string(answer)}, err
}

func (b offlineBrowser) mustSendJSON(t *testing.T, method, path, body string, wantStatus int, into any) {
	t.Helper()
	answer := b.sendJSON(t, method, path, body)
	if answer.status != wantStatus {
		t.Fatalf("%s %s: status %d, body %q; want %d", method, path, answer.status, answer.body, wantStatus)
	}
	if into == nil {
		return
	}
	if err := json.Unmarshal([]byte(answer.body), into); err != nil {
		t.Fatalf("%s %s: body %q: %v", method, path, answer.body, err)
	}
}

type offlineStatus struct {
	Machines map[string]struct {
		Connected bool `json:"connected"`
		Outpost   struct {
			State   string `json:"state"`
			Version string `json:"version"`
		} `json:"outpost"`
		Tools *struct {
			Config map[string]struct {
				Verdict string  `json:"verdict"`
				Error   *string `json:"error"`
			} `json:"config"`
		} `json:"tools"`
	} `json:"machines"`
	Tunnels map[string]struct {
		Enabled bool `json:"enabled"`
		Report  *struct {
			State string `json:"state"`
			Error string `json:"error"`
		} `json:"report"`
	} `json:"tunnels"`
	Terminals map[string]struct {
		Claude *struct {
			Model      *string `json:"model"`
			RateLimits *struct {
				WeeklyScoped []json.RawMessage `json:"weekly_scoped"`
			} `json:"rate_limits"`
		} `json:"claude"`
	} `json:"terminals"`
}

func (b offlineBrowser) status(t *testing.T) (offlineStatus, string) {
	t.Helper()
	polled := b.get(t, "/api/status")
	var status offlineStatus
	if err := json.Unmarshal([]byte(polled.body), &status); err != nil {
		t.Fatalf("GET /api/status: status %d, body %q: %v", polled.status, polled.body, err)
	}
	return status, polled.body
}

func (b offlineBrowser) waitForStatus(t *testing.T, what string, limit time.Duration, reached func(offlineStatus) bool) time.Duration {
	t.Helper()
	started := time.Now()
	for {
		status, body := b.status(t)
		if reached(status) {
			return time.Since(started)
		}
		if time.Since(started) > limit {
			t.Fatalf("%s did not happen within %s; last status: %s", what, limit, body)
		}
		time.Sleep(offlinePollPause)
	}
}

func waitForFile(t *testing.T, path, wantContent string, limit time.Duration) {
	t.Helper()
	deadline := time.Now().Add(limit)
	for {
		content, err := os.ReadFile(path)
		if err == nil && string(content) == wantContent {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("%s did not become %q within %s: content %q, error %v", path, wantContent, limit, content, err)
		}
		time.Sleep(offlinePollPause)
	}
}

type offlineTerminal struct {
	socket *websocket.Conn
	guard  sync.Mutex
	output bytes.Buffer
}

func (b offlineBrowser) openTerminal(t *testing.T, terminalID int) *offlineTerminal {
	t.Helper()
	header := http.Header{"Origin": {b.url}}
	for _, cookie := range b.browser.Jar.Cookies(b.pageURL(t)) {
		header.Add("Cookie", cookie.String())
	}
	ctx, cancel := context.WithTimeout(t.Context(), offlineCoreWait)
	defer cancel()
	socket, response, err := websocket.Dial(ctx, "ws"+strings.TrimPrefix(b.url, "http")+fmt.Sprintf("/ws/terminal/%d/", terminalID),
		&websocket.DialOptions{HTTPHeader: header, HTTPClient: &http.Client{}})
	if response != nil && response.Body != nil {
		_ = response.Body.Close()
	}
	if err != nil {
		t.Fatalf("the Terminal socket did not open: %v", err)
	}
	socket.SetReadLimit(-1)
	terminal := &offlineTerminal{socket: socket}
	t.Cleanup(func() { _ = socket.CloseNow() })
	go func() {
		for {
			messageType, data, err := socket.Read(context.Background())
			if err != nil {
				return
			}
			terminal.guard.Lock()
			if messageType == websocket.MessageBinary {
				terminal.output.Write(data)
			} else {
				terminal.output.WriteString("\n[control " + string(data) + "]\n")
			}
			terminal.guard.Unlock()
		}
	}()
	return terminal
}

func (terminal *offlineTerminal) text() string {
	terminal.guard.Lock()
	defer terminal.guard.Unlock()
	return terminal.output.String()
}

func (terminal *offlineTerminal) typeLine(t *testing.T, line string) {
	t.Helper()
	if err := terminal.socket.Write(t.Context(), websocket.MessageBinary, []byte(line+"\n")); err != nil {
		t.Fatalf("typing into the Terminal: %v", err)
	}
}

func (terminal *offlineTerminal) sendControl(t *testing.T, control string) {
	t.Helper()
	if err := terminal.socket.Write(t.Context(), websocket.MessageText, []byte(control)); err != nil {
		t.Fatalf("sending %s to the Terminal: %v", control, err)
	}
}

func (terminal *offlineTerminal) waitFor(t *testing.T, want string, limit time.Duration) time.Duration {
	t.Helper()
	started := time.Now()
	for !strings.Contains(terminal.text(), want) {
		if time.Since(started) > limit {
			t.Fatalf("the Terminal did not print %q within %s; it printed:\n%s", want, limit, terminal.text())
		}
		time.Sleep(offlinePollPause)
	}
	return time.Since(started)
}

func (terminal *offlineTerminal) answersAnEcho(t *testing.T, name string, limit time.Duration) {
	t.Helper()
	terminal.typeLine(t, "echo "+name+"-$((40+2))")
	terminal.waitFor(t, name+"-42", limit)
}

func usageRefreshesRunningFrom(t *testing.T, outpostBinary string) []string {
	t.Helper()
	commandLines, err := filepath.Glob("/proc/[0-9]*/cmdline")
	if err != nil {
		t.Fatal(err)
	}
	var running []string
	for _, path := range commandLines {
		content, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		arguments := strings.Split(string(content), "\x00")
		if arguments[0] == outpostBinary && strings.Contains(string(content), usageRefreshProcessArgument) {
			running = append(running, strings.Join(arguments, " "))
		}
	}
	return running
}

func withoutDirectoriesHoldingACodeCLI(environment []string) []string {
	var kept []string
	for _, entry := range environment {
		path, isPath := strings.CutPrefix(entry, "PATH=")
		if !isPath {
			kept = append(kept, entry)
			continue
		}
		var directories []string
		for _, directory := range filepath.SplitList(path) {
			if _, err := os.Stat(filepath.Join(directory, "code")); err != nil {
				directories = append(directories, directory)
			}
		}
		kept = append(kept, "PATH="+strings.Join(directories, string(os.PathListSeparator)))
	}
	return kept
}

func codeCLIOfTheMachine(machine temporaryMachine) string {
	lookup := exec.Command("/bin/sh", "-l", "-c", "command -v code")
	lookup.Dir = machine.home
	lookup.Env = machine.environment
	found, _ := lookup.Output()
	return strings.TrimSpace(string(found))
}

type offlineScenario struct {
	bounds          degradeBounds
	dataDirectory   string
	port            string
	server          *offlineServer
	browser         offlineBrowser
	machine         temporaryMachine
	machineID       string
	terminalID      int
	terminal        *offlineTerminal
	claudeConfigDir string
	carriedFile     string
}

func (s *offlineScenario) outpostDirectory() string {
	return filepath.Join(s.machine.home, ".customcode", "outpost")
}

func (s *offlineScenario) carriedFileURL() string {
	return "/api/rucksack/config-dir/file?section=shared&path=" + url.QueryEscape(offlineCarriedPath)
}

func (s *offlineScenario) enrollTheMachine(t *testing.T, release string) {
	t.Helper()
	s.machine = machineWithATemporaryHomeAndNoServiceManager(t)
	s.machine.environment = withoutDirectoriesHoldingACodeCLI(s.machine.environment)
	if found := codeCLIOfTheMachine(s.machine); found != "" {
		t.Fatalf("this host has a code CLI at %s; the Editor Tunnel part needs a Machine without one, so the Outpost has to download it", found)
	}
	printing := exec.Command(filepath.Join(release, "customcode"),
		"enroll-command", "--data-dir", s.dataDirectory, "--port", s.port, "--name", offlineMachineName)
	printing.Env = environmentWithoutServerSettings()
	enrollCommand, err := printing.Output()
	if err != nil {
		t.Fatalf("enroll-command: %v", err)
	}
	if !strings.Contains(string(enrollCommand), " enroll "+s.server.served.url+" ") {
		t.Fatalf("the enroll command %q does not fetch from %s", enrollCommand, s.server.served.url)
	}
	s.machine.run(t, strings.TrimSpace(string(enrollCommand)))
	s.machine.startOutpostInTheForeground(t)
	waitUntilTheMachineIsConnected(t, s.browser.servedBinary, offlineMachineName)

	var machines []struct {
		ID int `json:"id"`
	}
	if err := json.Unmarshal([]byte(s.browser.get(t, "/api/machines").body), &machines); err != nil || len(machines) != 1 {
		t.Fatalf("GET /api/machines: %v, %v", machines, err)
	}
	s.machineID = strconv.Itoa(machines[0].ID)
	s.claudeConfigDir = filepath.Join(s.machine.home, strings.TrimPrefix(harness.ClaudeCode.ConfigDirTargetTilde, "~/"))
	s.carriedFile = filepath.Join(s.claudeConfigDir, filepath.FromSlash(offlineCarriedPath))
	s.browser.waitForStatus(t, "the first Config Dir apply", offlineCoreWait, func(status offlineStatus) bool {
		tools := status.Machines[s.machineID].Tools
		return tools != nil && tools.Config[harness.ClaudeCode.Key].Verdict == "current"
	})
	t.Log("enrollment: the Machine installed its Outpost from the server and connected")
}

func (s *offlineScenario) openATerminal(t *testing.T) {
	t.Helper()
	var project struct {
		ID int `json:"id"`
	}
	s.browser.mustSendJSON(t, http.MethodPost, "/api/projects",
		fmt.Sprintf(`{"name": %q, "machine_id": %s, "remote_dir": %q}`, offlineProjectName, s.machineID, s.machine.home), http.StatusCreated, &project)
	var opened struct {
		SessionID int `json:"session_id"`
	}
	s.browser.mustSendJSON(t, http.MethodPost, fmt.Sprintf("/api/projects/%d/open", project.ID), "", http.StatusOK, &opened)
	var created struct {
		ID int `json:"id"`
	}
	s.browser.mustSendJSON(t, http.MethodPost, fmt.Sprintf("/api/sessions/%d/terminals", opened.SessionID), "", http.StatusCreated, &created)
	s.terminalID = created.ID
	s.terminal = s.browser.openTerminal(t, s.terminalID)
	s.terminal.answersAnEcho(t, "first", offlineCoreWait)
	t.Log("Terminals: a shell on the Machine answered through the server")
}

func (s *offlineScenario) carryAFileToTheMachine(t *testing.T) {
	t.Helper()
	s.browser.mustSendJSON(t, http.MethodPost, "/api/rucksack/config-dir/file",
		fmt.Sprintf(`{"path": %q, "section": "shared", "text": "carried offline\n"}`, offlineCarriedPath), http.StatusCreated, nil)
	waitForFile(t, s.carriedFile, "carried offline\n", offlineCoreWait)
	s.editTheCarriedFile(t, "edited offline", offlineCoreWait)
	t.Log("Rucksack: a new file and an edit reached the Machine's Config Dir")
}

func (s *offlineScenario) editTheCarriedFile(t *testing.T, line string, limit time.Duration) {
	t.Helper()
	s.browser.mustSendJSON(t, http.MethodPut, s.carriedFileURL(), fmt.Sprintf(`{"text": %q}`, line+"\n"), http.StatusOK, nil)
	waitForFile(t, s.carriedFile, line+"\n", limit)
}

func (s *offlineScenario) theCoreAnswersWithin(t *testing.T, name string, limit time.Duration) {
	t.Helper()
	s.terminal.answersAnEcho(t, name, limit)
	s.editTheCarriedFile(t, name, limit)
}

func (s *offlineScenario) upgradeTheOutpost(t *testing.T, laterRelease string) {
	t.Helper()
	s.server.stop()
	s.server = startOfflineServer(t, laterRelease, s.dataDirectory, s.port, false)
	s.browser.waitForStatus(t, "the reconnect to the later release", offlineCoreWait, func(status offlineStatus) bool {
		return status.Machines[s.machineID].Connected && status.Machines[s.machineID].Outpost.State == "outdated"
	})
	s.browser.mustSendJSON(t, http.MethodPost, "/api/machines/"+s.machineID+"/upgrade", "", http.StatusAccepted, nil)
	s.browser.waitForStatus(t, "the Outpost upgrade", offlineUpgradeWait, func(status offlineStatus) bool {
		reported := status.Machines[s.machineID]
		return reported.Connected && reported.Outpost.State == "current" && reported.Outpost.Version == offlineCoreLaterVersion
	})
	installed := invoke(t, filepath.Join(s.outpostDirectory(), "outpost"), "version")
	if installed.stdout != offlineCoreLaterVersion+"\n" {
		t.Fatalf("the installed Outpost prints version %q, want %s", installed.stdout, offlineCoreLaterVersion)
	}
	s.terminal = s.browser.openTerminal(t, s.terminalID)
	s.terminal.sendControl(t, `{"type": "respawn"}`)
	s.theCoreAnswersWithin(t, "upgraded", offlineCoreWait)
	t.Logf("Outpost upgrade: %s to %s, downloaded from the server; a Terminal and a Rucksack edit work on the new build",
		offlineCoreEarlierVersion, offlineCoreLaterVersion)
}

type pendingSkillRequest struct {
	name     string
	answered chan timedAnswer
}

func (s *offlineScenario) askGitHubForSkills(name, method, path, body string) pendingSkillRequest {
	pending := pendingSkillRequest{name: name, answered: make(chan timedAnswer, 1)}
	go func() {
		started := time.Now()
		answer, err := s.browser.attempt(method, path, body)
		pending.answered <- timedAnswer{answer: answer, err: err, after: time.Since(started)}
	}()
	return pending
}

func (s *offlineScenario) expectTheRefusalOf(t *testing.T, pending pendingSkillRequest) {
	t.Helper()
	refused := <-pending.answered
	wantRefusal := "Could not reach GitHub to fetch '" + offlineSkillRepository + "'"
	if refused.err != nil {
		t.Fatalf("%s: %v", pending.name, refused.err)
	}
	if refused.answer.status != http.StatusBadGateway || !strings.Contains(refused.answer.body, wantRefusal) {
		t.Errorf("%s: status %d, body %q; want 502 naming %q", pending.name, refused.answer.status, refused.answer.body, wantRefusal)
	}
	if strings.Contains(refused.answer.body, gateRefusalWording) {
		t.Errorf("%s was refused by the gate, not by the network: %s", pending.name, refused.answer.body)
	}
	if refused.after > s.bounds.skillImport {
		t.Errorf("%s answered after %s, want within %s", pending.name, refused.after, s.bounds.skillImport)
	}
	t.Logf("%s degrades: 502 after %s: %s", pending.name, refused.after, refused.answer.body)
}

func (s *offlineScenario) printAStatusLineOnAMachineWithAClaudeLogin(t *testing.T) {
	t.Helper()
	login := fmt.Sprintf(`{"claudeAiOauth": {"accessToken": %q, "expiresAt": %d}}`, offlineLoginToken, time.Now().Add(time.Hour).UnixMilli())
	if err := os.WriteFile(filepath.Join(s.claudeConfigDir, harness.ClaudeCode.LoginFilename), []byte(login), loginFileMode); err != nil {
		t.Fatal(err)
	}
	s.terminal.typeLine(t, "printf '%s' '"+statusLineStdin+"' | "+seededStatusLineCommand(t, harness.ClaudeCode.Key)+"; echo line-printed-$((1+1))")
	lineAfter := s.terminal.waitFor(t, "line-printed-2", s.bounds.statusLine)
	if !strings.Contains(s.terminal.text(), "claude-opus-4-7 · 42%") {
		t.Errorf("the status line was not printed:\n%s", s.terminal.text())
	}
	if _, err := os.Stat(filepath.Join(s.outpostDirectory(), "claude-usage.attempt")); err != nil {
		t.Errorf("the status line claimed no usage refresh, so the weekly limit was never asked for: %v", err)
	}
	t.Logf("weekly limit: the status line printed after %s while the usage refresh was on its own", lineAfter)
}

func (s *offlineScenario) usageRefreshes(t *testing.T) []string {
	t.Helper()
	return usageRefreshesRunningFrom(t, filepath.Join(s.outpostDirectory(), "outpost"))
}

func (s *offlineScenario) expectTheReportWithoutAModelScopedLimit(t *testing.T, refreshStarted time.Time) {
	t.Helper()
	for len(s.usageRefreshes(t)) > 0 {
		if time.Since(refreshStarted) > s.bounds.usageRefresh {
			t.Fatalf("the usage refresh still runs after %s: %q", s.bounds.usageRefresh, s.usageRefreshes(t))
		}
		time.Sleep(offlinePollPause)
	}
	refreshEndedAfter := time.Since(refreshStarted)
	if _, err := os.Stat(filepath.Join(s.outpostDirectory(), "claude-usage.json")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("a usage cache exists although Anthropic was unreachable: %v", err)
	}
	terminalKey := strconv.Itoa(s.terminalID)
	s.browser.waitForStatus(t, "the Telemetry report", offlineCoreWait, func(status offlineStatus) bool {
		reported := status.Terminals[terminalKey].Claude
		return reported != nil && reported.Model != nil && *reported.Model == "claude-opus-4-7"
	})
	status, _ := s.browser.status(t)
	if limits := status.Terminals[terminalKey].Claude.RateLimits; limits != nil && len(limits.WeeklyScoped) != 0 {
		t.Errorf("the report carries model-scoped weekly limits %s although Anthropic was unreachable", limits.WeeklyScoped)
	}
	t.Logf("weekly limit degrades: the refresh gave up after %s, the report reached the server without a model-scoped limit", refreshEndedAfter)
}

func (s *offlineScenario) expectTheEditorTunnelToFail(t *testing.T, enabled time.Time) {
	t.Helper()
	var tunnelError string
	s.browser.waitForStatus(t, "the Editor Tunnel's failure report", s.bounds.editorTunnel-time.Since(enabled), func(status offlineStatus) bool {
		report := status.Tunnels[s.machineID].Report
		if report == nil || report.State != "failed" {
			return false
		}
		tunnelError = report.Error
		return true
	})
	if !strings.Contains(tunnelError, "downloading https://update.code.visualstudio.com/") {
		t.Errorf("Editor Tunnel error %q does not name the download that failed", tunnelError)
	}
	if strings.Contains(tunnelError, gateRefusalWording) {
		t.Errorf("the Editor Tunnel download was refused by the gate, not by the network: %s", tunnelError)
	}
	t.Logf("Editor Tunnel degrades: failed %s after enabling: %s", time.Since(enabled), tunnelError)
	s.browser.mustSendJSON(t, http.MethodPost, "/api/machines/"+s.machineID+"/editor-tunnel/disable", "", http.StatusAccepted, nil)
	s.browser.waitForStatus(t, "the Editor Tunnel going off", offlineCoreWait, func(status offlineStatus) bool {
		report := status.Tunnels[s.machineID].Report
		return !status.Tunnels[s.machineID].Enabled && report != nil && report.State == "off"
	})
}

func (s *offlineScenario) expectEveryDegradedFeatureToStillWaitOnTheNetwork(t *testing.T, skillRequests []pendingSkillRequest) {
	t.Helper()
	for _, pending := range skillRequests {
		select {
		case early := <-pending.answered:
			t.Fatalf("%s answered after %s although every packet is dropped, so it did not wait on the network: %+v", pending.name, early.after, early)
		default:
		}
	}
	if status, body := s.browser.status(t); status.Tunnels[s.machineID].Report == nil || status.Tunnels[s.machineID].Report.State != "installing" {
		t.Fatalf("the Editor Tunnel is not installing although every packet is dropped, so it did not wait on the network: %s", body)
	}
	if len(s.usageRefreshes(t)) == 0 {
		t.Fatal("no usage refresh runs although every packet is dropped, so it did not wait on the network")
	}
}

func TestInsideANetworkNamespaceTheCoreWorksAndThreeFeaturesDegrade(t *testing.T) {
	mode := os.Getenv(offlineCoreModeVariable)
	bounds, known := degradeBoundsOf[mode]
	if !known {
		t.Skip("runs only inside the network namespace that TestWithTheNetworkCutForRealTheCoreWorksAndThreeFeaturesDegrade creates")
	}
	requireANamespaceWithNoWayOut(t, mode)
	earlierRelease, laterRelease := os.Getenv(offlineCoreEarlierVariable), os.Getenv(offlineCoreLaterVariable)
	scenario := &offlineScenario{bounds: bounds, dataDirectory: filepath.Join(t.TempDir(), "data"), port: freeLoopbackPort(t)}
	scenario.server = startOfflineServer(t, earlierRelease, scenario.dataDirectory, scenario.port, true)
	scenario.browser = browserWithAnAccountOn(t, scenario.server.served)

	scenario.enrollTheMachine(t, earlierRelease)
	scenario.openATerminal(t)
	scenario.carryAFileToTheMachine(t)
	scenario.upgradeTheOutpost(t, laterRelease)

	skillRequests := []pendingSkillRequest{
		scenario.askGitHubForSkills("offered skills", http.MethodGet,
			"/api/rucksack/skill-sources/offered?owner_repo="+url.QueryEscape(offlineSkillRepository), ""),
		scenario.askGitHubForSkills("skill import", http.MethodPost,
			"/api/rucksack/skill-sources", fmt.Sprintf(`{"owner_repo": %q, "skill_names": ["pdf"]}`, offlineSkillRepository)),
	}
	tunnelEnabled := time.Now()
	scenario.browser.mustSendJSON(t, http.MethodPost, "/api/machines/"+scenario.machineID+"/editor-tunnel/enable", "", http.StatusAccepted, nil)
	refreshStarted := time.Now()
	scenario.printAStatusLineOnAMachineWithAClaudeLogin(t)

	scenario.theCoreAnswersWithin(t, "beside-the-degraded-features", coreBesideADegradedFeatureWait)
	if mode == everyPacketDropped {
		scenario.expectEveryDegradedFeatureToStillWaitOnTheNetwork(t, skillRequests)
		t.Log("core: a Terminal and a Rucksack edit answered while both skill requests, the Editor Tunnel download and the usage refresh waited on dropped packets")
	}

	scenario.expectTheReportWithoutAModelScopedLimit(t, refreshStarted)
	for _, pending := range skillRequests {
		scenario.expectTheRefusalOf(t, pending)
	}
	scenario.expectTheEditorTunnelToFail(t, tunnelEnabled)
	scenario.theCoreAnswersWithin(t, "last", offlineCoreWait)

	if mode == everyPacketDropped {
		sent := packetsSentIntoTheBlackHole(t)
		if sent == 0 {
			t.Errorf("no packet was sent into %s: nothing tried to leave, so this run proves nothing about dropped packets", blackHoleInterface)
		}
		t.Logf("%d packets were sent towards the outside and dropped by %s", sent, blackHoleInterface)
	}
}
