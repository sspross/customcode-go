package outposttunnel_test

import (
	"context"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/sspross/customcode-go/internal/outbound/outboundtest"
	"github.com/sspross/customcode-go/internal/outposttunnel"
	"github.com/sspross/customcode-go/internal/outposttunnel/codestub"
	"github.com/sspross/customcode-go/internal/wire"
)

const (
	reportWaitSeconds = 10
	quietMilliseconds = 300
	tunnelName        = "cc-laptop"
	loginInvocation   = "tunnel user login --provider github"
	installInvocation = "tunnel service install --name cc-laptop --accept-server-license-terms"
	statusInvocation  = "tunnel status"
)

var (
	cleanupInvocations = []string{"tunnel service uninstall", "tunnel unregister", "tunnel user logout"}
	installing         = wire.EditorTunnelStatus{State: wire.EditorTunnelInstalling}
	running            = wire.EditorTunnelStatus{State: wire.EditorTunnelRunning}
	tunnelOff          = wire.EditorTunnelStatus{State: wire.EditorTunnelOff}
	awaitingLogin      = wire.EditorTunnelStatus{State: wire.EditorTunnelAwaitingLogin, DeviceCode: codestub.DeviceCode, VerificationURL: codestub.VerificationURL}
	enable             = wire.EditorTunnel{Action: wire.EditorTunnelEnable, Name: tunnelName}
	restart            = wire.EditorTunnel{Action: wire.EditorTunnelRestart, Name: tunnelName}
	disable            = wire.EditorTunnel{Action: wire.EditorTunnelDisable}
)

type machine struct {
	t            *testing.T
	home         string
	binDirectory string
	logPath      string
	downloads    *microsoft
	probeNow     chan struct{}
	reports      chan wire.Message
	tunnel       *outposttunnel.Tunnel
}

func newMachine(t *testing.T) *machine {
	t.Helper()
	onMachine := &machine{
		t:            t,
		home:         t.TempDir(),
		binDirectory: t.TempDir(),
		logPath:      filepath.Join(t.TempDir(), "code-stub-argv.log"),
		downloads:    &microsoft{redirectTo: redirectLocation},
		probeNow:     make(chan struct{}),
		reports:      make(chan wire.Message, 64),
	}
	onMachine.tunnel = outposttunnel.New(outposttunnel.Options{
		HomeDirectory: onMachine.home,
		Environ: func() []string {
			return []string{"HOME=" + onMachine.home, "PATH=" + onMachine.binDirectory}
		},
		HTTPClient: func() (*http.Client, error) {
			return outboundtest.Client(outpostGate(t), onMachine.downloads.stubs()), nil
		},
		Platform: linuxAMD64,
		Wait: func(ctx context.Context) bool {
			select {
			case <-ctx.Done():
				return false
			case <-onMachine.probeNow:
				return true
			}
		},
	})
	return onMachine
}

func (onMachine *machine) withCodeOnThePath(stub codestub.Stub) *machine {
	stub.LogPath = onMachine.logPath
	stub.Plant(onMachine.t, onMachine.binDirectory)
	return onMachine
}

func (onMachine *machine) whereTheTunnelWasEnabledBefore() *machine {
	onMachine.t.Helper()
	if err := os.MkdirAll(onMachine.dataDirectory(), 0o700); err != nil {
		onMachine.t.Fatal(err)
	}
	return onMachine
}

func (onMachine *machine) dataDirectory() string {
	return outposttunnel.DataDirectory(onMachine.home)
}

func (onMachine *machine) connect() {
	onMachine.t.Helper()
	ctx, disconnect := context.WithCancel(context.Background())
	ended := make(chan struct{})
	go func() {
		defer close(ended)
		onMachine.tunnel.ReportWhileConnected(ctx, func(_ context.Context, message wire.Message) error {
			onMachine.reports <- message
			return nil
		})
	}()
	onMachine.t.Cleanup(func() {
		disconnect()
		<-ended
	})
}

