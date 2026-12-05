package workspace_test

import (
	"testing"

	"github.com/sspross/customcode-go/internal/apitest"
	_ "github.com/sspross/customcode-go/internal/workspace"
)

var listPaths = []string{"/api/machines", "/api/projects"}

func TestAnEmptyWorkspaceListsNoMachinesAndNoProjects(t *testing.T) {
	server := apitest.NewServer(t)
	cookies := server.LogIn(t)
	for _, path := range listPaths {
		answer := server.Get(path, cookies...)

		if answer.Status != 200 || answer.Body != "[]\n" {
			t.Errorf("%s: status = %d, body = %s; want 200 and []", path, answer.Status, answer.Body)
		}
		apitest.AssertFitsDocument(t, "GET", path, answer)
	}
}

func TestWithoutASessionTheListsAre401(t *testing.T) {
	server := apitest.NewServer(t)
	for _, path := range listPaths {
		answer := server.Get(path)

		want := `{"detail":"Unauthorized"}` + "\n"
		if answer.Status != 401 || answer.Body != want {
			t.Errorf("%s: status = %d, body = %s; want 401 and %s", path, answer.Status, answer.Body, want)
		}
	}
}

func TestWithoutASessionEveryWorkspaceWriteIs401(t *testing.T) {
	server := apitest.NewServer(t)
	for _, route := range [][2]string{
		{"POST", "/api/machines"},
		{"PATCH", "/api/machines/1"},
		{"DELETE", "/api/machines/1"},
		{"POST", "/api/projects"},
		{"PATCH", "/api/projects/1"},
		{"DELETE", "/api/projects/1"},
		{"POST", "/api/projects/1/open"},
		{"POST", "/api/sessions/1/terminals"},
		{"DELETE", "/api/terminals/1"},
		{"PUT", "/api/sessions/1/layout"},
	} {
		answer := server.Send(route[0], route[1], "")

		want := `{"detail":"Unauthorized"}` + "\n"
		if answer.Status != 401 || answer.Body != want {
			t.Errorf("%s %s: status = %d, body = %s; want 401 and %s", route[0], route[1], answer.Status, answer.Body, want)
		}
	}
}
