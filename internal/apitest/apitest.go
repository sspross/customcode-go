package apitest

import (
	"bytes"
	"context"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sspross/customcode-go/internal/account"
	"github.com/sspross/customcode-go/internal/configstore"
	"github.com/sspross/customcode-go/internal/httpserver"
	"github.com/sspross/customcode-go/internal/openapi"
	"github.com/sspross/customcode-go/internal/outbound"
	"github.com/sspross/customcode-go/internal/outbound/outboundtest"
	"github.com/sspross/customcode-go/internal/outposthub"
	"github.com/sspross/customcode-go/internal/store"
)

const (
	ServerURL        = "https://customcode.example.com"
	Username         = "owner"
	password         = "correct horse battery staple"
	documentPath     = "api/openapi.json"
	moduleFileName   = "go.mod"
	dataDirectory    = "data"
	maxParentLookups = 16
)

type Server struct {
	Store   *store.Store
	Config  *configstore.Store
	Handler http.Handler
}

type Answer struct {
	Status int
	Header http.Header
	Body   string
}

func NewServer(t *testing.T) Server {
	t.Helper()
	return NewServerAt(t, ServerURL)
}

func NewServerAt(t *testing.T, url string) Server {
	t.Helper()
	return NewServerWithHub(t, url, nil)
}

func NewServerWithHub(t *testing.T, url string, hub *outposthub.Hub) Server {
	t.Helper()
	return newServer(t, url, hub, clientReachingNoHost(t))
}

func NewServerWithOutbound(t *testing.T, client *http.Client) Server {
	t.Helper()
	return newServer(t, ServerURL, nil, client)
}

func clientReachingNoHost(t *testing.T) *http.Client {
	t.Helper()
	gate, err := outbound.NewGate(outbound.Server)
	if err != nil {
		t.Fatalf("build the outbound gate: %v", err)
	}
	return outboundtest.Client(gate, nil)
}

func NewServerWith(t *testing.T, adjust func(dependencies *httpserver.Dependencies)) Server {
	t.Helper()
	return newAdjustedServer(t, ServerURL, nil, clientReachingNoHost(t), adjust)
}

func newServer(t *testing.T, url string, hub *outposthub.Hub, client *http.Client) Server {
	t.Helper()
	return newAdjustedServer(t, url, hub, client, func(*httpserver.Dependencies) {})
}

func newAdjustedServer(t *testing.T, url string, hub *outposthub.Hub, client *http.Client, adjust func(dependencies *httpserver.Dependencies)) Server {
	t.Helper()
	dataDirectoryPath := filepath.Join(t.TempDir(), dataDirectory)
	opened, err := store.Open(context.Background(), dataDirectoryPath)
	if err != nil {
		t.Fatalf("open the store: %v", err)
	}
	t.Cleanup(func() { _ = opened.Close() })
	config := httpserver.NewConfigStore(opened)
	dependencies := httpserver.Dependencies{
		Store: opened, URL: url, Hub: hub, Config: config, Outbound: client, DataDirectory: dataDirectoryPath,
	}
	adjust(&dependencies)
	handler, err := httpserver.NewHandler(dependencies)
	if err != nil {
		t.Fatalf("build the handler: %v", err)
	}
	return Server{Store: opened, Config: config, Handler: handler}
}

func (s Server) RestartedWith(t *testing.T, dependencies httpserver.Dependencies) Server {
	t.Helper()
	dependencies.Store, dependencies.Config = s.Store, s.Config
	if dependencies.Outbound == nil {
		dependencies.Outbound = clientReachingNoHost(t)
	}
	handler, err := httpserver.NewHandler(dependencies)
	if err != nil {
		t.Fatalf("build the handler: %v", err)
	}
	return Server{Store: s.Store, Config: s.Config, Handler: handler}
}

