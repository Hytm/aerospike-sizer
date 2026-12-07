# `make` alone lists the targets. `make ci` runs the local checks before every merge (no GitHub CI).
SHELL := /bin/bash
.DEFAULT_GOAL := help

VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
LDFLAGS := -s -w -X github.com/Hytm/aerospike-sizer/internal/buildinfo.Version=$(VERSION)
BIN := bin/sizer
DEV_ADDR ?= 127.0.0.1:7311

.PHONY: help
help: ## List the targets
	@awk 'BEGIN {FS = ":.*## "} /^[a-z-]+:.*## / {printf "  %-12s %s\n", $$1, $$2}' $(MAKEFILE_LIST)

.PHONY: fmt
fmt: ## Format the Go code
	gofmt -w cmd internal

.PHONY: lint
lint: ## gofmt, go vet, staticcheck
	@test -z "$$(gofmt -l cmd internal)" || { gofmt -l cmd internal; exit 1; }
	go vet ./...
	go tool staticcheck ./...

.PHONY: test
test: ## Go tests (with -race)
	go test -race ./...

.PHONY: build
build: ## Build bin/sizer
	go build -trimpath -ldflags '$(LDFLAGS)' -o $(BIN) ./cmd/sizer

.PHONY: ci
ci: lint test build ## Local CI: lint, tests, build

.PHONY: run
run: build ## Foreground server on DEV_ADDR (leaves the service alone)
	SIZER_ADDR=$(DEV_ADDR) ./$(BIN) serve

.PHONY: deploy
deploy: build ## Hand the launchd service over to this build without downtime (two instances)
	./$(BIN) deploy

.PHONY: status
status: build ## State of the launchd service
	./$(BIN) status
