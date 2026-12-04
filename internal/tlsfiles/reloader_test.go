package tlsfiles_test

import (
	"bytes"
	"crypto/tls"
	"log/slog"
	"os"
	"strings"
	"testing"

	"github.com/sspross/customcode-go/internal/tlsfiles"
	"github.com/sspross/customcode-go/internal/tlsfiles/tlsfilestest"
)

type handshakes struct {
	reloader *tlsfiles.Reloader
	log      *bytes.Buffer
}

func openReloader(t *testing.T, files tlsfilestest.PairFiles) handshakes {
	t.Helper()
	log := &bytes.Buffer{}
	reloader, err := tlsfiles.Open(files.CertificateFile, files.KeyFile, slog.New(slog.NewTextHandler(log, nil)))
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	return handshakes{reloader: reloader, log: log}
}

func (h handshakes) servedSerialNumber(t *testing.T) int64 {
	t.Helper()
	certificate, err := h.reloader.GetCertificate(&tls.ClientHelloInfo{ServerName: tlsfilestest.ServedHostname})
	if err != nil {
		t.Fatalf("get certificate: %v", err)
	}
	return certificate.Leaf.SerialNumber.Int64()
}

func (h handshakes) logLines() []string {
	text := strings.TrimSpace(h.log.String())
	if text == "" {
		return nil
	}
	return strings.Split(text, "\n")
}

func TestOpenServesThePairInTheFiles(t *testing.T) {
	files := tlsfilestest.NewPairFiles(t)
	files.ReplaceBoth(t, tlsfilestest.NewPEMPair(t, 1))

	served := openReloader(t, files)

	if got := served.servedSerialNumber(t); got != 1 {
		t.Fatalf("served serial number = %d; want 1", got)
	}
}

func TestAPairReplacedByRenameIsServedOnTheNextHandshake(t *testing.T) {
	files := tlsfilestest.NewPairFiles(t)
	files.ReplaceBoth(t, tlsfilestest.NewPEMPair(t, 1))
	served := openReloader(t, files)

	files.ReplaceBoth(t, tlsfilestest.NewPEMPair(t, 2))

	if got := served.servedSerialNumber(t); got != 2 {
		t.Fatalf("served serial number = %d; want 2", got)
	}
}

func TestAMismatchedPairKeepsTheLastGoodOneAndIsLoggedOnce(t *testing.T) {
	files := tlsfilestest.NewPairFiles(t)
	files.ReplaceBoth(t, tlsfilestest.NewPEMPair(t, 1))
	served := openReloader(t, files)

	tlsfilestest.ReplaceByRename(t, files.CertificateFile, tlsfilestest.NewPEMPair(t, 2).Certificate)

	for range 3 {
		if got := served.servedSerialNumber(t); got != 1 {
			t.Fatalf("served serial number = %d; want the last good pair, 1", got)
		}
	}
	lines := served.logLines()
	if len(lines) != 1 {
		t.Fatalf("log lines = %q; want exactly one", lines)
	}
	for _, want := range []string{
		"level=ERROR",
		"certificate files changed but could not be loaded, still serving the earlier certificate",
		"private key does not match public key",
		files.CertificateFile,
		files.KeyFile,
	} {
		if !strings.Contains(lines[0], want) {
			t.Errorf("log line lacks %q: %s", want, lines[0])
		}
	}
}

func TestAHalfReplacedPairIsServedOnceItsKeyFollows(t *testing.T) {
	files := tlsfilestest.NewPairFiles(t)
	files.ReplaceBoth(t, tlsfilestest.NewPEMPair(t, 1))
	served := openReloader(t, files)
	second := tlsfilestest.NewPEMPair(t, 2)

	tlsfilestest.ReplaceByRename(t, files.CertificateFile, second.Certificate)
	if got := served.servedSerialNumber(t); got != 1 {
		t.Fatalf("served serial number = %d; want 1 while the key is the old one", got)
	}
	tlsfilestest.ReplaceByRename(t, files.KeyFile, second.Key)

	if got := served.servedSerialNumber(t); got != 2 {
		t.Fatalf("served serial number = %d; want 2", got)
	}
}