func (onMachine *machine) expectReports(want ...wire.EditorTunnelStatus) {
	onMachine.t.Helper()
	for _, wanted := range want {
		select {
		case got := <-onMachine.reports:
			if got != wire.Message(wanted) {
				onMachine.t.Fatalf("reported %+v, want %+v", got, wanted)
			}
		case <-time.After(reportWaitSeconds * time.Second):
			onMachine.t.Fatalf("no report within %d seconds, want %+v", reportWaitSeconds, wanted)
		}
	}
}

func (onMachine *machine) expectFailure(errorFragment string) {
	onMachine.t.Helper()
	select {
	case got := <-onMachine.reports:
		status, isStatus := got.(wire.EditorTunnelStatus)
		if !isStatus || status.State != wire.EditorTunnelFailed || !strings.Contains(status.Error, errorFragment) {
			onMachine.t.Fatalf("reported %+v, want a failure holding %q", got, errorFragment)
		}
	case <-time.After(reportWaitSeconds * time.Second):
		onMachine.t.Fatalf("no report within %d seconds, want a failure", reportWaitSeconds)
	}
}

func (onMachine *machine) expectNoReport() {
	onMachine.t.Helper()
	select {
	case got := <-onMachine.reports:
		onMachine.t.Fatalf("reported %+v, want nothing", got)
	case <-time.After(quietMilliseconds * time.Millisecond):
	}
}

func (onMachine *machine) probeAgain() {
	onMachine.t.Helper()
	select {
	case onMachine.probeNow <- struct{}{}:
	case <-time.After(reportWaitSeconds * time.Second):
		onMachine.t.Fatal("the connection never waited for its next probe")
	}
}

func (onMachine *machine) expectInvocations(want ...string) {
	onMachine.t.Helper()
	got := codestub.Invocations(onMachine.t, onMachine.logPath, onMachine.dataDirectory())
	if !reflect.DeepEqual(got, want) {
		onMachine.t.Fatalf("code was called with:\n  %s\nwant:\n  %s", strings.Join(got, "\n  "), strings.Join(want, "\n  "))
	}
}

func (onMachine *machine) expectTunnelDirectoriesGone() {
	onMachine.t.Helper()
	for _, directory := range []string{onMachine.dataDirectory(), outposttunnel.CLIDirectory(onMachine.home)} {
		if _, err := os.Lstat(directory); !os.IsNotExist(err) {
			onMachine.t.Errorf("%s is still there (error %v)", directory, err)
		}
	}
}

func TestAConnectingMachineWithoutACLIReportsOffAndStartsNothing(t *testing.T) {
	onMachine := newMachine(t)

	onMachine.connect()

	onMachine.expectReports(tunnelOff)
	onMachine.expectInvocations()
}

func TestAMachineWithACodeCLIWhereTheTunnelWasNeverEnabledReportsOffAndNeverRunsIt(t *testing.T) {
	onMachine := newMachine(t).withCodeOnThePath(codestub.Stub{})

	onMachine.connect()
	onMachine.expectReports(tunnelOff)
	onMachine.probeAgain()
	onMachine.probeAgain()

	onMachine.expectNoReport()
	onMachine.expectInvocations()
}

func TestTheStatusProbeStartsWithEnableAndEndsWithDisable(t *testing.T) {
	onMachine := newMachine(t).withCodeOnThePath(codestub.Stub{})
	onMachine.connect()
	onMachine.expectReports(tunnelOff)

	onMachine.tunnel.Apply(enable)
	onMachine.expectReports(installing, awaitingLogin, running)
	codestub.MarkDisconnected(t, onMachine.dataDirectory(), tunnelName, "token expired")
	onMachine.probeAgain()
	onMachine.expectReports(wire.EditorTunnelStatus{State: wire.EditorTunnelFailed, Error: "the tunnel is not connected to the relay: token expired"})

	onMachine.tunnel.Apply(disable)
	onMachine.expectReports(tunnelOff)
	onMachine.probeAgain()
	onMachine.probeAgain()
	onMachine.expectNoReport()
	onMachine.expectInvocations(append([]string{loginInvocation, installInvocation, statusInvocation}, cleanupInvocations...)...)
}

