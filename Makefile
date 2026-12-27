.DEFAULT_GOAL := check

# Freeze raw command-line identity values as non-recursive variables BEFORE any
# $(shell ...) expansion can construct a child environment.
VERSION_ORIGIN := $(origin VERSION)
REVISION_ORIGIN := $(origin REVISION)
BUILD_TIME_ORIGIN := $(origin BUILD_TIME)
override VERSION := $(value VERSION)
override REVISION := $(value REVISION)
override BUILD_TIME := $(value BUILD_TIME)

GO ?= go
GOFMT ?= $(shell $(GO) env GOROOT)/bin/gofmt
GOFLAGS ?= -mod=readonly -tags=probe_singbox,with_quic,with_wireguard,with_utls,with_gvisor
PKGS ?= ./api/... ./cmd/... ./internal/... ./pkg/...
CMD_PKG ?= ./cmd/sandrone
BIN ?= sandrone
TMPDIR ?= /tmp
BUILD_BIN ?= $(TMPDIR)/sandrone-build
RULESET_CATALOG_DIR ?= $(CURDIR)/internal/service/catalog_builtin
GOLANGCI_LINT ?= golangci-lint
TESTFLAGS ?=
CHECK_JOBS ?= 4
VERSION_FILE ?= $(CURDIR)/internal/buildinfo/VERSION
ifneq ($(filter 3.%,$(MAKE_VERSION)),)
DEFAULT_VERSION := $(strip $(shell tr -d '\r\n' < "$(VERSION_FILE)"))
else
DEFAULT_VERSION := $(strip $(file <$(VERSION_FILE)))
endif
ifeq ($(VERSION_ORIGIN),undefined)
override VERSION := $(DEFAULT_VERSION)
endif
ifeq ($(REVISION_ORIGIN),undefined)
override REVISION := $(shell sh ./scripts/resolve-build-revision.sh)
endif
ifeq ($(BUILD_TIME_ORIGIN),undefined)
override BUILD_TIME := $(shell date -u +%Y-%m-%dT%H:%M:%SZ)
endif
LDFLAGS ?=
DOCKER ?= docker
SANDRONE_IMAGE ?= ghcr.io/kuuvahki-labs/sandrone:local

BUILD_VERSION := $(value VERSION)

BUILD_REVISION := $(value REVISION)
ifeq ($(BUILD_REVISION),)
BUILD_VERSION := dev
endif
IMAGE_VERSION := $(if $(BUILD_REVISION),$(if $(BUILD_VERSION),$(BUILD_VERSION),$(DEFAULT_VERSION)),dev)

VERSION_X :=
ifneq ($(BUILD_VERSION),)
VERSION_X := -X github.com/kuuvahki-labs/sandrone/internal/buildinfo.rawVersion=$(BUILD_VERSION)
endif

REVISION_X :=
ifneq ($(BUILD_REVISION),)
REVISION_X := -X github.com/kuuvahki-labs/sandrone/internal/buildinfo.rawRevision=$(BUILD_REVISION)
endif

BUILD_TIME_X := -X github.com/kuuvahki-labs/sandrone/internal/buildinfo.rawBuildTime=$(BUILD_TIME)
CHECK_BUILD_TIME := $(if $(filter undefined,$(BUILD_TIME_ORIGIN)),1970-01-01T00:00:00Z,$(BUILD_TIME))
CHECK_BUILD_TIME_X := -X github.com/kuuvahki-labs/sandrone/internal/buildinfo.rawBuildTime=$(CHECK_BUILD_TIME)

ifneq ($(strip $(BUILD_VERSION)$(BUILD_REVISION)$(BUILD_TIME)),)
ifneq ($(findstring -ldflags,$(GOFLAGS)),)
$(error VERSION, REVISION, and BUILD_TIME cannot be combined with ldflags in GOFLAGS; move linker arguments to LDFLAGS)
endif
endif

BUILD_LDFLAGS := $(strip $(LDFLAGS) $(VERSION_X) $(REVISION_X) $(BUILD_TIME_X))
BUILD_LDFLAGS_ARG :=
ifneq ($(BUILD_LDFLAGS),)
BUILD_LDFLAGS_ARG := -ldflags "$(BUILD_LDFLAGS)"
endif

