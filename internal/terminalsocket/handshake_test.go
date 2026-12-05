package terminalsocket_test

import (
	"net/http"
	"testing"
)

const (
	originOfTheServer = "https://customcode.example.com"
	foreignOrigin     = "https://foreign.example"
)

func TestAHandshakeIsRefusedWithoutASessionFromAForeignOriginOrForAnUnknownTerminal(t *testing.T) {
	stack := newStack(t)
	place := stack.workplace()
	outpost := stack.Connect(place.machine)
	known := terminalPath(place.terminalID)
	cases := []struct {
		name       string
		path       string
		origin     string
		cookies    []*http.Cookie
		wantStatus int
	}{
		{"no session", known, originOfTheServer, nil, 401},
		{"an unknown session", known, originOfTheServer, []*http.Cookie{{Name: "sessionid", Value: "unknown"}}, 401},
		{"a foreign origin", known, foreignOrigin, stack.Cookies, 403},
		{"no origin", known, "", stack.Cookies, 403},
		{"an unknown terminal", terminalPath(place.terminalID + 1), originOfTheServer, stack.Cookies, 404},
		{"a terminal id that is no number", "/ws/terminal/first/", originOfTheServer, stack.Cookies, 404},
	}

	for _, testCase := range cases {
		refused := stack.dial(testCase.path, testCase.origin, testCase.cookies)

		if refused.err == nil || refused.status != testCase.wantStatus {
			t.Errorf("%s: status = %d, err = %v; want a refused handshake with %d",
				testCase.name, refused.status, refused.err, testCase.wantStatus)
		}
	}

	stack.view(place.terminalID)
	expectSpawn(t, outpost, spawnOf(place.terminalID, defaultColumns, defaultRows))
}
