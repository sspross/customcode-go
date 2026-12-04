package main

import (
	"fmt"
	"os"

	"github.com/sspross/customcode-go/internal/outbound"
)

const outboundPagePath = "docs/what-leaves-your-machines.md"

func main() {
	if err := rewrite(outboundPagePath, outbound.ReplaceDocBlock); err != nil {
		fmt.Fprintln(os.Stderr, "docgen:", err)
		os.Exit(1)
	}
}

func rewrite(path string, regenerate func(page string) (string, error)) error {
	page, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	regenerated, err := regenerate(string(page))
	if err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	return os.WriteFile(path, []byte(regenerated), 0o644)
}
