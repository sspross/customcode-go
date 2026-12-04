package openapi_test

import (
	"slices"
	"testing"

	"github.com/sspross/customcode-go/internal/openapi"
)

const responseDocument = `{
  "paths": {
    "/api/things": {
      "get": {"responses": {"200": {"content": {"application/json": {"schema": {
        "type": "array", "title": "Response", "items": {"$ref": "#/components/schemas/Thing"}
      }}}}}},
      "delete": {"responses": {"204": {"description": "No Content"}}}
    },
    "/api/status": {
      "get": {"responses": {"200": {"content": {"application/json": {"schema": {"$ref": "#/components/schemas/Status"}}}}}}
    },
    "/api/odd": {
      "get": {"responses": {"200": {"content": {"application/json": {"schema": {"type": "integer", "multipleOf": 2}}}}}}
    }
  },
  "components": {"schemas": {
    "Thing": {
      "type": "object",
      "required": ["id", "name", "seen_at", "color"],
      "properties": {
        "id": {"type": "integer"},
        "name": {"type": "string", "minLength": 1, "maxLength": 5},
        "seen_at": {"anyOf": [{"type": "string", "format": "date-time"}, {"type": "null"}]},
        "color": {"type": "string", "pattern": "^#[0-9a-f]{6}$"},
        "kind": {"enum": ["todo", "prompt"], "type": "string"},
        "ratio": {"type": "number"},
        "pinned": {"type": "boolean", "default": false}
      }
    },
    "Status": {
      "type": "object",
      "required": ["things", "ids", "layout"],
      "properties": {
        "things": {"type": "object", "additionalProperties": {"$ref": "#/components/schemas/Thing"}},
        "ids": {"type": "array", "items": {"type": "integer"}, "minItems": 0},
        "layout": {"anyOf": [
          {"oneOf": [{"$ref": "#/components/schemas/Pane"}, {"$ref": "#/components/schemas/Split"}],
           "discriminator": {"propertyName": "type", "mapping": {"pane": "#/components/schemas/Pane"}}},
          {"type": "null"}
        ]}
      }
    },
    "Pane": {"type": "object", "required": ["type"], "properties": {"type": {"const": "pane", "type": "string"}}},
    "Split": {"type": "object", "required": ["type", "children"], "properties": {
      "type": {"const": "split", "type": "string"},
      "children": {"type": "array", "minItems": 2, "items": {"$ref": "#/components/schemas/Pane"}}
    }}
  }}
}`

func findingsFor(t *testing.T, method, path string, status int, body string) []string {
	t.Helper()
	findings, err := openapi.ResponseFindings([]byte(responseDocument), method, path, status, []byte(body))
	if err != nil {
		t.Fatalf("ResponseFindings: %v", err)
	}
	return findings
}

func TestAnswersThatFitTheDocumentHaveNoFindings(t *testing.T) {
	cases := []struct {
		method string
		path   string
		status int
		body   string
	}{
		{"GET", "/api/things", 200, `[]`},
		{"GET", "/api/things", 200, `[{"id": 1, "name": "vm", "seen_at": null, "color": "#00ff00"}]`},
		{"GET", "/api/things", 200,
			`[{"id": 1, "name": "vm", "seen_at": "2026-12-04T10:00:00.5Z", "color": "#00ff00", "kind": "todo", "ratio": 0.5, "pinned": true}]`},
		{"DELETE", "/api/things", 204, ``},
		{"GET", "/api/status", 200, `{"things": {}, "ids": [], "layout": null}`},
		{"GET", "/api/status", 200,
			`{"things": {"7": {"id": 7, "name": "vm", "seen_at": null, "color": "#00ff00"}}, "ids": [1, 2], "layout": {"type": "pane"}}`},
		{"GET", "/api/status", 200,
			`{"things": {}, "ids": [], "layout": {"type": "split", "children": [{"type": "pane"}, {"type": "pane"}]}}`},
	}
	for _, testCase := range cases {
		findings := findingsFor(t, testCase.method, testCase.path, testCase.status, testCase.body)

		if len(findings) != 0 {
			t.Errorf("%s %s with %s: findings = %q, want none", testCase.method, testCase.path, testCase.body, findings)
		}
	}
}

