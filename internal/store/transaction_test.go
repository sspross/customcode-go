package store_test

import (
	"context"
	"database/sql"
	"errors"
	"testing"
)

func TestWorkInATransactionIsStoredWhenItReturnsNoError(t *testing.T) {
	opened := openStore(t, t.TempDir())

	err := opened.InTransaction(context.Background(), func(transaction *sql.Tx) error {
		_, err := transaction.ExecContext(context.Background(), "INSERT INTO setting (key, value) VALUES ('kept', 'yes')")
		return err
	})

	if err != nil {
		t.Fatalf("InTransaction = %v; want no error", err)
	}
	if value, found, err := opened.Setting(context.Background(), "kept"); err != nil || !found || value != "yes" {
		t.Fatalf("setting = %q, %t, %v; want it stored", value, found, err)
	}
}

func TestWorkInATransactionIsUndoneAndItsOwnErrorReturned(t *testing.T) {
	opened := openStore(t, t.TempDir())
	errRefused := errors.New("refused")

	err := opened.InTransaction(context.Background(), func(transaction *sql.Tx) error {
		if _, err := transaction.ExecContext(context.Background(), "INSERT INTO setting (key, value) VALUES ('undone', 'yes')"); err != nil {
			return err
		}
		return errRefused
	})

	if err != errRefused { //nolint:errorlint // the caller's error must come back unwrapped
		t.Fatalf("InTransaction = %v; want the work's own error", err)
	}
	if _, found, err := opened.Setting(context.Background(), "undone"); err != nil || found {
		t.Fatalf("setting found = %t, %v; want it undone", found, err)
	}
}
