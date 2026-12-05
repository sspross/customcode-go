package outposttunnel

import (
	"encoding/json"
	"regexp"
	"strings"

	"github.com/sspross/customcode-go/internal/wire"
)

const (
	tunnelConnected       = "Connected"
	tunnelKey             = "tunnel"
	serviceInstalledKey   = "service_installed"
	lastFailReasonKey     = "last_fail_reason"
	notConnectedError     = "the tunnel is not connected to the relay"
	serviceWithoutTunnel  = "the tunnel service is installed but no tunnel is running"
	noStatusErrorPrefix   = "code tunnel status printed no status: "
	deviceCodeTrailing    = "."
	verificationURLCutset = ".,"
)

var deviceCodePattern = regexp.MustCompile(`(https?://\S+)\s.*?\bcode\s+([A-Za-z0-9-]+)`)

var off = wire.EditorTunnelStatus{State: wire.EditorTunnelOff}

func failed(reason string) wire.EditorTunnelStatus {
	return wire.EditorTunnelStatus{State: wire.EditorTunnelFailed, Error: reason}
}

func ParseDeviceCode(output string) (verificationURL, deviceCode string, found bool) {
	match := deviceCodePattern.FindStringSubmatch(output)
	if match == nil {
		return "", "", false
	}
	return strings.TrimRight(match[1], verificationURLCutset), strings.TrimRight(match[2], deviceCodeTrailing), true
}

func ParseStatus(output string) wire.EditorTunnelStatus {
	for line := range strings.Lines(output) {
		var status map[string]any
		if line = strings.TrimSpace(line); !strings.HasPrefix(line, "{") || json.Unmarshal([]byte(line), &status) != nil {
			continue
		}
		if tunnel, isObject := status[tunnelKey].(map[string]any); isObject {
			return stateOfRunningTunnel(tunnel)
		}
		if isTruthy(status[tunnelKey]) {
			return wire.EditorTunnelStatus{State: wire.EditorTunnelRunning}
		}
		if isTruthy(status[serviceInstalledKey]) {
			return failed(serviceWithoutTunnel)
		}
		return off
	}
	return failed(noStatusErrorPrefix + output)
}

func stateOfRunningTunnel(tunnel map[string]any) wire.EditorTunnelStatus {
	if connection, reported := tunnel[tunnelKey]; !reported || connection == tunnelConnected {
		return wire.EditorTunnelStatus{State: wire.EditorTunnelRunning}
	}
	if reason, _ := tunnel[lastFailReasonKey].(string); reason != "" {
		return failed(notConnectedError + ": " + reason)
	}
	return failed(notConnectedError)
}

func isTruthy(value any) bool {
	switch typed := value.(type) {
	case bool:
		return typed
	case string:
		return typed != ""
	case float64:
		return typed != 0
	case []any:
		return len(typed) != 0
	}
	return false
}
