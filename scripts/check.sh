#!/usr/bin/env bash
# Lint, build, then the unit, integration and e2e layers, stopping at the
# first failure. Build runs before the tests so the Go tests see the embedded
# web/dist/index.html.
set -euo pipefail
cd "$(dirname "${BASH_SOURCE[0]}")/.."

scripts/lint.sh
scripts/build.sh
scripts/test-unit.sh
scripts/test-integ.sh
scripts/test-e2e.sh
