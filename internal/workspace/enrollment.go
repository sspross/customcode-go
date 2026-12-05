package workspace

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"time"
	"unicode/utf8"

	"github.com/sspross/customcode-go/internal/api"
	"github.com/sspross/customcode-go/internal/httpserver"
	"github.com/sspross/customcode-go/internal/outpostdist"
	"github.com/sspross/customcode-go/internal/store"
)

const (
	EnrollPath                 = "/api/outpost/enroll"
	EnrollTokenLifetimeSeconds = 900
	RefusedEnrollTokenDetail   = "This enroll token is invalid, expired, or already used — " +
		"mint a fresh one (Add Machine or Re-enroll in the UI, or customcode enroll-command)."
	secretBytes            = 32
	maxTokenCharacters     = 512
	maxHostnameCharacters  = 255
	localhostName          = "localhost"
	installCommandTemplate = `sh -c 'script=$(curl -fsS "$1` + outpostdist.InstallScriptPath +
		`") && sh -c "$script" install.sh --token "$2" --url "$1"' enroll %[1]s %[2]s`
)

var errRefusedEnrollToken = refusal{status: http.StatusForbidden, detail: RefusedEnrollTokenDetail}

type execer interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
}

func newSecret() (string, error) {
	random := make([]byte, secretBytes)
	if _, err := rand.Read(random); err != nil {
		return "", fmt.Errorf("random secret: %w", err)
	}
	return base64.RawURLEncoding.EncodeToString(random), nil
}

func CredentialHash(secret string) string {
	sum := sha256.Sum256([]byte(secret))
	return hex.EncodeToString(sum[:])
}

func InstallCommand(serverURL, enrollToken string) string {
	return fmt.Sprintf(installCommandTemplate, serverURL, enrollToken)
}

func ReachesThisMachineOnly(serverURL string) bool {
	parsed, err := url.Parse(serverURL)
	if err != nil {
		return false
	}
	hostname := parsed.Hostname()
	if hostname == localhostName {
		return true
	}
	address := net.ParseIP(hostname)
	return address != nil && address.IsLoopback()
}

func mintEnrollment(ctx context.Context, target execer, serverURL string, machineID int, name string) (api.MachineEnrollmentOut, error) {
	token, err := newSecret()
	if err != nil {
		return api.MachineEnrollmentOut{}, err
	}
	_, err = target.ExecContext(ctx, "INSERT INTO enrollment_token (machine_id, token_hash, created_at) VALUES (?, ?, ?)",
		machineID, CredentialHash(token), store.Timestamp(time.Now()))
	if err != nil {
		return api.MachineEnrollmentOut{}, fmt.Errorf("insert enrollment token: %w", err)
	}
	return api.MachineEnrollmentOut{
		MachineID:       machineID,
		Name:            name,
		EnrollToken:     token,
		InstallCommand:  InstallCommand(serverURL, token),
		ThisMachineOnly: ReachesThisMachineOnly(serverURL),
	}, nil
}

func insertMachine(ctx context.Context, transaction *sql.Tx, name string) (int, error) {
	inserted, err := transaction.ExecContext(ctx, "INSERT INTO machine (name, created_at) VALUES (?, ?)", name, store.Timestamp(time.Now()))
	if err != nil {
		return 0, fmt.Errorf("insert machine: %w", err)
	}
	machineID, err := inserted.LastInsertId()
	if err != nil {
		return 0, fmt.Errorf("insert machine: %w", err)
	}
	return int(machineID), nil
}

func machineIDByName(ctx context.Context, transaction *sql.Tx, name string) (machineID int, found bool, err error) {
	err = transaction.QueryRowContext(ctx, "SELECT id FROM machine WHERE name = ?", name).Scan(&machineID)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, false, nil
	}
	if err != nil {
		return 0, false, fmt.Errorf("look up machine name: %w", err)
	}
	return machineID, true, nil
}

