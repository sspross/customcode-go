package outboundtest

import (
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"

	"github.com/sspross/customcode-go/internal/outbound"
)

const (
	listedScheme = "https"
	listedPort   = "443"
)

type Hosts map[string]http.Handler

type stubbedHosts struct {
	gate  *outbound.Gate
	hosts Hosts
}

func (s stubbedHosts) RoundTrip(request *http.Request) (*http.Response, error) {
	if request.URL.Scheme != listedScheme {
		return nil, fmt.Errorf("outboundtest: %s is not an https request", request.URL)
	}
	port := request.URL.Port()
	if port == "" {
		port = listedPort
	}
	if err := s.gate.Check(net.JoinHostPort(request.URL.Hostname(), port)); err != nil {
		return nil, err
	}
	handler, stubbed := s.hosts[request.URL.Hostname()]
	if !stubbed {
		return nil, fmt.Errorf("outboundtest: no stub stands in for %s, and a test never reaches the network",
			request.URL.Hostname())
	}
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)
	return recorder.Result(), nil
}

func Client(gate *outbound.Gate, hosts Hosts) *http.Client {
	return &http.Client{Transport: stubbedHosts{gate: gate, hosts: hosts}}
}
