package workspace_test

import "testing"

const (
	paneOne  = `{"type":"pane","terminal_id":1,"minified":false}`
	paneTwo  = `{"type":"pane","terminal_id":2,"minified":false}`
	twoInRow = `{"type":"split","dir":"row","sizes":[0.5,0.5],"children":[` + paneOne + `,` + paneTwo + `]}`
)

func TestOpeningAProjectCreatesItsOneSession(t *testing.T) {
	api := loggedIn(t)
	api.withMachineAndProject()
	want := `{"session_id":1,"project_id":1,"terminals":[],"layout":null}` + "\n"

	assertAnswer(t, api.sendFitting("/api/projects/{project_id}/open", "POST", "/api/projects/1/open", ""), 200, want)
	assertAnswer(t, api.send("POST", "/api/projects/1/open", ""), 200, want)
}

func TestAProjectWithoutAMachineCannotBeOpened(t *testing.T) {
	api := loggedIn(t)
	api.mustSend(201, "POST", "/api/projects", `{"name":"website","remote_dir":"~/website"}`)

	assertAnswer(t, api.send("POST", "/api/projects/1/open", ""), 409, noMachineReply)
	assertAnswer(t, api.send("POST", "/api/projects/7/open", ""), 404, notFound)
}

func TestCreatedTerminalsAppearInTheOpenedLayout(t *testing.T) {
	api := loggedIn(t)
	api.withOpenedProject()

	first := api.sendFitting("/api/sessions/{session_id}/terminals", "POST", "/api/sessions/1/terminals", "")

	assertAnswer(t, first, 201, `{"id":1}`+"\n")
	assertAnswer(t, api.sendFitting("/api/projects/{project_id}/open", "POST", "/api/projects/1/open", ""), 200,
		`{"session_id":1,"project_id":1,"terminals":[{"id":1}],"layout":`+paneOne+`}`+"\n")
	assertAnswer(t, api.send("POST", "/api/sessions/1/terminals", ""), 201, `{"id":2}`+"\n")
	assertAnswer(t, api.sendFitting("/api/projects/{project_id}/open", "POST", "/api/projects/1/open", ""), 200,
		`{"session_id":1,"project_id":1,"terminals":[{"id":1},{"id":2}],"layout":`+twoInRow+`}`+"\n")
}

func TestATerminalNeedsAKnownSessionWhoseProjectHasAMachine(t *testing.T) {
	api := loggedIn(t)
	api.withOpenedProject()

	assertAnswer(t, api.send("POST", "/api/sessions/7/terminals", ""), 404, notFound)
	api.mustSend(200, "PATCH", "/api/projects/1", `{"machine_id":null}`)
	assertAnswer(t, api.send("POST", "/api/sessions/1/terminals", ""), 409, noMachineReply)
}

func TestADeletedTerminalLeavesTheLayoutAtTheNextOpen(t *testing.T) {
	api := loggedIn(t)
	api.withOpenedProject()
	api.mustSend(201, "POST", "/api/sessions/1/terminals", "")
	api.mustSend(201, "POST", "/api/sessions/1/terminals", "")
	api.mustSend(200, "POST", "/api/projects/1/open", "")

	deleted := api.sendFitting("/api/terminals/{terminal_id}", "DELETE", "/api/terminals/1", "")

	assertAnswer(t, deleted, 204, "")
	assertAnswer(t, api.send("POST", "/api/projects/1/open", ""), 200,
		`{"session_id":1,"project_id":1,"terminals":[{"id":2}],"layout":`+paneTwo+`}`+"\n")
	assertAnswer(t, api.send("DELETE", "/api/terminals/1", ""), 404, notFound)
}

func TestATerminalIDIsNotReusedAfterADelete(t *testing.T) {
	api := loggedIn(t)
	api.withOpenedProject()
	api.mustSend(201, "POST", "/api/sessions/1/terminals", "")
	api.mustSend(204, "DELETE", "/api/terminals/1", "")

	assertAnswer(t, api.send("POST", "/api/sessions/1/terminals", ""), 201, `{"id":2}`+"\n")
}

