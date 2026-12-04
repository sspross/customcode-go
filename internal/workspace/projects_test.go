package workspace_test

import (
	"strings"
	"testing"
)

func TestACreatedProjectNamesItsMachine(t *testing.T) {
	api := loggedIn(t)
	api.mustSend(201, "POST", "/api/machines", `{"name":"server"}`)

	created := api.sendFitting("/api/projects", "POST", "/api/projects", `{"name":"website","machine_id":1,"remote_dir":"~/website"}`)

	want := `{"id":1,"name":"website","machine_id":1,"machine_name":"server","remote_dir":"~/website","enrollment_hint":"","color":"","pinned":false}`
	assertAnswer(t, created, 201, want+"\n")
	assertAnswer(t, api.sendFitting("/api/projects", "GET", "/api/projects", ""), 200, "["+want+"]\n")
}

func TestAProjectCanBeCreatedWithoutAMachine(t *testing.T) {
	api := loggedIn(t)
	want := `{"id":1,"name":"website","machine_id":null,"machine_name":null,"remote_dir":"~/website","enrollment_hint":"","color":"","pinned":false}` + "\n"

	assertAnswer(t, api.sendFitting("/api/projects", "POST", "/api/projects", `{"name":"website","remote_dir":"~/website"}`), 201, want)
	assertAnswer(t, api.send("POST", "/api/projects", `{"name":"website","machine_id":null,"remote_dir":"~/website"}`), 201,
		strings.Replace(want, `"id":1`, `"id":2`, 1))
}

func TestAProjectOnAnUnknownMachineIs404(t *testing.T) {
	api := loggedIn(t)

	answer := api.send("POST", "/api/projects", `{"name":"website","machine_id":7,"remote_dir":"~/website"}`)

	assertAnswer(t, answer, 404, notFound)
	assertAnswer(t, api.send("GET", "/api/projects", ""), 200, "[]\n")
}

func TestAProjectNeedsANameAndADirectoryWithinTheirLengths(t *testing.T) {
	api := loggedIn(t)
	cases := []struct {
		body string
		want string
	}{
		{`{"remote_dir":"~/website"}`, `{"detail":[{"type":"missing","loc":["body","payload","name"],"msg":"Field required"}]}`},
		{`{"name":"website"}`, `{"detail":[{"type":"missing","loc":["body","payload","remote_dir"],"msg":"Field required"}]}`},
		{`{"name":"website","remote_dir":""}`, `{"detail":[{"type":"string_too_short","loc":["body","payload","remote_dir"],"msg":"String should have at least 1 character"}]}`},
		{`{"name":"website","remote_dir":"` + strings.Repeat("d", 1025) + `"}`, `{"detail":[{"type":"string_too_long","loc":["body","payload","remote_dir"],"msg":"String should have at most 1024 characters"}]}`},
		{`{"name":"` + strings.Repeat("n", 201) + `","remote_dir":"~/website"}`, `{"detail":[{"type":"string_too_long","loc":["body","payload","name"],"msg":"String should have at most 200 characters"}]}`},
		{`{"name":"website","machine_id":"1","remote_dir":"~/website"}`, `{"detail":[{"type":"int_type","loc":["body","payload","machine_id"],"msg":"Input should be a valid integer"}]}`},
		{`{}`, `{"detail":[{"type":"missing","loc":["body","payload","name"],"msg":"Field required"},{"type":"missing","loc":["body","payload","remote_dir"],"msg":"Field required"}]}`},
	}
	for _, testCase := range cases {
		answer := api.send("POST", "/api/projects", testCase.body)

		if answer.Status != 422 || answer.Body != testCase.want+"\n" {
			t.Errorf("POST %s: status = %d, body = %s; want 422 and %s", testCase.body, answer.Status, answer.Body, testCase.want)
		}
	}
}

