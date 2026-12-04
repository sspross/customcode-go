package filedrop

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"os"
	"strconv"

	"github.com/sspross/customcode-go/internal/api"
	"github.com/sspross/customcode-go/internal/droplimit"
	"github.com/sspross/customcode-go/internal/httpserver"
	"github.com/sspross/customcode-go/internal/safename"
	"github.com/sspross/customcode-go/internal/wire"
	"github.com/sspross/customcode-go/internal/workspace"
)

const (
	bytesPerMB               = 1024 * 1024
	maxFileBytes             = droplimit.MaxSizeMB * bytesPerMB
	multipartEnvelopeBytes   = 64 * 1024
	fileFieldName            = "file"
	unnamedUpload            = "file"
	dropIDBytes              = 16
	uniqueNameBytes          = 3
	spoolDirectoryPermission = 0o700
	spoolFilePattern         = "drop-*"
	notFoundDetail           = "Not Found"
	noFileDetail             = "The upload carries no file."
)

var (
	errFileTooLarge    = errors.New("the file is over the drop limit")
	errNoDataDirectory = errors.New("file drops need the data directory to spool into")
)

type target struct {
	terminalID  int
	machineID   int
	hasMachine  bool
	machineName string
}

func (d drops) accept(writer http.ResponseWriter, request *http.Request) {
	terminalID, err := strconv.Atoi(request.PathValue(terminalIDSegment))
	if err != nil {
		httpserver.WriteDetail(writer, http.StatusNotFound, notFoundDetail)
		return
	}
	found, err := d.targetOf(request.Context(), terminalID)
	if errors.Is(err, sql.ErrNoRows) {
		httpserver.WriteDetail(writer, http.StatusNotFound, notFoundDetail)
		return
	}
	if err != nil {
		httpserver.WriteInternalError(writer, request, err)
		return
	}
	if !found.hasMachine {
		httpserver.WriteDetail(writer, http.StatusConflict, workspace.NoMachineDetail)
		return
	}
	connection, connected := d.hub.Connection(found.machineID)
	if !connected {
		httpserver.WriteDetail(writer, http.StatusConflict, notConnectedDetail(found.machineName))
		return
	}
	request.Body = http.MaxBytesReader(writer, request.Body, maxFileBytes+multipartEnvelopeBytes)
	file, err := fileOf(request)
	if err != nil {
		httpserver.WriteDetail(writer, http.StatusUnprocessableEntity, noFileDetail)
		return
	}
	originalName := file.FileName()
	if originalName == "" {
		originalName = unnamedUpload
	}
	spoolPath, err := d.spool(file)
	var bodyTooLarge *http.MaxBytesError
	if errors.Is(err, errFileTooLarge) || errors.As(err, &bodyTooLarge) {
		httpserver.WriteDetail(writer, http.StatusRequestEntityTooLarge,
			fmt.Sprintf("'%s' is larger than the %d MB per-file drop limit.", originalName, droplimit.MaxSizeMB))
		return
	}
	if err != nil {
		httpserver.WriteInternalError(writer, request, err)
		return
	}
	dropID, err := randomHex(dropIDBytes)
	if err != nil {
		_ = os.Remove(spoolPath)
		httpserver.WriteInternalError(writer, request, err)
		return
	}
	unique, err := randomHex(uniqueNameBytes)
	if err != nil {
		_ = os.Remove(spoolPath)
		httpserver.WriteInternalError(writer, request, err)
		return
	}
	d.ledger.begin(dropID, found.machineID, found.terminalID, spoolPath)
	announced := wire.Drop{
		DropID:     dropID,
		TerminalID: uint32(found.terminalID), //nolint:gosec // a Terminal id is a positive row id
		URL:        FetchPathPrefix + dropID,
		Dir:        d.remoteDirectory,
		Name:       safename.Stamped(originalName, now(), unique),
	}
	if err := connection.Send(announced); err != nil {
		d.ledger.forget(dropID)
		httpserver.WriteDetail(writer, http.StatusConflict, notConnectedDetail(found.machineName))
		return
	}
	httpserver.WriteJSON(writer, http.StatusAccepted, api.FileDropOut{DropID: dropID})
}

func notConnectedDetail(machineName string) string {
	return fmt.Sprintf("Machine '%s' is not connected — its Outpost must be dialed in before files can be dropped there.", machineName)
}

func (d drops) targetOf(ctx context.Context, terminalID int) (target, error) {
	var machineID sql.NullInt64
	var machineName sql.NullString
	err := d.store.DB().QueryRowContext(ctx,
		`SELECT project.machine_id, machine.name FROM terminal
		 JOIN session ON session.id = terminal.session_id
		 JOIN project ON project.id = session.project_id
		 LEFT JOIN machine ON machine.id = project.machine_id
		 WHERE terminal.id = ?`, terminalID).Scan(&machineID, &machineName)
	if err != nil {
		return target{}, fmt.Errorf("read the Machine of terminal %d: %w", terminalID, err)
	}
	return target{
		terminalID: terminalID, machineID: int(machineID.Int64), hasMachine: machineID.Valid, machineName: machineName.String,
	}, nil
}

func fileOf(request *http.Request) (*multipart.Part, error) {
	parts, err := request.MultipartReader()
	if err != nil {
		return nil, fmt.Errorf("read the upload: %w", err)
	}
	for {
		part, err := parts.NextPart()
		if err != nil {
			return nil, fmt.Errorf("find the file of the upload: %w", err)
		}
		if part.FormName() == fileFieldName {
			return part, nil
		}
	}
}

func (d drops) spool(file io.Reader) (spoolPath string, err error) {
	if d.spoolDirectory == "" {
		return "", errNoDataDirectory
	}
	if err := os.MkdirAll(d.spoolDirectory, spoolDirectoryPermission); err != nil {
		return "", fmt.Errorf("create the drop spool: %w", err)
	}
	spooled, err := os.CreateTemp(d.spoolDirectory, spoolFilePattern)
	if err != nil {
		return "", fmt.Errorf("spool the dropped file: %w", err)
	}
	written, err := io.Copy(spooled, io.LimitReader(file, maxFileBytes+1))
	if closeErr := spooled.Close(); err == nil {
		err = closeErr
	}
	if err == nil && written > maxFileBytes {
		err = errFileTooLarge
	}
	if err != nil {
		_ = os.Remove(spooled.Name())
		return "", fmt.Errorf("spool the dropped file: %w", err)
	}
	return spooled.Name(), nil
}

func randomHex(byteCount int) (string, error) {
	random := make([]byte, byteCount)
	if _, err := rand.Read(random); err != nil {
		return "", fmt.Errorf("generate a drop id: %w", err)
	}
	return hex.EncodeToString(random), nil
}