func TestAConnectingMachineReportsWhatItsTunnelStatusSaysAndLaterOnlyAChange(t *testing.T) {
	onMachine := newMachine(t).withCodeOnThePath(codestub.Stub{})
	codestub.MarkRunning(t, onMachine.dataDirectory(), tunnelName)

	onMachine.connect()
	onMachine.expectReports(running)
	onMachine.probeAgain()
	onMachine.probeAgain()
	onMachine.expectNoReport()

	codestub.MarkDisconnected(t, onMachine.dataDirectory(), tunnelName, "token expired")
	onMachine.probeAgain()
	onMachine.expectReports(wire.EditorTunnelStatus{State: wire.EditorTunnelFailed, Error: "the tunnel is not connected to the relay: token expired"})
}

func TestAStatusThatPrintsNoJSONIsReportedAsFailed(t *testing.T) {
	onMachine := newMachine(t).withCodeOnThePath(codestub.Stub{Status: codestub.PrintsNoStatus}).whereTheTunnelWasEnabledBefore()

	onMachine.connect()

	onMachine.expectReports(wire.EditorTunnelStatus{State: wire.EditorTunnelFailed, Error: "code tunnel status printed no status: no status today"})
}

func TestEnableReportsTheDeviceCodeBeforeTheLoginReturnsAndRunningAfterTheServiceInstall(t *testing.T) {
	onMachine := newMachine(t).withCodeOnThePath(codestub.Stub{Login: codestub.WaitsForApproval})
	onMachine.connect()
	onMachine.expectReports(tunnelOff)

	onMachine.tunnel.Apply(enable)

	onMachine.expectReports(installing, awaitingLogin)
	if codestub.LoggedIn(onMachine.dataDirectory()) || codestub.ServiceInstalled(onMachine.dataDirectory()) {
		t.Fatal("the device code was reported only after the login returned")
	}
	codestub.ApproveLogin(t, onMachine.dataDirectory())
	onMachine.expectReports(running)
	onMachine.expectInvocations(loginInvocation, installInvocation)
	if len(onMachine.downloads.requestedPaths) != 0 {
		t.Errorf("downloaded %v although code is on the PATH", onMachine.downloads.requestedPaths)
	}
	onMachine.probeAgain()
	onMachine.expectNoReport()
}

func TestEnableDownloadsTheCLIThroughTheGateWhenTheMachineHasNone(t *testing.T) {
	onMachine := newMachine(t)
	onMachine.downloads.archive = tarGzipHolding(t, map[string]string{"code": codestub.Stub{LogPath: onMachine.logPath}.Script()})
	onMachine.connect()
	onMachine.expectReports(tunnelOff)

	onMachine.tunnel.Apply(enable)

	onMachine.expectReports(installing, awaitingLogin, running)
	if got := onMachine.downloads.requestedPaths; !reflect.DeepEqual(got, []string{"/latest/cli-linux-x64/stable"}) {
		t.Errorf("requested %v", got)
	}
	onMachine.expectInvocations(loginInvocation, installInvocation)
	if _, found := outposttunnel.FindCLI(onMachine.home, onMachine.binDirectory); !found {
		t.Error("the downloaded CLI is not found afterwards")
	}
}

func TestEnableFailsWithTheReasonWhenTheDownloadIsRefused(t *testing.T) {
	onMachine := newMachine(t)
	onMachine.downloads.redirectTo = "https://cdn.example/code.tar.gz"
	onMachine.connect()
	onMachine.expectReports(tunnelOff)

	onMachine.tunnel.Apply(enable)

	onMachine.expectReports(installing)
	onMachine.expectFailure("address is not on the outbound list")
	onMachine.expectTunnelDirectoriesGone()
}

