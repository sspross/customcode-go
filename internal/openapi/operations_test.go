package openapi_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/sspross/customcode-go/internal/openapi"
)

func TestOperationsListsEveryMethodOfEveryPathSorted(t *testing.T) {
	document := `{"paths": {
		"/api/projects/{project_id}": {"patch": {}, "delete": {}, "parameters": []},
		"/api/me": {"get": {}}
	}}`

	operations, err := openapi.Operations([]byte(document))
	if err != nil {
		t.Fatalf("Operations: %v", err)
	}

	want := []string{"DELETE /api/projects/{project_id}", "GET /api/me", "PATCH /api/projects/{project_id}"}
	if !slices.Equal(operations, want) {
		t.Fatalf("operations = %q, want %q", operations, want)
	}
}

func TestOperationsRefusesADocumentThatIsNotJSON(t *testing.T) {
	if _, err := openapi.Operations([]byte("paths:")); err == nil {
		t.Fatal("Operations took a document that is not JSON")
	}
}

func TestRouteFindingsAreEmptyWhenEveryOperationIsServedOrPending(t *testing.T) {
	findings := openapi.RouteFindings(
		[]string{"GET /api/me", "GET /healthz", "POST /accounts/setup/{token}", "/static/"},
		[]string{"GET /api/me", "GET /api/status"},
		[]string{"GET /api/status"},
	)

	if len(findings) != 0 {
		t.Fatalf("findings = %q, want none", findings)
	}
}

func TestRouteFindingsNameEveryDifferenceBetweenRoutesAndDocument(t *testing.T) {
	cases := []struct {
		name       string
		served     []string
		operations []string
		pending    []string
		want       string
	}{
		{
			name:       "a route the document lacks",
			served:     []string{"GET /api/me", "POST /api/machines"},
			operations: []string{"GET /api/me"},
			want:       "POST /api/machines is served but is no operation of the document",
		},
		{
			name:       "an operation nothing serves",
			served:     []string{"GET /api/me"},
			operations: []string{"GET /api/me", "GET /api/status"},
			want:       "GET /api/status is an operation of the document but is neither served nor listed as pending",
		},
		{
			name:       "a pending line for a served operation",
			served:     []string{"GET /api/me"},
			operations: []string{"GET /api/me"},
			pending:    []string{"GET /api/me"},
			want:       "GET /api/me is served and still listed as pending",
		},
		{
			name:       "a pending line the document lacks",
			served:     []string{"GET /api/me"},
			operations: []string{"GET /api/me"},
			pending:    []string{"GET /api/gone"},
			want:       "GET /api/gone is listed as pending but is no operation of the document",
		},
		{
			name:       "an API route without a method",
			served:     []string{"/api/me"},
			operations: []string{"GET /api/me"},
			pending:    []string{"GET /api/me"},
			want:       "/api/me is served under /api/ without a method",
		},
		{
			name:       "a path parameter named differently",
			served:     []string{"DELETE /api/machines/{id}"},
			operations: []string{"DELETE /api/machines/{machine_id}"},
			pending:    []string{"DELETE /api/machines/{machine_id}"},
			want:       "DELETE /api/machines/{id} is served but is no operation of the document",
		},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			findings := openapi.RouteFindings(testCase.served, testCase.operations, testCase.pending)

			if len(findings) != 1 || findings[0] != testCase.want {
				t.Fatalf("findings = %q, want only %q", strings.Join(findings, "\n"), testCase.want)
			}
		})
	}
}

func TestPendingOperationsReadsOneOperationPerLine(t *testing.T) {
	pending := openapi.PendingOperations([]byte("GET /api/me\n\nPOST /api/machines\n"))

	want := []string{"GET /api/me", "POST /api/machines"}
	if !slices.Equal(pending, want) {
		t.Fatalf("pending = %q, want %q", pending, want)
	}
}
