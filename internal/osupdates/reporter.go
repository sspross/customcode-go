package osupdates

import (
	"context"
	"log/slog"
	"reflect"
	"time"

	"github.com/sspross/customcode-go/internal/outpost"
	"github.com/sspross/customcode-go/internal/wire"
)

const probeIntervalSeconds = 300

type ReporterOptions struct {
	Machine Machine
	Wait    func(ctx context.Context) (connected bool)
	Logger  *slog.Logger
}

type Reporter struct {
	machine Machine
	wait    func(ctx context.Context) bool
	logger  *slog.Logger
}

func NewReporter(options ReporterOptions) *Reporter {
	reporter := &Reporter{machine: options.Machine, wait: options.Wait, logger: options.Logger}
	if reporter.wait == nil {
		reporter.wait = waitOneProbeInterval
	}
	if reporter.logger == nil {
		reporter.logger = slog.New(slog.DiscardHandler)
	}
	return reporter
}

func waitOneProbeInterval(ctx context.Context) (connected bool) {
	timer := time.NewTimer(probeIntervalSeconds * time.Second)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-timer.C:
		return true
	}
}

func (reporter *Reporter) Register(client *outpost.Client) {
	client.OnConnect(func(ctx context.Context, session *outpost.Session) {
		go reporter.ReportWhileConnected(ctx, session.Send)
	})
}

func (reporter *Reporter) ReportWhileConnected(ctx context.Context, send func(context.Context, wire.Message) error) {
	var lastSent *wire.OSUpdates
	for {
		report, hasReport := Probe(ctx, reporter.machine)
		if ctx.Err() != nil {
			return
		}
		if hasReport && (lastSent == nil || !reflect.DeepEqual(*lastSent, report)) {
			if err := send(ctx, report); err != nil {
				reporter.logger.Info("os updates report not sent", "error", err.Error())
				return
			}
			lastSent = &report
		}
		if !reporter.wait(ctx) {
			return
		}
	}
}
