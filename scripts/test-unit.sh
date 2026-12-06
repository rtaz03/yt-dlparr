#!/usr/bin/env bash
# The unit layer (the design's Testing section): the tooling tests, Go tests
# outside integration/ and e2e/ folders in both modules with the race
# detector, and the web's *.test.ts files in Node.
#
# The tooling tests run here rather than in lint: they are tests (lint runs
# none), and they check repo scripts, not the server's subprocesses or sockets.
set -euo pipefail
cd "$(dirname "${BASH_SOURCE[0]}")/.."

scripts/test-tooling.sh
# A loop, not mapfile: macOS ships bash 3.2.
pkgs=()
while IFS= read -r p; do pkgs+=("$p"); done < <(go list ./... | grep -vE '/(integration|e2e)(/|$)')
go test -race "${pkgs[@]}"
(cd tools && go test -race ./...)
npm run test:unit --prefix web
