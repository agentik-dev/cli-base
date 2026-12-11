MODULE := github.com/agentik-dev/cli-base
GO_DECLARED := $(shell awk '$$1 == "go" { print "go" $$2 }' go.mod)
export GOTOOLCHAIN := $(GO_DECLARED)
export GOWORK := off

VERSION := $(shell cat VERSION)
COMMIT := $(shell git rev-parse --short=12 HEAD 2>/dev/null || echo unknown)
SOURCE_DATE_EPOCH ?= $(shell git log -1 --format=%ct 2>/dev/null || echo 0)
BUILT := $(shell date -u -r $(SOURCE_DATE_EPOCH) +%Y-%m-%dT%H:%M:%SZ 2>/dev/null || date -u -d @$(SOURCE_DATE_EPOCH) +%Y-%m-%dT%H:%M:%SZ 2>/dev/null || echo unknown)
LDFLAGS := -s -w \
  -X $(MODULE)/buildinfo.Version=$(VERSION) \
  -X $(MODULE)/buildinfo.Commit=$(COMMIT) \
  -X $(MODULE)/buildinfo.Built=$(BUILT)

COMMONS_DIR ?= ../agentik-commons
ACCEPTANCE_REPORT ?= dist/acceptance-cucumber.json
CHECK_GATES := toolchain fmt vet stdlib emdash hygiene test acceptance trace demo-check

.PHONY: help toolchain fmt vet stdlib emdash hygiene test acceptance trace demo demo-check build install check

help:  ## list targets
	@grep -E '^[a-z-]+:.*## ' $(MAKEFILE_LIST) | sed 's/:.*## /\t/'

toolchain:  ## verify active Go matches go.mod
	@want='$(GO_DECLARED)'; got=$$(go env GOVERSION); \
	if [ -z "$$want" ]; then echo "toolchain: go.mod declares no go version"; exit 1; fi; \
	if [ "$$got" != "$$want" ]; then \
	  echo "toolchain: go.mod declares $$want, active is $$got"; exit 1; fi; \
	echo "toolchain: $$got"

fmt:  ## check gofmt across tracked and untracked Go files
	@files=$$(gofmt -l $$(git ls-files -co --exclude-standard '*.go')); \
	if [ -n "$$files" ]; then \
	  echo "fmt: gofmt would change:"; echo "$$files"; exit 1; fi; \
	echo "fmt: clean"

vet:  ## run go vet on host, darwin, linux/amd64, and linux/arm64
	CGO_ENABLED=0 go vet ./...
	CGO_ENABLED=0 GOOS=darwin GOARCH=arm64 go vet ./...
	CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go vet ./...
	CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go vet ./...

stdlib:  ## verify module requires only the Go standard library
	@listed=$$(go list -deps -test -f '{{if and (not .Standard) .Module}}{{.Module.Path}}{{end}}' ./...) || exit 1; \
	deps=$$(printf '%s\n' "$$listed" | grep -v '^$$' | sort -u | grep -vxF '$(MODULE)' || true); \
	if [ -n "$$deps" ]; then \
	  echo "stdlib: external modules reached:"; echo "$$deps"; exit 1; fi; \
	if grep -Eq '^[[:space:]]*require\b' go.mod; then \
	  echo "stdlib: go.mod contains a require directive"; exit 1; fi; \
	echo "stdlib: standard library only"

emdash:  ## scan all repo files for U+2014 em-dashes
	@python3 -I -c 'import subprocess, sys; files = [p for p in subprocess.check_output(["git", "ls-files", "-z", "-co", "--exclude-standard"]).decode("utf-8").split("\0") if p]; bad = [p for p in files if "\u2014" in open(p, encoding="utf-8", errors="replace").read()]; print("\n".join("emdash: " + p for p in bad)) if bad else print("emdash: 0 hits"); sys.exit(1 if bad else 0)'

hygiene:  ## run public-hygiene and readme-top gates when agentik-commons is present
	@if [ -x "$(COMMONS_DIR)/scripts/readme-top" ]; then \
	  python3 -I "$(COMMONS_DIR)/scripts/readme-top" README.md; \
	fi
	@if [ -x "$(COMMONS_DIR)/scripts/hygiene" ]; then \
	  if [ -r "$${HOME}/.config/agentik/hygiene-private.tsv" ]; then \
	    python3 -I "$(COMMONS_DIR)/scripts/hygiene" --require-private --repo .; \
	  else \
	    python3 -I "$(COMMONS_DIR)/scripts/hygiene" --repo .; \
	  fi; \
	else \
	  echo "hygiene: skipped ($(COMMONS_DIR)/scripts/hygiene not present)"; \
	fi

test:  ## run unit and property tests across all packages
	CGO_ENABLED=0 go test -count=1 -timeout 5m ./...

acceptance:  ## run features/ with godog (module acceptance/) and write the Cucumber JSON report to $(ACCEPTANCE_REPORT)
	@mkdir -p $(dir $(ACCEPTANCE_REPORT))
	cd acceptance && CGO_ENABLED=0 go vet ./...
	cd acceptance && CGO_ENABLED=0 go test -count=1 -timeout 5m . -args -report=$(abspath $(ACCEPTANCE_REPORT))
	@echo "acceptance: report $(ACCEPTANCE_REPORT)"

trace:  ## lint the features' tags against the spec store, or the ledger where no store exists, when agentik is on PATH
	@if command -v agentik >/dev/null 2>&1; then \
	  if [ -f SPEC.md ]; then \
	    agentik spec trace --lint; \
	  else \
	    agentik decisions trace --lint; \
	  fi; \
	else \
	  echo "trace: skipped (agentik not on PATH)"; \
	fi

demo:  ## run the interactive terminal UX showcase (pass DEMO_FLAGS=... to customize)
	CGO_ENABLED=0 go run ./cmd/clidemo $(DEMO_FLAGS)

demo-check:  ## run deterministic snapshot checks on cmd/clidemo across tiers and widths
	CGO_ENABLED=0 go run ./cmd/clidemo --static --scene=all --tier=truecolor --width=80 >/dev/null
	CGO_ENABLED=0 go run ./cmd/clidemo --static --scene=all --tier=none --ascii --width=60 >/dev/null
	CGO_ENABLED=0 go run ./cmd/clidemo --plain --scene=all --width=80 >/dev/null
	@echo "demo-check: clean"

build:  ## build clidemo and cli-new into dist/
	@mkdir -p dist
	CGO_ENABLED=0 go build -trimpath -ldflags '$(LDFLAGS)' -o dist/clidemo ./cmd/clidemo
	CGO_ENABLED=0 go build -trimpath -ldflags '$(LDFLAGS)' -o dist/cli-new ./cmd/cli-new

install:  ## install cli-new and clidemo to GOBIN / GOPATH/bin
	CGO_ENABLED=0 go install -trimpath -ldflags '$(LDFLAGS)' ./cmd/cli-new ./cmd/clidemo

check: $(CHECK_GATES)  ## run all verification gates
	@echo "check: all gates green ($(CHECK_GATES))"
