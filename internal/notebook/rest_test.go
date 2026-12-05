package notebook_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/sspross/customcode-go/internal/apitest"
	"github.com/sspross/customcode-go/internal/httpserver"
	"github.com/sspross/customcode-go/internal/terminaltoken"
	_ "github.com/sspross/customcode-go/internal/workspace"
)

const (
	notebookPath    = "/api/notebook"
	reorderPath     = "/api/notebook/reorder"
	itemPath        = "/api/notebook/{item_id}"
	toggleDonePath  = "/api/notebook/{item_id}/toggle-done"
	notFoundAnswer  = `{"detail":"Not Found"}` + "\n"
	concurrentTodos = 12
)

type item struct {
	ID        int    `json:"id"`
	Type      string `json:"type"`
	Title     string `json:"title"`
	Body      string `json:"body"`
	Done      bool   `json:"done"`
	ProjectID *int   `json:"project_id"`
	CreatedAt string `json:"created_at"`
	UpdatedAt string `json:"updated_at"`
}

type notebook struct {
	t       *testing.T
	server  apitest.Server
	tokens  *terminaltoken.Index
	cookies []*http.Cookie
}

type caller func(method, target, body string) apitest.Answer

func newNotebook(t *testing.T) notebook {
	t.Helper()
	tokens := terminaltoken.NewIndex()
	server := apitest.NewServerWith(t, func(dependencies *httpserver.Dependencies) {
		dependencies.TerminalTokens = tokens
	})
	return notebook{t: t, server: server, tokens: tokens, cookies: server.LogIn(t)}
}

func (n notebook) browser(method, target, body string) apitest.Answer {
	return n.server.Send(method, target, body, n.cookies...)
}

func (n notebook) terminal(token string) caller {
	return func(method, target, body string) apitest.Answer {
		request := httptest.NewRequestWithContext(context.Background(), method, target, strings.NewReader(body))
		if body != "" {
			request.Header.Set("Content-Type", "application/json")
		}
		request.Header.Set(terminaltoken.Header, token)
		recorder := httptest.NewRecorder()
		n.server.Handler.ServeHTTP(recorder, request)
		return apitest.Answer{Status: recorder.Code, Header: recorder.Header(), Body: recorder.Body.String()}
	}
}

func (n notebook) must(wantStatus int, answer apitest.Answer) apitest.Answer {
	n.t.Helper()
	if answer.Status != wantStatus {
		n.t.Fatalf("status = %d, body = %s; want %d", answer.Status, answer.Body, wantStatus)
	}
	return answer
}

func (n notebook) projectWithTerminal(name string) (projectID int, token string) {
	n.t.Helper()
	var machines []struct {
		ID int `json:"id"`
	}
	decode(n.t, n.must(200, n.browser("GET", "/api/machines", "")), &machines)
	if len(machines) == 0 {
		n.must(201, n.browser("POST", "/api/machines", `{"name":"server"}`))
	}
	var project, terminal struct {
		ID int `json:"id"`
	}
	var opened struct {
		SessionID int `json:"session_id"`
	}
	decode(n.t, n.must(201, n.browser("POST", "/api/projects",
		fmt.Sprintf(`{"name":%q,"machine_id":1,"remote_dir":"~/%s"}`, name, name))), &project)
	decode(n.t, n.must(200, n.browser("POST", fmt.Sprintf("/api/projects/%d/open", project.ID), "")), &opened)
	decode(n.t, n.must(201, n.browser("POST", fmt.Sprintf("/api/sessions/%d/terminals", opened.SessionID), "")), &terminal)
	token = "token-of-" + name
	n.tokens.Register(terminal.ID, token)
	return project.ID, token
}

func decode(t *testing.T, answer apitest.Answer, target any) {
	t.Helper()
	if err := json.Unmarshal([]byte(answer.Body), target); err != nil {
		t.Fatalf("decode %s: %v", answer.Body, err)
	}
}

