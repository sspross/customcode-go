package repocheck_test

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/sspross/customcode-go/internal/store"
)

const (
	imageVersion         = "4.5.6-rc.2"
	imageDataDirectory   = "/var/lib/customcode"
	imageBinaryPath      = "/usr/local/bin/customcode"
	imageStartTimeout    = 30 * time.Second
	imageHealthPollPause = 200 * time.Millisecond
)

func skipWithoutDocker(t *testing.T) {
	t.Helper()
	if testing.Short() {
		t.Skip("builds and runs the container image")
	}
	if output, err := exec.Command("docker", "info").CombinedOutput(); err != nil {
		t.Skipf("no Docker daemon to build the image with: %v\n%s", err, output)
	}
}

func docker(t *testing.T, arguments ...string) string {
	t.Helper()
	output, err := exec.Command("docker", arguments...).CombinedOutput()
	if err != nil {
		t.Fatalf("docker %s: %v\n%s", strings.Join(arguments, " "), err, output)
	}
	return string(output)
}

func uniqueDockerName(t *testing.T) string {
	t.Helper()
	random := make([]byte, 6)
	if _, err := rand.Read(random); err != nil {
		t.Fatal(err)
	}
	return "customcode-repocheck-" + hex.EncodeToString(random)
}

type builtImage struct {
	reference     string
	distDirectory string
}

func makeImage(t *testing.T, architecture string) builtImage {
	t.Helper()
	image := builtImage{reference: uniqueDockerName(t) + ":" + architecture, distDirectory: t.TempDir()}
	output, err := makeTarget(t, repositoryRoot(t), "image",
		"VERSION="+imageVersion, "DIST_DIR="+image.distDirectory, "IMAGE="+image.reference, "IMAGE_PLATFORM=linux/"+architecture)
	if err != nil {
		t.Fatalf("make image failed\n%s", output)
	}
	t.Cleanup(func() { _ = exec.Command("docker", "image", "rm", "--force", image.reference).Run() })
	return image
}

func createContainer(t *testing.T, arguments ...string) string {
	t.Helper()
	container := strings.TrimSpace(docker(t, append([]string{"create"}, arguments...)...))
	t.Cleanup(func() { _ = exec.Command("docker", "rm", "--force", container).Run() })
	return container
}

func fileSHA256(t *testing.T, path string) string {
	t.Helper()
	content, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(content)
	return hex.EncodeToString(sum[:])
}

func TestTheImageOfEachLinuxArchitectureHoldsTheBinaryListedInSHA256SUMS(t *testing.T) {
	skipWithoutDocker(t)

	for _, architecture := range []string{"amd64", "arm64"} {
		image := makeImage(t, architecture)

		inspected := strings.TrimSpace(docker(t, "image", "inspect", "--format", "{{.Os}}/{{.Architecture}}", image.reference))
		if want := "linux/" + architecture; inspected != want {
			t.Errorf("image platform: %q, want %q", inspected, want)
		}
		container := createContainer(t, "--platform", "linux/"+architecture, image.reference)
		extracted := filepath.Join(t.TempDir(), "customcode")
		docker(t, "cp", container+":"+imageBinaryPath, extracted)
		checksums, err := os.ReadFile(filepath.Join(image.distDirectory, "SHA256SUMS"))
		if err != nil {
			t.Fatal(err)
		}
		wantLine := fileSHA256(t, extracted) + "  customcode-linux-" + architecture + "\n"
		if !strings.Contains(string(checksums), wantLine) {
			t.Errorf("SHA256SUMS does not list the binary inside the %s image as %q:\n%s", architecture, wantLine, checksums)
		}
	}
}

func TestTheImagePrintsTheReleaseVersion(t *testing.T) {
	skipWithoutDocker(t)
	image := makeImage(t, runtime.GOARCH)

	output := docker(t, "run", "--rm", image.reference, "version")

	if output != imageVersion+"\n" {
		t.Fatalf("docker run <image> version: %q, want %q", output, imageVersion+"\n")
	}
}

func TestTheImageRunsAsANumericNonRootUserAndDeclaresTheDataDirectoryAVolume(t *testing.T) {
	skipWithoutDocker(t)
	image := makeImage(t, runtime.GOARCH)

	user := strings.TrimSpace(docker(t, "image", "inspect", "--format", "{{.Config.User}}", image.reference))
	volumes := strings.TrimSpace(docker(t, "image", "inspect", "--format", "{{json .Config.Volumes}}", image.reference))

	if user != "65532:65532" {
		t.Errorf("image user: %q, want the numeric non-root 65532:65532", user)
	}
	if want := `{"` + imageDataDirectory + `":{}}`; volumes != want {
		t.Errorf("image volumes: %s, want %s", volumes, want)
	}
}

