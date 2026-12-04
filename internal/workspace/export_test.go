package workspace

import (
	"testing"
	"time"
)

func WaitForAnUninstallAnswer(t *testing.T, wait time.Duration) {
	t.Helper()
	before := uninstallAnswerWait
	uninstallAnswerWait = wait
	t.Cleanup(func() { uninstallAnswerWait = before })
}
