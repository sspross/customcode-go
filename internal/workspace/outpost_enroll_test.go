package workspace_test

import (
	"context"
	"errors"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/sspross/customcode-go/internal/apitest"
	"github.com/sspross/customcode-go/internal/outpost"
	"github.com/sspross/customcode-go/internal/workspace"
)

func TestTheOutpostEnrollsAtThePathTheServerMounts(t *testing.T) {
	if outpost.EnrollPath != workspace.EnrollPath {
		t.Fatalf("the Outpost posts to %q, the server mounts %q", outpost.EnrollPath, workspace.EnrollPath)
	}
}

func TestTheOutpostsEnrollExchangeIsAcceptedByTheServerOnce(t *testing.T) {
	api := loggedIn(t)
	minted := api.addMachine("server")
	listening := httptest.NewServer(api.server.Handler)
	defer listening.Close()

	enrollment, err := outpost.Enroll(context.Background(), listening.URL, minted.EnrollToken, "server.example")
	if err != nil {
		t.Fatal(err)
	}
	if enrollment.MachineName != "server" || len(enrollment.Config.Credential) != 43 {
		t.Errorf("enrollment = %+v; want the Machine server and a credential of 43 characters", enrollment)
	}
	if len(enrollment.Config.Endpoints) != 1 || enrollment.Config.Endpoints[0] != apitest.ServerURL {
		t.Errorf("endpoints = %v; want [%s]", enrollment.Config.Endpoints, apitest.ServerURL)
	}

	_, err = outpost.Enroll(context.Background(), listening.URL, minted.EnrollToken, "server.example")
	if !errors.Is(err, outpost.ErrEnrollRefused) || !strings.Contains(err.Error(), workspace.RefusedEnrollTokenDetail) {
		t.Fatalf("second exchange: %v; want the refusal with the server's detail", err)
	}
}