func waitUntilTheServerAnswers(t *testing.T, container string) {
	t.Helper()
	waitUntilTheServerAnswersOn(t, container, strings.TrimSpace(docker(t, "port", container, "8000/tcp")))
}

func waitUntilTheServerAnswersOn(t *testing.T, container, published string) {
	t.Helper()
	deadline := time.Now().Add(imageStartTimeout)
	for {
		response, err := http.Get("http://" + published + "/healthz")
		if err == nil {
			body, _ := io.ReadAll(response.Body)
			_ = response.Body.Close()
			if response.StatusCode == http.StatusOK && string(body) == "ok\n" {
				return
			}
		}
		if time.Now().After(deadline) {
			logs, _ := exec.Command("docker", "logs", container).CombinedOutput()
			t.Fatalf("the server in the container did not answer on %s: %v\n%s", published, err, logs)
		}
		time.Sleep(imageHealthPollPause)
	}
}

func serverSecretOfTheStoppedContainer(t *testing.T, container string) string {
	t.Helper()
	dataDirectory := filepath.Join(t.TempDir(), "data")
	docker(t, "cp", container+":"+imageDataDirectory+"/.", dataDirectory)
	opened, err := store.Open(context.Background(), dataDirectory)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = opened.Close() }()
	secret, found, err := opened.Setting(context.Background(), store.SettingServerSecret)
	if err != nil || !found || secret == "" {
		t.Fatalf("server secret in the copied data directory: %q, found %v, error %v", secret, found, err)
	}
	return secret
}

func TestTheServerInTheImageIsReachedThroughAPublishedPortAndItsDataSurvivesOnTheNamedVolume(t *testing.T) {
	skipWithoutDocker(t)
	image := makeImage(t, runtime.GOARCH)
	volume := uniqueDockerName(t)
	t.Cleanup(func() { _ = exec.Command("docker", "volume", "rm", "--force", volume).Run() })
	runOnTheVolume := func() string {
		container := createContainer(t, "--volume", volume+":"+imageDataDirectory, "--publish", "127.0.0.1::8000", image.reference)
		docker(t, "start", container)
		waitUntilTheServerAnswers(t, container)
		docker(t, "stop", container)
		secret := serverSecretOfTheStoppedContainer(t, container)
		docker(t, "rm", "--force", container)
		return secret
	}

	firstSecret := runOnTheVolume()
	secondSecret := runOnTheVolume()

	if secondSecret != firstSecret {
		t.Fatalf("a second container on the same named volume started from a new database")
	}
}

func TestTheServerInTheImageServesTheSPA(t *testing.T) {
	skipWithoutDocker(t)
	image := makeImage(t, runtime.GOARCH)
	container := createContainer(t, "--publish", "127.0.0.1::8000", image.reference)
	t.Cleanup(func() { _ = exec.Command("docker", "rm", "--force", container).Run() })
	docker(t, "start", container)
	waitUntilTheServerAnswers(t, container)
	published := strings.TrimSpace(docker(t, "port", container, "8000/tcp"))
	wantManifest, err := os.ReadFile(filepath.Join(repositoryRoot(t), "web", "public", "manifest.webmanifest"))
	if err != nil {
		t.Fatal(err)
	}

	response, err := http.Get("http://" + published + "/static/manifest.webmanifest")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = response.Body.Close() }()
	body, err := io.ReadAll(response.Body)
	if err != nil {
		t.Fatal(err)
	}

	if response.StatusCode != http.StatusOK || string(body) != string(wantManifest) {
		t.Errorf("web manifest from the image: status %d, body %q; want 200 and the file of web/public", response.StatusCode, body)
	}
}

func TestAnImageBuiltFromABinaryWithoutTheExecutableBitStillRuns(t *testing.T) {
	skipWithoutDocker(t)
	built := makeImage(t, runtime.GOARCH)
	downloadedBinary := filepath.Join(built.distDirectory, "customcode-linux-"+runtime.GOARCH)
	if err := os.Chmod(downloadedBinary, 0o644); err != nil {
		t.Fatal(err)
	}
	reference := uniqueDockerName(t) + ":downloaded"
	t.Cleanup(func() { _ = exec.Command("docker", "image", "rm", "--force", reference).Run() })

	docker(t, "build", "--file", filepath.Join(repositoryRoot(t), "Dockerfile"),
		"--build-arg", "VERSION="+imageVersion, "--tag", reference, built.distDirectory)
	output := docker(t, "run", "--rm", reference, "version")

	if output != imageVersion+"\n" {
		t.Fatalf("docker run <image> version: %q, want %q", output, imageVersion+"\n")
	}
}
