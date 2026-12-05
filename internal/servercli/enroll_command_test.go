package servercli_test

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"regexp"
	"strings"
	"testing"

	"github.com/sspross/customcode-go/internal/store"
)

var enrollCommandOutput = regexp.MustCompile(`^sh -c 'script=\$\(curl -fsS "\$1/outpost/install\.sh"\) && sh -c "\$script" install\.sh --token "\$2" --url "\$1"' enroll (\S+) ([A-Za-z0-9_-]{43})\n$`)

const thisMachineOnlyNote = "customcode enroll-command: the URL is %s, so this command works on this machine only\n"

type printedEnrollCommand struct {
	scriptBase string
	token      string
	url        string
	stderr     string
}

func printEnrollCommand(t *testing.T, args ...string) printedEnrollCommand {
	t.Helper()
	exitCode, stdout, stderr := runServer(t, append([]string{"enroll-command"}, args...)...)
	if exitCode != 0 {
		t.Fatalf("enroll-command: exit code = %d, stderr = %q; want 0", exitCode, stderr)
	}
	match := enrollCommandOutput.FindStringSubmatch(stdout)
	if match == nil {
		t.Fatalf("stdout = %q; want one line %s", stdout, enrollCommandOutput)
	}
	return printedEnrollCommand{scriptBase: match[1], token: match[2], url: match[1], stderr: stderr}
}

type enrollAnswer struct {
	status int
	name   string
}

func enrollOver(t *testing.T, running runningServer, token string) enrollAnswer {
	t.Helper()
	response, err := http.Post("http://"+running.boundAddress+"/api/outpost/enroll", "application/json",
		strings.NewReader(`{"token":"`+token+`","hostname":"server.example"}`))
	if err != nil {
		t.Fatalf("enroll: %v", err)
	}
	defer func() { _ = response.Body.Close() }()
	var enrolled struct {
		Name string `json:"name"`
	}
	if response.StatusCode == http.StatusCreated {
		if err := json.NewDecoder(response.Body).Decode(&enrolled); err != nil {
			t.Fatalf("decode the enroll answer: %v", err)
		}
	}
	return enrollAnswer{status: response.StatusCode, name: enrolled.Name}
}

func TestEnrollCommandPrintsTheCommandBuiltFromTheURLSettingAndItsTokenEnrollsOnce(t *testing.T) {
	dataDir := withoutNetworkSettings(t)
	running := startServer(t, "--data-dir", dataDir, "--port", "0")

	printed := printEnrollCommand(t, "--data-dir", dataDir, "--url", "https://customcode.example.com", "--name", "server")

	if printed.scriptBase != "https://customcode.example.com" || printed.url != "https://customcode.example.com" || printed.stderr != "" {
		t.Errorf("printed = %+v; want the URL setting twice and nothing on stderr", printed)
	}
	if enrolled := enrollOver(t, running, printed.token); enrolled.status != 201 || enrolled.name != "server" {
		t.Errorf("first use = %+v; want 201 for the Machine server", enrolled)
	}
	if enrolled := enrollOver(t, running, printed.token); enrolled.status != 403 {
		t.Errorf("second use: status = %d; want 403", enrolled.status)
	}
}

func TestEnrollCommandWithTheURLUnsetUsesLocalhostAndThePortAndSaysThisMachineOnly(t *testing.T) {
	dataDir := withoutNetworkSettings(t)

	byDefault := printEnrollCommand(t, "--data-dir", dataDir)
	onAnotherPort := printEnrollCommand(t, "--data-dir", dataDir, "--port", "8123")

	if byDefault.url != "http://localhost:8000" || byDefault.scriptBase != byDefault.url ||
		byDefault.stderr != strings.Replace(thisMachineOnlyNote, "%s", "http://localhost:8000", 1) {
		t.Errorf("by default = %+v; want http://localhost:8000 and the note on stderr", byDefault)
	}
	if onAnotherPort.url != "http://localhost:8123" {
		t.Errorf("with --port 8123: URL = %s; want http://localhost:8123", onAnotherPort.url)
	}
}

func TestEnrollCommandTakesTheStoredURL(t *testing.T) {
	dataDir := withoutNetworkSettings(t)
	storeURL(t, dataDir, "https://customcode.example.com")

	if printed := printEnrollCommand(t, "--data-dir", dataDir); printed.url != "https://customcode.example.com" {
		t.Errorf("URL = %s; want the stored one", printed.url)
	}
}

func TestEnrollCommandNamesTheMachineAfterTheHostUnlessGivenAndReusesAMachineOfThatName(t *testing.T) {
	dataDir := withoutNetworkSettings(t)
	hostname, err := os.Hostname()
	if err != nil {
		t.Fatal(err)
	}
	running := startServer(t, "--data-dir", dataDir, "--port", "0")

	unnamed := printEnrollCommand(t, "--data-dir", dataDir)
	first := printEnrollCommand(t, "--data-dir", dataDir, "--name", "laptop")
	again := printEnrollCommand(t, "--data-dir", dataDir, "--name", "laptop")

	if enrolled := enrollOver(t, running, unnamed.token); enrolled.status != 201 || enrolled.name != hostname {
		t.Errorf("without --name = %+v; want a Machine named after the host", enrolled)
	}
	for _, printed := range []printedEnrollCommand{first, again} {
		if enrolled := enrollOver(t, running, printed.token); enrolled.status != 201 || enrolled.name != "laptop" {
			t.Errorf("--name laptop = %+v; want 201 for the Machine laptop both times", enrolled)
		}
	}
}

func TestEnrollCommandRefusesUnusableSettings(t *testing.T) {
	dataDir := withoutNetworkSettings(t)
	for name, test := range map[string]struct {
		args       []string
		wantStderr string
	}{
		"no data directory": {nil, "customcode enroll-command: no data directory given: pass --data-dir or set CUSTOMCODE_DATA_DIR\n"},
		"empty name":        {[]string{"--data-dir", dataDir, "--name", ""}, "customcode enroll-command: no Machine name given: pass --name\n"},
	} {
		t.Run(name, func(t *testing.T) {
			exitCode, stdout, stderr := runServer(t, append([]string{"enroll-command"}, test.args...)...)

			if exitCode != 2 || stdout != "" || stderr != test.wantStderr {
				t.Errorf("exit code = %d, stdout = %q, stderr = %q; want 2 and %q", exitCode, stdout, stderr, test.wantStderr)
			}
		})
	}
}

func storeURL(t *testing.T, dataDir, url string) {
	t.Helper()
	opened, err := store.Open(context.Background(), dataDir)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer func() { _ = opened.Close() }()
	if err := opened.SetSetting(context.Background(), store.SettingURL, url); err != nil {
		t.Fatalf("store the URL: %v", err)
	}
}
