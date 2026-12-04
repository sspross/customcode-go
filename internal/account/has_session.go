package account

import (
	"net/http"

	"github.com/sspross/customcode-go/internal/store"
)

func HasSession(request *http.Request, opened *store.Store) (bool, error) {
	sessionToken, err := sessionTokenOf(request, opened)
	return sessionToken != "", err
}
