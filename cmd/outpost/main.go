package main

import (
	"os"

	"github.com/sspross/customcode-go/internal/cli"
	"github.com/sspross/customcode-go/internal/outpostcli"
)

func main() {
	os.Exit(cli.Run("outpost", outpostcli.Commands(), os.Args[1:], os.Stdout, os.Stderr))
}
