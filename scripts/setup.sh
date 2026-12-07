#!/usr/bin/env bash
# Checks required tools, installs repo-local dependencies and enables git hooks.
# Never installs anything globally.
set -euo pipefail
cd "$(dirname "${BASH_SOURCE[0]}")/.."

missing=0
fail() {
  echo "setup: $1" >&2
  echo "  install: $2" >&2
  missing=1
}
have() { command -v "$1" >/dev/null 2>&1; }

# Go >= 1.27
if ! have go; then
  fail "go not found" "brew install go, or https://go.dev/dl/"
else
  gover="$(go env GOVERSION)"
  gover="${gover#go}"
  gomajor="${gover%%.*}"
  gominor="${gover#*.}"
  gominor="${gominor%%.*}"
  if ! [[ "$gomajor" =~ ^[0-9]+$ && "$gominor" =~ ^[0-9]+$ ]] ||
    ((gomajor < 1 || (gomajor == 1 && gominor < 27))); then
    fail "go 1.27 or later required (found ${gover})" "brew upgrade go, or https://go.dev/dl/"
  fi
fi

# Node 24.x
if ! have node; then
  fail "node not found" "nvm install (reads .nvmrc), or https://nodejs.org/"
else
  nodemajor="$(node -p 'process.versions.node.split(".")[0]')"
  if [[ "$nodemajor" != "24" ]]; then
    fail "node 24 required (found $(node --version))" "nvm install (reads .nvmrc), or https://nodejs.org/"
  fi
fi

# npm >= 11 (ships with Node 24)
if ! have npm; then
  fail "npm not found" "it ships with Node: https://nodejs.org/"
else
  npmmajor="$(npm --version)"
  npmmajor="${npmmajor%%.*}"
  if ! [[ "$npmmajor" =~ ^[0-9]+$ ]] || ((npmmajor < 11)); then
    fail "npm 11 or later required (found $(npm --version))" "use the npm bundled with Node 24: https://nodejs.org/"
  fi
fi

have golangci-lint || fail "golangci-lint not found" "brew install golangci-lint, or https://golangci-lint.run/welcome/install/"
have jq || fail "jq not found (scripts/smoke.sh needs it)" "brew install jq, or https://jqlang.org/download/"
have shellcheck || fail "shellcheck not found" "brew install shellcheck, or https://github.com/koalaman/shellcheck#installing"

if ((missing)); then
  exit 1
fi

for dir in web tools; do
  if [[ ! -f "${dir}/package-lock.json" ]]; then
    echo "setup: ${dir}/package-lock.json not found; it must be committed" >&2
    exit 1
  fi
done
npm ci --prefix web
npm ci --prefix tools

# Chromium for the Playwright journeys (just test-e2e), into Playwright's
# per-user browser cache. CI installs it in the e2e job instead.
if [[ "${CI:-}" != "true" ]]; then
  (cd web && npx --no-install playwright install chromium)
fi

if [[ "${CI:-}" != "true" ]]; then
  git config core.hooksPath .githooks
  echo "setup: git hooks enabled (core.hooksPath=.githooks)"
fi
