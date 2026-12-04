package osupdatewarning

import (
	"context"

	"github.com/sspross/customcode-go/internal/httpserver"
	"github.com/sspross/customcode-go/internal/outposthub"
	"github.com/sspross/customcode-go/internal/wire"
)

func init() {
	httpserver.Register(func(_ *httpserver.Routes, dependencies httpserver.Dependencies) {
		live := storeOf(dependencies.Hub)
		outposthub.Handle(dependencies.Hub, func(_ context.Context, connection *outposthub.Connection, report wire.OSUpdates) error {
			live.keep(connection, report)
			return nil
		})
		dependencies.Hub.OnDisconnect(live.dropReportOver)
	})
}
