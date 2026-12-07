#!/bin/sh
set -eu
cd "$(dirname "$0")/.."
export GOCACHE="${GOCACHE:-$PWD/.cache/go-build}"
export CGO_ENABLED=0
if [ -n "${XGGIT_GO:-}" ]; then
  exec "$XGGIT_GO" "$@"
elif [ -x "$HOME/.local/share/mise/installs/go/1.27.3/bin/go" ]; then
  exec "$HOME/.local/share/mise/installs/go/1.27.3/bin/go" "$@"
else
  exec go "$@"
fi
