package httpserver

import (
	"fmt"
	"net"
	"net/http"
	"net/url"
	"slices"
	"strings"
)

const (
	originHeader         = "Origin"
	originRefusalBody    = `{"detail":"Origin check failed"}` + "\n"
	schemeHTTP           = "http"
	schemeHTTPS          = "https"
	upgradeHeader        = "Upgrade"
	websocketUpgradeName = "websocket"
)

var (
	alwaysAcceptedHostnames = []string{"localhost", "127.0.0.1"}
	defaultPorts            = map[string]string{schemeHTTP: "80", schemeHTTPS: "443"}
	safeMethods             = []string{http.MethodGet, http.MethodHead, http.MethodOptions, http.MethodTrace}
)

type originPolicy struct {
	configuredOrigin string
}

func CanonicalURL(raw string) (string, error) {
	canonical, _, err := canonicalOrigin(raw)
	return canonical, err
}

func canonicalOrigin(raw string) (canonical, hostname string, err error) {
	malformed := fmt.Errorf("URL %q: want http:// or https:// followed by a host and nothing after it", raw)
	parsed, parseErr := url.Parse(raw)
	if parseErr != nil {
		return "", "", malformed
	}
	scheme := strings.ToLower(parsed.Scheme)
	hostname = strings.ToLower(parsed.Hostname())
	hasExtras := parsed.User != nil || parsed.RawQuery != "" || parsed.ForceQuery || parsed.Fragment != "" ||
		parsed.Opaque != "" || (parsed.Path != "" && parsed.Path != "/")
	if (scheme != schemeHTTP && scheme != schemeHTTPS) || hostname == "" || hasExtras {
		return "", "", malformed
	}
	port := parsed.Port()
	if port == "" || port == defaultPorts[scheme] {
		if strings.Contains(hostname, ":") {
			return scheme + "://[" + hostname + "]", hostname, nil
		}
		return scheme + "://" + hostname, hostname, nil
	}
	return scheme + "://" + net.JoinHostPort(hostname, port), hostname, nil
}

func (p originPolicy) accepts(origin string) bool {
	canonical, hostname, err := canonicalOrigin(origin)
	if err != nil {
		return false
	}
	return slices.Contains(alwaysAcceptedHostnames, hostname) || canonical == p.configuredOrigin
}

func (p originPolicy) permits(request *http.Request) bool {
	origin := request.Header.Get(originHeader)
	if isWebSocketUpgrade(request) {
		return p.accepts(origin)
	}
	if slices.Contains(safeMethods, request.Method) || origin == "" {
		return true
	}
	return p.accepts(origin)
}

func (p originPolicy) checked(next http.Handler) http.Handler {
	return http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if !p.permits(request) {
			writer.Header().Set("Content-Type", "application/json")
			writer.WriteHeader(http.StatusForbidden)
			_, _ = writer.Write([]byte(originRefusalBody))
			return
		}
		next.ServeHTTP(writer, request)
	})
}

func isWebSocketUpgrade(request *http.Request) bool {
	for _, value := range request.Header.Values(upgradeHeader) {
		for token := range strings.SplitSeq(value, ",") {
			if strings.EqualFold(strings.TrimSpace(token), websocketUpgradeName) {
				return true
			}
		}
	}
	return false
}

func RequestIsHTTPS(request *http.Request) bool {
	return request.TLS != nil || strings.EqualFold(request.Header.Get("X-Forwarded-Proto"), schemeHTTPS)
}
