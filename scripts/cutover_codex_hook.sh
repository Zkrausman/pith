#!/usr/bin/env bash
# Manual cutover only. No download, push, automatic trust or safety.rules edit.
# Also refreshes a validated v4 installation in place, backing up only the binary.
set -euo pipefail
umask 077
[[ $# == 0 ]] || { echo "Usage: scripts/cutover_codex_hook.sh" >&2; exit 2; }
root="$(cd -- "$(dirname -- "$0")/.." && pwd -P)"
cd "$root"
[[ -x ./pith ]] || { echo 'Missing reviewed ./pith binary' >&2; exit 1; }
export CGO_ENABLED=0 GOTOOLCHAIN=local GOPROXY=off
exec go run -mod=readonly -trimpath ./internal/cutover "$root"
