package account

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/sspross/customcode-go/internal/store"
)

const (
	SetupPathPrefix       = "/accounts/setup/"
	maxUsernameCharacters = 150
	minPasswordCharacters = 8
	onlyAccountID         = 1
	onlySetupTokenID      = 1
)

var ErrSetupLinkInvalid = errors.New("this link is no longer valid")

type RefusedInputError struct {
	Reason string
}

func (e RefusedInputError) Error() string {
	return e.Reason
}

type queryer interface {
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

func Exists(ctx context.Context, opened *store.Store) (bool, error) {
	return accountExists(ctx, opened.DB())
}

func accountExists(ctx context.Context, source queryer) (bool, error) {
	var count int
	if err := source.QueryRowContext(ctx, "SELECT count(*) FROM account").Scan(&count); err != nil {
		return false, fmt.Errorf("read account: %w", err)
	}
	return count > 0, nil
}

func IssueSetupLink(ctx context.Context, opened *store.Store, serverURL string) (string, error) {
	token, err := newSecretToken()
	if err != nil {
		return "", err
	}
	_, err = opened.DB().ExecContext(ctx,
		`INSERT INTO setup_token (id, token_hash, token, created_at) VALUES (?, ?, ?, ?)
		 ON CONFLICT (id) DO UPDATE SET token_hash = excluded.token_hash, token = excluded.token, created_at = excluded.created_at`,
		onlySetupTokenID, tokenHash(token), token, store.Timestamp(time.Now()))
	if err != nil {
		return "", fmt.Errorf("store setup token: %w", err)
	}
	return serverURL + SetupPathPrefix + token, nil
}

func UnusedSetupLink(ctx context.Context, opened *store.Store, serverURL string) (string, error) {
	var token string
	err := opened.DB().QueryRowContext(ctx, "SELECT token FROM setup_token WHERE id = ?", onlySetupTokenID).Scan(&token)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return "", fmt.Errorf("read setup token: %w", err)
	}
	if token == "" {
		return IssueSetupLink(ctx, opened, serverURL)
	}
	return serverURL + SetupPathPrefix + token, nil
}

func SetupTokenIsValid(ctx context.Context, opened *store.Store, token string) (bool, error) {
	return setupTokenIsStored(ctx, opened.DB(), token)
}

func setupTokenIsStored(ctx context.Context, source queryer, token string) (bool, error) {
	var count int
	err := source.QueryRowContext(ctx, "SELECT count(*) FROM setup_token WHERE token_hash = ?", tokenHash(token)).Scan(&count)
	if err != nil {
		return false, fmt.Errorf("read setup token: %w", err)
	}
	return count > 0, nil
}

func refusedInput(username, password string) error {
	switch {
	case username == "":
		return RefusedInputError{Reason: "Pick a username."}
	case utf8.RuneCountInString(username) > maxUsernameCharacters:
		return RefusedInputError{Reason: fmt.Sprintf("The username can be at most %d characters long.", maxUsernameCharacters)}
	case utf8.RuneCountInString(password) < minPasswordCharacters:
		return RefusedInputError{Reason: fmt.Sprintf("The password needs at least %d characters.", minPasswordCharacters)}
	}
	return nil
}

func CreateWithSetupToken(ctx context.Context, opened *store.Store, token, username, password string) (sessionToken string, err error) {
	valid, err := SetupTokenIsValid(ctx, opened, token)
	if err != nil {
		return "", err
	}
	if !valid {
		return "", ErrSetupLinkInvalid
	}
	username = strings.TrimSpace(username)
	if err := refusedInput(username, password); err != nil {
		return "", err
	}
	passwordHash, err := HashPassword(password)
	if err != nil {
		return "", err
	}
	sessionToken, err = newSecretToken()
	if err != nil {
		return "", err
	}
	transaction, err := opened.DB().BeginTx(ctx, nil)
	if err != nil {
		return "", fmt.Errorf("create account: %w", err)
	}
	defer func() { _ = transaction.Rollback() }()
	valid, err = setupTokenIsStored(ctx, transaction, token)
	if err != nil {
		return "", err
	}
	if !valid {
		return "", ErrSetupLinkInvalid
	}
	now := store.Timestamp(time.Now())
	if _, err := transaction.ExecContext(ctx, "DELETE FROM web_session"); err != nil {
		return "", fmt.Errorf("end sessions: %w", err)
	}
	if _, err := transaction.ExecContext(ctx,
		`INSERT INTO account (id, username, password_hash, created_at) VALUES (?, ?, ?, ?)
		 ON CONFLICT (id) DO UPDATE SET username = excluded.username, password_hash = excluded.password_hash`,
		onlyAccountID, username, passwordHash, now); err != nil {
		return "", fmt.Errorf("store account: %w", err)
	}
	if _, err := transaction.ExecContext(ctx, "DELETE FROM setup_token"); err != nil {
		return "", fmt.Errorf("consume setup token: %w", err)
	}
	if err := insertSession(ctx, transaction, sessionToken, now); err != nil {
		return "", err
	}
	if err := transaction.Commit(); err != nil {
		return "", fmt.Errorf("create account: %w", err)
	}
	return sessionToken, nil
}
