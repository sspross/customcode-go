package parcel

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

	"github.com/sspross/customcode-go/internal/api"
	"github.com/sspross/customcode-go/internal/httpserver"
	"github.com/sspross/customcode-go/internal/safename"
	"github.com/sspross/customcode-go/internal/terminaltoken"
)

const (
	bytesPerMB               = 1024 * 1024
	multipartEnvelopeBytes   = 64 * 1024
	fileFieldName            = "file"
	unnamedUpload            = "file"
	parcelIDBytes            = 16
	spoolDirectoryPermission = 0o700
	spoolFilePattern         = "parcel-*"
	noFileDetail             = "The upload carries no file."
	badTokenDetail           = "This request carries no live Terminal token — a Parcel must be mailed " +
		"from a Terminal customcode spawned, with its " + terminaltoken.Header + " header."
)

var maxFileBytes int64 = MaxSizeMB * bytesPerMB

var (
	errFileTooLarge    = errors.New("the file is over the parcel limit")
	errNoDataDirectory = errors.New("parcels need the data directory to spool into")
)

func (p parcels) receive(writer http.ResponseWriter, request *http.Request) {
	terminalID, live := p.tokens.Resolve(request.Header.Get(terminaltoken.Header))
	if !live {
		httpserver.WriteDetail(writer, http.StatusForbidden, badTokenDetail)
		return
	}
	projectID, err := p.projectOf(request.Context(), terminalID)
	if errors.Is(err, sql.ErrNoRows) {
		httpserver.WriteDetail(writer, http.StatusForbidden, badTokenDetail)
		return
	}
	if err != nil {
		httpserver.WriteInternalError(writer, request, err)
		return
	}
	parcelID, err := newParcelID()
	if err != nil {
		httpserver.WriteInternalError(writer, request, err)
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
	spoolPath, sizeBytes, err := p.spool(file)
	var bodyTooLarge *http.MaxBytesError
	if errors.Is(err, errFileTooLarge) || errors.As(err, &bodyTooLarge) {
		httpserver.WriteDetail(writer, http.StatusRequestEntityTooLarge,
			fmt.Sprintf("'%s' is larger than the %d MB per-file parcel limit.", originalName, MaxSizeMB))
		return
	}
	if err != nil {
		httpserver.WriteInternalError(writer, request, err)
		return
	}
	received := entry{
		parcelID: parcelID, filename: safename.Basename(originalName), sizeBytes: sizeBytes,
		projectID: projectID, terminalID: terminalID, spoolPath: spoolPath,
	}
	p.ledger.register(received)
	httpserver.WriteJSON(writer, http.StatusCreated, api.ParcelOut{
		ParcelID: received.parcelID, Filename: received.filename, SizeBytes: int(received.sizeBytes),
	})
}

func (p parcels) projectOf(ctx context.Context, terminalID int) (projectID int, err error) {
	err = p.store.DB().QueryRowContext(ctx,
		`SELECT session.project_id FROM terminal
		 JOIN session ON session.id = terminal.session_id
		 WHERE terminal.id = ?`, terminalID).Scan(&projectID)
	if err != nil {
		return 0, fmt.Errorf("read the Project of terminal %d: %w", terminalID, err)
	}
	return projectID, nil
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

func (p parcels) spool(file io.Reader) (spoolPath string, sizeBytes int64, err error) {
	if p.spoolDirectory == "" {
		return "", 0, errNoDataDirectory
	}
	if err := os.MkdirAll(p.spoolDirectory, spoolDirectoryPermission); err != nil {
		return "", 0, fmt.Errorf("create the parcel spool: %w", err)
	}
	spooled, err := os.CreateTemp(p.spoolDirectory, spoolFilePattern)
	if err != nil {
		return "", 0, fmt.Errorf("spool the parcel: %w", err)
	}
	sizeBytes, err = io.Copy(spooled, io.LimitReader(file, maxFileBytes+1))
	if closeErr := spooled.Close(); err == nil {
		err = closeErr
	}
	if err == nil && sizeBytes > maxFileBytes {
		err = errFileTooLarge
	}
	if err != nil {
		_ = os.Remove(spooled.Name())
		return "", 0, fmt.Errorf("spool the parcel: %w", err)
	}
	return spooled.Name(), sizeBytes, nil
}

func newParcelID() (string, error) {
	random := make([]byte, parcelIDBytes)
	if _, err := rand.Read(random); err != nil {
		return "", fmt.Errorf("generate a parcel id: %w", err)
	}
	return hex.EncodeToString(random), nil
}
