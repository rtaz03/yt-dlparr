#!/usr/bin/env bash
# Formats the repo in place: Biome for JSON, JSONC and YAML (root config) and
# the web app (web/biome.json, its own root),
# then gofumpt and goimports (through golangci-lint fmt) for both Go modules.
set -euo pipefail
cd "$(dirname "${BASH_SOURCE[0]}")/.."

tools/node_modules/.bin/biome format --write .
(cd web && node_modules/.bin/biome format --write .)
golangci-lint fmt
(cd tools && golangci-lint fmt --config ../.golangci.yaml)
