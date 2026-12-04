package outpostcli

import (
	"context"
	"log/slog"
	"strings"

	"github.com/sspross/customcode-go/internal/outpost"
	"github.com/sspross/customcode-go/internal/outpostservice"
	"github.com/sspross/customcode-go/internal/wire"
)

type linesInto func(message string, attributes ...any)

func (log linesInto) Write(output []byte) (int, error) {
	for line := range strings.Lines(string(output)) {
		if text := strings.TrimSpace(line); text != "" {
			log(text)
		}
	}
	return len(output), nil
}

func UninstallOnRequest(client *outpost.Client, thisMachine func() (outpostservice.Host, error), logger *slog.Logger, stopRunning func()) {
	client.Handle(wire.Uninstall{}.Type(), func(context.Context, *outpost.Session, wire.Message) error {
		logger.Info("uninstall requested by the server")
		uninstall(thisMachine, nil, linesInto(logger.Info), linesInto(logger.Error))
		stopRunning()
		return nil
	})
}
