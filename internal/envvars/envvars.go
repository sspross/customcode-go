package envvars

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/sspross/customcode-go/internal/spawnenv"
	"github.com/sspross/customcode-go/internal/store"
)

const (
	SecretValueMask    = ""
	MaxNameCharacters  = 200
	MaxValueCharacters = 100000
)

var (
	ErrNotFound       = errors.New("no such environment variable")
	ErrUnknownProject = errors.New("env reaches a Project that does not exist")
)

type ReservedNameError struct{ Name string }

func (e ReservedNameError) Error() string {
	return fmt.Sprintf("'%s' is a reserved environment variable name and cannot be set", e.Name)
}

type DuplicateNameError struct{ Name string }

func (e DuplicateNameError) Error() string {
	return fmt.Sprintf("An environment variable named '%s' already exists.", e.Name)
}

type Draft struct {
	Name   string
	Value  string
	Secret bool
}

type Variable struct {
	ID         int
	Name       string
	Secret     bool
	ProjectIDs []int
	value      string
}

func (v Variable) ReadableValue() string {
	if v.Secret {
		return SecretValueMask
	}
	return v.value
}

type Variables struct {
	store *store.Store
}

func In(opened *store.Store) Variables {
	return Variables{store: opened}
}

type queryer interface {
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

func (v Variables) inTransaction(ctx context.Context, work func(transaction *sql.Tx) error) error {
	transaction, err := v.store.DB().BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin transaction: %w", err)
	}
	if err := work(transaction); err != nil {
		_ = transaction.Rollback()
		return err
	}
	if err := transaction.Commit(); err != nil {
		return fmt.Errorf("commit transaction: %w", err)
	}
	return nil
}

func reach(ctx context.Context, source queryer) (map[int][]int, error) {
	rows, err := source.QueryContext(ctx, "SELECT env_var_id, project_id FROM env_var_project ORDER BY project_id")
	if err != nil {
		return nil, fmt.Errorf("list the projects of environment variables: %w", err)
	}
	defer func() { _ = rows.Close() }()
	projectIDs := map[int][]int{}
	for rows.Next() {
		var variableID, projectID int
		if err := rows.Scan(&variableID, &projectID); err != nil {
			return nil, fmt.Errorf("read the project of an environment variable: %w", err)
		}
		projectIDs[variableID] = append(projectIDs[variableID], projectID)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list the projects of environment variables: %w", err)
	}
	return projectIDs, nil
}

func selected(ctx context.Context, source queryer, condition string, arguments ...any) ([]Variable, error) {
	rows, err := source.QueryContext(ctx,
		"SELECT env_var.id, env_var.name, env_var.value, env_var.secret FROM env_var "+condition+
			" ORDER BY env_var.created_at, env_var.id", arguments...)
	if err != nil {
		return nil, fmt.Errorf("list environment variables: %w", err)
	}
	defer func() { _ = rows.Close() }()
	variables := []Variable{}
	for rows.Next() {
		var variable Variable
		if err := rows.Scan(&variable.ID, &variable.Name, &variable.value, &variable.Secret); err != nil {
			return nil, fmt.Errorf("read environment variable: %w", err)
		}
		variables = append(variables, variable)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list environment variables: %w", err)
	}
	return variables, nil
}

func withReach(ctx context.Context, source queryer, variables []Variable) ([]Variable, error) {
	projectIDs, err := reach(ctx, source)
	if err != nil {
		return nil, err
	}
	for index := range variables {
		variables[index].ProjectIDs = append([]int{}, projectIDs[variables[index].ID]...)
	}
	return variables, nil
}

func (v Variables) All(ctx context.Context) ([]Variable, error) {
	variables, err := selected(ctx, v.store.DB(), "")
	if err != nil {
		return nil, err
	}
	return withReach(ctx, v.store.DB(), variables)
}

func byID(ctx context.Context, source queryer, id int) (Variable, error) {
	variables, err := selected(ctx, source, "WHERE env_var.id = ?", id)
	if err != nil {
		return Variable{}, err
	}
	if len(variables) == 0 {
		return Variable{}, ErrNotFound
	}
	variables, err = withReach(ctx, source, variables)
	if err != nil {
		return Variable{}, err
	}
	return variables[0], nil
}

func refuseATakenName(ctx context.Context, source queryer, name string, ownID int) error {
	var isTaken bool
	err := source.QueryRowContext(ctx, "SELECT EXISTS (SELECT 1 FROM env_var WHERE name = ? AND id <> ?)", name, ownID).Scan(&isTaken)
	if err != nil {
		return fmt.Errorf("look up environment variable %s: %w", name, err)
	}
	if isTaken {
		return DuplicateNameError{Name: name}
	}
	return nil
}

