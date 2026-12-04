package servercli

import (
	"context"
	"flag"
	"fmt"
	"io"

	"github.com/sspross/customcode-go/internal/cli"
	"github.com/sspross/customcode-go/internal/store"
)

const (
	serveCommandName = "serve"
	failureExitCode  = 1
	usageExitCode    = 2
)

func serveCommand() cli.Command {
	return cli.Command{
		Name:    serveCommandName,
		Summary: "run the server",
		Run:     runServe,
	}
}

func runServe(args []string, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("customcode "+serveCommandName, flag.ContinueOnError)
	flags.SetOutput(stderr)
	dataDir := addDataDirFlag(flags)
	if err := flags.Parse(args); err != nil {
		return usageExitCode
	}
	if *dataDir == "" {
		_, _ = fmt.Fprintf(stderr, "customcode %s: %v\n", serveCommandName, errNoDataDir)
		return usageExitCode
	}
	ctx := context.Background()
	opened, err := store.Open(ctx, *dataDir)
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "customcode %s: %v\n", serveCommandName, err)
		return failureExitCode
	}
	defer func() { _ = opened.Close() }()
	schemaVersion, err := opened.SchemaVersion(ctx)
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "customcode %s: %v\n", serveCommandName, err)
		return failureExitCode
	}
	_, _ = fmt.Fprintf(stdout, "database ready in %s at schema version %s\n", *dataDir, schemaVersion)
	return 0
}
