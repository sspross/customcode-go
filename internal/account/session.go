package account

import (
	"context"
	"database/sql"
	"fmt"
	"net/http"

	"github.com/sspross/customcode-go/internal/httpserver"
	"github.com/sspross/customcode-go/internal/store"
)

const (
	SessionCookieName       = "sessionid"
	sessionCookieMaxAgeDays = 400
	secondsPerDay           = 24 * 60 * 60
)

func insertSession(ctx context.Context, transaction *sql.Tx, sessionToken, now string) error {
	_, err := transaction.ExecContext(ctx,
		"INSERT INTO web_session (token_hash, account_id, created_at, last_used_at) VALUES (?, ?, ?, ?)",
		tokenHash(sessionToken), onlyAccountID, now, now)
	if err != nil {
		return fmt.Errorf("start session: %w", err)
	}
	return nil
}

func SessionIsValid(ctx context.Context, opened *store.Store, sessionToken string) (bool, error) {
	var count int
	err := opened.DB().QueryRowContext(ctx,
		"SELECT count(*) FROM web_session WHERE token_hash = ?", tokenHash(sessionToken)).Scan(&count)
	if err != nil {
		return false, fmt.Errorf("read session: %w", err)
	}
	return count > 0, nil
}

func SetSessionCookie(writer http.ResponseWriter, request *http.Request, sessionToken string) {
	//nolint:gosec // Secure follows the request scheme: plain http on a private address is allowed
	http.SetCookie(writer, &http.Cookie{
		Name:     SessionCookieName,
		Value:    sessionToken,
		Path:     "/",
		MaxAge:   sessionCookieMaxAgeDays * secondsPerDay,
		HttpOnly: true,
		Secure:   httpserver.RequestIsHTTPS(request),
		SameSite: http.SameSiteLaxMode,
	})
}

func endSession(ctx context.Context, opened *store.Store, sessionToken string) error {
	if _, err := opened.DB().ExecContext(ctx, "DELETE FROM web_session WHERE token_hash = ?", tokenHash(sessionToken)); err != nil {
		return fmt.Errorf("end session: %w", err)
	}
	return nil
}

func deleteCookie(writer http.ResponseWriter, request *http.Request, name string, httpOnly bool) {
	//nolint:gosec // mirrors the attributes the cookie was set with, so the browser drops it
	http.SetCookie(writer, &http.Cookie{
		Name:     name,
		Path:     "/",
		MaxAge:   -1,
		HttpOnly: httpOnly,
		Secure:   httpserver.RequestIsHTTPS(request),
		SameSite: http.SameSiteLaxMode,
	})
}
