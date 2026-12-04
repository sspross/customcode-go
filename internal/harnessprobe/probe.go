package harnessprobe

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/sspross/customcode-go/internal/harness"
	"github.com/sspross/customcode-go/internal/wire"
)

const (
	githubCLI           = "gh"
	versionFlag         = "--version"
	probeTimeoutSeconds = 3
	executableBits      = 0o111
)

var versionNumber = regexp.MustCompile(`\d+\.\d+\.\d+`)

type Probing struct {
	Path        string
	Environment []string
	Timeout     time.Duration
}

func Probe(ctx context.Context, probing Probing) wire.Tools {
	if probing.Timeout <= 0 {
		probing.Timeout = probeTimeoutSeconds * time.Second
	}
	probing.Environment = withPath(probing.Environment, probing.Path)
	var tools wire.Tools
	probes := map[*(*string)][]string{
		&tools.Claude:   harness.ClaudeCode.ProbeArgv(),
		&tools.Pi:       harness.Pi.ProbeArgv(),
		&tools.Opencode: harness.Opencode.ProbeArgv(),
		&tools.Codex:    harness.Codex.ProbeArgv(),
		&tools.Agy:      harness.Antigravity.ProbeArgv(),
		&tools.GH:       {githubCLI, versionFlag},
	}
	var running sync.WaitGroup
	for field, argv := range probes {
		running.Go(func() { *field = probing.versionOf(ctx, argv) })
	}
	running.Wait()
	return tools
}

func (probing Probing) versionOf(ctx context.Context, argv []string) *string {
	binary, found := lookUp(argv[0], probing.Path)
	if !found {
		return nil
	}
	ctx, cancel := context.WithTimeout(ctx, probing.Timeout)
	defer cancel()
	command := exec.CommandContext(ctx, binary, argv[1:]...)
	command.Env = probing.Environment
	command.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	command.Cancel = func() error { return syscall.Kill(-command.Process.Pid, syscall.SIGKILL) }
	command.WaitDelay = pipeDrainSeconds * time.Second
	var printed bytes.Buffer
	command.Stdout = &printed
	command.Stderr = &printed
	_ = command.Run()
	if ctx.Err() != nil {
		return nil
	}
	version := versionNumber.FindString(printed.String())
	if version == "" {
		return nil
	}
	return &version
}

func lookUp(binary, path string) (string, bool) {
	for _, directory := range filepath.SplitList(path) {
		if !filepath.IsAbs(directory) {
			continue
		}
		candidate := filepath.Join(directory, binary)
		if info, err := os.Stat(candidate); err == nil && info.Mode().IsRegular() && info.Mode().Perm()&executableBits != 0 {
			return candidate, true
		}
	}
	return "", false
}

func withPath(environment []string, path string) []string {
	replaced := make([]string, 0, len(environment)+1)
	for _, entry := range environment {
		if name, _, _ := strings.Cut(entry, "="); name != pathVariable {
			replaced = append(replaced, entry)
		}
	}
	return append(replaced, pathVariable+"="+path)
}
