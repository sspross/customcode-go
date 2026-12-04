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
