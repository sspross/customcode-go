package main

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"flag"
	"fmt"
	"math/big"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const (
	releaseHost    = "github.com"
	assetHost      = "release-assets.githubusercontent.com"
	repositoryPath = "/sspross/customcode-go"
	validityHours  = 24
)

func main() {
	releases := flag.String("releases", "", "directory holding one v<version> directory of release files per release")
	latest := flag.String("latest", "", "tag the latest release resolves to; empty means there is no stable release")
	authorityFile := flag.String("authority", "", "file the certificate authority of this run is written to")
	listen := flag.String("listen", ":443", "address to serve on")
	flag.Parse()
	if *releases == "" || *authorityFile == "" {
		flag.Usage()
		os.Exit(2)
	}
	certificate, authority, err := certificateForBothHosts()
	if err != nil {
		fail(err)
	}
	if err := os.WriteFile(*authorityFile, authority, 0o644); err != nil {
		fail(err)
	}
	server := &http.Server{
		Addr:      *listen,
		Handler:   handler(*releases, *latest),
		TLSConfig: &tls.Config{Certificates: []tls.Certificate{certificate}},
	}
	fail(server.ListenAndServeTLS("", ""))
}

func fail(err error) {
	fmt.Fprintln(os.Stderr, "releasestub:", err)
	os.Exit(1)
}

func handler(releases, latest string) http.Handler {
	return http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		host, _, _ := strings.Cut(request.Host, ":")
		fmt.Printf("%s %s%s\n", request.Method, host, request.URL.Path)
		releasesPath := repositoryPath + "/releases"
		download, isDownload := strings.CutPrefix(request.URL.Path, releasesPath+"/download/")
		latestFile, isLatestFile := strings.CutPrefix(request.URL.Path, releasesPath+"/latest/download/")
		switch {
		case host == assetHost:
			http.ServeFile(writer, request, filepath.Join(releases, filepath.FromSlash(request.URL.Path)))
		case host != releaseHost:
			http.NotFound(writer, request)
		case request.URL.Path == releasesPath+"/latest" && latest == "":
			http.Redirect(writer, request, "https://"+releaseHost+releasesPath, http.StatusFound)
		case request.URL.Path == releasesPath+"/latest":
			http.Redirect(writer, request, "https://"+releaseHost+releasesPath+"/tag/"+latest, http.StatusFound)
		case isLatestFile && latest != "":
			http.Redirect(writer, request, "https://"+releaseHost+releasesPath+"/download/"+latest+"/"+latestFile, http.StatusFound)
		case isDownload:
			http.Redirect(writer, request, "https://"+assetHost+"/"+download, http.StatusFound)
		default:
			http.NotFound(writer, request)
		}
	})
}

func certificateForBothHosts() (tls.Certificate, []byte, error) {
	authorityKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return tls.Certificate{}, nil, err
	}
	notBefore := time.Now().Add(-time.Hour)
	notAfter := notBefore.Add(validityHours * time.Hour)
	authorityTemplate := &x509.Certificate{
		SerialNumber:          big.NewInt(1),
		Subject:               pkix.Name{CommonName: "throwaway authority of the install script test"},
		NotBefore:             notBefore,
		NotAfter:              notAfter,
		IsCA:                  true,
		BasicConstraintsValid: true,
		KeyUsage:              x509.KeyUsageCertSign,
	}
	authorityBytes, err := x509.CreateCertificate(rand.Reader, authorityTemplate, authorityTemplate, &authorityKey.PublicKey, authorityKey)
	if err != nil {
		return tls.Certificate{}, nil, err
	}
	leafKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return tls.Certificate{}, nil, err
	}
	leafTemplate := &x509.Certificate{
		SerialNumber: big.NewInt(2),
		Subject:      pkix.Name{CommonName: releaseHost},
		DNSNames:     []string{releaseHost, assetHost},
		NotBefore:    notBefore,
		NotAfter:     notAfter,
		KeyUsage:     x509.KeyUsageDigitalSignature,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
	}
	leafBytes, err := x509.CreateCertificate(rand.Reader, leafTemplate, authorityTemplate, &leafKey.PublicKey, authorityKey)
	if err != nil {
		return tls.Certificate{}, nil, err
	}
	certificate := tls.Certificate{Certificate: [][]byte{leafBytes}, PrivateKey: leafKey}
	return certificate, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: authorityBytes}), nil
}
