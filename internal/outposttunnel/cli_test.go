package outposttunnel_test

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"context"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sspross/customcode-go/internal/outbound"
	"github.com/sspross/customcode-go/internal/outbound/outboundtest"
	"github.com/sspross/customcode-go/internal/outposttunnel"
)

const (
	downloadHost     = "update.code.visualstudio.com"
	redirectHost     = "vscode.download.prss.microsoft.com"
	redirectLocation = "https://" + redirectHost + "/dbazure/download/stable/abc/vscode_cli_linux_x64_cli.tar.gz"
	downloadedBinary = "#!/bin/sh\necho downloaded\n"
)

var linuxAMD64 = outposttunnel.Platform{OS: "linux", Arch: "amd64"}

func outpostGate(t *testing.T) *outbound.Gate {
	t.Helper()
	gate, err := outbound.NewGate(outbound.Outpost)
	if err != nil {
		t.Fatal(err)
	}
	return gate
}

func tarGzipHolding(t *testing.T, members map[string]string) []byte {
	t.Helper()
	var archive bytes.Buffer
	compressed := gzip.NewWriter(&archive)
	bundle := tar.NewWriter(compressed)
	for name, content := range members {
		if err := bundle.WriteHeader(&tar.Header{Name: name, Mode: 0o755, Size: int64(len(content))}); err != nil {
			t.Fatal(err)
		}
		if _, err := bundle.Write([]byte(content)); err != nil {
			t.Fatal(err)
		}
	}
	if err := errors.Join(bundle.Close(), compressed.Close()); err != nil {
		t.Fatal(err)
	}
	return archive.Bytes()
}

func zipHolding(t *testing.T, members map[string]string) []byte {
	t.Helper()
	var archive bytes.Buffer
	bundle := zip.NewWriter(&archive)
	for name, content := range members {
		member, err := bundle.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := member.Write([]byte(content)); err != nil {
			t.Fatal(err)
		}
	}
	if err := bundle.Close(); err != nil {
		t.Fatal(err)
	}
	return archive.Bytes()
}

type microsoft struct {
	requestedPaths []string
	redirectTo     string
	archive        []byte
	archiveStatus  int
}

func (hosts *microsoft) stubs() outboundtest.Hosts {
	return outboundtest.Hosts{
		downloadHost: http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
			hosts.requestedPaths = append(hosts.requestedPaths, request.URL.Path)
			http.Redirect(writer, request, hosts.redirectTo, http.StatusFound)
		}),
		redirectHost: http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
			if hosts.archiveStatus != 0 {
				writer.WriteHeader(hosts.archiveStatus)
			}
			_, _ = writer.Write(hosts.archive)
		}),
	}
}

func downloadFrom(t *testing.T, hosts *microsoft, platform outposttunnel.Platform) (home string, cliPath string, err error) {
	t.Helper()
	home = t.TempDir()
	cliPath, err = outposttunnel.DownloadCLI(context.Background(), outboundtest.Client(outpostGate(t), hosts.stubs()), platform, home)
	return home, cliPath, err
}

func TestTheDownloadHostAndItsRedirectTargetAreOnTheOutboundListOfTheOutpost(t *testing.T) {
	gate := outpostGate(t)
	for _, host := range []string{downloadHost, redirectHost} {
		if err := gate.Check(host + ":443"); err != nil {
			t.Errorf("the Outpost's gate refuses %s: %v", host, err)
		}
	}
}

func TestDownloadFollowsTheRedirectAndInstallsTheCodeBinaryOfATarGzip(t *testing.T) {
	hosts := &microsoft{redirectTo: redirectLocation, archive: tarGzipHolding(t, map[string]string{"code": downloadedBinary})}

	home, cliPath, err := downloadFrom(t, hosts, linuxAMD64)
	if err != nil {
		t.Fatal(err)
	}
	if want := filepath.Join(home, ".customcode", "outpost", "vscode-cli", "code"); cliPath != want {
		t.Errorf("installed at %s, want %s", cliPath, want)
	}
	if got := hosts.requestedPaths; len(got) != 1 || got[0] != "/latest/cli-linux-x64/stable" {
		t.Errorf("requested %v, want the one build of this platform", got)
	}
	content, err := os.ReadFile(cliPath)
	if err != nil || string(content) != downloadedBinary {
		t.Errorf("binary holds %q (%v)", content, err)
	}
	info, err := os.Stat(cliPath)
	if err != nil || info.Mode().Perm()&0o100 == 0 {
		t.Errorf("the binary is not executable: %v, %v", info, err)
	}
	entries, _ := os.ReadDir(filepath.Dir(cliPath))
	if len(entries) != 1 {
		t.Errorf("the CLI directory holds %d entries, want the binary alone", len(entries))
	}
}