func (n notebook) created(call caller, body string) item {
	n.t.Helper()
	answer := n.must(201, call("POST", notebookPath, body))
	apitest.AssertFitsDocument(n.t, "POST", notebookPath, answer)
	var created item
	decode(n.t, answer, &created)
	return created
}

func (n notebook) listed(call caller, query string) []item {
	n.t.Helper()
	answer := n.must(200, call("GET", notebookPath+query, ""))
	apitest.AssertFitsDocument(n.t, "GET", notebookPath, answer)
	var items []item
	decode(n.t, answer, &items)
	return items
}

func titles(items []item) string {
	names := make([]string, 0, len(items))
	for _, listed := range items {
		names = append(names, listed.Title)
	}
	return strings.Join(names, ",")
}

func assertTitles(t *testing.T, items []item, want string) {
	t.Helper()
	if got := titles(items); got != want {
		t.Fatalf("titles = %q, want %q", got, want)
	}
}

func assertAnswer(t *testing.T, answer apitest.Answer, wantStatus int, wantBody string) {
	t.Helper()
	if answer.Status != wantStatus || answer.Body != wantBody {
		t.Fatalf("status = %d, body = %s; want %d and %s", answer.Status, answer.Body, wantStatus, wantBody)
	}
}

func assertRefusedField(t *testing.T, answer apitest.Answer, field, findingType string) {
	t.Helper()
	var refusal struct {
		Detail []struct {
			Type     string `json:"type"`
			Location []any  `json:"loc"`
		} `json:"detail"`
	}
	if answer.Status != http.StatusUnprocessableEntity {
		t.Fatalf("status = %d, body = %s; want 422", answer.Status, answer.Body)
	}
	decode(t, answer, &refusal)
	for _, finding := range refusal.Detail {
		if finding.Type == findingType && slices.Contains(finding.Location, any(field)) {
			return
		}
	}
	t.Fatalf("body = %s; want a %s finding on %s", answer.Body, findingType, field)
}

func itemTarget(id int) string {
	return fmt.Sprintf("%s/%d", notebookPath, id)
}

func TestNotebookNeedsATerminalTokenOrASession(t *testing.T) {
	n := newNotebook(t)
	anonymous := n.server.Send("GET", notebookPath, "")
	assertAnswer(t, anonymous, 401, `{"detail":"Unauthorized"}`+"\n")
	unknownToken := n.terminal("not-a-token")("GET", notebookPath, "")
	assertAnswer(t, unknownToken, 401, `{"detail":"Unauthorized"}`+"\n")
}

func TestATokenWhoseTerminalRowIsGoneIsRefused(t *testing.T) {
	n := newNotebook(t)
	const terminalIDWithoutRow = 999
	n.tokens.Register(terminalIDWithoutRow, "orphan")
	assertAnswer(t, n.terminal("orphan")("GET", notebookPath, ""), 401, `{"detail":"Authentication required"}`+"\n")
}

func TestABrowserWriteNeedsTheCSRFToken(t *testing.T) {
	n := newNotebook(t)
	answer := n.server.Send("POST", notebookPath, `{"type":"todo","title":"a"}`, n.cookies[0])
	assertAnswer(t, answer, 403, `{"detail":"CSRF check Failed"}`+"\n")
}

func TestABrowserCreatesAndListsGlobalItems(t *testing.T) {
	n := newNotebook(t)
	created := n.created(n.browser, `{"type":"prompt","title":"Review","body":"Review the diff."}`)
	if created.Type != "prompt" || created.Title != "Review" || created.Body != "Review the diff." ||
		created.Done || created.ProjectID != nil || created.ID == 0 {
		t.Fatalf("created = %+v", created)
	}
	assertTitles(t, n.listed(n.browser, ""), "Review")
	assertTitles(t, n.listed(n.browser, "?scope=global"), "Review")
}

