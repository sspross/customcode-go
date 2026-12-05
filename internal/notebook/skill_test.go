package notebook_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/sspross/customcode-go/internal/skillcommandstest"
)

const (
	notebookSkill       = "customcode-notebook"
	skillItemID         = "{id}"
	notACustomcodeShell = "Not a customcode terminal (CUSTOMCODE_URL / CUSTOMCODE_TERMINAL_ID unset).\n"
)

var (
	skillMethod       = regexp.MustCompile(`-X ([A-Z]+) `)
	skillTarget       = regexp.MustCompile(`"\$CUSTOMCODE_URL(/api/notebook[^"]*)"`)
	skillItemFields   = regexp.MustCompile(`(?s)Each item is JSON: (.*?)\.\n`)
	skillDeleteAnswer = regexp.MustCompile("Delete an item \\(returns `([0-9]+)`, no body\\)")
	backticked        = regexp.MustCompile("`([a-z_]+)`")
)

type notebookSkillCommands struct {
	check              string
	list               string
	listGlobal         string
	createTodo         string
	createGlobalPrompt string
	replace            string
	toggleDone         string
	remove             string
}

func (c *notebookSkillCommands) slotOf(command string) *string {
	if strings.HasPrefix(command, `if [ -z "$CUSTOMCODE_URL" ] || [ -z "$CUSTOMCODE_TERMINAL_ID" ]; then`) {
		return &c.check
	}
	target := skillTarget.FindStringSubmatch(command)
	if target == nil || !strings.HasPrefix(command, `curl -s `) ||
		!strings.Contains(command, `-H "X-Customcode-Terminal: $CUSTOMCODE_TERMINAL_ID"`) {
		return nil
	}
	method := http.MethodGet
	if named := skillMethod.FindStringSubmatch(command); named != nil {
		method = named[1]
	}
	inTheGlobalNotebook := strings.Contains(command, `"scope": "global"`)
	switch method + " " + target[1] {
	case "GET /api/notebook":
		return &c.list
	case "GET /api/notebook?scope=global":
		return &c.listGlobal
	case "POST /api/notebook":
		if inTheGlobalNotebook {
			return &c.createGlobalPrompt
		}
		return &c.createTodo
	case "PUT /api/notebook/{id}":
		return &c.replace
	case "POST /api/notebook/{id}/toggle-done":
		return &c.toggleDone
	case "DELETE /api/notebook/{id}":
		return &c.remove
	}
	return nil
}

func commandsOfTheNotebookSkill(t *testing.T) notebookSkillCommands {
	t.Helper()
	var found notebookSkillCommands
	for _, command := range skillcommandstest.Documented(t, notebookSkill) {
		slot := found.slotOf(command)
		if slot == nil {
			t.Fatalf("the skill documents a command no test runs:\n%s", command)
		}
		if *slot != "" {
			t.Fatalf("the skill documents one operation twice:\n%s\n%s", *slot, command)
		}
		*slot = command
	}
	for name, command := range map[string]string{
		"the terminal check": found.check, "list": found.list, "list global": found.listGlobal,
		"create a todo": found.createTodo, "create a global prompt": found.createGlobalPrompt,
		"replace": found.replace, "toggle done": found.toggleDone, "delete": found.remove,
	} {
		if command == "" {
			t.Fatalf("the skill no longer documents %s", name)
		}
	}
	return found
}

func aboutItem(t *testing.T, command string, id int) string {
	t.Helper()
	if strings.Count(command, skillItemID) != 1 {
		t.Fatalf("the documented command does not name %s once:\n%s", skillItemID, command)
	}
	return strings.Replace(command, skillItemID, fmt.Sprint(id), 1)
}

type answeredRequest struct {
	method string
	target string
	status int
}

type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (r *statusRecorder) WriteHeader(status int) {
	r.status = status
	r.ResponseWriter.WriteHeader(status)
}

type skillTerminal struct {
	t        *testing.T
	url      string
	token    string
	lock     *sync.Mutex
	answered *[]answeredRequest
}

