package account

import (
	"encoding/json"
	"log/slog"
	"net/http"
	"net/url"
	"slices"
	"strings"

	"github.com/sspross/customcode-go/internal/store"
)

const (
	nextParameter          = "next"
	unauthorizedDetail     = "Unauthorized"
	internalErrorStatement = "Internal Server Error"
)

var methodsWithoutCSRFCheck = []string{http.MethodGet, http.MethodHead, http.MethodOptions, http.MethodTrace}

type detailBody struct {
	Detail string `json:"detail"`
}

func writeDetail(writer http.ResponseWriter, status int, detail string) {
	headers := writer.Header()
	headers.Set("Content-Type", "application/json")
	headers.Set("Cache-Control", "no-store")
	writer.WriteHeader(status)
	_ = json.NewEncoder(writer).Encode(detailBody{Detail: detail})
}

func failed(writer http.ResponseWriter, request *http.Request, err error) {
	slog.ErrorContext(request.Context(), "account", "error", err)
	http.Error(writer, internalErrorStatement, http.StatusInternalServerError)
}

func sessionTokenOf(request *http.Request, opened *store.Store) (string, error) {
	cookie, err := request.Cookie(SessionCookieName)
	if err != nil || cookie.Value == "" {
		return "", nil
	}
	valid, err := SessionIsValid(request.Context(), opened, cookie.Value)
	if err != nil || !valid {
		return "", err
	}
	return cookie.Value, nil
}

func RequireSession(opened *store.Store, next http.Handler) http.Handler {
	return http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		sessionToken, err := sessionTokenOf(request, opened)
		if err != nil {
			failed(writer, request, err)
			return
		}
		if sessionToken == "" {
			writeDetail(writer, http.StatusUnauthorized, unauthorizedDetail)
			return
		}
		if !slices.Contains(methodsWithoutCSRFCheck, request.Method) {
			matches, err := csrfTokenMatches(request.Context(), opened, sessionToken, request.Header.Get(CSRFHeaderName))
			if err != nil {
				failed(writer, request, err)
				return
			}
			if !matches {
				writeDetail(writer, http.StatusForbidden, csrfRefusalDetail)
				return
			}
		}
		next.ServeHTTP(writer, request)
	})
}

func RequireSessionForPage(opened *store.Store, next http.Handler) http.Handler {
	return http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		sessionToken, err := sessionTokenOf(request, opened)
		if err != nil {
			failed(writer, request, err)
			return
		}
		if sessionToken == "" {
			writer.Header().Set("Cache-Control", "no-store")
			//nolint:gosec // the target is the fixed login path; the request URI is only its escaped query value
			http.Redirect(writer, request, loginPathWithNext(request.URL.RequestURI()), http.StatusFound)
			return
		}
		if err := setCSRFCookie(request.Context(), opened, writer, request, sessionToken); err != nil {
			failed(writer, request, err)
			return
		}
		next.ServeHTTP(writer, request)
	})
}

func loginPathWithNext(next string) string {
	return LoginPath + "?" + nextParameter + "=" + strings.ReplaceAll(url.QueryEscape(next), "%2F", "/")
}

func sameSitePath(next string) string {
	if !strings.HasPrefix(next, "/") || strings.HasPrefix(next, "//") {
		return afterLoginPath
	}
	for _, character := range next {
		if character == '\\' || character < ' ' || character == 0x7f {
			return afterLoginPath
		}
	}
	parsed, err := url.Parse(next)
	if err != nil || parsed.Scheme != "" || parsed.Host != "" || parsed.User != nil {
		return afterLoginPath
	}
	return next
}
