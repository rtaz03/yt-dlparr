#!/usr/bin/env bash
# Runs the tooling tests, the Go tests (both modules) with the race detector,
# then the web tests.
set -euo pipefail
cd "$(dirname "${BASH_SOURCE[0]}")/.."

scripts/test-tooling.sh
go test -race ./...
(cd tools && go test -race ./...)
npm run test --prefix web
