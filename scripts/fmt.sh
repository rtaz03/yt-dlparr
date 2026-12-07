#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "${BASH_SOURCE[0]}")/.."

tools/node_modules/.bin/biome format --write .
(cd web && node_modules/.bin/biome format --write .)
golangci-lint fmt
(cd tools && golangci-lint fmt --config ../.golangci.yaml)
