package outpostcli

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"syscall"

	"github.com/sspross/customcode-go/internal/outpostpath"
)

func startDetachedSender(harnessKey string, report []byte) error {
	executable, err := os.Executable()
	if err != nil {
		return fmt.Errorf("statusline sender: %w", err)
	}
	reportReader, reportWriter, err := os.Pipe()
	if err != nil {
		return fmt.Errorf("statusline sender: %w", err)
	}
	defer func() { _ = reportWriter.Close() }()

	sender := exec.CommandContext(context.Background(), executable,
		outpostpath.ReporterSubcommand, "--"+outpostpath.ReporterHarnessFlag, harnessKey, detachedSendSetting.Label())
	sender.Stdin = reportReader
	sender.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	err = sender.Start()
	_ = reportReader.Close()
	if err != nil {
		return fmt.Errorf("statusline sender: %w", err)
	}
	if _, err := reportWriter.Write(report); err != nil {
		return fmt.Errorf("statusline sender: %w", err)
	}
	return sender.Process.Release()
}
