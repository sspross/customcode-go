package repocheck_test

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/sspross/customcode-go/internal/cli"
	"github.com/sspross/customcode-go/internal/outpostpath"
	"github.com/sspross/customcode-go/internal/outpostservice"
	"github.com/sspross/customcode-go/internal/servercli"
	"github.com/sspross/customcode-go/internal/tlsfiles/tlsfilestest"
	"github.com/sspross/customcode-go/internal/workspace"
)

const (
	networkPage              = "docs/network.md"
	machinesPage             = "docs/machines.md"
	upgradingPage            = "docs/upgrading.md"
	codeFence                = "```"
	documentedDataDirFlag    = "--data-dir"
	documentedNodeName       = "<node name>"
	stubNodeName             = "server.example.ts.net"
	documentedServeWait      = 30 * time.Second
	documentedTailscaleReply = "n\n"
	documentedTailscaleStub  = "#!/bin/sh\n" +
		"[ \"$1\" = status ] || exit 1\n" +
		"echo '{\"BackendState\":\"Running\",\"Self\":{\"DNSName\":\"" + stubNodeName + ".\"}}'\n"
)

var (
	userPages                = []string{installPage, networkPage, machinesPage, upgradingPage}
	pagesThatNameNoNetwork   = []string{installPage, machinesPage, upgradingPage}
	networkProductNamed      = regexp.MustCompile(`(?i)tailscale|tailnet|tsnet`)
	serverSettingVariables   = regexp.MustCompile(`^Environment=(CUSTOMCODE_[A-Z_]+)=\S+$`)
	documentedServerPrefixes = []string{
		"sudo -u customcode /usr/local/bin/customcode ",
		"sudo /usr/local/bin/customcode ",
		"docker exec customcode customcode ",
		"./customcode-linux-amd64 ",
	}
	serverSettingsOfTheEnvironment = []string{
		"CUSTOMCODE_DATA_DIR", "CUSTOMCODE_DROP_DIR", "CUSTOMCODE_LISTEN", "CUSTOMCODE_OUTPOST_URL",
		"CUSTOMCODE_PORT", "CUSTOMCODE_TLS_CERT", "CUSTOMCODE_TLS_KEY", "CUSTOMCODE_URL",
	}
	linesOfTheDocumentedTailscaleQuestion = []string{
		"This runs:",
		"tailscale serve --bg http://127.0.0.1:8000",
		"and sets the URL to https://<node name>",
		"Continue? [y/N]",
	}
	exampleOutputLines = []string{
		"setup link: http://localhost:8000/accounts/setup/<token>",
		"[Service]",
	}
)

func pageText(t *testing.T, page string) string {
	t.Helper()
	content, err := os.ReadFile(filepath.Join(repositoryRoot(t), filepath.FromSlash(page)))
	if err != nil {
		t.Fatal(err)
	}
	return string(content)
}

func fencedLines(t *testing.T, page string) []string {
	t.Helper()
	var lines []string
	insideFence := false
	for line := range strings.SplitSeq(pageText(t, page), "\n") {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, codeFence) {
			insideFence = !insideFence
			continue
		}
		if insideFence && trimmed != "" {
			lines = append(lines, trimmed)
		}
	}
	if insideFence {
		t.Fatalf("%s ends inside a code block", page)
	}
	return lines
}

func installScriptFact(t *testing.T, name string) string {
	t.Helper()
	script := pageText(t, "scripts/install.sh")
	found := regexp.MustCompile(`(?m)^` + name + `=(\S+)$`).FindStringSubmatch(script)
	if found == nil {
		t.Fatalf("scripts/install.sh sets no %s", name)
	}
	return found[1]
}

type documentedFacts struct {
	installCommand       string
	pinnedInstallCommand string
	downloadPrefix       string
	releaseFiles         []string
	namesOnAnInstalled   []string
	forwardLine          *regexp.Regexp
	dockerLines          []string
}

