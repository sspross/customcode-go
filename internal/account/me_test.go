package account_test

import (
	"encoding/json"
	"regexp"
	"testing"

	"github.com/sspross/customcode-go/internal/apitest"
)

const mePath = "/api/me"

var runTokenShape = regexp.MustCompile(`^[0-9a-f]{32}$`)

func TestMeNamesTheLoggedInAccount(t *testing.T) {
	server := apitest.NewServer(t)
	cookies := server.LogIn(t)

	answer := server.Get(mePath, cookies...)

	var me map[string]string
	if err := json.Unmarshal([]byte(answer.Body), &me); err != nil {
		t.Fatalf("status = %d, body = %s: %v", answer.Status, answer.Body, err)
	}
	if answer.Status != 200 || len(me) != 2 || me["username"] != "owner" || !runTokenShape.MatchString(me["server_run_token"]) {
		t.Fatalf("status = %d, body = %s; want 200, username owner and a server_run_token of 32 hex digits", answer.Status, answer.Body)
	}
	apitest.AssertFitsDocument(t, "GET", mePath, answer)
}

func TestTheServerRunTokenStaysTheSameWhileTheProcessRuns(t *testing.T) {
	server := apitest.NewServer(t)
	cookies := server.LogIn(t)

	first, second := server.Get(mePath, cookies...), server.Get(mePath, cookies...)

	if first.Body != second.Body {
		t.Fatalf("two answers of one process differ: %s and %s", first.Body, second.Body)
	}
}

func TestWithoutASessionMeIs401(t *testing.T) {
	answer := apitest.NewServer(t).Get(mePath)

	want := `{"detail":"Unauthorized"}` + "\n"
	if answer.Status != 401 || answer.Body != want {
		t.Fatalf("status = %d, body = %s; want 401 and %s", answer.Status, answer.Body, want)
	}
}
