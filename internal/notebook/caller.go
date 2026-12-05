package notebook

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/http"

	"github.com/sspross/customcode-go/internal/restrequest"

	"github.com/sspross/customcode-go/internal/account"
	"github.com/sspross/customcode-go/internal/httpserver"
	"github.com/sspross/customcode-go/internal/terminaltoken"
)

const (
	globalScope                 = "global"
	terminalRowGoneDetail       = "Authentication required"
	reorderNeedsScopeDetail     = "Reorder requires an explicit scope: scope=global or a project_id"
	projectOfTerminalStatement  = "SELECT session.project_id FROM terminal JOIN session ON session.id = terminal.session_id WHERE terminal.id = ?"
	projectExistsStatement      = "SELECT EXISTS (SELECT 1 FROM project WHERE id = ?)"
	reachOfATerminalRestriction = " AND (project_id IS NULL OR project_id = ?)"
)

type caller struct {
	isTerminal        bool
	terminalProjectID int
}

type servedForCaller func(writer http.ResponseWriter, request *http.Request, asking caller)

func (h handlers) forCaller(serve servedForCaller) http.Handler {
	forBrowser := account.RequireSession(h.store, http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		serve(writer, request, caller{})
	}))
	return http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		token := request.Header.Get(terminaltoken.Header)
		terminalID, resolved := h.tokens.Resolve(token)
		if token == "" || !resolved {
			forBrowser.ServeHTTP(writer, request)
			return
		}
		var projectID int
		err := h.store.DB().QueryRowContext(request.Context(), projectOfTerminalStatement, terminalID).Scan(&projectID)
		if errors.Is(err, sql.ErrNoRows) {
			httpserver.WriteDetail(writer, http.StatusUnauthorized, terminalRowGoneDetail)
			return
		}
		if err != nil {
			httpserver.WriteInternalError(writer, request, fmt.Errorf("read the terminal's project: %w", err))
			return
		}
		serve(writer, request, caller{isTerminal: true, terminalProjectID: projectID})
	})
}

func (c caller) reach() (restriction string, arguments []any) {
	if !c.isTerminal {
		return "", nil
	}
	return reachOfATerminalRestriction, []any{c.terminalProjectID}
}

func (c caller) targetProjectID(
	ctx context.Context, source queryer, scopeName *string, projectID *int, unspecifiedMeansGlobal bool,
) (*int, error) {
	isGlobal := scopeName != nil && *scopeName == globalScope
	switch {
	case isGlobal:
		return nil, nil
	case c.isTerminal:
		return &c.terminalProjectID, nil
	case projectID != nil:
		var exists bool
		if err := source.QueryRowContext(ctx, projectExistsStatement, *projectID).Scan(&exists); err != nil {
			return nil, fmt.Errorf("look up project: %w", err)
		}
		if !exists {
			return nil, restrequest.ErrNotFound
		}
		return projectID, nil
	case unspecifiedMeansGlobal:
		return nil, nil
	}
	return nil, restrequest.Refusal{Status: http.StatusBadRequest, Detail: reorderNeedsScopeDetail}
}
