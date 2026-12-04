package workspace_test

import (
	"net/http"
	"testing"

	"github.com/sspross/customcode-go/internal/apitest"
	_ "github.com/sspross/customcode-go/internal/workspace"
)

const (
	notFound       = `{"detail":"Not Found"}` + "\n"
	noMachineReply = `{"detail":"This Project has no Machine — link a Machine first, then open it."}` + "\n"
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

func (c client) sendFitting(documentPath, method, path, body string) apitest.Answer {
	c.t.Helper()
	answer := c.send(method, path, body)
	apitest.AssertFitsDocument(c.t, method, documentPath, answer)
	return answer
}

func (c client) mustSend(wantStatus int, method, path, body string) apitest.Answer {
	c.t.Helper()
	answer := c.send(method, path, body)
	if answer.Status != wantStatus {
		c.t.Fatalf("%s %s %s: status = %d, body = %s; want %d", method, path, body, answer.Status, answer.Body, wantStatus)
	}
	return answer
}

func (c client) withMachineAndProject() {
	c.t.Helper()
	c.mustSend(201, "POST", "/api/machines", `{"name":"server"}`)
	c.mustSend(201, "POST", "/api/projects", `{"name":"website","machine_id":1,"remote_dir":"~/website"}`)
}

func (c client) withOpenedProject() {
	c.t.Helper()
	c.withMachineAndProject()
	c.mustSend(200, "POST", "/api/projects/1/open", "")
}

func assertAnswer(t *testing.T, answer apitest.Answer, wantStatus int, wantBody string) {
	t.Helper()
	if answer.Status != wantStatus || answer.Body != wantBody {
		t.Fatalf("status = %d, body = %s; want %d and %s", answer.Status, answer.Body, wantStatus, wantBody)
	}
}
