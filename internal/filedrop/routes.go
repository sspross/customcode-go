package filedrop

import (
	"net/http"
	"os"
	"path/filepath"

	"github.com/sspross/customcode-go/internal/account"
	"github.com/sspross/customcode-go/internal/httpserver"
	"github.com/sspross/customcode-go/internal/outposthub"
	"github.com/sspross/customcode-go/internal/store"
	"github.com/sspross/customcode-go/internal/terminal"
)

const (
	DefaultRemoteDirectory = "/tmp/customcode-drops"
	FetchPathPrefix        = "/outpost/drops/"
	terminalIDSegment      = "terminal_id"
	dropIDSegment          = "drop_id"
	spoolFolder            = "drops"
)

type drops struct {
	store           *store.Store
	hub             *outposthub.Hub
	terminals       *terminal.Registry
	ledger          *ledger
	spoolDirectory  string
	remoteDirectory string
}

func init() {
	httpserver.Register(func(routes *httpserver.Routes, dependencies httpserver.Dependencies) {
		feature := drops{
			store:           dependencies.Store,
			hub:             dependencies.Hub,
			terminals:       dependencies.Terminals,
			ledger:          ledgerOf(dependencies.Hub),
			remoteDirectory: dependencies.DropDirectory,
		}
		if feature.remoteDirectory == "" {
			feature.remoteDirectory = DefaultRemoteDirectory
		}
		if dependencies.DataDirectory != "" {
			feature.spoolDirectory = filepath.Join(dependencies.DataDirectory, spoolFolder)
			_ = os.RemoveAll(feature.spoolDirectory)
		}
		routes.Handle("POST /api/terminals/{"+terminalIDSegment+"}/drop",
			account.RequireSession(dependencies.Store, http.HandlerFunc(feature.accept)))
		routes.HandleFunc("GET "+FetchPathPrefix+"{"+dropIDSegment+"}", feature.servePayloadOnce)
		outposthub.Handle(dependencies.Hub, feature.settle)
	})
}
