package outposttunnel_test

import (
	"testing"

	"github.com/sspross/customcode-go/internal/outposttunnel"
	"github.com/sspross/customcode-go/internal/wire"
)

func TestParseDeviceCodeReadsTheURLAndTheCodeOfTheLoginPrompt(t *testing.T) {
	for output, want := range map[string][2]string{
		"To grant access to the server, please log into https://github.com/login/device and use code ABCD-1234\n": {"https://github.com/login/device", "ABCD-1234"},
		"To grant access to the server, please log into https://github.com/login/device, and use code 9F2A-77C1.": {"https://github.com/login/device", "9F2A-77C1"},
	} {
		url, code, found := outposttunnel.ParseDeviceCode(output)
		if !found || url != want[0] || code != want[1] {
			t.Errorf("%q: got %q, %q, %v; want %v", output, url, code, found, want)
		}
	}
}

func TestParseDeviceCodeFindsNothingInOtherOutput(t *testing.T) {
	for _, output := range []string{"", "Checking for updates\n", "visit https://github.com/login/device\n"} {
		if url, code, found := outposttunnel.ParseDeviceCode(output); found {
			t.Errorf("%q: found %q, %q", output, url, code)
		}
	}
}

func TestParseStatusReadsTheFirstJSONObjectLine(t *testing.T) {
	running := wire.EditorTunnelStatus{State: wire.EditorTunnelRunning}
	for output, want := range map[string]wire.EditorTunnelStatus{
		`{"tunnel":{"name":"cc-laptop","tunnel":"Connected"},"service_installed":true}`:                                       running,
		`{"tunnel":{"name":"cc-laptop"},"service_installed":true}`:                                                            running,
		"*\n* Visual Studio Code Server\n*\n" + `{"tunnel":{"name":"cc-laptop","tunnel":"Connected"}}` + "\n":                 running,
		"{not json\n" + `{"tunnel":"cc-laptop"}`:                                                                              running,
		`{"tunnel":{"name":"cc-laptop","tunnel":"Disconnected","last_fail_reason":"token expired"},"service_installed":true}`: {State: wire.EditorTunnelFailed, Error: "the tunnel is not connected to the relay: token expired"},
		`{"tunnel":{"name":"cc-laptop","tunnel":"Disconnected"}}`:                                                             {State: wire.EditorTunnelFailed, Error: "the tunnel is not connected to the relay"},
		`{"tunnel":{"name":"cc-laptop","tunnel":null}}`:                                                                       {State: wire.EditorTunnelFailed, Error: "the tunnel is not connected to the relay"},
		`{"tunnel":null,"service_installed":true}`:                                                                            {State: wire.EditorTunnelFailed, Error: "the tunnel service is installed but no tunnel is running"},
		`{"tunnel":null,"service_installed":false}`:                                                                           {State: wire.EditorTunnelOff},
		`{}`:              {State: wire.EditorTunnelOff},
		"no status today": {State: wire.EditorTunnelFailed, Error: "code tunnel status printed no status: no status today"},
		`["tunnel"]`:      {State: wire.EditorTunnelFailed, Error: `code tunnel status printed no status: ["tunnel"]`},
	} {
		if got := outposttunnel.ParseStatus(output); got != want {
			t.Errorf("%q: got %+v, want %+v", output, got, want)
		}
	}
}