func factsBehindTheUserPages(t *testing.T) documentedFacts {
	t.Helper()
	repository := installScriptFact(t, "repository")
	if repository != installRepository {
		t.Fatalf("scripts/install.sh downloads from %s, want %s", repository, installRepository)
	}
	script := pageText(t, "scripts/install.sh")
	for _, needed := range []string{"\t\t--version)\n", `echo "  ssh -L $port:localhost:$port $(id -un)@$(uname -n)"`} {
		if !strings.Contains(script, needed) {
			t.Fatalf("scripts/install.sh no longer holds %q, which the user pages document", needed)
		}
	}
	publish := pageText(t, "scripts/publish-release.sh")
	assets := regexp.MustCompile(`(?s)ASSETS="(.*?)"`).FindStringSubmatch(publish)
	if assets == nil {
		t.Fatal("scripts/publish-release.sh lists no ASSETS")
	}
	unitName := installScriptFact(t, "unit_name")
	unitPath := "/etc/systemd/system/" + unitName
	return documentedFacts{
		installCommand: "curl -fsSL " + repository + "/releases/latest/download/install.sh | sh",
		pinnedInstallCommand: "curl -fsSL " + repository +
			"/releases/download/v<version>/install.sh | sh -s -- --version <version>",
		downloadPrefix: "curl -fsSLO " + repository + "/releases/latest/download/",
		releaseFiles:   strings.Fields(assets[1]),
		namesOnAnInstalled: []string{
			unitName, unitPath, unitPath + ".d",
			installScriptFact(t, "binary_path"), installScriptFact(t, "data_directory"), installScriptFact(t, "service_user"),
		},
		forwardLine: regexp.MustCompile(`^ssh -L 8000:localhost:8000 <user>@server$`),
		dockerLines: []string{
			documentedCommand(t, documentedRunPrefix),
			documentedEnrollCommand,
			"docker rm --force customcode",
			"docker volume rm customcode-data",
			"docker image rm " + documentedImage,
			"docker pull " + documentedImage,
		},
	}
}

func (f documentedFacts) namesOnlyWhatTheInstallScriptMade(line string) bool {
	for _, field := range strings.Fields(line) {
		if strings.Contains(field, "customcode") && !slices.Contains(f.namesOnAnInstalled, field) {
			return false
		}
	}
	return true
}

func withoutServerSettings(t *testing.T) {
	t.Helper()
	for _, variable := range serverSettingsOfTheEnvironment {
		t.Setenv(variable, "")
	}
}

type lockedBuffer struct {
	lock    sync.Mutex
	content bytes.Buffer
}

func (b *lockedBuffer) Write(chunk []byte) (int, error) {
	b.lock.Lock()
	defer b.lock.Unlock()
	return b.content.Write(chunk)
}

func (b *lockedBuffer) String() string {
	b.lock.Lock()
	defer b.lock.Unlock()
	return b.content.String()
}

func withATemporaryDataDirectory(t *testing.T, arguments []string) []string {
	t.Helper()
	dataDirectory := filepath.Join(t.TempDir(), "data")
	position := slices.Index(arguments, documentedDataDirFlag)
	if position < 0 {
		t.Setenv("CUSTOMCODE_DATA_DIR", dataDirectory)
		return arguments
	}
	if position+1 >= len(arguments) {
		t.Fatalf("%q names no data directory", arguments)
	}
	replaced := slices.Clone(arguments)
	replaced[position+1] = dataDirectory
	return replaced
}

func withRealCertificateFiles(t *testing.T, arguments []string) []string {
	t.Helper()
	replaced := slices.Clone(arguments)
	pair := tlsfilestest.NewPairFiles(t)
	pair.ReplaceBoth(t, tlsfilestest.NewPEMPair(t, 1))
	for position, argument := range replaced {
		if position+1 == len(replaced) {
			break
		}
		switch argument {
		case "--tls-cert":
			replaced[position+1] = pair.CertificateFile
		case "--tls-key":
			replaced[position+1] = pair.KeyFile
		}
	}
	return replaced
}

func assertServeStartsWith(t *testing.T, arguments []string) {
	t.Helper()
	ctx, stop := context.WithCancel(t.Context())
	defer stop()
	stdout, stderr := &lockedBuffer{}, &lockedBuffer{}
	exited := make(chan int, 1)
	onAFreePort := append(withRealCertificateFiles(t, arguments), "--port", "0")
	go func() { exited <- servercli.Serve(ctx, onAFreePort, stdout, stderr) }()
	deadline := time.Now().Add(documentedServeWait)
	for !strings.Contains(stdout.String(), "setup link: ") {
		select {
		case exitCode := <-exited:
			t.Fatalf("serve %q exited %d before it listened: %s", arguments, exitCode, stderr.String())
		default:
		}
		if time.Now().After(deadline) {
			t.Fatalf("serve %q printed no setup link within %s: %s", arguments, documentedServeWait, stdout.String())
		}
		time.Sleep(10 * time.Millisecond)
	}
	stop()
	if exitCode := <-exited; exitCode != 0 {
		t.Fatalf("serve %q exited %d when stopped: %s", arguments, exitCode, stderr.String())
	}
}

