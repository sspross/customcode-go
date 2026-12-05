package servercli

import (
	"errors"
	"io"
	"log/slog"
	"net"

	"github.com/sspross/customcode-go/internal/setting"
	"github.com/sspross/customcode-go/internal/tlsfiles"
)

var (
	tlsCertificateSetting = setting.Setting{
		Flag:   "tls-cert",
		EnvVar: "CUSTOMCODE_TLS_CERT",
		Help: "certificate file (PEM, the full chain) to serve https from; reloaded when it changes; " +
			"unset means plain http",
	}
	tlsKeySetting = setting.Setting{
		Flag:   "tls-key",
		EnvVar: "CUSTOMCODE_TLS_KEY",
		Help:   "key file (PEM) belonging to the certificate file",
	}
)

var errLoneTLSFile = errors.New("--" + tlsCertificateSetting.Flag + " and --" + tlsKeySetting.Flag +
	" are given together or not at all")

type tlsSettings struct {
	certificateFile string
	keyFile         string
}

type listenerWrap func(net.Listener) net.Listener

func tlsSettingsOf(flags *setting.Flags) tlsSettings {
	return tlsSettings{
		certificateFile: flags.String(tlsCertificateSetting),
		keyFile:         flags.String(tlsKeySetting),
	}
}

func (s tlsSettings) complete() error {
	if (s.certificateFile == "") != (s.keyFile == "") {
		return errLoneTLSFile
	}
	return nil
}

func (s tlsSettings) listenerWrap(log io.Writer) (listenerWrap, error) {
	if s.certificateFile == "" {
		return func(plain net.Listener) net.Listener { return plain }, nil
	}
	reloader, err := tlsfiles.Open(s.certificateFile, s.keyFile, slog.New(slog.NewTextHandler(log, nil)))
	if err != nil {
		return nil, err
	}
	return reloader.Listener, nil
}