func TestProjectsAreListedPinnedFirstThenByName(t *testing.T) {
	api := loggedIn(t)
	for _, name := range []string{"website", "notes", "archive"} {
		api.mustSend(201, "POST", "/api/projects", `{"name":"`+name+`","remote_dir":"~/`+name+`"}`)
	}
	api.mustSend(200, "PATCH", "/api/projects/1", `{"pinned":true}`)

	listed := api.sendFitting("/api/projects", "GET", "/api/projects", "")

	assertAnswer(t, listed, 200, `[`+
		`{"id":1,"name":"website","machine_id":null,"machine_name":null,"remote_dir":"~/website","enrollment_hint":"","color":"","pinned":true},`+
		`{"id":3,"name":"archive","machine_id":null,"machine_name":null,"remote_dir":"~/archive","enrollment_hint":"","color":"","pinned":false},`+
		`{"id":2,"name":"notes","machine_id":null,"machine_name":null,"remote_dir":"~/notes","enrollment_hint":"","color":"","pinned":false}`+
		`]`+"\n")
}

func TestEditingAProjectChangesOnlyTheFieldsThatWereSent(t *testing.T) {
	api := loggedIn(t)
	api.mustSend(201, "POST", "/api/machines", `{"name":"server"}`)
	api.mustSend(201, "POST", "/api/machines", `{"name":"laptop"}`)
	api.mustSend(201, "POST", "/api/projects", `{"name":"website","machine_id":1,"remote_dir":"~/website"}`)
	steps := []struct {
		body string
		want string
	}{
		{`{"color":"#aabbcc"}`, `"machine_id":1,"machine_name":"server","remote_dir":"~/website","enrollment_hint":"","color":"#aabbcc","pinned":false}`},
		{`{"pinned":true}`, `"machine_id":1,"machine_name":"server","remote_dir":"~/website","enrollment_hint":"","color":"#aabbcc","pinned":true}`},
		{`{"machine_id":2}`, `"machine_id":2,"machine_name":"laptop","remote_dir":"~/website","enrollment_hint":"","color":"#aabbcc","pinned":true}`},
		{`{}`, `"machine_id":2,"machine_name":"laptop","remote_dir":"~/website","enrollment_hint":"","color":"#aabbcc","pinned":true}`},
		{`{"machine_id":null}`, `"machine_id":null,"machine_name":null,"remote_dir":"~/website","enrollment_hint":"","color":"#aabbcc","pinned":true}`},
		{`{"color":"","pinned":false}`, `"machine_id":null,"machine_name":null,"remote_dir":"~/website","enrollment_hint":"","color":"","pinned":false}`},
	}
	for _, step := range steps {
		edited := api.sendFitting("/api/projects/{project_id}", "PATCH", "/api/projects/1", step.body)

		want := `{"id":1,"name":"website",` + step.want
		assertAnswer(t, edited, 200, want+"\n")
		assertAnswer(t, api.send("GET", "/api/projects", ""), 200, "["+want+"]\n")
	}
}

func TestEditingAProjectRefusesAnUnknownMachineAndBadValues(t *testing.T) {
	api := loggedIn(t)
	api.mustSend(201, "POST", "/api/projects", `{"name":"website","remote_dir":"~/website"}`)

	assertAnswer(t, api.send("PATCH", "/api/projects/1", `{"machine_id":7}`), 404, notFound)
	assertAnswer(t, api.send("PATCH", "/api/projects/7", `{"pinned":true}`), 404, notFound)
	assertAnswer(t, api.send("PATCH", "/api/projects/1", `{"pinned":"yes"}`), 422,
		`{"detail":[{"type":"bool_type","loc":["body","payload","pinned"],"msg":"Input should be a valid boolean"}]}`+"\n")
	assertAnswer(t, api.send("PATCH", "/api/projects/1", `{"color":"blue"}`), 422,
		`{"detail":[{"type":"string_pattern_mismatch","loc":["body","payload","color"],"msg":"String should match pattern '^(#[0-9a-fA-F]{6})?$'"}]}`+"\n")
}

func TestDeletingAProjectRemovesItsSessionAndTerminals(t *testing.T) {
	api := loggedIn(t)
	api.withOpenedProject()
	api.mustSend(201, "POST", "/api/sessions/1/terminals", "")

	deleted := api.sendFitting("/api/projects/{project_id}", "DELETE", "/api/projects/1", "")

	assertAnswer(t, deleted, 204, "")
	assertAnswer(t, api.send("GET", "/api/projects", ""), 200, "[]\n")
	assertAnswer(t, api.send("POST", "/api/sessions/1/terminals", ""), 404, notFound)
	assertAnswer(t, api.send("DELETE", "/api/terminals/1", ""), 404, notFound)
	assertAnswer(t, api.send("DELETE", "/api/projects/1", ""), 404, notFound)
}
