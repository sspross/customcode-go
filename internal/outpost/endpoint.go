package outpost

import (
	"fmt"
	"strings"

	"github.com/sspross/customcode-go/internal/wire"
)

func socketURL(endpoint string) (string, error) {
	base := strings.TrimRight(endpoint, "/")
	if rest, isHTTPS := strings.CutPrefix(base, "https://"); isHTTPS {
		return "wss://" + rest + wire.OutpostPath, nil
	}
	if rest, isHTTP := strings.CutPrefix(base, "http://"); isHTTP {
		return "ws://" + rest + wire.OutpostPath, nil
	}
	return "", fmt.Errorf("outpost: endpoint %q must start with http:// or https://", endpoint)
}
