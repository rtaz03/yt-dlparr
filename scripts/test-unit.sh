#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "${BASH_SOURCE[0]}")/.."

scripts/test-tooling.sh
pkgs=()
while IFS= read -r p; do pkgs+=("$p"); done < <(go list ./... | grep -vE '/(integration|e2e)(/|$)')
go test -race "${pkgs[@]}"
(cd tools && go test -race ./...)
npm run test:unit --prefix web