func (n notebook) skillTerminal(token string) skillTerminal {
	n.t.Helper()
	terminal := skillTerminal{t: n.t, token: token, lock: &sync.Mutex{}, answered: &[]answeredRequest{}}
	listening := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		recorder := &statusRecorder{ResponseWriter: writer, status: http.StatusOK}
		n.server.Handler.ServeHTTP(recorder, request)
		terminal.lock.Lock()
		defer terminal.lock.Unlock()
		*terminal.answered = append(*terminal.answered, answeredRequest{request.Method, request.URL.RequestURI(), recorder.status})
	}))
	n.t.Cleanup(listening.Close)
	terminal.url = listening.URL
	return terminal
}

func (s skillTerminal) run(command string) string {
	s.t.Helper()
	return skillcommandstest.RunInTerminal(s.t, command, s.url, s.token)
}

func (s skillTerminal) lastAnswered() answeredRequest {
	s.t.Helper()
	s.lock.Lock()
	defer s.lock.Unlock()
	if len(*s.answered) == 0 {
		s.t.Fatal("no request reached the server")
	}
	return (*s.answered)[len(*s.answered)-1]
}

func (s skillTerminal) item(command string) item {
	s.t.Helper()
	output := s.run(command)
	var printed item
	if err := json.Unmarshal([]byte(output), &printed); err != nil {
		s.t.Fatalf("the command printed %q, which is not one item: %v\n%s", output, err, command)
	}
	return printed
}

func (s skillTerminal) items(command string) []item {
	s.t.Helper()
	output := s.run(command)
	var printed []item
	if err := json.Unmarshal([]byte(output), &printed); err != nil {
		s.t.Fatalf("the command printed %q, which is not a list of items: %v\n%s", output, err, command)
	}
	return printed
}

func assertItem(t *testing.T, got item, wantType, wantTitle, wantBody string, wantDone bool, wantProjectID *int) {
	t.Helper()
	sameProject := (got.ProjectID == nil) == (wantProjectID == nil) && (wantProjectID == nil || *got.ProjectID == *wantProjectID)
	if got.Type != wantType || got.Title != wantTitle || got.Body != wantBody || got.Done != wantDone || !sameProject {
		t.Fatalf("item = %+v; want type %q, title %q, body %q, done %v, project %v", got, wantType, wantTitle, wantBody, wantDone, wantProjectID)
	}
}

func TestTheSkillCheckTellsACustomcodeTerminalFromAnyOtherShell(t *testing.T) {
	check := commandsOfTheNotebookSkill(t).check
	const serverURL, token = "https://customcode.example.com", "a-terminal-token"

	if printed := skillcommandstest.RunInTerminal(t, check, serverURL, token); printed != "" {
		t.Errorf("in a customcode terminal the check printed %q; want nothing", printed)
	}
	if printed := skillcommandstest.RunInTerminal(t, check, "", token); printed != notACustomcodeShell {
		t.Errorf("without the URL the check printed %q; want %q", printed, notACustomcodeShell)
	}
	if printed := skillcommandstest.RunInTerminal(t, check, serverURL, ""); printed != notACustomcodeShell {
		t.Errorf("without the token the check printed %q; want %q", printed, notACustomcodeShell)
	}
}

func TestTheSkillCommandsCreateAndListInTheProjectAndTheGlobalNotebook(t *testing.T) {
	commands := commandsOfTheNotebookSkill(t)
	n := newNotebook(t)
	websiteID, websiteToken := n.projectWithTerminal("website")
	_, apiToken := n.projectWithTerminal("api")
	website, api := n.skillTerminal(websiteToken), n.skillTerminal(apiToken)

	if printed := website.run(commands.list); printed != "[]\n" {
		t.Fatalf("listing an empty notebook printed %q; want []", printed)
	}
	todo := website.item(commands.createTodo)
	prompt := website.item(commands.createGlobalPrompt)

	assertItem(t, todo, "todo", "Fix the flaky login test", "", false, &websiteID)
	assertItem(t, prompt, "prompt", "Review PR", "Review the open PR for correctness, tests, and style.", false, nil)
	assertTitles(t, website.items(commands.list), "Fix the flaky login test")
	assertTitles(t, website.items(commands.listGlobal), "Review PR")
	assertTitles(t, api.items(commands.list), "")
	assertTitles(t, api.items(commands.listGlobal), "Review PR")
	assertTitles(t, n.listed(n.browser, fmt.Sprintf("?project_id=%d", websiteID)), "Fix the flaky login test")
}

