package notebook

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/sspross/customcode-go/internal/restrequest"

	"github.com/sspross/customcode-go/internal/api"
	"github.com/sspross/customcode-go/internal/store"
)

const (
	itemColumns = "SELECT id, type, title, body, done, project_id, created_at, updated_at, todo_position FROM notebook_item"
	listOrder   = " ORDER BY todo_position IS NULL, todo_position, created_at DESC, id DESC"
)

type queryer interface {
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

type rowScanner interface {
	Scan(destinations ...any) error
}

type storedItem struct {
	api.NotebookItemOut

	todoPosition sql.NullInt64
}

func scanItem(row rowScanner) (storedItem, error) {
	var item storedItem
	var projectID sql.NullInt64
	var createdAt, updatedAt string
	err := row.Scan(&item.ID, &item.Type, &item.Title, &item.Body, &item.Done, &projectID, &createdAt, &updatedAt, &item.todoPosition)
	if err != nil {
		return storedItem{}, err
	}
	if projectID.Valid {
		id := int(projectID.Int64)
		item.ProjectID = &id
	}
	if item.CreatedAt, err = store.ParseTimestamp(createdAt); err != nil {
		return storedItem{}, err
	}
	if item.UpdatedAt, err = store.ParseTimestamp(updatedAt); err != nil {
		return storedItem{}, err
	}
	return item, nil
}

func itemsWhere(ctx context.Context, source queryer, condition string, arguments ...any) ([]api.NotebookItemOut, error) {
	rows, err := source.QueryContext(ctx, itemColumns+" WHERE "+condition+listOrder, arguments...)
	if err != nil {
		return nil, fmt.Errorf("list notebook items: %w", err)
	}
	defer func() { _ = rows.Close() }()
	items := []api.NotebookItemOut{}
	for rows.Next() {
		item, err := scanItem(rows)
		if err != nil {
			return nil, fmt.Errorf("read notebook item: %w", err)
		}
		items = append(items, item.NotebookItemOut)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list notebook items: %w", err)
	}
	return items, nil
}

func itemsOfScope(ctx context.Context, source queryer, projectID *int) ([]api.NotebookItemOut, error) {
	return itemsWhere(ctx, source, "project_id IS ?", projectID)
}

func todosOfScope(ctx context.Context, source queryer, projectID *int) ([]api.NotebookItemOut, error) {
	return itemsWhere(ctx, source, "project_id IS ? AND type = ?", projectID, api.TypeTodo)
}

func itemWithin(ctx context.Context, source queryer, asking caller, itemID int) (storedItem, error) {
	restriction, arguments := asking.reach()
	item, err := scanItem(source.QueryRowContext(ctx, itemColumns+" WHERE id = ?"+restriction, append([]any{itemID}, arguments...)...))
	if errors.Is(err, sql.ErrNoRows) {
		return storedItem{}, restrequest.ErrNotFound
	}
	if err != nil {
		return storedItem{}, fmt.Errorf("read notebook item: %w", err)
	}
	return item, nil
}

func topTodoPosition(ctx context.Context, source queryer, projectID *int) (int64, error) {
	var lowest sql.NullInt64
	err := source.QueryRowContext(ctx,
		"SELECT MIN(todo_position) FROM notebook_item WHERE project_id IS ? AND type = ?", projectID, api.TypeTodo).Scan(&lowest)
	if err != nil {
		return 0, fmt.Errorf("read the top todo position: %w", err)
	}
	if !lowest.Valid {
		return 0, nil
	}
	return lowest.Int64 - 1, nil
}

func positionFor(ctx context.Context, source queryer, itemType api.Type, projectID *int, held sql.NullInt64) (sql.NullInt64, error) {
	if itemType != api.TypeTodo {
		return sql.NullInt64{}, nil
	}
	if held.Valid {
		return held, nil
	}
	top, err := topTodoPosition(ctx, source, projectID)
	return sql.NullInt64{Int64: top, Valid: true}, err
}

func insertItem(ctx context.Context, transaction *sql.Tx, itemType api.Type, title, body string, projectID *int) (int, error) {
	position, err := positionFor(ctx, transaction, itemType, projectID, sql.NullInt64{})
	if err != nil {
		return 0, err
	}
	now := store.Timestamp(time.Now())
	inserted, err := transaction.ExecContext(ctx,
		`INSERT INTO notebook_item (type, title, body, todo_position, project_id, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?)`, itemType, title, body, position, projectID, now, now)
	if err != nil {
		return 0, fmt.Errorf("insert notebook item: %w", err)
	}
	itemID, err := inserted.LastInsertId()
	if err != nil {
		return 0, fmt.Errorf("insert notebook item: %w", err)
	}
	return int(itemID), nil
}

func replaceItem(ctx context.Context, transaction *sql.Tx, item storedItem, itemType api.Type, title, body string) error {
	position, err := positionFor(ctx, transaction, itemType, item.ProjectID, item.todoPosition)
	if err != nil {
		return err
	}
	if _, err := transaction.ExecContext(ctx,
		"UPDATE notebook_item SET type = ?, title = ?, body = ?, todo_position = ?, updated_at = ? WHERE id = ?",
		itemType, title, body, position, store.Timestamp(time.Now()), item.ID); err != nil {
		return fmt.Errorf("update notebook item: %w", err)
	}
	return nil
}

func placeTodos(ctx context.Context, transaction *sql.Tx, todoIDs []int) error {
	for position, todoID := range todoIDs {
		if _, err := transaction.ExecContext(ctx, "UPDATE notebook_item SET todo_position = ? WHERE id = ?", position, todoID); err != nil {
			return fmt.Errorf("place todo: %w", err)
		}
	}
	return nil
}
