package outpostdist_test

import (
	"crypto/sha256"
	"encoding/hex"
	"slices"
	"strings"
	"testing"

	"github.com/sspross/customcode-go/internal/apitest"
	"github.com/sspross/customcode-go/internal/outpostdist"
)

var stubBuilds = map[string]string{
	"linux-amd64":  "#!/bin/sh\necho \"this server carries no Outpost build for linux-amd64: it was not built by make dist\" >&2\nexit 1\n",
	"linux-arm64":  "#!/bin/sh\necho \"this server carries no Outpost build for linux-arm64: it was not built by make dist\" >&2\nexit 1\n",
	"darwin-amd64": "#!/bin/sh\necho \"this server carries no Outpost build for darwin-amd64: it was not built by make dist\" >&2\nexit 1\n",
	"darwin-arm64": "#!/bin/sh\necho \"this server carries no Outpost build for darwin-arm64: it was not built by make dist\" >&2\nexit 1\n",
}

func hexSHA256(content string) string {
	sum := sha256.Sum256([]byte(content))
	return hex.EncodeToString(sum[:])
}

func TestEachBuildPathServesTheEmbeddedBytesWithoutALogin(t *testing.T) {
	server := apitest.NewServer(t)
	for platform, content := range stubBuilds {
		answer := server.Get("/outpost/bin/" + platform)

		if answer.Status != 200 || answer.Body != content {
			t.Errorf("%s: status = %d, body = %q; want 200 and %q", platform, answer.Status, answer.Body, content)
		}
		if got := answer.Header.Get("Content-Type"); got != "application/octet-stream" {
			t.Errorf("%s: Content-Type = %q, want application/octet-stream", platform, got)
		}
	}
}

func TestTheServerKnowsTheSHA256OfEachBuildItServes(t *testing.T) {
	server := apitest.NewServer(t)
	var platforms []string
	for _, build := range outpostdist.Builds() {
		platform := build.OS + "-" + build.Arch
		platforms = append(platforms, platform)
		served := server.Get(outpostdist.BuildPath(build.OS, build.Arch))

		if build.SHA256 != hexSHA256(served.Body) {
			t.Errorf("%s: SHA256 = %s, the served bytes hash to %s", platform, build.SHA256, hexSHA256(served.Body))
		}
		if build.SHA256 != hexSHA256(stubBuilds[platform]) {
			t.Errorf("%s: SHA256 = %s, want %s", platform, build.SHA256, hexSHA256(stubBuilds[platform]))
		}
	}
	want := []string{"linux-amd64", "linux-arm64", "darwin-amd64", "darwin-arm64"}
	if !slices.Equal(platforms, want) {
		t.Errorf("builds = %q, want %q", platforms, want)
	}
}

func TestABuildIsFoundByOperatingSystemAndArchitecture(t *testing.T) {
	build, found := outpostdist.ForPlatform("darwin", "arm64")
	if !found || string(build.Content) != stubBuilds["darwin-arm64"] {
		t.Errorf("darwin/arm64: found = %v, content = %q", found, build.Content)
	}
	if _, found := outpostdist.ForPlatform("windows", "amd64"); found {
		t.Error("windows/amd64: found a build, want none")
	}
}

func TestAnUnknownPlatformIsA404ThatNamesTheBuildsThatExist(t *testing.T) {
	server := apitest.NewServer(t)
	for _, platform := range []string{"windows-amd64", "linux-riscv64", "linux", "outpost-linux-amd64"} {
		answer := server.Get("/outpost/bin/" + platform)

		want := `{"detail":"No Outpost build for ` + platform +
			`. Builds exist for linux-amd64, linux-arm64, darwin-amd64, darwin-arm64."}` + "\n"
		if answer.Status != 404 || answer.Body != want {
			t.Errorf("%s: status = %d, body = %s; want 404 and %s", platform, answer.Status, answer.Body, want)
		}
	}
}

func TestTheInstallScriptIsServedWithoutALogin(t *testing.T) {
	answer := apitest.NewServer(t).Get("/outpost/install.sh")

	if answer.Status != 200 || !strings.HasPrefix(answer.Body, "#!/bin/sh\n") {
		t.Errorf("status = %d, body starts %q; want 200 and a shell script", answer.Status, firstLine(answer.Body))
	}
	if answer.Body != string(outpostdist.InstallScript()) {
		t.Error("the served script differs from outpostdist.InstallScript()")
	}
	if got := answer.Header.Get("Content-Type"); got != "text/x-shellscript; charset=utf-8" {
		t.Errorf("Content-Type = %q, want text/x-shellscript; charset=utf-8", got)
	}
}

func firstLine(text string) string {
	line, _, _ := strings.Cut(text, "\n")
	return line
}
