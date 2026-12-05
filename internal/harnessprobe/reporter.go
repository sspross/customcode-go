package harnessprobe

import (
	"context"
	"log/slog"
	"os"
	"sync"

	"github.com/sspross/customcode-go/internal/outpost"
	"github.com/sspross/customcode-go/internal/wire"
)

type ReporterOptions struct {
	Environ func() []string
	Config  func() wire.ConfigStates
	Logger  *slog.Logger
}

type Reporter struct {
	environ func() []string
	config  func() wire.ConfigStates
	logger  *slog.Logger

	resolveOnce sync.Once
	loginPath   string

	reporting sync.Mutex
}

func NewReporter(options ReporterOptions) *Reporter {
	reporter := &Reporter{environ: options.Environ, config: options.Config, logger: options.Logger}
	if reporter.environ == nil {
		reporter.environ = os.Environ
	}
	if reporter.logger == nil {
		reporter.logger = slog.New(slog.DiscardHandler)
	}
	return reporter
}

func (reporter *Reporter) Register(client *outpost.Client) {
	client.OnConnect(func(ctx context.Context, session *outpost.Session) {
		go reporter.Report(ctx, session)
	})
}

func (reporter *Reporter) Report(ctx context.Context, session *outpost.Session) {
	reporter.reporting.Lock()
	defer reporter.reporting.Unlock()
	if ctx.Err() != nil {
		return
	}
	if err := session.Send(ctx, reporter.Tools(ctx)); err != nil {
		reporter.logger.Info("tools report not sent", "error", err.Error())
	}
}

func (reporter *Reporter) Tools(ctx context.Context) wire.Tools {
	environment := reporter.environ()
	tools := Probe(ctx, Probing{Path: reporter.resolvedLoginPath(ctx, environment), Environment: environment})
	if reporter.config != nil {
		tools.Config = reporter.config()
	}
	return tools
}

func (reporter *Reporter) LoginPath(ctx context.Context) string {
	return reporter.resolvedLoginPath(ctx, reporter.environ())
}

func (reporter *Reporter) resolvedLoginPath(ctx context.Context, environment []string) string {
	reporter.resolveOnce.Do(func() {
		resolved := ResolveLoginPath(context.WithoutCancel(ctx), LoginShell{Environment: environment})
		reporter.loginPath = resolved.Path
		if resolved.FromShell {
			reporter.logger.Info("PATH resolved from the login shell")
			return
		}
		reporter.logger.Warn("PATH not resolved from the login shell; probing with the Outpost's own PATH", "error", resolved.Err.Error())
	})
	return reporter.loginPath
}
