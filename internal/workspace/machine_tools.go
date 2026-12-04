package workspace

import (
	"context"
	"sync"

	"github.com/sspross/customcode-go/internal/api"
	"github.com/sspross/customcode-go/internal/harness"
	"github.com/sspross/customcode-go/internal/outposthub"
	"github.com/sspross/customcode-go/internal/wire"
)

type toolsReport struct {
	connection *outposthub.Connection
	tools      wire.Tools
}

type toolsReports struct {
	lock      sync.Mutex
	byMachine map[int]toolsReport
}

var (
	toolsReportsLock  sync.Mutex
	toolsReportsByHub = map[*outposthub.Hub]*toolsReports{}
)

func toolsReportsOf(hub *outposthub.Hub) *toolsReports {
	toolsReportsLock.Lock()
	defer toolsReportsLock.Unlock()
	if reports, known := toolsReportsByHub[hub]; known {
		return reports
	}
	reports := &toolsReports{byMachine: map[int]toolsReport{}}
	toolsReportsByHub[hub] = reports
	outposthub.Handle(hub, reports.keep)
	hub.OnDisconnect(reports.forget)
	return reports
}

func (reports *toolsReports) keep(_ context.Context, connection *outposthub.Connection, tools wire.Tools) error {
	reports.lock.Lock()
	defer reports.lock.Unlock()
	reports.byMachine[connection.MachineID()] = toolsReport{connection: connection, tools: tools}
	return nil
}

func (reports *toolsReports) forget(connection *outposthub.Connection) {
	reports.lock.Lock()
	defer reports.lock.Unlock()
	if reports.byMachine[connection.MachineID()].connection == connection {
		delete(reports.byMachine, connection.MachineID())
	}
}

func (reports *toolsReports) reportedOver(connection *outposthub.Connection) *api.ToolsOut {
	reports.lock.Lock()
	defer reports.lock.Unlock()
	report := reports.byMachine[connection.MachineID()]
	if report.connection != connection {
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
		Config: map[string]api.ConfigStateOut{},
	}
}
