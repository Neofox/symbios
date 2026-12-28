#!/usr/bin/env bash
# Executable smoke test: builds the runtime and the creature's mind, starts
# them, and checks both from TypeScript and Go. Every runtime keeps its world
# in a fresh file store under $WORK (SYMBIOS_STORE=file), and the mind its life
# in a fresh directory there, so smoke never touches an operator's store or
# creature. The breach runtime is killed with kill -9 mid-drain and restarted
# on its store. Never calls the Gemini API: the mind gets no key and no database,
# and without them it asks no model.
set -euo pipefail
unset GEMINI_API_KEY GOOGLE_API_KEY
cd "$(dirname "$0")/.."

RUNTIME_PORT="${SMOKE_RUNTIME_PORT:-18080}"
WORK="$(mktemp -d)"
CREATURE_KEY="smoke-creature-$(od -An -N12 -tx1 /dev/urandom | tr -d ' \n')"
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

echo "smoke: building the runtime and the mind"
go build -o "$WORK/runtime" ./cmd/runtime
go build -o "$WORK/mind" ./cmd/mind

echo "smoke: starting runtime on :$RUNTIME_PORT"
SYMBIOS_ADDR="127.0.0.1:$RUNTIME_PORT" SYMBIOS_TIME_SCALE=10 \
  SYMBIOS_STORE=file SYMBIOS_STORE_DIR="$WORK/runtime-store" SYMBIOS_CHECKPOINT_EVERY_TICKS=10 \
  SYMBIOS_COMMAND_FILE=scripts/examples/dig-and-build.json \
  SYMBIOS_WORLD_DIR=worlds/island "$WORK/runtime" 2>"$WORK/runtime.log" &
PIDS+=($!)

wait_for "http://127.0.0.1:$RUNTIME_PORT/readyz" runtime "$WORK/runtime.log"

export SMOKE_RUNTIME_URL="http://127.0.0.1:$RUNTIME_PORT"
# Two viewers' own mirrors follow the same runtime meanwhile (plan 8).
(cd apps/web && node scripts/mirror-check.ts --script ../../scripts/examples/dig-and-build.json) &
MIRROR_PID=$!
PIDS+=("$MIRROR_PID")
(cd apps/web && node scripts/smoke-check.ts)
wait "$MIRROR_PID"
go run ./tools/smokecheck

# Plan 5: a second runtime breaches the pond and the lake (scripts/examples/breach.json),
# on its own file store. It runs without SYMBIOS_DATABASE_URL: with the variable set, the
# first runtime, still running, holds the world's Postgres writer lock (store.AcquireWriter),
# so a second Postgres-backed runtime would exit. Its own store makes it start from the
# installed island, not from the world the first runtime dug and built.
# W1 (Task 8): once the lake drains (G2), kill -9 it and restart it on the same store and
# port; the restart restores the latest checkpoint and replays the log's tail. Checkpoints
# every 600 ticks (the longest period) put the drain's first flow events (from tick ~1205; the
# lake reaches 5500 mm at tick 1455) after the tick-1200 checkpoint, so the restart always
# replays a tail rather than resuming on a checkpoint of the last durable tick.
BREACH_PORT="${SMOKE_BREACH_PORT:-18081}"
start_breach() { # logfile
  env -u SYMBIOS_DATABASE_URL SYMBIOS_ADDR="127.0.0.1:$BREACH_PORT" SYMBIOS_TIME_SCALE=10 \
    SYMBIOS_STORE=file SYMBIOS_STORE_DIR="$WORK/breach-store" SYMBIOS_CHECKPOINT_EVERY_TICKS=600 \
    SYMBIOS_COMMAND_FILE=scripts/examples/breach.json \
    SYMBIOS_WORLD_DIR=worlds/island "$WORK/runtime" 2>"$1" &
  BREACH_PID=$!
  PIDS+=("$BREACH_PID")
}
now_ms() { node -e 'process.stdout.write(String(Date.now()))'; }

echo "smoke: starting the breach runtime on :$BREACH_PORT (file store)"
start_breach "$WORK/breach.log"
wait_for "http://127.0.0.1:$BREACH_PORT/readyz" "breach runtime" "$WORK/breach.log"
# Two viewers' mirrors stay with this world through the kill and the restart (plan 8).
(cd apps/web && SMOKE_RUNTIME_URL="http://127.0.0.1:$BREACH_PORT" node scripts/mirror-check.ts --script ../../scripts/examples/breach.json --flow --restarts 1) &
MIRROR_PID=$!
PIDS+=("$MIRROR_PID")
(cd apps/web && SMOKE_RUNTIME_URL="http://127.0.0.1:$BREACH_PORT" node scripts/smoke-check.ts --breach)