CHECK_BUILD_LDFLAGS := $(strip $(LDFLAGS) $(VERSION_X) $(REVISION_X) $(CHECK_BUILD_TIME_X))
CHECK_BUILD_LDFLAGS_ARG :=
ifneq ($(CHECK_BUILD_LDFLAGS),)
CHECK_BUILD_LDFLAGS_ARG := -ldflags "$(CHECK_BUILD_LDFLAGS)"
endif

BUILD_VCS_ARG := $(if $(BUILD_REVISION),,-buildvcs=false)
SUBMAKE_JOBS = $(if $(filter -j% --jobserver%,$(MAKEFLAGS)),,-j$(1))

VALIDATED_TARGETS := help check check-go-gates check-fast check-webui check-all fmt fmt-check vet test typecheck-webui lint-webui test-webui test-webui-e2e build build-bin build-check compile-check build-webui image lint ruleset-catalog release-artifacts snapshot-artifacts

.PHONY: validate-build-identity $(VALIDATED_TARGETS)

$(VALIDATED_TARGETS): | validate-build-identity

ifneq ($(filter 3.%,$(MAKE_VERSION)),)
SANDRONE_RAW_VERSION := $(value VERSION)
SANDRONE_RAW_REVISION := $(value REVISION)
SANDRONE_RAW_BUILD_TIME := $(value BUILD_TIME)
unexport VERSION REVISION BUILD_TIME
export SANDRONE_RAW_VERSION SANDRONE_RAW_REVISION SANDRONE_RAW_BUILD_TIME
validate-build-identity:
	@VERSION="$$SANDRONE_RAW_VERSION" REVISION="$$SANDRONE_RAW_REVISION" BUILD_TIME="$$SANDRONE_RAW_BUILD_TIME" sh ./scripts/validate-build-identity.sh
else
validate-build-identity: override export VERSION := $(value VERSION)
validate-build-identity: override export REVISION := $(value REVISION)
validate-build-identity: override export BUILD_TIME := $(value BUILD_TIME)
validate-build-identity:
	@sh ./scripts/validate-build-identity.sh
endif

help: ## Show available targets.
	@printf '%s\n' 'Common targets:'
	@printf '  %-28s %s\n' 'check' 'Run Go fmt-check, then parallel vet, lint, compile-check, and test.'
	@printf '  %-28s %s\n' 'check-fast' 'Run targeted Go and Web checks on modified files in the worktree.'
	@printf '  %-28s %s\n' 'check-webui' 'Run Web UI typecheck, lint, and unit tests in parallel.'
	@printf '  %-28s %s\n' 'check-all' 'Run full Go and Web UI checks in parallel.'
	@printf '  %-28s %s\n' 'fmt' 'Format Go files and sort imports with golangci-lint.'
	@printf '  %-28s %s\n' 'fmt-check' 'Check Go formatting without changing files.'
	@printf '  %-28s %s\n' 'vet' 'Run go vet.'
	@printf '  %-28s %s\n' 'test' 'Run default Go tests.'
	@printf '  %-28s %s\n' 'typecheck-webui' 'Run Web UI React Router typegen and TypeScript check.'
	@printf '  %-28s %s\n' 'lint-webui' 'Run Web UI ESLint with incremental cache.'
	@printf '  %-28s %s\n' 'test-webui' 'Run Web UI unit tests once.'
	@printf '  %-28s %s\n' 'test-webui-e2e' 'Run Web UI Playwright smoke tests.'
	@printf '  %-28s %s\n' 'build' 'Generate the rule-set catalog and build the CLI to BUILD_BIN.'
	@printf '  %-28s %s\n' 'build-bin' 'Generate the catalog and build the CLI in the repo; override BIN as needed.'
	@printf '  %-28s %s\n' 'release-artifacts' 'Build Linux release archives and checksums.'
	@printf '  %-28s %s\n' 'snapshot-artifacts' 'Build local dev Linux archives under dist/snapshot.'
	@printf '  %-28s %s\n' 'ruleset-catalog' 'Generate the ignored rule-set URL snapshot from locked sources.'
	@printf '  %-28s %s\n' 'build-webui' 'Build web UI assets and copy them into Go embed static files.'
	@printf '  %-28s %s\n' 'image' 'Build a locally tagged container image.'
	@printf '  %-28s %s\n' 'lint' 'Run golangci-lint with .golangci.yml.'

