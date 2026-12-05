package workspace_test

import (
	"strings"
	"testing"
)

func TestACreatedMachineIsListedAsNeitherEnrolledNorConnected(t *testing.T) {
	api := loggedIn(t)

	api.mustSend(201, "POST", "/api/machines", `{"name":"server"}`)

	listed := api.sendFitting("/api/machines", "GET", "/api/machines", "")
	assertAnswer(t, listed, 200, `[{"id":1,"name":"server","hostname":"","color":"","enrolled":false,"connected":false,`+
		`"rtt_ms":null,"outpost":{"state":"unknown","version":"","os":"","arch":"","hash":"","offered_hash":"","reenroll_needed":false},"tools":null,"fitness":{"verdict":"fit","refusal":null},"last_seen_at":null,"projects_count":0}]`+"\n")
}

func TestMachinesAreListedByNameWithTheirProjectCount(t *testing.T) {
	api := loggedIn(t)
	api.mustSend(201, "POST", "/api/machines", `{"name":"vm"}`)
	api.mustSend(201, "POST", "/api/machines", `{"name":"laptop"}`)
	api.mustSend(201, "POST", "/api/projects", `{"name":"website","machine_id":1,"remote_dir":"~/website"}`)
	api.mustSend(201, "POST", "/api/projects", `{"name":"notes","machine_id":1,"remote_dir":"~/notes"}`)

	listed := api.sendFitting("/api/machines", "GET", "/api/machines", "")

	assertAnswer(t, listed, 200, `[{"id":2,"name":"laptop","hostname":"","color":"","enrolled":false,"connected":false,`+
		`"rtt_ms":null,"outpost":{"state":"unknown","version":"","os":"","arch":"","hash":"","offered_hash":"","reenroll_needed":false},"tools":null,"fitness":{"verdict":"fit","refusal":null},"last_seen_at":null,"projects_count":0},`+
		`{"id":1,"name":"vm","hostname":"","color":"","enrolled":false,"connected":false,`+
		`"rtt_ms":null,"outpost":{"state":"unknown","version":"","os":"","arch":"","hash":"","offered_hash":"","reenroll_needed":false},"tools":null,"fitness":{"verdict":"fit","refusal":null},"last_seen_at":null,"projects_count":2}]`+"\n")
}

func TestASecondMachineOfTheSameNameIsRefused(t *testing.T) {
	api := loggedIn(t)
	api.mustSend(201, "POST", "/api/machines", `{"name":"server"}`)

	answer := api.send("POST", "/api/machines", `{"name":"server"}`)

	assertAnswer(t, answer, 409, `{"detail":"A Machine named 'server' already exists."}`+"\n")
}

func TestAMachineNameOutsideOneToTwoHundredCharactersIsRefused(t *testing.T) {
	api := loggedIn(t)
	cases := []struct {
		body string
		want string
	}{
		{`{}`, `{"detail":[{"type":"missing","loc":["body","payload","name"],"msg":"Field required"}]}`},
		{`{"name":""}`, `{"detail":[{"type":"string_too_short","loc":["body","payload","name"],"msg":"String should have at least 1 character"}]}`},
		{`{"name":"` + strings.Repeat("ä", 201) + `"}`, `{"detail":[{"type":"string_too_long","loc":["body","payload","name"],"msg":"String should have at most 200 characters"}]}`},
		{`{"name":7}`, `{"detail":[{"type":"string_type","loc":["body","payload","name"],"msg":"Input should be a valid string"}]}`},
		{`[]`, `{"detail":[{"type":"model_attributes_type","loc":["body","payload"],"msg":"Input should be a valid dictionary or object to extract fields from"}]}`},
		{`{"name":`, `{"detail":"Cannot parse request body"}`},
	}
	for _, testCase := range cases {
		answer := api.send("POST", "/api/machines", testCase.body)

		if answer.Status != 422 && answer.Status != 400 || answer.Body != testCase.want+"\n" {
			t.Errorf("POST %s: status = %d, body = %s; want a refusal with %s", testCase.body, answer.Status, answer.Body, testCase.want)
		}
	}
	api.mustSend(201, "POST", "/api/machines", `{"name":"`+strings.Repeat("ä", 200)+`"}`)
}

