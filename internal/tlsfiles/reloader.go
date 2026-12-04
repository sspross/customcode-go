package tlsfiles

import (
	"crypto/tls"
	"fmt"
	"log/slog"
	"net"
	"os"
	"sync"
)

type fileState struct {
	info os.FileInfo
}

func stateOf(path string) fileState {
	info, err := os.Stat(path)
	if err != nil {
		return fileState{}
	}
	return fileState{info: info}
}

func (s fileState) differsFrom(other fileState) bool {
	if s.info == nil || other.info == nil {
		return s.info != nil || other.info != nil
	}
	return !os.SameFile(s.info, other.info) ||
		!s.info.ModTime().Equal(other.info.ModTime()) ||
		s.info.Size() != other.info.Size()
}

type pairState struct {
	certificate fileState
	key         fileState
}

func (s pairState) differsFrom(other pairState) bool {
	return s.certificate.differsFrom(other.certificate) || s.key.differsFrom(other.key)
}

type Reloader struct {
	certificateFile string
	keyFile         string
	logger          *slog.Logger

	mutex    sync.Mutex
	lastGood *tls.Certificate
	lastSeen pairState
}

func Open(certificateFile, keyFile string, logger *slog.Logger) (*Reloader, error) {
	reloader := &Reloader{certificateFile: certificateFile, keyFile: keyFile, logger: logger}
	seen := reloader.currentState()
	certificate, err := reloader.load()
	if err != nil {
		return nil, err
	}
	reloader.lastGood, reloader.lastSeen = certificate, seen
	return reloader, nil
}

func (r *Reloader) currentState() pairState {
	return pairState{certificate: stateOf(r.certificateFile), key: stateOf(r.keyFile)}
}

func (r *Reloader) load() (*tls.Certificate, error) {
	certificatePEM, err := os.ReadFile(r.certificateFile)
	if err != nil {
		return nil, fmt.Errorf("certificate file %s: %w", r.certificateFile, err)
	}
	keyPEM, err := os.ReadFile(r.keyFile)
	if err != nil {
		return nil, fmt.Errorf("key file %s: %w", r.keyFile, err)
	}
	certificate, err := tls.X509KeyPair(certificatePEM, keyPEM)
	if err != nil {
		return nil, fmt.Errorf("certificate file %s and key file %s: %w", r.certificateFile, r.keyFile, err)
	}
	return &certificate, nil
}

func (r *Reloader) GetCertificate(*tls.ClientHelloInfo) (*tls.Certificate, error) {
	r.mutex.Lock()
	defer r.mutex.Unlock()
	seen := r.currentState()
	if !seen.differsFrom(r.lastSeen) {
		return r.lastGood, nil
	}
	r.lastSeen = seen
	certificate, err := r.load()
	if err != nil {
		r.logger.Error("certificate files changed but could not be loaded, still serving the earlier certificate",
			"error", err)
		return r.lastGood, nil
	}
	r.lastGood = certificate
	r.logger.Info("certificate files reloaded",
		"certificate_file", r.certificateFile, "key_file", r.keyFile)
	return r.lastGood, nil
}

func (r *Reloader) Listener(inner net.Listener) net.Listener {
	return tls.NewListener(inner, &tls.Config{
		MinVersion:     tls.VersionTLS12,
		NextProtos:     []string{"http/1.1"},
		GetCertificate: r.GetCertificate,
	})
}
