package osupdates_test

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"github.com/sspross/customcode-go/internal/osupdates"
	"github.com/sspross/customcode-go/internal/wire"
)

type probedInTurn struct {
	machines []*fakeMachine
	probed   int
}

func (turns *probedInTurn) reporter(t *testing.T, stop context.CancelFunc) *osupdates.Reporter {
	t.Helper()
	seams := make([]osupdates.Machine, 0, len(turns.machines))
	for _, machine := range turns.machines {
		seams = append(seams, machine.seam(t))
	}
	current := func() osupdates.Machine { return seams[min(turns.probed, len(seams)-1)] }
	return osupdates.NewReporter(osupdates.ReporterOptions{
		Machine: osupdates.Machine{
			LookPath: func(program string) (string, error) { return current().LookPath(program) },
			Run: func(ctx context.Context, program string, arguments ...string) ([]byte, error) {
				return current().Run(ctx, program, arguments...)
			},
			RebootRequiredPath: seams[0].RebootRequiredPath,
		},
		Wait: func(context.Context) bool {
			turns.probed++
			if turns.probed == len(seams) {
				stop()
				return false
			}
			return true
		},
	})
}

func sentWhileConnected(t *testing.T, machines ...*fakeMachine) []wire.Message {
	t.Helper()
	ctx, stop := context.WithCancel(context.Background())
	defer stop()
	turns := &probedInTurn{machines: machines}
	var sent []wire.Message
	turns.reporter(t, stop).ReportWhileConnected(ctx, func(_ context.Context, message wire.Message) error {
		sent = append(sent, message)
		return nil
	})
	return sent
}

func TestTheFirstReportIsSentAndALaterOneOnlyWhenItChanged(t *testing.T) {
	sent := sentWhileConnected(t,
		&fakeMachine{hasAptGet: true, simulationFile: "ubuntu-upgrade-simulation.txt"},
		&fakeMachine{hasAptGet: true, simulationFile: "ubuntu-upgrade-simulation.txt"},
		&fakeMachine{hasAptGet: true, simulationFile: "nothing-to-upgrade-simulation.txt"},
		&fakeMachine{hasAptGet: true, simulationFile: "nothing-to-upgrade-simulation.txt"},
	)

	want := []wire.Message{
		wire.OSUpdates{PendingCount: 3, RebootRequiredPackages: []string{}},
		wire.OSUpdates{PendingCount: 0, RebootRequiredPackages: []string{}},
	}
	if !reflect.DeepEqual(sent, want) {
		t.Fatalf("sent %+v; want %+v", sent, want)
	}
}

func TestAMachineWithoutAptGetSendsNothing(t *testing.T) {
	sent := sentWhileConnected(t, &fakeMachine{rebootRequired: true}, &fakeMachine{})

	if len(sent) != 0 {
		t.Fatalf("sent %+v; want nothing", sent)
	}
}

func TestReportingEndsWhenTheConnectionNoLongerTakesAReport(t *testing.T) {
	ctx, stop := context.WithCancel(context.Background())
	defer stop()
	turns := &probedInTurn{machines: []*fakeMachine{
		{hasAptGet: true, simulationFile: "ubuntu-upgrade-simulation.txt"},
		{hasAptGet: true, simulationFile: "nothing-to-upgrade-simulation.txt"},
		{hasAptGet: true, simulationFile: "nothing-to-upgrade-simulation.txt"},
	}}
	attempts := 0

	turns.reporter(t, stop).ReportWhileConnected(ctx, func(context.Context, wire.Message) error {
		attempts++
		return errors.New("disconnected")
	})

	if attempts != 1 || turns.probed != 0 {
		t.Fatalf("tried to send %d times and waited %d times; want one attempt and no wait", attempts, turns.probed)
	}
}
