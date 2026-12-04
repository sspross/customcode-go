package servercli_test

import (
	"context"
	"crypto/tls"
	"io"
	"net/http"
	"net/http/httptrace"
	"strings"
	"testing"
	"time"

	"github.com/sspross/customcode-go/internal/tlsfiles/tlsfilestest"
)

type httpsAnswer struct {
	status           int
	body             string
	serialNumber     int64
	reusedConnection bool
}

func newHTTPSClient(t *testing.T) *http.Client {
	t.Helper()
	transport := &http.Transport{TLSClientConfig: &tls.Config{InsecureSkipVerify: true}}
	t.Cleanup(transport.CloseIdleConnections)
	return &http.Client{Transport: transport}
}

func getOverHTTPS(t *testing.T, client *http.Client, running runningServer, path string) httpsAnswer {
	t.Helper()
	answer := httpsAnswer{}
	trace := &httptrace.ClientTrace{GotConn: func(got httptrace.GotConnInfo) { answer.reusedConnection = got.Reused }}
	request, err := http.NewRequestWithContext(httptrace.WithClientTrace(context.Background(), trace),
		"GET", "https://"+running.boundAddress+path, http.NoBody)
	if err != nil {
		t.Fatalf("request: %v", err)
	}
	response, err := client.Do(request)
	if err != nil {
		t.Fatalf("GET %s over https: %v", path, err)
	}
	body, _ := io.ReadAll(response.Body)
	_ = response.Body.Close()
	answer.status, answer.body = response.StatusCode, string(body)
	answer.serialNumber = response.TLS.PeerCertificates[0].SerialNumber.Int64()
	return answer
}

func withoutTLSSettings(t *testing.T) string {
	t.Helper()
	t.Setenv("CUSTOMCODE_TLS_CERT", "")
	t.Setenv("CUSTOMCODE_TLS_KEY", "")
	return withoutNetworkSettings(t)
}

