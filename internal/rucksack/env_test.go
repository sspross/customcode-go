package rucksack_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"reflect"
	"strings"
	"testing"

	_ "github.com/sspross/customcode-go/internal/workspace"
)

const (
	createEnvPath   = "/api/rucksack/env"
	envItemPath     = "/api/env/{env_id}"
	envProjectsPath = "/api/env/{env_id}/projects"
	projectsPath    = "/api/projects"
)

type envItem struct {
	ID         int    `json:"id"`
	Name       string `json:"name"`
	Value      string `json:"value"`
	Secret     bool   `json:"secret"`
	ProjectIDs []int  `json:"project_ids"`
}

func envTarget(id int) string         { return fmt.Sprintf("/api/env/%d", id) }
func envProjectsTarget(id int) string { return envTarget(id) + "/projects" }

func (c client) env() []envItem {
	c.t.Helper()
	items := []envItem{}
	for _, raw := range c.listing().Env {
		var item envItem
		if err := json.Unmarshal(raw, &item); err != nil {
			c.t.Fatalf("env item %s: %v", raw, err)
		}
		items = append(items, item)
	}
	return items
}

func (c client) createEnv(body string) envItem {
	c.t.Helper()
	c.sendFitting(http.StatusCreated, "POST", createEnvPath, createEnvPath, body)
	listed := c.env()
	return listed[len(listed)-1]
}

func (c client) envItemFrom(answerBody string) envItem {
	c.t.Helper()
	var item envItem
	if err := json.Unmarshal([]byte(answerBody), &item); err != nil {
		c.t.Fatalf("env item %s: %v", answerBody, err)
	}
	return item
}

func (c client) updateEnv(id int, body string) envItem {
	c.t.Helper()
	return c.envItemFrom(c.sendFitting(http.StatusOK, "PUT", envItemPath, envTarget(id), body).Body)
}

func (c client) setEnvProjects(id int, body string) envItem {
	c.t.Helper()
	return c.envItemFrom(c.sendFitting(http.StatusOK, "PUT", envProjectsPath, envProjectsTarget(id), body).Body)
}

func (c client) project(name string) int {
	c.t.Helper()
	answer := c.send("POST", projectsPath, `{"name":"`+name+`","remote_dir":"~/`+name+`"}`)
	var created struct {
		ID int `json:"id"`
	}
	if err := json.Unmarshal([]byte(answer.Body), &created); err != nil || answer.Status != http.StatusCreated {
		c.t.Fatalf("create project %s: status = %d, body = %s", name, answer.Status, answer.Body)
	}
	return created.ID
}

func TestACreatedVariableIsListedWithItsValueAndNoProjects(t *testing.T) {
	rucksack := loggedIn(t)

	rucksack.createEnv(`{"name":"EDITOR","value":"vim"}`)
	rucksack.createEnv(`{"name":"PAGER"}`)

	got := rucksack.env()
	want := []envItem{
		{ID: got[0].ID, Name: "EDITOR", Value: "vim", ProjectIDs: []int{}},
		{ID: got[1].ID, Name: "PAGER", Value: "", ProjectIDs: []int{}},
	}
	if !reflect.DeepEqual(got, want) || got[0].ID == got[1].ID {
		t.Fatalf("env = %+v; want %+v", got, want)
	}
}

func TestTheEnvEndpointsNeedASession(t *testing.T) {
	rucksack := loggedIn(t)
	created := rucksack.createEnv(`{"name":"EDITOR","value":"vim"}`)
	for _, sent := range [][3]string{
		{"POST", createEnvPath, `{"name":"PAGER"}`},
		{"PUT", envTarget(created.ID), `{"name":"EDITOR","value":"nano"}`},
		{"PUT", envProjectsTarget(created.ID), `{"project_ids":[]}`},
		{"DELETE", envTarget(created.ID), ""},
	} {
		if answer := rucksack.server.Send(sent[0], sent[1], sent[2]); answer.Status != http.StatusUnauthorized && answer.Status != http.StatusForbidden {
			t.Errorf("%s %s without a session: status = %d; want a refusal", sent[0], sent[1], answer.Status)
		}
	}
	if got := rucksack.env(); len(got) != 1 || got[0].Value != "vim" {
		t.Fatalf("env = %+v; want it untouched", got)
	}
}

func TestAReservedNameIsRefusedOnCreateAndOnUpdate(t *testing.T) {
	rucksack := loggedIn(t)
	created := rucksack.createEnv(`{"name":"EDITOR","value":"vim"}`)

	for _, name := range []string{
		"TERM", "CUSTOMCODE_TERMINAL_ID", "CUSTOMCODE_URL",
		"CLAUDE_CONFIG_DIR", "PI_CODING_AGENT_DIR", "OPENCODE_CONFIG_DIR", "CODEX_HOME",
	} {
		wantDetail := "'" + name + "' is a reserved environment variable name and cannot be set"
		body := `{"name":"` + name + `","value":"mine"}`
		rucksack.assertRefused(http.StatusUnprocessableEntity, wantDetail, "POST", createEnvPath, body)
		rucksack.assertRefused(http.StatusUnprocessableEntity, wantDetail, "PUT", envTarget(created.ID), body)
	}

	if got := rucksack.env(); len(got) != 1 || got[0].Name != "EDITOR" {
		t.Fatalf("env = %+v; want only EDITOR", got)
	}
}