func assertTheTailscaleCommandAsksAsDocumented(t *testing.T, arguments []string) {
	t.Helper()
	programDirectory := t.TempDir()
	if err := os.WriteFile(filepath.Join(programDirectory, "tailscale"), []byte(documentedTailscaleStub), executableMode); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", programDirectory+string(os.PathListSeparator)+"/usr/bin"+string(os.PathListSeparator)+"/bin")
	var stdout, stderr bytes.Buffer
	exitCode := servercli.Tailscale(t.Context(), arguments, strings.NewReader(documentedTailscaleReply), &stdout, &stderr,
		servercli.ProgramOnPath)
	if exitCode != 0 {
		t.Fatalf("customcode tailscale %q exited %d: %s", arguments, exitCode, stderr.String())
	}
	var shown []string
	for _, line := range linesOfTheDocumentedTailscaleQuestion {
		shown = append(shown, strings.ReplaceAll(line, documentedNodeName, stubNodeName))
	}
	want := shown[0] + "\n  " + shown[1] + "\n" + shown[2] + "\n" + shown[3] + " Nothing changed.\n"
	if stdout.String() != want {
		t.Fatalf("customcode tailscale %q printed %q, the network page shows %q", arguments, stdout.String(), want)
	}
}

func assertTheServerAccepts(t *testing.T, commandLine string) {
	t.Helper()
	withoutServerSettings(t)
	fields := strings.Fields(commandLine)
	subcommand, arguments := fields[0], withATemporaryDataDirectory(t, fields[1:])
	var stdout, stderr bytes.Buffer
	switch subcommand {
	case "serve":
		assertServeStartsWith(t, arguments)
	case "tailscale":
		assertTheTailscaleCommandAsksAsDocumented(t, arguments)
	case "setup-link":
		exitCode := cli.Run("customcode", servercli.Commands(), append([]string{subcommand}, arguments...), &stdout, &stderr)
		if exitCode != 0 || !strings.Contains(stdout.String(), "/accounts/setup/") {
			t.Fatalf("customcode %s exited %d with %q %q, want a setup link", commandLine, exitCode, stdout.String(), stderr.String())
		}
	case "reset-password":
		exitCode := cli.Run("customcode", servercli.Commands(), append([]string{subcommand}, arguments...), &stdout, &stderr)
		if exitCode != 1 || !strings.Contains(stderr.String(), "no account exists yet") {
			t.Fatalf("customcode %s exited %d with %q, want the refusal of a server without an account", commandLine, exitCode, stderr.String())
		}
	case "enroll-command":
		exitCode := cli.Run("customcode", servercli.Commands(), append([]string{subcommand}, arguments...), &stdout, &stderr)
		want := workspace.InstallCommand("http://localhost:8000", "")
		prefix, _, _ := strings.Cut(want, "--token ")
		if exitCode != 0 || !strings.HasPrefix(stdout.String(), prefix+"--token ") {
			t.Fatalf("customcode %s exited %d with %q %q, want an enroll command", commandLine, exitCode, stdout.String(), stderr.String())
		}
	default:
		t.Fatalf("no check runs the documented server command %q", commandLine)
	}
}

