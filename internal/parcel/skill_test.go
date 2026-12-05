package parcel_test

import (
	"encoding/json"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sspross/customcode-go/internal/parcel"
	"github.com/sspross/customcode-go/internal/skillcommandstest"
)

const (
	parcelSkill      = "customcode-parcel"
	skillExampleFile = "/tmp/build.log"
)

type skillCommands struct {
	upload           string
	uploadWithStatus string
}

func commandsOfTheSkill(t *testing.T) skillCommands {
	t.Helper()
	var found skillCommands
	for _, command := range skillcommandstest.Documented(t, parcelSkill) {
		switch {
		case strings.HasPrefix(command, "curl -sS -X POST"):
			found.upload = command
		case strings.HasPrefix(command, "curl -sS -w '\\n%{http_code}\\n' -X POST"):
			found.uploadWithStatus = command
		}
	}
	if found.upload == "" || found.uploadWithStatus == "" {
		t.Fatalf("%s no longer documents both upload commands; found %+v", skillcommandstest.SkillPath(parcelSkill), found)
	}
	for _, command := range []string{found.upload, found.uploadWithStatus} {
		if strings.Count(command, skillExampleFile) != 1 {
			t.Fatalf("the documented command does not name %s once:\n%s", skillExampleFile, command)
		}
	}
	return found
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

	output := skillcommandstest.RunInTerminal(t, aboutFile(commands.upload, file), listening.URL, website.token)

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

	accepted := skillcommandstest.RunInTerminal(t, aboutFile(commands.uploadWithStatus, small), listening.URL, website.token)
	withoutToken := skillcommandstest.RunInTerminal(t, aboutFile(commands.uploadWithStatus, small), listening.URL, "")
	overTheLimit := skillcommandstest.RunInTerminal(t, aboutFile(commands.uploadWithStatus, large), listening.URL, website.token)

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
	text := skillcommandstest.SkillText(t, parcelSkill)

	for _, promise := range []string{"pdf", "print", "preview", "render"} {
		if strings.Contains(strings.ToLower(text), promise) {
			t.Errorf("%s mentions %q; a Parcel reaches the user as the file that was mailed, a Markdown file as its .md source", skillcommandstest.SkillPath(parcelSkill), promise)
		}
	}
}
