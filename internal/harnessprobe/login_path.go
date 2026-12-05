package harnessprobe

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"os/exec"
	"strings"
	"syscall"
	"time"
)

const (
	shellVariable            = "SHELL"
	pathVariable             = "PATH"
	fallbackShell            = "/bin/sh"
	loginShellTimeoutSeconds = 10
	pipeDrainSeconds         = 1
	markerNonceBytes         = 8
	markerOpening            = "customcode-path-opens-"
	markerClosing            = "customcode-path-closes-"
)

var (
	errNoMarkers       = errors.New("the shell did not print the marked value")
	errValueIsNotAPath = errors.New("the text between the markers is not one PATH value")
)

type LoginShell struct {
	Environment []string
	Timeout     time.Duration
}

type LoginPath struct {
	Path      string
	FromShell bool
	Err       error
}

func ResolveLoginPath(ctx context.Context, shell LoginShell) LoginPath {
	processPath := EnvironmentValue(shell.Environment, pathVariable)
	path, err := askLoginShell(ctx, shell)
	if err != nil {
		return LoginPath{Path: processPath, Err: err}
	}
	return LoginPath{Path: path, FromShell: true}
}

func askLoginShell(ctx context.Context, shell LoginShell) (string, error) {
	timeout := shell.Timeout
	if timeout <= 0 {
		timeout = loginShellTimeoutSeconds * time.Second
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	nonce, err := newNonce()
	if err != nil {
		return "", err
	}
	binary := EnvironmentValue(shell.Environment, shellVariable)
	if binary == "" {
		binary = fallbackShell
	}
	command := exec.CommandContext(ctx, binary, "-l", "-i", "-c", printPathCommand(nonce))
	command.Env = shell.Environment
	command.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	command.Cancel = func() error { return syscall.Kill(-command.Process.Pid, syscall.SIGKILL) }
	command.WaitDelay = pipeDrainSeconds * time.Second
	var printed bytes.Buffer
	command.Stdout = &printed
	runErr := command.Run()
	if command.Process != nil {
		_ = syscall.Kill(-command.Process.Pid, syscall.SIGKILL)
	}
	if ctx.Err() != nil {
		return "", fmt.Errorf("%s -l -i did not answer within %s: %w", binary, timeout, ctx.Err())
	}
	path, err := markedPath(printed.String(), nonce)
	if err != nil {
		return "", errors.Join(fmt.Errorf("%s -l -i: %w", binary, err), runErr)
	}
	return path, nil
}

func newNonce() (string, error) {
	random := make([]byte, markerNonceBytes)
	if _, err := rand.Read(random); err != nil {
		return "", err
	}
	return hex.EncodeToString(random), nil
}

func printPathCommand(nonce string) string {
	half := len(nonce) / 2
	printMarker := func(marker string) string {
		return fmt.Sprintf(`printf '%%s%%s%%s\n' '%s' '%s' '%s'`, marker, nonce[:half], nonce[half:])
	}
	return printMarker(markerOpening) + "; printenv " + pathVariable + "; " + printMarker(markerClosing)
}

func markedPath(printed, nonce string) (string, error) {
	opening := strings.LastIndex(printed, markerOpening+nonce)
	if opening < 0 {
		return "", errNoMarkers
	}
	afterOpening := printed[opening+len(markerOpening+nonce):]
	closing := strings.Index(afterOpening, markerClosing+nonce)
	if closing < 0 {
		return "", errNoMarkers
	}
	value := strings.TrimSpace(afterOpening[:closing])
	if value == "" || strings.ContainsAny(value, "\r\n\x1b") {
		return "", errValueIsNotAPath
	}
	return value, nil
}

func EnvironmentValue(environment []string, name string) string {
	value := ""
	for _, entry := range environment {
		if entryName, entryValue, _ := strings.Cut(entry, "="); entryName == name {
			value = entryValue
		}
	}
	return value
}
