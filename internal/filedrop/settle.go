package filedrop

import (
	"context"
	"strings"
	"unicode"

	"github.com/sspross/customcode-go/internal/outposthub"
	"github.com/sspross/customcode-go/internal/wire"
)

const (
	unnamedFailure       = "The Machine could not write the file."
	untypablePathFailure = "The Machine reported a path that cannot be typed into a Terminal."
	afterTheTypedPath    = " "
)

func (d drops) settle(_ context.Context, connection *outposthub.Connection, result wire.DropResult) error {
	failure := ""
	switch {
	case !result.OK && result.Error != "":
		failure = result.Error
	case !result.OK:
		failure = unnamedFailure
	case result.Path == "" || strings.ContainsFunc(result.Path, unicode.IsControl):
		failure = untypablePathFailure
	}
	settled, accepted := d.ledger.settle(result.DropID, connection.MachineID(), result.Path, failure)
	if !accepted || settled.state != stateLanded {
		return nil
	}
	if runtime, live := d.terminals.Get(settled.terminalID); live {
		runtime.Write([]byte(settled.path + afterTheTypedPath))
	}
	return nil
}
