#!/usr/bin/env bash
# Lint, build and test, stopping at the first failure. Build runs before test
# so the Go tests see the embedded web/dist/index.html.
set -euo pipefail
cd "$(dirname "${BASH_SOURCE[0]}")/.."

scripts/lint.sh
scripts/build.sh
scripts/test.sh
