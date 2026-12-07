#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "${BASH_SOURCE[0]}")/.."

restore_gitkeep() { mkdir -p web/dist && touch web/dist/.gitkeep; }
trap restore_gitkeep EXIT

npm run build --prefix web
restore_gitkeep
go build -o bin/yt-dlparr ./cmd/yt-dlparr
