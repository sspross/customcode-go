package outpostcli

import (
	"context"
	"log/slog"
	"strings"
	"time"

	"github.com/sspross/customcode-go/internal/outpost"
	"github.com/sspross/customcode-go/internal/outpostservice"
	"github.com/sspross/customcode-go/internal/wire"
)

const uninstallAnswerTimeoutSeconds = 10

type linesInto func(message string, attributes ...any)

func (log linesInto) Write(output []byte) (int, error) {
	for line := range strings.Lines(string(output)) {
		if text := strings.TrimSpace(line); text != "" {
			log(text)
		}
	}
	return len(output), nil
}

func init() {
	outpost.RegisterFeature(func(client *outpost.Client, machine outpost.Machine) {
		UninstallOnRequest(client, outpostservice.ThisMachine, machine.Logger, machine.Stop)
	})
}

func UninstallOnRequest(client *outpost.Client, thisMachine func() (outpostservice.Host, error), logger *slog.Logger, stopRunning func()) {
	client.Handle(wire.Uninstall{}.Type(), func(ctx context.Context, session *outpost.Session, _ wire.Message) error {
		logger.Info("uninstall requested by the server")
		answering, cancel := context.WithTimeout(ctx, uninstallAnswerTimeoutSeconds*time.Second)
		err := session.SendAndWaitUntilWritten(answering, wire.UninstallStarted{})
		cancel()
		if err != nil {
			logger.Info("the server could not be told that the uninstall started", "error", err.Error())
		}
		uninstall(thisMachine, nil, linesInto(logger.Info), linesInto(logger.Error))
		stopRunning()
		return nil
	})
}