func TestTheNoteTypeIsRefused(t *testing.T) {
	n := newNotebook(t)
	existing := n.created(n.browser, `{"type":"todo","title":"a"}`)
	assertRefusedField(t, n.browser("POST", notebookPath, `{"type":"note","title":"a"}`), "type", "enum")
	assertRefusedField(t, n.browser("PUT", itemTarget(existing.ID), `{"type":"note","title":"a"}`), "type", "enum")
	assertTitles(t, n.listed(n.browser, ""), "a")
}

func TestAnItemBodyIsValidated(t *testing.T) {
	n := newNotebook(t)
	const maxTitleCharacters, maxBodyCharacters = 200, 100_000
	post := func(body string) apitest.Answer { return n.browser("POST", notebookPath, body) }
	assertRefusedField(t, post(`{"title":"a"}`), "type", "missing")
	assertRefusedField(t, post(`{"type":"todo"}`), "title", "missing")
	assertRefusedField(t, post(`{"type":"todo","title":""}`), "title", "string_too_short")
	assertRefusedField(t, post(fmt.Sprintf(`{"type":"todo","title":%q}`, strings.Repeat("a", maxTitleCharacters+1))),
		"title", "string_too_long")
	assertRefusedField(t, post(fmt.Sprintf(`{"type":"todo","title":"a","body":%q}`, strings.Repeat("a", maxBodyCharacters+1))),
		"body", "string_too_long")
	assertRefusedField(t, post(`{"type":"todo","title":"a","body":null}`), "body", "string_type")
	assertRefusedField(t, post(`{"type":"todo","title":"a","project_id":"x"}`), "project_id", "int_type")
	assertRefusedField(t, post(`{"type":"todo","title":"a","scope":3}`), "scope", "string_type")
	assertAnswer(t, post(`{`), 400, `{"detail":"Cannot parse request body"}`+"\n")
	n.created(n.browser, fmt.Sprintf(`{"type":"todo","title":%q,"body":%q}`,
		strings.Repeat("ä", maxTitleCharacters), strings.Repeat("ä", maxBodyCharacters)))
}

func TestABrowserReachesAProjectByItsID(t *testing.T) {
	n := newNotebook(t)
	projectID, _ := n.projectWithTerminal("website")
	created := n.created(n.browser, fmt.Sprintf(`{"type":"todo","title":"deploy","project_id":%d}`, projectID))
	if created.ProjectID == nil || *created.ProjectID != projectID {
		t.Fatalf("project_id = %v, want %d", created.ProjectID, projectID)
	}
	assertTitles(t, n.listed(n.browser, fmt.Sprintf("?project_id=%d", projectID)), "deploy")
	assertTitles(t, n.listed(n.browser, ""), "")
	global := n.created(n.browser, fmt.Sprintf(`{"type":"todo","title":"personal","project_id":%d,"scope":"global"}`, projectID))
	if global.ProjectID != nil {
		t.Fatalf("project_id = %v, want the global Notebook", *global.ProjectID)
	}
	assertAnswer(t, n.browser("POST", notebookPath, `{"type":"todo","title":"a","project_id":77}`), 404, notFoundAnswer)
	assertTitles(t, n.listed(n.browser, "?project_id=77"), "")
	assertRefusedField(t, n.browser("GET", notebookPath+"?project_id=x", ""), "project_id", "int_parsing")
}

func TestATerminalWritesToItsOwnProjectWhateverProjectItNames(t *testing.T) {
	n := newNotebook(t)
	websiteID, websiteToken := n.projectWithTerminal("website")
	apiID, _ := n.projectWithTerminal("api")
	website := n.terminal(websiteToken)
	created := n.created(website, fmt.Sprintf(`{"type":"todo","title":"deploy","project_id":%d}`, apiID))
	if created.ProjectID == nil || *created.ProjectID != websiteID {
		t.Fatalf("project_id = %v, want %d", created.ProjectID, websiteID)
	}
	global := n.created(website, `{"type":"prompt","title":"personal","scope":"global"}`)
	if global.ProjectID != nil {
		t.Fatalf("project_id = %v, want the global Notebook", *global.ProjectID)
	}
	assertTitles(t, n.listed(website, ""), "deploy")
	assertTitles(t, n.listed(website, fmt.Sprintf("?project_id=%d", apiID)), "deploy")
	assertTitles(t, n.listed(website, "?scope=global"), "personal")
}

