package outbound

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const (
	listedHostPort               = "443"
	dialTimeoutSeconds           = 30
	keepAliveSeconds             = 30
	idleConnectionsLimit         = 16
	idleConnectionTimeoutSeconds = 90
	tlsHandshakeTimeoutSeconds   = 10
)

var ErrHostNotListed = errors.New("address is not on the outbound list")

var defaultPortOfScheme = map[string]string{
	"http":  "80",
	"ws":    "80",
	"https": "443",
	"wss":   "443",
}

type Gate struct {
	program          Program
	allowedAddresses map[string]struct{}
}

func NewGate(program Program, ownServerURLs ...string) (*Gate, error) {
	gate := &Gate{program: program, allowedAddresses: map[string]struct{}{}}
	reachesOwnServer := false
	for _, connection := range Connections {
		if connection.Program != program {
			continue
		}
		reachesOwnServer = reachesOwnServer || connection.OwnServer
		for _, host := range connection.Hosts {
			gate.allowedAddresses[canonicalAddress(host, listedHostPort)] = struct{}{}
		}
	}
	if len(ownServerURLs) > 0 && !reachesOwnServer {
		return nil, fmt.Errorf("outbound: the %s has no connection to an own server on the outbound list", program)
	}
	for _, ownServerURL := range ownServerURLs {
		address, err := addressOfURL(ownServerURL)
		if err != nil {
			return nil, err
		}
		gate.allowedAddresses[address] = struct{}{}
	}
	return gate, nil
}

func addressOfURL(rawURL string) (string, error) {
	parsed, err := url.Parse(rawURL)
	if err != nil {
		return "", fmt.Errorf("outbound: own server URL %q: %w", rawURL, err)
	}
	defaultPort, known := defaultPortOfScheme[strings.ToLower(parsed.Scheme)]
	if !known {
		return "", fmt.Errorf("outbound: own server URL %q: scheme must be http, https, ws or wss", rawURL)
	}
	if parsed.Hostname() == "" {
		return "", fmt.Errorf("outbound: own server URL %q has no host", rawURL)
	}
	port := parsed.Port()
	if port == "" {
		port = defaultPort
	}
	return canonicalAddress(parsed.Hostname(), port), nil
}

func canonicalAddress(host, port string) string {
	return net.JoinHostPort(strings.ToLower(strings.TrimSuffix(host, ".")), port)
}

func (gate *Gate) Check(address string) error {
	host, port, err := net.SplitHostPort(address)
	if err != nil {
		return fmt.Errorf("outbound: %s to %q: %w", gate.program, address, ErrHostNotListed)
	}
	if _, listed := gate.allowedAddresses[canonicalAddress(host, port)]; !listed {
		return fmt.Errorf("outbound: %s to %q: %w", gate.program, address, ErrHostNotListed)
	}
	return nil
}

func (gate *Gate) DialContext(ctx context.Context, network, address string) (net.Conn, error) {
	if network != "tcp" && network != "tcp4" && network != "tcp6" {
		return nil, fmt.Errorf("outbound: %s over %q to %q: %w", gate.program, network, address, ErrHostNotListed)
	}
	if err := gate.Check(address); err != nil {
		return nil, err
	}
	dialer := net.Dialer{Timeout: dialTimeoutSeconds * time.Second, KeepAlive: keepAliveSeconds * time.Second}
	return dialer.DialContext(ctx, network, address)
}

func (gate *Gate) HTTPClient() *http.Client {
	return &http.Client{Transport: &http.Transport{
		Proxy:               nil,
		DialContext:         gate.DialContext,
		ForceAttemptHTTP2:   true,
		MaxIdleConns:        idleConnectionsLimit,
		IdleConnTimeout:     idleConnectionTimeoutSeconds * time.Second,
		TLSHandshakeTimeout: tlsHandshakeTimeoutSeconds * time.Second,
	}}
}
