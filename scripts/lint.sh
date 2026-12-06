#!/usr/bin/env bash
# Runs every linter, then the private-data check.
set -euo pipefail
cd "$(dirname "${BASH_SOURCE[0]}")/.."

gofiles=()
while IFS= read -r -d '' f; do
  [[ -f "$f" ]] && gofiles+=("$f")
done < <(git ls-files -co --exclude-standard -z -- '*.go')

if ((${#gofiles[@]} > 0)); then
  unformatted="$(gofmt -l "${gofiles[@]}")"
  if [[ -n "$unformatted" ]]; then
    echo "lint: gofmt needed on:" >&2
    printf '%s\n' "$unformatted" >&2
    exit 1
  fi
fi

golangci-lint run
npm run lint --prefix web
npm run lint:md --prefix tools
shellcheck scripts/*.sh .githooks/*
scripts/check-private.sh
