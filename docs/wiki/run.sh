#!/bin/sh
# Run from any directory. The wiki uses the workspace's Go, pnpm and Three.js.
set -eu
cd "$(dirname "$0")/../.."
mode=${1:-dev}
if [ "$#" -gt 0 ]; then shift; fi
case "$mode" in
  dev|build) ;;
  *) echo "Usage: sh docs/wiki/run.sh [dev|build]" >&2; exit 2 ;;
esac
exec pnpm dlx vitepress@1.6.4 "$mode" docs/wiki "$@"
