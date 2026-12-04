package outpostconfig_test

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/sspross/customcode-go/internal/outpostconfig"
	"github.com/sspross/customcode-go/internal/wire"
)

const (
	firstHash  = "309373cf010653e4efbd1e694f251a74856238b9559adfa6a5637a6f5d95b32c"
	secondHash = "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"
	syncID     = "5f0c1d2e3a4b59687766554433221100"
)

type member struct {
	name     string
	content  string
	typeflag byte
	linkname string
}

func file(name, content string) member {
	return member{name: name, content: content, typeflag: tar.TypeReg}
}

func directory(name string) member {
	return member{name: name, typeflag: tar.TypeDir}
}

func payloadTar(t *testing.T, hash string, members ...member) []byte {
	t.Helper()
	return rawTar(t, append([]member{file("hash", hash)}, members...)...)
}

func rawTar(t *testing.T, members ...member) []byte {
	t.Helper()
	var packed bytes.Buffer
	compressed := gzip.NewWriter(&packed)
	archive := tar.NewWriter(compressed)
	for _, each := range members {
		header := &tar.Header{Name: each.name, Typeflag: each.typeflag, Mode: 0o644, Size: int64(len(each.content)), Linkname: each.linkname}
		if each.typeflag == tar.TypeDir {
			header.Mode = 0o755
		}
		if each.typeflag != tar.TypeReg {
			header.Size = 0
		}
		if err := archive.WriteHeader(header); err != nil {
			t.Fatal(err)
		}
		if each.typeflag == tar.TypeReg {
			if _, err := archive.Write([]byte(each.content)); err != nil {
				t.Fatal(err)
			}
		}
	}
	if err := archive.Close(); err != nil {
		t.Fatal(err)
	}
	if err := compressed.Close(); err != nil {
		t.Fatal(err)
	}
	return packed.Bytes()
}

type answer struct {
	status    int
	body      []byte
	failsWith error
}

type servedTars struct {
	lock    sync.Mutex
	answers map[string][]answer
	asked   []string
}

func newServedTars() *servedTars {
	return &servedTars{answers: map[string][]answer{}}
}

func (served *servedTars) serve(path string, answers ...answer) {
	served.lock.Lock()
	defer served.lock.Unlock()
	served.answers[path] = answers
}

func (served *servedTars) askedPaths() []string {
	served.lock.Lock()
	defer served.lock.Unlock()
	return append([]string(nil), served.asked...)
}

func (served *servedTars) fetch(_ context.Context, path string) (*http.Response, error) {
	served.lock.Lock()
	defer served.lock.Unlock()
	served.asked = append(served.asked, path)
	queue := served.answers[path]
	if len(queue) == 0 {
		return nil, errors.New("nothing is served at " + path)
	}
	next := queue[0]
	if len(queue) > 1 {
		served.answers[path] = queue[1:]
	}
	if next.failsWith != nil {
		return nil, next.failsWith
	}
	return &http.Response{StatusCode: next.status, Status: http.StatusText(next.status), Body: io.NopCloser(bytes.NewReader(next.body))}, nil
}

type machine struct {
	t       *testing.T
	home    string
	served  *servedTars
	sleeps  []time.Duration
	applier *outpostconfig.Applier
}

func newMachine(t *testing.T) *machine {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	started := &machine{t: t, home: home, served: newServedTars()}
	started.applier = outpostconfig.New(outpostconfig.Options{
		Fetch:         started.served.fetch,
		HomeDirectory: home,
		Sleep: func(_ context.Context, delay time.Duration) error {
			started.sleeps = append(started.sleeps, delay)
			return nil
		},
	})
	return started
}

func (m *machine) apply(harnessKey string, tarBytes []byte) wire.SyncResult {
	m.t.Helper()
	path := wire.ConfigTarPath(syncID)
	m.served.serve(path, answer{status: http.StatusOK, body: tarBytes})
	return m.applier.Apply(context.Background(), wire.Sync{SyncID: syncID, Harness: harnessKey, URL: path})
}

func (m *machine) mustApply(harnessKey string, tarBytes []byte) {
	m.t.Helper()
	if result := m.apply(harnessKey, tarBytes); !result.OK {
		m.t.Fatalf("the apply failed: %s", result.Error)
	}
}

func (m *machine) path(relative string) string {
	return filepath.Join(m.home, filepath.FromSlash(relative))
}

func (m *machine) write(relative, content string) {
	m.t.Helper()
	if err := os.MkdirAll(filepath.Dir(m.path(relative)), 0o755); err != nil {
		m.t.Fatal(err)
	}
	if err := os.WriteFile(m.path(relative), []byte(content), 0o600); err != nil {
		m.t.Fatal(err)
	}
}

func (m *machine) assertFile(relative, want string) {
	m.t.Helper()
	content, err := os.ReadFile(m.path(relative))
	if err != nil {
		m.t.Errorf("%s: %v", relative, err)
		return
	}
	if string(content) != want {
		m.t.Errorf("%s holds %q; want %q", relative, content, want)
	}
}

func (m *machine) assertAbsent(relative string) {
	m.t.Helper()
	if _, err := os.Lstat(m.path(relative)); !errors.Is(err, os.ErrNotExist) {
		m.t.Errorf("%s exists (lstat error %v); want it absent", relative, err)
	}
}
