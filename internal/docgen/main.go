package main

import (
	"fmt"
	"os"
)

type page struct {
	path       string
	regenerate func(current string) (string, error)
}

var pages []page

func register(path string, regenerate func(current string) (string, error)) {
	pages = append(pages, page{path: path, regenerate: regenerate})
}

func main() {
	for _, each := range pages {
		if err := rewrite(each); err != nil {
			fmt.Fprintln(os.Stderr, "docgen:", err)
			os.Exit(1)
		}
	}
}

func rewrite(each page) error {
	current, err := os.ReadFile(each.path)
	if err != nil {
		return err
	}
	regenerated, err := each.regenerate(string(current))
	if err != nil {
		return fmt.Errorf("%s: %w", each.path, err)
	}
	return os.WriteFile(each.path, []byte(regenerated), 0o644)
}
