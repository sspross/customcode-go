package main

import (
	"fmt"
	"os"

	"github.com/sspross/customcode-go/internal/commentban"
)

func main() {
	root := "."
	if len(os.Args) > 1 {
		root = os.Args[1]
	}
	findings, err := commentban.CheckTree(root)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
	for _, finding := range findings {
		fmt.Fprintln(os.Stderr, finding)
	}
	if len(findings) > 0 {
		fmt.Fprintln(os.Stderr, "comments are banned: put the reason in a name, a test, GLOSSARY.md, docs/architecture/ or an ADR")
		os.Exit(1)
	}
}
