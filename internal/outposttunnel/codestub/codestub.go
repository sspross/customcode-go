package codestub

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const (
	BinaryName               = "code"
	toolsPath                = "/usr/bin:/bin"
	DeviceCode               = "ABCD-1234"
	VerificationURL          = "https://github.com/login/device"
	LoginError               = "login failed: github refused the device code"
	InstallError             = "service install failed: systemctl --user is not available"
	UninstallError           = "service uninstall failed: no such unit"
	dataDirFlag              = "--cli-data-dir"
	serviceMarkerName        = "code-stub-service"
	tunnelMarkerName         = "code-stub-tunnel"
	loginMarkerName          = "code-stub-login"
	disconnectedMarkerName   = "code-stub-disconnected"
	loginApprovalName        = "code-stub-login-approved"
	executableFileMode       = 0o755
	markerFileMode           = 0o600
	markerDirectoryMode      = 0o755
	unexpectedUsageExitCode  = "64"
	loginPromptLine          = `echo "To grant access to the server, please log into ` + VerificationURL + ` and use code ` + DeviceCode + `"`
	approvalPollSleepSeconds = "0.05"
)

type Outcome string

const (
	Succeeds           Outcome = ""
	Fails              Outcome = "fail"
	Hangs              Outcome = "hang"
	WaitsForApproval   Outcome = "wait"
	PrintsNoStatus     Outcome = "silent"
	hangSleepSeconds           = "3600"
	failureExitCommand         = "exit 1"
)

type Stub struct {
	LogPath   string
	Login     Outcome
	Install   Outcome
	Uninstall Outcome
	Status    Outcome
}

func loginBody(outcome Outcome) string {
	switch outcome {
	case Fails:
		return `echo "` + LoginError + `" >&2
` + failureExitCommand
	case Hangs:
		return loginPromptLine + `
sleep ` + hangSleepSeconds
	case WaitsForApproval:
		return loginPromptLine + `
while [ ! -f "$data/` + loginApprovalName + `" ]; do sleep ` + approvalPollSleepSeconds + `; done
: > "$data/` + loginMarkerName + `"`
	default:
		return loginPromptLine + `
mkdir -p "$data" && : > "$data/` + loginMarkerName + `"`
	}
}

func installBody(outcome Outcome) string {
	if outcome == Fails {
		return `echo "` + InstallError + `" >&2
` + failureExitCommand
	}
	return `name=$(printf '%s\n' "$*" | sed -n 's/.*--name \([^ ]*\).*/\1/p')
mkdir -p "$data"
: > "$data/` + serviceMarkerName + `"
rm -f "$data/` + disconnectedMarkerName + `"
printf '%s' "$name" > "$data/` + tunnelMarkerName + `"`
}

func uninstallBody(outcome Outcome) string {
	if outcome == Fails {
		return `echo "` + UninstallError + `" >&2
` + failureExitCommand
	}
	return `rm -f "$data/` + serviceMarkerName + `"`
}

func statusBody(outcome Outcome) string {
	if outcome == PrintsNoStatus {
		return `echo "no status today"`
	}
	return `if [ -f "$data/` + tunnelMarkerName + `" ] && [ -f "$data/` + disconnectedMarkerName + `" ]; then
  printf '{"tunnel":{"name":"%s","tunnel":"Disconnected","last_fail_reason":"%s"},"service_installed":true}\n' "$(cat "$data/` + tunnelMarkerName + `")" "$(cat "$data/` + disconnectedMarkerName + `")"
elif [ -f "$data/` + tunnelMarkerName + `" ]; then
  printf '{"tunnel":{"name":"%s","tunnel":"Connected"},"service_installed":true}\n' "$(cat "$data/` + tunnelMarkerName + `")"
elif [ -f "$data/` + serviceMarkerName + `" ]; then
  printf '{"tunnel":null,"service_installed":true}\n'
else
  printf '{"tunnel":null,"service_installed":false}\n'
fi`
}

