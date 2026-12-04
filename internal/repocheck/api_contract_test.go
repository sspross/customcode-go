package repocheck_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sspross/customcode-go/internal/httpserver"
	"github.com/sspross/customcode-go/internal/openapi"
	_ "github.com/sspross/customcode-go/internal/servercli"
)

const (
	openAPIDocumentPath   = "api/openapi.json"
	pendingOperationsPath = "api/pending-operations.txt"
	generatedGoTypesPath  = "internal/api/types.gen.go"
)

func repositoryFile(t *testing.T, path string) []byte {
	t.Helper()
	content, err := os.ReadFile(filepath.Join(repositoryRoot(t), filepath.FromSlash(path)))
	if err != nil {
		t.Fatal(err)
	}
	return content
}

func TestServedAPIRoutesEqualTheOperationsOfTheDocument(t *testing.T) {
	operations, err := openapi.Operations(repositoryFile(t, openAPIDocumentPath))
	if err != nil {
		t.Fatal(err)
	}
	pending := openapi.PendingOperations(repositoryFile(t, pendingOperationsPath))

	findings := openapi.RouteFindings(httpserver.RegisteredPatterns(), operations, pending)

	if len(findings) != 0 {
		t.Errorf("routes and %s differ; a served operation has a route, is in the document and is deleted from %s:\n%s",
			openAPIDocumentPath, pendingOperationsPath, strings.Join(findings, "\n"))
	}
}

func TestGeneratedGoTypesAreWhatTheDocumentGenerates(t *testing.T) {
	want, err := openapi.GoTypes(repositoryFile(t, openAPIDocumentPath), "api", "make schema from "+openAPIDocumentPath)
	if err != nil {
		t.Fatal(err)
	}

	if string(repositoryFile(t, generatedGoTypesPath)) != string(want) {
		t.Errorf("%s is not what %s generates: run make schema", generatedGoTypesPath, openAPIDocumentPath)
	}
}
