package main

import (
	"fmt"
	"os"
	"strings"

	"github.com/sspross/customcode-go/internal/npmlicense"
)

func main() {
	if len(os.Args) != 3 {
		fmt.Fprintln(os.Stderr, "usage: npmlicense <comma-separated allowed licences> <directory holding package-lock.json>")
		os.Exit(2)
	}
	findings, err := npmlicense.Findings(os.DirFS(os.Args[2]), strings.Split(os.Args[1], ","))
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
	for _, finding := range findings {
		fmt.Fprintln(os.Stderr, finding)
	}
	if len(findings) > 0 {
		fmt.Fprintln(os.Stderr, "the SPA bundle ships a package whose licence is outside the allowed list")
		os.Exit(1)
	}
}