func EnrollmentForMachineNamed(ctx context.Context, opened *store.Store, serverURL, name string) (api.MachineEnrollmentOut, error) {
	if length := utf8.RuneCountInString(name); length < 1 || length > maxNameCharacters {
		return api.MachineEnrollmentOut{}, fmt.Errorf("machine name %q: want 1 to %d characters", name, maxNameCharacters)
	}
	var enrollment api.MachineEnrollmentOut
	err := handlers{store: opened, url: serverURL}.inTransaction(ctx, func(transaction *sql.Tx) error {
		machineID, found, err := machineIDByName(ctx, transaction, name)
		if err != nil {
			return err
		}
		if !found {
			if machineID, err = insertMachine(ctx, transaction, name); err != nil {
				return err
			}
		}
		enrollment, err = mintEnrollment(ctx, transaction, serverURL, machineID, name)
		return err
	})
	return enrollment, err
}

func (h handlers) mintEnrollToken(writer http.ResponseWriter, request *http.Request) {
	machineID, isValid := pathID(writer, request, "machine_id")
	if !isValid {
		return
	}
	var enrollment api.MachineEnrollmentOut
	err := h.inTransaction(request.Context(), func(transaction *sql.Tx) error {
		machine, err := machineByID(request.Context(), transaction, machineID)
		if err != nil {
			return err
		}
		enrollment, err = mintEnrollment(request.Context(), transaction, h.url, machine.ID, machine.Name)
		return err
	})
	if err != nil {
		writeFailure(writer, request, err)
		return
	}
	httpserver.WriteJSON(writer, http.StatusCreated, enrollment)
}

func (b *bodyFields) hostname() string {
	const name = "hostname"
	raw, sent := b.fields[name]
	if !sent {
		return ""
	}
	var hostname string
	if err := json.Unmarshal(raw, &hostname); err != nil || isNull(raw) {
		b.found(name, "string_type", "Input should be a valid string")
		return ""
	}
	if utf8.RuneCountInString(hostname) > maxHostnameCharacters {
		b.found(name, "string_too_long", fmt.Sprintf("String should have at most %d characters", maxHostnameCharacters))
	}
	return hostname
}

func (h handlers) enroll(writer http.ResponseWriter, request *http.Request) {
	body, isValid := readBody(writer, request)
	if !isValid {
		return
	}
	token := body.requiredText("token", maxTokenCharacters)
	hostname := body.hostname()
	if body.refused(writer) {
		return
	}
	credential, err := newSecret()
	if err != nil {
		httpserver.WriteInternalError(writer, request, err)
		return
	}
	enrolled := api.EnrollOut{Credential: credential, Endpoints: h.outpostEndpoints}
	err = h.inTransaction(request.Context(), func(transaction *sql.Tx) error {
		now := time.Now()
		err := transaction.QueryRowContext(request.Context(),
			`UPDATE enrollment_token SET used_at = ?
				WHERE token_hash = ? AND used_at IS NULL AND created_at >= ?
				RETURNING machine_id`,
			store.Timestamp(now), CredentialHash(token),
			store.Timestamp(now.Add(-EnrollTokenLifetimeSeconds*time.Second))).Scan(&enrolled.MachineID)
		if errors.Is(err, sql.ErrNoRows) {
			return errRefusedEnrollToken
		}
		if err != nil {
			return fmt.Errorf("claim enrollment token: %w", err)
		}
		err = transaction.QueryRowContext(request.Context(),
			"UPDATE machine SET hostname = ?, credential_hash = ?, enrolled_at = ?, endpoints_sent = ? WHERE id = ? RETURNING name",
			hostname, CredentialHash(credential), store.Timestamp(now), EndpointListMark(enrolled.Endpoints), enrolled.MachineID).Scan(&enrolled.Name)
		if err != nil {
			return fmt.Errorf("store machine credential: %w", err)
		}
		return nil
	})
	if err != nil {
		writeFailure(writer, request, err)
		return
	}
	writer.Header().Set("Cache-Control", "no-store")
	httpserver.WriteJSON(writer, http.StatusCreated, enrolled)
}
