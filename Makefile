.PHONY: build test docs
.PHONY: licenses notices
.PHONY: test.race lint lint.shell lint.workflows lint.golangci lint.comments lint.tidy lint.vulnerabilities format
.PHONY: test.go test.web test.web.coverage lint.go lint.web web.install web.build web.dev

MODULE := github.com/sspross/customcode-go
BIN_DIR ?= bin
VERSION ?= dev
NOTICES_FILE ?= THIRD_PARTY_NOTICES
LDFLAGS := -X $(MODULE)/internal/version.Version=$(VERSION)
GOLANGCI_LINT ?= go run github.com/golangci/golangci-lint/v2/cmd/golangci-lint@$(shell cat .golangci-lint-version)
GOVULNCHECK ?= go run golang.org/x/vuln/cmd/govulncheck@v1.10.0
AST_GREP ?= web/node_modules/.bin/ast-grep
SPA_TAG := spa
RACE_TEST_TIMEOUT_MINUTES ?= 30

build: web.build
	$(WITH_OUTPOST_BUILDS_LOCK) $(MAKE) --no-print-directory build.binaries

build.binaries: outpost.builds
	go build -tags $(SERVER_TAGS) -ldflags "$(LDFLAGS)" -o $(BIN_DIR)/customcode ./cmd/customcode
	go build -ldflags "$(LDFLAGS)" -o $(BIN_DIR)/outpost ./cmd/outpost

.PHONY: dist verify-reproducible outpost.builds build.binaries dist.binaries

DIST_DIR ?= dist
DIST_TARGETS := linux-amd64 linux-arm64 darwin-amd64 darwin-arm64
DIST_NAMES := $(addprefix outpost-,$(DIST_TARGETS)) $(addprefix customcode-,$(DIST_TARGETS))
OUTPOST_BUILDS_DIR := internal/outpostdist/builds
OUTPOSTS_TAG := outposts
SERVER_TAGS := $(SPA_TAG),$(OUTPOSTS_TAG)
BUILD_LOCKS_DIR := web/node_modules/.cache
WITH_OUTPOST_BUILDS_LOCK = mkdir -p $(BUILD_LOCKS_DIR) && go run ./internal/tools/withlock $(BUILD_LOCKS_DIR)/customcode-outpost-builds.lock
DIST_LDFLAGS := -s -w -buildid= $(LDFLAGS)
RELEASE_BUILD = CGO_ENABLED=0 GOAMD64=v1 GOARM64=v8.0 GOFLAGS=-mod=readonly \
	go build -trimpath -buildvcs=false -ldflags "$(DIST_LDFLAGS)"
SHA256SUM ?= $(shell command -v sha256sum >/dev/null 2>&1 && echo sha256sum || echo shasum -a 256)