func TestATerminalCannotReachAnotherProjectsItem(t *testing.T) {
	n := newNotebook(t)
	_, websiteToken := n.projectWithTerminal("website")
	apiID, apiToken := n.projectWithTerminal("api")
	website := n.terminal(websiteToken)
	foreign := n.created(n.terminal(apiToken), `{"type":"todo","title":"theirs"}`)

	assertAnswer(t, website("PUT", itemTarget(foreign.ID), `{"type":"todo","title":"mine now"}`), 404, notFoundAnswer)
	assertAnswer(t, website("POST", itemTarget(foreign.ID)+"/toggle-done", ""), 404, notFoundAnswer)
	assertAnswer(t, website("DELETE", itemTarget(foreign.ID), ""), 404, notFoundAnswer)
	assertTitles(t, n.listed(website, ""), "")

	unchanged := n.listed(n.browser, fmt.Sprintf("?project_id=%d", apiID))
	if len(unchanged) != 1 || unchanged[0].Title != "theirs" || unchanged[0].Done {
		t.Fatalf("the foreign item changed: %+v", unchanged)
	}
}

func TestATerminalReachesGlobalItemsAndItsOwn(t *testing.T) {
	n := newNotebook(t)
	_, token := n.projectWithTerminal("website")
	website := n.terminal(token)
	global := n.created(n.browser, `{"type":"todo","title":"personal"}`)
	own := n.created(website, `{"type":"todo","title":"deploy"}`)

	answer := n.must(200, website("POST", itemTarget(global.ID)+"/toggle-done", ""))
	apitest.AssertFitsDocument(t, "POST", toggleDonePath, answer)
	n.must(200, website("PUT", itemTarget(own.ID), `{"type":"todo","title":"deploy twice"}`))
	n.must(204, website("DELETE", itemTarget(global.ID), ""))
	assertTitles(t, n.listed(website, ""), "deploy twice")
	assertTitles(t, n.listed(website, "?scope=global"), "")
}

func TestNewTodosEnterAtTheTopAndOtherItemsFollowNewestFirst(t *testing.T) {
	n := newNotebook(t)
	n.created(n.browser, `{"type":"prompt","title":"prompt one"}`)
	n.created(n.browser, `{"type":"todo","title":"todo one"}`)
	n.created(n.browser, `{"type":"prompt","title":"prompt two"}`)
	n.created(n.browser, `{"type":"todo","title":"todo two"}`)
	n.created(n.browser, `{"type":"todo","title":"todo three"}`)
	assertTitles(t, n.listed(n.browser, ""), "todo three,todo two,todo one,prompt two,prompt one")
}

func TestReorderSetsTheOrderOfAScopesTodos(t *testing.T) {
	n := newNotebook(t)
	one := n.created(n.browser, `{"type":"todo","title":"one"}`)
	two := n.created(n.browser, `{"type":"todo","title":"two"}`)
	three := n.created(n.browser, `{"type":"todo","title":"three"}`)
	n.created(n.browser, `{"type":"prompt","title":"prompt"}`)

	answer := n.must(200, n.browser("POST", reorderPath,
		fmt.Sprintf(`{"todo_ids":[%d,%d,%d],"scope":"global"}`, two.ID, three.ID, one.ID)))
	apitest.AssertFitsDocument(t, "POST", reorderPath, answer)
	var reordered []item
	decode(t, answer, &reordered)
	assertTitles(t, reordered, "two,three,one")
	assertTitles(t, n.listed(n.browser, ""), "two,three,one,prompt")

	n.created(n.browser, `{"type":"todo","title":"four"}`)
	assertTitles(t, n.listed(n.browser, ""), "four,two,three,one,prompt")
}

