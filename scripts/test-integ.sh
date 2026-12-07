#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "${BASH_SOURCE[0]}")/.."

pkgs=()
while IFS= read -r p; do pkgs+=("$p"); done < <(go list ./... | grep -E '/integration(/|$)')
go test -race "${pkgs[@]}"
npm run test:integ --prefix web
