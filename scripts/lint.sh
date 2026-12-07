#!/usr/bin/env bash
# Runs every linter and check, or only the named steps:
#   scripts/lint.sh [gofmt|golangci|tidy|govulncheck|actionlint|gitleaks|generated|biome|web|markdown|shell|private]...
# The tidy check covers every Go module (the root, tools/, tools/actionlint/
# and tools/syft/); the other Go steps cover the root and tools/.
set -euo pipefail
cd "$(dirname "${BASH_SOURCE[0]}")/.."

go_modules=(. tools tools/actionlint tools/syft)

step_gofmt() {
  local gofiles=()
  while IFS= read -r -d '' f; do
    [[ -f "$f" ]] && gofiles+=("$f")
  done < <(git ls-files -co --exclude-standard -z -- '*.go')
  if ((${#gofiles[@]} > 0)); then
    local unformatted
    unformatted="$(gofmt -l "${gofiles[@]}")"
    if [[ -n "$unformatted" ]]; then
      echo "lint: gofmt needed on:" >&2
      printf '%s\n' "$unformatted" >&2
      return 1
    fi
  fi
}

step_golangci() {
  golangci-lint run
  (cd tools && golangci-lint run --config ../.golangci.yaml)
}

step_tidy() {
  local m
  for m in "${go_modules[@]}"; do
    if ! go -C "$m" mod tidy -diff; then
      echo "lint: go.mod in ${m} is not tidy; run 'go -C ${m} mod tidy'" >&2
      return 1
    fi
  done
}

step_govulncheck() {
  go -C tools tool govulncheck -C "$PWD" ./...
  go -C tools tool govulncheck ./...
}

step_actionlint() {
  go -C tools/actionlint tool actionlint -no-color "$PWD"/.github/workflows/*.yaml
}

step_gitleaks() {
  go -C tools tool gitleaks dir "$PWD" --redact --no-banner
}

step_generated() {
  scripts/generate.sh --check
}

step_biome() {
  tools/node_modules/.bin/biome ci .
  (cd web && node_modules/.bin/biome ci .)
}

step_web() {
  npm run typecheck --prefix web
}

step_markdown() {
  npm run lint:md --prefix tools
}

step_shell() {
  shellcheck scripts/*.sh docker/*.sh docker/ffmpeg/*.sh .githooks/*
}

step_private() {
  scripts/check-private.sh
}

all=(gofmt golangci tidy govulncheck actionlint gitleaks generated biome web markdown shell private)
steps=("$@")
if ((${#steps[@]} == 0)); then
  steps=("${all[@]}")
fi
for s in "${steps[@]}"; do
  if ! declare -F "step_${s}" >/dev/null; then
    echo "lint: unknown step '${s}' (steps: ${all[*]})" >&2
    exit 2
  fi
  "step_${s}"
done
