package outpost

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/sspross/customcode-go/internal/outbound"
)

const (
	EnrollPath = "/api/outpost/enroll"

	enrollTimeoutSeconds   = 30
	enrollAnswerLimitBytes = 1 << 20
	configFileMode         = 0o600
	configDirectoryMode    = 0o700
	configTemporaryPattern = "config-*.tmp"
)

var ErrEnrollRefused = errors.New("the server refused the enrollment")

type Enrollment struct {
	MachineName string
	Config      Config
}

type enrollIn struct {
	Token    string `json:"token"`
	Hostname string `json:"hostname"`
}

type enrollOut struct {
	Name       string   `json:"name"`
	Credential string   `json:"credential"`
	Endpoints  []string `json:"endpoints"`
}

type refusalOut struct {
	Detail string `json:"detail"`
}

func Enroll(ctx context.Context, serverURL, token, hostname string) (Enrollment, error) {
	serverURL = strings.TrimRight(serverURL, "/")
	gate, err := outbound.NewGate(outbound.Outpost, serverURL)
	if err != nil {
		return Enrollment{}, err
	}
	payload, err := json.Marshal(enrollIn{Token: token, Hostname: hostname})
	if err != nil {
		return Enrollment{}, err
	}
	ctx, cancel := context.WithTimeout(ctx, enrollTimeoutSeconds*time.Second)
	defer cancel()
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, serverURL+EnrollPath, bytes.NewReader(payload))
	if err != nil {
		return Enrollment{}, err
	}
	request.Header.Set("Content-Type", "application/json")
	response, err := gate.HTTPClient().Do(request)
	if err != nil {
		return Enrollment{}, fmt.Errorf("enroll at %s: %w", serverURL, err)
	}
	defer func() { _ = response.Body.Close() }()
	answer, err := io.ReadAll(io.LimitReader(response.Body, enrollAnswerLimitBytes))
	if err != nil {
		return Enrollment{}, fmt.Errorf("enroll at %s: %w", serverURL, err)
	}
	if response.StatusCode != http.StatusCreated {
		var refusal refusalOut
		_ = json.Unmarshal(answer, &refusal)
		return Enrollment{}, fmt.Errorf("enroll at %s: %w (%s): %s", serverURL, ErrEnrollRefused, response.Status, refusal.Detail)
	}
	var enrolled enrollOut
	if err := json.Unmarshal(answer, &enrolled); err != nil {
		return Enrollment{}, fmt.Errorf("enroll at %s: unreadable answer: %w", serverURL, err)
	}
	if enrolled.Credential == "" {
		return Enrollment{}, fmt.Errorf("enroll at %s: %w", serverURL, ErrNoCredential)
	}
	if len(enrolled.Endpoints) == 0 {
		return Enrollment{}, fmt.Errorf("enroll at %s: %w", serverURL, ErrNoEndpoints)
	}
	return Enrollment{
		MachineName: enrolled.Name,
		Config:      Config{Endpoints: enrolled.Endpoints, Credential: enrolled.Credential},
	}, nil
}

func WriteConfig(path string, config Config) error {
	content, err := json.Marshal(config)
	if err != nil {
		return err
	}
	directory := filepath.Dir(path)
	if err := os.MkdirAll(directory, configDirectoryMode); err != nil {
		return fmt.Errorf("outpost config: %w", err)
	}
	temporary, err := os.CreateTemp(directory, configTemporaryPattern)
	if err != nil {
		return fmt.Errorf("outpost config: %w", err)
	}
	defer func() { _ = os.Remove(temporary.Name()) }()
	if err := temporary.Chmod(configFileMode); err != nil {
		_ = temporary.Close()
		return fmt.Errorf("outpost config: %w", err)
	}
	if _, err := temporary.Write(append(content, '\n')); err != nil {
		_ = temporary.Close()
		return fmt.Errorf("outpost config: %w", err)
	}
	if err := temporary.Close(); err != nil {
		return fmt.Errorf("outpost config: %w", err)
	}
	if err := os.Rename(temporary.Name(), path); err != nil {
		return fmt.Errorf("outpost config: %w", err)
	}
	return nil
}
