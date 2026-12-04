package account

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"

	"github.com/sspross/customcode-go/internal/httpserver"
	"github.com/sspross/customcode-go/internal/store"
)

const (
	CSRFCookieName    = "csrftoken"
	CSRFHeaderName    = "X-CSRFToken"
	CSRFFormFieldName = "csrfmiddlewaretoken"
	csrfTokenPurpose  = "csrf:"
	csrfRefusalDetail = "CSRF check Failed"
)

var errNoServerSecret = errors.New("the database holds no server secret")

func csrfTokenOf(ctx context.Context, opened *store.Store, sessionToken string) (string, error) {
	secret, found, err := opened.Setting(ctx, store.SettingServerSecret)
	if err != nil {
		return "", fmt.Errorf("read server secret: %w", err)
	}
	if !found || secret == "" {
		return "", errNoServerSecret
	}
	mac := hmac.New(sha256.New, []byte(secret))
	_, _ = mac.Write([]byte(csrfTokenPurpose + sessionToken))
	return hex.EncodeToString(mac.Sum(nil)), nil
}

func CSRFToken(ctx context.Context, opened *store.Store, sessionToken string) (string, error) {
	return csrfTokenOf(ctx, opened, sessionToken)
}

func csrfTokenMatches(ctx context.Context, opened *store.Store, sessionToken, given string) (bool, error) {
	expected, err := csrfTokenOf(ctx, opened, sessionToken)
	if err != nil {
		return false, err
	}
	return subtle.ConstantTimeCompare([]byte(expected), []byte(given)) == 1, nil
}

func setCSRFCookie(ctx context.Context, opened *store.Store, writer http.ResponseWriter, request *http.Request, sessionToken string) error {
	token, err := csrfTokenOf(ctx, opened, sessionToken)
	if err != nil {
		return err
	}
	//nolint:gosec // the SPA reads this cookie from script; Secure follows the request scheme
	http.SetCookie(writer, &http.Cookie{
		Name:     CSRFCookieName,
		Value:    token,
		Path:     "/",
		MaxAge:   sessionCookieMaxAgeDays * secondsPerDay,
		Secure:   httpserver.RequestIsHTTPS(request),
		SameSite: http.SameSiteLaxMode,
	})
	return nil
}
