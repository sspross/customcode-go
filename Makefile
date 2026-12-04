.PHONY: build test docs
.PHONY: licenses notices
.PHONY: test.race lint lint.golangci lint.comments lint.tidy lint.vulnerabilities format

MODULE := github.com/sspross/customcode-go
BIN_DIR ?= bin
VERSION ?= dev
NOTICES_FILE ?= THIRD_PARTY_NOTICES
LDFLAGS := -X $(MODULE)/internal/version.Version=$(VERSION)
GOLANGCI_LINT ?= go run github.com/golangci/golangci-lint/v2/cmd/golangci-lint@$(shell cat .golangci-lint-version)
GOVULNCHECK ?= go run golang.org/x/vuln/cmd/govulncheck@v1.10.0

build:
	go build -ldflags "$(LDFLAGS)" -o $(BIN_DIR)/customcode ./cmd/customcode
	go build -ldflags "$(LDFLAGS)" -o $(BIN_DIR)/outpost ./cmd/outpost

test:
	go test ./...

test.race:
	go test -race ./...

lint: lint.golangci lint.comments lint.tidy lint.vulnerabilities

lint.golangci:
	$(GOLANGCI_LINT) run

lint.comments:
	go run ./internal/tools/commentban .

lint.tidy:
	go mod tidy -diff

lint.vulnerabilities:
	$(GOVULNCHECK) ./...

format:
	$(GOLANGCI_LINT) fmt

docs:
	go run ./internal/docgen

licenses:
	sh scripts/licenses.sh check

notices:
	sh scripts/licenses.sh notices $(NOTICES_FILE)
