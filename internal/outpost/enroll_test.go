package outpost_test

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/sspross/customcode-go/internal/outbound"
	"github.com/sspross/customcode-go/internal/outpost"
)

type enrollRequest struct {
	method      string
	path        string
	contentType string
	body        map[string]any
}

func startEnrollServer(t *testing.T, status int, answer string) (*httptest.Server, *[]enrollRequest) {
	t.Helper()
	var requests []enrollRequest
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		raw, _ := io.ReadAll(request.Body)
		var body map[string]any
		_ = json.Unmarshal(raw, &body)
		requests = append(requests, enrollRequest{request.Method, request.URL.Path, request.Header.Get("Content-Type"), body})
		writer.Header().Set("Content-Type", "application/json")
		writer.WriteHeader(status)
		_, _ = io.WriteString(writer, answer)
	}))
	t.Cleanup(server.Close)
	return server, &requests
}

func TestEnrollExchangesTheTokenForTheCredentialAndTheEndpoints(t *testing.T) {
	server, requests := startEnrollServer(t, http.StatusCreated,
		`{"machine_id":4,"name":"vm","credential":"secret-credential","endpoints":["https://customcode.example.com"]}`)

	enrollment, err := outpost.Enroll(context.Background(), server.URL, "enroll-token", "vm.example")
	if err != nil {
		t.Fatal(err)
	}
	want := outpost.Enrollment{
		MachineName: "vm",
		Config:      outpost.Config{Endpoints: []string{"https://customcode.example.com"}, Credential: "secret-credential"},
	}
	if !reflect.DeepEqual(enrollment, want) {
		t.Errorf("got %+v, want %+v", enrollment, want)
	}
	wantRequests := []enrollRequest{{
		method: "POST", path: "/api/outpost/enroll", contentType: "application/json",
		body: map[string]any{"token": "enroll-token", "hostname": "vm.example"},
	}}
	if !reflect.DeepEqual(*requests, wantRequests) {
		t.Errorf("requests %+v, want %+v", *requests, wantRequests)
	}
}

func TestEnrollReportsTheServersReasonForARefusedToken(t *testing.T) {
	server, _ := startEnrollServer(t, http.StatusForbidden, `{"detail":"This enroll token is used up."}`)

	_, err := outpost.Enroll(context.Background(), server.URL, "enroll-token", "vm.example")
	if !errors.Is(err, outpost.ErrEnrollRefused) || !strings.Contains(err.Error(), "This enroll token is used up.") {
		t.Fatalf("got %v, want ErrEnrollRefused with the server's detail", err)
	}
}

func TestEnrollRefusesAnAnswerWithoutACredentialOrEndpoints(t *testing.T) {
	for _, answer := range []string{
		`{"machine_id":4,"name":"vm","credential":"","endpoints":["https://customcode.example.com"]}`,
		`{"machine_id":4,"name":"vm","credential":"secret-credential","endpoints":[]}`,
		`not json`,
	} {
		server, _ := startEnrollServer(t, http.StatusCreated, answer)
		if _, err := outpost.Enroll(context.Background(), server.URL, "enroll-token", "vm.example"); err == nil {
			t.Errorf("answer %s was accepted", answer)
		}
	}
}

func TestEnrollDoesNotFollowARedirectToAnotherHost(t *testing.T) {
	elsewhere, elsewhereRequests := startEnrollServer(t, http.StatusCreated,
		`{"machine_id":4,"name":"vm","credential":"secret-credential","endpoints":["https://customcode.example.com"]}`)
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		http.Redirect(writer, request, elsewhere.URL+request.URL.Path, http.StatusTemporaryRedirect)
	}))
	defer server.Close()

	_, err := outpost.Enroll(context.Background(), server.URL, "enroll-token", "vm.example")
	if !errors.Is(err, outbound.ErrHostNotListed) {
		t.Fatalf("got %v, want ErrHostNotListed", err)
	}
	if len(*elsewhereRequests) != 0 {
		t.Errorf("the token reached another host: %+v", *elsewhereRequests)
	}
}

func TestWriteConfigWritesAPrivateFileThatLoadConfigAccepts(t *testing.T) {
	path := filepath.Join(t.TempDir(), "outpost", "config.json")
	config := outpost.Config{Endpoints: []string{"https://customcode.example.com", "http://server.example:8000"}, Credential: "secret-credential"}

	if err := outpost.WriteConfig(path, config); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Errorf("mode %04o, want 0600", info.Mode().Perm())
	}
	loaded, err := outpost.LoadConfig(path)
	if err != nil || !reflect.DeepEqual(loaded, config) {
		t.Errorf("loaded %+v, error %v", loaded, err)
	}
	content, _ := os.ReadFile(path)
	if want := `{"endpoints":["https://customcode.example.com","http://server.example:8000"],"credential":"secret-credential"}` + "\n"; string(content) != want {
		t.Errorf("content %q, want %q", content, want)
	}
}

func TestWriteConfigReplacesAWiderFileAndLeavesNoTemporaryFile(t *testing.T) {
	directory := t.TempDir()
	path := filepath.Join(directory, "config.json")
	if err := os.WriteFile(path, []byte(`{"endpoints":["http://server.example:8000"],"credential":"old-credential"}`), 0o644); err != nil {
		t.Fatal(err)
	}

	if err := outpost.WriteConfig(path, outpost.Config{Endpoints: []string{"https://customcode.example.com"}, Credential: "new-credential"}); err != nil {
		t.Fatal(err)
	}
	loaded, err := outpost.LoadConfig(path)
	if err != nil || loaded.Credential != "new-credential" {
		t.Errorf("loaded %+v, error %v", loaded, err)
	}
	entries, _ := os.ReadDir(directory)
	if len(entries) != 1 {
		t.Errorf("directory holds %d entries, want the config alone", len(entries))
	}
}
