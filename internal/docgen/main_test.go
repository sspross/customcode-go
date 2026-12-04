package main

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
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

func TestThePagesThatShowTheHarnessTableAreRegistered(t *testing.T) {
	for _, path := range []string{"docs/harnesses.md", "README.md"} {
		if !slices.ContainsFunc(pages, func(each page) bool { return each.path == path }) {
			t.Errorf("%s is not registered", path)
		}
	}
}

func TestTheOutboundPageHasItsHandWrittenSections(t *testing.T) {
	content, err := os.ReadFile(filepath.Join("..", "..", "docs", "what-leaves-your-machines.md"))
	if err != nil {
		t.Fatal(err)
	}
	page := string(content)
	for _, heading := range []string{
		"## Outbound connections",
		"## The browser",
		"## Programs the Outpost runs",
		"## Harness CLIs",
		"## What a Machine sends to your own server",
		"## What stays on the Machine",
		"## Without internet",
	} {
		if !strings.Contains(page, "\n"+heading+"\n") {
			t.Errorf("docs/what-leaves-your-machines.md has no section %q", heading)
		}
	}
	if strings.Contains(page, "This page is a stub") {
		t.Error("docs/what-leaves-your-machines.md still calls itself a stub")
	}
}
