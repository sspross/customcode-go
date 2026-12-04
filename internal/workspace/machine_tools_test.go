package workspace_test

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/sspross/customcode-go/internal/api"
	"github.com/sspross/customcode-go/internal/apitest"
	"github.com/sspross/customcode-go/internal/fakeoutpost"
	"github.com/sspross/customcode-go/internal/harnessprobe"
	"github.com/sspross/customcode-go/internal/outpost"
	"github.com/sspross/customcode-go/internal/outposthub"
	_ "github.com/sspross/customcode-go/internal/outpostsocket"
	"github.com/sspross/customcode-go/internal/wire"
)

const (
	toolsWaitSeconds = 10
	toolsPollEvery   = 10 * time.Millisecond
)

type connectedAPI struct {
	client
	endpoint string
}

func loggedInWithHub(t *testing.T) connectedAPI {
	t.Helper()
	server := apitest.NewServerWithHub(t, apitest.ServerURL, outposthub.New())
	return connectedAPI{client: client{t: t, server: server, cookies: server.LogIn(t)}, endpoint: fakeoutpost.Listen(t, server)}
}

func (c connectedAPI) listedTools(machineID int) *api.ToolsOut {
	c.t.Helper()
	var machines []api.MachineOut
	answer := c.sendFitting("/api/machines", "GET", "/api/machines", "")
	if err := json.Unmarshal([]byte(answer.Body), &machines); err != nil {
		c.t.Fatalf("GET /api/machines answered %s: %v", answer.Body, err)
	}
	for _, machine := range machines {
		if machine.ID == machineID {
			return machine.Tools
		}
	}
	c.t.Fatalf("machine %d is not listed in %s", machineID, answer.Body)
	return nil
}

func (c connectedAPI) polledTools(machineID string) *api.ToolsOut {
	c.t.Helper()
	var status api.StatusOut
	answer := c.sendFitting("/api/status", "GET", "/api/status", "")
	if err := json.Unmarshal([]byte(answer.Body), &status); err != nil {
		c.t.Fatalf("GET /api/status answered %s: %v", answer.Body, err)
	}
	return status.Machines[machineID].Tools
}

func (c connectedAPI) waitUntil(what string, holds func() bool) {
	c.t.Helper()
	deadline := time.Now().Add(toolsWaitSeconds * time.Second)
	for !holds() {
		if time.Now().After(deadline) {
			c.t.Fatalf("timed out waiting until %s", what)
		}
		time.Sleep(toolsPollEvery)
	}
}

func TestReportedToolVersionsReachTheMachineListAndTheStatusPoll(t *testing.T) {
	spine := loggedInWithHub(t)
	machine := fakeoutpost.Enroll(t, spine.server, spine.cookies, "laptop")
	outpost := fakeoutpost.Connect(t, spine.endpoint, machine)

	outpost.Send(wire.Tools{Claude: new("2.1.300"), Agy: new("1.5.11"), GH: new("2.60.0")})

	spine.waitUntil("the report is listed", func() bool { return spine.listedTools(machine.ID) != nil })
	wantAgents := map[string]*string{"claude": new("2.1.300"), "pi": nil, "opencode": nil, "codex": nil, "agy": new("1.5.11")}
	for source, tools := range map[string]*api.ToolsOut{"machine list": spine.listedTools(machine.ID), "status poll": spine.polledTools("1")} {
		if tools == nil || !reflect.DeepEqual(tools.Agents, wantAgents) || tools.Gh == nil || *tools.Gh != "2.60.0" || tools.Config == nil {
			encoded, _ := json.Marshal(tools)
			t.Fatalf("%s tools = %s; want claude 2.1.300, agy 1.5.11, gh 2.60.0, the other three null and an empty config", source, encoded)
		}
	}
}

func TestAMachineWithNoCLIAtAllListsEveryOneAsNull(t *testing.T) {
	spine := loggedInWithHub(t)
	machine := fakeoutpost.Enroll(t, spine.server, spine.cookies, "vm")
	outpost := fakeoutpost.Connect(t, spine.endpoint, machine)

	outpost.Send(wire.Tools{})

	spine.waitUntil("the report is listed", func() bool { return spine.listedTools(machine.ID) != nil })
	encoded, _ := json.Marshal(spine.listedTools(machine.ID))
	unknown := `{"verdict":"unknown","hash":null,"error":null}`
	want := `{"agents":{"agy":null,"claude":null,"codex":null,"opencode":null,"pi":null},"gh":null,"config":{` +
		`"antigravity":` + unknown + `,"claude":` + unknown + `,"codex":` + unknown + `,"opencode":` + unknown + `,"pi":` + unknown + `}}`
	if string(encoded) != want {
		t.Fatalf("tools = %s; want %s", encoded, want)
	}
}

