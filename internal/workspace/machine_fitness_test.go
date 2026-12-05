package workspace_test

import (
	"encoding/json"
	"reflect"
	"testing"

	"github.com/sspross/customcode-go/internal/api"
	"github.com/sspross/customcode-go/internal/fakeoutpost"
	"github.com/sspross/customcode-go/internal/wire"
)

const (
	notYetAppliedRefusal = "This Machine has not reported an applied Config Dir yet. The reconcile runs when its Outpost connects; " +
		"if its Outpost row reads outdated, press Upgrade."
	didNotLandRefusal = "This Machine's Config Dir did not land. Pi: disk full"
)

func (c connectedAPI) listedFitness(machineID int) api.FitnessOut {
	c.t.Helper()
	var machines []api.MachineOut
	answer := c.sendFitting("/api/machines", "GET", "/api/machines", "")
	if err := json.Unmarshal([]byte(answer.Body), &machines); err != nil {
		c.t.Fatalf("GET /api/machines answered %s: %v", answer.Body, err)
	}
	for _, machine := range machines {
		if machine.ID == machineID {
			return machine.Fitness
		}
	}
	c.t.Fatalf("machine %d is not listed in %s", machineID, answer.Body)
	return api.FitnessOut{}
}

func (c connectedAPI) polledFitness(machineID string) api.FitnessOut {
	c.t.Helper()
	var status api.StatusOut
	answer := c.sendFitting("/api/status", "GET", "/api/status", "")
	if err := json.Unmarshal([]byte(answer.Body), &status); err != nil {
		c.t.Fatalf("GET /api/status answered %s: %v", answer.Body, err)
	}
	return status.Machines[machineID].Fitness
}

func (c connectedAPI) assertFitness(machineID int, want api.FitnessOut) {
	c.t.Helper()
	for source, fitness := range map[string]api.FitnessOut{"machine list": c.listedFitness(machineID), "status poll": c.polledFitness("1")} {
		if !reflect.DeepEqual(fitness, want) {
			got, _ := json.Marshal(fitness)
			wanted, _ := json.Marshal(want)
			c.t.Fatalf("%s fitness = %s; want %s", source, got, wanted)
		}
	}
}

func (c connectedAPI) openAProjectOnTheMachine() {
	c.t.Helper()
	c.mustSend(201, "POST", "/api/projects", `{"name":"website","machine_id":1,"remote_dir":"~/website"}`)
	c.mustSend(200, "POST", "/api/projects/1/open", "")
}

func TestAMachineStillApplyingItsConfigDirsReadsNotYetFitWithTheSentenceATerminalIsRefusedWith(t *testing.T) {
	spine := loggedInWithHub(t)
	machine := fakeoutpost.Enroll(t, spine.server, spine.cookies, "laptop")
	fakeoutpost.ConnectReporting(t, spine.endpoint, machine, wire.ConfigStates{"claude": {Hash: new("309373cf")}, "pi": {}})
	spine.openAProjectOnTheMachine()

	spine.assertFitness(machine.ID, api.FitnessOut{Verdict: "not_yet", Refusal: new(notYetAppliedRefusal)})
	assertAnswer(t, spine.send("POST", "/api/sessions/1/terminals", ""), 409, `{"detail":"`+notYetAppliedRefusal+`"}`+"\n")
}

func TestAMachineWhoseApplyFailedReadsUnfitWithTheSentenceATerminalIsRefusedWith(t *testing.T) {
	spine := loggedInWithHub(t)
	machine := fakeoutpost.Enroll(t, spine.server, spine.cookies, "laptop")
	fakeoutpost.ConnectReporting(t, spine.endpoint, machine, wire.ConfigStates{"claude": {}, "pi": {Error: new("disk full")}})
	spine.openAProjectOnTheMachine()

	spine.assertFitness(machine.ID, api.FitnessOut{Verdict: "unfit", Refusal: new(didNotLandRefusal)})
	assertAnswer(t, spine.send("POST", "/api/sessions/1/terminals", ""), 409, `{"detail":"`+didNotLandRefusal+`"}`+"\n")
}

func TestAMachineThatAppliedEveryConfigDirReadsFitOnceItsToolsReportReplacedTheHello(t *testing.T) {
	spine := loggedInWithHub(t)
	machine := fakeoutpost.Enroll(t, spine.server, spine.cookies, "laptop")
	outpost := fakeoutpost.ConnectReporting(t, spine.endpoint, machine, wire.ConfigStates{"claude": {}})
	spine.assertFitness(machine.ID, api.FitnessOut{Verdict: "not_yet", Refusal: new(notYetAppliedRefusal)})

	outpost.Send(wire.Tools{Config: wire.ConfigStates{"claude": {Hash: new("309373cf")}}})

	spine.waitUntil("the report is listed", func() bool { return spine.listedTools(machine.ID) != nil })
	spine.assertFitness(machine.ID, api.FitnessOut{Verdict: "fit"})
}

func TestAMachineThatIsNotConnectedReadsFitBecauseNothingIsRefusedThere(t *testing.T) {
	spine := loggedInWithHub(t)
	machine := fakeoutpost.Enroll(t, spine.server, spine.cookies, "laptop")
	spine.openAProjectOnTheMachine()

	spine.assertFitness(machine.ID, api.FitnessOut{Verdict: "fit"})
	assertAnswer(t, spine.send("POST", "/api/sessions/1/terminals", ""), 201, `{"id":1}`+"\n")
}
