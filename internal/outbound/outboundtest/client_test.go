package outboundtest_test

import (
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/sspross/customcode-go/internal/outbound"
	"github.com/sspross/customcode-go/internal/outbound/outboundtest"
)

const archiveURL = "https://codeload.github.com/octo/skills"

func gateOf(t *testing.T, program outbound.Program) *outbound.Gate {
	t.Helper()
	gate, err := outbound.NewGate(program)
	if err != nil {
		t.Fatal(err)
	}
	return gate
}

func answering(text string) outboundtest.Hosts {
	return outboundtest.Hosts{"codeload.github.com": http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(writer, text)
	})}
}

func TestAListedHostIsAnsweredByItsStub(t *testing.T) {
	client := outboundtest.Client(gateOf(t, outbound.Server), answering("archive"))
	response, err := client.Get(archiveURL)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = response.Body.Close() }()
	body, _ := io.ReadAll(response.Body)
	if string(body) != "archive" {
		t.Fatalf("body = %q, want the stub's answer", body)
	}
}

func TestAHostTheGateDoesNotListNeverReachesItsStub(t *testing.T) {
	client := outboundtest.Client(gateOf(t, outbound.Outpost), answering("archive"))
	response, err := client.Get(archiveURL)
	if err == nil {
		_ = response.Body.Close()
		t.Fatal("the request passed a gate that does not list its host")
	}
	if !errors.Is(err, outbound.ErrHostNotListed) {
		t.Fatalf("error = %v, want ErrHostNotListed", err)
	}
}

func TestAListedHostWithoutAStubFailsInsteadOfReachingTheNetwork(t *testing.T) {
	client := outboundtest.Client(gateOf(t, outbound.Server), nil)
	response, err := client.Get(archiveURL)
	if err == nil {
		_ = response.Body.Close()
		t.Fatal("the request was answered without a stub")
	}
	if !strings.Contains(err.Error(), "no stub stands in for codeload.github.com") {
		t.Fatalf("error = %v", err)
	}
}

func TestAPlainHTTPRequestIsRefused(t *testing.T) {
	client := outboundtest.Client(gateOf(t, outbound.Server), answering("archive"))
	response, err := client.Get(strings.Replace(archiveURL, "https://", "http://", 1))
	if err == nil {
		_ = response.Body.Close()
		t.Fatal("a plain http request passed")
	}
}