func TestTheServersVerdictOnEachConfigDirReachesTheMachineListAndTheStatusPoll(t *testing.T) {
	spine := loggedInWithHub(t)
	machine := fakeoutpost.Enroll(t, spine.server, spine.cookies, "laptop")
	outpost := fakeoutpost.Connect(t, spine.endpoint, machine)

	outpost.Send(wire.Tools{Config: wire.ConfigStates{
		"claude":   {Hash: new("309373cf")},
		"pi":       {Hash: new("309373cf"), Error: new("disk full")},
		"opencode": {},
	}})

	spine.waitUntil("the report is listed", func() bool { return spine.listedTools(machine.ID) != nil })
	want := map[string]api.ConfigStateOut{
		"claude":      {Verdict: "current", Hash: new("309373cf")},
		"pi":          {Verdict: "failed", Hash: new("309373cf"), Error: new("disk full")},
		"opencode":    {Verdict: "pending"},
		"codex":       {Verdict: "unknown"},
		"antigravity": {Verdict: "unknown"},
	}
	for source, tools := range map[string]*api.ToolsOut{"machine list": spine.listedTools(machine.ID), "status poll": spine.polledTools("1")} {
		if tools == nil || !reflect.DeepEqual(tools.Config, want) {
			encoded, _ := json.Marshal(tools)
			t.Fatalf("%s tools = %s; want the verdicts current, failed, pending and two unknown", source, encoded)
		}
	}
}

func TestToolVersionsAreUnknownAgainOnceTheOutpostIsGone(t *testing.T) {
	spine := loggedInWithHub(t)
	machine := fakeoutpost.Enroll(t, spine.server, spine.cookies, "laptop")
	outpost := fakeoutpost.Connect(t, spine.endpoint, machine)
	outpost.Send(wire.Tools{Claude: new("2.1.300")})
	spine.waitUntil("the report is listed", func() bool { return spine.listedTools(machine.ID) != nil })

	outpost.Disconnect()

	spine.waitUntil("the report is gone", func() bool { return spine.listedTools(machine.ID) == nil })
	reconnected := fakeoutpost.Connect(t, spine.endpoint, machine)
	reconnected.IgnorePings()
	if tools := spine.listedTools(machine.ID); tools != nil {
		t.Fatalf("tools after a reconnect that reported nothing = %+v; want none", tools)
	}
}

func TestATerminalOpensOnAMachineThatNeverReportedToolsOrHasNoHarness(t *testing.T) {
	reports := map[string]func(outpost *fakeoutpost.Outpost){
		"never sent tools":          func(*fakeoutpost.Outpost) {},
		"reported every CLI absent": func(outpost *fakeoutpost.Outpost) { outpost.Send(wire.Tools{}) },
	}
	for name, report := range reports {
		t.Run(name, func(t *testing.T) {
			spine := loggedInWithHub(t)
			machine := fakeoutpost.Enroll(t, spine.server, spine.cookies, "vm")
			report(fakeoutpost.Connect(t, spine.endpoint, machine))
			spine.mustSend(201, "POST", "/api/projects", `{"name":"website","machine_id":1,"remote_dir":"~/website"}`)
			spine.mustSend(200, "POST", "/api/projects/1/open", "")

			assertAnswer(t, spine.send("POST", "/api/sessions/1/terminals", ""), 201, `{"id":1}`+"\n")
		})
	}
}

func TestTheRealOutpostReportsWhatItsLoginShellFinds(t *testing.T) {
	spine := loggedInWithHub(t)
	machine := fakeoutpost.Enroll(t, spine.server, spine.cookies, "laptop")
	home := t.TempDir()
	toolDirectory := filepath.Join(home, "version-manager", "bin")
	if err := os.MkdirAll(toolDirectory, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(toolDirectory, "codex"), []byte("#!/bin/sh\necho 'codex-cli 0.40.0'\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(home, ".profile"), []byte("echo 'Welcome'\nPATH=\""+toolDirectory+":$PATH\"\nexport PATH\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	client, err := outpost.New(outpost.Config{Endpoints: []string{spine.endpoint}, Credential: machine.Credential}, outpost.Options{Hostname: "laptop"})
	if err != nil {
		t.Fatal(err)
	}
	harnessprobe.NewReporter(harnessprobe.ReporterOptions{
		Environ: func() []string { return []string{"HOME=" + home, "SHELL=/bin/sh", "PATH=/usr/bin:/bin"} },
	}).Register(client)
	ctx, stop := context.WithCancel(context.Background())
	finished := make(chan struct{})
	go func() {
		defer close(finished)
		_ = client.Run(ctx)
	}()
	t.Cleanup(func() {
		stop()
		<-finished
	})

	spine.waitUntil("the Outpost's report is listed", func() bool { return spine.listedTools(machine.ID) != nil })

	tools := spine.listedTools(machine.ID)
	if codex := tools.Agents["codex"]; codex == nil || *codex != "0.40.0" {
		t.Fatalf("codex = %v; want 0.40.0, found through the rc file's PATH line", codex)
	}
	for _, absent := range []string{"claude", "pi", "opencode", "agy"} {
		if version, listed := tools.Agents[absent]; !listed || version != nil {
			t.Fatalf("%s = %v (listed %v); want it listed as null", absent, version, listed)
		}
	}
}