func TestASecondVariableOfTheSameNameIsRefused(t *testing.T) {
	rucksack := loggedIn(t)
	rucksack.createEnv(`{"name":"EDITOR","value":"vim"}`)
	pager := rucksack.createEnv(`{"name":"PAGER","value":"less"}`)
	const wantDetail = "An environment variable named 'EDITOR' already exists."

	rucksack.assertRefused(http.StatusConflict, wantDetail, "POST", createEnvPath, `{"name":"EDITOR","value":"nano"}`)
	rucksack.assertRefused(http.StatusConflict, wantDetail, "PUT", envTarget(pager.ID), `{"name":"EDITOR","value":"less"}`)

	got := rucksack.env()
	if len(got) != 2 || got[0].Value != "vim" || got[1].Name != "PAGER" {
		t.Fatalf("env = %+v; want EDITOR=vim and PAGER", got)
	}
}

func TestASecretIsNeverReturned(t *testing.T) {
	rucksack := loggedIn(t)
	const secretValue = "hunter2-4711"

	created := rucksack.sendFitting(http.StatusCreated, "POST", createEnvPath, createEnvPath,
		`{"name":"API_KEY","value":"`+secretValue+`","secret":true}`)
	item := rucksack.env()[0]
	renamed := rucksack.sendFitting(http.StatusOK, "PUT", envItemPath, envTarget(item.ID), `{"name":"API_TOKEN","value":"","secret":true}`)
	reached := rucksack.sendFitting(http.StatusOK, "PUT", envProjectsPath, envProjectsTarget(item.ID), `{"project_ids":[]}`)
	listed := rucksack.sendFitting(http.StatusOK, "GET", rucksackPath, rucksackPath, "")

	for name, answer := range map[string]string{"create": created.Body, "update": renamed.Body, "projects": reached.Body, "listing": listed.Body} {
		if strings.Contains(answer, secretValue) {
			t.Errorf("the %s answer %s holds the secret", name, answer)
		}
	}
	if want := (envItem{ID: item.ID, Name: "API_KEY", Value: "", Secret: true, ProjectIDs: []int{}}); !reflect.DeepEqual(item, want) {
		t.Fatalf("item = %+v; want %+v", item, want)
	}
}

func TestAnUpdateReplacesNameValueAndSecrecy(t *testing.T) {
	rucksack := loggedIn(t)
	created := rucksack.createEnv(`{"name":"EDITOR","value":"vim"}`)

	updated := rucksack.updateEnv(created.ID, `{"name":"VISUAL","value":"nano"}`)

	want := envItem{ID: created.ID, Name: "VISUAL", Value: "nano", ProjectIDs: []int{}}
	if !reflect.DeepEqual(updated, want) || !reflect.DeepEqual(rucksack.env(), []envItem{want}) {
		t.Fatalf("updated = %+v, listed = %+v; want %+v", updated, rucksack.env(), want)
	}
}

func TestAVariableIsSavedUnderItsOwnName(t *testing.T) {
	rucksack := loggedIn(t)
	created := rucksack.createEnv(`{"name":"EDITOR","value":"vim"}`)

	if updated := rucksack.updateEnv(created.ID, `{"name":"EDITOR","value":"nano"}`); updated.Value != "nano" {
		t.Fatalf("updated = %+v; want the value nano", updated)
	}
}

func TestAnUnknownVariableIsNotFound(t *testing.T) {
	rucksack := loggedIn(t)
	const missing = 4711

	rucksack.assertRefused(http.StatusNotFound, "Not Found", "PUT", envTarget(missing), `{"name":"EDITOR"}`)
	rucksack.assertRefused(http.StatusNotFound, "Not Found", "PUT", envProjectsTarget(missing), `{"project_ids":[]}`)
	rucksack.assertRefused(http.StatusNotFound, "Not Found", "DELETE", envTarget(missing), "")
}

func TestADeletedVariableIsGone(t *testing.T) {
	rucksack := loggedIn(t)
	editor := rucksack.createEnv(`{"name":"EDITOR","value":"vim"}`)
	rucksack.createEnv(`{"name":"PAGER","value":"less"}`)
	rucksack.setEnvProjects(editor.ID, fmt.Sprintf(`{"project_ids":[%d]}`, rucksack.project("notes")))

	answer := rucksack.sendFitting(http.StatusNoContent, "DELETE", envItemPath, envTarget(editor.ID), "")

	if got := rucksack.env(); answer.Body != "" || len(got) != 1 || got[0].Name != "PAGER" {
		t.Fatalf("body = %q, env = %+v; want only PAGER left", answer.Body, got)
	}
}

