package repocheck_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

type publishedImage struct {
	output       string
	err          error
	arguments    []string
	dockerWasRun bool
}

const publishedImageName = "registry.example/customcode"

func publishImage(t *testing.T, tag string, missingBinary string) publishedImage {
	t.Helper()
	root := repositoryRoot(t)
	distDirectory := t.TempDir()
	for _, binary := range []string{"customcode-linux-amd64", "customcode-linux-arm64"} {
		if binary == missingBinary {
			continue
		}
		if err := os.WriteFile(filepath.Join(distDirectory, binary), []byte(binary+"\n"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	recordDirectory := t.TempDir()
	argumentsFile := filepath.Join(recordDirectory, "arguments")
	digestFile := filepath.Join(recordDirectory, "digest")
	fakeDocker := filepath.Join(recordDirectory, "docker")
	fakeDockerScript := `#!/bin/sh
for argument in "$@"; do
	printf '%s\n' "$argument" >>"$RECORDED_ARGUMENTS"
done
`
	if err := os.WriteFile(fakeDocker, []byte(fakeDockerScript), 0o755); err != nil {
		t.Fatal(err)
	}

	command := exec.Command("sh", filepath.Join(root, "scripts", "publish-image.sh"), tag)
	command.Dir = root
	command.Env = append(environmentWithoutMakeVariables(),
		"DOCKER="+fakeDocker,
		"DIST_DIR="+distDirectory,
		"IMAGE="+publishedImageName,
		"DIGEST_FILE="+digestFile,
		"RECORDED_ARGUMENTS="+argumentsFile,
	)
	output, err := command.CombinedOutput()
	result := publishedImage{output: string(output), err: err}

	recorded, readErr := os.ReadFile(argumentsFile)
	if readErr != nil {
		return result
	}
	result.dockerWasRun = true
	result.arguments = strings.Split(strings.TrimSuffix(string(recorded), "\n"), "\n")
	for index, argument := range result.arguments {
		switch argument {
		case distDirectory:
			result.arguments[index] = "<dist>"
		case digestFile:
			result.arguments[index] = "<digest>"
		}
	}
	return result
}

func wantImageBuild(version string, tags ...string) []string {
	arguments := []string{
		"buildx", "build",
		"--platform", "linux/amd64,linux/arm64",
		"--file", "Dockerfile",
		"--provenance=false",
		"--build-arg", "VERSION=" + version,
	}
	for _, tag := range tags {
		arguments = append(arguments, "--tag", publishedImageName+":"+tag)
	}
	return append(arguments, "--iidfile", "<digest>", "--push", "<dist>")
}

func TestPublishImageTagsAStableReleaseWithItsVersionItsMinorLineAndLatest(t *testing.T) {
	image := publishImage(t, "v1.2.3", "")

	if image.err != nil {
		t.Fatalf("publish-image.sh failed\n%s", image.output)
	}
	if want := wantImageBuild("1.2.3", "1.2.3", "1.2", "latest"); !slices.Equal(image.arguments, want) {
		t.Fatalf("docker arguments: %q, want %q", image.arguments, want)
	}
}

func TestPublishImageTagsAPreReleaseWithItsExactVersionOnly(t *testing.T) {
	image := publishImage(t, "v1.3.0-rc.1", "")

	if image.err != nil {
		t.Fatalf("publish-image.sh failed\n%s", image.output)
	}
	if want := wantImageBuild("1.3.0-rc.1", "1.3.0-rc.1"); !slices.Equal(image.arguments, want) {
		t.Fatalf("docker arguments: %q, want %q", image.arguments, want)
	}
}

func TestPublishImagePushesNothingWhenALinuxServerBinaryIsMissing(t *testing.T) {
	for _, missing := range []string{"customcode-linux-amd64", "customcode-linux-arm64"} {
		image := publishImage(t, "v1.2.3", missing)

		if image.err == nil {
			t.Fatalf("publish-image.sh passed without %s\n%s", missing, image.output)
		}
		if image.dockerWasRun {
			t.Fatalf("docker was run without %s", missing)
		}
		if !strings.Contains(image.output, "missing release binary: ") || !strings.Contains(image.output, missing) {
			t.Fatalf("output does not name %s\n%s", missing, image.output)
		}
	}
}

func TestPublishImageRefusesATagThatIsNotAVersionTag(t *testing.T) {
	for _, tag := range []string{"1.2.3", "v", "release-1.2.3", "v1", "v1.2", "v1.2.x", "v1.2.3+build.5"} {
		image := publishImage(t, tag, "")

		if image.err == nil {
			t.Fatalf("publish-image.sh passed for tag %q\n%s", tag, image.output)
		}
		if image.dockerWasRun {
			t.Fatalf("docker was run for tag %q", tag)
		}
	}
}

func TestEveryAttestationStepOfTheReleaseWorkflowRunsForAPublicRepositoryOnly(t *testing.T) {
	content, err := os.ReadFile(filepath.Join(repositoryRoot(t), ".github", "workflows", "release.yml"))
	if err != nil {
		t.Fatal(err)
	}
	attestationSteps := 0
	for _, step := range strings.Split(string(content), "\n      - ")[1:] {
		if !strings.Contains(step, "uses: actions/attest@") {
			continue
		}
		attestationSteps++
		if !strings.Contains(step, "\n        if: ${{ !github.event.repository.private }}\n") {
			t.Errorf("an attestation step would run in a private repository, where GitHub refuses it:\n%s", step)
		}
	}
	if attestationSteps != 2 {
		t.Errorf("release.yml has %d attestation steps, want one for the binaries and one for the image", attestationSteps)
	}
}
