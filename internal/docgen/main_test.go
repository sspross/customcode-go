package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestEveryRegisteredPageIsUpToDate(t *testing.T) {
	if len(pages) == 0 {
		t.Fatal("no page is registered")
	}
	for _, each := range pages {
		current, err := os.ReadFile(filepath.Join("..", "..", each.path))
		if err != nil {
			t.Errorf("%s: %v", each.path, err)
			continue
		}
		regenerated, err := each.regenerate(string(current))
		if err != nil {
			t.Errorf("%s: %v", each.path, err)
			continue
		}
		if regenerated != string(current) {
			t.Errorf("%s differs from its source in code; run `make docs`", each.path)
		}
	}
}

func TestTheHarnessPageIsRegistered(t *testing.T) {
	for _, each := range pages {
		if each.path == "docs/harnesses.md" {
			return
		}
	}
	t.Fatal("docs/harnesses.md is not registered")
}
