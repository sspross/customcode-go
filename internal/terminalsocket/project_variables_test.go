package terminalsocket_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"reflect"
	"testing"

	"github.com/sspross/customcode-go/internal/apitest"
	_ "github.com/sspross/customcode-go/internal/rucksack"
	"github.com/sspross/customcode-go/internal/wire"
)

const (
	spawnCommandPath  = "/api/projects/{project_id}/spawn-command"
	deployKey         = "deploy-key-4711"
	tokenPlaceholder  = "<terminal-token>"
	loginShellCommand = "$SHELL -l"
)

func (s stack) put(path, body string) apitest.Answer {
	s.t.Helper()
	answer := s.server.Send(http.MethodPut, path, body, s.cookies...)
	if answer.Status != http.StatusOK {
		s.t.Fatalf("PUT %s %s: status = %d, body = %s; want 200", path, body, answer.Status, answer.Body)
	}
	return answer
}

func (s stack) variable(body string, projectIDs ...int) int {
	s.t.Helper()
	var listed struct {
		Env []struct {
			ID int `json:"id"`
		} `json:"env"`
	}
	s.post(http.StatusCreated, "/api/rucksack/env", body, &listed)
	id := listed.Env[len(listed.Env)-1].ID
	reach, err := json.Marshal(map[string][]int{"project_ids": append([]int{}, projectIDs...)})
	if err != nil {
		s.t.Fatal(err)
	}
	s.put(fmt.Sprintf("/api/env/%d/projects", id), string(reach))
	return id
}

func (s stack) secondProjectOn(place workplace) workplace {
	s.t.Helper()
	var project struct {
		ID int `json:"id"`
	}
	s.post(http.StatusCreated, "/api/projects",
		fmt.Sprintf(`{"name":"notes","machine_id":%d,"remote_dir":"~/notes"}`, place.machine.ID), &project)
	var opened struct {
		SessionID int `json:"session_id"`
	}
	s.post(http.StatusOK, fmt.Sprintf("/api/projects/%d/open", project.ID), "", &opened)
	return workplace{machine: place.machine, projectID: project.ID, sessionID: opened.SessionID, terminalID: s.newTerminal(opened.SessionID)}
}

type spawnPreview struct {
	Dir   string            `json:"dir"`
	Env   map[string]string `json:"env"`
	Shell string            `json:"shell"`
}

func (s stack) preview(projectID int) spawnPreview {
	s.t.Helper()
	answer := s.server.Get(fmt.Sprintf("/api/projects/%d/spawn-command", projectID), s.cookies...)
	if answer.Status != http.StatusOK {
		s.t.Fatalf("spawn preview of project %d: status = %d, body = %s", projectID, answer.Status, answer.Body)
	}
	apitest.AssertFitsDocument(s.t, http.MethodGet, spawnCommandPath, answer)
	var preview spawnPreview
	if err := json.Unmarshal([]byte(answer.Body), &preview); err != nil {
		s.t.Fatalf("spawn preview %s: %v", answer.Body, err)
	}
	return preview
}

func (s stack) environmentSpawnedFor(place workplace, outpost interface{ Next() wire.Message }) map[string]string {
	s.t.Helper()
	s.view(place.terminalID)
	spawn, isSpawn := outpost.Next().(wire.Spawn)
	if !isSpawn || spawn.TerminalID != uint32(place.terminalID) {
		s.t.Fatalf("the Outpost got %#v; want the spawn of terminal %d", spawn, place.terminalID)
	}
	return spawn.Env
}

func TestATickedVariableReachesOnlyTheTerminalsOfItsProjects(t *testing.T) {
	stack := newStack(t)
	website := stack.workplace()
	notes := stack.secondProjectOn(website)
	stack.variable(`{"name":"DEPLOY_TARGET","value":"staging"}`, website.projectID)
	stack.variable(`{"name":"UNTICKED","value":"nowhere"}`)
	outpost := stack.connectReporting(website.machine, wire.ConfigStates{})

	inWebsite := stack.environmentSpawnedFor(website, outpost)
	inNotes := stack.environmentSpawnedFor(notes, outpost)

	wantInWebsite := map[string]string{"CLAUDE_CODE_DISABLE_MOUSE_CLICKS": "1", "TERM": "xterm-256color", "DEPLOY_TARGET": "staging"}
	wantInNotes := map[string]string{"CLAUDE_CODE_DISABLE_MOUSE_CLICKS": "1", "TERM": "xterm-256color"}
	if !reflect.DeepEqual(inWebsite, wantInWebsite) {
		t.Errorf("environment in the ticked Project = %v; want %v", inWebsite, wantInWebsite)
	}
	if !reflect.DeepEqual(inNotes, wantInNotes) {
		t.Errorf("environment in the other Project = %v; want %v", inNotes, wantInNotes)
	}
}

