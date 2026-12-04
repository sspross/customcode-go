package main

import (
	"fmt"
	"os"

	"github.com/sspross/customcode-go/internal/openapi"
)

const generatedPackage = "api"

func main() {
	if len(os.Args) != 3 {
		fmt.Fprintln(os.Stderr, "usage: apitypes <openapi document> <go file>")
		os.Exit(2)
	}
	if err := run(os.Args[1], os.Args[2]); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(documentPath, goFilePath string) error {
	document, err := os.ReadFile(documentPath)
	if err != nil {
		return err
	}
	source, err := openapi.GoTypes(document, generatedPackage, "make schema from "+documentPath)
	if err != nil {
		return fmt.Errorf("%s: %w", documentPath, err)
	}
	return os.WriteFile(goFilePath, source, 0o644)
}
