package outpostcli

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"syscall"

	"github.com/sspross/customcode-go/internal/harness"
	"github.com/sspross/customcode-go/internal/outpostpath"
	"github.com/sspross/customcode-go/internal/setting"
)

var usageRefreshSetting = setting.Setting{Flag: "refresh-usage", Switch: true, Internal: true}

func startDetachedClaudeUsageRefresh() error {
	executable, err := os.Executable()
	if err != nil {
		return fmt.Errorf("statusline usage refresh: %w", err)
	}
	refresh := exec.CommandContext(context.Background(), executable,
		outpostpath.ReporterSubcommand, "--"+outpostpath.ReporterHarnessFlag, harness.ClaudeCode.Key, usageRefreshSetting.Label())
	refresh.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if err := refresh.Start(); err != nil {
		return fmt.Errorf("statusline usage refresh: %w", err)
	}
	return refresh.Process.Release()
}