func TestAnItemPrintedByASkillCommandHasExactlyTheFieldsTheSkillNames(t *testing.T) {
	commands := commandsOfTheNotebookSkill(t)
	sentence := skillItemFields.FindStringSubmatch(skillcommandstest.SkillText(t, notebookSkill))
	if sentence == nil {
		t.Fatal("the skill no longer names the fields of an item")
	}
	var documented []string
	for _, field := range backticked.FindAllStringSubmatch(sentence[1], -1) {
		documented = append(documented, field[1])
	}
	slices.Sort(documented)
	if want := []string{"body", "created_at", "done", "id", "project_id", "title", "type", "updated_at"}; !slices.Equal(documented, want) {
		t.Fatalf("the skill names the fields %v; want %v", documented, want)
	}
	n := newNotebook(t)
	_, token := n.projectWithTerminal("website")
	website := n.skillTerminal(token)

	var created map[string]any
	var listed []map[string]any
	if err := json.Unmarshal([]byte(website.run(commands.createTodo)), &created); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal([]byte(website.run(commands.list)), &listed); err != nil {
		t.Fatal(err)
	}

	if len(listed) != 1 {
		t.Fatalf("listed %d items; want 1", len(listed))
	}
	for _, printed := range []map[string]any{created, listed[0]} {
		var fields []string
		for field := range printed {
			fields = append(fields, field)
		}
		slices.Sort(fields)
		if !slices.Equal(fields, documented) {
			t.Errorf("an item carries the fields %v; the skill names %v", fields, documented)
		}
	}
}

func TestTheSkillCommandsReplaceToggleAndDeleteTheItemTheyName(t *testing.T) {
	commands := commandsOfTheNotebookSkill(t)
	n := newNotebook(t)
	websiteID, token := n.projectWithTerminal("website")
	website := n.skillTerminal(token)
	kept := n.created(n.terminal(token), `{"type":"todo","title":"Stays untouched"}`)
	todo := website.item(commands.createTodo)

	replaced := website.item(aboutItem(t, commands.replace, todo.ID))
	done := website.item(aboutItem(t, commands.toggleDone, todo.ID))
	undone := website.item(aboutItem(t, commands.toggleDone, todo.ID))
	doneAgain := website.item(aboutItem(t, commands.toggleDone, todo.ID))

	assertItem(t, replaced, "todo", "Fix the flaky login test", "seen on CI, see run #4821", false, &websiteID)
	assertItem(t, done, "todo", "Fix the flaky login test", "seen on CI, see run #4821", true, &websiteID)
	assertItem(t, undone, "todo", "Fix the flaky login test", "seen on CI, see run #4821", false, &websiteID)
	assertItem(t, doneAgain, "todo", "Fix the flaky login test", "seen on CI, see run #4821", true, &websiteID)
	if replaced.ID != todo.ID || done.ID != todo.ID {
		t.Fatalf("the commands answered items %d and %d; want %d", replaced.ID, done.ID, todo.ID)
	}

	documentedAnswer := skillDeleteAnswer.FindStringSubmatch(skillcommandstest.SkillText(t, notebookSkill))
	if documentedAnswer == nil {
		t.Fatal("the skill no longer says what a delete returns")
	}

	deleted := website.run(aboutItem(t, commands.remove, todo.ID))

	if deleted != "" {
		t.Errorf("the delete printed %q; the skill says no body", deleted)
	}
	answered := website.lastAnswered()
	if want := (answeredRequest{"DELETE", fmt.Sprintf("/api/notebook/%d", todo.ID), 204}); answered != want {
		t.Errorf("the delete was answered as %+v; want %+v", answered, want)
	}
	if fmt.Sprint(answered.status) != documentedAnswer[1] {
		t.Errorf("the delete was answered with %d; the skill says %s", answered.status, documentedAnswer[1])
	}
	assertTitles(t, website.items(commands.list), kept.Title)
}
