.PHONY: build test docs

MODULE := github.com/sspross/customcode-go
BIN_DIR ?= bin
VERSION ?= dev
LDFLAGS := -X $(MODULE)/internal/version.Version=$(VERSION)

build:
	go build -ldflags "$(LDFLAGS)" -o $(BIN_DIR)/customcode ./cmd/customcode
	go build -ldflags "$(LDFLAGS)" -o $(BIN_DIR)/outpost ./cmd/outpost

test:
	go test ./...

docs:
	go run ./internal/docgen
