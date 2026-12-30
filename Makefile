# OpenRonin build. zmake reads the ZMakefile, which has the same targets in
# modern mode. GNU Make reads this file. "zmake parity" proves that they agree.
# SPDX-License-Identifier: MPL-2.0

# The pinned toolchain from tools.lock is in .tools/ (zmake tools-install).
# Set a variable on the command line to use another binary.
SHELL := bash
TOOLS ?= $(shell pwd)/.tools
GO ?= $(TOOLS)/go/bin/go
GOLANGCI_LINT ?= $(TOOLS)/bin/golangci-lint
OKFW ?= $(TOOLS)/bin/okfw
SEMSCOPE ?= $(TOOLS)/bin/semscope
LEXISCOPE ?= $(TOOLS)/bin/lexiscope
ZMAKE ?= $(TOOLS)/bin/zmake
WHAC ?= $(TOOLS)/bin/whac
SHELLCHECK ?= $(TOOLS)/bin/shellcheck
GOVULNCHECK ?= $(TOOLS)/bin/govulncheck
GOTESTSUM ?= $(TOOLS)/bin/gotestsum
export PATH := $(TOOLS)/go/bin:$(TOOLS)/bin:$(PATH)
export GOTOOLCHAIN := local

GO_MODULE := github.com/infrashift/openronin
GIT_COMMIT := $(shell git rev-parse HEAD)
GIT_DIRTY := $(if $(shell git status --porcelain),+CHANGES)
BUILD_DATE ?= $(shell TZ=UTC0 git show -s --format=%cd --date=format-local:'%Y-%m-%dT%H:%M:%SZ' HEAD)
# CALVER is the CalVer number of a release (YYYYMM.N). The default is the
# CalVer tag on HEAD. The build puts it in the version as SemVer build metadata.
CALVER ?= $(shell scripts/calver.sh current)
GO_LDFLAGS := -X $(GO_MODULE)/version.GitCommit=$(GIT_COMMIT)$(GIT_DIRTY) -X $(GO_MODULE)/version.BuildDate=$(BUILD_DATE) -X $(GO_MODULE)/version.VersionMetadata=$(CALVER)
GO_TAGS ?=
CGO_ENABLED ?= 1
# GOTEST_GROUP selects the package groups of ci/test-core.json for "test".
GOTEST_GROUP ?= nomad client command drivers quick
# VULN_STRICT=1 (the default since Phase 4) makes "vuln" fail on a reachable
# vulnerability. VULN_STRICT=0 only writes the report.
VULN_STRICT ?= 1
# RELEASE_ARCHS are the architectures of "release". CC_<arch> is the C compiler
# for an architecture: ronin and ronin-executor need cgo. An empty value uses the
# default compiler, for the architecture of this machine only.
RELEASE_ARCHS ?= amd64 arm64
RELEASE_VERSION = $(shell scripts/version.sh version/version.go version/version.go $(CALVER))
CC_amd64 ?=
CC_arm64 ?= aarch64-linux-gnu-gcc
HELP_FILE := Makefile

.DEFAULT_GOAL := help

.PHONY: help tools tools-install parity shellcheck fmt vet lint-go lint-code
.PHONY: lint-docs secrets vuln wiki layering tidy tidy-check generate proto
.PHONY: dev test test-quick test-api test-tools smoke podman-e2e-prepare firecracker-e2e missing loc clean version verify ci changelog calver release

## help: list the targets
help:
	@grep -E '^## ' $(HELP_FILE) | sed -e 's/^## /  /'

## tools: compare the installed tools with tools.lock
tools:
	scripts/check-tools.sh

## tools-install: install the pinned toolchain from tools.lock into .tools/ (Linux amd64)
tools-install:
	scripts/install-tools.sh

## parity: prove that the Makefile and the ZMakefile agree
parity:
	MAKE_CMD=make ZMAKE_CMD="$(ZMAKE)" scripts/check-make-parity.sh

