package account

import (
	"context"
	"crypto/subtle"
	"database/sql"
	"errors"
	"fmt"
	"html/template"
	"net/http"
	"strings"
	"time"

	"github.com/sspross/customcode-go/internal/store"
)

const (
	LoginPath             = "/accounts/login/"
	LogoutPath            = "/accounts/logout/"
	afterLoginPath        = "/"
	maxLoginFormBytes     = 16 * 1024
	refusedLoginStatement = "Please enter a correct username and password."
)

var (
	errNoAccount        = errors.New("no account exists")
	errWrongCredentials = errors.New("wrong username or password")
)

var loginPage = template.Must(template.New("login").Parse(`<!doctype html>
<html lang="en">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<meta name="robots" content="noindex">
<title>Log in · customcode</title>
</head>
<body>
<main>
<h1>customcode</h1>
{{if .NoAccount}}<p role="alert">No account exists yet. Run <code>customcode setup-link</code> on the server and open the link it prints.</p>
{{end}}{{if .Refusal}}<p role="alert">{{.Refusal}}</p>
{{end}}<form method="post" action="` + LoginPath + `" data-testid="login-form">
<input type="hidden" name="next" value="{{.Next}}">
<p><label>Username <input type="text" name="username" value="{{.Username}}" autocomplete="username" autocapitalize="none" spellcheck="false" maxlength="150" required autofocus></label></p>
<p><label>Password <input type="password" name="password" autocomplete="current-password" required></label></p>
<p><button type="submit">Log in</button></p>
</form>
</main>
</body>
</html>
`))

type loginPageData struct {
	Next      string
	Username  string
	Refusal   string
	NoAccount bool
}

type loginHandlers struct {
	store *store.Store
}

func (h loginHandlers) render(writer http.ResponseWriter, data loginPageData) {
	headers := writer.Header()
	headers.Set("Content-Type", "text/html; charset=utf-8")
	headers.Set("Cache-Control", "no-store")
	_ = loginPage.Execute(writer, data)
}

func (h loginHandlers) showForm(writer http.ResponseWriter, request *http.Request) {
	h.render(writer, loginPageData{Next: sameSitePath(request.URL.Query().Get(nextParameter))})
}

func (h loginHandlers) logIn(writer http.ResponseWriter, request *http.Request) {
	request.Body = http.MaxBytesReader(writer, request.Body, maxLoginFormBytes)
	if err := request.ParseForm(); err != nil {
		http.Error(writer, "Bad Request", http.StatusBadRequest)
		return
	}
	username := request.PostForm.Get(usernameField)
	next := sameSitePath(request.PostForm.Get(nextParameter))
	sessionToken, err := startSessionFor(request.Context(), h.store, username, request.PostForm.Get(passwordField))
	switch {
	case errors.Is(err, errNoAccount):
		h.render(writer, loginPageData{Next: next, Username: username, NoAccount: true})
		return
	case errors.Is(err, errWrongCredentials):
		h.render(writer, loginPageData{Next: next, Username: username, Refusal: refusedLoginStatement})
		return
	case err != nil:
		failed(writer, request, err)
		return
	}
	if err := setCSRFCookie(request.Context(), h.store, writer, request, sessionToken); err != nil {
		failed(writer, request, err)
		return
	}
	SetSessionCookie(writer, request, sessionToken)
	writer.Header().Set("Cache-Control", "no-store")
	//nolint:gosec // next went through sameSitePath, which leaves only a path on this server
	http.Redirect(writer, request, next, http.StatusSeeOther)
}

func (h loginHandlers) logOut(writer http.ResponseWriter, request *http.Request) {
	request.Body = http.MaxBytesReader(writer, request.Body, maxLoginFormBytes)
	if err := request.ParseForm(); err != nil {
		http.Error(writer, "Bad Request", http.StatusBadRequest)
		return
	}
	sessionToken, err := sessionTokenOf(request, h.store)
	if err != nil {
		failed(writer, request, err)
		return
	}
	if sessionToken != "" {
		matches, err := csrfTokenMatches(request.Context(), h.store, sessionToken, request.PostForm.Get(CSRFFormFieldName))
		if err != nil {
			failed(writer, request, err)
			return
		}
		if !matches {
			writeDetail(writer, http.StatusForbidden, csrfRefusalDetail)
			return
		}
		if err := endSession(request.Context(), h.store, sessionToken); err != nil {
			failed(writer, request, err)
			return
		}
	}
	deleteCookie(writer, request, SessionCookieName, true)
	deleteCookie(writer, request, CSRFCookieName, false)
	writer.Header().Set("Cache-Control", "no-store")
	http.Redirect(writer, request, LoginPath, http.StatusSeeOther)
}

func startSessionFor(ctx context.Context, opened *store.Store, username, password string) (string, error) {
	var storedUsername, passwordHash string
	err := opened.DB().QueryRowContext(ctx,
		"SELECT username, password_hash FROM account WHERE id = ?", onlyAccountID).Scan(&storedUsername, &passwordHash)
	if errors.Is(err, sql.ErrNoRows) {
		return "", errNoAccount
	}
	if err != nil {
		return "", fmt.Errorf("read account: %w", err)
	}
	passwordIsRight := PasswordMatches(passwordHash, password)
	usernameIsRight := subtle.ConstantTimeCompare([]byte(storedUsername), []byte(strings.TrimSpace(username))) == 1
	if !passwordIsRight || !usernameIsRight {
		return "", errWrongCredentials
	}
	sessionToken, err := newSecretToken()
	if err != nil {
		return "", err
	}
	transaction, err := opened.DB().BeginTx(ctx, nil)
	if err != nil {
		return "", fmt.Errorf("start session: %w", err)
	}
	defer func() { _ = transaction.Rollback() }()
	if err := insertSession(ctx, transaction, sessionToken, store.Timestamp(time.Now())); err != nil {
		return "", err
	}
	if err := transaction.Commit(); err != nil {
		return "", fmt.Errorf("start session: %w", err)
	}
	return sessionToken, nil
}