func TestABrokenCertificateFileKeepsTheLastGoodPair(t *testing.T) {
	files := tlsfilestest.NewPairFiles(t)
	files.ReplaceBoth(t, tlsfilestest.NewPEMPair(t, 1))
	served := openReloader(t, files)

	tlsfilestest.ReplaceByRename(t, files.CertificateFile, []byte("not a certificate"))

	if got := served.servedSerialNumber(t); got != 1 {
		t.Fatalf("served serial number = %d; want 1", got)
	}
	if lines := served.logLines(); len(lines) != 1 {
		t.Fatalf("log lines = %q; want exactly one", lines)
	}
}

func TestARemovedFileKeepsTheLastGoodPair(t *testing.T) {
	files := tlsfilestest.NewPairFiles(t)
	files.ReplaceBoth(t, tlsfilestest.NewPEMPair(t, 1))
	served := openReloader(t, files)

	if err := os.Remove(files.KeyFile); err != nil {
		t.Fatalf("remove: %v", err)
	}

	for range 2 {
		if got := served.servedSerialNumber(t); got != 1 {
			t.Fatalf("served serial number = %d; want 1", got)
		}
	}
	if lines := served.logLines(); len(lines) != 1 {
		t.Fatalf("log lines = %q; want exactly one", lines)
	}
}

func TestAPairReloadedAfterAFailureIsLoggedAsLoaded(t *testing.T) {
	files := tlsfilestest.NewPairFiles(t)
	files.ReplaceBoth(t, tlsfilestest.NewPEMPair(t, 1))
	served := openReloader(t, files)

	files.ReplaceBoth(t, tlsfilestest.NewPEMPair(t, 2))
	served.servedSerialNumber(t)

	lines := served.logLines()
	if len(lines) != 1 || !strings.Contains(lines[0], "level=INFO") || !strings.Contains(lines[0], "certificate files reloaded") {
		t.Fatalf("log lines = %q; want one INFO line saying the files were reloaded", lines)
	}
}

func TestOpenFailsWithTheMissingFileNamed(t *testing.T) {
	files := tlsfilestest.NewPairFiles(t)

	_, err := tlsfiles.Open(files.CertificateFile, files.KeyFile, slog.New(slog.DiscardHandler))

	if err == nil || !strings.Contains(err.Error(), "certificate file "+files.CertificateFile) {
		t.Fatalf("error = %v; want one naming the certificate file", err)
	}
}

func TestOpenFailsWithTheMissingKeyFileNamed(t *testing.T) {
	files := tlsfilestest.NewPairFiles(t)
	if err := os.WriteFile(files.CertificateFile, tlsfilestest.NewPEMPair(t, 1).Certificate, 0o600); err != nil {
		t.Fatalf("write: %v", err)
	}

	_, err := tlsfiles.Open(files.CertificateFile, files.KeyFile, slog.New(slog.DiscardHandler))

	if err == nil || !strings.Contains(err.Error(), "key file "+files.KeyFile) {
		t.Fatalf("error = %v; want one naming the key file", err)
	}
}

func TestOpenFailsOnAMismatchedPair(t *testing.T) {
	files := tlsfilestest.NewPairFiles(t)
	files.ReplaceBoth(t, tlsfilestest.NewPEMPair(t, 1))
	tlsfilestest.ReplaceByRename(t, files.KeyFile, tlsfilestest.NewPEMPair(t, 2).Key)

	_, err := tlsfiles.Open(files.CertificateFile, files.KeyFile, slog.New(slog.DiscardHandler))

	if err == nil || !strings.Contains(err.Error(), "private key does not match public key") {
		t.Fatalf("error = %v; want the mismatch named", err)
	}
}
