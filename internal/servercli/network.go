package servercli

import (
	"context"
	"flag"
	"fmt"
	"net"
	"os"
	"strconv"

	"github.com/sspross/customcode-go/internal/httpserver"
	"github.com/sspross/customcode-go/internal/store"
)

const (
	listenFlagName            = "listen"
	listenEnvironmentVariable = "CUSTOMCODE_LISTEN"
	defaultListenAddress      = "127.0.0.1"
	portFlagName              = "port"
	portEnvironmentVariable   = "CUSTOMCODE_PORT"
	defaultPort               = 8000
	maxPort                   = 65535
	urlFlagName               = "url"
	urlEnvironmentVariable    = "CUSTOMCODE_URL"
	unsetURLHost              = "localhost"

	outpostURLFlagName            = "outpost-url"
	outpostURLEnvironmentVariable = "CUSTOMCODE_OUTPOST_URL"
)

type networkSettings struct {
	listenAddress *string
	port          *string
	url           *string
	outpostURL    *string
}

func addNetworkFlags(flags *flag.FlagSet) networkSettings {
	return networkSettings{
		listenAddress: flags.String(listenFlagName, environmentOr(listenEnvironmentVariable, defaultListenAddress),
			"address to bind; anything other than loopback opens the server to the network ("+listenEnvironmentVariable+")"),
		port: addPortFlag(flags),
		url:  addURLFlag(flags),
		outpostURL: flags.String(outpostURLFlagName, os.Getenv(outpostURLEnvironmentVariable),
			"advanced: separate URL the Outposts dial instead of the URL; unset means the URL ("+outpostURLEnvironmentVariable+")"),
	}
}

func addPortFlag(flags *flag.FlagSet) *string {
	return flags.String(portFlagName, environmentOr(portEnvironmentVariable, strconv.Itoa(defaultPort)),
		"port to bind ("+portEnvironmentVariable+")")
}

func parsePort(given string) (int, error) {
	port, err := strconv.Atoi(given)
	if err != nil || port < 0 || port > maxPort {
		return 0, fmt.Errorf("port %q: want a number from 0 to %d", given, maxPort)
	}
	return port, nil
}

func addURLFlag(flags *flag.FlagSet) *string {
	return flags.String(urlFlagName, os.Getenv(urlEnvironmentVariable),
		"URL the browser and the Outposts reach the server at; "+
			"unset means the stored one, else http://"+unsetURLHost+":<port> ("+urlEnvironmentVariable+")")
}

func environmentOr(variable, fallback string) string {
	if value := os.Getenv(variable); value != "" {
		return value
	}
	return fallback
}

func (s networkSettings) bindAddress() (string, error) {
	port, err := parsePort(*s.port)
	if err != nil {
		return "", err
	}
	return net.JoinHostPort(*s.listenAddress, strconv.Itoa(port)), nil
}

func (s networkSettings) separateOutpostURL() (string, error) {
	if *s.outpostURL == "" {
		return "", nil
	}
	canonical, err := httpserver.CanonicalURL(*s.outpostURL)
	if err != nil {
		return "", fmt.Errorf("separate Outpost endpoint: %w", err)
	}
	return canonical, nil
}

func resolveURL(ctx context.Context, opened *store.Store, given string, boundPort int) (string, error) {
	if given != "" {
		return httpserver.CanonicalURL(given)
	}
	stored, found, err := opened.Setting(ctx, store.SettingURL)
	if err != nil {
		return "", err
	}
	if found && stored != "" {
		return httpserver.CanonicalURL(stored)
	}
	return httpserver.CanonicalURL("http://" + net.JoinHostPort(unsetURLHost, strconv.Itoa(boundPort)))
}
