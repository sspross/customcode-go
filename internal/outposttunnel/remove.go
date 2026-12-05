package outposttunnel

import (
	"context"
	"errors"
	"os"

	"github.com/sspross/customcode-go/internal/harnessprobe"
)

var ErrNoCLIForTeardown = errors.New("no VS Code CLI was found, so a tunnel service it registered could not be removed")

type removal struct {
	cliFound     bool
	stepFailures []error
	fileFailure  error
}

func (removed removal) failures() []error {
	var failures []error
	for _, failure := range append(removed.stepFailures[:len(removed.stepFailures):len(removed.stepFailures)], removed.fileFailure) {
		if failure != nil {
			failures = append(failures, failure)
		}
	}
	return failures
}

func remove(ctx context.Context, homeDirectory string, environment []string) removal {
	var removed removal
	cli, found := FindCLI(homeDirectory, harnessprobe.EnvironmentValue(environment, pathVariable))
	removed.cliFound = found
	if found {
		for _, arguments := range cleanupStepsInOrder {
			_, err := stepOf(homeDirectory, cli, environment, cleanupTimeoutSeconds, arguments...).Run(ctx)
			removed.stepFailures = append(removed.stepFailures, err)
		}
	}
	removed.fileFailure = errors.Join(os.RemoveAll(DataDirectory(homeDirectory)), os.RemoveAll(CLIDirectory(homeDirectory)))
	return removed
}

type Uninstalled struct {
	HadState bool
	Failure  error
}

func Uninstall(ctx context.Context, homeDirectory string, environment []string) Uninstalled {
	work := workOf(homeDirectory)
	work.Lock()
	defer work.Unlock()
	if !EnabledBefore(homeDirectory) {
		return Uninstalled{}
	}
	removed := remove(ctx, homeDirectory, withFileKeychain(environment))
	uninstalled := Uninstalled{HadState: true, Failure: removed.fileFailure}
	switch {
	case !removed.cliFound:
		uninstalled.Failure = errors.Join(ErrNoCLIForTeardown, removed.fileFailure)
	case removed.stepFailures[0] != nil:
		uninstalled.Failure = errors.Join(removed.stepFailures[0], removed.fileFailure)
	}
	return uninstalled
}

func EnabledBefore(homeDirectory string) bool {
	return exists(DataDirectory(homeDirectory)) || exists(CLIDirectory(homeDirectory))
}

func exists(path string) bool {
	_, err := os.Lstat(path)
	return err == nil
}
