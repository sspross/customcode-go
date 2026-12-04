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

.PHONY: dist verify-reproducible

DIST_DIR ?= dist
DIST_TARGETS := linux-amd64 linux-arm64 darwin-amd64 darwin-arm64
DIST_NAMES := $(addprefix outpost-,$(DIST_TARGETS)) $(addprefix customcode-,$(DIST_TARGETS))
DIST_LDFLAGS := -s -w -buildid= $(LDFLAGS)
SHA256SUM ?= $(shell command -v sha256sum >/dev/null 2>&1 && echo sha256sum || echo shasum -a 256)

dist:
	mkdir -p $(DIST_DIR)
	set -e; for name in $(DIST_NAMES); do \
		command=$${name%%-*}; target=$${name#*-}; \
		CGO_ENABLED=0 GOOS=$${target%-*} GOARCH=$${target#*-} GOAMD64=v1 GOARM64=v8.0 GOFLAGS=-mod=readonly \
			go build -trimpath -buildvcs=false -ldflags "$(DIST_LDFLAGS)" -o $(DIST_DIR)/$$name ./cmd/$$command; \
	done
	cd $(DIST_DIR) && $(SHA256SUM) $(DIST_NAMES) > SHA256SUMS

verify-reproducible:
	VERSION=$(VERSION) sh scripts/verify-reproducible.sh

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

.PHONY: release-notes sbom

CHANGELOG ?= CHANGELOG.md
SBOM_FILE ?= sbom.cdx.json
CYCLONEDX_GOMOD ?= go run github.com/CycloneDX/cyclonedx-gomod/cmd/cyclonedx-gomod@v1.12.0

release-notes:
	@go run ./internal/tools/releasenotes "$(VERSION)" "$(CHANGELOG)"

sbom:
	$(CYCLONEDX_GOMOD) mod -json -licenses -std -short-purls -noserial -notimestamp -output $(SBOM_FILE)
