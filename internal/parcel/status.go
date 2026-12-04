package parcel

import (
	"context"

	"github.com/sspross/customcode-go/internal/api"
	"github.com/sspross/customcode-go/internal/httpserver"
	"github.com/sspross/customcode-go/internal/statuspoll"
)

func init() {
	statuspoll.Register(func(dependencies httpserver.Dependencies) statuspoll.Contributor {
		held := ledgerOf(dependencies.TerminalTokens)
		return func(_ context.Context, _ statuspoll.Query, status *api.StatusOut) error {
			for _, parcel := range held.listed() {
				status.Parcels[parcel.parcelID] = api.ParcelStatusOut{
					ID: parcel.parcelID, Filename: parcel.filename, SizeBytes: int(parcel.sizeBytes),
					ProjectID: parcel.projectID, TerminalID: parcel.terminalID, CreatedAt: parcel.createdAt.UTC(),
				}
			}
			return nil
		}
	})
}
