package servercli

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"sync"
	"time"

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

	TailscaleServeWaitSeconds   = 120
	killedProgramPipeWaitSecond = 1
)

var yesSetting = setting.Setting{Flag: "yes", Switch: true, Help: "run the shown line without asking"}

var errTailscaleNotFound = errors.New(tailscaleProgramName + " was not found on PATH")

var errServeDidNotFinish = errors.New("did not finish")

type ExternalProgram func(ctx context.Context, argv []string, live io.Writer) (stdout []byte, err error)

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

func ProgramOnPath(ctx context.Context, argv []string, live io.Writer) ([]byte, error) {
	var captured, complaints bytes.Buffer
	command := exec.CommandContext(ctx, argv[0], argv[1:]...)
	command.WaitDelay = killedProgramPipeWaitSecond * time.Second
	command.Stdout, command.Stderr = &captured, &complaints
	if live != nil {
		shown := &lockedWriter{to: live}
		command.Stdout, command.Stderr = io.MultiWriter(&captured, shown), io.MultiWriter(&complaints, shown)
	}
	err := command.Run()
	var exited *exec.ExitError
	if errors.As(err, &exited) {
		return captured.Bytes(), fmt.Errorf("%w: %s", err, strings.TrimSpace(complaints.String()))
	}
	return captured.Bytes(), err
}

type lockedWriter struct {
	mu sync.Mutex
	to io.Writer
}

func (w *lockedWriter) Write(output []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.to.Write(output)
}

func Tailscale(ctx context.Context, args []string, stdin io.Reader, stdout, stderr io.Writer, run ExternalProgram) int {
	return TailscaleWithin(ctx, args, stdin, stdout, stderr, run, TailscaleServeWaitSeconds*time.Second)
}

func TailscaleWithin(
	ctx context.Context, args []string, stdin io.Reader, stdout, stderr io.Writer, run ExternalProgram, serveWait time.Duration,
) int {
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
	if err := serveWithin(ctx, run, serveLine, stdout, serveWait); err != nil {
		if errors.Is(err, errServeDidNotFinish) {
			_, _ = fmt.Fprintf(stderr, "customcode %s: %s serve did not finish within %d seconds and was stopped; the URL was not set.\n"+
				"If it printed a link above, open it, allow what it asks for, and run this command again.\n",
				tailscaleCommandName, tailscaleProgramName, int(serveWait.Seconds()))
			return failureExitCode
		}
		return failed(fmt.Errorf("%s serve failed: %w", tailscaleProgramName, err), failureExitCode)
	}
	if err := opened.SetSetting(ctx, store.SettingURL, nodeURL); err != nil {
		return failed(err, failureExitCode)
	}
	_, _ = fmt.Fprintf(stdout, "URL set to %s; restart the server to use it\n", nodeURL)
	return 0
}

func serveWithin(ctx context.Context, run ExternalProgram, serveLine []string, live io.Writer, wait time.Duration) error {
	bounded, cancel := context.WithTimeout(ctx, wait)
	defer cancel()
	_, err := run(bounded, serveLine, live)
	if err != nil && ctx.Err() == nil && errors.Is(bounded.Err(), context.DeadlineExceeded) {
		return errServeDidNotFinish
	}
	return err
}

func tailscaleNodeURL(ctx context.Context, run ExternalProgram) (string, error) {
	output, err := run(ctx, []string{tailscaleProgramName, "status", "--json"}, nil)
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
