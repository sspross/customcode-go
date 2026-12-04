.PHONY: build test

MODULE := github.com/sspross/customcode-go
BIN_DIR ?= bin
VERSION ?= dev
LDFLAGS := -X $(MODULE)/internal/version.Version=$(VERSION)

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
