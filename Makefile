# Symbios build entry points. Toolchain versions come from mise.toml
# (run `mise install` once). JS packages use pnpm, never npm/yarn.
SHELL := /bin/bash
GO_FILES := $(shell git ls-files -co --exclude-standard '*.go')

.PHONY: setup gen check-gen fmt fmt-check vet build test test-go test-lab test-mind test-ts typecheck db-test race smoke ci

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
# With SYMBIOS_TEST_DATABASE_URL set, `go test ./...` runs the Postgres tests too: CI relies on
# that to run each of them once, and sets SYMBIOS_TEST_DATABASE_REQUIRED so a lost URL fails.
# The World Lab's tests replay whole experiments. On CI's small runners they alone take about Go's
# default limit of ten minutes, so the limit is explicit, and CI runs them in a job of their own (test-lab).
GO_TEST_PKGS ?= ./...
test-go:          ## Go unit + contract tests (Postgres tests skip without SYMBIOS_TEST_DATABASE_URL)
	go test -count=1 -v -run '^TestIslandExportAgrees$$' ./internal/blocks/
	go test -timeout 20m -skip '^TestIslandExportAgrees$$' $(GO_TEST_PKGS)

test-lab:         ## the World Lab's tests alone
	go test -timeout 20m ./cmd/worldlab

# SHARD=1/3 runs the first third of them, as CI does on three machines.
SHARD ?= 1/1
test-mind:        ## the tests of the creature's mind alone
	go test -timeout 20m -run "^($$(go test -list '^Test' ./internal/mind | grep '^Test' | awk -v s=$(SHARD) 'BEGIN { split(s, a, "/") } NR % a[2] == a[1] % a[2]' | paste -sd '|' -))$$" ./internal/mind

typecheck:
	pnpm -r run typecheck

test-ts:
	pnpm -r run test

test: check-gen fmt-check vet test-go typecheck test-ts

db-test:          ## Postgres-backed store tests; needs SYMBIOS_TEST_DATABASE_URL
	@test -n "$$SYMBIOS_TEST_DATABASE_URL" || { echo "set SYMBIOS_TEST_DATABASE_URL (see .env.example)"; exit 1; }
	go test -count=1 ./internal/store/... ./internal/runtime/ ./cmd/runtime/ ./internal/mind/db/ ./internal/mind/live/

# The race detector slows the world kernel about tenfold (internal/api's subset alone takes about
# 4-5 min on two cores), so `race` runs the stores whole and,
# elsewhere, only the tests that run goroutines or share state across sessions (plus the
# world's kernel and runoff tests). Postgres tests run too if SYMBIOS_TEST_DATABASE_URL is set.
RACE_PKGS := ./internal/runtime/ ./internal/api/ ./internal/world/ ./cmd/worldlab/
RACE_RUN := ^(TestConcurrentDuplicateMovesAreAdmittedOnce|TestDurableCommitHasADefaultDeadline|TestStalledCommitStopsTheRuntime|TestRunReturnsAStalledCommitAfterCancel|TestStalledLookupLeavesRuntimeRunning|TestStream.*|TestBlocksIsConsistentWhileTicking|TestHealthAndReadiness|TestCheckpointRestoreSharesImmutableBundle|TestNewKernelRefuses|TestKernel.*|TestW3Kernel.*|TestRunoff.*|TestW3Runoff.*|TestW3FieldSocket.*)$$
# A sleep-paced timing test that costs a minute or more under race on CI-sized runners.
RACE_SKIP := ^TestStreamHeartbeatsNeverOutrunTheLastDelta$$

race:             ## targeted race-detector tests (CI runs them in a parallel job)
	go test -race -count=1 ./internal/store/... ./internal/mind/budget/... ./internal/mind/db/ ./internal/mind/models/ ./internal/mind/journal/
	go test -race -count=1 -timeout 15m -run '$(RACE_RUN)' -skip '$(RACE_SKIP)' $(RACE_PKGS)

smoke:            ## start the runtime and the creature's mind and check them end to end (no OpenAI calls)
	./scripts/smoke.sh

ci: test smoke
