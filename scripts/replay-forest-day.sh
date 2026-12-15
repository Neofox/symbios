#!/usr/bin/env bash
# Exercise one day of an existing forest-island recording on this checkout.
# The test writes only to a temporary directory. Use verify-vegetation for acceptance.
set -euo pipefail
unset CDPATH
if [[ $# != 2 || ! $2 =~ ^[1-9][0-9]*$ ]]; then
  echo "usage: bash scripts/replay-forest-day.sh RESULTS_DIR DAY" >&2
  exit 2
fi
SYMBIOS_FOREST_RESULTS="$(cd -- "$1" && pwd -P)"
export SYMBIOS_FOREST_RESULTS
export SYMBIOS_FOREST_DAY="$2"
export GOMAXPROCS="${GOMAXPROCS:-1}"
cd "$(dirname "$0")/.."
exec go test -count=1 -timeout=5m -v -run '^TestReplayForestDay$' -overlay=scripts/testdata/forest-day.json ./cmd/worldlab
