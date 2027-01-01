#!/bin/sh
# Builds the command line and the server, then tests them together.
# usage: scripts/e2e.sh <path to a corncrake checkout>
set -eu
here=$(cd "$(dirname "$0")/.." && pwd)
api=$(cd "$1" && pwd)
bin=$(mktemp -d)
trap 'rm -rf "$bin"' EXIT
(cd "$here" && go build -o "$bin/cli" .)
(cd "$api" && env -u GOFLAGS go build -o "$bin/api" .)
cd "$here" && CORNCRAKE_CLI="$bin/cli" CORNCRAKE_API="$bin/api" go test -count=1 -v ./e2e
