package account

import (
	"errors"
	"html/template"
	"log/slog"
	"net/http"

	"github.com/sspross/customcode-go/internal/store"
)

const (
	setupTokenPathValue  = "token"
	usernameField        = "username"
	passwordField        = "password"
	maxSetupFormBytes    = 16 * 1024
	afterSetupPath       = "/"
	invalidLinkStatement = "This link is no longer valid."
)

var setupPage = template.Must(template.New("setup").Parse(`<!doctype html>
<html lang="en">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<meta name="robots" content="noindex">
<title>Set up customcode</title>
</head>
<body>
<main>
<h1>customcode</h1>
{{if .LinkIsValid}}<p>Pick the username and password of the one account on this server.</p>
{{if .Refusal}}<p role="alert">{{.Refusal}}</p>
{{end}}<form method="post">
<p><label>Username <input type="text" name="username" value="{{.Username}}" autocomplete="username" autocapitalize="none" spellcheck="false" maxlength="150" required autofocus></label></p>
<p><label>Password <input type="password" name="password" autocomplete="new-password" minlength="8" required></label></p>
<p><button type="submit">Create account</button></p>
</form>
{{else}}<p>` + invalidLinkStatement + `</p>
<p>Run <code>customcode setup-link</code> on the server for a new one.</p>
{{end}}</main>
</body>
</html>
`))

type setupPageData struct {
	LinkIsValid bool
	Username    string
	Refusal     string
}

type setupHandlers struct {
	store *store.Store
}

func (h setupHandlers) render(writer http.ResponseWriter, status int, data setupPageData) {
	headers := writer.Header()
	headers.Set("Content-Type", "text/html; charset=utf-8")
	headers.Set("Cache-Control", "no-store")
	headers.Set("Referrer-Policy", "no-referrer")
	writer.WriteHeader(status)
	_ = setupPage.Execute(writer, data)
}

func (h setupHandlers) failed(writer http.ResponseWriter, request *http.Request, err error) {
	slog.ErrorContext(request.Context(), "setup link", "error", err)
	http.Error(writer, "Internal Server Error", http.StatusInternalServerError)
}

func (h setupHandlers) showForm(writer http.ResponseWriter, request *http.Request) {
	valid, err := SetupTokenIsValid(request.Context(), h.store, request.PathValue(setupTokenPathValue))
	if err != nil {
		h.failed(writer, request, err)
		return
	}
	if !valid {
		h.render(writer, http.StatusNotFound, setupPageData{})
		return
	}
	h.render(writer, http.StatusOK, setupPageData{LinkIsValid: true})
}

func (h setupHandlers) createAccount(writer http.ResponseWriter, request *http.Request) {
	request.Body = http.MaxBytesReader(writer, request.Body, maxSetupFormBytes)
	if err := request.ParseForm(); err != nil {
		http.Error(writer, "Bad Request", http.StatusBadRequest)
		return
	}
	username := request.PostForm.Get(usernameField)
	sessionToken, err := CreateWithSetupToken(request.Context(), h.store,
		request.PathValue(setupTokenPathValue), username, request.PostForm.Get(passwordField))
	var refused RefusedInputError
	switch {
	case errors.Is(err, ErrSetupLinkInvalid):
		h.render(writer, http.StatusNotFound, setupPageData{})
	case errors.As(err, &refused):
		h.render(writer, http.StatusUnprocessableEntity, setupPageData{LinkIsValid: true, Username: username, Refusal: refused.Reason})
	case err != nil:
		h.failed(writer, request, err)
	default:
		SetSessionCookie(writer, request, sessionToken)
		writer.Header().Set("Cache-Control", "no-store")
		http.Redirect(writer, request, afterSetupPath, http.StatusSeeOther)
	}
}