func TestDownloadInstallsTheCodeBinaryOfAZipOnMacOS(t *testing.T) {
	hosts := &microsoft{redirectTo: redirectLocation, archive: zipHolding(t, map[string]string{"code": downloadedBinary})}

	_, cliPath, err := downloadFrom(t, hosts, outposttunnel.Platform{OS: "darwin", Arch: "arm64"})
	if err != nil {
		t.Fatal(err)
	}
	if got := hosts.requestedPaths; len(got) != 1 || got[0] != "/latest/cli-darwin-arm64/stable" {
		t.Errorf("requested %v", got)
	}
	if content, _ := os.ReadFile(cliPath); string(content) != downloadedBinary {
		t.Errorf("binary holds %q", content)
	}
}

func TestARedirectToAHostThatIsNotListedIsRefusedAndInstallsNothing(t *testing.T) {
	hosts := &microsoft{redirectTo: "https://cdn.example/code.tar.gz", archive: tarGzipHolding(t, map[string]string{"code": downloadedBinary})}

	home, _, err := downloadFrom(t, hosts, linuxAMD64)
	if !errors.Is(err, outbound.ErrHostNotListed) {
		t.Fatalf("error = %v, want ErrHostNotListed", err)
	}
	if _, statErr := os.Stat(outposttunnel.CLIDirectory(home)); !os.IsNotExist(statErr) {
		t.Errorf("the CLI directory exists after a refused download: %v", statErr)
	}
}

func TestAnUnusableDownloadInstallsNothingAndSaysWhy(t *testing.T) {
	for name, testCase := range map[string]struct {
		hosts     microsoft
		wantError string
	}{
		"not found":         {microsoft{archiveStatus: http.StatusNotFound}, "answered 404"},
		"not an archive":    {microsoft{archive: []byte("<html>sorry</html>")}, "archive is unusable"},
		"no code member":    {microsoft{archive: tarGzipHolding(t, map[string]string{"README": "hi"})}, "archive holds no code binary"},
		"zip without code":  {microsoft{archive: zipHolding(t, map[string]string{"README": "hi"})}, "archive holds no code binary"},
		"empty code member": {microsoft{archive: tarGzipHolding(t, map[string]string{"code": ""})}, "archive holds no code binary"},
	} {
		t.Run(name, func(t *testing.T) {
			testCase.hosts.redirectTo = redirectLocation
			home, _, err := downloadFrom(t, &testCase.hosts, linuxAMD64)
			if err == nil || !strings.Contains(err.Error(), testCase.wantError) {
				t.Fatalf("error = %v, want it to hold %q", err, testCase.wantError)
			}
			if _, statErr := os.Stat(outposttunnel.CLIDirectory(home)); !os.IsNotExist(statErr) {
				t.Errorf("the CLI directory exists: %v", statErr)
			}
		})
	}
}

func TestAPlatformWithoutACLIBuildIsRefusedBeforeAnyRequest(t *testing.T) {
	hosts := &microsoft{redirectTo: redirectLocation}

	_, _, err := downloadFrom(t, hosts, outposttunnel.Platform{OS: "freebsd", Arch: "riscv64"})
	if err == nil || !strings.Contains(err.Error(), "no VS Code CLI build for freebsd riscv64") {
		t.Fatalf("error = %v", err)
	}
	if len(hosts.requestedPaths) != 0 {
		t.Errorf("requested %v", hosts.requestedPaths)
	}
}

func plantExecutable(t *testing.T, path string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
}

func TestFindPrefersCodeOnThePathOverTheDownloadedOne(t *testing.T) {
	home, binDirectory := t.TempDir(), t.TempDir()
	downloaded := filepath.Join(outposttunnel.CLIDirectory(home), "code")
	plantExecutable(t, downloaded)

	if found, ok := outposttunnel.FindCLI(home, binDirectory); !ok || found != downloaded {
		t.Errorf("found %q, %v; want the downloaded CLI while the PATH holds none", found, ok)
	}
	plantExecutable(t, filepath.Join(binDirectory, "code"))
	if found, ok := outposttunnel.FindCLI(home, binDirectory); !ok || found != filepath.Join(binDirectory, "code") {
		t.Errorf("found %q, %v; want the one on the PATH", found, ok)
	}
}

func TestFindReportsNoCLIOnAMachineThatHasNone(t *testing.T) {
	if found, ok := outposttunnel.FindCLI(t.TempDir(), t.TempDir()); ok {
		t.Errorf("found %q on a Machine without a CLI", found)
	}
}