func assertChecksumCommandWorks(t *testing.T, commandLine string) {
	t.Helper()
	fields := strings.Fields(commandLine)
	if _, err := exec.LookPath(fields[0]); err != nil {
		t.Skipf("%s is not on PATH", fields[0])
	}
	directory := t.TempDir()
	if err := os.WriteFile(filepath.Join(directory, "customcode-linux-amd64"), []byte("binary\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	sums := "06a7c4d0b9a2fbb3db6e7bb2ab43cb2a0d13b1f43a5d9a0b3ae5a0c2f0f8f7e1  outpost-linux-amd64\n" +
		"5fe1e9c13de7501bc88acac2dc635a66356a0b10e17059599d50cce46fc04594  customcode-linux-amd64\n"
	if err := os.WriteFile(filepath.Join(directory, "SHA256SUMS"), []byte(sums), 0o600); err != nil {
		t.Fatal(err)
	}
	run := func() ([]byte, error) {
		command := exec.Command(fields[0], fields[1:]...)
		command.Dir = directory
		return command.CombinedOutput()
	}
	if output, err := run(); err == nil {
		t.Fatalf("%q accepted a download that does not match its line: %s", commandLine, output)
	}
	if err := os.WriteFile(filepath.Join(directory, "customcode-linux-amd64"), []byte("the release binary\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if output, err := run(); err != nil {
		t.Fatalf("%q beside the one downloaded file of the two listed: %v: %s", commandLine, err, output)
	}
}

func TestTheNetworkProductIsNamedOnTheNetworkPageOnly(t *testing.T) {
	for _, page := range pagesThatNameNoNetwork {
		for number, line := range strings.Split(pageText(t, page), "\n") {
			if networkProductNamed.MatchString(line) {
				t.Errorf("%s:%d names a network product; only %s may: %q", page, number+1, networkPage, line)
			}
		}
	}
	if !networkProductNamed.MatchString(pageText(t, networkPage)) {
		t.Errorf("%s no longer names the recommended way", networkPage)
	}
}

func TestEveryCommandOnTheUserPagesIsOneTheCodeAccepts(t *testing.T) {
	facts := factsBehindTheUserPages(t)
	checked := map[string]bool{}
	for _, page := range userPages {
		for _, line := range fencedLines(t, page) {
			if checked[line] {
				continue
			}
			checked[line] = true
			t.Run(page+": "+line, func(t *testing.T) {
				serverPrefix := slices.IndexFunc(documentedServerPrefixes, func(prefix string) bool { return strings.HasPrefix(line, prefix) })
				setting := serverSettingVariables.FindStringSubmatch(line)
				switch {
				case slices.Contains(facts.dockerLines, line),
					slices.Contains(exampleOutputLines, line),
					slices.Contains(linesOfTheDocumentedTailscaleQuestion, line),
					line == facts.installCommand, line == facts.pinnedInstallCommand,
					facts.forwardLine.MatchString(line):
				case serverPrefix >= 0:
					assertTheServerAccepts(t, strings.TrimPrefix(line, documentedServerPrefixes[serverPrefix]))
				case setting != nil:
					if !slices.Contains(serverSettingsOfTheEnvironment, setting[1]) {
						t.Errorf("%s is no setting of the server", setting[1])
					}
				case line == outpostpath.UninstallCommand, line == outpostservice.ForegroundCommand:
				case line == workspace.InstallCommand("<url>", "<token>"):
				case strings.HasPrefix(line, facts.downloadPrefix):
					if file := strings.TrimPrefix(line, facts.downloadPrefix); !slices.Contains(facts.releaseFiles, file) {
						t.Errorf("%s is no file of a release", file)
					}
				case line == "chmod +x customcode-linux-amd64":
				case line == "sha256sum --ignore-missing -c SHA256SUMS":
					assertChecksumCommandWorks(t, line)
				case strings.HasPrefix(line, "sudo systemctl "), strings.HasPrefix(line, "sudo journalctl "),
					strings.HasPrefix(line, "sudo rm "), strings.HasPrefix(line, "sudo userdel "):
					if !facts.namesOnlyWhatTheInstallScriptMade(line) {
						t.Errorf("the line names something scripts/install.sh does not make: %v", facts.namesOnAnInstalled)
					}
				default:
					t.Errorf("no check knows this documented line; add one before documenting it")
				}
			})
		}
	}
}

func TestEverySettingTheServerReadsFromTheEnvironmentIsKnownToTheUserPagesCheck(t *testing.T) {
	var usage bytes.Buffer
	servercli.Serve(t.Context(), []string{"--help"}, &usage, &usage)
	var read []string
	for _, found := range regexp.MustCompile(`\((CUSTOMCODE_[A-Z_]+)\)`).FindAllStringSubmatch(usage.String(), -1) {
		read = append(read, found[1])
	}
	slices.Sort(read)
	if !slices.Equal(read, serverSettingsOfTheEnvironment) {
		t.Fatalf("serve reads %v, the user pages check clears and accepts %v", read, serverSettingsOfTheEnvironment)
	}
}