func TestASavedLayoutIsReturnedByTheNextOpen(t *testing.T) {
	api := loggedIn(t)
	api.withOpenedProject()
	api.mustSend(201, "POST", "/api/sessions/1/terminals", "")
	api.mustSend(201, "POST", "/api/sessions/1/terminals", "")
	saved := `{"type":"split","dir":"col","sizes":[0.25,0.75],"children":[` +
		`{"type":"pane","terminal_id":2,"minified":true},{"type":"pane","terminal_id":1,"minified":false}]}`
	want := `{"session_id":1,"project_id":1,"terminals":[{"id":1},{"id":2}],"layout":` + saved + `}` + "\n"

	answer := api.sendFitting("/api/sessions/{session_id}/layout", "PUT", "/api/sessions/1/layout",
		`{"layout":{"type":"split","dir":"col","sizes":[0.25,0.75],"children":[{"type":"pane","terminal_id":2,"minified":true},{"type":"pane","terminal_id":1}]}}`)

	assertAnswer(t, answer, 200, want)
	assertAnswer(t, api.send("POST", "/api/projects/1/open", ""), 200, want)
}

func TestASavedLayoutThatLeavesATerminalOutIsAnsweredReconciled(t *testing.T) {
	api := loggedIn(t)
	api.withOpenedProject()
	api.mustSend(201, "POST", "/api/sessions/1/terminals", "")
	api.mustSend(201, "POST", "/api/sessions/1/terminals", "")

	answer := api.send("PUT", "/api/sessions/1/layout", `{"layout":{"type":"pane","terminal_id":1}}`)

	assertAnswer(t, answer, 200, `{"session_id":1,"project_id":1,"terminals":[{"id":1},{"id":2}],"layout":`+twoInRow+`}`+"\n")
}

func TestALayoutNamingATerminalOfAnotherSessionIsRefused(t *testing.T) {
	api := loggedIn(t)
	api.withOpenedProject()
	api.mustSend(201, "POST", "/api/projects", `{"name":"notes","machine_id":1,"remote_dir":"~/notes"}`)
	api.mustSend(200, "POST", "/api/projects/2/open", "")
	api.mustSend(201, "POST", "/api/sessions/1/terminals", "")
	api.mustSend(201, "POST", "/api/sessions/2/terminals", "")

	answer := api.send("PUT", "/api/sessions/1/layout", `{"layout":{"type":"pane","terminal_id":2}}`)

	assertAnswer(t, answer, 422, `{"detail":"layout references a Terminal not in this Session"}`+"\n")
	assertAnswer(t, api.send("POST", "/api/projects/1/open", ""), 200,
		`{"session_id":1,"project_id":1,"terminals":[{"id":1}],"layout":`+paneOne+`}`+"\n")
}

func TestALayoutThatIsNoTreeIsRefused(t *testing.T) {
	api := loggedIn(t)
	api.withOpenedProject()
	api.mustSend(201, "POST", "/api/sessions/1/terminals", "")
	cases := []struct {
		body string
		want string
	}{
		{`{}`, `{"detail":[{"type":"missing","loc":["body","payload","layout"],"msg":"Field required"}]}`},
		{`{"layout":{"type":"split","dir":"row","sizes":[1],"children":[{"type":"pane","terminal_id":1}]}}`,
			`{"detail":[{"type":"value_error","loc":["body","payload","layout"],"msg":"Value error, a split needs at least two children"}]}`},
		{`{"layout":{"type":"split","dir":"row","sizes":[1,0],"children":[{"type":"pane","terminal_id":1},{"type":"pane","terminal_id":1}]}}`,
			`{"detail":[{"type":"value_error","loc":["body","payload","layout"],"msg":"Value error, sizes must be positive"}]}`},
		{`{"layout":null}`,
			`{"detail":[{"type":"value_error","loc":["body","payload","layout"],"msg":"Value error, a layout node is an object"}]}`},
	}
	for _, testCase := range cases {
		answer := api.send("PUT", "/api/sessions/1/layout", testCase.body)

		if answer.Status != 422 || answer.Body != testCase.want+"\n" {
			t.Errorf("PUT %s: status = %d, body = %s; want 422 and %s", testCase.body, answer.Status, answer.Body, testCase.want)
		}
	}
	assertAnswer(t, api.send("PUT", "/api/sessions/7/layout", `{"layout":{"type":"pane","terminal_id":1}}`), 404, notFound)
}
