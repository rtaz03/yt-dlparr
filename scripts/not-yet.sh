#!/usr/bin/env bash
# Placeholder for recipes that arrive in a later phase.
# Usage: not-yet.sh <recipe> <phase>
set -euo pipefail
cd "$(dirname "${BASH_SOURCE[0]}")/.."

echo "not yet: ${1:?recipe} arrives in Phase ${2:?phase}" >&2
exit 1
