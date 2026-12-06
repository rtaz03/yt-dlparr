#!/usr/bin/env bash
# Runs the unit and integration layers. E2E runs in `just check` and
# `just test-e2e`.
set -euo pipefail
cd "$(dirname "${BASH_SOURCE[0]}")/.."

scripts/test-unit.sh
scripts/test-integ.sh