func TestEnableFailsWithTheOutputOfTheStepThatFailed(t *testing.T) {
	for name, testCase := range map[string]struct {
		stub      codestub.Stub
		want      []wire.EditorTunnelStatus
		wantError string
	}{
		"login":   {codestub.Stub{Login: codestub.Fails}, []wire.EditorTunnelStatus{installing}, "code tunnel user login --provider github exited 1: " + codestub.LoginError},
		"install": {codestub.Stub{Install: codestub.Fails}, []wire.EditorTunnelStatus{installing, awaitingLogin}, "code tunnel service install --name cc-laptop --accept-server-license-terms exited 1: " + codestub.InstallError},
	} {
		t.Run(name, func(t *testing.T) {
			onMachine := newMachine(t).withCodeOnThePath(testCase.stub)

			onMachine.connect()
			onMachine.expectReports(tunnelOff)

			onMachine.tunnel.Apply(enable)

			onMachine.expectReports(testCase.want...)
			onMachine.expectFailure(testCase.wantError)
			onMachine.probeAgain()
			onMachine.probeAgain()
			onMachine.expectNoReport()
		})
	}
}

func TestEnableWithoutATunnelNameFailsBeforeAnyStep(t *testing.T) {
	onMachine := newMachine(t).withCodeOnThePath(codestub.Stub{})
	onMachine.connect()
	onMachine.expectReports(tunnelOff)

	onMachine.tunnel.Apply(wire.EditorTunnel{Action: wire.EditorTunnelEnable})

	onMachine.expectReports(installing)
	onMachine.expectFailure("the server sent no tunnel name")
	onMachine.expectInvocations()
}

func TestALaterFrameAbandonsTheStepInFlightAndOnlyItsOutcomeIsReported(t *testing.T) {
	onMachine := newMachine(t).withCodeOnThePath(codestub.Stub{Login: codestub.Hangs})
	onMachine.connect()
	onMachine.expectReports(tunnelOff)
	onMachine.tunnel.Apply(enable)
	onMachine.expectReports(installing, awaitingLogin)

	onMachine.tunnel.Apply(disable)

	onMachine.expectReports(tunnelOff)
	onMachine.expectInvocations(append([]string{loginInvocation}, cleanupInvocations...)...)
	onMachine.expectNoReport()
}

func TestOnlyTheLatestOfTheFramesThatArriveDuringAStepIsApplied(t *testing.T) {
	onMachine := newMachine(t).withCodeOnThePath(codestub.Stub{Login: codestub.Hangs})
	onMachine.connect()
	onMachine.expectReports(tunnelOff)
	codestub.MarkServiceWithoutTunnel(t, onMachine.dataDirectory())
	gate := outposttunnel.HoldWork(onMachine.home)
	onMachine.tunnel.Apply(enable)
	onMachine.tunnel.Apply(restart)
	onMachine.tunnel.Apply(disable)
	gate()

	onMachine.expectReports(tunnelOff)
	onMachine.expectInvocations(cleanupInvocations...)
	onMachine.expectNoReport()
}

func TestDisableRunsTheCleanupStepsRemovesBothDirectoriesAndReportsOff(t *testing.T) {
	onMachine := newMachine(t)
	codestub.Stub{LogPath: onMachine.logPath}.Plant(t, outposttunnel.CLIDirectory(onMachine.home))
	codestub.MarkRunning(t, onMachine.dataDirectory(), tunnelName)
	onMachine.connect()
	onMachine.expectReports(running)

	onMachine.tunnel.Apply(disable)

	onMachine.expectReports(tunnelOff)
	onMachine.expectInvocations(append([]string{statusInvocation}, cleanupInvocations...)...)
	onMachine.expectTunnelDirectoriesGone()
}

func TestDisableStillRemovesEverythingAndReportsOffWhenACleanupStepFails(t *testing.T) {
	onMachine := newMachine(t).withCodeOnThePath(codestub.Stub{Uninstall: codestub.Fails})
	codestub.MarkRunning(t, onMachine.dataDirectory(), tunnelName)

	onMachine.connect()
	onMachine.expectReports(running)

	onMachine.tunnel.Apply(disable)

	onMachine.expectReports(tunnelOff)
	onMachine.expectTunnelDirectoriesGone()
}

func TestDisableOnAMachineWithoutACLIReportsOff(t *testing.T) {
	onMachine := newMachine(t)
	onMachine.connect()
	onMachine.expectReports(tunnelOff)

	onMachine.tunnel.Apply(disable)

	onMachine.expectReports(tunnelOff)
}

