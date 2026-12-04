package main

import (
	"os"

	"github.com/sspross/customcode-go/internal/cli"
	"github.com/sspross/customcode-go/internal/servercli"
)

func main() {
	os.Exit(cli.Run("customcode", servercli.Commands(), os.Args[1:], os.Stdout, os.Stderr))
}
