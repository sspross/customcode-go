package parcel

import (
	"net/http"
	"os"
	"path/filepath"

	"github.com/sspross/customcode-go/internal/account"
	"github.com/sspross/customcode-go/internal/httpserver"
	"github.com/sspross/customcode-go/internal/store"
	"github.com/sspross/customcode-go/internal/terminaltoken"
)

const (
	parcelIDSegment = "parcel_id"
	spoolFolder     = "parcels"
)

type parcels struct {
	store          *store.Store
	tokens         *terminaltoken.Index
	ledger         *ledger
	spoolDirectory string
}

func init() {
	httpserver.Register(func(routes *httpserver.Routes, dependencies httpserver.Dependencies) {
		feature := parcels{
			store:  dependencies.Store,
			tokens: dependencies.TerminalTokens,
			ledger: ledgerOf(dependencies.TerminalTokens),
		}
		if dependencies.DataDirectory != "" {
			feature.spoolDirectory = filepath.Join(dependencies.DataDirectory, spoolFolder)
			_ = os.RemoveAll(feature.spoolDirectory)
		}
		routes.HandleFunc("POST /api/parcels", feature.receive)
		routes.Handle("GET /api/parcels/{"+parcelIDSegment+"}/download",
			account.RequireSession(dependencies.Store, http.HandlerFunc(feature.download)))
		routes.Handle("DELETE /api/parcels/{"+parcelIDSegment+"}",
			account.RequireSession(dependencies.Store, http.HandlerFunc(feature.dismiss)))
	})
}
