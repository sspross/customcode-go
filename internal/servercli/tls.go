package servercli

import (
	"errors"
	"flag"
	"io"
	"log/slog"
	"net"
	"os"

	"github.com/sspross/customcode-go/internal/tlsfiles"
)

const (
	tlsCertificateFlagName            = "tls-cert"
	tlsCertificateEnvironmentVariable = "CUSTOMCODE_TLS_CERT"
	tlsKeyFlagName                    = "tls-key"
	tlsKeyEnvironmentVariable         = "CUSTOMCODE_TLS_KEY"
)

var errLoneTLSFile = errors.New("--" + tlsCertificateFlagName + " and --" + tlsKeyFlagName +
	" are given together or not at all")

type tlsSettings struct {
	certificateFile *string
	keyFile         *string
}

type listenerWrap func(net.Listener) net.Listener

func addTLSFlags(flags *flag.FlagSet) tlsSettings {
	return tlsSettings{
		certificateFile: flags.String(tlsCertificateFlagName, os.Getenv(tlsCertificateEnvironmentVariable),
			"certificate file (PEM, the full chain) to serve https from; reloaded when it changes; "+
				"unset means plain http ("+tlsCertificateEnvironmentVariable+")"),
		keyFile: flags.String(tlsKeyFlagName, os.Getenv(tlsKeyEnvironmentVariable),
			"key file (PEM) belonging to the certificate file ("+tlsKeyEnvironmentVariable+")"),
	}
}

func (s tlsSettings) complete() error {
	if (*s.certificateFile == "") != (*s.keyFile == "") {
		return errLoneTLSFile
	}
	return nil
}

func (s tlsSettings) listenerWrap(log io.Writer) (listenerWrap, error) {
	if *s.certificateFile == "" {
		return func(plain net.Listener) net.Listener { return plain }, nil
	}
	reloader, err := tlsfiles.Open(*s.certificateFile, *s.keyFile, slog.New(slog.NewTextHandler(log, nil)))
	if err != nil {
		return nil, err
	}
	return reloader.Listener, nil
}