func TestSettingProjectsReplacesTheWholeSet(t *testing.T) {
	rucksack := loggedIn(t)
	notes, site, tools := rucksack.project("notes"), rucksack.project("site"), rucksack.project("tools")
	created := rucksack.createEnv(`{"name":"EDITOR","value":"vim"}`)

	first := rucksack.setEnvProjects(created.ID, fmt.Sprintf(`{"project_ids":[%d,%d,%d]}`, site, notes, site))
	second := rucksack.setEnvProjects(created.ID, fmt.Sprintf(`{"project_ids":[%d]}`, tools))

	if want := []int{notes, site}; !reflect.DeepEqual(first.ProjectIDs, want) {
		t.Errorf("first reach = %v; want %v", first.ProjectIDs, want)
	}
	if want := []int{tools}; !reflect.DeepEqual(second.ProjectIDs, want) || !reflect.DeepEqual(rucksack.env()[0].ProjectIDs, want) {
		t.Errorf("second reach = %v, listed %v; want %v", second.ProjectIDs, rucksack.env()[0].ProjectIDs, want)
	}
	if cleared := rucksack.setEnvProjects(created.ID, `{}`); len(cleared.ProjectIDs) != 0 {
		t.Errorf("reach after an empty set = %v; want none", cleared.ProjectIDs)
	}
}

func TestAProjectThatDoesNotExistLeavesTheReachAsItWas(t *testing.T) {
	rucksack := loggedIn(t)
	notes := rucksack.project("notes")
	created := rucksack.createEnv(`{"name":"EDITOR","value":"vim"}`)
	rucksack.setEnvProjects(created.ID, fmt.Sprintf(`{"project_ids":[%d]}`, notes))

	rucksack.assertRefused(http.StatusUnprocessableEntity, "env reaches a Project that does not exist",
		"PUT", envProjectsTarget(created.ID), fmt.Sprintf(`{"project_ids":[%d]}`, notes+1))

	if got := rucksack.env()[0].ProjectIDs; !reflect.DeepEqual(got, []int{notes}) {
		t.Fatalf("reach = %v; want it still [%d]", got, notes)
	}
}

func TestADeletedProjectLeavesTheReachOfAVariable(t *testing.T) {
	rucksack := loggedIn(t)
	notes, site := rucksack.project("notes"), rucksack.project("site")
	created := rucksack.createEnv(`{"name":"EDITOR","value":"vim"}`)
	rucksack.setEnvProjects(created.ID, fmt.Sprintf(`{"project_ids":[%d,%d]}`, notes, site))

	if answer := rucksack.send("DELETE", fmt.Sprintf("%s/%d", projectsPath, notes), ""); answer.Status != http.StatusNoContent {
		t.Fatalf("delete project: status = %d, body = %s", answer.Status, answer.Body)
	}

	if got := rucksack.env()[0].ProjectIDs; !reflect.DeepEqual(got, []int{site}) {
		t.Fatalf("reach = %v; want [%d]", got, site)
	}
}

func TestMalformedEnvInputIsRefusedFieldByField(t *testing.T) {
	rucksack := loggedIn(t)
	created := rucksack.createEnv(`{"name":"EDITOR","value":"vim"}`)
	tooLongName := strings.Repeat("N", 201)
	tooLongValue := strings.Repeat("v", 100001)

	rucksack.assertInvalidInput("POST", createEnvPath, `{"value":"vim"}`, "name")
	rucksack.assertInvalidInput("POST", createEnvPath, `{"name":""}`, "name")
	rucksack.assertInvalidInput("POST", createEnvPath, `{"name":"`+tooLongName+`"}`, "name")
	rucksack.assertInvalidInput("POST", createEnvPath, `{"name":"PAGER","value":"`+tooLongValue+`"}`, "value")
	rucksack.assertInvalidInput("POST", createEnvPath, `{"name":"PAGER","value":7}`, "value")
	rucksack.assertInvalidInput("POST", createEnvPath, `{"name":"PAGER","secret":"yes"}`, "secret")
	rucksack.assertInvalidInput("PUT", envTarget(created.ID), `{"value":"vim"}`, "name")
	rucksack.assertInvalidInput("PUT", "/api/env/first", `{"name":"PAGER"}`, "env_id")
	rucksack.assertInvalidInput("PUT", envProjectsTarget(created.ID), `{"project_ids":"all"}`, "project_ids")
	rucksack.assertInvalidInput("PUT", envProjectsTarget(created.ID), `{"project_ids":["notes"]}`, "project_ids")

	if got := rucksack.env(); len(got) != 1 {
		t.Fatalf("env = %+v; want only EDITOR", got)
	}
}