func TestReorderWithAStaleIDSetIsAConflict(t *testing.T) {
	n := newNotebook(t)
	const staleAnswer = `{"detail":"The submitted ids do not match this scope's current todos; refetch and retry"}` + "\n"
	projectID, _ := n.projectWithTerminal("website")
	one := n.created(n.browser, `{"type":"todo","title":"one"}`)
	two := n.created(n.browser, `{"type":"todo","title":"two"}`)
	prompt := n.created(n.browser, `{"type":"prompt","title":"prompt"}`)
	elsewhere := n.created(n.browser, fmt.Sprintf(`{"type":"todo","title":"elsewhere","project_id":%d}`, projectID))
	reorder := func(ids ...int) apitest.Answer {
		encoded, _ := json.Marshal(ids)
		return n.browser("POST", reorderPath, fmt.Sprintf(`{"todo_ids":%s,"scope":"global"}`, encoded))
	}

	assertAnswer(t, reorder(one.ID), 409, staleAnswer)
	assertAnswer(t, reorder(one.ID, two.ID, elsewhere.ID), 409, staleAnswer)
	assertAnswer(t, reorder(one.ID, two.ID, prompt.ID), 409, staleAnswer)
	n.must(204, n.browser("DELETE", itemTarget(two.ID), ""))
	assertAnswer(t, reorder(one.ID, two.ID), 409, staleAnswer)
	assertAnswer(t, reorder(one.ID, one.ID), 400, `{"detail":"Duplicate todo ids in reorder request"}`+"\n")
	assertTitles(t, n.listed(n.browser, ""), "one,prompt")
}

func TestReorderNeedsAnExplicitScopeFromABrowser(t *testing.T) {
	n := newNotebook(t)
	projectID, token := n.projectWithTerminal("website")
	website := n.terminal(token)
	one := n.created(website, `{"type":"todo","title":"one"}`)
	two := n.created(website, `{"type":"todo","title":"two"}`)
	ids := fmt.Sprintf("[%d,%d]", one.ID, two.ID)

	assertAnswer(t, n.browser("POST", reorderPath, fmt.Sprintf(`{"todo_ids":%s}`, ids)), 400,
		`{"detail":"Reorder requires an explicit scope: scope=global or a project_id"}`+"\n")
	assertAnswer(t, n.browser("POST", reorderPath, fmt.Sprintf(`{"todo_ids":%s,"project_id":77}`, ids)), 404, notFoundAnswer)
	assertRefusedField(t, n.browser("POST", reorderPath, `{"scope":"global"}`), "todo_ids", "missing")
	assertRefusedField(t, n.browser("POST", reorderPath, `{"todo_ids":["a"],"scope":"global"}`), "todo_ids", "int_type")

	n.must(200, n.browser("POST", reorderPath, fmt.Sprintf(`{"todo_ids":%s,"project_id":%d}`, ids, projectID)))
	assertTitles(t, n.listed(website, ""), "one,two")
	n.must(200, website("POST", reorderPath, fmt.Sprintf(`{"todo_ids":[%d,%d]}`, two.ID, one.ID)))
	assertTitles(t, n.listed(website, ""), "two,one")
}

func TestUpdateReplacesAnItemAndMovesItBetweenTheLists(t *testing.T) {
	n := newNotebook(t)
	one := n.created(n.browser, `{"type":"todo","title":"one","body":"first"}`)
	n.created(n.browser, `{"type":"todo","title":"two"}`)
	prompt := n.created(n.browser, `{"type":"prompt","title":"prompt"}`)

	answer := n.must(200, n.browser("PUT", itemTarget(one.ID), `{"type":"todo","title":"one renamed"}`))
	apitest.AssertFitsDocument(t, "PUT", itemPath, answer)
	var renamed item
	decode(t, answer, &renamed)
	if renamed.Title != "one renamed" || renamed.Body != "" || renamed.ID != one.ID {
		t.Fatalf("renamed = %+v", renamed)
	}
	assertTitles(t, n.listed(n.browser, ""), "two,one renamed,prompt")

	n.must(200, n.browser("PUT", itemTarget(prompt.ID), `{"type":"todo","title":"was a prompt"}`))
	assertTitles(t, n.listed(n.browser, ""), "was a prompt,two,one renamed")

	n.must(200, n.browser("PUT", itemTarget(prompt.ID), `{"type":"prompt","title":"a prompt again"}`))
	assertTitles(t, n.listed(n.browser, ""), "two,one renamed,a prompt again")
	n.must(200, n.browser("POST", reorderPath, fmt.Sprintf(`{"todo_ids":[%d,%d],"scope":"global"}`, one.ID, one.ID+1)))

	assertAnswer(t, n.browser("PUT", itemTarget(999), `{"type":"todo","title":"a"}`), 404, notFoundAnswer)
	assertRefusedField(t, n.browser("PUT", notebookPath+"/x", `{"type":"todo","title":"a"}`), "item_id", "int_parsing")
}

