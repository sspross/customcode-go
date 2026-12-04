package workspace_test

import (
	"context"
	"encoding/json"
	"regexp"
	"sync"
	"testing"
	"time"

	"github.com/sspross/customcode-go/internal/apitest"
	"github.com/sspross/customcode-go/internal/store"
)

const refusedToken = `{"detail":"This enroll token is invalid, expired, or already used — mint a fresh one (Add Machine or Re-enroll in the UI, or customcode enroll-command)."}` + "\n"

var installCommand = regexp.MustCompile(`^curl -fsS (\S+)/outpost/install\.sh \| sh -s -- --token ([A-Za-z0-9_-]{43}) --url (\S+)$`)

type mintedEnrollment struct {
	MachineID       int    `json:"machine_id"`
	Name            string `json:"name"`
	EnrollToken     string `json:"enroll_token"`
	InstallCommand  string `json:"install_command"`
	ThisMachineOnly bool   `json:"this_machine_only"`
}

type enrolledOutpost struct {
	MachineID  int      `json:"machine_id"`
	Name       string   `json:"name"`
	Credential string   `json:"credential"`
	Endpoints  []string `json:"endpoints"`
}

func decode[T any](t *testing.T, answer apitest.Answer) T {
	t.Helper()
	var decoded T
	if err := json.Unmarshal([]byte(answer.Body), &decoded); err != nil {
		t.Fatalf("decode %s: %v", answer.Body, err)
	}
	return decoded
}

func (c client) addMachine(name string) mintedEnrollment {
	c.t.Helper()
	answer := c.mustSend(201, "POST", "/api/machines", `{"name":"`+name+`"}`)
	apitest.AssertFitsDocument(c.t, "POST", "/api/machines", answer)
	return decode[mintedEnrollment](c.t, answer)
}

func (c client) reEnroll() mintedEnrollment {
	c.t.Helper()
	answer := c.mustSend(201, "POST", "/api/machines/1/enroll-token", "")
	apitest.AssertFitsDocument(c.t, "POST", "/api/machines/{machine_id}/enroll-token", answer)
	return decode[mintedEnrollment](c.t, answer)
}

func (c client) exchange(token, hostname string) apitest.Answer {
	c.t.Helper()
	body, err := json.Marshal(map[string]string{"token": token, "hostname": hostname})
	if err != nil {
		c.t.Fatal(err)
	}
	return c.server.Send("POST", "/api/outpost/enroll", string(body))
}

func (c client) mustExchange(token, hostname string) enrolledOutpost {
	c.t.Helper()
	answer := c.exchange(token, hostname)
	if answer.Status != 201 {
		c.t.Fatalf("enroll: status = %d, body = %s; want 201", answer.Status, answer.Body)
	}
	apitest.AssertFitsDocument(c.t, "POST", "/api/outpost/enroll", answer)
	return decode[enrolledOutpost](c.t, answer)
}

func TestAddingAMachineAnswersTheInstallCommandBuiltFromTheURLAndAFreshToken(t *testing.T) {
	api := loggedIn(t)

	minted := api.addMachine("server")

	match := installCommand.FindStringSubmatch(minted.InstallCommand)
	if match == nil {
		t.Fatalf("install_command = %q; want %s", minted.InstallCommand, installCommand)
	}
	if match[1] != apitest.ServerURL || match[3] != apitest.ServerURL || match[2] != minted.EnrollToken {
		t.Errorf("install_command = %q; want the URL %s twice and the token %q", minted.InstallCommand, apitest.ServerURL, minted.EnrollToken)
	}
	if minted.MachineID != 1 || minted.Name != "server" || minted.ThisMachineOnly {
		t.Errorf("answer = %+v; want Machine 1 named server, not marked this machine only", minted)
	}
}

func TestATokenIsExchangedWithoutALoginForACredentialAndTheEndpointList(t *testing.T) {
	api := loggedIn(t)
	minted := api.addMachine("server")

	enrolled := api.mustExchange(minted.EnrollToken, "server.example")

	if enrolled.MachineID != 1 || enrolled.Name != "server" {
		t.Errorf("enrolled = %+v; want Machine 1 named server", enrolled)
	}
	if len(enrolled.Credential) != 43 {
		t.Errorf("credential = %q; want 43 characters of base64url", enrolled.Credential)
	}
	if len(enrolled.Endpoints) != 1 || enrolled.Endpoints[0] != apitest.ServerURL {
		t.Errorf("endpoints = %v; want [%s]", enrolled.Endpoints, apitest.ServerURL)
	}
	machines := api.mustSend(200, "GET", "/api/machines", "")
	listed := decode[[]struct {
		Enrolled bool   `json:"enrolled"`
		Hostname string `json:"hostname"`
	}](t, machines)
	if len(listed) != 1 || !listed[0].Enrolled || listed[0].Hostname != "server.example" {
		t.Errorf("machines = %s; want one enrolled Machine with the hostname server.example", machines.Body)
	}
}

func TestATokenWorksOnceAndAnUnknownOrExpiredOneNotAtAll(t *testing.T) {
	api := loggedIn(t)
	used := api.addMachine("server").EnrollToken
	api.mustExchange(used, "server.example")
	expired := api.addMachine("laptop").EnrollToken
	api.ageTokens(15*time.Minute + time.Second)
	stillValid := api.addMachine("vm").EnrollToken
	api.ageTokens(14 * time.Minute)

	for name, token := range map[string]string{"used": used, "expired": expired, "unknown": "never-minted"} {
		t.Run(name, func(t *testing.T) {
			assertAnswer(t, api.exchange(token, "laptop.example"), 403, refusedToken)
		})
	}
	api.mustExchange(stillValid, "vm.example")
}