## shellcheck: lint the shell scripts
shellcheck:
	$(SHELLCHECK) scripts/*.sh

## fmt: fail if gofmt would change a Go file
fmt:
	GO="$(GO)" scripts/check-gofmt.sh

## vet: run go vet on each Go module and on the tests that need a build tag
vet:
	$(GO) vet ./...
	cd api && $(GO) vet ./...
	cd tools && $(GO) vet ./...
	$(GO) vet -tags ceph_e2e ./client/rbd
	$(GO) vet -tags podman_e2e ./drivers/podman ./smoke
	$(GO) vet -tags firecracker_e2e ./drivers/firecracker/... ./smoke

## lint-go: run strict golangci-lint on the changed lines of each Go module
lint-go:
	GO="$(GO)" GOLANGCI_LINT="$(GOLANGCI_LINT)" scripts/lint-go.sh

## lint-code: check Go code against NASA Power of 10 with semscope (ratchet)
lint-code:
	GO="$(GO)" SEMSCOPE="$(SEMSCOPE)" scripts/lint-code.sh

## lint-docs: check Markdown, the wiki and Go comments against ASD-STE100 with lexiscope (ratchet)
lint-docs:
	GO="$(GO)" LEXISCOPE="$(LEXISCOPE)" scripts/lint-docs.sh

## secrets: scan changed lines and the fork history for secrets with whac; write SARIF to bin/reports
secrets:
	GO="$(GO)" WHAC="$(WHAC)" scripts/secrets.sh

## vuln: fail on a reachable vulnerability with govulncheck (VULN_STRICT=0 only reports)
vuln:
	GOVULNCHECK="$(GOVULNCHECK)" VULN_STRICT=$(VULN_STRICT) scripts/vuln.sh

## wiki: check the OKF wiki schema and links
wiki:
	$(OKFW) validate --all

## changelog: check that CHANGELOG.md obeys Keep a Changelog 1.1.0 and the version rules
changelog:
	scripts/check-changelog.sh CHANGELOG.md

## calver: print the CalVer number for a release in this month
calver:
	@scripts/calver.sh next

## layering: check that api imports no internal package and command imports no structs
layering:
	scripts/check-layering.sh

## tidy: tidy the go.mod files of each module
tidy:
	cd tools && $(GO) mod tidy
	cd api && $(GO) mod tidy
	$(GO) mod tidy

## tidy-check: fail if go mod tidy would change a go.mod or go.sum file
tidy-check:
	GO="$(GO)" scripts/check-tidy.sh

## generate: run go generate on the main module
generate:
	$(GO) generate ./...

## proto: generate the protobuf bindings with buf
proto:
	buf --config tools/buf/buf.yaml --template tools/buf/buf.gen.yaml generate

## dev: build bin/ronin and the helpers bin/ronin-logmon and bin/ronin-executor for this machine
dev:
	CGO_ENABLED=$(CGO_ENABLED) $(GO) build -trimpath -ldflags "$(GO_LDFLAGS)" -tags "$(GO_TAGS)" -o bin/ronin .
	CGO_ENABLED=0 $(GO) build -trimpath -ldflags "$(GO_LDFLAGS)" -o bin/ronin-logmon ./cmd/ronin-logmon
	CGO_ENABLED=$(CGO_ENABLED) $(GO) build -trimpath -ldflags "$(GO_LDFLAGS)" -o bin/ronin-executor ./cmd/ronin-executor

## test: run the unit tests of the GOTEST_GROUP package groups
test: dev
	GO="$(GO)" GOTESTSUM="$(GOTESTSUM)" GO_TAGS="$(GO_TAGS)" scripts/test.sh $(GOTEST_GROUP)

## test-quick: run the unit tests of the quick package group
test-quick: dev
	GO="$(GO)" GOTESTSUM="$(GOTESTSUM)" GO_TAGS="$(GO_TAGS)" scripts/test.sh quick

## smoke: run the local smoke suite: a dev agent, the CLI, and OIDC and JWT logins with Ory Hydra (needs podman)
smoke: dev
	GO="$(GO)" scripts/smoke.sh

## podman-e2e-prepare: build the root checks of the Podman driver and save their images for sudo scripts/podman-e2e-run.sh (needs podman)
podman-e2e-prepare: dev
	GO="$(GO)" scripts/podman-e2e-prepare.sh

## firecracker-e2e: run the live tests of the Firecracker driver in a VM (needs /dev/kvm, QEMU and FIRECRACKER_KERNEL)
firecracker-e2e: dev
	GO="$(GO)" scripts/firecracker-e2e.sh

## test-api: run the unit tests of the api module
test-api: dev
	GOTESTSUM="$(GOTESTSUM)" scripts/test-api.sh

## test-tools: run the unit tests of the tools module
test-tools:
	cd tools && $(GO) test -count=1 ./...

## missing: list the packages that no test group covers
missing:
	$(GO) run -modfile tools/go.mod tools/missing/main.go ci/test-core.json

## loc: count the lines of code by group
loc:
	scripts/loc-report.sh

## clean: remove build artifacts
clean:
	rm -rf bin/ pkg/

## version: print the version that a build puts in the binary
version:
	@scripts/version.sh version/version.go version/version.go $(CALVER)

## verify: run every local quality gate
verify: tools parity shellcheck fmt vet lint-go lint-code lint-docs secrets wiki changelog layering tidy-check missing dev test-quick test-api test-tools

## ci: the CI workflow: every quality gate and the vulnerability gate (run tools-install first)
ci: verify vuln

## release: build the tar.gz archives and SHA256SUMS of a release in pkg/release/ (ADR-0025)
release:
	GO="$(GO)" GO_LDFLAGS="$(GO_LDFLAGS)" GO_TAGS="$(GO_TAGS)" CC_amd64="$(CC_amd64)" CC_arm64="$(CC_arm64)" scripts/release.sh "$(RELEASE_VERSION)" $(RELEASE_ARCHS)