func (stub Stub) Script() string {
	return `#!/bin/sh
PATH=` + toolsPath + `
printf '%s\n' "$*" >> "` + stub.LogPath + `"
if [ "$1" != "` + dataDirFlag + `" ] || [ -z "$2" ]; then
  echo "code stub: expected ` + dataDirFlag + ` <dir> first, got: $*" >&2
  exit ` + unexpectedUsageExitCode + `
fi
if [ -z "$VSCODE_CLI_USE_FILE_KEYCHAIN" ]; then
  echo "code stub: VSCODE_CLI_USE_FILE_KEYCHAIN is not set" >&2
  exit ` + unexpectedUsageExitCode + `
fi
data="$2"
shift 2
case "$*" in
  "tunnel status")
` + statusBody(stub.Status) + `
    ;;
  "tunnel user login --provider github")
` + loginBody(stub.Login) + `
    ;;
  "tunnel service install "*)
` + installBody(stub.Install) + `
    ;;
  "tunnel service uninstall")
` + uninstallBody(stub.Uninstall) + `
    ;;
  "tunnel unregister")
rm -f "$data/` + tunnelMarkerName + `"
    ;;
  "tunnel user logout")
rm -f "$data/` + loginMarkerName + `"
    ;;
  *)
    echo "code stub: unexpected argv: $*" >&2
    exit ` + unexpectedUsageExitCode + `
    ;;
esac
`
}

func (stub Stub) Plant(t testing.TB, binDirectory string) string {
	t.Helper()
	if err := os.MkdirAll(binDirectory, markerDirectoryMode); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(binDirectory, BinaryName)
	if err := os.WriteFile(path, []byte(stub.Script()), executableFileMode); err != nil {
		t.Fatal(err)
	}
	return path
}

func Invocations(t testing.TB, logPath, dataDirectory string) []string {
	t.Helper()
	logged, err := os.ReadFile(logPath)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		t.Fatal(err)
	}
	prefix := dataDirFlag + " " + dataDirectory + " "
	var invocations []string
	for line := range strings.Lines(string(logged)) {
		line = strings.TrimSuffix(line, "\n")
		if !strings.HasPrefix(line, prefix) {
			t.Fatalf("the code stub was called as %q, want it to start with %q", line, prefix)
		}
		invocations = append(invocations, strings.TrimPrefix(line, prefix))
	}
	return invocations
}

func writeMarker(t testing.TB, dataDirectory, name, content string) {
	t.Helper()
	if err := os.MkdirAll(dataDirectory, markerDirectoryMode); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dataDirectory, name), []byte(content), markerFileMode); err != nil {
		t.Fatal(err)
	}
}

func hasMarker(dataDirectory, name string) bool {
	_, err := os.Stat(filepath.Join(dataDirectory, name))
	return err == nil
}

func MarkRunning(t testing.TB, dataDirectory, name string) {
	t.Helper()
	writeMarker(t, dataDirectory, serviceMarkerName, "")
	writeMarker(t, dataDirectory, tunnelMarkerName, name)
}

func MarkServiceWithoutTunnel(t testing.TB, dataDirectory string) {
	t.Helper()
	writeMarker(t, dataDirectory, serviceMarkerName, "")
}

func MarkDisconnected(t testing.TB, dataDirectory, name, reason string) {
	t.Helper()
	MarkRunning(t, dataDirectory, name)
	writeMarker(t, dataDirectory, disconnectedMarkerName, reason)
}

func ApproveLogin(t testing.TB, dataDirectory string) {
	t.Helper()
	writeMarker(t, dataDirectory, loginApprovalName, "")
}

func LoggedIn(dataDirectory string) bool {
	return hasMarker(dataDirectory, loginMarkerName)
}

func ServiceInstalled(dataDirectory string) bool {
	return hasMarker(dataDirectory, serviceMarkerName)
}
