package parcel_test

import (
	"context"
	"encoding/json"
	"io/fs"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/sspross/customcode-go/internal/agentconfig"
	"github.com/sspross/customcode-go/internal/parcel"
)

const (
	skillPath            = "shared/skills/customcode-parcel/SKILL.md"
	skillExampleFile     = "/tmp/build.log"
	skillCommandsSeconds = 30
)

var shellBlock = regexp.MustCompile("(?s)```sh\n(.*?)```")

type skillCommands struct {
	upload           string
	uploadWithStatus string
}

func commandsOfTheSkill(t *testing.T) skillCommands {
	t.Helper()
	text, err := fs.ReadFile(agentconfig.Tree(), skillPath)
	if err != nil {
		t.Fatal(err)
	}
	var found skillCommands
	for _, block := range shellBlock.FindAllStringSubmatch(string(text), -1) {
		command := block[1]
		switch {
		case strings.HasPrefix(command, "curl -sS -X POST"):
			found.upload = command
		case strings.HasPrefix(command, "curl -sS -w '\\n%{http_code}\\n' -X POST"):
			found.uploadWithStatus = command
		}
	}
	if found.upload == "" || found.uploadWithStatus == "" {
		t.Fatalf("%s no longer documents both upload commands; found %+v", skillPath, found)
	}
	for _, command := range []string{found.upload, found.uploadWithStatus} {
		if strings.Count(command, skillExampleFile) != 1 {
			t.Fatalf("the documented command does not name %s once:\n%s", skillExampleFile, command)
		}
	}
	return found
}

func runInATerminalEnvironment(t *testing.T, command, serverURL, token string) string {
	t.Helper()
	if _, err := exec.LookPath("curl"); err != nil {
		t.Fatalf("this test runs the skill's documented command and needs curl on PATH: %v", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), skillCommandsSeconds*time.Second)
	defer cancel()
	shell := exec.CommandContext(ctx, "sh", "-c", command)
	shell.Env = []string{"PATH=" + os.Getenv("PATH"), "HOME=" + t.TempDir(), "CUSTOMCODE_URL=" + serverURL, "CUSTOMCODE_TERMINAL_ID=" + token}
	output, err := shell.CombinedOutput()
	if err != nil {
		t.Fatalf("the documented command failed: %v\n%s\n%s", err, command, output)
	}
	return string(output)
}

func mailedFile(t *testing.T, name string, content []byte) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(path, content, 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func aboutFile(command, path string) string {
	return strings.Replace(command, skillExampleFile, path, 1)
}

func TestTheUploadCommandOfTheSkillMailsAParcel(t *testing.T) {
	commands := commandsOfTheSkill(t)
	stack := newStack(t)
	website := stack.spawnedTerminal("website")
	listening := httptest.NewServer(stack.Server.Handler)
	t.Cleanup(listening.Close)
	file := mailedFile(t, "Build Log.TXT", []byte(uploadedText))

	output := runInATerminalEnvironment(t, aboutFile(commands.upload, file), listening.URL, website.token)

	var answered map[string]any
	if err := json.Unmarshal([]byte(output), &answered); err != nil {
		t.Fatalf("the command printed %q, which is not the documented JSON: %v", output, err)
	}
	parcelID, _ := answered["parcel_id"].(string)
	if len(answered) != 3 || len(parcelID) != 32 || answered["filename"] != servedName || answered["size_bytes"] != float64(18) {
		t.Fatalf("the command printed %s; want parcel_id, filename %q and size_bytes 18 only", output, servedName)
	}
	if downloaded := stack.download(parcelID); downloaded.Body != uploadedText {
		t.Fatalf("the mailed parcel downloads as %q; want %q", downloaded.Body, uploadedText)
	}
}

func TestTheStatusVariantOfTheSkillCommandShowsEachDocumentedAnswer(t *testing.T) {
	t.Cleanup(parcel.SetMaxFileBytes(1024))
	commands := commandsOfTheSkill(t)
	stack := newStack(t)
	website := stack.spawnedTerminal("website")
	listening := httptest.NewServer(stack.Server.Handler)
	t.Cleanup(listening.Close)
	small := mailedFile(t, "build.log", []byte(uploadedText))
	large := mailedFile(t, "core.dump", make([]byte, 8*1024*1024))

	accepted := runInATerminalEnvironment(t, aboutFile(commands.uploadWithStatus, small), listening.URL, website.token)
	withoutToken := runInATerminalEnvironment(t, aboutFile(commands.uploadWithStatus, small), listening.URL, "")
	overTheLimit := runInATerminalEnvironment(t, aboutFile(commands.uploadWithStatus, large), listening.URL, website.token)

	if !strings.HasSuffix(accepted, "\n201\n") || !strings.Contains(accepted, `"filename":"build.log"`) {
		t.Errorf("an accepted upload printed %q; want the JSON and 201", accepted)
	}
	if want := `{"detail":"` + badTokenDetail + `"}` + "\n\n403\n"; withoutToken != want {
		t.Errorf("an upload without a token printed %q; want %q", withoutToken, want)
	}
	if want := `{"detail":"'core.dump' is larger than the 100 MB per-file parcel limit."}` + "\n\n413\n"; overTheLimit != want {
		t.Errorf("an upload over the limit printed %q; want %q", overTheLimit, want)
	}
}

func TestTheSkillPromisesNoRenderedFormOfAParcel(t *testing.T) {
	text, err := fs.ReadFile(agentconfig.Tree(), skillPath)
	if err != nil {
		t.Fatal(err)
	}

	for _, promise := range []string{"pdf", "print", "preview", "render"} {
		if strings.Contains(strings.ToLower(string(text)), promise) {
			t.Errorf("%s mentions %q; a Parcel reaches the user as the file that was mailed, a Markdown file as its .md source", skillPath, promise)
		}
	}
}
