package rucksack_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"testing"

	"github.com/sspross/customcode-go/internal/agentconfig"
	"github.com/sspross/customcode-go/internal/apitest"
	_ "github.com/sspross/customcode-go/internal/rucksack"
)

const (
	rucksackPath  = "/api/rucksack"
	filePath      = "/api/rucksack/config-dir/file"
	directoryPath = "/api/rucksack/config-dir/directory"
	overridePath  = "/api/rucksack/config-dir/override"
)

type client struct {
	t       *testing.T
	server  apitest.Server
	cookies []*http.Cookie
}

func loggedIn(t *testing.T) client {
	t.Helper()
	server := apitest.NewServer(t)
	return client{t: t, server: server, cookies: server.LogIn(t)}
}

func (c client) send(method, path, body string) apitest.Answer {
	c.t.Helper()
	return c.server.Send(method, path, body, c.cookies...)
}

func (c client) sendFitting(wantStatus int, method, path, target, body string) apitest.Answer {
	c.t.Helper()
	answer := c.send(method, target, body)
	if answer.Status != wantStatus {
		c.t.Fatalf("%s %s %s: status = %d, body = %s; want %d", method, target, body, answer.Status, answer.Body, wantStatus)
	}
	apitest.AssertFitsDocument(c.t, method, path, answer)
	return answer
}

func (c client) assertRefused(wantStatus int, wantDetail, method, target, body string) {
	c.t.Helper()
	answer := c.send(method, target, body)
	var refusal struct {
		Detail string `json:"detail"`
	}
	if err := json.Unmarshal([]byte(answer.Body), &refusal); err != nil {
		c.t.Fatalf("%s %s: status = %d, body = %s: %v", method, target, answer.Status, answer.Body, err)
	}
	if answer.Status != wantStatus || refusal.Detail != wantDetail {
		c.t.Fatalf("%s %s %s:\n got %d %q\nwant %d %q", method, target, body, answer.Status, refusal.Detail, wantStatus, wantDetail)
	}
}

func (c client) assertInvalidInput(method, target, body, wantLocation string) {
	c.t.Helper()
	answer := c.send(method, target, body)
	var refusal struct {
		Detail []struct {
			Location []string `json:"loc"`
		} `json:"detail"`
	}
	if err := json.Unmarshal([]byte(answer.Body), &refusal); err != nil || answer.Status != http.StatusUnprocessableEntity {
		c.t.Fatalf("%s %s %s: status = %d, body = %s; want a 422 with a list of findings", method, target, body, answer.Status, answer.Body)
	}
	if len(refusal.Detail) != 1 || len(refusal.Detail[0].Location) == 0 {
		c.t.Fatalf("%s %s %s: findings = %s; want one", method, target, body, answer.Body)
	}
	location := refusal.Detail[0].Location
	if got := location[len(location)-1]; got != wantLocation {
		c.t.Fatalf("%s %s %s: finding at %q, want %q", method, target, body, got, wantLocation)
	}
}

func fileAt(endpoint, section, path string) string {
	return endpoint + "?" + url.Values{"path": {path}, "section": {section}}.Encode()
}

func jsonBody(t *testing.T, fields map[string]string) string {
	t.Helper()
	encoded, err := json.Marshal(fields)
	if err != nil {
		t.Fatal(err)
	}
	return string(encoded)
}

func (c client) create(section, path, text string) {
	c.t.Helper()
	c.sendFitting(http.StatusCreated, "POST", filePath, filePath,
		jsonBody(c.t, map[string]string{"path": path, "section": section, "text": text}))
}

func (c client) withShippedFiles() {
	c.t.Helper()
	if err := agentconfig.WriteToStore(context.Background(), c.server.Config); err != nil {
		c.t.Fatalf("write the shipped files: %v", err)
	}
}

func (c client) withImportedSkill(ownerRepo, section string, paths ...string) {
	c.t.Helper()
	database := c.server.Store.DB()
	result, err := database.ExecContext(context.Background(),
		"INSERT INTO skill_source (owner_repo, tracked_ref, imported_at) VALUES (?, 'main', '2026-12-04 12:00:00.000000')",
		ownerRepo)
	if err != nil {
		c.t.Fatalf("insert skill source %s: %v", ownerRepo, err)
	}
	sourceID, err := result.LastInsertId()
	if err != nil {
		c.t.Fatal(err)
	}
	for _, path := range paths {
		if _, err := database.ExecContext(context.Background(),
			"INSERT INTO config_file (section, path, content, source_id) VALUES (?, ?, 'imported', ?)",
			section, path, sourceID); err != nil {
			c.t.Fatalf("insert imported %s: %v", path, err)
		}
	}
}

type listing struct {
	ConfigDir struct {
		Files []struct {
			Path           string  `json:"path"`
			Section        string  `json:"section"`
			SizeBytes      int     `json:"size_bytes"`
			ReadOnly       bool    `json:"read_only"`
			ReadOnlyReason *string `json:"read_only_reason"`
			DeployOwned    bool    `json:"deploy_owned"`
			Override       struct {
				Kind   string  `json:"kind"`
				Unit   *string `json:"unit"`
				Path   *string `json:"path"`
				Reason *string `json:"reason"`
			} `json:"override"`
		} `json:"files"`
		Resolved map[string][]struct {
			Path    string `json:"path"`
			Section string `json:"section"`
		} `json:"resolved"`
		MachineLocal   map[string][]string `json:"machine_local"`
		HarnessTargets map[string]string   `json:"harness_targets"`
	} `json:"config_dir"`
	Env          []json.RawMessage `json:"env"`
	SkillSources []json.RawMessage `json:"skill_sources"`
}

func (c client) listing() listing {
	c.t.Helper()
	answer := c.sendFitting(http.StatusOK, "GET", rucksackPath, rucksackPath, "")
	var listed listing
	if err := json.Unmarshal([]byte(answer.Body), &listed); err != nil {
		c.t.Fatalf("listing %s: %v", answer.Body, err)
	}
	return listed
}

func text(value *string) string {
	if value == nil {
		return "<null>"
	}
	return *value
}