func TestAnAnswerThatDoesNotFitIsNamedByItsPlace(t *testing.T) {
	cases := []struct {
		name string
		path string
		body string
		want []string
	}{
		{"null where an array is required", "/api/things", `null`, []string{"$: is null, want array"}},
		{"an object where an array is required", "/api/things", `{}`, []string{"$: is object, want array"}},
		{"a missing required property", "/api/things", `[{"id": 1, "name": "vm", "seen_at": null}]`,
			[]string{`$[0]: required property "color" is missing`}},
		{"a string where an integer is required", "/api/things", `[{"id": "1", "name": "vm", "seen_at": null, "color": "#00ff00"}]`,
			[]string{"$[0].id: is string, want integer"}},
		{"a fraction where an integer is required", "/api/things", `[{"id": 1.5, "name": "vm", "seen_at": null, "color": "#00ff00"}]`,
			[]string{"$[0].id: is number, want integer"}},
		{"a value outside the enum", "/api/things", `[{"id": 1, "name": "vm", "seen_at": null, "color": "#00ff00", "kind": "note"}]`,
			[]string{`$[0].kind: "note" is none of the enum values`}},
		{"a string that is no date-time", "/api/things", `[{"id": 1, "name": "vm", "seen_at": "yesterday", "color": "#00ff00"}]`,
			[]string{"$[0].seen_at: fits none of the anyOf schemas"}},
		{"a string against its pattern", "/api/things", `[{"id": 1, "name": "vm", "seen_at": null, "color": "green"}]`,
			[]string{`$[0].color: does not match the pattern ^#[0-9a-f]{6}$`}},
		{"a string that is too long", "/api/things", `[{"id": 1, "name": "laptop", "seen_at": null, "color": "#00ff00"}]`,
			[]string{"$[0].name: has 6 characters, want at most 5"}},
		{"a string that is too short", "/api/things", `[{"id": 1, "name": "", "seen_at": null, "color": "#00ff00"}]`,
			[]string{"$[0].name: has 0 characters, want at least 1"}},
		{"null where a map is required", "/api/status", `{"things": null, "ids": [], "layout": null}`,
			[]string{"$.things: is null, want object"}},
		{"a map value that does not fit", "/api/status", `{"things": {"7": {}}, "ids": [], "layout": null}`,
			[]string{
				`$.things.7: required property "id" is missing`,
				`$.things.7: required property "name" is missing`,
				`$.things.7: required property "seen_at" is missing`,
				`$.things.7: required property "color" is missing`,
			}},
		{"a const that differs", "/api/status", `{"things": {}, "ids": [], "layout": {"type": "tab"}}`,
			[]string{"$.layout: fits none of the anyOf schemas"}},
		{"too few items", "/api/status", `{"things": {}, "ids": [], "layout": {"type": "split", "children": [{"type": "pane"}]}}`,
			[]string{"$.layout: fits none of the anyOf schemas"}},
	}
	for _, testCase := range cases {
		findings := findingsFor(t, "GET", testCase.path, 200, testCase.body)

		if !slices.Equal(findings, testCase.want) {
			t.Errorf("%s: findings = %q, want %q", testCase.name, findings, testCase.want)
		}
	}
}

func TestABodyOnAnAnswerDocumentedWithoutContentIsAFinding(t *testing.T) {
	findings := findingsFor(t, "DELETE", "/api/things", 204, `{}`)

	want := []string{"$: the document gives this answer no content, the body has 2 bytes"}
	if !slices.Equal(findings, want) {
		t.Fatalf("findings = %q, want %q", findings, want)
	}
}

func TestWhatTheDocumentDoesNotDescribeIsAnErrorNotAPass(t *testing.T) {
	cases := []struct {
		name   string
		method string
		path   string
		status int
		body   string
	}{
		{"an unknown path", "GET", "/api/unknown", 200, `[]`},
		{"an unknown method", "POST", "/api/things", 200, `[]`},
		{"an undocumented status", "GET", "/api/things", 404, `{"detail": "Not Found"}`},
		{"a body that is not JSON", "GET", "/api/things", 200, `[`},
		{"a body with trailing data", "GET", "/api/things", 200, `[] []`},
		{"a keyword the check does not know", "GET", "/api/odd", 200, `4`},
	}
	for _, testCase := range cases {
		findings, err := openapi.ResponseFindings([]byte(responseDocument), testCase.method, testCase.path, testCase.status, []byte(testCase.body))

		if err == nil {
			t.Errorf("%s: err = nil with findings %q, want an error", testCase.name, findings)
		}
	}
}
