package servercli

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strconv"
	"strings"

	"github.com/sspross/customcode-go/internal/cli"
	"github.com/sspross/customcode-go/internal/httpserver"
	"github.com/sspross/customcode-go/internal/setting"
	"github.com/sspross/customcode-go/internal/store"
)

const (
	tailscaleCommandName  = "tailscale"
	tailscaleProgramName  = "tailscale"
	tailscaleRunningState = "Running"
	loopbackProxyTarget   = "http://127.0.0.1:"
)

var yesSetting = setting.Setting{Flag: "yes", Switch: true, Help: "run the shown line without asking"}

var errTailscaleNotFound = errors.New(tailscaleProgramName + " was not found on PATH")

type ExternalProgram func(ctx context.Context, argv []string) (stdout []byte, err error)

type tailscaleStatus struct {
	BackendState string `json:"BackendState"`
	Self         struct {
		DNSName string `json:"DNSName"`
	} `json:"Self"`
}

func tailscaleCommand() cli.Command {
	return cli.Command{
		Name:     tailscaleCommandName,
		Summary:  "show the tailscale serve line, run it when confirmed and set the URL to this node's https name",
		Settings: []setting.Setting{dataDirSetting, portSetting, yesSetting},
		Run: func(args []string, stdout, stderr io.Writer) int {
			return Tailscale(context.Background(), args, os.Stdin, stdout, stderr, ProgramOnPath)
		},
	}
}

func ProgramOnPath(ctx context.Context, argv []string) ([]byte, error) {
	stdout, err := exec.CommandContext(ctx, argv[0], argv[1:]...).Output()
	var exited *exec.ExitError
	if errors.As(err, &exited) {
		return stdout, fmt.Errorf("%w: %s", err, strings.TrimSpace(string(exited.Stderr)))
	}
	return stdout, err
}

func Tailscale(ctx context.Context, args []string, stdin io.Reader, stdout, stderr io.Writer, run ExternalProgram) int {
	failed := func(err error, exitCode int) int {
		_, _ = fmt.Fprintf(stderr, "customcode %s: %s\n", tailscaleCommandName, firstLine(err.Error()))
		return exitCode
	}
	flags := tailscaleCommand().Flags(programName, stderr)
	if err := flags.Parse(args); err != nil {
		return usageExitCode
	}
	dataDir, port := flags.String(dataDirSetting), flags.String(portSetting)
	if dataDir == "" {
		return failed(errNoDataDir, usageExitCode)
	}
	serverPort, err := parsePort(port)
	if err != nil || serverPort == 0 {
		return failed(fmt.Errorf("port %q: want the port the server listens on, from 1 to %d", port, maxPort), usageExitCode)
	}
	opened, err := store.Open(ctx, dataDir)
	if err != nil {
		return failed(err, failureExitCode)
	}
	defer func() { _ = opened.Close() }()
	nodeURL, err := tailscaleNodeURL(ctx, run)
	if err != nil {
		return failed(err, failureExitCode)
	}
	serveLine := []string{tailscaleProgramName, "serve", "--bg", loopbackProxyTarget + strconv.Itoa(serverPort)}
	_, _ = fmt.Fprintf(stdout, "This runs:\n  %s\nand sets the URL to %s\n", strings.Join(serveLine, " "), nodeURL)
	if !flags.Bool(yesSetting) && !answeredYes(stdin, stdout) {
		_, _ = fmt.Fprintln(stdout, "Nothing changed.")
		return 0
	}
	output, err := run(ctx, serveLine)
	_, _ = stdout.Write(output)
	if err != nil {
		return failed(fmt.Errorf("%s serve failed: %w", tailscaleProgramName, err), failureExitCode)
	}
	if err := opened.SetSetting(ctx, store.SettingURL, nodeURL); err != nil {
		return failed(err, failureExitCode)
	}
	_, _ = fmt.Fprintf(stdout, "URL set to %s; restart the server to use it\n", nodeURL)
	return 0
}

func tailscaleNodeURL(ctx context.Context, run ExternalProgram) (string, error) {
	output, err := run(ctx, []string{tailscaleProgramName, "status", "--json"})
	if errors.Is(err, exec.ErrNotFound) {
		return "", errTailscaleNotFound
	}
	if err != nil {
		return "", fmt.Errorf("%s status failed: %w", tailscaleProgramName, err)
	}
	var status tailscaleStatus
	if err := json.Unmarshal(output, &status); err != nil {
		return "", fmt.Errorf("%s status printed no usable JSON: %w", tailscaleProgramName, err)
	}
	nodeName := strings.TrimSuffix(status.Self.DNSName, ".")
	if status.BackendState != tailscaleRunningState || nodeName == "" {
		return "", fmt.Errorf("%s is not logged in (state %s), run %s up first",
			tailscaleProgramName, status.BackendState, tailscaleProgramName)
	}
	return httpserver.CanonicalURL("https://" + nodeName)
}

func answeredYes(stdin io.Reader, stdout io.Writer) bool {
	_, _ = fmt.Fprint(stdout, "Continue? [y/N] ")
	answer, _ := bufio.NewReader(stdin).ReadString('\n')
	switch strings.ToLower(strings.TrimSpace(answer)) {
	case "y", "yes":
		return true
	}
	return false
}

func firstLine(text string) string {
	line, _, _ := strings.Cut(text, "\n")
	return line
}
