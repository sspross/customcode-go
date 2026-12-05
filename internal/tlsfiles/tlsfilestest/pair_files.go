package tlsfilestest

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"math/big"
	"os"
	"path/filepath"
	"testing"
	"time"
)

const ServedHostname = "customcode.example.com"

type PairFiles struct {
	CertificateFile string
	KeyFile         string
}

type PEMPair struct {
	Certificate []byte
	Key         []byte
}

func NewPEMPair(t *testing.T, serialNumber int64) PEMPair {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatalf("generate key: %v", err)
	}
	template := &x509.Certificate{
		SerialNumber: big.NewInt(serialNumber),
		Subject:      pkix.Name{CommonName: ServedHostname},
		DNSNames:     []string{ServedHostname},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().Add(time.Hour),
		KeyUsage:     x509.KeyUsageDigitalSignature,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
	}
	certificateDER, err := x509.CreateCertificate(rand.Reader, template, template, &key.PublicKey, key)
	if err != nil {
		t.Fatalf("create certificate: %v", err)
	}
	keyDER, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		t.Fatalf("marshal key: %v", err)
	}
	return PEMPair{
		Certificate: pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: certificateDER}),
		Key:         pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: keyDER}),
	}
}

func NewPairFiles(t *testing.T) PairFiles {
	t.Helper()
	directory := t.TempDir()
	return PairFiles{
		CertificateFile: filepath.Join(directory, "fullchain.pem"),
		KeyFile:         filepath.Join(directory, "privkey.pem"),
	}
}

func ReplaceByRename(t *testing.T, path string, content []byte) {
	t.Helper()
	fresh := path + ".new"
	if err := os.WriteFile(fresh, content, 0o600); err != nil {
		t.Fatalf("write %s: %v", fresh, err)
	}
	if err := os.Rename(fresh, path); err != nil {
		t.Fatalf("rename onto %s: %v", path, err)
	}
}

func (f PairFiles) ReplaceBoth(t *testing.T, pair PEMPair) {
	t.Helper()
	ReplaceByRename(t, f.CertificateFile, pair.Certificate)
	ReplaceByRename(t, f.KeyFile, pair.Key)
}