check: fmt-check
	@$(MAKE) $(call SUBMAKE_JOBS,$(CHECK_JOBS)) --no-print-directory check-go-gates

check-go-gates: vet lint compile-check test

check-fast:
	@GO="$(GO)" GOFMT="$(GOFMT)" GOFLAGS="$(GOFLAGS)" bash ./scripts/check-changed.sh

check-webui:
	@$(MAKE) $(call SUBMAKE_JOBS,3) --no-print-directory typecheck-webui lint-webui test-webui

check-all: fmt-check
	@$(MAKE) $(call SUBMAKE_JOBS,$(CHECK_JOBS)) --no-print-directory vet lint compile-check test typecheck-webui lint-webui test-webui

fmt:
	$(GOLANGCI_LINT) fmt $(PKGS)

fmt-check:
	@unformatted="$$(find . \( -path './.git' -o -path './.claude' -o -path './.local' -o -path './web' -o -path './data' -o -path './dist' \) -prune -o -type f -name '*.go' -exec "$(GOFMT)" -l {} +)" || exit $$?; \
	test -z "$$unformatted"

vet:
	$(GO) vet $(GOFLAGS) $(PKGS)

test:
	$(GO) test $(GOFLAGS) $(TESTFLAGS) $(PKGS)

typecheck-webui:
	cd web && pnpm typecheck

lint-webui:
	cd web && pnpm lint

test-webui:
	cd web && pnpm test:run

test-webui-e2e:
	cd web && pnpm test:e2e

ruleset-catalog:
	GO="$(GO)" GOFLAGS="-mod=readonly" ./scripts/generate-ruleset-catalog.sh "$(RULESET_CATALOG_DIR)"

build: ruleset-catalog
	$(GO) build $(GOFLAGS) $(BUILD_VCS_ARG) $(BUILD_LDFLAGS_ARG) -o $(BUILD_BIN) $(CMD_PKG)

build-bin: ruleset-catalog
	$(GO) build $(GOFLAGS) $(BUILD_VCS_ARG) $(BUILD_LDFLAGS_ARG) -o $(BIN) $(CMD_PKG)

build-check:
	$(GO) build $(GOFLAGS) $(BUILD_VCS_ARG) $(BUILD_LDFLAGS_ARG) -o $(BUILD_BIN) $(CMD_PKG)

compile-check:
	$(GO) build $(GOFLAGS) $(BUILD_VCS_ARG) $(CHECK_BUILD_LDFLAGS_ARG) -o $(BUILD_BIN) $(CMD_PKG)

release-artifacts: build-webui
	ARTIFACT_KIND=release VERSION="$(BUILD_VERSION)" REVISION="$(BUILD_REVISION)" BUILD_TIME="$(BUILD_TIME)" ./scripts/build-release-artifacts.sh

snapshot-artifacts: build-webui
	ARTIFACT_KIND=snapshot VERSION=dev REVISION="" BUILD_TIME="$(BUILD_TIME)" OUTPUT_DIR="$(CURDIR)/dist/snapshot" ./scripts/build-release-artifacts.sh

build-webui:
	./scripts/build-webui.sh

image:
	$(DOCKER) build \
		--build-arg VERSION="$(IMAGE_VERSION)" \
		--build-arg REVISION="$(BUILD_REVISION)" \
		--build-arg BUILD_TIME="$(BUILD_TIME)" \
		--label org.opencontainers.image.version="$(IMAGE_VERSION)" \
		--label org.opencontainers.image.revision="$(BUILD_REVISION)" \
		--tag "$(SANDRONE_IMAGE)" \
		.

lint:
	$(GOLANGCI_LINT) run $(PKGS)