func (s Server) LogIn(t *testing.T) []*http.Cookie {
	t.Helper()
	link, err := account.IssueSetupLink(context.Background(), s.Store, ServerURL)
	if err != nil {
		t.Fatalf("issue a setup link: %v", err)
	}
	setupToken := link[strings.LastIndex(link, "/")+1:]
	sessionToken, err := account.CreateWithSetupToken(context.Background(), s.Store, setupToken, Username, password)
	if err != nil {
		t.Fatalf("create the account: %v", err)
	}
	csrfToken, err := account.CSRFToken(context.Background(), s.Store, sessionToken)
	if err != nil {
		t.Fatalf("derive the CSRF token: %v", err)
	}
	return []*http.Cookie{
		{Name: account.SessionCookieName, Value: sessionToken, Secure: true, HttpOnly: true, SameSite: http.SameSiteLaxMode},
		{Name: account.CSRFCookieName, Value: csrfToken, Secure: true, HttpOnly: true, SameSite: http.SameSiteLaxMode},
	}
}

func (s Server) Get(target string, cookies ...*http.Cookie) Answer {
	return s.Send(http.MethodGet, target, "", cookies...)
}

func (s Server) Send(method, target, body string, cookies ...*http.Cookie) Answer {
	request := httptest.NewRequestWithContext(context.Background(), method, target, strings.NewReader(body))
	if body != "" {
		request.Header.Set("Content-Type", "application/json")
	}
	for _, cookie := range cookies {
		request.AddCookie(cookie)
		if cookie.Name == account.CSRFCookieName {
			request.Header.Set(account.CSRFHeaderName, cookie.Value)
		}
	}
	recorder := httptest.NewRecorder()
	s.Handler.ServeHTTP(recorder, request)
	return Answer{Status: recorder.Code, Header: recorder.Header(), Body: recorder.Body.String()}
}

type Header struct {
	Name  string
	Value string
}

func (s Server) SendFile(target, fieldName, fileName string, content []byte, cookies ...*http.Cookie) Answer {
	return s.SendFileWithHeaders(target, fieldName, fileName, content, nil, cookies...)
}

func (s Server) SendFileWithHeaders(target, fieldName, fileName string, content []byte, headers []Header, cookies ...*http.Cookie) Answer {
	var body bytes.Buffer
	form := multipart.NewWriter(&body)
	part, err := form.CreateFormFile(fieldName, fileName)
	if err == nil {
		_, err = part.Write(content)
	}
	if err == nil {
		err = form.Close()
	}
	if err != nil {
		return Answer{Status: http.StatusInternalServerError, Body: err.Error()}
	}
	request := httptest.NewRequestWithContext(context.Background(), http.MethodPost, target, &body)
	request.Header.Set("Content-Type", form.FormDataContentType())
	for _, header := range headers {
		request.Header.Set(header.Name, header.Value)
	}
	for _, cookie := range cookies {
		request.AddCookie(cookie)
		if cookie.Name == account.CSRFCookieName {
			request.Header.Set(account.CSRFHeaderName, cookie.Value)
		}
	}
	recorder := httptest.NewRecorder()
	s.Handler.ServeHTTP(recorder, request)
	return Answer{Status: recorder.Code, Header: recorder.Header(), Body: recorder.Body.String()}
}

func AssertFitsDocument(t *testing.T, method, path string, answer Answer) {
	t.Helper()
	findings, err := openapi.ResponseFindings(document(t), method, path, answer.Status, []byte(answer.Body))
	if err != nil {
		t.Fatalf("%s %s answered %d %s: %v", method, path, answer.Status, answer.Body, err)
	}
	if len(findings) != 0 {
		t.Fatalf("%s %s answered %d %s, which does not fit %s:\n%s",
			method, path, answer.Status, answer.Body, documentPath, strings.Join(findings, "\n"))
	}
}

func document(t *testing.T) []byte {
	t.Helper()
	directory, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	for range maxParentLookups {
		if _, err := os.Stat(filepath.Join(directory, moduleFileName)); err == nil {
			content, err := os.ReadFile(filepath.Join(directory, filepath.FromSlash(documentPath)))
			if err != nil {
				t.Fatal(err)
			}
			return content
		}
		directory = filepath.Dir(directory)
	}
	t.Fatalf("no %s above the working directory", moduleFileName)
	return nil
}
