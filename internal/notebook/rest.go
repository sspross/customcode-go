package notebook

import (
	"context"
	"database/sql"
	"fmt"
	"net/http"
	"slices"
	"time"

	"github.com/sspross/customcode-go/internal/restrequest"

	"github.com/sspross/customcode-go/internal/api"
	"github.com/sspross/customcode-go/internal/httpserver"
	"github.com/sspross/customcode-go/internal/store"
	"github.com/sspross/customcode-go/internal/terminaltoken"
)

const (
	itemIDParameter      = "item_id"
	projectIDParameter   = "project_id"
	scopeParameter       = "scope"
	duplicateTodosDetail = "Duplicate todo ids in reorder request"
	staleTodosDetail     = "The submitted ids do not match this scope's current todos; refetch and retry"
)

type handlers struct {
	store   *store.Store
	tokens  *terminaltoken.Index
	changes *changes
}

func (h handlers) list(writer http.ResponseWriter, request *http.Request, asking caller) {
	projectID, isValid := restrequest.QueryID(writer, request, projectIDParameter)
	if !isValid {
		return
	}
	var targetProjectID *int
	switch {
	case request.URL.Query().Get(scopeParameter) == globalScope:
	case asking.isTerminal:
		targetProjectID = &asking.terminalProjectID
	default:
		targetProjectID = projectID
	}
	items, err := itemsOfScope(request.Context(), h.store.DB(), targetProjectID)
	if err != nil {
		httpserver.WriteInternalError(writer, request, err)
		return
	}
	httpserver.WriteJSON(writer, http.StatusOK, items)
}

func (h handlers) create(writer http.ResponseWriter, request *http.Request, asking caller) {
	body, isValid := readBody(writer, request)
	if !isValid {
		return
	}
	itemType := body.itemType()
	title := body.BoundedText("title", true, 1, maxTitleCharacters)
	text := body.BoundedText("body", false, 0, maxBodyCharacters)
	projectID, scope := body.projectID(), body.scope()
	if body.Refused(writer) {
		return
	}
	var created storedItem
	err := h.store.InTransaction(request.Context(), func(transaction *sql.Tx) error {
		ctx := request.Context()
		targetProjectID, err := asking.targetProjectID(ctx, transaction, scope, projectID, true)
		if err != nil {
			return err
		}
		itemID, err := insertItem(ctx, transaction, itemType, title, text, targetProjectID)
		if err != nil {
			return err
		}
		created, err = itemWithin(ctx, transaction, caller{}, itemID)
		return err
	})
	if err != nil {
		restrequest.WriteFailure(writer, request, err)
		return
	}
	h.changes.publish(created.ProjectID)
	httpserver.WriteJSON(writer, http.StatusCreated, created.NotebookItemOut)
}

func (h handlers) reorder(writer http.ResponseWriter, request *http.Request, asking caller) {
	body, isValid := readBody(writer, request)
	if !isValid {
		return
	}
	todoIDs := body.todoIDs()
	projectID, scope := body.projectID(), body.scope()
	if body.Refused(writer) {
		return
	}
	var reordered []api.NotebookItemOut
	var targetProjectID *int
	err := h.store.InTransaction(request.Context(), func(transaction *sql.Tx) error {
		ctx := request.Context()
		var err error
		targetProjectID, err = asking.targetProjectID(ctx, transaction, scope, projectID, false)
		if err != nil {
			return err
		}
		submitted := slices.Sorted(slices.Values(todoIDs))
		if len(slices.Compact(slices.Clone(submitted))) != len(submitted) {
			return restrequest.Refusal{Status: http.StatusBadRequest, Detail: duplicateTodosDetail}
		}
		current, err := todosOfScope(ctx, transaction, targetProjectID)
		if err != nil {
			return err
		}
		currentIDs := make([]int, 0, len(current))
		for _, todo := range current {
			currentIDs = append(currentIDs, todo.ID)
		}
		slices.Sort(currentIDs)
		if !slices.Equal(currentIDs, submitted) {
			return restrequest.Refusal{Status: http.StatusConflict, Detail: staleTodosDetail}
		}
		if err := placeTodos(ctx, transaction, todoIDs); err != nil {
			return err
		}
		reordered, err = todosOfScope(ctx, transaction, targetProjectID)
		return err
	})
	if err != nil {
		restrequest.WriteFailure(writer, request, err)
		return
	}
	h.changes.publish(targetProjectID)
	httpserver.WriteJSON(writer, http.StatusOK, reordered)
}

func (h handlers) update(writer http.ResponseWriter, request *http.Request, asking caller) {
	itemID, isValid := restrequest.PathID(writer, request, itemIDParameter)
	if !isValid {
		return
	}
	body, isValid := readBody(writer, request)
	if !isValid {
		return
	}
	itemType := body.itemType()
	title := body.BoundedText("title", true, 1, maxTitleCharacters)
	text := body.BoundedText("body", false, 0, maxBodyCharacters)
	if body.Refused(writer) {
		return
	}
	h.changeItem(writer, request, asking, itemID, func(ctx context.Context, transaction *sql.Tx, item storedItem) error {
		return replaceItem(ctx, transaction, item, itemType, title, text)
	})
}

func (h handlers) toggleDone(writer http.ResponseWriter, request *http.Request, asking caller) {
	itemID, isValid := restrequest.PathID(writer, request, itemIDParameter)
	if !isValid {
		return
	}
	h.changeItem(writer, request, asking, itemID, func(ctx context.Context, transaction *sql.Tx, item storedItem) error {
		if _, err := transaction.ExecContext(ctx, "UPDATE notebook_item SET done = ?, updated_at = ? WHERE id = ?",
			!item.Done, store.Timestamp(time.Now()), item.ID); err != nil {
			return fmt.Errorf("toggle notebook item: %w", err)
		}
		return nil
	})
}

func (h handlers) changeItem(
	writer http.ResponseWriter, request *http.Request, asking caller, itemID int,
	change func(ctx context.Context, transaction *sql.Tx, item storedItem) error,
) {
	var changed storedItem
	err := h.store.InTransaction(request.Context(), func(transaction *sql.Tx) error {
		ctx := request.Context()
		item, err := itemWithin(ctx, transaction, asking, itemID)
		if err != nil {
			return err
		}
		if err := change(ctx, transaction, item); err != nil {
			return err
		}
		changed, err = itemWithin(ctx, transaction, asking, itemID)
		return err
	})
	if err != nil {
		restrequest.WriteFailure(writer, request, err)
		return
	}
	h.changes.publish(changed.ProjectID)
	httpserver.WriteJSON(writer, http.StatusOK, changed.NotebookItemOut)
}

func (h handlers) remove(writer http.ResponseWriter, request *http.Request, asking caller) {
	itemID, isValid := restrequest.PathID(writer, request, itemIDParameter)
	if !isValid {
		return
	}
	var removed storedItem
	err := h.store.InTransaction(request.Context(), func(transaction *sql.Tx) error {
		ctx := request.Context()
		item, err := itemWithin(ctx, transaction, asking, itemID)
		if err != nil {
			return err
		}
		removed = item
		if _, err := transaction.ExecContext(ctx, "DELETE FROM notebook_item WHERE id = ?", item.ID); err != nil {
			return fmt.Errorf("delete notebook item: %w", err)
		}
		return nil
	})
	if err != nil {
		restrequest.WriteFailure(writer, request, err)
		return
	}
	h.changes.publish(removed.ProjectID)
	writer.WriteHeader(http.StatusNoContent)
}