outpost.builds:
	mkdir -p $(OUTPOST_BUILDS_DIR)
	set -e; for target in $(DIST_TARGETS); do \
		GOOS=$${target%-*} GOARCH=$${target#*-} $(RELEASE_BUILD) -o $(OUTPOST_BUILDS_DIR)/outpost-$$target ./cmd/outpost; \
	done

dist: web.build
	$(WITH_OUTPOST_BUILDS_LOCK) $(MAKE) --no-print-directory dist.binaries

dist.binaries: outpost.builds
	mkdir -p $(DIST_DIR)
	set -e; for target in $(DIST_TARGETS); do \
		cp $(OUTPOST_BUILDS_DIR)/outpost-$$target $(DIST_DIR)/outpost-$$target; \
	done
	set -e; for target in $(DIST_TARGETS); do \
		GOOS=$${target%-*} GOARCH=$${target#*-} $(RELEASE_BUILD) -tags $(SERVER_TAGS) -o $(DIST_DIR)/customcode-$$target ./cmd/customcode; \
	done
	cd $(DIST_DIR) && $(SHA256SUM) $(DIST_NAMES) > SHA256SUMS
	cp scripts/install.sh $(DIST_DIR)/install.sh

verify-reproducible:
	VERSION=$(VERSION) sh scripts/verify-reproducible.sh

.PHONY: image

DOCKER ?= docker
IMAGE ?= customcode:$(VERSION)
IMAGE_PLATFORM ?=

image: dist
	$(DOCKER) build $(addprefix --platform ,$(IMAGE_PLATFORM)) --file Dockerfile --build-arg VERSION=$(VERSION) --tag $(IMAGE) $(DIST_DIR)

test: test.go test.web

test.go:
	go test ./...

test.web: | web/node_modules
	cd web && npm run test

test.web.coverage: | web/node_modules
	cd web && npm run test:cov

test.race:
	go test -race -timeout $(RACE_TEST_TIMEOUT_MINUTES)m ./...

.PHONY: test.e2e e2e.install test.install

test.install:
	sh scripts/test-install.sh

.PHONY: test.frozen-upgrade

FROZEN_OUTPOST_TAG ?= v0.1.0-rc.2

test.frozen-upgrade:
	FROZEN_OUTPOST_TAG=$(FROZEN_OUTPOST_TAG) sh scripts/test-frozen-upgrade.sh

.PHONY: test.rehearsal

RELEASE ?=
FIRST ?=

test.rehearsal: e2e.install
	RELEASE=$(RELEASE) FIRST=$(FIRST) DOCKER=$(DOCKER) sh scripts/rehearse-release.sh

.PHONY: test.offline

test.offline:
	OFFLINE_CORE_REQUIRED=1 go test -count=1 -v -run '^TestWithTheNetworkCutForRealTheCoreWorksAndThreeFeaturesDegrade$$' ./internal/repocheck/

PLAYWRIGHT_INSTALL_FLAGS ?=
E2E_ARGS ?=

test.e2e: build e2e.install
	cd web && E2E_BIN_DIR=$(abspath $(BIN_DIR)) npm run test:e2e -- $(E2E_ARGS)

e2e.install: | web/node_modules
	cd web && npx playwright install $(PLAYWRIGHT_INSTALL_FLAGS) chromium

lint: lint.go lint.web lint.shell lint.workflows schema.check

lint.shell:
	sh scripts/shellcheck.sh internal/outpostdist/install.sh scripts/*.sh scripts/install-test/*.sh scripts/rehearsal/*.sh

lint.workflows:
	sh scripts/zizmor.sh .

lint.go: lint.golangci lint.comments lint.tidy lint.vulnerabilities

lint.web: | web/node_modules
	$(AST_GREP) test --skip-snapshot-tests
	$(AST_GREP) scan
	bash scripts/check_no_ast_grep_ignore.sh
	cd web && npm run lint
	cd web && npm run lint:canaries
	cd web && npm run typecheck
	cd web && npm run --silent contrast

lint.golangci:
	$(GOLANGCI_LINT) run

lint.comments:
	go run ./internal/tools/commentban .

lint.tidy:
	go mod tidy -diff

lint.vulnerabilities:
	$(GOVULNCHECK) ./...

format: | web/node_modules
	$(GOLANGCI_LINT) fmt
	cd web && npm run lint:fix

web/node_modules:
	cd web && npm ci

web.install:
	cd web && npm ci

web.build: | web/node_modules
	cd web && npm run build

web.dev: | web/node_modules
	cd web && npm run dev

docs:
	go run ./internal/docgen

.PHONY: schema schema.check

API_DOCUMENT := api/openapi.json
API_GO_TYPES ?= internal/api/types.gen.go
API_TS_TYPES ?= web/src/spa/api/schema.d.ts

schema: | web/node_modules
	go run ./internal/tools/apitypes $(API_DOCUMENT) $(API_GO_TYPES)
	cd web && npm run --silent schema -- -o $(abspath $(API_TS_TYPES))

schema.check: | web/node_modules
	sh scripts/check-schema-fresh.sh $(API_GO_TYPES) $(API_TS_TYPES)

licenses: | web/node_modules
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