func TestToggleDoneFlipsAnItemAndKeepsItsPlace(t *testing.T) {
	n := newNotebook(t)
	one := n.created(n.browser, `{"type":"todo","title":"one"}`)
	n.created(n.browser, `{"type":"todo","title":"two"}`)
	var toggled item
	decode(t, n.must(200, n.browser("POST", itemTarget(one.ID)+"/toggle-done", "")), &toggled)
	if !toggled.Done {
		t.Fatalf("toggled = %+v, want done", toggled)
	}
	assertTitles(t, n.listed(n.browser, ""), "two,one")
	decode(t, n.must(200, n.browser("POST", itemTarget(one.ID)+"/toggle-done", "")), &toggled)
	if toggled.Done {
		t.Fatalf("toggled = %+v, want not done", toggled)
	}
	assertAnswer(t, n.browser("POST", itemTarget(999)+"/toggle-done", ""), 404, notFoundAnswer)
}

func TestDeleteRemovesAnItem(t *testing.T) {
	n := newNotebook(t)
	one := n.created(n.browser, `{"type":"todo","title":"one"}`)
	answer := n.browser("DELETE", itemTarget(one.ID), "")
	assertAnswer(t, answer, 204, "")
	assertAnswer(t, n.browser("DELETE", itemTarget(one.ID), ""), 404, notFoundAnswer)
	assertTitles(t, n.listed(n.browser, ""), "")
}

func TestDeletingAProjectDeletesItsItems(t *testing.T) {
	n := newNotebook(t)
	projectID, token := n.projectWithTerminal("website")
	created := n.created(n.terminal(token), `{"type":"todo","title":"deploy"}`)
	n.must(204, n.browser("DELETE", fmt.Sprintf("/api/projects/%d", projectID), ""))
	assertAnswer(t, n.browser("DELETE", itemTarget(created.ID), ""), 404, notFoundAnswer)
}

func TestTodosCreatedAtOnceEachGetTheirOwnPlace(t *testing.T) {
	n := newNotebook(t)
	var group sync.WaitGroup
	for index := range concurrentTodos {
		group.Go(func() {
			n.browser("POST", notebookPath, fmt.Sprintf(`{"type":"todo","title":"todo %d"}`, index))
		})
	}
	group.Wait()
	todos := n.listed(n.browser, "")
	if len(todos) != concurrentTodos {
		t.Fatalf("%d todos listed, want %d", len(todos), concurrentTodos)
	}
	ids := make([]string, 0, len(todos))
	for index := len(todos) - 1; index >= 0; index-- {
		ids = append(ids, fmt.Sprint(todos[index].ID))
	}
	answer := n.browser("POST", reorderPath, fmt.Sprintf(`{"todo_ids":[%s],"scope":"global"}`, strings.Join(ids, ",")))
	var reordered []item
	decode(t, n.must(200, answer), &reordered)
	listed := n.listed(n.browser, "")
	for index := range listed {
		if listed[index].ID != reordered[index].ID {
			t.Fatalf("listed order %s differs from the reordered order %s", titles(listed), titles(reordered))
		}
	}
}
