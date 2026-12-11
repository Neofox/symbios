# Symbios build entry points. Toolchain versions come from mise.toml
# (run `mise install` once). JS packages use pnpm, never npm/yarn.
SHELL := /bin/bash
GO_FILES := $(shell git ls-files -co --exclude-standard '*.go')

.PHONY: setup gen check-gen fmt fmt-check vet build test test-go test-ts typecheck db-test smoke ci

setup:            ## install JS dependencies from the lockfile
	pnpm install --frozen-lockfile

gen:              ## regenerate Go/TS bindings, schema copies and typed fixtures
	go run ./tools/contractgen

check-gen:        ## fail if generated files drift from contracts/v1
	go run ./tools/contractgen -check
	node tests/contracts/testdata/make-block-vectors.mjs --check

fmt:
	gofmt -w $(GO_FILES)

fmt-check:
	@out="$$(gofmt -l $(GO_FILES))"; if [ -n "$$out" ]; then echo "gofmt needed:"; echo "$$out"; exit 1; fi

vet:
	go vet ./...

build:
	go build -o bin/runtime ./cmd/runtime

# Run the island's 150 ms decode gate before other test packages compete for CPU.
test-go:          ## Go unit + contract tests (Postgres tests skip without SYMBIOS_TEST_DATABASE_URL)
	go test -count=1 -v -run '^TestIslandExportAgrees$$' ./internal/blocks/
	go test -skip '^TestIslandExportAgrees$$' ./...

typecheck:
	pnpm -r run typecheck

test-ts:
	pnpm -r run test

test: check-gen fmt-check vet test-go typecheck test-ts

db-test:          ## Postgres-backed store tests; needs SYMBIOS_TEST_DATABASE_URL
	@test -n "$$SYMBIOS_TEST_DATABASE_URL" || { echo "set SYMBIOS_TEST_DATABASE_URL (see .env.example)"; exit 1; }
	go test -count=1 ./internal/store/... ./internal/runtime/ ./cmd/runtime/

smoke:            ## start runtime + mind locally and check them end to end (no OpenAI calls)
	./scripts/smoke.sh

ci: test smoke
