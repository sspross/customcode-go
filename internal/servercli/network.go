package servercli

import (
	"context"
	"fmt"
	"net"
	"strconv"

	"github.com/sspross/customcode-go/internal/httpserver"
	"github.com/sspross/customcode-go/internal/setting"
	"github.com/sspross/customcode-go/internal/store"
)

const (
	defaultPort  = 8000
	maxPort      = 65535
	unsetURLHost = "localhost"
)

var (
	listenSetting = setting.Setting{
		Flag:    "listen",
		EnvVar:  "CUSTOMCODE_LISTEN",
		Default: "127.0.0.1",
		Help:    "address to bind; anything other than loopback opens the server to the network",
	}
	portSetting = setting.Setting{
		Flag:    "port",
		EnvVar:  "CUSTOMCODE_PORT",
		Default: strconv.Itoa(defaultPort),
		Help:    "port to bind",
	}
	urlSetting = setting.Setting{
		Flag:   "url",
		EnvVar: "CUSTOMCODE_URL",
		Help: "URL the browser and the Outposts reach the server at; " +
			"unset means the stored one, else http://" + unsetURLHost + ":<port>",
	}
	outpostURLSetting = setting.Setting{
		Flag:   "outpost-url",
		EnvVar: "CUSTOMCODE_OUTPOST_URL",
		Help:   "advanced: separate URL the Outposts dial instead of the URL; unset means the URL",
	}
)

type networkSettings struct {
	listenAddress string
	port          string
	outpostURL    string
}

func networkSettingsOf(flags *setting.Flags) networkSettings {
	return networkSettings{
		listenAddress: flags.String(listenSetting),
		port:          flags.String(portSetting),
		outpostURL:    flags.String(outpostURLSetting),
	}
}

func parsePort(given string) (int, error) {
	port, err := strconv.Atoi(given)
	if err != nil || port < 0 || port > maxPort {
		return 0, fmt.Errorf("port %q: want a number from 0 to %d", given, maxPort)
	}
	return port, nil
}

func (s networkSettings) bindAddress() (string, error) {
	port, err := parsePort(s.port)
	if err != nil {
		return "", err
	}
	return net.JoinHostPort(s.listenAddress, strconv.Itoa(port)), nil
}

func (s networkSettings) separateOutpostURL() (string, error) {
	if s.outpostURL == "" {
		return "", nil
	}
	canonical, err := httpserver.CanonicalURL(s.outpostURL)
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
