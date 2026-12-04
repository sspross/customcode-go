package store_test

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"testing"

	"github.com/sspross/customcode-go/internal/store"
)

const (
	writerDataDirVariable = "CUSTOMCODE_TEST_WRITER_DATA_DIR"
	writerNameVariable    = "CUSTOMCODE_TEST_WRITER_NAME"
	writesPerProcess      = 300
)

func TestMain(m *testing.M) {
	if dataDir := os.Getenv(writerDataDirVariable); dataDir != "" {
		os.Exit(writeSettingsAsASeparateProcess(dataDir, os.Getenv(writerNameVariable)))
	}
	os.Exit(m.Run())
}

func writeSettingsAsASeparateProcess(dataDir, writerName string) int {
	opened, err := store.Open(context.Background(), dataDir)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	defer func() { _ = opened.Close() }()
	for index := range writesPerProcess {
		if err := opened.SetSetting(context.Background(), writerName+"-"+strconv.Itoa(index), "written"); err != nil {
			fmt.Fprintln(os.Stderr, err)
			return 1
		}
	}
	return 0
}

func TestTwoProcessesWritingAtOnceBothSucceed(t *testing.T) {
	dataDir := t.TempDir()
	testBinary, err := os.Executable()
	if err != nil {
		t.Fatalf("os.Executable: %v", err)
	}
	writerNames := []string{"first", "second"}
	writers := make([]*exec.Cmd, 0, len(writerNames))
	for _, writerName := range writerNames {
		writer := exec.Command(testBinary)
		writer.Env = append(os.Environ(), writerDataDirVariable+"="+dataDir, writerNameVariable+"="+writerName)
		writer.Stderr = os.Stderr
		if err := writer.Start(); err != nil {
			t.Fatalf("start writer %s: %v", writerName, err)
		}
		writers = append(writers, writer)
	}
	for index, writer := range writers {
		if err := writer.Wait(); err != nil {
			t.Fatalf("writer %s: %v", writerNames[index], err)
		}
	}

	opened := openStore(t, dataDir)
	var written int
	if err := opened.DB().QueryRowContext(context.Background(),
		"SELECT count(*) FROM setting WHERE value = 'written'").Scan(&written); err != nil {
		t.Fatalf("count: %v", err)
	}
	if written != 600 {
		t.Fatalf("settings written = %d, want 600", written)
	}
}

func TestOpenUsesWriteAheadLoggingSoAReaderDoesNotBlockAWriter(t *testing.T) {
	opened := openStore(t, t.TempDir())

	var journalMode string
	if err := opened.DB().QueryRowContext(context.Background(), "PRAGMA journal_mode").Scan(&journalMode); err != nil {
		t.Fatalf("PRAGMA journal_mode: %v", err)
	}

	if journalMode != "wal" {
		t.Fatalf("journal mode = %q, want wal", journalMode)
	}
}
