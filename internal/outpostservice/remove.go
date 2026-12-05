package outpostservice

import (
	"context"
	"errors"
	"io/fs"
	"os"
)

type Removal struct {
	Supervisor     Supervisor
	HadServiceFile bool

	SwitchedLingeringOn bool
}

func Remove(ctx context.Context, host Host) (Removal, error) {
	removal := Removal{Supervisor: Detect(ctx, host)}
	if removal.Supervisor == Systemd {
		_, err := os.Lstat(LingeringRecordPath(host.HomeDirectory))
		removal.SwitchedLingeringOn = err == nil
		_, _ = host.Run(ctx, systemctlBinary, userScopeFlag, "disable", SystemdUnitName)
	}
	path := SystemdUnitPath(host.HomeDirectory)
	if host.OS == darwinOS {
		path = LaunchAgentPath(host.HomeDirectory)
	}
	err := os.Remove(path)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return removal, err
	}
	removal.HadServiceFile = err == nil
	if removal.Supervisor == Systemd {
		_, _ = host.Run(ctx, systemctlBinary, userScopeFlag, "daemon-reload")
	}
	return removal, nil
}

func Stop(ctx context.Context, host Host, supervisor Supervisor) {
	switch supervisor {
	case Systemd:
		_, _ = host.Run(ctx, systemctlBinary, userScopeFlag, "stop", SystemdUnitName)
	case Launchd:
		UnloadLaunchAgent(ctx, host)
	case NoSupervisor:
	}
}