func waitForStderr(t *testing.T, running runningServer, want string) {
	t.Helper()
	deadline := time.Now().Add(waitSeconds * time.Second)
	for time.Now().Before(deadline) {
		if strings.Contains(running.stderr.String(), want) {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("stderr lacks %q:\n%s", want, running.stderr.String())
}

func TestServeAnswersOverHTTPSWithThePairFromTheFlags(t *testing.T) {
	dataDir := withoutTLSSettings(t)
	files := tlsfilestest.NewPairFiles(t)
	files.ReplaceBoth(t, tlsfilestest.NewPEMPair(t, 1))

	running := startServer(t, "--data-dir", dataDir, "--port", "0",
		"--tls-cert", files.CertificateFile, "--tls-key", files.KeyFile)

	got := getOverHTTPS(t, newHTTPSClient(t), running, "/healthz")
	if got.status != 200 || got.body != "ok\n" || got.serialNumber != 1 {
		t.Fatalf("answer = %+v; want 200, %q and serial number 1", got, "ok\n")
	}
}

func TestServeTakesThePairFromTheEnvironment(t *testing.T) {
	dataDir := withoutTLSSettings(t)
	files := tlsfilestest.NewPairFiles(t)
	files.ReplaceBoth(t, tlsfilestest.NewPEMPair(t, 7))
	t.Setenv("CUSTOMCODE_TLS_CERT", files.CertificateFile)
	t.Setenv("CUSTOMCODE_TLS_KEY", files.KeyFile)

	running := startServer(t, "--data-dir", dataDir, "--port", "0")

	if got := getOverHTTPS(t, newHTTPSClient(t), running, "/healthz"); got.serialNumber != 7 {
		t.Fatalf("answer = %+v; want serial number 7", got)
	}
}

func TestServePicksUpAReplacedPairWithoutARestartAndKeepsOpenConnections(t *testing.T) {
	dataDir := withoutTLSSettings(t)
	files := tlsfilestest.NewPairFiles(t)
	files.ReplaceBoth(t, tlsfilestest.NewPEMPair(t, 1))
	running := startServer(t, "--data-dir", dataDir, "--port", "0",
		"--tls-cert", files.CertificateFile, "--tls-key", files.KeyFile)
	connectedBefore := newHTTPSClient(t)
	if got := getOverHTTPS(t, connectedBefore, running, "/healthz"); got.serialNumber != 1 {
		t.Fatalf("answer = %+v; want serial number 1", got)
	}

	files.ReplaceBoth(t, tlsfilestest.NewPEMPair(t, 2))

	if got := getOverHTTPS(t, newHTTPSClient(t), running, "/healthz"); got.status != 200 || got.serialNumber != 2 {
		t.Fatalf("new connection: answer = %+v; want 200 and serial number 2", got)
	}
	kept := getOverHTTPS(t, connectedBefore, running, "/healthz")
	if kept.status != 200 || !kept.reusedConnection || kept.serialNumber != 1 {
		t.Fatalf("connection from before the change: answer = %+v; want 200 on the reused connection with serial number 1", kept)
	}
}

func TestServeKeepsTheLastGoodPairAndLogsWhenTheNewOneDoesNotMatch(t *testing.T) {
	dataDir := withoutTLSSettings(t)
	files := tlsfilestest.NewPairFiles(t)
	files.ReplaceBoth(t, tlsfilestest.NewPEMPair(t, 1))
	running := startServer(t, "--data-dir", dataDir, "--port", "0",
		"--tls-cert", files.CertificateFile, "--tls-key", files.KeyFile)

	tlsfilestest.ReplaceByRename(t, files.CertificateFile, tlsfilestest.NewPEMPair(t, 2).Certificate)

	if got := getOverHTTPS(t, newHTTPSClient(t), running, "/healthz"); got.status != 200 || got.serialNumber != 1 {
		t.Fatalf("answer = %+v; want 200 and serial number 1", got)
	}
	waitForStderr(t, running, "certificate files changed but could not be loaded, still serving the earlier certificate")
}

func TestServeStopsWithAClearErrorWhenACertificateFileIsMissing(t *testing.T) {
	dataDir := withoutTLSSettings(t)
	files := tlsfilestest.NewPairFiles(t)

	exitCode, stdout, stderr := serveUntilStopped(t, "--data-dir", dataDir,
		"--tls-cert", files.CertificateFile, "--tls-key", files.KeyFile)

	if exitCode != 1 {
		t.Fatalf("exit code = %d; want 1", exitCode)
	}
	if want := "customcode serve: certificate file " + files.CertificateFile + ": "; !strings.Contains(stderr, want) ||
		!strings.Contains(stderr, "no such file or directory") {
		t.Fatalf("stderr = %q; want it to start with %q and name the missing file", stderr, want)
	}
	if strings.Contains(stdout, "listening on") {
		t.Fatalf("stdout = %q; want no listener", stdout)
	}
}

func TestServeRefusesACertificateFileWithoutAKeyFileAndTheReverse(t *testing.T) {
	dataDir := withoutTLSSettings(t)
	files := tlsfilestest.NewPairFiles(t)
	files.ReplaceBoth(t, tlsfilestest.NewPEMPair(t, 1))

	for _, lone := range [][]string{
		{"--tls-cert", files.CertificateFile},
		{"--tls-key", files.KeyFile},
	} {
		exitCode, _, stderr := serveUntilStopped(t, append([]string{"--data-dir", dataDir}, lone...)...)

		want := "customcode serve: --tls-cert and --tls-key are given together or not at all\n"
		if exitCode != 2 || stderr != want {
			t.Errorf("%v: exit code = %d, stderr = %q; want 2 and %q", lone, exitCode, stderr, want)
		}
	}
}

func TestServeWithoutCertificateFilesAnswersOverPlainHTTP(t *testing.T) {
	dataDir := withoutTLSSettings(t)

	running := startServer(t, "--data-dir", dataDir, "--port", "0")

	response, err := http.Get("http://" + running.boundAddress + "/healthz")
	if err != nil {
		t.Fatalf("GET /healthz: %v", err)
	}
	_ = response.Body.Close()
	if response.StatusCode != 200 {
		t.Fatalf("status = %d; want 200", response.StatusCode)
	}
}

func TestServeNamesTheCertificateSettingsInItsUsage(t *testing.T) {
	withoutTLSSettings(t)

	_, _, stderr := runServer(t, "serve", "--help")

	for _, want := range []string{
		"certificate file (PEM, the full chain) to serve https from; reloaded when it changes; unset means plain http (CUSTOMCODE_TLS_CERT)",
		"key file (PEM) belonging to the certificate file (CUSTOMCODE_TLS_KEY)",
	} {
		if !strings.Contains(stderr, want) {
			t.Errorf("usage lacks %q:\n%s", want, stderr)
		}
	}
}