func TestRestartUninstallsAndInstallsTheServiceAgainWithoutALogin(t *testing.T) {
	onMachine := newMachine(t).withCodeOnThePath(codestub.Stub{})
	codestub.MarkDisconnected(t, onMachine.dataDirectory(), tunnelName, "token expired")
	onMachine.connect()
	onMachine.expectFailure("token expired")

	onMachine.tunnel.Apply(restart)

	onMachine.expectReports(installing, running)
	onMachine.expectInvocations(statusInvocation, "tunnel service uninstall", installInvocation)
}

func TestRestartInstallsTheServiceEvenWhenTheUninstallFails(t *testing.T) {
	onMachine := newMachine(t).withCodeOnThePath(codestub.Stub{Uninstall: codestub.Fails})
	onMachine.connect()
	onMachine.expectReports(tunnelOff)

	onMachine.tunnel.Apply(restart)

	onMachine.expectReports(installing, running)
}

func TestRestartOnAMachineWithoutACLIFailsAndDownloadsNothing(t *testing.T) {
	onMachine := newMachine(t)
	onMachine.connect()
	onMachine.expectReports(tunnelOff)

	onMachine.tunnel.Apply(restart)

	onMachine.expectReports(installing)
	onMachine.expectFailure("no VS Code CLI on this Machine: disable and enable the tunnel")
	if len(onMachine.downloads.requestedPaths) != 0 {
		t.Errorf("downloaded %v", onMachine.downloads.requestedPaths)
	}
}

func TestAnUnknownActionIsIgnored(t *testing.T) {
	onMachine := newMachine(t).withCodeOnThePath(codestub.Stub{})
	onMachine.connect()
	onMachine.expectReports(tunnelOff)

	onMachine.tunnel.Apply(wire.EditorTunnel{Action: "pause", Name: tunnelName})

	onMachine.expectNoReport()
	onMachine.expectInvocations()
}

func TestAConnectionMadeWhileAnEnableIsInFlightGetsTheRememberedStateWithoutAProbe(t *testing.T) {
	onMachine := newMachine(t).withCodeOnThePath(codestub.Stub{Login: codestub.WaitsForApproval})
	onMachine.connect()
	onMachine.expectReports(tunnelOff)
	onMachine.tunnel.Apply(enable)
	onMachine.expectReports(installing, awaitingLogin)

	onMachine.connect()

	onMachine.expectReports(awaitingLogin)
	onMachine.expectInvocations(loginInvocation)
	codestub.ApproveLogin(t, onMachine.dataDirectory())
	onMachine.expectReports(running)
}

func TestARememberedFailureIsKeptUntilAProbeFindsTheTunnelRunning(t *testing.T) {
	onMachine := newMachine(t).withCodeOnThePath(codestub.Stub{Install: codestub.Fails})
	onMachine.connect()
	onMachine.expectReports(tunnelOff)
	onMachine.tunnel.Apply(enable)
	onMachine.expectReports(installing, awaitingLogin)
	onMachine.expectFailure(codestub.InstallError)

	onMachine.probeAgain()
	onMachine.probeAgain()
	onMachine.expectNoReport()

	codestub.MarkRunning(t, onMachine.dataDirectory(), tunnelName)
	onMachine.probeAgain()
	onMachine.expectReports(running)
}

func TestClosingTheTunnelEndsALoginInFlightAndStartsNoLaterStep(t *testing.T) {
	onMachine := newMachine(t).withCodeOnThePath(codestub.Stub{Login: codestub.WaitsForApproval})
	onMachine.connect()
	onMachine.expectReports(tunnelOff)
	onMachine.tunnel.Apply(enable)
	onMachine.expectReports(installing, awaitingLogin)

	closed := make(chan struct{})
	go func() {
		defer close(closed)
		onMachine.tunnel.Close()
	}()
	select {
	case <-closed:
	case <-time.After(reportWaitSeconds * time.Second):
		t.Fatal("the tunnel was not closed while its login waited; the login would run until its own timeout")
	}

	codestub.ApproveLogin(t, onMachine.dataDirectory())
	onMachine.tunnel.Apply(restart)
	onMachine.expectNoReport()
	onMachine.expectInvocations(loginInvocation)
}
