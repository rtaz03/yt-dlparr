#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "${BASH_SOURCE[0]}")/.."

scripts/lint.sh
scripts/build.sh
scripts/test-unit.sh
scripts/test-integ.sh
scripts/test-e2e.sh