func (c client) ageTokens(by time.Duration) {
	c.t.Helper()
	rows, err := c.server.Store.DB().QueryContext(context.Background(), "SELECT id, created_at FROM enrollment_token WHERE used_at IS NULL")
	if err != nil {
		c.t.Fatal(err)
	}
	mintedAt := map[int]string{}
	for rows.Next() {
		var id int
		var createdAt string
		if err := rows.Scan(&id, &createdAt); err != nil {
			c.t.Fatal(err)
		}
		mintedAt[id] = createdAt
	}
	if err := rows.Close(); err != nil {
		c.t.Fatal(err)
	}
	for id, createdAt := range mintedAt {
		moment, err := store.ParseTimestamp(createdAt)
		if err != nil {
			c.t.Fatal(err)
		}
		if _, err := c.server.Store.DB().ExecContext(context.Background(),
			"UPDATE enrollment_token SET created_at = ? WHERE id = ?", store.Timestamp(moment.Add(-by)), id); err != nil {
			c.t.Fatal(err)
		}
	}
}

func TestOfTwoConcurrentUsesOfOneTokenExactlyOneSucceeds(t *testing.T) {
	api := loggedIn(t)
	token := api.addMachine("server").EnrollToken
	const uses = 8
	statuses := make([]int, uses)
	var running sync.WaitGroup

	for use := range uses {
		running.Go(func() { statuses[use] = api.exchange(token, "server.example").Status })
	}
	running.Wait()

	counts := map[int]int{}
	for _, status := range statuses {
		counts[status]++
	}
	if counts[201] != 1 || counts[403] != uses-1 {
		t.Fatalf("statuses = %v; want one 201 and %d times 403", statuses, uses-1)
	}
}

func TestReEnrollingAMachineReplacesItsCredential(t *testing.T) {
	api := loggedIn(t)
	first := api.mustExchange(api.addMachine("server").EnrollToken, "server.example")

	minted := api.reEnroll()
	credentialBeforeTheExchange := api.credentialHash()
	second := api.mustExchange(minted.EnrollToken, "vm.example")

	if minted.MachineID != 1 || minted.Name != "server" || !installCommand.MatchString(minted.InstallCommand) {
		t.Errorf("re-enroll answer = %+v; want Machine 1, server and an install command", minted)
	}
	if second.MachineID != first.MachineID || second.Credential == first.Credential {
		t.Errorf("first = %+v, second = %+v; want the same Machine with a new credential", first, second)
	}
	if after := api.credentialHash(); after == credentialBeforeTheExchange {
		t.Errorf("the stored credential hash did not change with the second exchange")
	}
}

func (c client) credentialHash() string {
	c.t.Helper()
	var hash string
	if err := c.server.Store.DB().QueryRowContext(context.Background(), "SELECT credential_hash FROM machine WHERE id = 1").Scan(&hash); err != nil {
		c.t.Fatal(err)
	}
	return hash
}

func TestTheCredentialIsStoredHashedOnly(t *testing.T) {
	api := loggedIn(t)
	minted := api.addMachine("server")
	enrolled := api.mustExchange(minted.EnrollToken, "server.example")

	var holdingASecret int
	err := api.server.Store.DB().QueryRowContext(context.Background(),
		`SELECT (SELECT count(*) FROM machine WHERE credential_hash IN (?1, ?2))
			+ (SELECT count(*) FROM enrollment_token WHERE token_hash IN (?1, ?2))`,
		enrolled.Credential, minted.EnrollToken).Scan(&holdingASecret)
	if err != nil {
		t.Fatal(err)
	}
	if holdingASecret != 0 || len(api.credentialHash()) != 64 {
		t.Errorf("rows holding a raw secret = %d, credential hash = %q; want 0 and a sha256 in hex", holdingASecret, api.credentialHash())
	}
}

func TestMintingATokenForAMachineThatDoesNotExistIs404AndWithoutASession401(t *testing.T) {
	api := loggedIn(t)

	assertAnswer(t, api.send("POST", "/api/machines/9/enroll-token", ""), 404, notFound)
	assertAnswer(t, api.server.Send("POST", "/api/machines/9/enroll-token", ""), 401, `{"detail":"Unauthorized"}`+"\n")
}

func TestAnExchangeWithoutATokenIs422(t *testing.T) {
	api := loggedIn(t)

	for _, body := range []string{`{}`, `{"token":""}`, `{"token":7}`, `{"token":"x","hostname":7}`} {
		if answer := api.server.Send("POST", "/api/outpost/enroll", body); answer.Status != 422 {
			t.Errorf("%s: status = %d, body = %s; want 422", body, answer.Status, answer.Body)
		}
	}
}

func TestWhileTheURLIsLoopbackTheAnswerIsMarkedThisMachineOnly(t *testing.T) {
	for url, wantMarked := range map[string]bool{
		"http://localhost:8000":   true,
		"http://127.0.0.1:8000":   true,
		"http://[::1]:8000":       true,
		"https://vm.example:8443": false,
	} {
		server := apitest.NewServerAt(t, url)
		api := client{t: t, server: server, cookies: server.LogIn(t)}

		minted := api.addMachine("server")

		match := installCommand.FindStringSubmatch(minted.InstallCommand)
		if match == nil || match[1] != url || match[3] != url || minted.ThisMachineOnly != wantMarked {
			t.Errorf("%s: answer = %+v; want the URL in the command and this_machine_only = %v", url, minted, wantMarked)
		}
		if enrolled := api.mustExchange(minted.EnrollToken, "server.example"); len(enrolled.Endpoints) != 1 || enrolled.Endpoints[0] != url {
			t.Errorf("%s: endpoints = %v; want the URL alone", url, enrolled.Endpoints)
		}
	}
}