func TestAProjectVariableOverridesTheTerminalDefault(t *testing.T) {
	stack := newStack(t)
	place := stack.workplace()
	stack.variable(`{"name":"CLAUDE_CODE_DISABLE_MOUSE_CLICKS","value":"0"}`, place.projectID)
	outpost := stack.connectReporting(place.machine, wire.ConfigStates{})

	if got := stack.environmentSpawnedFor(place, outpost)["CLAUDE_CODE_DISABLE_MOUSE_CLICKS"]; got != "0" {
		t.Fatalf("CLAUDE_CODE_DISABLE_MOUSE_CLICKS = %q; want the Project's 0", got)
	}
}

func TestASecretReachesTheShellAndIsMaskedInThePreview(t *testing.T) {
	stack := newStack(t)
	place := stack.workplace()
	stack.variable(`{"name":"DEPLOY_KEY","value":"`+deployKey+`","secret":true}`, place.projectID)
	stack.variable(`{"name":"DEPLOY_TARGET","value":"staging"}`, place.projectID)
	outpost := stack.connectReporting(place.machine, wire.ConfigStates{"claude": applied()})

	preview := stack.preview(place.projectID)
	spawned := stack.environmentSpawnedFor(place, outpost)

	wantPreview := spawnPreview{
		Dir:   websiteDirectory,
		Shell: loginShellCommand,
		Env: map[string]string{
			"CLAUDE_CODE_DISABLE_MOUSE_CLICKS": "1",
			"DEPLOY_KEY":                       "",
			"DEPLOY_TARGET":                    "staging",
			"TERM":                             "xterm-256color",
			"CLAUDE_CONFIG_DIR":                claudeConfigDir,
			"CUSTOMCODE_TERMINAL_ID":           tokenPlaceholder,
			"CUSTOMCODE_URL":                   activeEndpoint,
		},
	}
	if !reflect.DeepEqual(preview, wantPreview) {
		t.Errorf("preview = %+v; want %+v", preview, wantPreview)
	}
	if spawned["DEPLOY_KEY"] != deployKey || spawned["DEPLOY_TARGET"] != "staging" {
		t.Errorf("spawned environment = %v; want the secret and the target in it", spawned)
	}
}

func TestThePreviewOfAProjectOnADisconnectedMachinePointsAtNoConfigDir(t *testing.T) {
	stack := newStack(t)
	place := stack.workplace()
	stack.variable(`{"name":"DEPLOY_TARGET","value":"staging"}`, place.projectID)

	want := spawnPreview{
		Dir:   websiteDirectory,
		Shell: loginShellCommand,
		Env:   map[string]string{"CLAUDE_CODE_DISABLE_MOUSE_CLICKS": "1", "DEPLOY_TARGET": "staging", "TERM": "xterm-256color"},
	}
	if got := stack.preview(place.projectID); !reflect.DeepEqual(got, want) {
		t.Fatalf("preview = %+v; want %+v", got, want)
	}
}

func TestThePreviewNeedsASessionAndAnExistingProject(t *testing.T) {
	stack := newStack(t)
	place := stack.workplace()
	target := fmt.Sprintf("/api/projects/%d/spawn-command", place.projectID)

	if answer := stack.server.Get(target); answer.Status != http.StatusUnauthorized {
		t.Errorf("without a session: status = %d; want 401", answer.Status)
	}
	if answer := stack.server.Get(fmt.Sprintf("/api/projects/%d/spawn-command", place.projectID+1), stack.cookies...); answer.Status != http.StatusNotFound {
		t.Errorf("unknown project: status = %d, body = %s; want 404", answer.Status, answer.Body)
	}
}

func TestASecretSavedWithTheMaskItWasReadWithKeepsItsValue(t *testing.T) {
	stack := newStack(t)
	place := stack.workplace()
	id := stack.variable(`{"name":"DEPLOY_KEY","value":"`+deployKey+`","secret":true}`, place.projectID)
	outpost := stack.connectReporting(place.machine, wire.ConfigStates{})

	stack.put(fmt.Sprintf("/api/env/%d", id), `{"name":"RELEASE_KEY","value":"","secret":true}`)

	spawned := stack.environmentSpawnedFor(place, outpost)
	if _, kept := spawned["DEPLOY_KEY"]; kept || spawned["RELEASE_KEY"] != deployKey {
		t.Fatalf("spawned environment = %v; want RELEASE_KEY with the stored value", spawned)
	}
}

func TestASecretSavedWithANewValueCarriesTheNewValue(t *testing.T) {
	stack := newStack(t)
	place := stack.workplace()
	id := stack.variable(`{"name":"DEPLOY_KEY","value":"`+deployKey+`","secret":true}`, place.projectID)
	outpost := stack.connectReporting(place.machine, wire.ConfigStates{})

	stack.put(fmt.Sprintf("/api/env/%d", id), `{"name":"DEPLOY_KEY","value":"rotated-0815","secret":true}`)

	if got := stack.environmentSpawnedFor(place, outpost)["DEPLOY_KEY"]; got != "rotated-0815" {
		t.Fatalf("DEPLOY_KEY = %q; want the rotated value", got)
	}
}