echo "smoke: kill -9 the breach runtime mid-drain and restart it on its store"
kill -9 "$BREACH_PID"
wait "$BREACH_PID" 2>/dev/null || true
began="$(now_ms)"
start_breach "$WORK/breach-restarted.log"
wait_for "http://127.0.0.1:$BREACH_PORT/readyz" "restarted breach runtime" "$WORK/breach-restarted.log"
echo "smoke: the breach runtime restarted in $(( $(now_ms) - began )) ms (process start to /readyz)"
restored="$(grep '"msg":"runtime: restored"' "$WORK/breach-restarted.log" || true)"
echo "$restored"
if ! grep -Eq '"replayedEvents":[1-9]' <<<"$restored"; then
  echo "smoke: the restarted runtime did not restore by replaying a tail; log follows" >&2; cat "$WORK/breach-restarted.log" >&2; exit 1
fi
(cd apps/web && SMOKE_RUNTIME_URL="http://127.0.0.1:$BREACH_PORT" node scripts/smoke-check.ts --breach --restarted)
wait "$MIRROR_PID"

# The workshop takes 3,944 ticks. Run it alongside the vegetation check
# in its own unmodified island, then backfill the durable events from zero.
WORKSHOP_PORT="${SMOKE_WORKSHOP_PORT:-18083}"
echo "smoke: starting the workshop runtime on :$WORKSHOP_PORT (file store)"
env -u SYMBIOS_DATABASE_URL SYMBIOS_ADDR="127.0.0.1:$WORKSHOP_PORT" SYMBIOS_TIME_SCALE=60 \
  SYMBIOS_STORE=file SYMBIOS_STORE_DIR="$WORK/workshop-store" SYMBIOS_CHECKPOINT_EVERY_TICKS=600 \
  SYMBIOS_COMMAND_FILE=scripts/examples/workshop.json \
  SYMBIOS_WORLD_DIR=worlds/island "$WORK/runtime" 2>"$WORK/workshop.log" &
PIDS+=($!)
wait_for "http://127.0.0.1:$WORKSHOP_PORT/readyz" "workshop runtime" "$WORK/workshop.log"

# Only the vegetation runtime changes a founder's private opening age. That
# makes one real public transition due at tick 3000 on the production laws.
VEGETATION_PORT="${SMOKE_VEGETATION_PORT:-18082}"
echo "smoke: starting the vegetation runtime on :$VEGETATION_PORT (disposable opening)"
mkdir "$WORK/vegetation"
cp worlds/island/entities.json "$WORK/vegetation/"
node apps/web/scripts/smoke-check.ts --prepare-vegetation "$WORK/vegetation/manifest.json"
env -u SYMBIOS_DATABASE_URL -u SYMBIOS_COMMAND_FILE SYMBIOS_ADDR="127.0.0.1:$VEGETATION_PORT" SYMBIOS_TIME_SCALE=30 \
  SYMBIOS_STORE=file SYMBIOS_STORE_DIR="$WORK/vegetation-store" SYMBIOS_CHECKPOINT_EVERY_TICKS=600 \
  SYMBIOS_WORLD_DIR="$WORK/vegetation" "$WORK/runtime" 2>"$WORK/vegetation.log" &
PIDS+=($!)
wait_for "http://127.0.0.1:$VEGETATION_PORT/readyz" "vegetation runtime" "$WORK/vegetation.log"
SMOKE_RUNTIME_URL="http://127.0.0.1:$VEGETATION_PORT" node apps/web/scripts/smoke-check.ts --vegetation

SMOKE_RUNTIME_URL="http://127.0.0.1:$WORKSHOP_PORT" go run ./tools/smokecheck --workshop

# A creature of its own mind (ADR 0028): the same key on both sides, a fresh
# island and a newborn.
LIFE_PORT="${SMOKE_LIFE_PORT:-18084}"
echo "smoke: starting an island with a creature's mind on :$LIFE_PORT"
env -u SYMBIOS_DATABASE_URL -u SYMBIOS_COMMAND_FILE SYMBIOS_ADDR="127.0.0.1:$LIFE_PORT" SYMBIOS_TIME_SCALE=10 \
  SYMBIOS_CREATURE_KEY="$CREATURE_KEY" SYMBIOS_STORE=file SYMBIOS_STORE_DIR="$WORK/life-store" \
  SYMBIOS_WORLD_DIR=worlds/island "$WORK/runtime" 2>"$WORK/life-runtime.log" &
PIDS+=($!)
wait_for "http://127.0.0.1:$LIFE_PORT/readyz" "runtime with a mind" "$WORK/life-runtime.log"
env -u GEMINI_API_KEY -u GOOGLE_API_KEY -u SYMBIOS_MIND_DATABASE_URL SYMBIOS_CREATURE_KEY="$CREATURE_KEY" SYMBIOS_MIND_DIR="$WORK/life" \
  SYMBIOS_RUNTIME_URL="http://127.0.0.1:$LIFE_PORT" "$WORK/mind" 2>"$WORK/mind.log" &
PIDS+=($!)
SMOKE_RUNTIME_URL="http://127.0.0.1:$LIFE_PORT" go run ./tools/smokecheck --mind

for log in runtime breach breach-restarted vegetation workshop life-runtime mind; do
  if grep -q '"level":"ERROR"' "$WORK/$log.log"; then
    echo "smoke: $log runtime logged errors" >&2; cat "$WORK/$log.log" >&2; exit 1
  fi
done
echo "smoke: PASS"