const idOfNoVariable = 0

func (v Variables) Create(ctx context.Context, draft Draft) error {
	if spawnenv.IsReserved(draft.Name) {
		return ReservedNameError{Name: draft.Name}
	}
	return v.inTransaction(ctx, func(transaction *sql.Tx) error {
		if err := refuseATakenName(ctx, transaction, draft.Name, idOfNoVariable); err != nil {
			return err
		}
		_, err := transaction.ExecContext(ctx, "INSERT INTO env_var (name, value, secret, created_at) VALUES (?, ?, ?, ?)",
			draft.Name, draft.Value, draft.Secret, store.Timestamp(time.Now()))
		if err != nil {
			return fmt.Errorf("insert environment variable: %w", err)
		}
		return nil
	})
}

func (v Variables) Update(ctx context.Context, id int, draft Draft) (Variable, error) {
	if spawnenv.IsReserved(draft.Name) {
		return Variable{}, ReservedNameError{Name: draft.Name}
	}
	var updated Variable
	err := v.inTransaction(ctx, func(transaction *sql.Tx) error {
		stored, err := byID(ctx, transaction, id)
		if err != nil {
			return err
		}
		if err := refuseATakenName(ctx, transaction, draft.Name, id); err != nil {
			return err
		}
		value := draft.Value
		if isASecretSentBackAsItWasRead := draft.Secret && draft.Value == SecretValueMask; isASecretSentBackAsItWasRead {
			value = stored.value
		}
		if _, err := transaction.ExecContext(ctx, "UPDATE env_var SET name = ?, value = ?, secret = ? WHERE id = ?",
			draft.Name, value, draft.Secret, id); err != nil {
			return fmt.Errorf("update environment variable: %w", err)
		}
		updated, err = byID(ctx, transaction, id)
		return err
	})
	return updated, err
}

func (v Variables) Delete(ctx context.Context, id int) error {
	deleted, err := v.store.DB().ExecContext(ctx, "DELETE FROM env_var WHERE id = ?", id)
	if err != nil {
		return fmt.Errorf("delete environment variable: %w", err)
	}
	count, err := deleted.RowsAffected()
	if err != nil {
		return fmt.Errorf("delete environment variable: %w", err)
	}
	if count == 0 {
		return ErrNotFound
	}
	return nil
}

func (v Variables) SetProjects(ctx context.Context, id int, projectIDs []int) (Variable, error) {
	wanted := slices.Compact(slices.Sorted(slices.Values(projectIDs)))
	var reaching Variable
	err := v.inTransaction(ctx, func(transaction *sql.Tx) error {
		if _, err := byID(ctx, transaction, id); err != nil {
			return err
		}
		if _, err := transaction.ExecContext(ctx, "DELETE FROM env_var_project WHERE env_var_id = ?", id); err != nil {
			return fmt.Errorf("clear the projects of environment variable: %w", err)
		}
		for _, projectID := range wanted {
			var exists bool
			if err := transaction.QueryRowContext(ctx, "SELECT EXISTS (SELECT 1 FROM project WHERE id = ?)", projectID).Scan(&exists); err != nil {
				return fmt.Errorf("look up project: %w", err)
			}
			if !exists {
				return ErrUnknownProject
			}
			if _, err := transaction.ExecContext(ctx, "INSERT INTO env_var_project (env_var_id, project_id) VALUES (?, ?)", id, projectID); err != nil {
				return fmt.Errorf("give a project the environment variable: %w", err)
			}
		}
		var err error
		reaching, err = byID(ctx, transaction, id)
		return err
	})
	return reaching, err
}

func (v Variables) ofProject(ctx context.Context, projectID int) ([]Variable, error) {
	return selected(ctx, v.store.DB(),
		"JOIN env_var_project ON env_var_project.env_var_id = env_var.id WHERE env_var_project.project_id = ?", projectID)
}

func (v Variables) SpawnOverlay(ctx context.Context, projectID int) (map[string]string, error) {
	variables, err := v.ofProject(ctx, projectID)
	if err != nil {
		return nil, err
	}
	overlay := map[string]string{}
	for _, variable := range variables {
		overlay[variable.Name] = variable.value
	}
	return overlay, nil
}

func (v Variables) PreviewOverlay(ctx context.Context, projectID int) (map[string]string, error) {
	variables, err := v.ofProject(ctx, projectID)
	if err != nil {
		return nil, err
	}
	overlay := map[string]string{}
	for _, variable := range variables {
		overlay[variable.Name] = variable.ReadableValue()
	}
	return overlay, nil
}
