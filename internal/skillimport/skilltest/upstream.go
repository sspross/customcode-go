package skilltest

import (
	"net/http"
	"sync"

	"github.com/sspross/customcode-go/internal/outbound"
	"github.com/sspross/customcode-go/internal/outbound/outboundtest"
)

const codeloadHost = "codeload.github.com"

type Request struct {
	Path      string
	UserAgent string
	Accept    string
}

type Upstream struct {
	lock     sync.Mutex
	archives map[string][]byte
	requests []Request
}

func NewUpstream() *Upstream {
	return &Upstream{archives: map[string][]byte{}}
}

func archivePath(ownerRepo, ref string) string {
	return "/" + ownerRepo + "/legacy.tar.gz/" + ref
}

func (u *Upstream) Publish(ownerRepo, ref string, archive []byte) {
	u.lock.Lock()
	defer u.lock.Unlock()
	u.archives[archivePath(ownerRepo, ref)] = archive
}

func (u *Upstream) PublishFiles(ref string, files map[string]string) {
	u.Publish(OwnerRepo, ref, Tarball(files))
}

func (u *Upstream) Requests() []Request {
	u.lock.Lock()
	defer u.lock.Unlock()
	return append([]Request{}, u.requests...)
}

func (u *Upstream) ServeHTTP(writer http.ResponseWriter, request *http.Request) {
	u.lock.Lock()
	u.requests = append(u.requests, Request{
		Path:      request.URL.Path,
		UserAgent: request.Header.Get("User-Agent"),
		Accept:    request.Header.Get("Accept"),
	})
	archive, published := u.archives[request.URL.Path]
	u.lock.Unlock()
	if !published {
		http.NotFound(writer, request)
		return
	}
	writer.Header().Set("Content-Type", "application/x-gzip")
	_, _ = writer.Write(archive)
}

func ClientReaching(codeload http.Handler) *http.Client {
	gate, err := outbound.NewGate(outbound.Server)
	if err != nil {
		panic(err)
	}
	return outboundtest.Client(gate, outboundtest.Hosts{codeloadHost: codeload})
}

func (u *Upstream) Client() *http.Client {
	return ClientReaching(u)
}

func ClientBehindAGateThatDeniesGitHub() *http.Client {
	gate, err := outbound.NewGate(outbound.Outpost)
	if err != nil {
		panic(err)
	}
	return gate.HTTPClient()
}
