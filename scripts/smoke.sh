#!/usr/bin/env bash
# Executable smoke test: builds the runtime, starts the mind (rule-based only,
# no OpenAI key) and the runtime (in-memory stores unless
# SYMBIOS_DATABASE_URL is set), then checks both from TypeScript and Go.
# Never calls the OpenAI API.
set -euo pipefail
cd "$(dirname "$0")/.."

RUNTIME_PORT="${SMOKE_RUNTIME_PORT:-18080}"
MIND_PORT="${SMOKE_MIND_PORT:-18090}"
WORK="$(mktemp -d)"
ADMIN_TOKEN="smoke-admin-$(od -An -N12 -tx1 /dev/urandom | tr -d ' \n')"
MIND_TOKEN="smoke-mind-$(od -An -N12 -tx1 /dev/urandom | tr -d ' \n')"
PIDS=()

cleanup() {
  for pid in "${PIDS[@]:-}"; do [ -n "$pid" ] && kill "$pid" 2>/dev/null || true; done
  wait 2>/dev/null || true
  rm -rf "$WORK"
}
trap cleanup EXIT

wait_for() { # url, name, logfile
  for _ in $(seq 1 50); do
    curl -fsS "$1" >/dev/null 2>&1 && return 0
    sleep 0.2
  done
  echo "smoke: $2 did not become ready; log follows" >&2
  cat "$3" >&2
  return 1
}

echo "smoke: building runtime"
go build -o "$WORK/runtime" ./cmd/runtime

echo "smoke: starting mind on :$MIND_PORT (rule-based)"
env -u OPENAI_API_KEY SYMBIOS_MIND_PROVIDER=rule_based SYMBIOS_MIND_TOKEN="$MIND_TOKEN" \
  SYMBIOS_MIND_ADDR="127.0.0.1:$MIND_PORT" node apps/mind/src/main.ts 2>"$WORK/mind.log" &
PIDS+=($!)

echo "smoke: starting runtime on :$RUNTIME_PORT"
SYMBIOS_ADDR="127.0.0.1:$RUNTIME_PORT" SYMBIOS_ADMIN_TOKEN="$ADMIN_TOKEN" SYMBIOS_TIME_SCALE=10 \
  SYMBIOS_COMMAND_FILE=scripts/examples/dig-and-build.json \
  SYMBIOS_WORLD_DIR=worlds/island "$WORK/runtime" 2>"$WORK/runtime.log" &
PIDS+=($!)

wait_for "http://127.0.0.1:$MIND_PORT/healthz" mind "$WORK/mind.log"
wait_for "http://127.0.0.1:$RUNTIME_PORT/readyz" runtime "$WORK/runtime.log"

export SMOKE_RUNTIME_URL="http://127.0.0.1:$RUNTIME_PORT" SMOKE_MIND_URL="http://127.0.0.1:$MIND_PORT"
export SMOKE_ADMIN_TOKEN="$ADMIN_TOKEN" SMOKE_MIND_TOKEN="$MIND_TOKEN"
(cd apps/web && node scripts/smoke-check.ts)
go run ./tools/smokecheck

# Plan 5: a second runtime breaches the pond and the lake (scripts/examples/breach.json).
# It runs without SYMBIOS_DATABASE_URL, on in-memory stores, in both modes: with
# the variable set, the first runtime, still running, holds the world's writer
# lock (store.AcquireWriter), so a second Postgres-backed runtime would exit;
# and the breach must start from the installed island, not from a world the
# first runtime dug and built, once worlds persist (Wave 1B).
BREACH_PORT="${SMOKE_BREACH_PORT:-18081}"
echo "smoke: starting the breach runtime on :$BREACH_PORT (in-memory stores)"
env -u SYMBIOS_DATABASE_URL SYMBIOS_ADDR="127.0.0.1:$BREACH_PORT" SYMBIOS_ADMIN_TOKEN="$ADMIN_TOKEN" SYMBIOS_TIME_SCALE=10 \
  SYMBIOS_COMMAND_FILE=scripts/examples/breach.json \
  SYMBIOS_WORLD_DIR=worlds/island "$WORK/runtime" 2>"$WORK/breach.log" &
PIDS+=($!)
wait_for "http://127.0.0.1:$BREACH_PORT/readyz" "breach runtime" "$WORK/breach.log"
(cd apps/web && SMOKE_RUNTIME_URL="http://127.0.0.1:$BREACH_PORT" node scripts/smoke-check.ts --breach)

for log in runtime breach; do
  if grep -q '"level":"ERROR"' "$WORK/$log.log"; then
    echo "smoke: $log runtime logged errors" >&2; cat "$WORK/$log.log" >&2; exit 1
  fi
done
echo "smoke: PASS"
