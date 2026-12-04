package workspace

import (
	"context"
	"sync"

	"github.com/sspross/customcode-go/internal/api"
	"github.com/sspross/customcode-go/internal/harness"
	"github.com/sspross/customcode-go/internal/machinestate"
	"github.com/sspross/customcode-go/internal/outposthub"
	"github.com/sspross/customcode-go/internal/wire"
)

type machineReport struct {
	connection   *outposthub.Connection
	tools        *wire.Tools
	configStates machinestate.States
}

type machineReports struct {
	lock      sync.Mutex
	byMachine map[int]machineReport
}

var (
	machineReportsLock  sync.Mutex
	machineReportsByHub = map[*outposthub.Hub]*machineReports{}
)

func machineReportsOf(hub *outposthub.Hub) *machineReports {
	machineReportsLock.Lock()
	defer machineReportsLock.Unlock()
	if reports, known := machineReportsByHub[hub]; known {
		return reports
	}
	reports := &machineReports{byMachine: map[int]machineReport{}}
	machineReportsByHub[hub] = reports
	hub.OnConnect(reports.seed)
	outposthub.Handle(hub, reports.keep)
	hub.OnDisconnect(reports.forget)
	return reports
}

func ConfigStates(hub *outposthub.Hub, connection *outposthub.Connection) machinestate.States {
	return machineReportsOf(hub).configStatesOver(connection)
}

func (reports *machineReports) seed(_ context.Context, connection *outposthub.Connection, hello wire.Hello) {
	reports.lock.Lock()
	defer reports.lock.Unlock()
	reports.byMachine[connection.MachineID()] = machineReport{connection: connection, configStates: machinestate.Parse(hello.Config)}
}

func (reports *machineReports) keep(_ context.Context, connection *outposthub.Connection, tools wire.Tools) error {
	reports.lock.Lock()
	defer reports.lock.Unlock()
	reports.byMachine[connection.MachineID()] = machineReport{connection: connection, tools: &tools, configStates: machinestate.Parse(tools.Config)}
	return nil
}

func (reports *machineReports) forget(connection *outposthub.Connection) {
	reports.lock.Lock()
	defer reports.lock.Unlock()
	if reports.byMachine[connection.MachineID()].connection == connection {
		delete(reports.byMachine, connection.MachineID())
	}
}

func (reports *machineReports) over(connection *outposthub.Connection) machineReport {
	reports.lock.Lock()
	defer reports.lock.Unlock()
	report := reports.byMachine[connection.MachineID()]
	if report.connection != connection {
		return machineReport{}
	}
	return report
}

func (reports *machineReports) configStatesOver(connection *outposthub.Connection) machinestate.States {
	return reports.over(connection).configStates
}

func (reports *machineReports) reportedOver(connection *outposthub.Connection) *api.ToolsOut {
	report := reports.over(connection)
	if report.tools == nil {
		return nil
	}
	return &api.ToolsOut{
		Agents: map[string]*string{
			harness.ClaudeCode.ProbeBinary:  report.tools.Claude,
			harness.Pi.ProbeBinary:          report.tools.Pi,
			harness.Opencode.ProbeBinary:    report.tools.Opencode,
			harness.Codex.ProbeBinary:       report.tools.Codex,
			harness.Antigravity.ProbeBinary: report.tools.Agy,
		},
		Gh:     report.tools.GH,
		Config: configStatesOut(report.configStates),
	}
}

func configStatesOut(states machinestate.States) map[string]api.ConfigStateOut {
	out := map[string]api.ConfigStateOut{}
	for _, each := range harness.All() {
		state := states[each.Key]
		out[each.Key] = api.ConfigStateOut{Verdict: string(states.Verdict(each)), Hash: state.Hash, Error: state.Error}
	}
	return out
}