func TestEditingAMachineSetsItsColour(t *testing.T) {
	api := loggedIn(t)
	api.mustSend(201, "POST", "/api/machines", `{"name":"server"}`)

	edited := api.sendFitting("/api/machines/{machine_id}", "PATCH", "/api/machines/1", `{"color":"#1A2b3c"}`)

	want := `{"id":1,"name":"server","hostname":"","color":"#1A2b3c","enrolled":false,"connected":false,` +
		`"rtt_ms":null,"outpost":{"state":"unknown","version":"","os":"","arch":"","hash":"","offered_hash":"","reenroll_needed":false},"tools":null,"fitness":{"verdict":"fit","refusal":null},"last_seen_at":null,"projects_count":0}` + "\n"
	assertAnswer(t, edited, 200, want)
	assertAnswer(t, api.send("GET", "/api/machines", ""), 200, "["+strings.TrimSuffix(want, "\n")+"]\n")
}

func TestEditingAMachineWithoutAColourClearsIt(t *testing.T) {
	api := loggedIn(t)
	api.mustSend(201, "POST", "/api/machines", `{"name":"server"}`)
	api.mustSend(200, "PATCH", "/api/machines/1", `{"color":"#1a2b3c"}`)

	edited := api.send("PATCH", "/api/machines/1", `{}`)

	assertAnswer(t, edited, 200, `{"id":1,"name":"server","hostname":"","color":"","enrolled":false,"connected":false,`+
		`"rtt_ms":null,"outpost":{"state":"unknown","version":"","os":"","arch":"","hash":"","offered_hash":"","reenroll_needed":false},"tools":null,"fitness":{"verdict":"fit","refusal":null},"last_seen_at":null,"projects_count":0}`+"\n")
}

func TestAColourThatIsNoHexTripletIsRefused(t *testing.T) {
	api := loggedIn(t)
	api.mustSend(201, "POST", "/api/machines", `{"name":"server"}`)
	for _, colour := range []string{"red", "#12345", "#1234567", "#12345g", "1a2b3c"} {
		answer := api.send("PATCH", "/api/machines/1", `{"color":"`+colour+`"}`)

		if answer.Status != 422 {
			t.Errorf("colour %q: status = %d, body = %s; want 422", colour, answer.Status, answer.Body)
		}
	}
}

func TestAnUnknownMachineIs404(t *testing.T) {
	api := loggedIn(t)

	assertAnswer(t, api.send("PATCH", "/api/machines/7", `{"color":""}`), 404, notFound)
	assertAnswer(t, api.send("DELETE", "/api/machines/7", ""), 404, notFound)
}

func TestAMachineIDThatIsNoIntegerIsRefused(t *testing.T) {
	api := loggedIn(t)

	answer := api.send("DELETE", "/api/machines/server", "")

	assertAnswer(t, answer, 422, `{"detail":[{"type":"int_parsing","loc":["path","machine_id"],`+
		`"msg":"Input should be a valid integer, unable to parse string as an integer"}]}`+"\n")
}

func TestDeletingAMachineRemovesIt(t *testing.T) {
	api := loggedIn(t)
	api.mustSend(201, "POST", "/api/machines", `{"name":"server"}`)

	deleted := api.sendFitting("/api/machines/{machine_id}", "DELETE", "/api/machines/1", "")

	assertAnswer(t, deleted, 200, `{"uninstall_sent":false,"uninstall_acknowledged":false,"uninstall_command":"~/.customcode/outpost/outpost uninstall"}`+"\n")
	assertAnswer(t, api.send("GET", "/api/machines", ""), 200, "[]\n")
}

func TestDeletingAMachineWithProjectsIsRefusedWithTheirCount(t *testing.T) {
	api := loggedIn(t)
	api.mustSend(201, "POST", "/api/machines", `{"name":"server"}`)
	api.mustSend(201, "POST", "/api/projects", `{"name":"website","machine_id":1,"remote_dir":"~/website"}`)
	api.mustSend(201, "POST", "/api/projects", `{"name":"notes","machine_id":1,"remote_dir":"~/notes"}`)

	refused := api.send("DELETE", "/api/machines/1", "")

	assertAnswer(t, refused, 409, `{"detail":"Machine 'server' still has 2 Project(s) pointing at it — move or delete them first."}`+"\n")
	api.mustSend(204, "DELETE", "/api/projects/1", "")
	api.mustSend(200, "PATCH", "/api/projects/2", `{"machine_id":null}`)
	api.mustSend(200, "DELETE", "/api/machines/1", "")
}
